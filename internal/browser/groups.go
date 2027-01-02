package browser

import (
	"slices"
	"strings"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Tabs of one group stand next to each other. A group is only a name on its tabs, so it
// is gone when its last tab is.

const aiGroup = "✦ " // starts the name of a group made by the assistant

// gather brings the tabs of each group together, where the first of them is. Call with
// mu held.
func (a *App) gather() {
	type key struct {
		win  int
		name string
	}
	out, done := make([]*tab, 0, len(a.tabs)), map[key]bool{}
	for _, t := range a.tabs {
		k := key{t.Win, t.Group}
		if t.Group == "" {
			out = append(out, t)
		} else if !done[k] {
			done[k] = true
			for _, o := range a.tabs {
				if (key{o.Win, o.Group}) == k {
					out = append(out, o)
				}
			}
		}
	}
	slices.SortStableFunc(out, func(x, y *tab) int { // pinned ones first
		return map[bool]int{true: 1}[y.Pin] - map[bool]int{true: 1}[x.Pin]
	})
	a.tabs = out
}

func groupName(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 28 {
		s = strings.TrimSpace(string(r[:27])) + "…"
	}
	return s
}

// move puts a tab at a place among the tabs of its window. It joins a group when put
// inside one, and leaves its own when taken out of it. Call with mu held.
func (a *App) move(t *tab, to int) {
	l := a.tabsOf(a.winOf(t))
	from := slices.Index(l, t)
	if from < 0 || to < 0 || to >= len(l) {
		return
	}
	l = slices.Insert(slices.Delete(slices.Clone(l), from, from+1), to, t)
	group := func(i int) string {
		if i < 0 || i >= len(l) {
			return ""
		}
		return l[i].Group
	}
	before, after := group(to-1), group(to+1)
	if before == after || t.Group != before && t.Group != after {
		if before != after {
			before = ""
		}
		if before != "" || slices.ContainsFunc(l, func(o *tab) bool { return o != t && o.Group == t.Group }) {
			t.Group = before
		}
	}
	rest := slices.DeleteFunc(slices.Clone(a.tabs), func(o *tab) bool { return o.Win == t.Win })
	a.tabs = append(rest, l...)
	a.gather()
}

// groupCommand handles the menu of tabs and groups. Call with mu held.
func (a *App) groupCommand(t *tab, cmd, text string, value string) bool {
	l := a.mine()
	switch cmd {
	case "group": // "" takes the tab out
		t.Group, t.Pin = groupName(text), false
	case "groupName":
		for _, o := range l {
			if o.Group == text {
				o.Group = groupName(value)
			}
		}
	case "pin":
		if t.Pin = !t.Pin; t.Pin {
			a.chime("pin")
			t.Group = ""
		}
	case "dup":
		if t.Term == "" && t.URL != "" {
			a.openIn(t.URL, true, t.ID, t.Once)
		}
		return true
	case "groupSites": // one group for each site that has several tabs
		n := map[string]int{}
		for _, o := range l {
			n[siteName(o)]++
		}
		for _, o := range l {
			if s := siteName(o); o.Group == "" && !o.Pin && s != "" && n[s] > 1 {
				o.Group = groupName(s)
			}
		}
	case "detach":
		a.detach(t)
		return true
	default:
		return false
	}
	a.gather()
	a.sortPanes()
	a.show()
	return true
}

// siteName is what the tabs of one site are grouped under.
func siteName(t *tab) string {
	s, _, _ := strings.Cut(privacy.Site(t.URL), ":")
	return strings.TrimPrefix(s, "www.")
}
