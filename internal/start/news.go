package start

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html/charset"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Feed is a public list of headlines. Every feed in use is fetched whatever the user
// reads, so that what is fetched says nothing about interests; those only order the
// stories, on this Mac.
type Feed struct {
	Topic, Name, URL string
}

var Feeds = []Feed{
	{nearTopic, "The World Now", "https://news.sala.company/near-start.json"},
	{"World", "The World Now", "https://news.sala.company/feed-start.json"},
	{"World", "BBC News", "https://feeds.bbci.co.uk/news/world/rss.xml"},
	{"World", "Al Jazeera", "https://www.aljazeera.com/xml/rss/all.xml"},
	{"Kuwait & Gulf", "Arab Times", "https://www.arabtimesonline.com/rssFeed/47/"},
	{"Kuwait & Gulf", "BBC Middle East", "https://feeds.bbci.co.uk/news/world/middle_east/rss.xml"},
	{"عربي", "الجزيرة", "https://www.aljazeera.net/aljazeerarss/a7c186be-1baa-4bd4-9d80-a84db769f779/73d0e1b4-532f-45ef-b135-bfdff8b8cab9"},
	{"Technology", "Ars Technica", "https://feeds.arstechnica.com/arstechnica/index"},
	{"Technology", "The Verge", "https://www.theverge.com/rss/index.xml"},
	{"AI", "The Decoder", "https://the-decoder.com/feed/"},
	{"Building & startups", "TechCrunch", "https://techcrunch.com/feed/"},
	{"Building & startups", "Hacker News", "https://hnrss.org/frontpage"},
	{"Building & startups", "DEV", "https://dev.to/feed"},
	{"Apple", "9to5Mac", "https://9to5mac.com/feed/"},
	{"Security", "BleepingComputer", "https://www.bleepingcomputer.com/feed/"},
	{"Business", "BBC Business", "https://feeds.bbci.co.uk/news/business/rss.xml"},
	{"Business", "CNBC", "https://www.cnbc.com/id/100003114/device/rss/rss.html"},
	{"Science", "ScienceDaily", "https://www.sciencedaily.com/rss/top/science.xml"},
	{"Science", "NASA", "https://www.nasa.gov/feed/"},
	{"Health", "BBC Health", "https://feeds.bbci.co.uk/news/health/rss.xml"},
	{"Sport", "BBC Sport", "https://feeds.bbci.co.uk/sport/rss.xml"},
	{"Games", "Eurogamer", "https://www.eurogamer.net/feed"},
	{"Cars", "Motor1", "https://www.motor1.com/rss/news/all/"},
}

func Topics() (out []string) {
	for _, f := range Feeds {
		if !slices.Contains(out, f.Topic) {
			out = append(out, f.Topic)
		}
	}
	return
}

type Story struct {
	Title  string    `json:"title"`
	URL    string    `json:"url"`
	Source string    `json:"source"`
	Topic  string    `json:"topic"`
	Time   time.Time `json:"time"`
	Why    string    `json:"why,omitempty"` // the interest it matches

	Reports  int      `json:"reports"` // outlets that carry it
	More     []Report `json:"more,omitempty"`
	Breaking bool     `json:"breaking,omitempty"`

	Feed string `json:"-"` // name of the feed it came from

	about string
	geo   []string // countries it is about
	minor bool     // not from a well-known outlet
	pic   string   // address of its picture
}

type entry struct {
	Title string `xml:"title"`
	Links []struct {
		Href string `xml:"href,attr"`
		Rel  string `xml:"rel,attr"`
		Text string `xml:",chardata"`
	} `xml:"link"`
	GUID      string `xml:"guid"`
	About     string `xml:"description"`
	Summary   string `xml:"summary"`
	PubDate   string `xml:"pubDate"`
	Date      string `xml:"date"`
	Published string `xml:"published"`
	Updated   string `xml:"updated"`

	Media   []media `xml:"http://search.yahoo.com/mrss/ content"`
	Group   []media `xml:"http://search.yahoo.com/mrss/ group>content"`
	Thumbs  []media `xml:"http://search.yahoo.com/mrss/ thumbnail"`
	Files   []media `xml:"enclosure"`
	Encoded string  `xml:"http://purl.org/rss/1.0/modules/content/ encoded"`
	Body    string  `xml:"http://www.w3.org/2005/Atom content"`
}

type media struct {
	URL    string `xml:"url,attr"`
	Type   string `xml:"type,attr"`
	Medium string `xml:"medium,attr"`
}

var tags = regexp.MustCompile(`<[^>]*>`)

func plain(s string, n int) string {
	s = strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(html.UnescapeString(s), " "))), " ")
	if r := []rune(s); len(r) > n {
		s = string(r[:n]) + "…"
	}
	return s
}

func date(s ...string) time.Time {
	for _, v := range s {
		for _, f := range []string{time.RFC1123Z, time.RFC1123, time.RFC3339, "Mon, 2 Jan 2006 15:04:05 -0700", "Mon, 2 Jan 2006 15:04:05 MST", "Mon, 02 Jan 2006 15:04 MST", "2006-01-02"} {
			if t, err := time.Parse(f, strings.TrimSpace(v)); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}

// Parse reads RSS, RDF or Atom.
func Parse(r io.Reader, f Feed) (out []Story, err error) {
	d := xml.NewDecoder(r)
	d.Strict, d.Entity, d.CharsetReader = false, xml.HTMLEntity, charset.NewReaderLabel
	base, _ := url.Parse(f.URL)
	for len(out) < 60 {
		t, err := d.Token()
		if err != nil {
			if len(out) > 0 || errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		s, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		if s.Name.Local == "html" {
			return nil, errors.New("this is a web page, not a feed")
		}
		if s.Name.Local != "item" && s.Name.Local != "entry" {
			continue
		}
		var e entry
		if d.DecodeElement(&e, &s) != nil {
			break
		}
		link := ""
		for _, l := range e.Links {
			if v := strings.TrimSpace(l.Href + l.Text); v != "" && (link == "" || l.Rel == "alternate") && l.Rel != "self" && l.Rel != "enclosure" {
				link = v
			}
		}
		if link == "" {
			link = strings.TrimSpace(e.GUID)
		}
		u, err := base.Parse(link)
		if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
			continue
		}
		q := u.Query() // marks that only tell the publisher where a reader came from
		for k := range q {
			if strings.HasPrefix(k, "utm_") || strings.HasPrefix(k, "at_") {
				q.Del(k)
			}
		}
		u.RawQuery = q.Encode()
		if title := plain(e.Title, 200); title != "" {
			out = append(out, Story{Title: title, URL: u.String(), Source: f.Name, Topic: f.Topic, Time: date(e.PubDate, e.Published, e.Date, e.Updated), about: plain(e.About+" "+e.Summary, 400), Feed: f.Name, pic: e.picture(base)})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no stories found")
	}
	return out, nil
}

// Client fetches feeds: no cookies, nothing about the user, and only encrypted.
var Client = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) > 3 || r.URL.Scheme != "https" || privacy.Local(r.URL.String()) {
		return errors.New("unexpected redirect refused")
	}
	return nil
}}

func fetch(ctx context.Context, f Feed) ([]Story, error) {
	r, err := http.NewRequestWithContext(ctx, "GET", f.URL, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", agentName)
	p, err := Client.Do(r)
	if err != nil {
		return nil, err
	}
	defer p.Body.Close()
	if p.StatusCode != 200 {
		return nil, fmt.Errorf("answered %d", p.StatusCode)
	}
	if strings.HasSuffix(f.URL, ".json") {
		return parseWorld(io.LimitReader(p.Body, 8<<20), f)
	}
	return Parse(io.LimitReader(p.Body, 4<<20), f)
}

// Fetch reads feeds at once. failed names those that did not answer. If some take long,
// soon is given what has come by then, once.
func Fetch(ctx context.Context, feeds []Feed, soon func([]Story)) (out []Story, failed []string) {
	got, errs := make([][]Story, len(feeds)), make([]error, len(feeds))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for i, f := range feeds {
		wg.Go(func() {
			l, err := fetch(ctx, f)
			mu.Lock()
			defer mu.Unlock()
			got[i], errs[i] = l, err
		})
	}
	if soon != nil {
		t := time.AfterFunc(patience, func() {
			mu.Lock()
			l := slices.Concat(got...)
			mu.Unlock()
			if len(l) > 0 {
				soon(l)
			}
		})
		defer t.Stop()
	}
	wg.Wait()
	for i := range feeds {
		out = append(out, got[i]...)
		if errs[i] != nil && !slices.Contains(failed, feeds[i].Name) {
			failed = append(failed, feeds[i].Name)
		}
	}
	return
}

var patience = 1500 * time.Millisecond

// Pick orders stories by what the user reads about, how new they are, and variety.
func (u *Use) Pick(all []Story, n int) []Story { return u.pick(all, n, true) }

// Latest orders them without regard to what the user reads.
func (u *Use) Latest(all []Story, n int) []Story { return u.pick(all, n, false) }

func (u *Use) pick(all []Story, n int, mine bool) []Story {
	u.mu.Lock()
	words, now := map[string]float64{}, u.Now()
	sites := map[string]float64{}
	if mine {
		words = u.interests()
		for k, s := range u.d.Sites {
			sites[k] = faded(s.Score, s.Last, now, siteLife)
		}
	}
	u.mu.Unlock()
	topics := map[string]float64{}
	for _, c := range Directory {
		for _, s := range c.Sites {
			topics[c.News] += min(sites[privacy.Site(s.URL)], 5)
		}
	}
	groups := gather(all)
	all, heat := make([]Story, len(groups)), make([]float64, len(groups))
	for i, g := range groups {
		all[i], heat[i] = g.told(now)
	}
	// A word that many headlines share says little.
	often := map[string]int{}
	split := make([][2][]string, len(all))
	for i, s := range all {
		split[i] = [2][]string{Words(s.Title), Words(s.about)}
		for _, w := range split[i][0] {
			often[w]++
		}
	}
	type scored struct {
		Story
		v float64
	}
	var l []scored
	seen := map[string]bool{}
	for i, s := range all {
		if seen[s.URL] {
			continue
		}
		seen[s.URL] = true
		age := 24.0
		if !s.Time.IsZero() {
			age = max(0, now.Sub(s.Time).Hours())
		}
		if age > 24*14 {
			continue
		}
		v, best := 1.0, 0.0
		for j, part := range split[i] {
			for _, w := range part {
				x := math.Sqrt(words[w]) * 2 / (1 + math.Log1p(float64(often[w]))/2)
				if j == 1 {
					x /= 3
				}
				if v += x; x > best && j == 0 {
					best, s.Why = x, w
				}
			}
		}
		v += min(sites[privacy.Site(s.URL)], 4)/2 + min(topics[s.Topic], 10)/5
		if s.minor && best == 0 && heat[i] < 1 { // one small outlet, about nothing the user reads
			continue
		}
		v = v*math.Pow(.5, age/30) + heat[i]*.9
		l = append(l, scored{s, v})
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].v > l[j].v })
	out, src, top, told := []Story{}, map[string]int{}, map[string]int{}, map[string]int{}
	for len(out) < n && len(l) > 0 { // each further story of a source or topic has to be better
		best, at := -1.0, 0
		for i, s := range l {
			if v := s.v * math.Pow(.6, float64(src[s.Source])) * math.Pow(.8, float64(top[s.Topic])) * again(s.Title, told); v > best {
				best, at = v, i
			}
		}
		s := l[at].Story
		src[s.Source]++
		top[s.Topic]++
		for _, w := range Words(s.Title) {
			told[w]++
		}
		out = append(out, s)
		l = slices.Delete(l, at, at+1)
	}
	return out
}

// again is less for a headline that shares several words with those already chosen.
func again(title string, told map[string]int) float64 {
	n := 0
	for _, w := range Words(title) {
		if told[w] > 0 && len([]rune(w)) >= 4 {
			n++
		}
	}
	return math.Pow(.6, float64(max(0, n-1)))
}
