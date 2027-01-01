package browser

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// made holds running requests to specialized models and what they returned. Results
// live in memory until the chat is cleared; only what the user saves reaches disk.
type made struct {
	stop  map[int]context.CancelFunc
	files map[int][]agent.File
}

func (m *made) init() { // call with madeMu held
	if m.stop == nil {
		*m = made{map[int]context.CancelFunc{}, map[int][]agent.File{}}
	}
}

func (a *App) specials(kind string) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	l, err := a.Client.Specials(ctx, kind)
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	best, _ := a.Client.Choose(ctx, a.Store.Get(), kind, "")
	a.toUI("specials", map[string]any{"kind": kind, "models": l, "error": msg, "best": best.ID})
}

// makeCommand handles the messages about specialized models.
func (a *App) makeCommand(win int, cmd string, id int, text string, value json.RawMessage) bool {
	switch cmd {
	case "specials":
		go a.specials(text)
	case "estimate":
		var v struct {
			Kind   string                     `json:"kind"`
			Values map[string]json.RawMessage `json:"values"`
		}
		if json.Unmarshal(value, &v) == nil {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				a.toWin(win, "estimate", map[string]any{"id": id, "text": a.Client.Estimate(ctx, v.Kind, text, v.Values).String()})
			}()
		}
	case "pageText":
		var v struct {
			Kind  string `json:"kind"`
			Short bool   `json:"short"`
			Site  string `json:"site"` // the one the user agreed to share
			agent.Consent
		}
		if json.Unmarshal(value, &v) != nil {
			return true
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		a.madeMu.Lock()
		a.made.init()
		a.made.stop[id] = cancel
		a.madeMu.Unlock()
		go func() {
			defer cancel()
			r := a.pageText(ctx, win, v.Kind, text, v.Short, v.Site, v.Consent)
			a.madeMu.Lock()
			_, wanted := a.made.stop[id]
			delete(a.made.stop, id)
			a.madeMu.Unlock()
			if wanted {
				r["id"] = id
				a.toWin(win, "pageText", r)
			}
			if v.Short {
				a.balance()
			}
		}()
	case "make":
		var v struct {
			Kind   string                     `json:"kind"`
			Values map[string]json.RawMessage `json:"values"`
			agent.Consent
		}
		if json.Unmarshal(value, &v) != nil {
			return true
		}
		ctx, cancel := context.WithCancel(context.Background())
		a.madeMu.Lock()
		a.made.init()
		a.made.stop[id] = cancel
		a.madeMu.Unlock()
		go func() {
			defer cancel()
			out, err := a.Client.Make(ctx, a.Store.Get(), v.Kind, text, v.Values, v.Consent, func(s string) {
				a.toWin(win, "making", map[string]any{"id": id, "step": s})
			})
			a.madeMu.Lock()
			_, wanted := a.made.stop[id]
			delete(a.made.stop, id)
			if wanted && err == nil {
				a.made.files[id] = out.Files
			}
			a.madeMu.Unlock()
			if !wanted { // the chat was cleared meanwhile
				return
			}
			msg := ""
			if errors.Is(err, context.Canceled) {
				msg = "Stopped."
			} else if err != nil {
				msg = err.Error()
			}
			a.toWin(win, "made", map[string]any{"id": id, "error": msg, "over": errors.As(err, new(agent.OverLimit)), "out": out})
			a.balance()
		}()
	case "makeStop":
		a.madeMu.Lock()
		if stop := a.made.stop[id]; stop != nil {
			stop()
		}
		a.madeMu.Unlock()
	case "makeSave":
		var n int
		json.Unmarshal(value, &n)
		a.madeMu.Lock()
		l := a.made.files[id]
		a.madeMu.Unlock()
		if n >= 0 && n < len(l) {
			a.Host.Save(l[n].Name, l[n].Data)
		}
	default:
		return false
	}
	return true
}

// dropMade stops what is running and forgets every result.
func (a *App) dropMade() {
	a.madeMu.Lock()
	defer a.madeMu.Unlock()
	for _, stop := range a.made.stop {
		stop()
	}
	a.made = made{}
}

// pageText turns the page on screen into words for a form: all of it, which sends
// nothing, or a summary by a chat model. The user sees the result before it goes on.
func (a *App) pageText(ctx context.Context, win int, kind, model string, short bool, agreed string, ok agent.Consent) map[string]any {
	fail := func(s string) map[string]any { return map[string]any{"error": s} }
	a.mu.Lock()
	var t *tab
	if w := a.wins[win]; w != nil {
		t = a.get(w.active)
	}
	id, url := 0, ""
	if t != nil && t.Term == "" {
		if id, url = t.ID, t.URL; t.web != "" && t.Err == "" {
			url = t.web
		}
	}
	a.mu.Unlock()
	if privacy.Site(url) == "" {
		return fail("Open a web page first.")
	}
	c := control{a}
	if why := c.Danger(url); why != "" {
		return fail(why)
	}
	var p agent.Page
	if err := c.Call(ctx, id, 0, "article", map[string]any{}, &p); err != nil {
		return fail("This page could not be read: " + err.Error())
	}
	if strings.TrimSpace(p.Text) == "" {
		return fail("There is no text to read on this page.")
	}
	if privacy.Site(p.URL) != privacy.Site(url) {
		return fail("The page changed meanwhile. Try again.")
	}
	ok.Keep = ok.Keep && agreed == privacy.Site(p.URL) // another tab may be in front by now
	hid := false
	if a.Store.Get().HidePersonal {
		was := p
		p.Text, p.Title = agent.Masked(p.Text), agent.Masked(p.Title)
		hid = was != p
	}
	r := map[string]any{"site": privacy.Site(p.URL), "short": short, "hid": hid}
	var err error
	if !short {
		r["text"], r["cut"], err = a.Client.Whole(ctx, kind, model, p)
	} else {
		r["text"], r["cost"], err = a.Agent.Retell(ctx, kind, p, ok)
	}
	var need agent.NeedsOK
	switch {
	case err == nil:
	case errors.As(err, &need):
		r["ask"], r["detail"] = need.Title, need.Detail
	case errors.Is(err, context.Canceled):
		r["error"] = "Stopped."
	default:
		r["error"], r["over"] = err.Error(), errors.As(err, new(agent.OverLimit))
	}
	return r
}
