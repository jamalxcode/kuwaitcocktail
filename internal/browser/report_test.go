package browser

import (
	"strings"
	"testing"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

func TestReportNamesNoPlaces(t *testing.T) {
	a, _ := bookApp(t, box{})
	a.Store.Update(func(s *settings.Settings) {
		s.ZDR = false
		s.LocalURL = "http://192.168.1.9:1/"
		s.NewsOff = map[string]bool{"Health": true}
	})
	a.onEvent(platform.Event{Kind: platform.EvFail, Tab: 1, Data: `{"url":"https://clinic.example.com/me","error":"There is no website called “clinic.example.com”"}`})
	a.mishaps.add("Interface", "TypeError at https://bank.kw/x?id=7 for someone@mail.com in /Users/someone/Library/x y.html, call +965 9999 8888, 10.0.0.7, shop.co.uk")
	a.Ledger.Finish(a.Ledger.Begin(privacy.Entry{Host: "openrouter.ai", Purpose: "AI step 1", Model: "deepseek/deepseek-r1", Sites: []string{"clinic.example.com"}, Body: "secret"}), "OpenRouter error 503: overloaded", 0, 0)
	r := a.report()
	for _, bad := range []string{"clinic", "example", "bank.kw", "someone", "9999", "10.0.0.7", "shop.co", "192.168", "secret", "Health", "Users"} {
		if strings.Contains(r, bad) {
			t.Errorf("%q is in the report:\n%s", bad, r)
		}
	}
	for _, good := range []string{"zdr: false", "There is no website called", "deepseek/deepseek-r1", "503: overloaded", "TypeError"} {
		if !strings.Contains(r, good) {
			t.Errorf("%q is missing:\n%s", good, r)
		}
	}
}
