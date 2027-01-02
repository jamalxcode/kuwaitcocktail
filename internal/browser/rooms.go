package browser

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/page"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Many sites keep a sign-in in the browser's storage rather than in a cookie. For the
// sites the user chose to stay signed in to, that is kept too: encrypted, and put back
// before the first page of a new session runs.

type room map[string]string // what one origin stores

// rooms is guarded by App.mu.
type rooms struct {
	kept map[string]room         // origin →
	dbs  map[string]string       // origin → its databases (IndexedDB), as page.js packs them
	put  map[int]map[string]bool // jar → origins that have been open there, which must not be filled again
}

const roomsName, basesName = "storage", "databases"

func (a *App) openRooms() {
	a.rooms = rooms{map[string]room{}, map[string]string{}, map[int]map[string]bool{}}
	for name, v := range map[string]any{roomsName: &a.rooms.kept, basesName: &a.rooms.dbs} {
		raw, err := a.Secrets.Get(name)
		if err == nil && raw != "" {
			err = json.Unmarshal([]byte(raw), v)
		}
		if err != nil {
			a.shut[name] = true
		}
	}
	if a.rooms.dbs == nil {
		a.rooms.dbs = map[string]string{}
	}
	if a.rooms.kept == nil {
		a.rooms.kept = map[string]room{}
	}
}

func (a *App) saveRooms() {
	a.persist(roomsName, func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		for o := range a.rooms.kept { // only while the user stays signed in there
			if a.stays[privacy.Site(o)] == nil {
				delete(a.rooms.kept, o)
			}
		}
		if len(a.rooms.kept) == 0 {
			return ""
		}
		b, _ := json.Marshal(a.rooms.kept)
		return string(b)
	})
	a.persist(basesName, func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		maps.DeleteFunc(a.rooms.dbs, func(o, _ string) bool { return a.stays[privacy.Site(o)] == nil })
		if len(a.rooms.dbs) == 0 {
			return ""
		}
		b, _ := json.Marshal(a.rooms.dbs)
		return string(b)
	})
}

// furnish has a tab fill the storage of kept sites that are new to its jar. Call with
// mu held, after OpenTab.
func (a *App) furnish(t *tab) {
	fill, dbs := map[string]room{}, map[string]json.RawMessage{}
	now := func(o string, size int) bool { return size < bulky || o == t.heading }
	if !t.Once && !slices.Contains(a.behind, t) {
		for o, r := range a.rooms.kept {
			if len(r) > 0 && a.stays[privacy.Site(o)] != nil && !a.rooms.put[t.container][o] {
				fill[o] = r
			}
		}
		if c := a.luggageOf(t); c != nil {
			for o, r := range c.Rooms {
				if !a.rooms.put[t.container][o] {
					fill[o] = r
				}
			}
			for o, s := range c.DBs {
				if !a.rooms.put[t.container][o] && now(o, len(s)) {
					dbs[o] = json.RawMessage(s)
				}
			}
		}
		for o, s := range a.rooms.dbs {
			if a.stays[privacy.Site(o)] != nil && !a.rooms.put[t.container][o] && dbs[o] == nil && now(o, len(s)) {
				dbs[o] = json.RawMessage(s)
			}
		}
	}
	if len(fill)+len(dbs) == 0 {
		if t.filled {
			t.filled = false
			a.Host.Seed(t.ID, "")
		}
		return
	}
	t.filled = true
	b, _ := json.Marshal(fill)
	d, err := json.Marshal(dbs)
	if err != nil {
		d = []byte("{}")
	}
	a.Host.Seed(t.ID, `(()=>{const r=(`+string(b)+`)[location.origin];try{if(r&&!localStorage.length)for(const k in r)localStorage.setItem(k,r[k])}catch{}})();`+page.Refill+`(`+string(d)+`)`)
}

// bulky databases are given to a page only once it is on its way to their site, as every
// page of the tab would have to read past them.
const bulky = 200_000

// headsFor notes where a tab is going. Call with mu held, before the page may open.
func (a *App) headsFor(t *tab, o string) {
	was := t.heading
	t.heading = o
	big := func(o string) bool {
		c := a.luggageOf(t)
		return o != "" && (len(a.rooms.dbs[o]) >= bulky || c != nil && len(c.DBs[o]) >= bulky)
	}
	if t.container != 0 && was != o && (big(o) || big(was)) {
		a.furnish(t)
	}
}

// moved in: an origin has opened in a jar. Call with mu held.
func (a *App) movedIn(t *tab, url string) {
	o := origin(url)
	if t.container == 0 || o == "" || a.rooms.put[t.container][o] {
		return
	}
	if a.rooms.put[t.container] == nil {
		a.rooms.put[t.container] = map[string]bool{}
	}
	a.rooms.put[t.container][o] = true
	c := a.luggageOf(t)
	if a.rooms.kept[o] != nil || a.rooms.dbs[o] != "" || c != nil && (c.Rooms[o] != nil || c.DBs[o] != "") {
		for _, x := range a.tabs {
			if x.container == t.container && x.filled {
				a.furnish(x)
			}
		}
	}
}

func origin(raw string) string {
	s, rest, ok := strings.Cut(raw, "://")
	if !ok || s != "http" && s != "https" {
		return ""
	}
	h, _, _ := strings.Cut(rest, "/")
	h, _, _ = strings.Cut(h, "?")
	h, _, _ = strings.Cut(h, "#")
	return s + "://" + h
}

// readRoom asks a page what its origin stores. known is false if its databases could not be
// read.
func (a *App) readRoom(ctx context.Context, id int) (o string, items room, dbs string, known bool) {
	s, err := a.Host.Call(ctx, id, 0, "storage", map[string]any{})
	var r struct {
		Origin string
		Items  room
	}
	if err != nil || json.Unmarshal([]byte(s), &r) != nil || r.Items == nil {
		return
	}
	var d struct {
		Origin string
		List   json.RawMessage
	}
	s, err = a.Host.Call(ctx, id, 0, "databases", map[string]any{})
	if err == nil && json.Unmarshal([]byte(s), &d) == nil && d.Origin == r.Origin && len(d.List) > 0 && d.List[0] == '[' {
		known = true
		if dbs = string(d.List); dbs == "[]" {
			dbs = ""
		}
	}
	return r.Origin, r.Items, dbs, known
}

// leftRoom is what a page stored, read before it was closed.
type leftRoom struct {
	origin string
	items  room
	dbs    string
}

// gave follows what a site does with a file the user gave it. If it is then storing more in
// the browser, such as a list of feeds or a project, that may be the only copy: a site without
// accounts has nowhere else to put it. So it is kept like a sign-in, and a box says so.
func (a *App) gave(id int) {
	size := func() (string, int) {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		o, items, dbs, _ := a.readRoom(ctx, id)
		n := len(dbs)
		for k, v := range items {
			n += len(k) + len(v)
		}
		return o, n
	}
	was, before := size()
	for _, wait := range []int{2, 4, 9, 15, 30} {
		time.Sleep(time.Duration(wait) * time.Second)
		o, now := size()
		if o == "" || o != was {
			return
		}
		if now > before+300 {
			a.mu.Lock()
			if t := a.get(id); t != nil && origin(t.web) == o {
				a.keepGiven(t)
			}
			a.mu.Unlock()
			return
		}
	}
}

// keepGiven keeps what a site stores, unless the user said no to it. Call with mu held.
func (a *App) keepGiven(t *tab) {
	site, how := privacy.Site(t.web), a.Store.Get().StayIn
	if site == "" || t.Once || t.Ask != nil || how == "off" || a.not[site] || a.stays[site] != nil {
		return
	}
	q := &stayAsk{Site: site, File: true, all: []string{site}, Kept: how != "ask" && !agent.Bank(t.web)}
	if q.Kept {
		a.stayAt(t, q.all)
	}
	t.Ask = q
	a.push()
}

// captureRoom remembers the storage of a kept site that is open in a tab.
func (a *App) captureRoom(ctx context.Context, id int) {
	a.mu.Lock()
	t := a.get(id)
	ok := t != nil && !t.asleep && !t.Once && t.container != 0 && t.Err == "" && !slices.Contains(a.behind, t) && a.stays[privacy.Site(t.web)] != nil && a.rooms.put[t.container][origin(t.web)]
	a.mu.Unlock()
	if !ok {
		return
	}
	began := time.Now()
	o, items, dbs, known := a.readRoom(ctx, id)
	a.mu.Lock()
	t.look = time.Now().Add(30 * time.Since(began)) // large ones less often
	a.mu.Unlock()
	if o == "" {
		return
	}
	a.mu.Lock()
	changed := false
	if a.stays[privacy.Site(o)] != nil {
		if !maps.Equal(a.rooms.kept[o], items) {
			a.rooms.kept[o], changed = items, true
		}
		if known && a.rooms.dbs[o] != dbs {
			changed = true
			if a.rooms.dbs[o] = dbs; dbs == "" {
				delete(a.rooms.dbs, o)
			}
		}
	}
	a.mu.Unlock()
	if changed {
		a.saveRooms()
	}
}

// keepRooms looks at every open page of a kept site.
func (a *App) keepRooms() {
	a.mu.Lock()
	var l []int
	for _, t := range a.tabs {
		if a.stays[privacy.Site(t.web)] != nil && time.Now().After(t.look) {
			l = append(l, t.ID)
		}
	}
	a.mu.Unlock()
	for _, id := range l {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		a.captureRoom(ctx, id)
		cancel()
	}
}

// ---- sleeping tabs

// Doze closes the pages of tabs nobody has looked at for a while. The tab, its session
// and its history stay, and its page opens again when the user comes back.
func (a *App) Doze(now time.Time) {
	wait := time.Duration(a.Store.Get().SleepMinutes) * time.Minute
	busy, working := a.Agent.Busy()
	var l []*tab
	a.mu.Lock()
	for _, t := range a.tabs {
		if t.seen.IsZero() {
			t.seen = now
		}
	}
	for _, w := range a.wins {
		for _, v := range a.viewsOf(w) {
			if t := a.get(v.Tab); t != nil {
				t.seen = now
			}
		}
		if t := a.get(w.active); t != nil {
			t.seen = now
		}
	}
	going := false // a download may belong to its page
	for _, d := range a.loads {
		going = going || strings.Contains(string(d), `"state":"going"`)
	}
	for _, t := range a.tabs {
		if wait > 0 && !going && now.Sub(t.seen) >= wait && t.container != 0 && !t.asleep && t.Term == "" && !t.Once && !t.Loading && !t.pending && t.Err == "" && t.dialog == "" &&
			t.ID != a.floating && !(busy && t.ID == working) && (a.playing == nil || a.playing.tab != t.ID) && (a.rec == nil || a.rec.tab != t.ID) {
			l = append(l, t)
		}
	}
	a.mu.Unlock()
	for _, t := range l {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		a.captureRoom(ctx, t.ID)
		left := &leftRoom{} // for an update, which cannot ask a page that is closed
		left.origin, left.items, left.dbs, _ = a.readRoom(ctx, t.ID)
		if a.idle(ctx, t.ID) {
			snap, _ := a.Host.Screenshot(ctx, t.ID)
			a.mu.Lock()
			if a.get(t.ID) == t && now.Sub(t.seen) >= wait && !t.asleep {
				a.mu.Unlock()
				ok, _ := a.Host.Sleep(ctx, t.ID)
				a.mu.Lock()
				if t.asleep = ok; ok {
					t.left, t.snap = left, snap
				}
				a.show() // in case the user came back just now
			}
			a.mu.Unlock()
		}
		cancel()
	}
}

// idle reports whether closing a page would lose nothing.
func (a *App) idle(ctx context.Context, id int) bool {
	f, _ := a.Host.Frames(ctx, id)
	for _, x := range append([]int{0}, f...) {
		if s, err := a.Host.Call(ctx, id, x, "busy", map[string]any{}); s != `""` && (x == 0 || err == nil) {
			return false
		}
	}
	return true
}

// wake opens the page of a sleeping tab again. Call with mu held.
func (a *App) wake(t *tab) {
	s := a.Store.Get()
	a.Host.OpenTab(t.ID, t.container, s.BlockTrackers, s.FraudWarnings)
	t.asleep, t.Loading, t.filled, t.left, t.snap, t.seen = false, true, false, nil, nil, time.Now()
	a.furnish(t)
	a.Host.Wake(t.ID, t.URL)
}
