package start

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// The user's own arrangement of the start page.

type Shelf struct {
	Name  string `json:"name"`
	Sites []Link `json:"sites"`
}

const mostPins, mostShelves, mostOnShelf = 24, 20, 40

func ok(l Link) bool {
	return privacy.Site(l.URL) != "" && (strings.HasPrefix(l.URL, "https://") || strings.HasPrefix(l.URL, "http://"))
}

func short(s string, n int) string {
	if r := []rune(strings.TrimSpace(s)); len(r) > n {
		return string(r[:n])
	}
	return strings.TrimSpace(s)
}

// Pin keeps a site in front, or lets go of it. Before places it ahead of another.
func (u *Use) Pin(l Link, on bool, before string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	k := privacy.Site(l.URL)
	if i := slices.IndexFunc(u.d.Pins, func(x Link) bool { return privacy.Site(x.URL) == k }); i >= 0 {
		if l.Name == "" {
			l.Name = u.d.Pins[i].Name
		}
		u.d.Pins = slices.Delete(u.d.Pins, i, i+1)
	}
	if !on || !ok(l) || len(u.d.Pins) >= mostPins {
		return
	}
	if l.Name = short(l.Name, 80); l.Name == "" {
		l.Name = k
	}
	at := slices.IndexFunc(u.d.Pins, func(x Link) bool { return before != "" && privacy.Site(x.URL) == privacy.Site(before) })
	if at < 0 {
		at = len(u.d.Pins)
	}
	u.d.Pins = slices.Insert(u.d.Pins, at, l)
	u.d.Hidden = slices.DeleteFunc(u.d.Hidden, func(s string) bool { return s == k })
}

func (u *Use) Pins() []Link {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]Link{}, u.d.Pins...)
}

func (u *Use) Own() []Shelf {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := []Shelf{}
	for _, s := range u.d.Own {
		out = append(out, Shelf{s.Name, append([]Link{}, s.Sites...)})
	}
	return out
}

// SetOwn renames, fills, creates or, without sites and a new name, removes a shelf.
func (u *Use) SetOwn(name string, to *Shelf) {
	u.mu.Lock()
	defer u.mu.Unlock()
	i := slices.IndexFunc(u.d.Own, func(s Shelf) bool { return s.Name == name })
	if to == nil {
		if i >= 0 {
			u.d.Own = slices.Delete(u.d.Own, i, i+1)
		}
		return
	}
	n := Shelf{Name: short(to.Name, 60), Sites: []Link{}}
	for _, l := range to.Sites {
		if l.Name = short(l.Name, 80); ok(l) && len(n.Sites) < mostOnShelf {
			if l.Name == "" {
				l.Name = privacy.Site(l.URL)
			}
			n.Sites = append(n.Sites, l)
		}
	}
	if n.Name == "" || slices.ContainsFunc(u.d.Own, func(s Shelf) bool { return s.Name == n.Name && n.Name != name }) {
		return
	}
	if i >= 0 {
		u.d.Own[i] = n
	} else if len(u.d.Own) < mostShelves {
		u.d.Own = append(u.d.Own, n)
	}
}

func (u *Use) Order() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string{}, u.d.Order...)
}

func (u *Use) SetOrder(l []string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(l) <= 100 {
		u.d.Order = l
	}
}

// Merge adds what a backup holds. What is here already wins, except for the order.
func (u *Use) Merge(raw string) {
	var d data
	if raw == "" || json.Unmarshal([]byte(raw), &d) != nil {
		return
	}
	for _, l := range d.Pins {
		if !slices.ContainsFunc(u.Pins(), func(x Link) bool { return privacy.Site(x.URL) == privacy.Site(l.URL) }) {
			u.Pin(l, true, "")
		}
	}
	for _, s := range d.Own {
		if !slices.ContainsFunc(u.Own(), func(x Shelf) bool { return x.Name == s.Name }) {
			u.SetOwn("", &s)
		}
	}
	for _, f := range d.Feeds {
		if strings.HasPrefix(f, "https://") && !privacy.Local(f) {
			u.SetFeed(f, true)
		}
	}
	if n := u.Note(); strings.TrimSpace(n) == "" {
		u.SetNote(d.Note)
	} else if d.Note != "" && !strings.Contains(n, d.Note) {
		u.SetNote(n + "\n\n" + d.Note)
	}
	for n, l := range d.Layouts {
		u.SetLayout(n, &l)
	}
	u.Choose(d.Layout)
	for _, t := range d.Tasks {
		if t.Done.IsZero() && !slices.ContainsFunc(u.Tasks(), func(x Task) bool { return x.Text == t.Text }) {
			u.AddTask(t.Text)
		}
	}
	for _, x := range d.Days {
		u.AddDay(x.Name, x.Date)
	}
	for _, c := range d.Clocks {
		u.SetClock(c, true)
	}
	for _, s := range d.Symbols {
		u.SetSymbol(s, true)
	}
	for s, k := range d.Moved {
		u.Move("https://"+s+"/", k)
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(d.Order) > 0 {
		u.d.Order = d.Order
	}
	for k, s := range d.Sites {
		if s.Score > u.d.Sites[k].Score && ok(Link{URL: s.URL}) {
			u.d.Sites[k] = s
		}
	}
	for k, w := range d.Words {
		if w.Score > u.d.Words[k].Score {
			u.d.Words[k] = w
		}
	}
	for _, s := range d.Hidden {
		if !slices.Contains(u.d.Hidden, s) {
			u.d.Hidden = append(u.d.Hidden, s)
		}
	}
	for _, s := range d.Muted {
		if !slices.Contains(u.d.Muted, s) {
			u.d.Muted = append(u.d.Muted, s)
		}
	}
	u.d.Seeded = u.d.Seeded || d.Seeded
}
