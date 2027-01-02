package browser

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/start"
)

// Pages to go on with from the start page. They are in memory only and gone when the browser
// quits, unless the user wants them kept; then they are encrypted and go after a week.
// Visit once tabs, sites about letters, money or health, and pages on this Mac
// or network are never among them.
type recentPage struct {
	URL    string    `json:"url"`
	Title  string    `json:"title"`
	At     time.Time `json:"at"`
	Closed bool      `json:"closed,omitempty"` // its tab was closed
	Open   bool      `json:"open,omitempty"`   // it was open when the browser quit
}

const (
	recentName = "recent"
	recentMost = 60
	recentAge  = 7 * 24 * time.Hour
)

func (a *App) openRecent() {
	if !a.Store.Get().KeepRecent {
		if a.Secrets.Has(recentName) {
			a.persist(recentName, func() string { return "" })
		}
		return
	}
	raw, err := a.Secrets.Get(recentName)
	if err != nil || raw == "" || json.Unmarshal([]byte(raw), &a.lately) != nil {
		a.lately = nil
	}
	a.lately = slices.DeleteFunc(a.lately, func(p recentPage) bool { return time.Since(p.At) > recentAge })
}

// saveRecent keeps the list if the user wants that. Call with mu held.
func (a *App) saveRecent() {
	if !a.Store.Get().KeepRecent && !a.Secrets.Has(recentName) {
		return
	}
	a.persist(recentName, func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		if !a.Store.Get().KeepRecent || len(a.lately) == 0 {
			return ""
		}
		open := map[string]bool{}
		for _, t := range a.tabs {
			if !t.Once {
				open[t.URL] = true
			}
		}
		l := slices.Clone(a.lately)
		for i := range l {
			l[i].Open = open[l[i].URL]
		}
		b, _ := json.Marshal(l)
		return string(b)
	})
}

// remember notes a page the user stayed on, or whose tab was closed. Call with mu held.
func (a *App) remember(t *tab, closed bool) {
	site := privacy.Site(t.URL)
	if t.Once || t.Err != "" || site == "" || privacy.Local(t.URL) || start.Private(iconHost(t.URL)) || site == privacy.Site(Resolve("a b", a.Store.Get().Search)) {
		return
	}
	a.lately = slices.DeleteFunc(a.lately, func(p recentPage) bool { return p.URL == t.URL })
	a.lately = slices.Insert(a.lately, 0, recentPage{URL: t.URL, Title: t.Title, At: time.Now(), Closed: closed})
	a.lately = a.lately[:min(len(a.lately), recentMost)]
	a.saveRecent()
}

// ageRecent drops the pages of more than a week ago. Call with mu held.
func (a *App) ageRecent(now time.Time) {
	old := func(p recentPage) bool { return now.Sub(p.At) > recentAge }
	if slices.ContainsFunc(a.lately, old) {
		a.forgetRecent(old)
	}
}

// forgetRecent drops the pages of a site, one page, or all of them. Call with mu held.
func (a *App) forgetRecent(match func(recentPage) bool) {
	a.lately = slices.DeleteFunc(a.lately, match)
	a.saveRecent()
}

// goOn lists pages that are not open now, and how many were open when the browser quit.
// Call with mu held.
func (a *App) goOn(n int) (l []recentPage, left int) {
	open := a.openNow()
	l = []recentPage{}
	for _, p := range a.lately {
		if open[p.URL] {
			continue
		}
		if p.Open {
			left++
		}
		if len(l) < n {
			l = append(l, p)
		}
	}
	return
}

// openNow tells which pages are in a tab. Call with mu held.
func (a *App) openNow() map[string]bool {
	open := map[string]bool{}
	for _, t := range a.tabs {
		open[t.URL] = true
	}
	return open
}
