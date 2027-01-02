package browser

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// An update restarts the browser, which would sign the user out everywhere and close their
// tabs, although they did not mean to quit. So the open tabs and the sessions they are in
// are handed to the new version: encrypted, read once, and deleted before anything opens.
// After that they live in memory again, for as long as they would have without the update.

const (
	carryName = "update"
	carryFor  = 10 * time.Minute // older ones were not left by an update just now
)

// suitcase is one cookie jar on its way to the new version.
type suitcase struct {
	Cookies []platform.Cookie
	Rooms   map[string]room   // origin → its storage
	DBs     map[string]string // origin → its databases
	Entered bool              // the user signed in there
	box     int               // the new jar, once a tab has opened it
}

type luggage struct {
	When time.Time
	Tabs []savedTab
	Jars map[int]*suitcase
}

// HandOver prepares for the restart after an update.
func (a *App) HandOver() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	a.Sweep(time.Now()) // sites the user stays signed in to, as of now
	a.pack(ctx)
	a.saveMu.Lock() // lets what is being written finish
	a.saveMu.Unlock()
	time.AfterFunc(carryFor, func() { a.Secrets.Set(carryName, "") }) // the user chose not to quit
}

// pack writes down the open tabs and their sessions. Call without mu.
func (a *App) pack(ctx context.Context) {
	a.mu.Lock()
	l := luggage{When: time.Now(), Jars: map[int]*suitcase{}}
	lefts := map[int][]*leftRoom{}
	ids := map[int][]int{} // jar → its tabs with a page
	for _, t := range a.tabs {
		if t.Once || privacy.Site(t.URL) == "" {
			continue
		}
		jar := t.container
		if jar == 0 && a.moved[t.from] != nil { // not opened since the last update
			jar = -t.from
			l.Jars[jar] = a.moved[t.from]
		} else if jar != 0 {
			if l.Jars[jar] == nil {
				l.Jars[jar] = &suitcase{Rooms: map[string]room{}, DBs: map[string]string{}, Entered: a.entered[jar]}
			}
			if !t.asleep && t.Err == "" {
				ids[jar] = append(ids[jar], t.ID)
			} else if t.asleep && t.left != nil && t.left.origin != "" {
				lefts[jar] = append(lefts[jar], t.left)
			}
		}
		l.Tabs = append(l.Tabs, savedTab{t.URL, t.Title, t.ID == a.winOf(t).active, t.Group, t.Win, t.Pin, jar})
	}
	a.mu.Unlock()
	if len(l.Tabs) == 0 {
		return
	}
	for jar, c := range l.Jars {
		if jar < 0 {
			continue
		}
		c.Cookies, _ = a.Host.Cookies(ctx, jar)
		add := func(r *leftRoom) {
			if len(r.items) > 0 {
				c.Rooms[r.origin] = r.items
			}
			if r.dbs != "" {
				c.DBs[r.origin] = r.dbs
			}
		}
		for _, r := range lefts[jar] {
			add(r)
		}
		for _, id := range ids[jar] { // these know better
			one, cancel := context.WithTimeout(ctx, 6*time.Second) // a page may hang
			if o, items, dbs, _ := a.readRoom(one, id); o != "" {
				add(&leftRoom{o, items, dbs})
			}
			cancel()
		}
	}
	if b, err := json.Marshal(l); err == nil {
		a.Secrets.Set(carryName, string(b))
	}
}

// unpack takes what an update left and deletes it. Call before the window opens.
func (a *App) unpack() []savedTab {
	a.moved = map[int]*suitcase{}
	if !a.Secrets.Has(carryName) {
		return nil
	}
	raw, err := a.Secrets.Get(carryName)
	a.Secrets.Set(carryName, "")
	var l luggage
	if err != nil || json.Unmarshal([]byte(raw), &l) != nil {
		return nil
	}
	if age := time.Since(l.When); age < 0 || age > carryFor {
		return nil
	}
	for jar, c := range l.Jars {
		if c != nil {
			a.moved[jar] = c
		}
	}
	return l.Tabs
}

// luggageOf is what an update brought for a tab's jar. Call with mu held.
func (a *App) luggageOf(t *tab) *suitcase {
	if c := a.moved[t.from]; c != nil && !t.Once && !slices.Contains(a.behind, t) && (t.container == 0 || t.container == c.box) {
		return c
	}
	return nil
}

// unclaimed drops what was brought for tabs that are gone. Call with mu held.
func (a *App) unclaimed() {
	for jar := range a.moved {
		if !slices.ContainsFunc(a.tabs, func(t *tab) bool { return t.from == jar && !t.Once }) {
			delete(a.moved, jar)
		}
	}
}

// forgetMoved removes one site from what an update brought. Call with mu held.
func (a *App) forgetMoved(site string) {
	for _, t := range a.tabs {
		if t.left != nil && privacy.Site(t.left.origin) == site {
			t.left = nil
		}
	}
	for _, c := range a.moved {
		c.Cookies = slices.DeleteFunc(c.Cookies, func(k platform.Cookie) bool { return len(cookiesOf([]platform.Cookie{k}, site)) > 0 })
		for o := range c.Rooms {
			if privacy.Site(o) == site {
				delete(c.Rooms, o)
			}
		}
		for o := range c.DBs {
			if privacy.Site(o) == site {
				delete(c.DBs, o)
			}
		}
	}
}
