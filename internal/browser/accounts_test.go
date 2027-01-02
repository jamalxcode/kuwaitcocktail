package browser

import (
	"slices"
	"testing"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
)

// Two tabs that began on different sites have a jar each, and both can come to the same one.
func TestASecondAccountIsNotMixedWithTheFirst(t *testing.T) {
	a, h := bookApp(t, box{})
	on := func(u string) *tab {
		a.HandleUI(`{"cmd":"new"}`)
		load(a, u)
		load(a, "https://social.com/")
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.get(a.active)
	}
	crumb := func(n, v string) platform.Cookie {
		return platform.Cookie{Name: n, Value: v, Domain: ".social.com", Path: "/"}
	}
	has := func(box int) (l []string) {
		c, _ := h.Cookies(nil, box)
		for _, k := range cookiesOf(c, "social.com") {
			l = append(l, k.Name+"="+k.Value)
		}
		return
	}
	sweep := func(l ...*tab) {
		for _, x := range l {
			a.capture(t.Context(), x.container, "social.com")
		}
	}
	first, second := on("https://news.com/"), on("https://shop.com/")
	if first.container == second.container {
		t.Fatal("both are in one jar")
	}
	signIn := func(x *tab, who string) {
		a.onEvent(platform.Event{Kind: platform.EvSignIn, Tab: x.ID, Data: "password:social.com"})
		old, _ := h.Cookies(nil, x.container)
		h.SetCookies(nil, x.container, old, []platform.Cookie{crumb("check", who), crumb("token", who)})
		a.mu.Lock()
		a.signedIn(x, false)
		a.mu.Unlock()
		until(t, "written", func() bool { return a.writing.Load() == 0 })
	}
	signIn(first, "one")
	sweep(first, second)
	if got := has(second.container); !slices.Equal(got, []string{"check=one", "token=one"}) {
		t.Fatal("a tab without a sign-in of its own gets the kept one", got)
	}
	signIn(second, "two")
	sweep(first, second)
	// The page of the first account changes a cookie, as sites do all the time.
	h.SetCookies(nil, first.container, []platform.Cookie{crumb("check", "one")}, []platform.Cookie{crumb("check", "one-b")})
	sweep(first, second, first)
	if got := has(second.container); !slices.Equal(got, []string{"check=two", "token=two"}) {
		t.Error("the second account was given cookies of the first:", got)
	}
	if got := has(first.container); !slices.Equal(got, []string{"check=one-b", "token=one"}) {
		t.Error("the first account was given cookies of the second:", got)
	}
	a.mu.Lock()
	kept := a.stays["social.com"]
	a.mu.Unlock()
	if len(kept) != 2 || kept[1].Value != "two" {
		t.Error("the last sign-in is the one to keep:", kept)
	}
	// Closing the first one writes its cookies down, and must not touch the second either.
	a.mu.Lock()
	a.closeTab(first.ID)
	a.mu.Unlock()
	until(t, "written", func() bool { return a.writing.Load() == 0 })
	if got := has(second.container); !slices.Equal(got, []string{"check=two", "token=two"}) {
		t.Error("closing the first account changed the second:", got)
	}
}

// Starting a site again asks first, and leaves other sites alone.
func TestStartingASiteAgain(t *testing.T) {
	a, h := bookApp(t, box{})
	load(a, "https://www.example.com/home")
	a.mu.Lock()
	id := a.active
	a.stays["example.com"] = []platform.Cookie{{Name: "sid", Value: "old", Domain: "example.com", Path: "/"}}
	a.stays["other.com"] = []platform.Cookie{{Name: "sid", Value: "mine", Domain: "other.com", Path: "/"}}
	a.rooms.kept["https://www.example.com"], a.rooms.kept["https://other.com"] = room{"a": "1"}, room{"b": "2"}
	a.mu.Unlock()
	a.startOver(id)
	if len(h.asked) != 1 || len(h.removed) != 0 || len(a.stays["example.com"]) != 1 {
		t.Fatal("went on without a yes", h.asked)
	}
	h.yes = true
	a.startOver(id)
	if got := <-h.removed; got != "1 [example.com]" {
		t.Error(got)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if s := a.stays["example.com"]; s == nil || len(s) != 0 || a.rooms.kept["https://www.example.com"] != nil {
		t.Error("something is left, or it is not kept any more", s)
	}
	if len(a.stays["other.com"]) != 1 || a.rooms.kept["https://other.com"] == nil {
		t.Error("another site was touched")
	}
	boxMu.Lock()
	defer boxMu.Unlock()
	if h.gone[len(h.gone)-1] != "https://www.example.com/" {
		t.Error(h.gone)
	}
}
