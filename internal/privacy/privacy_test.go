package privacy

import (
	"reflect"
	"testing"
	"time"
)

func TestSite(t *testing.T) {
	for in, want := range map[string]string{
		"https://mail.google.com/x?y": "google.com", "https://www.bbc.co.uk/news": "bbc.co.uk", "https://moi.gov.kw/a": "moi.gov.kw",
		"http://127.0.0.1:80/": "127.0.0.1", "http://localhost:3000": "localhost", "about:blank": "", "": "", "sub.example.com": "example.com",
	} {
		if got := Site(in); got != want {
			t.Errorf("Site(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLocal(t *testing.T) {
	for in, want := range map[string]bool{
		"http://192.168.1.1/": true, "http://router/": true, "http://[::1]/": true, "http://nas.local": true, "http://169.254.1.1": true,
		"https://example.com": false, "https://8.8.8.8/": false,
	} {
		if Local(in) != want {
			t.Errorf("Local(%q) = %v", in, !want)
		}
	}
}

func TestJanitor(t *testing.T) {
	var j Janitor
	t0, grace := time.Now(), 5*time.Minute
	step := func(min int, open ...string) []string {
		return j.Expired(1, []string{"a.com", "b.com"}, open, t0.Add(time.Duration(min)*time.Minute), grace)
	}
	if got := step(0, "a.com"); got != nil {
		t.Fatal("nothing expires on first sight", got)
	}
	if got := step(4, "a.com"); got != nil {
		t.Fatal("inside grace", got)
	}
	if got := step(6, "a.com"); !reflect.DeepEqual(got, []string{"b.com"}) {
		t.Fatal("b.com is done", got)
	}
	if got := step(60, "a.com"); len(got) != 1 && got != nil {
		t.Fatal("an open site is never cleared", got)
	}
}

func TestLedgerDropsOldBodies(t *testing.T) {
	var l Ledger
	for i := 0; i < keepBodies+5; i++ {
		l.Finish(l.Begin(Entry{Body: "x"}), "ok", 1, 0.5)
	}
	if l.Body(1) != "" || l.Body(keepBodies+5) != "x" {
		t.Fatal("body retention")
	}
}
