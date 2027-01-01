package browser

import (
	"strings"
	"testing"
	"time"
)

func TestHomepage(t *testing.T) {
	sec := box{}
	a, h := bookApp(t, sec)
	load(a, "https://news.example.com/")
	a.HandleUI(`{"cmd":"setHome","text":"not an address"}`)
	if a.homepage != "" {
		t.Fatal(a.homepage)
	}
	a.HandleUI(`{"cmd":"setHome","text":" example.org/start "}`)
	n := len(a.tabs)
	a.HandleUI(`{"cmd":"web"}`)
	if u := a.get(a.active).URL; u != "https://example.org/start" || len(a.tabs) != n {
		t.Fatal(u, len(a.tabs))
	}
	a.HandleUI(`{"cmd":"new"}`)
	if u := a.get(a.active).URL; u != "" {
		t.Fatal("a new tab stays empty", u)
	}
	for i := 0; ; i++ {
		a.saveMu.Lock()
		ok := strings.Contains(sec[homeName], "example.org")
		a.saveMu.Unlock()
		if ok {
			break
		} else if i > 200 {
			t.Fatal("not saved")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if b := New(h, a.Store, sec, ""); b.homepage != "https://example.org/start" {
		t.Fatal(b.homepage)
	}
	a.HandleUI(`{"cmd":"web"}`)
	a.HandleUI(`{"cmd":"home"}`)
	if u := a.get(a.active).URL; u != "" {
		t.Fatal("local home is the start page whatever the other is", u)
	}
	a.HandleUI(`{"cmd":"setHome","text":""}`)
	a.HandleUI(`{"cmd":"web"}`)
	if u := a.get(a.active).URL; u != "" {
		t.Fatal("nothing to open", u)
	}
}
