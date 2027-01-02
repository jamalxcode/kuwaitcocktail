package browser

import (
	"strings"
	"testing"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

func TestGoOn(t *testing.T) {
	sec := box{}
	a, h := bookApp(t, sec)
	load(a, "https://news.example.com/story")
	load(a, "https://mail.example.com/letter")
	load(a, "https://www.mybank.com/account")
	load(a, "http://192.168.1.4/router")
	load(a, "https://shop.example.org/pot")
	a.mu.Lock()
	l, left := a.goOn(9)
	a.mu.Unlock()
	if len(l) != 1 || l[0].URL != "https://news.example.com/story" || left != 0 {
		t.Fatal(l, left)
	}
	time.Sleep(50 * time.Millisecond)
	if a.Secrets.Has(recentName) {
		t.Fatal("kept without being asked")
	}
	a.HandleUI(`{"cmd":"settings","value":{"keepRecent":true}}`)
	time.Sleep(80 * time.Millisecond)
	raw, _ := a.Secrets.Get(recentName)
	if !strings.Contains(raw, "shop.example.org/pot") || strings.Contains(raw, "mybank") {
		t.Fatal(raw)
	}
	b := New(h, a.Store, sec, "")
	b.mu.Lock()
	l, left = b.goOn(9)
	b.mu.Unlock()
	if len(l) != 2 || left != 1 {
		t.Fatal(l, left)
	}
	b.HandleUI(`{"cmd":"startResume"}`)
	time.Sleep(50 * time.Millisecond)
	b.mu.Lock()
	if n := len(b.tabs); n != 2 || b.tabs[1].URL != "https://shop.example.org/pot" || b.tabs[1].container != 0 {
		t.Fatal("not reopened", n)
	}
	b.forget("example.com")
	if l, _ = b.goOn(9); len(l) != 0 {
		t.Fatal("not forgotten", l)
	}
	b.mu.Unlock()
	b.Store.Update(func(s *settings.Settings) { s.KeepRecent = false })
	New(h, b.Store, sec, "")
	time.Sleep(80 * time.Millisecond)
	if b.Secrets.Has(recentName) {
		t.Fatal("still on disk")
	}
}
