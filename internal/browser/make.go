package browser

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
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
	a.toUI("specials", map[string]any{"kind": kind, "models": l, "error": msg})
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
