package browser

import (
	"slices"
	"strings"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
)

// There are two home buttons: the start page comes with the browser,
// and My website is a website the user chose.
// It tells something about the user, so it is encrypted rather than in the settings file.
const homeName = "homepage"

func (a *App) openHome() {
	if u, err := a.Secrets.Get(homeName); err == nil {
		a.homepage = u
	}
}

// setHome takes an address as typed; empty clears it.
// Call with mu held.
func (a *App) setHome(text string) {
	u := ""
	if text = strings.TrimSpace(text); text != "" {
		engine := a.Store.Get().Search
		if u = Resolve(text, engine); u == agent.SearchURL(engine, text) {
			a.toUI("notice", "That is not a web address. Write one such as example.com")
			a.sendHome()
			return
		}
	}
	a.homepage = u
	a.persist(homeName, func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.homepage
	})
	a.sendHome()
}

func (a *App) sendHome() { a.toUI("homepage", a.homepage) }

// web opens the website chosen as My website in place of the page in use. Call with
// mu held.
func (a *App) web() {
	t, u := a.get(a.active), a.homepage
	if u == "" {
		a.toUI("askHome", nil)
		return
	}
	if t == nil || t.Term != "" {
		a.open(u, true, a.active)
		return
	}
	t.typed, t.linked = true, false
	delete(a.signing, t.ID)
	a.navigate(t, u)
	delete(a.public, t.container) // the user is using this tab now
	a.show()
}

// home shows the start page in place of the page in use, which Reopen brings back. A
// terminal keeps its tab. Call with mu held.
func (a *App) home() {
	t := a.get(a.active)
	if t == nil || t.URL == "" && t.Term == "" {
		a.show()
		return
	}
	if i := slices.Index(a.panes, t.ID); i >= 0 && t.Term == "" {
		a.panes[i] = a.nextTab + 1 // the same place on screen
	}
	a.open("", true, t.ID)
	if t.Term == "" {
		a.closeTab(t.ID)
	}
}
