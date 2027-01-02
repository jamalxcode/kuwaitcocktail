package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// What the browser notices about a page to offer the right thing at the right moment. All
// of it happens on this Mac; nothing is sent until the user presses what is offered.

type signs struct {
	Tongue string `json:"tongue"` // its language, if the user does not read it
	Page   string `json:"page"`   // article, shop, form, video or pdf; "" for the rest
	Wall   bool   `json:"wall"`   // asks for a subscription
	Locked bool   `json:"locked"` // kept the user from copying
	Login  bool   `json:"login"`  // has a place for a password
	Out    bool   `json:"out"`    // offers to sign in although the user stays signed in there
	told   string // the address this is about
}

var languages = map[string]string{"English": "en", "Arabic": "ar", "French": "fr", "Spanish": "es", "German": "de", "Italian": "it", "Portuguese": "pt", "Turkish": "tr", "Urdu": "ur", "Hindi": "hi", "Persian": "fa", "Russian": "ru", "Chinese": "zh", "Japanese": "ja", "Korean": "ko"}

func shortLang(s string) string {
	s, _, _ = strings.Cut(strings.ToLower(s), "-")
	s, _, _ = strings.Cut(s, "_")
	return s
}

// foreign is the language of a page if translating it would help.
func (a *App) foreign(lang string) string {
	s := a.Store.Get()
	if lang = shortLang(lang); lang == "" || lang == languages[s.Language] || s.NoTranslate[lang] || slices.ContainsFunc(a.Reads, func(r string) bool { return shortLang(r) == lang }) {
		return ""
	}
	return lang
}

// look asks a page that has loaded what it is. Call with mu held.
func (a *App) look(t *tab) {
	if t.Loading || t.web == "" || t.told == t.web || t.container == 0 {
		return
	}
	id, url := t.ID, t.web
	t.told = url
	go func() {
		time.Sleep(400 * time.Millisecond) // pages often fill in late
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var s struct {
			Lang, Kind string
			Wall       bool
			Login      bool
			Ident, Out bool // asks who the user is; has a way to sign in
			Alts       map[string]string
		}
		go a.findIcon(context.Background(), id, url)
		if raw, err := a.Host.Call(ctx, id, 0, "about", map[string]any{}); err != nil || json.Unmarshal([]byte(raw), &s) != nil {
			return
		}
		if !slices.Contains([]string{"article", "shop", "form", "video", "pdf"}, s.Kind) {
			s.Kind = ""
		}
		tongue := a.foreign(s.Lang)
		if a.keeps(url) && !s.Out { // such a button may come late
			time.Sleep(2 * time.Second)
			if raw, err := a.Host.Call(ctx, id, 0, "about", map[string]any{}); err == nil {
				json.Unmarshal([]byte(raw), &s)
			}
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		if t := a.get(id); t != nil && t.web == url && t.Err == "" {
			if u := a.swap(t, s.Lang, s.Alts); u != "" {
				a.navigate(t, u)
				return
			}
			t.Tongue, t.Page, t.Wall, t.Login = tongue, s.Kind, s.Wall, t.Login || s.Login
			t.Out = s.Out && a.stays[privacy.Site(url)] != nil
			a.signedIn(t, s.Login || s.Ident)
			if s.Login || s.Ident {
				a.openBox(t)
			}
			a.push()
		}
	}()
}

// picked tells the window where the user selected text, in fractions of the page. Call
// with mu held.
func (a *App) picked(t *tab, data string) {
	w := a.winOf(t)
	if w.active != t.ID || w.overlay || w.popover || slices.Contains(a.behind, t) {
		return
	}
	var r struct{ X, Y, W, H float64 }
	if data != "" {
		if !a.Store.Get().Bubble || json.Unmarshal([]byte(data), &r) != nil || r.W <= 0 || r.H <= 0 {
			return
		}
		in := func(f float64) float64 { return math.Min(1, math.Max(0, f)) }
		r.X, r.Y, r.W, r.H = in(r.X), in(r.Y), in(r.W), in(r.H)
	}
	a.toWin(w.id, "bubble", map[string]any{"x": r.X, "y": r.Y, "w": r.W, "h": r.H})
}

// peek sends a small picture of a tab the pointer rests on. It is not kept. A sleeping tab
// shows how it looked when it fell asleep.
func (a *App) peek(win, id int) {
	a.mu.Lock()
	t := a.get(id)
	ok := t != nil && t.Win == win && t.container != 0 && !t.Once && t.Err == "" && t.Warn == nil && a.Store.Get().Previews
	var b []byte
	asleep := ok && t.asleep
	if asleep {
		b = t.snap
	}
	a.mu.Unlock()
	if !ok || asleep && b == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if !asleep {
		b, _ = a.Host.Screenshot(ctx, id)
	}
	if len(b) > 0 {
		a.toWin(win, "peeked", map[string]any{"tab": id, "image": base64.StdEncoding.EncodeToString(b)})
	}
}

// shutTabs closes several tabs and offers to bring them back. Terminals stay, and so do pages
// the user typed into, because that could not be brought back.
func (a *App) shutTabs(win int, which func(*tab) bool) {
	a.mu.Lock()
	var ids []int
	for _, t := range a.tabsOf(a.wins[win]) {
		if which(t) && t.Term == "" {
			ids = append(ids, t.ID)
		}
	}
	a.mu.Unlock()
	c, kept, shut := control{a}, 0, 0
	for i := len(ids) - 1; i >= 0; i-- { // so that reopening puts them in the same order
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		a.mu.Lock()
		t := a.get(ids[i])
		awake := t != nil && t.container != 0 && !t.asleep
		a.mu.Unlock()
		busy := ""
		if awake {
			c.Call(ctx, ids[i], 0, "busy", map[string]any{}, &busy)
		}
		cancel()
		if busy == "typed" {
			kept++
			continue
		}
		a.mu.Lock()
		n := len(a.closed)
		a.closeTab(ids[i])
		if len(a.closed) > n {
			if shut++; shut == 1 {
				a.chime("close")
			}
		}
		a.mu.Unlock()
	}
	a.mu.Lock()
	a.show()
	a.mu.Unlock()
	text := map[bool]string{true: "Closed 1 tab", false: fmt.Sprintf("Closed %d tabs", len(ids)-kept)}[len(ids)-kept == 1]
	if kept > 0 {
		text += fmt.Sprintf(". %d stayed open, because you typed there", kept)
	}
	a.toWin(win, "undo", map[string]any{"text": text, "cmd": "reopenMany", "id": shut})
}

// signCommand handles these. It must not hold mu.
func (a *App) signCommand(win int, cmd string, id, n int, text string) bool {
	switch cmd {
	case "peek":
		go a.peek(win, id)
	case "closeOthers":
		go a.shutTabs(win, func(t *tab) bool { return t.ID != id && !t.Pin })
	case "groupClose":
		go a.shutTabs(win, func(t *tab) bool { return text != "" && t.Group == text })
	case "reopenMany": // they load when they are looked at
		a.mu.Lock()
		for ; n > 0 && len(a.closed) > 0; n-- {
			k := len(a.closed) - 1
			a.nextTab++
			a.tabs = append(a.tabs, &tab{ID: a.nextTab, URL: a.closed[k], Title: privacy.Site(a.closed[k]), Win: win})
			a.closed = a.closed[:k]
		}
		a.show()
		a.mu.Unlock()
	case "undoStep":
		go a.Agent.Undo(n)
	default:
		return false
	}
	return true
}
