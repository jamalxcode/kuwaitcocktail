package browser

import (
	"strings"
	"testing"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

func TestEasedSites(t *testing.T) {
	sec := box{}
	a, h := bookApp(t, sec)
	load(a, "https://news.example.com/")
	gateTo(a, "https://news.example.com/", false)
	if h.answer() != "" {
		t.Fatal(h.answer())
	}
	a.HandleUI(`{"cmd":"siteAds"}`)
	gateTo(a, "https://www.example.com/2", false) // the same site
	if h.answer() != "~a" {
		t.Error(h.answer())
	}
	a.HandleUI(`{"cmd":"sitePlain"}`)
	gateTo(a, "https://example.com/", false)
	if h.answer() != "~an" {
		t.Error(h.answer())
	}
	gateTo(a, "https://other.com/", false)
	if h.answer() != "" {
		t.Error(h.answer())
	}
	saved := func(ok func() bool) { // writing happens in the background
		t.Helper()
		for range 200 {
			a.saveMu.Lock()
			yes := ok()
			a.saveMu.Unlock()
			if yes {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Error("not saved", sec["guard"])
	}
	saved(func() bool {
		return strings.Contains(sec["guard"], `"ads"`) && strings.Contains(sec["guard"], `"plain"`)
	})
	if b := New(h, a.Store, sec, ""); len(b.adSites) != 1 || len(b.plainSites) != 1 {
		t.Error("forgotten", b.adSites, b.plainSites)
	}
	a.HandleUI(`{"cmd":"siteAds","text":"example.com"}`)
	a.HandleUI(`{"cmd":"sitePlain"}`)
	gateTo(a, "https://example.com/", false)
	if h.answer() != "" {
		t.Error(h.answer())
	}
	saved(func() bool { return sec["guard"] == "" })
	a.HandleUI(`{"cmd":"siteBanners"}`)
	gateTo(a, "https://example.com/", false)
	if h.answer() != "~c" {
		t.Error(h.answer())
	}
	a.Store.Update(func(s *settings.Settings) { s.BlockAds, s.HideBanners, s.Disguise = false, false, false })
	gateTo(a, "https://other.com/", false)
	if h.answer() != "~acn" {
		t.Error(h.answer())
	}
}

func TestAdRules(t *testing.T) {
	a, h := bookApp(t, box{})
	a.rule("easyads")
	a.rule("easyhide")
	if !strings.Contains(h.rules["easyads"], "third-party") || !strings.Contains(h.rules["easyhide"], "css-display-none") {
		t.Error("no rules")
	}
	a.Store.Update(func(s *settings.Settings) { s.BlockAds = false })
	a.rule("easyads")
	if h.rules["easyads"] != "" {
		t.Error("still there")
	}
}

func TestFloating(t *testing.T) {
	a, _ := bookApp(t, box{})
	load(a, "https://v.example.com/")
	film := a.active
	say := func(tab int, s string) { a.onEvent(platform.Event{Kind: platform.EvFloat, Tab: tab, Data: s}) }
	say(film, "floaton")
	a.HandleUI(`{"cmd":"new"}`)
	here := a.active
	say(here, "floatback") // not the one that floats
	if a.floating != film || a.active != here {
		t.Error(a.floating, a.active)
	}
	say(film, "floatback")
	if a.floating != 0 || a.active != film {
		t.Error("the tab did not come back", a.floating, a.active)
	}
	say(film, "floaton")
	a.mu.Lock()
	a.active = here
	a.mu.Unlock()
	say(film, "floatoff")
	if a.active != here {
		t.Error("closing the window must not move the user")
	}
}
