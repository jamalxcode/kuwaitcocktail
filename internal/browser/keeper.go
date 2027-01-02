package browser

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// keeper holds what the user chose to keep between launches besides bookmarks:
// sign-ins of chosen sites, and open tabs. Both are encrypted.
type keeper struct {
	stays    map[string][]platform.Cookie // site → its cookies; the user stays signed in there
	public   map[int]bool                 // jars opened by the AI in which nobody has signed in
	tabsSent string                       // last list of tabs written
	last     map[int]string               // jar → kept site its last tab was on
	moved    map[int]*suitcase            // what an update brought along, by the jar it was in
	entered  map[int]bool                 // jars in which the user typed a password or code
	acc      accounts

	capMu  sync.Mutex // one capture at a time
	saveMu sync.Mutex
	shut   map[string]bool // files that could not be opened; never overwritten
}

type savedTab struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	On    bool   `json:"on,omitempty"`
	Group string `json:"group,omitempty"`
	Win   int    `json:"win,omitempty"`
	Pin   bool   `json:"pin,omitempty"`
	Jar   int    `json:"jar,omitempty"` // only across an update
}

const staysName, tabsName = "signins", "tabs"

func (a *App) openKeeper() {
	a.entered, a.acc = map[int]bool{}, newAccounts()
	a.stays, a.public, a.shut = map[string][]platform.Cookie{}, map[int]bool{}, map[string]bool{}
	load := func(name string, v any) {
		raw, err := a.Secrets.Get(name)
		if err == nil && raw != "" {
			err = json.Unmarshal([]byte(raw), v)
		}
		if err != nil && name == staysName { // losing the tab list is no harm
			a.shut[name] = true
		}
	}
	load(staysName, &a.stays)
	a.openRooms()
	a.openStaying()
	if a.stays == nil {
		a.stays = map[string][]platform.Cookie{}
	}
	tabs := a.unpack()
	if len(tabs) == 0 {
		if !a.Store.Get().ReopenTabs {
			return
		}
		load(tabsName, &tabs)
	}
	var open []*tab
	wins := map[int]*window{} // the first takes the window that opens anyway
	for _, s := range tabs {
		if u, err := url.Parse(s.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			continue
		}
		a.nextTab++
		w := wins[s.Win]
		if w == nil {
			if w = a.window; len(wins) > 0 {
				w = a.addWindow()
				w.waiting = true
			} else {
				w.active = 0
			}
			wins[s.Win] = w
		}
		open = append(open, &tab{ID: a.nextTab, URL: s.URL, Title: s.Title, Group: s.Group, Win: w.id, Pin: s.Pin, from: s.Jar}) // loads when first shown
		if s.On || w.active == 0 {
			w.active = a.nextTab
		}
	}
	if len(open) > 0 {
		a.tabs = open
	}
}

// persist encrypts a value in the background. value runs at that moment, so the
// latest state wins whatever order the writes happen in.
func (a *App) persist(name string, value func() string) {
	a.writing.Add(1)
	go func() {
		defer a.writing.Add(-1)
		a.saveMu.Lock()
		defer a.saveMu.Unlock()
		v := value()
		note := func(bad bool) { // for the key in the address bar
			if name == staysName || name == roomsName {
				a.mu.Lock()
				if a.unsaved != bad {
					a.unsaved = bad
					a.push()
				}
				a.mu.Unlock()
			}
		}
		if a.shut[name] && v != "" {
			note(true)
			a.toUI("notice", tip("bad lock", "Something saved earlier could not be opened, so this is only kept until you quit. Erase everything to start over."))
			return
		}
		err := a.Secrets.Set(name, v)
		note(err != nil)
		if err != nil {
			a.toUI("notice", tip("bad lock", "This could not be encrypted on this Mac, so it is only kept until you quit."))
		} else if v == "" {
			delete(a.shut, name)
		}
	}()
}

func (a *App) saveStays() {
	a.persist(staysName, func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		if len(a.stays) == 0 {
			return ""
		}
		b, _ := json.Marshal(a.stays)
		return string(b)
	})
}

// keepTabs saves the open tabs if the user wants them back. Call with mu held.
func (a *App) keepTabs() {
	now := ""
	if a.Store.Get().ReopenTabs {
		var l []savedTab
		for _, t := range a.tabs {
			if !t.Once && privacy.Site(t.URL) != "" && len(l) < 100 {
				l = append(l, savedTab{t.URL, t.Title, t.ID == a.winOf(t).active, t.Group, t.Win, t.Pin, 0})
			}
		}
		if len(l) > 0 {
			b, _ := json.Marshal(l)
			now = string(b)
		}
	}
	if now == a.tabsSent && (now != "" || !a.Secrets.Has(tabsName)) {
		return
	}
	a.tabsSent = now
	a.persist(tabsName, func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.tabsSent
	})
}

func cookiesOf(all []platform.Cookie, site string) []platform.Cookie {
	out := []platform.Cookie{}
	for _, c := range all {
		if privacy.Site(strings.TrimPrefix(c.Domain, ".")) == site {
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(x, y platform.Cookie) int {
		return strings.Compare(x.Domain+x.Path+" "+x.Name, y.Domain+y.Path+" "+y.Name)
	})
	return out
}

// capture remembers a kept site's cookies from a jar where it is in use, and
// brings every other jar up to date, since sites replace them as they go.
func (a *App) capture(ctx context.Context, box int, site string) {
	a.capMu.Lock()
	defer a.capMu.Unlock()
	a.mu.Lock()
	kept := a.stays[site]
	others := map[int]bool{}
	for _, t := range a.tabs {
		if t.container == box && t.Once {
			kept = nil
		}
		if t.container != 0 && t.container != box && !t.Once {
			others[t.container] = true
		}
	}
	if a.outdated(box, site) {
		kept = nil
	}
	a.mu.Unlock()
	if kept == nil {
		return
	}
	all, err := a.Host.Cookies(ctx, box)
	now := cookiesOf(all, site)
	if err != nil || slices.Equal(now, kept) {
		return
	}
	if len(now) == 0 && !a.onIn(box, site) { // it was never open here
		return
	}
	a.mu.Lock()
	if a.stays[site] == nil { // turned off in the meantime
		a.mu.Unlock()
		return
	}
	a.stays[site], a.acc.kept[site] = now, a.acc.from[boxed{box, site}]
	a.mu.Unlock()
	a.saveStays()
	for o := range others {
		a.mu.Lock()
		ok := a.takes(o, box, site)
		a.mu.Unlock()
		if !ok {
			continue
		}
		if old, err := a.Host.Cookies(ctx, o); err == nil {
			a.Host.SetCookies(ctx, o, cookiesOf(old, site), now)
		}
	}
}

// signIn fills a new jar with the sign-ins the user keeps, then opens the page.
// Call with mu held.
func (a *App) signIn(t *tab, url string) {
	var set []platform.Cookie
	for s, c := range a.stays {
		set = append(set, c...)
		a.acc.from[boxed{t.container, s}] = max(1, a.acc.kept[s])
	}
	if c := a.luggageOf(t); c != nil { // the latest, so it goes last
		set = append(set, c.Cookies...)
		c.Cookies = nil
	}
	box := t.container
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		a.Host.SetCookies(ctx, box, nil, set)
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.get(t.ID) == t && t.URL == url {
			a.Host.Navigate(t.ID, url)
		}
	}()
}

// leaving notes that a tab is closing, so a kept site's latest cookies are read
// before its jar goes. Call with mu held.
func (a *App) leaving(t *tab) {
	if site := privacy.Site(t.web); a.stays[site] != nil {
		if a.last == nil {
			a.last = map[int]string{}
		}
		a.last[t.container] = site
	}
}

// drop discards a jar. Call with mu held.
func (a *App) drop(box int) {
	site := a.last[box]
	delete(a.last, box)
	if site == "" {
		a.Host.DropContainer(box)
		return
	}
	a.writing.Add(1)
	go func() {
		defer a.writing.Add(-1)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		a.capture(ctx, box, site)
		a.Host.DropContainer(box)
	}()
}

// onIn reports whether a tab of a jar is on a site.
func (a *App) onIn(box int, site string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.ContainsFunc(a.tabs, func(t *tab) bool { return t.container == box && privacy.Site(t.web) == site }) || a.last[box] == site
}
