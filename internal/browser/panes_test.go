package browser

import (
	"math"
	"slices"
	"testing"

	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

func TestPlacesFillTheArea(t *testing.T) {
	for _, how := range arrangements {
		for n := 1; n <= maxPanes; n++ {
			p, sum := places(how, n), 0.0
			for i, r := range p {
				sum += r.W * r.H
				for _, o := range p[i+1:] {
					if r.X < o.X+o.W-1e-9 && o.X < r.X+r.W-1e-9 && r.Y < o.Y+o.H-1e-9 && o.Y < r.Y+r.H-1e-9 {
						t.Error(how, n, "overlap", r, o)
					}
				}
			}
			if want := map[bool]int{true: 1, false: n}[how == "one"]; len(p) != want || math.Abs(sum-1) > 1e-9 {
				t.Error(how, n, p)
			}
		}
	}
}

func TestPanesKeepTheirPlace(t *testing.T) {
	a, _ := bookApp(t, box{})
	a.tabs = nil
	for i := 1; i <= 6; i++ {
		a.tabs = append(a.tabs, &tab{Win: 1, ID: i})
	}
	a.active, a.nextTab, a.panes = 2, 6, nil
	is := func(what string, want ...int) {
		t.Helper()
		a.mu.Lock()
		defer a.mu.Unlock()
		a.show()
		if !slices.Equal(a.panes, want) {
			t.Fatal(what, a.panes, want)
		}
	}
	is("one", 2)
	a.HandleUI(`{"cmd":"arrange","text":"grid"}`)
	is("all of them, in the order of the tabs", 1, 2, 3, 4, 5, 6)
	for i := 7; i <= 14; i++ {
		a.tabs = append(a.tabs, &tab{Win: 1, ID: i})
	}
	is("up to twelve", 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12)
	a.tabs, a.panes, a.active = append(a.tabs[:6:6], a.tabs[12:]...), []int{1, 2, 3, 4, 5, 6, 13, 14}, 2
	is("more", 1, 2, 3, 4, 5, 6, 13, 14)
	a.tabs = a.tabs[:4]
	is("fewer", 1, 2, 3, 4)
}

func TestEveryWindowIsArranged(t *testing.T) {
	a, h := bookApp(t, box{})
	a.mu.Lock()
	a.tabs = nil
	two := a.addWindow()
	for i := 1; i <= 6; i++ {
		a.tabs = append(a.tabs, &tab{Win: map[bool]int{true: 1, false: two.id}[i < 4], ID: i})
	}
	a.active, two.active, a.nextTab, two.overlay = 1, 6, 6, true
	a.mu.Unlock()
	a.HandleUI(`{"cmd":"arrange","text":"cols"}`)
	if !slices.Equal(a.panes, []int{1, 2, 3}) || !slices.Equal(two.panes, []int{4, 5, 6}) || two.overlay {
		t.Fatal(a.panes, two.panes, two.overlay)
	}
	a.HandleUI(`{"cmd":"tile"}`)
	if len(h.tiled) != 2 || h.tiled[0].W != .5 || h.tiled[1].X != .5 {
		t.Fatal(h.tiled)
	}
}

func TestPanesKeepTheirPlaceWhenFull(t *testing.T) {
	a, _ := bookApp(t, box{})
	a.tabs = nil
	for i := 1; i <= 14; i++ {
		a.tabs = append(a.tabs, &tab{Win: 1, ID: i})
	}
	a.active, a.nextTab, a.panes = 2, 14, nil
	is := func(what string, want ...int) {
		t.Helper()
		a.mu.Lock()
		defer a.mu.Unlock()
		a.show()
		if !slices.Equal(a.panes, want) {
			t.Fatal(what, a.panes, want)
		}
	}
	a.HandleUI(`{"cmd":"arrange","text":"grid"}`)
	a.active = 13
	is("another tab takes the place in use", 1, 13, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12)
	a.active = 3
	is("a tab on screen changes nothing", 1, 13, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12)
	a.mu.Lock()
	a.closeTab(3)
	a.mu.Unlock()
	is("a closed one is replaced in place", 1, 13, 2, 4, 5, 6, 7, 8, 9, 10, 11, 12)
}

func TestHome(t *testing.T) {
	a, _ := bookApp(t, box{})
	a.tabs = []*tab{{Win: 1, ID: 1, URL: "https://a.example/", container: 1}, {Win: 1, ID: 2}}
	a.active, a.nextTab = 1, 2
	a.HandleUI(`{"cmd":"home"}`)
	if len(a.tabs) != 2 || a.tabs[0].ID != a.active || a.tabs[0].URL != "" || len(a.closed) != 1 {
		t.Fatal("the home page takes the place of the page", a.tabs, a.closed)
	}
	a.HandleUI(`{"cmd":"home"}`)
	if len(a.tabs) != 2 || len(a.closed) != 1 {
		t.Fatal("already there")
	}
	a.tabs[0].Term = "this Mac"
	a.HandleUI(`{"cmd":"home"}`)
	if len(a.tabs) != 3 || a.tabs[1].ID != a.active {
		t.Fatal("a terminal keeps its tab")
	}
}

func TestUnknownArrangementIsRefused(t *testing.T) {
	a, _ := bookApp(t, box{})
	a.HandleUI(`{"cmd":"arrange","text":"spiral"}`)
	if a.Store.Get().TabLayout != "one" {
		t.Fatal(a.Store.Get().TabLayout)
	}
	a.Store.Update(func(s *settings.Settings) { s.TabLayout = "x" })
	if len(places("x", 3)) != 3 {
		t.Fatal("must not fail")
	}
}

func TestEdgesAndPlaces(t *testing.T) {
	for _, how := range arrangements {
		for n := 1; n <= maxPanes; n++ {
			g := shape(how, n)
			z := g.even()
			_, l := g.place(z)
			for i, e := range l { // wherever the edges are dragged, no hole and no page too small
				z.drag(e.Line, e.Item, []float64{-1, 0.3, 0.9, 7}[i%4])
			}
			sum := 0.0
			at, _ := g.place(z)
			for _, r := range at {
				sum += r.W * r.H
				if r.W < 0.02 || r.H < 0.02 {
					t.Error(how, n, "too small", r)
				}
			}
			if math.Abs(sum-1) > 1e-9 {
				t.Error(how, n, sum)
			}
			z.drag(99, 3, 0.5)
			z.drag(-4, 0, 0.5)
			z.drag(0, 99, 0.5)
		}
	}
	a, _ := bookApp(t, box{})
	a.tabs = nil
	for i := 1; i <= 5; i++ {
		a.tabs = append(a.tabs, &tab{Win: 1, ID: i})
	}
	a.active, a.nextTab, a.panes = 1, 5, nil
	is := func(what string, want ...int) {
		t.Helper()
		a.mu.Lock()
		defer a.mu.Unlock()
		if !slices.Equal(a.panes, want) {
			t.Fatal(what, a.panes, want)
		}
	}
	a.HandleUI(`{"cmd":"arrange","text":"grid"}`)
	a.HandleUI(`{"cmd":"paneStay","tab":3}`)
	a.HandleUI(`{"cmd":"close","tab":1}`)
	is("the third stays third", 2, 4, 3, 5)
	a.HandleUI(`{"cmd":"paneSwap","tab":2,"id":3}`)
	is("and cannot be moved", 2, 4, 3, 5)
	a.HandleUI(`{"cmd":"paneSwap","tab":2,"id":5}`)
	is("others can", 5, 4, 3, 2)
	a.HandleUI(`{"cmd":"paneBig","tab":4}`)
	a.mu.Lock()
	v, n := a.views(), len(a.panes)
	a.mu.Unlock()
	if len(v) != 1 || v[0].Tab != 4 || v[0].W != 1 || n != 4 {
		t.Fatal("big", v, n)
	}
	a.HandleUI(`{"cmd":"paneBig","tab":4}`)
	is("back as before", 5, 4, 3, 2)
}
