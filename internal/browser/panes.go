package browser

import (
	"encoding/json"
	"fmt"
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

// grid is a way to lay tabs out: lines of them, one under the other.
type grid struct {
	lines []int
	down  bool // the lines stand next to each other instead
	large bool // the last line holds the first tab
}

func shape(how string, n int) grid {
	lines := (n + perLine - 1) / perLine
	switch {
	case n < 2 || how == "one":
		return grid{lines: []int{1}}
	case how == "cols":
		return grid{lines: split(n, lines)}
	case how == "rows":
		return grid{lines: split(n, lines), down: true}
	case how == "main": // the first tab is the large one below
		return grid{lines: append(split(n-1, (n-1+perLine)/(perLine+1)), 1), large: true}
	}
	wide := int(math.Ceil(math.Sqrt(float64(n))))
	return grid{lines: split(n, (n+wide-1)/wide)}
}

// sizes are the shares of the lines, and of the tabs in each of them.
type sizes struct {
	key   string // the layout they are for
	lines []float64
	items [][]float64
}

func even(n int) []float64 { return slices.Repeat([]float64{1 / float64(n)}, n) }

func (g grid) even() (z sizes) {
	z.lines = even(len(g.lines))
	if k := len(g.lines) - 1; g.large {
		top := 0.35
		if k > 1 {
			top = 0.5
		}
		for i := range k {
			z.lines[i] = top / float64(k)
		}
		z.lines[k] = 1 - top
	}
	for _, n := range g.lines {
		z.items = append(z.items, even(n))
	}
	z.key = fmt.Sprint(g)
	return
}

// edge is a border that can be dragged: after a tab of a line, or after the line itself
// if Item is -1.
type edge struct {
	Line int     `json:"line"`
	Item int     `json:"item"`
	Down bool    `json:"down"` // it moves up and down
	At   float64 `json:"at"`   // where it is
	From float64 `json:"from"` // and its ends
	To   float64 `json:"to"`
}

// place divides the page area, as fractions of it, without leaving a hole.
func (g grid) place(z sizes) (out []platform.Rect, edges []edge) {
	y := 0.0
	for i, h := range z.lines {
		x := 0.0
		for j, w := range z.items[i] {
			r := platform.Rect{X: x, Y: y, W: w, H: h}
			if g.down {
				r = platform.Rect{X: y, Y: x, W: h, H: w}
			}
			out = append(out, r)
			if x += w; j < len(z.items[i])-1 {
				edges = append(edges, edge{i, j, g.down, x, y, y + h})
			}
		}
		if y += h; i < len(z.lines)-1 {
			edges = append(edges, edge{i, -1, !g.down, y, 0, 1})
		}
	}
	if g.large {
		k := len(out) - 1
		out = append([]platform.Rect{out[k]}, out[:k]...)
	}
	return
}

func places(how string, n int) []platform.Rect {
	g := shape(how, n)
	out, _ := g.place(g.even())
	return out
}

// drag moves an edge, leaving both sides large enough to grip.
func (z *sizes) drag(line, item int, at float64) {
	l, i := z.lines, line
	if item >= 0 {
		if line < 0 || line >= len(z.items) {
			return
		}
		l, i = z.items[line], item
	}
	if i < 0 || i >= len(l)-1 || math.IsNaN(at) {
		return
	}
	from := 0.0
	for _, v := range l[:i] {
		from += v
	}
	both := l[i] + l[i+1]
	least := min(0.1, both/4)
	l[i] = min(max(at-from, least), both-least)
	l[i+1] = both - l[i]
}

// arrange decides which tabs are on screen, keeping each where it was when it can.
// Call with mu held.
func (a *App) arrange() {
	a.lone = false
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
			at = max(0, slices.Index(a.panes, a.front))                      // replaces the one in use
			for i := len(a.panes) - 1; i >= 0 && a.stuck(a.panes[at]); i-- { // or one that may move
				if !a.stuck(a.panes[i]) {
					at = i
				}
			}
			if a.stuck(a.panes[at]) { // every one is kept in place: this one is shown alone for now
				a.lone = true
				return
			}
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
	a.hold()
	a.front = a.active
}

func (a *App) stuck(id int) bool { t := a.get(id); return t != nil && t.Stay }

// hold puts the tabs that stay in place back where they were. Call with mu held.
func (a *App) hold() {
	out, rest := make([]int, len(a.panes)), []int{}
	for _, id := range a.panes {
		if !a.stuck(id) {
			rest = append(rest, id)
			continue
		}
		at := min(a.get(id).spot, len(out)-1)
		for out[at] != 0 {
			at = (at + len(out) - 1) % len(out)
		}
		out[at] = id
	}
	for i := range out {
		if out[i] == 0 {
			out[i], rest = rest[0], rest[1:]
		}
	}
	a.panes = out
}

// sortPanes puts the tabs on screen in the order of the tab bar. Call with mu held.
func (a *App) sortPanes() {
	a.arrange()
	at := map[int]int{}
	for i, t := range a.tabs {
		at[t.ID] = i
	}
	slices.SortFunc(a.panes, func(x, y int) int { return at[x] - at[y] })
	a.hold()
}

func (a *App) views() []platform.View { return a.viewsOf(a.window) } // call with mu held

func (a *App) viewsOf(w *window) []platform.View { v, _ := a.laidOut(w); return v }

const barHeight = 40 // the strip over each of several pages, with its name and buttons

// laidOut gives the tabs on screen and the edges between them. Call with mu held.
func (a *App) laidOut(w *window) (out []platform.View, edges []edge) {
	how, n := a.Store.Get().TabLayout, len(w.panes)
	if n == 0 {
		return
	}
	ids := w.panes
	if a.isBig(w) { // one of them for now
		ids, how = []int{w.active}, "one"
	}
	g := shape(how, len(ids))
	z := g.even()
	if w.sized.key == z.key {
		z = w.sized
	}
	at, edges := g.place(z)
	for i, r := range at {
		v := platform.View{Tab: ids[i], Rect: r}
		if n > 1 {
			v.Bar = barHeight
		}
		if t := a.get(v.Tab); t != nil {
			v.Fit, v.Mute = t.Fit && n > 1, t.Muted
		}
		out = append(out, v)
	}
	return
}

func (a *App) isBig(w *window) bool {
	if slices.Contains(w.panes, w.active) {
		return w.big && len(w.panes) > 1
	}
	return w.lone
}

// paneCommand is what the bar over a page does. Call with mu held.
func (a *App) paneCommand(t *tab, cmd string, id int, value json.RawMessage) bool {
	w := a.winOf(t)
	switch cmd {
	case "paneBig":
		if w.lone { // back to those kept in place
			w.active, w.big = w.panes[max(0, slices.Index(w.panes, w.front))], false
			break
		}
		w.big = !w.big
		w.active, w.overlay = t.ID, false
	case "paneSwap":
		o := a.get(id)
		i, j := slices.Index(w.panes, t.ID), slices.Index(w.panes, id)
		if o == nil || i < 0 || j < 0 || i == j {
			return true
		}
		if t.Stay || o.Stay {
			free := []map[string]any{}
			for _, x := range []*tab{t, o} {
				if x.Stay {
					free = append(free, map[string]any{"cmd": "paneStay", "tab": x.ID})
				}
			}
			a.toWin(w.id, "notice", tip("need pin", "That one is kept in place").with("Let it move", append(free, map[string]any{"cmd": "paneSwap", "tab": t.ID, "id": o.ID})...))
			return true
		}
		w.panes[i], w.panes[j] = id, t.ID
		i, j = slices.Index(a.tabs, t), slices.Index(a.tabs, o)
		a.tabs[i], a.tabs[j] = o, t // the tab bar has the same order
		a.gather()
	case "paneSize":
		var v struct {
			Line, Item int
			At         float64
		}
		if json.Unmarshal(value, &v) != nil || a.isBig(w) {
			return true
		}
		if z := shape(a.Store.Get().TabLayout, len(w.panes)).even(); w.sized.key != z.key {
			w.sized = z
		}
		w.sized.drag(v.Line, v.Item, v.At)
	case "paneEven":
		w.sized = sizes{}
	case "paneStay":
		if t.Stay, t.spot = !t.Stay, max(0, slices.Index(w.panes, t.ID)); t.Stay {
			a.chime("pin")
		}
	case "paneFit":
		t.Fit = !t.Fit
	case "paneMute":
		t.Muted = !t.Muted
		if t.container != 0 {
			a.Host.Command(t.ID, map[bool]string{true: "mute", false: "unmute"}[t.Muted])
		}
	default:
		return false
	}
	a.show()
	return true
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
			a.overlay, a.big = false, false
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
