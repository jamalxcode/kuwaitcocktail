package browser

import (
	"strings"
	"testing"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

type host struct {
	platform.Host
	opened int
}

func (h *host) EvalUI(string)                {}
func (h *host) ShowTab(int)                  {}
func (h *host) OpenTab(int, int, bool, bool) { h.opened++ }
func (h *host) Navigate(int, string)         {}

type noKey struct{}

func (noKey) Has(string) bool            { return false }
func (noKey) Get(string) (string, error) { return "", nil }
func (noKey) Set(string, string) error   { return nil }

func TestNoBrowsingWithoutTheBlocker(t *testing.T) {
	st, _ := settings.Open(t.TempDir())
	h := &host{}
	a := New(h, st, noKey{}, "")
	a.onEvent(platform.Event{Kind: platform.EvNoBlock})
	a.HandleUI(`{"cmd":"go","text":"example.com"}`)
	if h.opened != 0 || !strings.Contains(a.tabs[0].Err, "Tracker blocking") {
		t.Fatal("opened a page without the promised protection")
	}
	a.HandleUI(`{"cmd":"settings","value":{"blockTrackers":false}}`)
	a.HandleUI(`{"cmd":"nav","text":"reload"}`)
	if h.opened != 1 || a.tabs[0].Err != "" {
		t.Fatal("turning blocking off must let the page open", a.tabs[0].Err)
	}
}
