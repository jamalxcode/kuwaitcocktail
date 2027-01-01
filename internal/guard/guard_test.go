package guard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTypo(t *testing.T) {
	for in, want := range map[string]string{
		"gogle.com": "google.com", "www.googel.com": "google.com", "facebok.com": "facebook.com", "amazon.cm": "amazon.com", "wikipedia.ogr": "wikipedia.org",
		"wwwpaypal.com": "paypal.com", "google.com": "", "mail.google.com": "", "example.com": "", "apply.com": "", "stack.com": "", "aple.com": "apple.com", "goggle.com": "google.com", "golang.org": "", "kuwaitairways.co": "kuwaitairways.com",
		"mycorner.com": "mycorners.com",
	} {
		if got := Typo(in, []string{"mycorners.com"}); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

func TestImitation(t *testing.T) {
	own := []string{"mybakery.com"}
	for in, want := range map[string]string{
		"xn--pple-43d.com": "lookalike apple.com", "paypal.com.login-check.xyz": "brand paypal.com", "rnicrosoft.com": "lookalike microsoft.com", "paypa1.com": "lookalike paypal.com",
		"paypal-login.com": "brand paypal.com", "secure-nbk.com": "brand nbk.com", "mybakerry.com": "lookalike mybakery.com", "mybakery.com": "",
		"google.com": "", "www-example-com.translate.goog": "", "apple-pie-recipes.com": "", "bücher.de": "", "go0gle.com": "lookalike google.com", "github.io": "", "münchen.de": "",
		"apnews.com": "", "modern-furniture.com": "", "3m.com": "", "1password.com": "", "cnn.co.jp": "", "burn.com": "", "amazon.com.be": "",
	} {
		got := ""
		if v := Imitation(Host("https://"+in+"/"), own); v != nil {
			got = v.Kind + " " + v.Better
		}
		if got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

func TestCheck(t *testing.T) {
	var g Guard
	g.set("threats", NewSet([]string{"bad.example.net", "evil.com"}))
	if n := g.SetOwn("# mine\n0.0.0.0 ads.site.org tracker.io\n127.0.0.1 localhost\n||third.co^\nhttps://fourth.com/x\n"); n != 4 {
		t.Error("own list", n)
	}
	kind := func(u string, o Opts) string {
		if v := g.Check(u, o); v != nil {
			return v.Kind
		}
		return ""
	}
	o := Opts{Names: true, Link: true}
	for u, want := range map[string]string{"https://www.evil.com/a": "threats", "https://example.net/": "", "https://x.bad.example.net/": "threats", "http://tracker.io": "own",
		"http://192.168.1.1/": "", "about:blank": "", "https://my-bank.xyz/": "bank", "https://nbk.com/": "", "https://worldbank.org/": "", "https://foodbank.org/": "", "https://gogle.com/": ""} {
		if got := kind(u, o); got != want {
			t.Errorf("%s: %q, want %q", u, got, want)
		}
	}
	if kind("https://gogle.com/", Opts{Names: true, Typed: true}) != "typo" || kind("https://gogle.com/", Opts{Typed: true}) != "" {
		t.Error("typo")
	}
	g.Allow("www.evil.com", false)
	if kind("https://www.evil.com/", o) != "" || g.Judge("https://www.evil.com/", o) == nil || len(g.Allowed()) != 0 {
		t.Error("allowed once")
	}
	g.Forget()
	if kind("https://www.evil.com/", o) == "" {
		t.Error("still allowed")
	}
	if g.Allow("www.evil.com", true); len(g.Allowed()) != 1 {
		t.Error("always")
	}
}

func TestLists(t *testing.T) {
	body := "# list\ngoogle.com\ncom\n"
	for i := range 40 {
		body += strings.Repeat("a", i+1) + ".bad.com\n"
	}
	code := 200
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code); w.Write([]byte(body)) }))
	defer s.Close()
	dir := t.TempDir()
	for _, id := range []string{"threats", "new"} {
		src := Source{ID: id, URL: s.URL, Least: 20}
		if _, err := Fetch(context.Background(), s.Client(), src, dir); err != nil {
			t.Fatal(err)
		}
		if n := Meta(dir)[id].Count; n != 40 { // neither google.com nor all of .com
			t.Error(id, n)
		}
	}
	var g Guard
	g.Load(dir, "threats", true)
	g.Load(dir, "new", true)
	if !g.sets["threats"].Has("x.aaa.bad.com") || g.sets["threats"].Has("google.com") {
		t.Error("threats")
	}
	for i := range 40 {
		if !g.fresh.Has(strings.Repeat("a", i+1) + ".bad.com") {
			t.Error("new", i)
		}
	}
	if g.fresh.Has("good.com") {
		t.Error("good.com")
	}
	body = "one.com\n"
	if _, err := Fetch(context.Background(), s.Client(), Source{ID: "threats", URL: s.URL, Least: 20}, dir); err == nil || Meta(dir)["threats"].Count != 40 {
		t.Error("a broken list was kept", err)
	}
	code = 404
	if _, err := Fetch(context.Background(), s.Client(), Source{ID: "threats", URL: s.URL}, dir); err == nil {
		t.Error("404")
	}
}

func TestRules(t *testing.T) {
	for _, s := range []string{Rules([]string{"a.com", "b.org"}), HomeRules()} {
		var l []map[string]any
		if err := json.Unmarshal([]byte(s), &l); err != nil || len(l) < 2 || strings.Contains(s, `|`) {
			t.Error(err, s)
		}
	}
}

func TestRisk(t *testing.T) {
	for _, c := range []struct {
		name, mime string
		trusted    bool
		want       string
	}{
		{"invoice.pdf", "application/pdf", false, ""}, {"invoice.pdf.app", "", true, "!"}, {"photo.jpg.dmg", "", false, "!"}, {"report.pdf", "application/x-apple-diskimage", true, "!"},
		{"App-1.2.dmg", "application/x-apple-diskimage", true, ""}, {"App-1.2.dmg", "", false, "T"}, {"data.tar.gz", "", false, ""}, {"school.mobileconfig", "", true, "!"}, {"archive.zip", "application/zip", false, ""},
	} {
		got := Risk(c.name, c.mime, "x.com", c.trusted)
		if c.want == "" && got != "" || !strings.HasPrefix(got, c.want) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}
