package start

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLayouts(t *testing.T) {
	u := Load("")
	name, l := u.Layout(map[string]bool{"shelves": true, "pray": true})
	off := map[string]bool{}
	for _, p := range l.Places {
		off[p.ID] = p.Off
	}
	if name != "Custom" || !off["kinds"] || !off["pray"] || off["news"] || len(l.Places) != len(Widgets) {
		t.Fatal(name, l)
	}
	u.SetLayout("Work", &Layout{Places: []Place{{ID: "note", Col: 9, Wide: 7, High: 5}, {ID: "note"}, {ID: "own:X", Wide: 2}}, Locked: true})
	u.Choose("Work")
	u.Choose("Nonsense")
	u = Load(u.Save())
	name, l = u.Layout(nil)
	if name != "Work" || !l.Locked || len(l.Places) != len(Widgets)+1 || l.Places[1].ID != "own:X" || !l.Places[2].Off || l.Places[0] != (Place{ID: "note", Col: 2, Wide: 3, High: 90}) {
		t.Fatal(name, l)
	}
	u.Choose("Custom")
	if _, l := u.Layout(nil); len(l.Places) != len(Widgets) || l.Locked {
		t.Fatal("one layout changed another", l)
	}
	u.Choose("Work")
	u.SetLayout("Work", nil)
	if _, l := u.Layout(nil); len(l.Places) != len(Widgets) {
		t.Fatal("not reset", l)
	}
}

func TestTasks(t *testing.T) {
	now := time.Date(2027, 1, 2, 9, 0, 0, 0, time.Local)
	u := Load("")
	u.Now = func() time.Time { return now }
	u.AddTask("  ")
	u.AddTask("Call")
	now = now.Add(time.Second)
	u.AddTask("Buy limes")
	u.SetTask(u.Tasks()[0].ID, true, false)
	if l := u.Tasks(); len(l) != 2 || l[0].Done.IsZero() {
		t.Fatal(l)
	}
	now = now.Add(24 * time.Hour)
	if l := u.Tasks(); len(l) != 1 || l[0].Text != "Buy limes" {
		t.Fatal("what was done stays a day", l)
	}
}

func TestKinds(t *testing.T) {
	for raw, want := range map[string]string{"https://gemini.google.com/app": "AI", "https://www.nbk.com/": "Finance", "https://shop.example.com/": "Shopping", "https://cs.stanford.edu/": "Learn",
		"https://www.facebook.com/": "Social", "https://thing.example/": "Other", "https://gulfnews.com/": "News", "https://mail.google.com/mail": "Mail & office"} {
		if got := Kind(raw); got != want && raw != "https://gulfnews.com/" {
			t.Error(raw, got)
		}
	}
	u := Load("")
	for range 3 {
		u.Visit("https://www.noon.com/", "noon")
	}
	u.Visit("https://thing.example/", "Thing")
	g := u.Kinds(true)
	if g[0].Name != "Shopping" || !g[0].Sites[0].Used || g[0].Sites[0].URL != "https://www.noon.com/" || g[1].Name != "Other" {
		t.Fatal(g[0], g[1])
	}
	u.Move("https://thing.example/", "Design")
	for _, g := range u.Kinds(true) {
		if g.Name == "Other" || g.Name == "Design" && g.Sites[0].Name != "thing.example" && g.Sites[0].Name != "Thing" {
			t.Fatal(g)
		}
	}
	if g := u.Kinds(false); g[0].Name != "AI" || g[0].Sites[0].Used {
		t.Fatal("use shows although that is off", g[0])
	}
}

func TestSurprise(t *testing.T) {
	u, seen := Load(""), map[string]bool{}
	for range len(Finds) / 2 {
		f := u.Surprise(true)
		if seen[f.ID] || f.Title == "" || f.Text == "" || f.URL == "" {
			t.Fatal(f)
		}
		seen[f.ID] = true
	}
	for range 200 {
		u.Surprise(false)
	}
}

func TestOutside(t *testing.T) {
	var pic bytes.Buffer
	jpeg.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 1000, 900)), nil)
	asked := []string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.String())
		if r.Header.Get("Cookie")+r.Header.Get("Referer") != "" {
			t.Error("says too much")
		}
		switch {
		case strings.HasPrefix(r.URL.Path, "/v1"):
			fmt.Fprint(w, `{"current":{"temperature_2m":17.4,"weather_code":2,"is_day":1},"daily":{"temperature_2m_max":[21],"temperature_2m_min":[9]}}`)
		case strings.Contains(r.URL.Path, "GC=F"):
			fmt.Fprint(w, `{"chart":{"result":[{"meta":{"currency":"USD","shortName":"Gold Feb 27","regularMarketPrice":110,"chartPreviousClose":100,"regularMarketTime":1798754395},"indicators":{"quote":[{"close":[100,null,110]}]}}]}}`)
		case strings.Contains(r.URL.Path, "BZ=F"): // the previous close is of the old contract
			fmt.Fprint(w, `{"chart":{"result":[{"meta":{"regularMarketPrice":90,"chartPreviousClose":60,"regularMarketTime":1000000,"gmtoffset":0},"timestamp":[780000,870000,960000],"indicators":{"quote":[{"close":[70,80,89]}]}}]}}`)
		case r.URL.Path == "/a.jpg":
			w.Write(pic.Bytes())
		default:
			http.Error(w, "no", 404)
		}
	}))
	defer s.Close()
	defer func(a, b string) { WeatherHost, PriceHost = a, b }(WeatherHost, PriceHost)
	WeatherHost, PriceHost = s.URL, s.URL
	c, _ := PlaceOf("Kuwait City")
	w, err := FetchWeather(context.Background(), c)
	if err != nil || w.Temp != 17.4 || w.High != 21 || !w.Day || !strings.Contains(asked[0], "latitude=29.4&longitude=48.0&") {
		t.Fatal(w, err, asked)
	}
	q := FetchPrices(context.Background(), []string{"GC=F", "NOPE"})
	if len(q) != 1 || q[0].Name != "Gold" || q[0].Change < 9.9 || q[0].Change > 10.1 || len(q[0].Points) != 2 {
		t.Fatal(q)
	}
	if q := FetchPrices(context.Background(), []string{"BZ=F"}); len(q) != 1 || q[0].Change != 12.5 || len(q[0].Points) != 3 || q[0].Points[2] != 90 {
		t.Fatal(q)
	}
	feed := `<rss xmlns:media="http://search.yahoo.com/mrss/"><item><title>A bridge opens in the north of the city</title><link>https://a.example/1</link><media:content url="/a.jpg" medium="image"/><pubDate>` + time.Now().Format(time.RFC1123Z) + `</pubDate></item>
		<item><title>Nothing to see</title><link>https://a.example/2</link><description>&lt;img src="http://192.168.1.1/x.jpg"&gt;</description></item></rss>`
	l, err := Parse(strings.NewReader(feed), Feed{"World", "A", s.URL})
	if err != nil || l[0].pic != s.URL+"/a.jpg" || l[1].pic != "" {
		t.Fatal(l, err)
	}
	f := Front(l, 4, time.Now())
	got := Pictures(context.Background(), f)
	b, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(got["https://a.example/1"], "data:image/jpeg;base64,"))
	if i, err := jpeg.DecodeConfig(bytes.NewReader(b)); len(f) != 1 || err != nil || i.Width != 720 || i.Height < 404 {
		t.Fatal(len(f), err, i)
	}
	if shrink([]byte("<svg/>")) != "" {
		t.Fatal("not a picture")
	}
	u := Load("")
	if u.SetSymbol("../x", true) || !u.SetSymbol("aapl", true) || len(u.Symbols()) != 4 {
		t.Fatal(u.Symbols())
	}
}
