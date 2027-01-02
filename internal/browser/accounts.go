package browser

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Several accounts at one site. Kept sign-ins are passed from jar to jar, but one may have
// the user signed in with another account by now. Cookies of both in one jar leave a site
// unable to tell who it is, and some then never get past their logo. So each sign-in has a
// number, and each jar knows which one its session comes from.

// accounts is guarded by App.mu.
type accounts struct {
	count int            // sign-ins so far; 1 stands for those of the last launch
	from  map[boxed]int  // jar and site → the sign-in its cookies come from; 0 if there was none
	kept  map[string]int // site → the sign-in that is kept
	blank map[int]string // tab → its page, which showed nothing when last looked at
	told  map[int]string // tab → its page, for which starting again was offered
}

func newAccounts() accounts {
	return accounts{count: 1, from: map[boxed]int{}, kept: map[string]int{}, blank: map[int]string{}, told: map[int]string{}}
}

// outdated reports whether the user has since signed in to a site in another jar where it
// is still open. Call with mu held.
func (a *App) outdated(box int, site string) bool {
	return slices.ContainsFunc(a.tabs, func(t *tab) bool {
		return t.container != 0 && t.container != box && !t.Once && privacy.Site(t.web) == site && a.acc.from[boxed{t.container, site}] > a.acc.from[boxed{box, site}]
	})
}

// takes reports whether a jar should follow what another has for a site: always if the site
// is not open there or nobody has signed in, else only if it is the same sign-in. Call with mu held.
func (a *App) takes(to, from int, site string) bool {
	x, y := boxed{to, site}, boxed{from, site}
	if a.acc.from[x] != 0 && a.acc.from[x] != a.acc.from[y] && slices.ContainsFunc(a.tabs, func(t *tab) bool {
		return t.container == to && (privacy.Site(t.web) == site || privacy.Site(t.URL) == site)
	}) {
		return false
	}
	a.acc.from[x] = a.acc.from[y]
	return true
}

// startOver clears what a site has stored everywhere in the browser, after asking, and opens
// its front page: the way out if a site is stuck. Staying signed in there stays on.
func (a *App) startOver(id int) {
	a.mu.Lock()
	t := a.get(id)
	page, win := "", 0
	if t != nil {
		if page, win = t.web, t.Win; page == "" {
			page = t.URL
		}
	}
	a.mu.Unlock()
	site, front := privacy.Site(page), origin(page)
	if site == "" || front == "" || !a.Host.Confirm("Start "+site+" from the beginning?", "You are signed out of "+site+" in this browser, and what it stored on this Mac is removed. Your account itself is not touched. Then its front page opens, so that you can sign in again.", "Start Again", "Cancel") {
		return
	}
	ok := false
	end := a.working(win, "anew", "", id, "Clearing what "+site+" stored…")
	defer func() { end(ok) }()
	a.capMu.Lock() // no cookies are read or passed on meanwhile
	defer a.capMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	a.mu.Lock()
	boxes := map[int]bool{}
	for _, x := range append(a.tabs[:len(a.tabs):len(a.tabs)], a.behind...) {
		if x.container != 0 {
			boxes[x.container] = true
		}
		if privacy.Site(x.web) == site {
			delete(a.signing, x.ID)
		}
	}
	a.acc.count++
	for box := range boxes {
		a.acc.from[boxed{box, site}] = a.acc.count
	}
	a.acc.kept[site] = a.acc.count
	a.emptied(site)
	a.mu.Unlock()
	ok = true
	for box := range boxes {
		l, err := a.Host.ContainerSites(ctx, box)
		l = slices.DeleteFunc(l, func(s string) bool { return privacy.Site(s) != site })
		if err == nil && len(l) > 0 {
			a.mu.Lock()
			done := a.removes(box, l)
			a.mu.Unlock()
			err = a.Host.RemoveSites(ctx, box, l)
			done()
		}
		ok = ok && err == nil
	}
	a.mu.Lock()
	a.emptied(site) // a page may have been read just before
	if t := a.get(id); t != nil && privacy.Site(t.web) == site {
		a.navigate(t, front+"/")
	}
	a.mu.Unlock()
	a.saveStays()
	a.saveRooms()
	if !ok {
		a.toWin(win, "notice", tip("bad key", "Not everything "+site+" stored could be removed. Try again"))
	}
}

// emptied forgets what is kept of a site, but not that it is to be kept. Call with mu held.
func (a *App) emptied(site string) {
	if a.stays[site] != nil {
		a.stays[site] = []platform.Cookie{}
	}
	for o := range a.rooms.kept {
		if privacy.Site(o) == site {
			delete(a.rooms.kept, o)
		}
	}
	for o := range a.rooms.dbs {
		if privacy.Site(o) == site {
			delete(a.rooms.dbs, o)
		}
	}
	a.forgetMoved(site)
	for _, x := range a.tabs {
		if x.filled {
			a.furnish(x)
		}
	}
}

// FindStuck offers to start a site again when its page, on screen and loaded, has shown
// nothing twice in a row. Only where the user is signed in: elsewhere a reload does it.
func (a *App) FindStuck(ctx context.Context) {
	type one struct {
		id, win int
		page    string
	}
	var l []one
	a.mu.Lock()
	for id := range a.acc.blank {
		if a.get(id) == nil {
			delete(a.acc.blank, id)
		}
	}
	for id := range a.acc.told {
		if a.get(id) == nil {
			delete(a.acc.told, id)
		}
	}
	for _, w := range a.wins {
		t := a.get(w.active)
		if t != nil && !w.overlay && t.container != 0 && !t.Once && !t.Loading && !t.pending && !t.asleep && t.Err == "" && t.Warn == nil && t.Term == "" && a.stays[privacy.Site(t.web)] != nil {
			l = append(l, one{t.ID, w.id, t.web})
		}
	}
	a.mu.Unlock()
	for _, x := range l {
		c, cancel := context.WithTimeout(ctx, 3*time.Second)
		raw, err := a.Host.Call(c, x.id, 0, "blank", map[string]any{})
		cancel()
		var blank bool
		if err == nil {
			json.Unmarshal([]byte(raw), &blank)
		}
		a.mu.Lock()
		t := a.get(x.id)
		if t == nil || t.web != x.page || t.Loading || !blank {
			delete(a.acc.blank, x.id)
			a.mu.Unlock()
			continue
		}
		tell := a.acc.blank[x.id] == x.page && a.acc.told[x.id] != x.page
		if a.acc.blank[x.id] = x.page; tell {
			a.acc.told[x.id] = x.page
		}
		a.mu.Unlock()
		if tell {
			a.toWin(x.win, "notice", tip("need key", strings.TrimPrefix(hostName(x.page), "www.")+" seems to be stuck. Signing in again from the start may help").with("Start again", map[string]any{"cmd": "anew", "tab": x.id}))
		}
	}
}
