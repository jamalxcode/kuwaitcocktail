package start

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPrayers(t *testing.T) {
	c, ok := CityOf("Kuwait City")
	if !ok {
		t.Fatal("no city")
	}
	got := ""
	for _, p := range c.Prayers(time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)) {
		got += p.Name + p.At.Format(" 15:04 ")
	}
	t.Log(got)
	// The official table for 1 January: 5:18 6:42 11:52 14:42 17:01 18:22, give or take.
	want := []string{"05:18", "06:42", "11:52", "14:42", "17:01", "18:22"}
	for i, p := range c.Prayers(time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)) {
		w, _ := time.ParseInLocation("2006-01-02 15:04", "2027-01-01 "+want[i], p.At.Location())
		if p.At.Sub(w).Abs() > 3*time.Minute {
			t.Errorf("%s %s, not about %s", p.Name, p.At.Format("15:04"), want[i])
		}
	}
	for _, c := range Cities { // every day has six, in order
		for d := range 366 {
			l := c.Prayers(time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC).AddDate(0, 0, d))
			if len(l) != 6 {
				t.Fatal(c.Name, d, l)
			}
			for i := range l[1:] {
				if !l[i+1].At.After(l[i].At) {
					t.Fatal(c.Name, d, l)
				}
			}
		}
	}
}

func TestGroups(t *testing.T) {
	old := Zone
	Zone = func() string { return "Asia/Kuwait" }
	defer func() { Zone = old }()
	now := time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)
	s := func(title, src string, min int, geo ...string) Story {
		return Story{Title: title, Source: src, URL: "https://" + strings.ReplaceAll(strings.ToLower(src), " ", "") + ".example/" + fmt.Sprint(min), Time: now.Add(-time.Duration(min) * time.Minute), geo: geo}
	}
	l := gather([]Story{
		s("Why the Hormuz tanker collision matters?", "BBC News", 10),
		s("Two tankers in collision near Strait of Hormuz", "Reuters", 20, "OM"),
		s("Tankers collision in Hormuz strait, coastguard says", "Al Jazeera", 30),
		s("Parliament passes annual budget after long debate", "Reuters", 15),
	})
	if len(l) != 2 {
		t.Fatal(len(l))
	}
	st, heat := l[0].told(now)
	if st.Source != "Reuters" || st.Reports != 3 || len(st.More) != 2 || !st.Breaking {
		t.Fatalf("%+v", st)
	}
	if _, h := l[1].told(now); heat <= h {
		t.Fatal("three outlets, nearby, must count for more", heat, h)
	}
	if ring([]string{"KW"}) != 0 || ring([]string{"SA"}) != 1 || ring([]string{"EG"}) != 2 || ring([]string{"JP"}) != 3 {
		t.Fatal("rings")
	}
}

func TestWorld(t *testing.T) {
	now := time.Now().UTC().Format(time.RFC3339)
	l, err := parseWorld(strings.NewReader(`{"items":[
		{"title":"Good one about ports","url":"https://a.example/1","source":"Reuters","category":"world","published":"`+now+`","geo":["KW"]},
		{"title":"Inside","url":"http://192.168.1.1/","source":"X","category":"world","published":"`+now+`"},
		{"title":"Script","url":"javascript:alert(1)","source":"X","category":"world","published":"`+now+`"},
		{"title":"Ancient","url":"https://a.example/2","source":"X","category":"world","published":"2020-01-01T00:00:00Z"}]}`), Feed{Name: "The World Now"})
	if err != nil || len(l) != 1 || l[0].Feed != "The World Now" || l[0].minor {
		t.Fatal(l, err)
	}
}

func TestArrange(t *testing.T) {
	u := Load("")
	u.Pin(Link{"A", "https://a.example/"}, true, "")
	u.Pin(Link{"B", "https://b.example/"}, true, "https://a.example/")
	u.Pin(Link{"Bad", "javascript:1"}, true, "")
	u.SetOwn("", &Shelf{Name: "Mine", Sites: []Link{{"A", "https://a.example/"}, {"", "file:///etc"}}})
	u.SetOrder([]string{"notec", "newsc"})
	if p := u.Pins(); len(p) != 2 || p[0].Name != "B" {
		t.Fatal(p)
	}
	v := Load("")
	v.Pin(Link{"C", "https://c.example/"}, true, "")
	v.SetNote("here")
	u.SetNote("there")
	v.Merge(u.Save())
	v.Merge(u.Save()) // twice changes nothing
	if len(v.Pins()) != 3 || len(v.Own()) != 1 || len(v.Own()[0].Sites) != 1 || v.Order()[0] != "notec" || v.Note() != "here\n\nthere" {
		t.Fatal(v.Save())
	}
	u.SetOwn("Mine", nil)
	u.Pin(Link{URL: "https://a.example/"}, false, "")
	if len(u.Own()) != 0 || len(u.Pins()) != 1 {
		t.Fatal(u.Save())
	}
}

// With KC_NEWS set to a folder holding the site's files, shows what a user would see.
func TestSample(t *testing.T) {
	dir := os.Getenv("KC_NEWS")
	if dir == "" {
		t.Skip()
	}
	var all []Story
	for _, f := range []string{"n-near-start.json", "n-feed-start.json"} {
		r, err := os.Open(dir + "/" + f)
		if err != nil {
			t.Fatal(err)
		}
		l, err := parseWorld(r, Feed{Name: "w"})
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, l...)
	}
	at := time.Now()
	got := Load("").Pick(all, 24)
	t.Log(len(all), time.Since(at), "rising", Rising(all, 6, time.Now()))
	for _, s := range got {
		t.Log(s.Reports, s.Breaking, s.Topic, "|", s.Source, "|", s.Title)
	}
}
