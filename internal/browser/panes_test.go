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
	is("four, in the order of the tabs", 1, 2, 3, 4)
	a.active = 6
	is("another tab takes the place in use", 1, 6, 3, 4)
	a.active = 3
	is("a tab on screen changes nothing", 1, 6, 3, 4)
	a.mu.Lock()
	a.closeTab(3)
	a.mu.Unlock()
	is("a closed one is replaced in place", 1, 6, 2, 4)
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
