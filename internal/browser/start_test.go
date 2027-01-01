package browser

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jamalxcode/kuwaitcocktail/internal/start"
)

func TestStartPageLearns(t *testing.T) {
	sec := box{}
	a, _ := bookApp(t, sec)
	kept := func(s string) bool {
		a.saveMu.Lock()
		defer a.saveMu.Unlock()
		return strings.Contains(sec[startName], s)
	}
	load(a, "https://github.com/x")
	load(a, "https://duckduckgo.com/?q=secret+wish")
	until(t, "not saved", func() bool { return kept("github.com") })
	if kept("duckduckgo") || len(a.habits.Top(9)) != 1 {
		t.Fatal("searches must not be learned", sec[startName])
	}
	a.HandleUI(`{"cmd":"new"}`)
	load(a, "https://once.example.org/")
	until(t, "no visit", func() bool { return len(a.habits.Top(9)) == 2 })
	a.HandleUI(`{"cmd":"once"}`)
	if len(a.habits.Top(9)) != 1 {
		t.Fatal("only once means forgotten")
	}
	a.HandleUI(`{"cmd":"startNote","text":"milk"}`)
	a.HandleUI(`{"cmd":"settings","value":{"learnUse":false}}`)
	until(t, "not forgotten", func() bool { return !kept("github.com") && kept("milk") })
	load(a, "https://go.dev/")
	if len(a.habits.Top(9)) != 0 {
		t.Fatal("learned while off")
	}
}

func TestNews(t *testing.T) {
	was := start.Feeds
	defer func() { start.Feeds = was }()
	asked := make(chan string, 99)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- r.URL.Path
		fmt.Fprint(w, `<rss><item><title>Hello</title><link>https://x.example/1</link></item></rss>`)
	}))
	defer s.Close()
	start.Feeds = []start.Feed{{Topic: "One", Name: "A", URL: s.URL + "/a"}, {Topic: "Two", Name: "B", URL: s.URL + "/b"}}
	a, _ := bookApp(t, box{})
	a.readNews(false)
	if len(asked) != 0 {
		t.Fatal("a test build must not go online by itself")
	}
	a.HandleUI(`{"cmd":"settings","value":{"newsOff":{"Two":true}}}`)
	a.readNews(true)
	if len(asked) != 1 || <-asked != "/a" || len(a.news.all) != 1 {
		t.Fatal(len(asked), a.news)
	}
	if l := a.Ledger.List(); len(l) != 1 || l[0].Status != "ok" {
		t.Fatal(l)
	}
	a.HandleUI(`{"cmd":"settings","value":{"news":false}}`)
	a.readNews(true)
	if len(asked) != 0 {
		t.Fatal("news is off")
	}
	for _, bad := range []string{"http://x.example/f", "https://localhost/f", "https://192.168.1.1/f", "file:///etc/passwd"} {
		a.HandleUI(fmt.Sprintf(`{"cmd":"startFeed","on":true,"text":%q}`, bad))
	}
	if f := a.habits.Feeds(); len(f) != 0 {
		t.Fatal(f)
	}
}
