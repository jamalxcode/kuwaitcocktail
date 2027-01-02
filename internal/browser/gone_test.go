package browser

import (
	"strings"
	"testing"
)

func TestRemovedPartsAreKeptAndForgotten(t *testing.T) {
	sec := box{}
	a, h := bookApp(t, sec)
	a.mu.Lock()
	a.gone = map[string][]string{"news.example": {"#promo", ".bar"}}
	a.saveShield()
	a.mu.Unlock()
	until(t, "kept", func() bool { return strings.Contains(sec.peek(guardName), "#promo") })
	b := New(h, a.Store, sec, "")
	if len(b.gone["news.example"]) != 2 {
		t.Fatal("forgotten", b.gone)
	}
	b.mu.Lock()
	b.removed = removal{1, "news.example", ".bar"}
	b.unremove()
	b.unremove() // pressed twice
	left := len(b.gone["news.example"])
	delete(b.gone, "news.example")
	b.showAgain("news.example", "all")
	b.mu.Unlock()
	if left != 1 {
		t.Error("undone", left)
	}
	until(t, "forgotten", func() bool { return !strings.Contains(sec.peek(guardName), "promo") })
}
