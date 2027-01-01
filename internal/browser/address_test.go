package browser

import (
	"encoding/json"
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
	var r []map[string]any
	if err := json.Unmarshal([]byte(blockRules()), &r); err != nil || len(r) != len(trackers)+1 {
		t.Fatal(err, len(r))
	}
	if !strings.Contains(blockRules(), "block-cookies") {
		t.Fatal("third-party cookies must be blocked")
	}
}
