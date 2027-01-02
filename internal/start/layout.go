package start

import (
	"maps"
	"slices"
	"strings"
)

// Place is where a widget of the start page stands: its column of three, how many columns
// it takes, and its height in points if the user chose one.
type Place struct {
	ID   string `json:"id"`
	Col  int    `json:"col"`
	Wide int    `json:"wide"`
	High int    `json:"high,omitempty"`
	Fold bool   `json:"fold,omitempty"`
	Off  bool   `json:"off,omitempty"`
}

// Layout is one arrangement. What the widgets hold is not part of it, so changing the
// layout loses nothing.
type Layout struct {
	Places []Place `json:"places"`
	Locked bool    `json:"locked,omitempty"`
}

// Layouts are the ones to choose from, in order.
var Layouts = []string{"Work", "Leisure", "Minimal", "Custom"}

// Widgets are all there are, besides the shelves of the user's own.
var Widgets = []string{"news", "note", "market", "today", "explore", "ai", "cont", "kinds", "pray", "marks", "count", "clock"}

func plan(s string) (l Layout) {
	on := map[string]bool{}
	for _, p := range strings.Fields(s) { // name:column:width
		f := strings.Split(p, ":")
		l.Places = append(l.Places, Place{ID: f[0], Col: int(f[1][0] - '0'), Wide: int(f[2][0] - '0')})
		on[f[0]] = true
	}
	for _, w := range Widgets {
		if !on[w] {
			l.Places = append(l.Places, Place{ID: w, Wide: 1, Off: true})
		}
	}
	return
}

var presets = map[string]Layout{
	"Work":    plan("today:0:1 note:1:1 cont:2:1 news:0:1 ai:1:1 market:2:1 kinds:0:3"),
	"Leisure": plan("explore:0:1 news:1:1 pray:2:1 cont:2:1 marks:2:1 kinds:0:3"),
	"Minimal": plan("today:0:1 note:1:1 cont:2:1"),
	"Custom":  plan("news:0:1 note:1:1 market:2:1 today:1:1 explore:2:1 ai:1:1 cont:0:1 pray:1:1 marks:2:1 kinds:0:3"),
}

// Layout returns the one in use. off are parts hidden before there were layouts.
func (u *Use) Layout(off map[string]bool) (name string, l Layout) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if name = u.d.Layout; !slices.Contains(Layouts, name) {
		name = "Custom"
	}
	if was, ok := u.d.Layouts[name]; ok {
		l = Layout{slices.Clone(was.Places), was.Locked}
		for _, w := range Widgets { // some came after it was saved
			if !slices.ContainsFunc(l.Places, func(p Place) bool { return p.ID == w }) {
				l.Places = append(l.Places, Place{ID: w, Wide: 1, Off: true})
			}
		}
		return
	}
	l = Layout{Places: slices.Clone(presets[name].Places)}
	if name == "Custom" {
		for i, p := range l.Places {
			if off[map[string]string{"kinds": "shelves"}[p.ID]] || off[p.ID] {
				l.Places[i].Off = true
			}
		}
	}
	return
}

// Choose changes to another layout.
func (u *Use) Choose(name string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if slices.Contains(Layouts, name) {
		u.d.Layout = name
	}
}

// SetLayout keeps an arrangement under a name, or with nil goes back to how it came.
func (u *Use) SetLayout(name string, l *Layout) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if !slices.Contains(Layouts, name) {
		return
	}
	u.d.Layouts = maps.Clone(u.d.Layouts)
	if u.d.Layouts == nil {
		u.d.Layouts = map[string]Layout{}
	}
	if l == nil {
		delete(u.d.Layouts, name)
		return
	}
	n, seen := Layout{Locked: l.Locked}, map[string]bool{}
	for _, p := range l.Places {
		if p.ID == "" || len(p.ID) > 80 || seen[p.ID] || len(n.Places) >= 60 {
			continue
		}
		seen[p.ID] = true
		p.Col, p.Wide = min(max(p.Col, 0), 2), min(max(p.Wide, 1), 3)
		if p.High != 0 {
			p.High = min(max(p.High, 90), 1600)
		}
		n.Places = append(n.Places, p)
	}
	u.d.Layouts[name] = n
}
