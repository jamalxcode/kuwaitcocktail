package browser

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
)

// window is one browser window: which of its tabs are on screen, and how. App embeds
// the one in use, so a.active means the active tab there. Guarded by App.mu.
type window struct {
	id       int
	active   int
	panes    []int // tabs on screen, by place
	front    int   // the one in use when they were last arranged
	big      bool  // the one in use fills the area for now
	lone     bool  // the active tab is shown alone, as tabs that stay have every place
	sized    sizes // what the user made of the layout
	overlay  bool  // settings or ledger cover the page
	popover  bool  // a menu is open over the page
	waiting  bool  // restored from last time, not opened yet
	term     bool  // its interface has the terminal emulator
	shown    string
	clips    []found // video and sound its menu lists
	pictures []picture
}

// mine lists the tabs of the window in use. Call with mu held.
func (a *App) mine() (out []*tab) { return a.tabsOf(a.window) }

func (a *App) tabsOf(w *window) (out []*tab) {
	for _, t := range a.tabs {
		if t.Win == w.id {
			out = append(out, t)
		}
	}
	return
}

// use makes a window the one in use. Call with mu held.
func (a *App) use(id int) {
	if w := a.wins[id]; w != nil {
		a.window = w
		a.inUse.Store(int32(id))
	}
}

// in runs f as if that window were the one in use. Call with mu held.
func (a *App) in(w *window, f func()) {
	was := a.window
	if w != nil {
		a.window = w
	}
	f()
	a.window = was
}

func (a *App) winOf(t *tab) *window {
	if w := a.wins[t.Win]; w != nil {
		return w
	}
	return a.window
}

// toWin calls the interface of one window.
func (a *App) toWin(win int, fn string, v any) {
	if b, err := json.Marshal(v); err == nil {
		a.Host.EvalIn(win, "kc."+fn+"("+string(b)+")")
	}
}

// here are the messages meant only for the window in use.
var here = []string{"notice", "menu", "closePanels", "site", "quote", "askHome", "undo", "used"}

func (a *App) addWindow() *window {
	a.nextWin++
	w := &window{id: a.nextWin}
	a.wins[w.id] = w
	return w
}

// newWindow opens a window with a tab from another one, or with a new one. Call with
// mu held.
func (a *App) newWindow(t *tab) {
	w := a.addWindow()
	if t == nil {
		a.nextTab++
		t = &tab{ID: a.nextTab}
		a.tabs = append(a.tabs, t)
	}
	from := a.wins[t.Win]
	t.Win, w.active = w.id, t.ID
	if from != nil && from != w {
		a.refill(from, t.ID, 0)
	}
	a.Host.OpenWindow(w.id)
	a.use(w.id)
	a.show()
}

// detach moves a tab to a window of its own. Call with mu held.
func (a *App) detach(t *tab) {
	switch {
	case t.Term != "": // what it shows lives in this window's interface
		a.toUI("notice", tip("need term", "A terminal stays in the window it was opened in"))
	case len(a.tabsOf(a.winOf(t))) < 2:
		a.toUI("notice", tip("need window", "This is the only tab in this window"))
	default:
		t.Group, t.Stay = "", false
		a.newWindow(t)
	}
}

// refill chooses another tab for a window that lost one. at is where it was. Call with
// mu held.
func (a *App) refill(w *window, lost, at int) {
	l := a.tabsOf(w)
	if len(l) > 0 && w.active == lost {
		w.active = l[min(at, len(l)-1)].ID
	}
}

// closed: the user closed a window. Its tabs go with it. The last one ends the
// browser, and then the tabs stay listed for next time. Call with mu held.
func (a *App) winClosed(id int) {
	w := a.wins[id]
	if w == nil || len(a.wins) < 2 {
		return
	}
	a.dropMic(id)
	delete(a.wins, id)
	if a.window == w {
		a.use(slices.Max(slices.Collect(maps.Keys(a.wins))))
	}
	for _, t := range a.tabsOf(w) {
		a.closeTab(t.ID)
	}
	a.show()
}

// show puts the right thing on screen in every window. Call with mu held.
func (a *App) show() {
	for _, w := range a.wins {
		if !w.waiting {
			a.in(w, a.showHere)
		}
	}
	a.push()
}

func (a *App) showHere() {
	a.arrange()
	seen := a.panes
	if a.lone {
		seen = []int{a.active}
	}
	for _, id := range seen {
		if t := a.get(id); t != nil && t.container == 0 && t.URL != "" && t.Err == "" { // reopened from last time
			a.navigate(t, t.URL)
			return
		}
	}
	for _, id := range seen {
		if t := a.get(id); t != nil && t.asleep {
			a.wake(t)
		}
	}
	var on []platform.View
	for _, v := range a.views() {
		if t := a.get(v.Tab); t != nil && t.container != 0 && t.Err == "" && !a.overlay {
			on = append(on, v)
		}
	}
	// Nothing changed in a window the user is not in: leave its keyboard focus alone.
	if s := fmt.Sprint(on, a.active); s != a.shown || int(a.inUse.Load()) == a.id {
		a.shown = s
		a.Host.Show(a.id, on, a.active)
	}
}
