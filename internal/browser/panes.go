package browser

import (
	"slices"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
)

// Arrangements of up to four tabs in the page area; "one" is the usual single page.
var arrangements = []string{"one", "grid", "cols", "rows", "main"}

const maxPanes = 4

// places divides the page area among n tabs, as fractions of it. With fewer than four
// tabs the same arrangement fills the area without leaving a hole.
func places(how string, n int) (out []platform.Rect) {
	row := func(y, h float64, n int) {
		for i := range n {
			out = append(out, platform.Rect{X: float64(i) / float64(n), Y: y, W: 1 / float64(n), H: h})
		}
	}
	switch {
	case n < 2 || how == "one":
		row(0, 1, 1)
	case how == "cols" || how == "grid" && n == 2:
		row(0, 1, n)
	case how == "rows":
		for i := range n {
			row(float64(i)/float64(n), 1/float64(n), 1)
		}
	case how == "main": // the first tab is the large one below
		const top = 0.35
		row(0, top, n-1)
		out = append([]platform.Rect{{Y: top, W: 1, H: 1 - top}}, out...)
	default:
		row(0, 0.5, 2)
		row(0.5, 0.5, n-2)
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
