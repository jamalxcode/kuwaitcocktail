// Package bookmarks remembers what the user likes and forgets the rest.
//
// A website visited twice is saved automatically, unused automatic bookmarks
// disappear, and the user can keep, postpone or forget any page. Everything is
// one JSON value that the caller stores encrypted.
package bookmarks

import (
	"encoding/json"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

type Kind string

const (
	Forever Kind = "forever" // until the user removes it
	Later   Kind = "later"   // until it is opened again
	Auto    Kind = "auto"    // until unused for Unused
)

const (
	Unused   = 90 * 24 * time.Hour
	visitGap = 30 * time.Minute // returning sooner is the same visit
)

type Item struct {
	URL     string    `json:"url"`
	Title   string    `json:"title"`
	Site    string    `json:"site"`
	Kind    Kind      `json:"kind"`
	Visits  int       `json:"visits"`
	Created time.Time `json:"created"`
	Last    time.Time `json:"last"`
	Remind  time.Time `json:"remind,omitzero"`
	Folder  string    `json:"folder,omitempty"`
	Order   int       `json:"order,omitempty"` // place chosen by the user; 0 sorts by visits
}

type data struct {
	Items []Item               `json:"items"`
	Seen  map[string]time.Time `json:"seen"`  // sites visited once, by date
	Never []string             `json:"never"` // sites excluded from automatic saving
}

// Book is safe for concurrent use. Changed runs after every change.
type Book struct {
	mu      sync.Mutex
	d       data
	Now     func() time.Time
	Changed func()
}

// Load reads a saved book; "" is an empty one.
func Load(raw string) (*Book, error) {
	b := &Book{Now: time.Now}
	var err error
	if raw != "" {
		err = json.Unmarshal([]byte(raw), &b.d)
	}
	if b.d.Seen == nil {
		b.d.Seen = map[string]time.Time{}
	}
	b.clean()
	return b, err
}

// Save returns the value to store, or "" when there is nothing to remember.
func (b *Book) Save() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.d.Items)+len(b.d.Seen)+len(b.d.Never) == 0 {
		return ""
	}
	s, _ := json.Marshal(b.d)
	return string(s)
}

// change runs f and reports a change if f returns true.
func (b *Book) change(f func() bool) {
	b.mu.Lock()
	ok := f()
	b.mu.Unlock()
	if ok && b.Changed != nil {
		b.Changed()
	}
}

// Key identifies a page regardless of tracking parameters, "www.", a trailing
// slash, http or https, so that no page is saved twice.
func Key(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	q := u.Query()
	for k := range q {
		if l := strings.ToLower(k); strings.HasPrefix(l, "utm_") || tracking[l] {
			q.Del(k)
		}
	}
	k := strings.TrimPrefix(strings.ToLower(u.Host), "www.") + strings.TrimSuffix(u.EscapedPath(), "/")
	if s := q.Encode(); s != "" {
		k += "?" + s
	}
	if f := u.EscapedFragment(); strings.HasPrefix(f, "/") || strings.HasPrefix(f, "!") { // single-page apps
		k += "#" + f
	}
	return k
}

var tracking = map[string]bool{"fbclid": true, "gclid": true, "dclid": true, "msclkid": true, "mc_cid": true, "mc_eid": true, "igshid": true, "yclid": true}

func web(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (b *Book) index(raw string) int {
	k := Key(raw)
	for i, it := range b.d.Items {
		if Key(it.URL) == k {
			return i
		}
	}
	return -1
}

func (b *Book) never(site string) bool {
	for _, s := range b.d.Never {
		if s == site {
			return true
		}
	}
	return false
}

// Visit records that the user spent time on a website. The second visit saves it,
// unless it is saved already or excluded. undo takes the visit back.
func (b *Book) Visit(raw, title string) (undo func()) {
	site := privacy.Site(raw)
	undo = func() {}
	if site == "" {
		return
	}
	b.change(func() bool {
		now, counted, saved := b.Now(), false, false
		before := append([]Item{}, b.d.Items...)
		seen, had := b.d.Seen[site]
		for i := range b.d.Items {
			it := &b.d.Items[i]
			if it.Site != site || it.Kind == Later {
				continue
			}
			saved = true
			if (it.Kind == Auto || Key(it.URL) == Key(raw)) && now.Sub(it.Last) >= visitGap {
				it.Visits++
				it.Last = now
				counted = true
			}
		}
		front := autoItem(raw, title, site, now)
		if !saved && !b.never(site) && b.index(front.URL) < 0 { // the front page may be saved for later
			if had && now.Sub(seen) < visitGap {
				return false
			}
			counted = true
			if !had {
				b.d.Seen[site] = now
			} else {
				delete(b.d.Seen, site)
				b.d.Items = append(b.d.Items, front)
			}
		}
		if counted {
			undo = func() {
				b.change(func() bool {
					b.restore(site, before)
					if had {
						b.d.Seen[site] = seen
					} else {
						delete(b.d.Seen, site)
					}
					return true
				})
			}
		}
		return counted
	})
	return
}

// restore puts one site's visit counts back, keeping unrelated later changes.
func (b *Book) restore(site string, before []Item) {
	old := map[string]Item{}
	for _, it := range before {
		if it.Site == site {
			old[Key(it.URL)] = it
		}
	}
	keep := b.d.Items[:0:0]
	for _, it := range b.d.Items {
		if it.Site == site {
			if o, ok := old[Key(it.URL)]; ok {
				it.Visits, it.Last = o.Visits, o.Last
			} else if it.Kind == Auto {
				continue
			}
		}
		keep = append(keep, it)
	}
	b.d.Items = keep
}

// An automatic bookmark is for the website, so it points at the front page.
func autoItem(raw, title, site string, now time.Time) Item {
	u, _ := url.Parse(raw)
	if strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || title == "" {
		title = site
	}
	return Item{URL: u.Scheme + "://" + u.Host + "/", Title: title, Site: site, Kind: Auto, Visits: 2, Created: now, Last: now}
}

// Keep saves a page as Forever or Later, replacing how it was saved before.
func (b *Book) Keep(raw, title string, k Kind) {
	if !web(raw) {
		return
	}
	b.change(func() bool { b.keep(raw, title, k); return true })
}

func (b *Book) keep(raw, title string, k Kind) *Item {
	now, site := b.Now(), privacy.Site(raw)
	if title == "" {
		title = site
	}
	i := b.index(raw)
	if i < 0 {
		b.d.Items = append(b.d.Items, Item{URL: raw, Site: site, Visits: 1, Created: now, Last: now})
		i = len(b.d.Items) - 1
	}
	it := &b.d.Items[i]
	it.Title, it.Kind = title, k
	return it
}

func (b *Book) Remove(raw string) {
	b.change(func() bool {
		i := b.index(raw)
		if i < 0 {
			return false
		}
		b.d.Items = append(b.d.Items[:i:i], b.d.Items[i+1:]...)
		return true
	})
}

// Opened clears a page that was saved for later. It reports whether it did.
func (b *Book) Opened(raw string) (done bool) {
	b.change(func() bool {
		i := b.index(raw)
		if i < 0 {
			return false
		}
		it := &b.d.Items[i]
		due := !it.Remind.IsZero() && !it.Remind.After(b.Now())
		if it.Kind == Later && (it.Remind.IsZero() || due) { // one with a coming reminder stays until then
			b.d.Items = append(b.d.Items[:i:i], b.d.Items[i+1:]...)
			done = true
		} else if due {
			it.Remind = time.Time{}
			return true
		}
		return done
	})
	return
}

// Remind brings a page back at a time; the zero time cancels. A page that is not
// saved yet is saved for later.
func (b *Book) Remind(raw, title string, at time.Time) {
	if !web(raw) {
		return
	}
	b.change(func() bool {
		i := b.index(raw)
		if i < 0 {
			if at.IsZero() {
				return false
			}
			b.keep(raw, title, Later)
			i = b.index(raw)
		}
		b.d.Items[i].Remind = at
		return true
	})
}

func (b *Book) Due() (out []Item) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, it := range b.d.Items {
		if !it.Remind.IsZero() && !it.Remind.After(b.Now()) {
			out = append(out, it)
		}
	}
	return
}

// SetNever excludes a site from automatic bookmarks, dropping any it has.
func (b *Book) SetNever(site string, on bool) {
	if site == "" {
		return
	}
	b.change(func() bool {
		if b.never(site) == on {
			return false
		}
		if !on {
			b.d.Never = without(b.d.Never, site)
			return true
		}
		b.d.Never = append(b.d.Never, site)
		delete(b.d.Seen, site)
		b.filter(func(it Item) bool { return it.Site != site || it.Kind != Auto })
		return true
	})
}

// Forget removes every trace of a site.
func (b *Book) Forget(site string) {
	b.change(func() bool {
		b.filter(func(it Item) bool { return it.Site != site })
		delete(b.d.Seen, site)
		b.d.Never = without(b.d.Never, site)
		return true
	})
}

// Clear forgets everything.
func (b *Book) Clear() {
	b.change(func() bool {
		b.d = data{Seen: map[string]time.Time{}}
		return true
	})
}

// ForgetVisits drops the list of sites seen only once.
func (b *Book) ForgetVisits() {
	b.change(func() bool {
		n := len(b.d.Seen)
		b.d.Seen = map[string]time.Time{}
		return n > 0
	})
}

// Clean removes automatic bookmarks and first visits unused for 90 days.
func (b *Book) Clean() { b.change(b.clean) }

func (b *Book) clean() bool {
	old := b.Now().Add(-Unused)
	n := len(b.d.Items) + len(b.d.Seen)
	b.filter(func(it Item) bool { return it.Kind != Auto || it.Last.After(old) || !it.Remind.IsZero() })
	for s, t := range b.d.Seen {
		if t.Before(old) {
			delete(b.d.Seen, s)
		}
	}
	return n != len(b.d.Items)+len(b.d.Seen)
}

func (b *Book) filter(keep func(Item) bool) {
	out := b.d.Items[:0:0]
	for _, it := range b.d.Items {
		if keep(it) {
			out = append(out, it)
		}
	}
	b.d.Items = out
}

func without(l []string, s string) []string {
	out := l[:0:0]
	for _, x := range l {
		if x != s {
			out = append(out, x)
		}
	}
	return out
}

// Status is how a page is saved now ("" if it is not) and whether its site is
// excluded. An automatic bookmark counts for every page of its site.
func (b *Book) Status(raw string) (k Kind, remind time.Time, never bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	site := privacy.Site(raw)
	if i := b.index(raw); i >= 0 {
		k, remind = b.d.Items[i].Kind, b.d.Items[i].Remind
	} else {
		for _, it := range b.d.Items {
			if it.Site == site && it.Kind == Auto {
				k = Auto
			}
		}
	}
	return k, remind, b.never(site)
}

// Arrange puts pages in a folder ("" for none) in this order. The rest of the folder
// follows. Filing an automatic bookmark or one for later keeps it for good.
func (b *Book) Arrange(urls []string, folder string) {
	folder = folderName(folder)
	b.change(func() bool {
		n := 0
		place := func(it *Item) { n++; it.Order = n }
		moved := map[int]bool{}
		for _, u := range urls {
			if i := b.index(u); i >= 0 && !moved[i] {
				it := &b.d.Items[i]
				if moved[i] = true; folder != "" && it.Folder != folder {
					it.Kind = Forever
				}
				it.Folder = folder
				place(it)
			}
		}
		if n == 0 {
			return false
		}
		rest := []*Item{}
		for i := range b.d.Items {
			if it := &b.d.Items[i]; !moved[i] && it.Folder == folder && it.Order > 0 {
				rest = append(rest, it)
			}
		}
		sort.SliceStable(rest, func(i, j int) bool { return rest[i].Order < rest[j].Order })
		for _, it := range rest {
			place(it)
		}
		return true
	})
}

// Folder is where a page is filed.
func (b *Book) Folder(raw string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if i := b.index(raw); i >= 0 {
		return b.d.Items[i].Folder
	}
	return ""
}

// RenameFolder gives a folder another name; "" dissolves it and keeps what is inside.
func (b *Book) RenameFolder(old, name string) {
	name = folderName(name)
	b.change(func() bool {
		any := false
		for i := range b.d.Items {
			if it := &b.d.Items[i]; old != "" && it.Folder == old {
				it.Folder, any = name, true
			}
		}
		return any
	})
}

// Rename changes the title of a saved page.
func (b *Book) Rename(raw, title string) {
	b.change(func() bool {
		i := b.index(raw)
		if title = strings.TrimSpace(title); i < 0 || title == "" {
			return false
		}
		b.d.Items[i].Title = title
		return true
	})
}

// Merge adds what another book has and this one lacks, and reports how many pages.
func (b *Book) Merge(raw string) (added int, err error) {
	o, err := Load(raw)
	if err != nil {
		return 0, err
	}
	b.change(func() bool {
		have := b.have()
		for _, it := range o.d.Items {
			if it.Kind == Auto && b.never(it.Site) { // the user said no to these
				continue
			}
			if k := Key(it.URL); web(it.URL) && !have[k] {
				have[k] = true
				b.d.Items = append(b.d.Items, it)
				added++
			}
		}
		for _, s := range o.d.Never {
			if !b.never(s) {
				b.d.Never = append(b.d.Never, s)
			}
		}
		return true
	})
	return
}

// Sites lists the sites the user keeps pages of, and those seen once.
func (b *Book) Sites() (kept, seen []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, it := range b.d.Items {
		kept = append(kept, it.Site)
	}
	for s := range b.d.Seen {
		seen = append(seen, s)
	}
	return
}

// List returns everything saved, in the user's order and then most visited first, and
// the excluded sites.
func (b *Book) List() ([]Item, []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := append([]Item{}, b.d.Items...)
	sort.SliceStable(out, func(i, j int) bool {
		if x, y := out[i].Order, out[j].Order; x != y {
			return x != 0 && (y == 0 || x < y)
		}
		if out[i].Visits != out[j].Visits {
			return out[i].Visits > out[j].Visits
		}
		return out[i].Last.After(out[j].Last)
	})
	return out, append([]string{}, b.d.Never...)
}
