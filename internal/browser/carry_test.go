package browser

import (
	"strings"
	"testing"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

func TestAnUpdateKeepsTabsAndSignIns(t *testing.T) {
	sec := box{}
	a, h := bookApp(t, sec)
	load(a, "https://video.com/watch")
	jar := func(a *App, site string) (n, from int) {
		a.mu.Lock()
		defer a.mu.Unlock()
		for _, t := range a.tabs {
			if strings.Contains(t.URL, site) {
				return t.container, t.from
			}
		}
		return
	}
	n, _ := jar(a, "video.com")
	h.SetCookies(nil, n, nil, []platform.Cookie{{Name: "sid", Value: "me", Domain: ".video.com", Path: "/"}})
	a.HandleUI(`{"cmd":"new"}`)
	load(a, "https://other.com/")
	a.HandleUI(`{"cmd":"new"}`)
	load(a, "https://secret.com/")
	a.HandleUI(`{"cmd":"once"}`)
	a.HandOver()
	if v := sec.peek(carryName); !strings.Contains(v, "sid") || strings.Contains(v, "secret.com") {
		t.Fatal("packed", v)
	}
	kept := sec.peek(carryName)

	again := func() (*App, *host) {
		st, _ := settings.Open(t.TempDir())
		h := &host{}
		return New(h, st, sec, ""), h
	}
	b, h2 := again()
	if sec.peek(carryName) != "" {
		t.Fatal("still on disk after the start")
	}
	if len(b.tabs) != 2 {
		t.Fatal("tabs", len(b.tabs))
	}
	signedIn := func(a *App, h *host, site string) bool {
		n, _ := jar(a, site)
		l, _ := h.Cookies(nil, n)
		return n != 0 && len(l) == 1 && l[0].Value == "me"
	}
	// A new tab on the site finds the session, although the old tab has not been opened yet.
	b.HandleUI(`{"cmd":"new"}`)
	load(b, "https://video.com/new")
	until(t, "signed in", func() bool {
		b.mu.Lock()
		x := b.active
		c := b.get(x).container
		b.mu.Unlock()
		l, _ := h2.Cookies(nil, c)
		return len(l) == 1
	})
	b.mu.Lock()
	for _, x := range b.tabs {
		if x.container == 0 {
			b.navigate(x, x.URL)
		}
	}
	b.mu.Unlock()
	if !signedIn(b, h2, "video.com") || signedIn(b, h2, "other.com") {
		t.Fatal("the session is not where it was")
	}

	// Forgetting a site, and erasing, reach what has not been opened yet.
	sec.Set(carryName, kept)
	c, _ := again()
	c.mu.Lock()
	c.forgetMoved("video.com")
	for _, m := range c.moved {
		if len(m.Cookies) > 0 {
			t.Error("not forgotten")
		}
	}
	c.mu.Unlock()
	sec.Set(carryName, kept)
	c, _ = again()
	c.Erase()
	if len(c.moved) != 0 {
		t.Error("not erased")
	}

	// What an update did not leave just now is thrown away.
	sec.Set(carryName, strings.Replace(kept, time.Now().Format("2006-"), "2001-", 1))
	c, _ = again()
	if len(c.moved) != 0 || len(c.tabs) != 1 || sec.peek(carryName) != "" {
		t.Error("an old one was used")
	}
}

func TestSigningInOffersToStay(t *testing.T) {
	a, _ := bookApp(t, box{})
	load(a, "https://video.com/")
	a.mu.Lock()
	n := a.get(a.active).container
	a.mu.Unlock()
	a.onEvent(platform.Event{Kind: platform.EvSignIn, Tab: a.active})
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.entered[n] {
		t.Error("not noticed")
	}
}
