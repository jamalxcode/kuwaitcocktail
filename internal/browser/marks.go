package browser

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/bookmarks"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

const bookName = "bookmarks"

// stay is how long a page must be open to count as a visit, so that redirects
// and mistaken clicks do not.
var stay = 4 * time.Second

// visit is what a tab remembers about its own browsing, in memory only.
type visit struct {
	page  string              // key of the last page that loaded
	site  string              // site the stay timer last ran for
	sites []string            // every site opened here
	undo  map[string][]func() // by site, takes back the visits this tab recorded
	saved []string            // pages saved from here; going back to one is not "opening it again"
}

// marks is the bookmark part of App.
type marks struct {
	Book   *bookmarks.Book
	save   chan struct{}
	locked bool   // the saved file could not be opened; never overwrite it
	warned string // last storage problem shown
	due    string // reminder on screen
}

func (a *App) openBook() {
	raw, err := a.Secrets.Get(bookName)
	book, err2 := bookmarks.Load(raw)
	a.Book, a.save = book, make(chan struct{}, 1)
	a.locked = errors.Join(err, err2) != nil
	old := a.Store.Get().Favorites // saved by version 0.1.2 and earlier, unencrypted
	for _, f := range old {
		book.Keep(f.URL, f.Title, bookmarks.Forever)
	}
	book.Changed = func() { // may run with mu held
		select {
		case a.save <- struct{}{}:
		default:
		}
	}
	go func() {
		for range a.save {
			a.saveBook()
			a.sendBook()
			a.mu.Lock()
			a.push()
			a.mu.Unlock()
		}
	}()
	if len(old) > 0 {
		book.Changed()
	}
}

func (a *App) saveBook() {
	a.mu.Lock()
	locked := a.locked
	a.mu.Unlock()
	msg := ""
	if locked {
		msg = "Your saved bookmarks could not be unlocked, so new ones last only until you quit. Settings has the option to start over."
	} else if err := a.Secrets.Set(bookName, a.Book.Save()); err != nil {
		msg = "Bookmarks could not be encrypted on this Mac, so they last only until you quit."
	} else if len(a.Store.Get().Favorites) > 0 {
		a.Store.Update(func(s *settings.Settings) { s.Favorites = []settings.Favorite{} })
	}
	a.mu.Lock()
	say := msg != "" && msg != a.warned
	a.warned = msg
	a.mu.Unlock()
	if say {
		a.toUI("notice", msg)
	}
}

func (a *App) sendBook() {
	items, never := a.Book.List()
	if items == nil {
		items = []bookmarks.Item{}
	}
	a.mu.Lock()
	stay := slices.Sorted(maps.Keys(a.stays))
	a.mu.Unlock()
	a.toUI("book", map[string]any{"items": items, "never": never, "stay": append([]string{}, stay...)})
	a.saveIcons()
}

func (a *App) deleteBook() {
	a.mu.Lock()
	a.locked = false
	a.mu.Unlock()
	a.Book.Clear()
}

// mark describes how the page in a tab is saved. Call with mu held.
func (a *App) mark(t *tab) map[string]any {
	if t == nil || privacy.Site(t.URL) == "" {
		return nil
	}
	k, remind, never := a.Book.Status(t.URL)
	if t.Once {
		k = "once"
	}
	m := map[string]any{"folder": a.Book.Folder(t.URL), "stay": a.stays[privacy.Site(t.URL)] != nil, "kind": k, "never": never, "site": privacy.Site(t.URL), "tabs": len(a.on(privacy.Site(t.URL)))}
	if !remind.IsZero() {
		m["remind"] = remind
	}
	return m
}

func (a *App) on(site string) (ids []int) {
	for _, t := range a.tabs {
		if site != "" && privacy.Site(t.URL) == site {
			ids = append(ids, t.ID)
		}
	}
	return
}

// track notices pages that finished loading. Call with mu held.
func (a *App) track(t *tab) {
	site := privacy.Site(t.URL)
	if site == "" || t.Err != "" {
		return
	}
	if !slices.Contains(t.sites, site) {
		t.sites = append(t.sites, site)
	}
	if t.Loading || t.pending {
		return
	}
	if !t.Once && a.stays[site] != nil {
		box := t.container
		time.AfterFunc(1500*time.Millisecond, func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			a.capture(ctx, box, site)
			a.captureRoom(ctx, t.ID)
		})
	}
	// What the AI opens for a task says nothing about what the user likes.
	busy, tab := a.Agent.Busy()
	ai := busy && tab == t.ID
	if k := bookmarks.Key(t.URL); k != t.page {
		t.page = k
		if !ai && !slices.Contains(t.saved, k) {
			a.Book.Opened(t.URL)
		}
		if !ai && !t.Once {
			time.AfterFunc(stay, func() {
				a.mu.Lock()
				defer a.mu.Unlock()
				if a.get(t.ID) == t && !t.Once && t.Err == "" && t.page == k && bookmarks.Key(t.URL) == k {
					a.learn(t, false)
					a.remember(t, false)
				}
			})
		}
	}
	if site == t.site {
		return
	}
	t.site = site
	if ai || t.Once {
		return
	}
	time.AfterFunc(stay, func() {
		s := a.Store.Get()
		a.mu.Lock()
		defer a.mu.Unlock()
		// A search engine is used daily anyway; the address bar already leads there.
		if a.get(t.ID) != t || t.Once || t.Err != "" || t.site != site || privacy.Site(t.URL) != site {
			return
		}
		a.learn(t, true)
		if !s.AutoBookmarks || site == privacy.Site(Resolve("a b", s.Search)) {
			return
		}
		if t.undo == nil {
			t.undo = map[string][]func(){}
		}
		t.undo[site] = append(t.undo[site], a.Book.Visit(t.URL, t.Title))
	})
}

// keep saves the page in a tab. Call with mu held.
func (a *App) keep(t *tab, k bookmarks.Kind) {
	t.Once = false
	t.saved = append(t.saved, bookmarks.Key(t.URL))
	a.Book.Keep(t.URL, t.Title, k)
}

// bookCommand handles the bookmark menu, home page and reminders. Call with mu
// held. text is a page address, or empty for the page in the tab.
func (a *App) bookCommand(t *tab, cmd, text string, value json.RawMessage) {
	if cmd == "rebook" { // what was removed last comes back
		if a.bookWas != "" {
			a.Book.Merge(a.bookWas)
			a.bookWas = ""
			go a.sendBook()
			a.push()
		}
		return
	}
	if text == "" && privacy.Site(t.URL) == "" && cmd != "arrangeMarks" && cmd != "folder" {
		return
	}
	switch cmd {
	case "forever":
		a.keep(t, bookmarks.Forever)
	case "later":
		a.keep(t, bookmarks.Later)
	case "once":
		t.Once = true
		if k, _, _ := a.Book.Status(t.URL); k != bookmarks.Auto {
			a.Book.Remove(t.URL)
		}
		for _, u := range t.undo {
			for i := len(u) - 1; i >= 0; i-- {
				u[i]()
			}
		}
		t.undo = nil
	case "forget":
		a.forget(privacy.Site(t.URL))
	case "stay":
		site := privacy.Site(t.URL)
		t.Once = false
		if k, _, _ := a.Book.Status(t.URL); k != bookmarks.Forever {
			a.keep(t, bookmarks.Forever)
		}
		a.stays[site] = []platform.Cookie{}
		box := t.container
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			a.capture(ctx, box, site)
			a.captureRoom(ctx, t.ID)
			a.sendBook()
		}()
	case "unstay": // the sign-in goes the usual way, a few minutes after leaving
		if text == "" {
			text = privacy.Site(t.URL)
		}
		delete(a.stays, text)
		clear(a.public) // jars may still hold that sign-in
		a.saveStays()
		a.saveRooms()
		go a.sendBook()
	case "never", "always":
		site := text
		if site == "" {
			site = privacy.Site(t.URL)
		}
		a.Book.SetNever(site, cmd == "never")
	case "unsave":
		if text == "" {
			text, t.Once = t.URL, false
		}
		a.bookWas = a.Book.Save()
		a.Book.Remove(text)
		a.toUI("undo", map[string]any{"text": "Bookmark removed", "cmd": "rebook"})
	case "remind": // value: days from today, a date, or "" to cancel
		title := ""
		if text == "" {
			text, title = t.URL, t.Title
			t.Once = false
			t.saved = append(t.saved, bookmarks.Key(text))
		}
		at, ok := morning(value, time.Now())
		if !ok {
			a.toUI("notice", "Choose a date from tomorrow on")
			return
		}
		a.Book.Remind(text, title, at)
		if a.due == text {
			a.due = ""
		}
		go a.remind()
	case "arrangeMarks": // text: the folder
		var urls []string
		json.Unmarshal(value, &urls)
		a.Book.Arrange(urls, text)
	case "folder": // the page in the tab, or a saved one in value
		var u string
		if json.Unmarshal(value, &u); u == "" {
			u = t.URL
			if k, _, _ := a.Book.Status(u); k != bookmarks.Forever {
				a.keep(t, bookmarks.Forever)
			}
		}
		a.Book.Arrange([]string{u}, text)
	case "folderName":
		var name string
		json.Unmarshal(value, &name)
		a.Book.RenameFolder(text, name)
	case "renameMark":
		var name string
		json.Unmarshal(value, &name)
		a.Book.Rename(text, name)
	case "openDue":
		a.due = ""
		if privacy.Site(text) != "" {
			a.Book.Opened(text)
			a.open(text, true, a.active)
		}
		go a.remind()
	}
	a.push()
}

// morning turns a number of days or a date into 9:00 that day.
func morning(v json.RawMessage, now time.Time) (time.Time, bool) {
	var days int
	var date string
	if json.Unmarshal(v, &days) == nil && days > 0 {
		return time.Date(now.Year(), now.Month(), now.Day()+days, 9, 0, 0, 0, now.Location()), true
	}
	if json.Unmarshal(v, &date) != nil {
		return time.Time{}, false
	}
	if date == "" {
		return time.Time{}, true
	}
	d, err := time.ParseInLocation("2006-01-02", date, now.Location())
	d = time.Date(d.Year(), d.Month(), d.Day(), 9, 0, 0, 0, now.Location())
	return d, err == nil && d.After(now)
}

// remind shows the first reminder that is due.
func (a *App) remind() {
	due := a.Book.Due()
	a.mu.Lock()
	url := ""
	if len(due) > 0 {
		url = due[0].URL
	}
	same := url == a.due
	a.due = url
	a.mu.Unlock()
	if url != "" {
		a.toUI("due", due[0])
	} else if !same {
		a.toUI("due", nil)
	}
}

// forget removes every trace of a site: bookmarks, visits, its open tabs,
// reopenable tabs, cookies and storage. Call with mu held.
func (a *App) forget(site string) {
	a.habits.Drop(site)
	a.saveStart()
	if site == "" {
		return
	}
	a.dropIcons(site)
	a.forgetRecent(func(p recentPage) bool { return privacy.Site(p.URL) == site })
	if a.stays[site] != nil {
		delete(a.stays, site)
		clear(a.public)
		a.saveStays()
		a.saveRooms()
	}
	a.forgetMoved(site)
	boxes := map[int]bool{}
	for _, t := range a.tabs {
		if t.container != 0 {
			boxes[t.container] = true
		}
		delete(t.undo, site) // undoing must not bring it back
	}
	for _, id := range a.on(site) {
		a.closeTab(id)
	}
	a.closed = slices.DeleteFunc(a.closed, func(u string) bool { return privacy.Site(u) == site })
	a.Book.Forget(site)
	for box := range boxes {
		a.clean(box, []string{site})
	}
	a.toUI("notice", "Forgot "+site)
}

// clean removes the data of sites that no open tab in the jar is on. Call with mu
// held; the work happens in the background.
func (a *App) clean(box int, sites []string) {
	var gone []string
	for _, s := range sites {
		used := false
		for _, t := range a.tabs {
			used = used || t.container == box && privacy.Site(t.URL) == s
		}
		if !used {
			gone = append(gone, s)
		}
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		stored, _ := a.Host.ContainerSites(ctx, box)
		stored = slices.DeleteFunc(stored, func(r string) bool { return !slices.Contains(gone, privacy.Site(r)) })
		if len(stored) > 0 {
			a.Host.RemoveSites(ctx, box, stored)
		}
	}()
}
