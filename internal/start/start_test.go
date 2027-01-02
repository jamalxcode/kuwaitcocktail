package start

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestUse(t *testing.T) {
	u, now := Load(""), time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	u.Now = func() time.Time { return now }
	for range 3 {
		u.Visit("https://github.com/x/y?token=SECRET", "x/y")
	}
	u.Visit("https://news.example.com/", "Example News")
	undo := u.Visit("https://once.example.org/", "Once")
	undo()
	u.Visit("http://localhost:8080/", "Mine")
	top := u.Top(9)
	if len(top) != 2 || top[0].URL != "https://github.com/" || top[0].Title != "github.com" || top[1].Title != "Example News" {
		t.Fatal(top)
	}
	u.Read("https://github.com/a", "Falcon sailing trip · GitHub")
	if len(u.Interests(9)) != 0 {
		t.Fatal("one page is no interest", u.Interests(9))
	}
	u.Read("https://other.example/", "The best sailing boats")
	back := u.Read("https://other.example/2", "Falcon again")
	back()
	u.Read("https://mail.google.com/mail/u/0", "Sailing invoice for Falcon 9731")
	if got := u.Interests(9); !slices.Equal(got, []string{"sailing"}) {
		t.Fatal(got)
	}
	s := u.Save()
	if strings.Contains(s, "SECRET") || strings.Contains(s, "invoice") || strings.Contains(s, "github\":{\"s") {
		t.Fatal(s)
	}
	v := Load(s)
	v.Now = u.Now
	if len(v.Top(9)) != 2 || len(v.Interests(9)) != 1 {
		t.Fatal("lost by saving")
	}
	now = now.Add(200 * 24 * time.Hour)
	u.Visit("https://news.example.com/", "Example News")
	if u.Top(1)[0].Title != "Example News" || len(u.Interests(9)) != 0 {
		t.Fatal("old use fades", u.Top(2))
	}
	u.SetNote("milk")
	u.Hide("https://news.example.com/")
	if len(u.Top(9)) != 1 {
		t.Fatal("hidden")
	}
	u.Forget()
	if len(u.Top(9)) != 0 || u.Note() != "milk" {
		t.Fatal("forget")
	}
	if !u.Seed([]Site{{URL: "https://old.example.com/", Title: "Old", Score: 5, Last: now}}) || u.Seed([]Site{{URL: "https://more.example.org/", Score: 5, Last: now}}) || len(u.Top(9)) != 1 {
		t.Fatal("seeded once", u.Top(9))
	}
	u.Drop("example.com")
	if u.Forget(); len(u.Top(9)) != 0 || Load(u.Save()).Seed([]Site{{URL: "https://old.example.com/", Score: 5, Last: now}}) {
		t.Fatal("what was forgotten must not come back")
	}
	for i := range 3 * maxSites {
		u.Visit(fmt.Sprintf("https://s%d.com/", i), "")
	}
	if n := len(u.d.Sites); n > maxSites {
		t.Fatal(n)
	}
}

func TestPrivateTitles(t *testing.T) {
	for h, want := range map[string]bool{"mail.google.com": true, "outlook.live.com": true, "www.mybank.com": true, "online-banking.example.com": true, "web.whatsapp.com": true, "docs.google.com": true, "accounts.google.com": true, "www.dailymail.co.uk": false, "github.com": false, "www.bbc.com": false} {
		if private(h) != want {
			t.Error(h, !want)
		}
	}
}

const rss = `<?xml version="1.0"?><rss xmlns:atom="http://www.w3.org/2005/Atom"><channel><title>C</title><atom:link href="https://x.example/self" rel="self"/>
<item><title><![CDATA[Sailing &amp; <b>wind</b>]]></title><link>https://x.example/a?utm_source=rss&amp;id=1</link><description>&lt;p&gt;Boats&lt;/p&gt;</description><pubDate>Fri, 01 Jan 2027 08:00:00 GMT</pubDate></item>
<item><title>Bad</title><link>javascript:alert(1)</link></item>
<item><title>Tax news</title><link>/b</link><pubDate>Fri, 01 Jan 2027 08:30:00 +0000</pubDate></item></channel></rss>`

func TestParse(t *testing.T) {
	l, err := Parse(strings.NewReader(rss), Feed{Name: "X", URL: "https://x.example/feed"})
	if err != nil || len(l) != 2 || l[0].Title != "Sailing & wind" || l[0].URL != "https://x.example/a?id=1" || l[0].about != "Boats" || l[0].Time.Hour() != 8 || l[1].URL != "https://x.example/b" {
		t.Fatalf("%v %+v", err, l)
	}
	l, err = Parse(strings.NewReader(`<feed xmlns="http://www.w3.org/2005/Atom"><entry><title type="html">A &lt;i&gt;b&lt;/i&gt;</title><link rel="self" href="https://x.example/s"/><link rel="alternate" href="https://x.example/p"/><updated>2027-01-01T10:00:00Z</updated></entry></feed>`), Feed{URL: "https://x.example/"})
	if err != nil || l[0].URL != "https://x.example/p" || l[0].Title != "A b" || l[0].Time.IsZero() {
		t.Fatal(err, l)
	}
	if _, err := Parse(strings.NewReader("<html><body>hi</body></html>"), Feed{URL: "https://x.example/"}); err == nil {
		t.Fatal("a web page is no feed")
	}
}

func TestPick(t *testing.T) {
	u, now := Load(""), time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	u.Now = func() time.Time { return now }
	var all []Story
	for i := range 30 {
		all = append(all, Story{Title: fmt.Sprintf("Plain%d headline%d number%d", i, i, i), URL: fmt.Sprint("https://a.example/", i), Source: "A", Topic: "World", Time: now})
	}
	all = append(all, Story{Title: "Sailing record", URL: "https://b.example/1", Source: "B", Topic: "Sport", Time: now.Add(-20 * time.Hour)},
		Story{Title: "Ancient sailing", URL: "https://b.example/2", Source: "B", Topic: "Sport", Time: now.Add(-900 * time.Hour)},
		Story{Title: "Sailing record", URL: "https://c.example/1", Source: "C", Topic: "Sport", Time: now})
	if got := u.Pick(all, 9); len(got) != 9 || got[0].Source == "B" || !slices.ContainsFunc(got[:3], func(s Story) bool { return s.Source != "A" }) {
		t.Fatal("new and varied", got)
	}
	u.Read("https://x.example/1", "Sailing")
	u.Read("https://x.example/2", "Sailing")
	u.Read("https://x.example/3", "Sailing")
	got := u.Pick(all, 9)
	if got[0].Title != "Sailing record" || got[0].Why != "sailing" {
		t.Fatal(got[0])
	}
	for _, s := range got {
		if s.Title == "Ancient sailing" {
			t.Fatal("too old")
		}
	}
	u.Mute("sailing")
	if got := u.Pick(all, 1); got[0].Why != "" {
		t.Fatal("muted", got)
	}
}

// What is fetched must not depend on what the user likes, nor carry anything.
func TestFetch(t *testing.T) {
	var heads []http.Header
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			http.Redirect(w, r, "http://127.0.0.1:1/", 302)
			return
		}
		heads = append(heads, r.Header)
		fmt.Fprint(w, rss)
	}))
	defer s.Close()
	l, failed := Fetch(context.Background(), []Feed{{"T", "Good", s.URL + "/feed"}, {"T", "Bad", s.URL + "/bad"}}, nil)
	if len(l) != 2 || !slices.Equal(failed, []string{"Bad"}) || len(heads) != 1 || heads[0].Get("Cookie")+heads[0].Get("Referer") != "" {
		t.Fatal(l, failed, heads)
	}
}

func TestDirectory(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range Directory {
		if c.News != "" && !slices.Contains(Topics(), c.News) {
			t.Error(c.Name, c.News)
		}
		for _, l := range c.Sites {
			if p, err := url.Parse(l.URL); err != nil || p.Host == "" || l.Name == "" || seen[c.Name+l.URL] {
				t.Error(l)
			}
			seen[c.Name+l.URL] = true
		}
	}
	u := Load("")
	u.Visit("https://www.figma.com/file/1", "")
	if c := u.Shelves()[0]; c.Name != "Design" || c.Sites[0].Name != "Figma" || Directory[0].Name != "AI" {
		t.Fatal(c)
	}
}

// KC_LIVE=1 asks the real publishers, and the sites in the directory.
func TestLive(t *testing.T) {
	if os.Getenv("KC_LIVE") == "" {
		t.Skip()
	}
	l, failed := Fetch(context.Background(), Feeds, nil)
	t.Log(len(l), "stories; failed:", failed)
	for _, s := range Load("").Pick(l, 12) {
		t.Log(s.Source, "|", s.Title, "|", s.Time.Format(time.RFC822), "|", s.URL)
	}
	for _, s := range l {
		if s.Time.IsZero() {
			t.Error("no date", s.Source, s.Title)
			break
		}
	}
}
