package browser

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

func TestResolve(t *testing.T) {
	const s = "https://duckduckgo.com/?q="
	for in, want := range map[string]string{
		"example.com": "https://example.com", "http://example.com/a b": "http://example.com/a%20b", "localhost:3000": "http://localhost:3000",
		"192.168.1.1": "http://192.168.1.1", "what is go": s + "what+is+go", "hello": s + "hello", "main.go": s + "main.go", "moi.gov.kw": "https://moi.gov.kw",
		"javascript:alert(1)": s + "javascript%3Aalert%281%29", "file:///etc/passwd": s + "file%3A%2F%2F%2Fetc%2Fpasswd", "me@example.com": s + "me%40example.com",
		"اخبار الكويت": s + "%D8%A7%D8%AE%D8%A8%D8%A7%D8%B1+%D8%A7%D9%84%D9%83%D9%88%D9%8A%D8%AA", "  ": "",
	} {
		if got := Resolve(in, "duckduckgo"); got != want {
			t.Errorf("Resolve(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRules(t *testing.T) {
	var r []struct {
		Trigger map[string]any    `json:"trigger"`
		Action  map[string]string `json:"action"`
	}
	raw := blockRules()
	if err := json.Unmarshal([]byte(raw), &r); err != nil || len(r) < 50000 || len(r) > 150000 { // WebKit's limit
		t.Fatal(err, len(r))
	}
	if r[len(r)-1].Action["type"] != "block-cookies" {
		t.Fatal("no exception may lift the cookie rule")
	}
	host := func(f string) string { // plain text, to compile only filters that could match
		f = strings.ReplaceAll(strings.TrimPrefix(f, anyHost), `\`, "")
		if i := strings.IndexAny(f, "/[*"); i >= 0 {
			f = f[:i]
		}
		return strings.TrimSuffix(f, ".")
	}
	blocked := func(u string) bool {
		for _, x := range r {
			if f := x.Trigger["url-filter"].(string); x.Action["type"] == "block" && strings.Contains(u, host(f)) && regexp.MustCompile(f).MatchString(u) {
				return true
			}
		}
		return false
	}
	for _, u := range []string{"https://cdn.permutive.app/x.js", "https://www.google-analytics.com/collect", "https://ad.doubleclick.net/x", "https://cdn.piano.io/tracker/a"} {
		if !blocked(u) {
			t.Error("not blocked:", u)
		}
	}
	for _, u := range []string{"https://cdn.jsdelivr.net/npm/vue", "https://fonts.gstatic.com/a", "https://notdoubleclick.net/"} {
		if blocked(u) {
			t.Error("blocked:", u)
		}
	}
}
