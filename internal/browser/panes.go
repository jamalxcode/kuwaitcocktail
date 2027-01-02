package browser

import (
	"math"
	"slices"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

// Arrangements of several tabs in the page area; "one" is the usual single page.
var arrangements = []string{"one", "grid", "cols", "rows", "main"}

const (
	maxPanes = 12
	perLine  = 5 // columns or rows next to each other before a second line begins
)

// split shares n things among lines as evenly as it goes, the fuller ones first.
func split(n, lines int) []int {
	out := make([]int, lines)
	for i := range n {
		out[i%lines]++
	}
	return out
}

// places divides the page area among n tabs, as fractions of it, without leaving a hole.
func places(how string, n int) (out []platform.Rect) {
	fill := func(y, h float64, lines int, n int, down bool) {
		for i, k := range split(n, lines) {
			at, size := y+h*float64(i)/float64(lines), h/float64(lines)
			for j := range k {
				r := platform.Rect{X: float64(j) / float64(k), Y: at, W: 1 / float64(k), H: size}
				if down {
					r = platform.Rect{X: r.Y, Y: r.X, W: r.H, H: r.W}
				}
				out = append(out, r)
			}
		}
	}
	lines := (n + perLine - 1) / perLine
	switch {
	case n < 2 || how == "one":
		fill(0, 1, 1, 1, false)
	case how == "cols":
		fill(0, 1, lines, n, false)
	case how == "rows":
		fill(0, 1, lines, n, true)
	case how == "main": // the first tab is the large one below
		more := (n - 1 + perLine) / (perLine + 1)
		top := 0.35
		if more > 1 {
			top = 0.5
		}
		fill(0, top, more, n-1, false)
		out = append([]platform.Rect{{Y: top, W: 1, H: 1 - top}}, out...)
	default:
		wide := int(math.Ceil(math.Sqrt(float64(n))))
		fill(0, 1, (n+wide-1)/wide, n, false)
	}
	return
}

// arrange decides which tabs are on screen, keeping each where it was when it can.
// Call with mu held.
func (a *App) arrange() {
	if a.Store.Get().TabLayout == "one" {
		a.panes, a.front = []int{a.active}, a.active
		return
	}
	l := a.mine()
	ids := make([]int, len(l))
	for i, t := range l {
		ids[i] = t.ID
	}
	for i, id := range a.panes { // closed tabs leave a place
		if !slices.Contains(ids, id) {
			a.panes[i] = 0
		}
	}
	if !slices.Contains(a.panes, a.active) {
		at := slices.Index(a.panes, 0)
		if at < 0 && len(a.panes) >= maxPanes {
			at = max(0, slices.Index(a.panes, a.front)) // replaces the one in use
		}
		if at < 0 {
			a.panes = append(a.panes, a.active)
		} else {
			a.panes[at] = a.active
		}
	}
	for _, id := range ids {
		if slices.Contains(a.panes, id) {
			continue
		}
		if at := slices.Index(a.panes, 0); at >= 0 {
			a.panes[at] = id
		} else if len(a.panes) < maxPanes {
			a.panes = append(a.panes, id)
		}
	}
	a.panes = slices.DeleteFunc(a.panes, func(id int) bool { return id == 0 })
	a.front = a.active
}

// sortPanes puts the tabs on screen in the order of the tab bar. Call with mu held.
func (a *App) sortPanes() {
	a.arrange()
	at := map[int]int{}
	for i, t := range a.tabs {
		at[t.ID] = i
	}
	slices.SortFunc(a.panes, func(x, y int) int { return at[x] - at[y] })
}

func (a *App) views() []platform.View { return a.viewsOf(a.window) } // call with mu held

func (a *App) viewsOf(w *window) (out []platform.View) {
	if len(w.panes) == 0 {
		return
	}
	for i, r := range places(a.Store.Get().TabLayout, len(w.panes)) {
		out = append(out, platform.View{Tab: w.panes[i], Rect: r})
	}
	return
}

// arrangeAll arranges the tabs of every window the same way. Call with mu held.
func (a *App) arrangeAll(how string) {
	a.Store.Update(func(s *settings.Settings) { s.TabLayout = how })
	for _, w := range a.wins {
		if w.waiting {
			continue
		}
		a.in(w, func() {
			a.sortPanes()
			a.overlay = false
		})
		a.toWin(w.id, "closePanels", nil)
	}
	a.show()
	a.sendSettings()
}

// tile lays the windows themselves out on the screen. Call with mu held.
func (a *App) tile(how string) {
	var ids []int
	for id, w := range a.wins {
		if !w.waiting {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	if how == "one" {
		how = "grid"
	}
	out := make([]platform.View, len(ids))
	for i, r := range places(how, len(ids)) {
		out[i] = platform.View{Tab: ids[i], Rect: r}
	}
	a.Host.Tile(out)
}
