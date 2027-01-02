package browser

import (
	"slices"
	"strings"
	"testing"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

func TestStayingSignedIn(t *testing.T) {
	sec := box{}
	a, h := bookApp(t, sec)
	now := func() *tab { return a.get(a.active) }
	in := func(url, pass string, asks bool) *stayAsk { // a password given to pass, then the page url
		a.HandleUI(`{"cmd":"new"}`)
		load(a, url)
		a.mu.Lock()
		n := now().container
		a.mu.Unlock()
		for _, s := range []string{privacy.Site(url), privacy.Site("https://" + pass)} {
			h.SetCookies(nil, n, nil, []platform.Cookie{{Name: "sid", Value: s, Domain: s, Path: "/"}})
		}
		a.onEvent(platform.Event{Kind: platform.EvSignIn, Tab: a.active, Data: "password:" + pass})
		a.mu.Lock()
		defer a.mu.Unlock()
		now().web = url
		a.signedIn(now(), asks)
		return now().Ask
	}
	kept := func(s string) bool { a.mu.Lock(); defer a.mu.Unlock(); return a.stays[s] != nil }

	if in("https://www.youtube.com/", "accounts.google.com", true) != nil || kept("youtube.com") {
		t.Fatal("the page still asks for a password")
	}
	if in("https://accounts.google.com/two", "accounts.google.com", false) != nil {
		t.Fatal("only on the way")
	}
	q := in("https://www.youtube.com/", "accounts.google.com", false)
	if q == nil || q.Site != "youtube.com" || q.Also != "google.com" || !q.Kept || !kept("youtube.com") || !kept("google.com") {
		t.Fatalf("%+v", q)
	}
	until(t, "both saved", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return len(a.stays["youtube.com"]) > 0 && len(a.stays["google.com"]) > 0
	})
	a.HandleUI(`{"cmd":"stayNo"}`)
	if kept("youtube.com") || kept("google.com") {
		t.Fatal("said no")
	}
	if in("https://www.youtube.com/", "accounts.google.com", false) != nil || kept("google.com") {
		t.Fatal("asked again after a no")
	}
	a.HandleUI(`{"cmd":"stay"}`)
	if !kept("youtube.com") || !kept("google.com") {
		t.Fatal("by hand, where it signs in is kept too")
	}

	if q = in("https://www.nbk.com/", "www.nbk.com", false); q == nil || q.Kept || kept("nbk.com") {
		t.Fatal("a bank is asked about, not kept", q)
	}
	a.HandleUI(`{"cmd":"stayYes"}`)
	if !kept("nbk.com") {
		t.Fatal("said yes")
	}

	a.Store.Update(func(s *settings.Settings) { s.StayIn = "off" })
	if in("https://news.com/", "news.com", false) != nil || kept("news.com") {
		t.Fatal("turned off")
	}
	a.Store.Update(func(s *settings.Settings) { s.StayIn = "ask" })
	if q = in("https://news.com/", "news.com", false); q == nil || q.Kept || kept("news.com") {
		t.Fatal("asks first")
	}

	// A pop-up took the password; the page behind it is the one that is signed in.
	a.Store.Update(func(s *settings.Settings) { s.StayIn = "" })
	a.HandleUI(`{"cmd":"new"}`)
	load(a, "https://forum.com/")
	a.mu.Lock()
	page := now()
	pop := &tab{ID: 900, Win: page.Win, container: page.container, web: "https://accounts.google.com/", URL: "https://accounts.google.com/"}
	a.tabs = append(a.tabs, pop)
	page.web = "https://forum.com/"
	a.typedPassword(pop, "accounts.google.com")
	a.closeTab(900)
	a.signedIn(page, false)
	a.mu.Unlock()
	if !kept("forum.com") {
		t.Fatal("the sign-in was lost with the pop-up")
	}

	// A jar that never had a site says nothing about it.
	a.mu.Lock()
	a.stays["google.com"] = []platform.Cookie{{Name: "sid", Value: "x", Domain: "google.com", Path: "/"}}
	a.mu.Unlock()
	a.capture(t.Context(), 777, "google.com")
	if a.mu.Lock(); len(a.stays["google.com"]) != 1 {
		t.Error("a kept sign-in was emptied")
	}
	if !slices.Equal(a.inJar([]string{"youtube.com"}), []string{"youtube.com", "google.com"}) {
		t.Error(a.inJar([]string{"youtube.com"}))
	}
	a.mu.Unlock()

	// Quitting writes down what changed a moment ago.
	a.HandleUI(`{"cmd":"new"}`)
	load(a, "https://forum.com/")
	a.mu.Lock()
	n := now().container
	now().web = "https://forum.com/"
	a.mu.Unlock()
	h.SetCookies(nil, n, nil, []platform.Cookie{{Name: "sid", Value: "the-newest", Domain: "forum.com", Path: "/"}})
	a.onEvent(platform.Event{Kind: platform.EvQuit})
	until(t, "it may quit", func() bool { boxMu.Lock(); defer boxMu.Unlock(); return h.left })
	if !strings.Contains(sec.peek(staysName), "the-newest") {
		t.Error("quit before the sign-in was written")
	}

	a.Erase()
	if kept("youtube.com") || len(a.not) > 0 {
		t.Error("not erased")
	}
}

func TestKeepingWhatAFileBecame(t *testing.T) {
	a, _ := bookApp(t, box{})
	give := func(url string) *stayAsk {
		a.HandleUI(`{"cmd":"new"}`)
		load(a, url)
		a.mu.Lock()
		defer a.mu.Unlock()
		x := a.get(a.active)
		x.web = url
		a.keepGiven(x)
		return x.Ask
	}
	kept := func(s string) bool { a.mu.Lock(); defer a.mu.Unlock(); return a.stays[s] != nil }
	if q := give("https://feeds.example/"); q == nil || !q.File || !q.Kept || !kept("feeds.example") {
		t.Fatalf("%+v", q)
	}
	if give("https://feeds.example/") != nil {
		t.Error("asked about a site that is kept")
	}
	a.mu.Lock()
	a.get(a.active).Ask = &stayAsk{Site: "feeds.example", Kept: true, all: []string{"feeds.example"}}
	a.mu.Unlock()
	a.HandleUI(`{"cmd":"stayNo"}`)
	if kept("feeds.example") || give("https://feeds.example/") != nil {
		t.Error("no means no")
	}
	if q := give("https://www.nbk.com/"); q == nil || q.Kept || kept("nbk.com") {
		t.Error("a bank is asked about first")
	}
	a.Store.Update(func(s *settings.Settings) { s.StayIn = "off" })
	if give("https://more.example/") != nil || kept("more.example") {
		t.Error("turned off")
	}
}
