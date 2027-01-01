package start

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Many outlets report the same thing. Their reports become one story with the plainest
// headline, and how many different outlets carry it says how much it matters. This and
// nearness, both worked out on this Mac, come from The World Now (news.sala.company),
// whose headlines are also one of the sources: one address, the same for everyone.

type worldItem struct {
	Title     string
	URL       string
	Source    string
	Category  string
	Published time.Time
	Summary   string
	Geo       []string
	Social    any
}

// parseWorld reads the headlines of news.sala.company.
func parseWorld(r io.Reader, f Feed) (out []Story, err error) {
	var d struct{ Items []worldItem }
	if err := json.NewDecoder(r).Decode(&d); err != nil {
		return nil, err
	}
	for _, x := range d.Items {
		if privacy.Site(x.URL) == "" || privacy.Local(x.URL) || x.Source == "" || time.Since(x.Published) > 24*time.Hour {
			continue
		}
		s := Story{Title: plain(x.Title, 200), URL: x.URL, Source: plain(x.Source, 60), Time: x.Published, about: plain(x.Summary, 400), geo: x.Geo, Feed: f.Name, minor: !established[strings.ToLower(x.Source)]}
		if s.Title == "" || junk.MatchString(s.Title) {
			continue
		}
		near := ring(x.Geo)
		switch {
		case near <= 1:
			s.Topic = nearTopic
		case x.Category == "local":
			continue // local to somewhere else
		case x.Category == "tech":
			s.Topic = "Technology"
		case x.Category == "biz":
			s.Topic = "Business"
		default:
			s.Topic = "World"
		}
		out = append(out, s)
	}
	if len(out) == 0 {
		return nil, errors.New("no stories found")
	}
	return out, nil
}

const nearTopic = "Near you"

var (
	junk    = regexp.MustCompile(`(?i)^(watch live|live:?$|photos?:|in pictures|horoscope|crossword|wordle|quiz)|\b(promo codes?|coupon|horoscope|lottery results|wordle (hints?|answer)|best deals)\b`)
	opinion = regexp.MustCompile(`(?i)^(opinion|analysis|editorial|comment|video|watch|podcast|explainer|live)\b|\?$|^(why|how|what|who) `)
)

var established = func() map[string]bool {
	m := map[string]bool{}
	for _, s := range strings.Split("reuters|associated press|ap news|ap|afp|bbc|bbc news|bbc middle east|bbc business|al jazeera|الجزيرة|the guardian|guardian|the new york times|new york times|nyt|the washington post|cnn|cnbc|bloomberg|financial times|ft|the economist|wall street journal|wsj|npr|dw|france 24|france24|sky news|nbc news|cbs news|abc news|axios|politico|arab news|al arabiya|العربية|the national|gulf news|khaleej times|arab times|kuwait times|times kuwait|kuna|qna|wam|spa|asharq al-awsat|le monde|el país|nikkei asia|nhk|scmp|the hindu|haaretz|times of israel|middle east eye|ars technica|the verge|techcrunch|wired|nature|science", "|") {
		m[s] = true
	}
	return m
}()

var wires = map[string]bool{"reuters": true, "associated press": true, "ap news": true, "ap": true, "afp": true, "kuna": true}

func (s Story) weight() float64 {
	switch k := strings.ToLower(s.Source); {
	case wires[k]:
		return 1.2
	case !s.minor:
		return 1
	}
	return .35
}

// Where this computer is, by its time zone, and what lies around it.
var around = []string{"KW SA AE QA BH OM", "IQ IR YE JO LB SY PS IL EG TR", "GB IE FR DE NL BE ES PT IT CH AT SE NO DK FI PL", "US CA MX", "IN PK BD LK NP", "MY ID SG TH PH VN", "MA DZ TN LY", "AU NZ", "JP KR CN TW HK"}

var zones = map[string]string{"Asia/Kuwait": "KW", "Asia/Riyadh": "SA", "Asia/Dubai": "AE", "Asia/Qatar": "QA", "Asia/Bahrain": "BH", "Asia/Muscat": "OM", "Asia/Baghdad": "IQ", "Asia/Tehran": "IR", "Asia/Aden": "YE", "Asia/Amman": "JO", "Asia/Beirut": "LB", "Asia/Damascus": "SY", "Asia/Gaza": "PS", "Asia/Hebron": "PS", "Asia/Jerusalem": "IL", "Africa/Cairo": "EG", "Europe/Istanbul": "TR",
	"Europe/London": "GB", "Europe/Dublin": "IE", "Europe/Paris": "FR", "Europe/Berlin": "DE", "Europe/Amsterdam": "NL", "Europe/Brussels": "BE", "Europe/Madrid": "ES", "Europe/Lisbon": "PT", "Europe/Rome": "IT", "Europe/Zurich": "CH", "Europe/Vienna": "AT", "Europe/Stockholm": "SE", "Europe/Oslo": "NO", "Europe/Copenhagen": "DK", "Europe/Helsinki": "FI", "Europe/Warsaw": "PL",
	"America/New_York": "US", "America/Chicago": "US", "America/Denver": "US", "America/Los_Angeles": "US", "America/Phoenix": "US", "America/Toronto": "CA", "America/Vancouver": "CA", "America/Mexico_City": "MX", "Asia/Kolkata": "IN", "Asia/Karachi": "PK", "Asia/Dhaka": "BD", "Asia/Colombo": "LK", "Asia/Kathmandu": "NP", "Asia/Kuala_Lumpur": "MY", "Asia/Jakarta": "ID", "Asia/Singapore": "SG", "Asia/Bangkok": "TH", "Asia/Manila": "PH", "Asia/Ho_Chi_Minh": "VN",
	"Africa/Casablanca": "MA", "Africa/Algiers": "DZ", "Africa/Tunis": "TN", "Africa/Tripoli": "LY", "Australia/Sydney": "AU", "Australia/Melbourne": "AU", "Pacific/Auckland": "NZ", "Asia/Tokyo": "JP", "Asia/Seoul": "KR", "Asia/Shanghai": "CN", "Asia/Taipei": "TW", "Asia/Hong_Kong": "HK"}

// ring is 0 for the user's country, 1 for its neighbours, 2 for the wider region (for the
// Gulf, the Middle East) and 3 for elsewhere.
func ring(geo []string) int {
	home := zones[Zone()]
	if home == "" {
		return 3
	}
	best := 3
	for _, g := range geo {
		for i, l := range around {
			if g == home {
				return 0
			} else if strings.Contains(l, g) && strings.Contains(l, home) {
				best = min(best, 1)
			} else if i < 2 && strings.Contains(around[0]+" "+around[1], g) && strings.Contains(around[0]+" "+around[1], home) {
				best = min(best, 2)
			}
		}
	}
	return best
}

// Report is another outlet's account of a story.
type Report struct {
	Source string `json:"source"`
	Title  string `json:"title"`
	URL    string `json:"url"`
}

type group struct {
	words   map[string]bool
	stories []Story
}

// gather joins reports of the same thing: three telling words in common, or two that are
// a third of all they use.
func gather(all []Story) (out []*group) {
	all = slices.Clone(all)
	sort.SliceStable(all, func(i, j int) bool { return all[i].Time.After(all[j].Time) })
	by := map[string][]*group{}
	for _, s := range all {
		var w []string
		for _, x := range Words(s.Title) {
			if len([]rune(x)) >= 4 {
				w = append(w, x)
			}
		}
		n := map[*group]int{}
		for _, x := range w {
			for _, g := range by[x] {
				n[g]++
			}
		}
		var to *group
		best := 0.0
		for g, k := range n {
			share := float64(k) / float64(len(g.words)+len(w)-k)
			if (k >= 3 && share >= .2 || k >= 2 && share >= .34) && share > best && !s.Time.IsZero() && g.stories[0].Time.Sub(s.Time).Abs() < 36*time.Hour {
				best, to = share, g
			}
		}
		if to == nil {
			to = &group{words: map[string]bool{}}
			for _, x := range w {
				to.words[x] = true
				by[x] = append(by[x], to)
			}
			out = append(out, to)
		}
		to.stories = append(to.stories, s)
	}
	return
}

// told makes one story of a group.
func (g *group) told(now time.Time) (s Story, heat float64) {
	lead, best := 0, -1.0
	outlets := map[string]float64{}
	var burst []time.Time
	for i, x := range g.stories {
		v := x.weight()
		if old, seen := outlets[x.Source]; !seen || v > old {
			if !seen && v >= 1 {
				burst = append(burst, x.Time)
			}
			outlets[x.Source] = v
		}
		if opinion.MatchString(x.Title) {
			v *= .4
		}
		if privacy.Site(x.URL) == "google.com" { // a detour that also tells Google
			v *= .5
		}
		if n := len([]rune(x.Title)); n < 25 || n > 130 {
			v *= .8
		}
		if v > best {
			lead, best = i, v
		}
	}
	s = g.stories[lead]
	fresh := s.Time
	for _, x := range g.stories {
		if x.Time.After(fresh) && !x.Time.After(now.Add(time.Hour)) {
			fresh = x.Time
		}
		if x.Source != s.Source && len(s.More) < 6 && !slices.ContainsFunc(s.More, func(r Report) bool { return r.Source == x.Source }) {
			s.More = append(s.More, Report{x.Source, x.Title, x.URL})
		}
		if len(x.geo) > 0 && len(s.geo) == 0 {
			s.geo = x.geo
		}
		if x.Topic == nearTopic {
			s.Topic = nearTopic
		}
	}
	s.Reports = len(outlets)
	s.Time = fresh
	sort.Slice(burst, func(i, j int) bool { return burst[i].Before(burst[j]) })
	for i := 2; i < len(burst); i++ {
		if burst[i].Sub(burst[i-2]) < 90*time.Minute && now.Sub(burst[i]) < 3*time.Hour {
			s.Breaking = true
		}
	}
	for _, v := range outlets {
		heat += v
	}
	if !fresh.IsZero() {
		heat = (heat - .35) * math.Exp(-max(0, now.Sub(fresh).Hours())/4)
	} else {
		heat = 0
	}
	if s.Breaking {
		heat *= 1.5
	}
	return s, max(0, heat) * []float64{1.8, 1.4, 1.15, 1}[ring(s.geo)]
}

// Rising lists names that many outlets use in their latest headlines.
func Rising(all []Story, n int, now time.Time) []string {
	by, show := map[string]map[string]bool{}, map[string]string{}
	for _, s := range all {
		if s.Time.IsZero() || now.Sub(s.Time) > 8*time.Hour {
			continue
		}
		f := strings.FieldsFunc(s.Title, func(r rune) bool { return !unicode.IsLetter(r) && r != '-' })
		for i, x := range f {
			r := []rune(x)
			if i == 0 || len(r) < 4 || !unicode.IsUpper(r[0]) || slices.ContainsFunc(r[1:], unicode.IsUpper) && len(r) > 5 { // names stand in capitals within a sentence
				continue
			}
			w := Words(x)
			if len(w) != 1 {
				continue
			}
			if by[w[0]] == nil {
				by[w[0]] = map[string]bool{}
			}
			by[w[0]][s.Source] = true
			show[w[0]] = x
		}
	}
	type one struct {
		w string
		n int
	}
	var l []one
	for w, m := range by {
		if len(m) >= 4 {
			l = append(l, one{w, len(m)})
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].n > l[j].n || l[i].n == l[j].n && l[i].w < l[j].w })
	out := []string{}
	for _, x := range l[:min(n, len(l))] {
		out = append(out, show[x.w])
	}
	return out
}
