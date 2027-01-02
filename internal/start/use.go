// Package start makes the browser's own start page personal: which sites come first,
// which news matters, and a directory to explore. It learns only from what the user
// does, and its caller keeps what it learned encrypted on this Mac.
package start

import (
	"encoding/json"
	"maps"
	"math"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

const (
	siteLife = 14 * 24 * time.Hour // after this long a visit counts half
	wordLife = 21 * 24 * time.Hour
	maxSites = 200
	maxWords = 400
	known    = 1.5 // a word counts as an interest after a second page
)

type Site struct {
	URL   string    `json:"url"`
	Title string    `json:"title"`
	Score float64   `json:"score"`
	Last  time.Time `json:"last"`
}

type word struct {
	Score float64   `json:"s"`
	Last  time.Time `json:"t"`
}

type data struct {
	Sites  map[string]Site `json:"sites"`
	Words  map[string]word `json:"words"`
	Hidden []string        `json:"hidden"` // sites that should not be shown
	Muted  []string        `json:"muted"`  // words that are no interest
	Note   string          `json:"note"`
	Feeds  []string        `json:"feeds"` // the user's own
	Seeded bool            `json:"seeded"`
	Pins   []Link          `json:"pins"`  // sites kept in front
	Own    []Shelf         `json:"own"`   // shelves of the user's own
	Order  []string        `json:"order"` // of the cards, by name; before there were layouts

	Layout  string            `json:"layout,omitempty"`
	Layouts map[string]Layout `json:"layouts,omitempty"` // those the user changed
	Tasks   []Task            `json:"tasks,omitempty"`
	Moved   map[string]string `json:"moved,omitempty"`   // site → group the user put it in
	Days    []Day             `json:"days,omitempty"`    // counted down to
	Clocks  []Clock           `json:"clocks,omitempty"`  // the time elsewhere
	Symbols []string          `json:"symbols,omitempty"` // prices to watch; nil for the usual ones
	Found   []string          `json:"found,omitempty"`   // surprises already seen
}

// Use is what was learned. It is safe for concurrent use.
type Use struct {
	mu  sync.Mutex
	d   data
	Now func() time.Time
}

func Load(raw string) *Use {
	u := &Use{Now: time.Now}
	if raw != "" {
		json.Unmarshal([]byte(raw), &u.d)
	}
	u.fill()
	return u
}

func (u *Use) fill() {
	if u.d.Sites == nil {
		u.d.Sites = map[string]Site{}
	}
	if u.d.Words == nil {
		u.d.Words = map[string]word{}
	}
}

// Save returns the value to store, or "" when there is nothing.
func (u *Use) Save() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.d.Sites)+len(u.d.Words)+len(u.d.Hidden)+len(u.d.Muted)+len(u.d.Feeds)+len(u.d.Note)+len(u.d.Pins)+len(u.d.Own)+len(u.d.Order)+len(u.d.Layout)+len(u.d.Layouts)+len(u.d.Tasks)+len(u.d.Days)+len(u.d.Clocks)+len(u.d.Moved)+len(u.d.Symbols)+len(u.d.Found) == 0 && u.d.Symbols == nil && !u.d.Seeded {
		return ""
	}
	b, _ := json.Marshal(u.d)
	return string(b)
}

// Forget drops what was learned. What the user wrote stays.
func (u *Use) Forget() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.d.Sites, u.d.Words, u.d.Hidden, u.d.Muted, u.d.Moved, u.d.Found = nil, nil, nil, nil, nil, nil
	u.fill()
}

func faded(score float64, last, now time.Time, life time.Duration) float64 {
	return score * math.Pow(.5, max(0, now.Sub(last).Hours())/life.Hours())
}

// Seed starts from visits counted elsewhere, once. It reports whether it did.
func (u *Use) Seed(sites []Site) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.d.Seeded {
		return false
	}
	u.d.Seeded = true
	for _, s := range sites {
		if k := privacy.Site(s.URL); k != "" && !privacy.Local(s.URL) && u.d.Sites[k].Score < s.Score {
			u.d.Sites[k] = s
		}
	}
	return true
}

// Drop forgets one website.
func (u *Use) Drop(site string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.d.Sites, site)
	if _, ok := u.d.Moved[site]; ok {
		u.d.Moved = maps.Clone(u.d.Moved)
		delete(u.d.Moved, site)
	}
	u.d.Hidden = slices.DeleteFunc(u.d.Hidden, func(s string) bool { return s == site })
}

// Visit counts a stay on a website. undo takes it back.
func (u *Use) Visit(raw, title string) (undo func()) {
	site := privacy.Site(raw)
	p, err := url.Parse(raw)
	if site == "" || err != nil || privacy.Local(raw) {
		return func() {}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	now := u.Now()
	was, had := u.d.Sites[site]
	s := Site{URL: p.Scheme + "://" + p.Host + "/", Title: site, Score: faded(was.Score, was.Last, now, siteLife) + 1, Last: now}
	if strings.Trim(p.Path, "/") == "" && p.RawQuery == "" && title != "" && !private(p.Hostname()) {
		s.Title = title
	} else if had && was.URL == s.URL {
		s.Title = was.Title
	}
	u.d.Sites[site] = s
	trim(u.d.Sites, maxSites, func(s Site) float64 { return faded(s.Score, s.Last, now, siteLife) })
	return func() {
		u.mu.Lock()
		defer u.mu.Unlock()
		if had {
			u.d.Sites[site] = was
		} else {
			delete(u.d.Sites, site)
		}
	}
}

// Read learns from the title of a page. undo takes it back.
func (u *Use) Read(raw, title string) (undo func()) {
	p, err := url.Parse(raw)
	if err != nil || privacy.Site(raw) == "" || privacy.Local(raw) || private(p.Hostname()) {
		return func() {}
	}
	own := strings.Split(strings.ToLower(p.Hostname()), ".")
	u.mu.Lock()
	defer u.mu.Unlock()
	now, was := u.Now(), map[string]word{}
	for _, w := range Words(title) {
		if slices.ContainsFunc(own, func(o string) bool { return o == w || len(w) > 3 && strings.Contains(o, w) }) {
			continue // the name of the site itself
		}
		o := u.d.Words[w]
		was[w] = o
		u.d.Words[w] = word{faded(o.Score, o.Last, now, wordLife) + 1, now}
	}
	trim(u.d.Words, maxWords, func(w word) float64 { return faded(w.Score, w.Last, now, wordLife) })
	return func() {
		u.mu.Lock()
		defer u.mu.Unlock()
		for w, o := range was {
			if o.Score == 0 {
				delete(u.d.Words, w)
			} else {
				u.d.Words[w] = o
			}
		}
	}
}

// Titles there tell about letters, money or health rather than interests.
var personal = regexp.MustCompile(`(?i)(^|[.-])(web)?(mail|inbox|outlook|accounts?|login|signin|auth|bank|banking|pay|paypal|wallet|health|patient|clinic|messages|chat|whatsapp|telegram|messenger|drive|docs)([.-]|$)|bank\.|(^|\.)(office|icloud|live)\.com$`)

func private(host string) bool { return personal.MatchString(host) }

func trim[T any](m map[string]T, n int, score func(T) float64) {
	if len(m) <= n {
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return score(m[keys[i]]) > score(m[keys[j]]) })
	for _, k := range keys[n*9/10:] { // some room, so that new ones have a chance
		delete(m, k)
	}
}

// Words splits a title into the ones that say what it is about, each once.
func Words(title string) (out []string) {
	for _, w := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r)
	}) {
		r := []rune(w)
		if r[0] > 0x600 && r[0] < 0x700 && len(r) > 4 { // the Arabic article
			w = strings.TrimPrefix(w, "ال")
		}
		if len(w) > 4 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = strings.TrimSuffix(w, "s")
		}
		if n := len([]rune(w)); n < 3 && w != "ai" || n > 24 || stop[w] || strings.IndexFunc(w, unicode.IsLetter) < 0 || slices.Contains(out, w) {
			continue
		}
		out = append(out, w)
	}
	return
}

var stop = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(`the and for with from that this these those are was were been has have had will would can could should may might not but you your our out its his her their they them she who what when where why how which all any more most some other than then into over under about after before between during against new best top free online home page official site website web login log sign account search result welcome get make made use using used one two three first last day week month year today tomorrow yesterday now just also only very here there said say report reveal video watch live update latest new story article blog post view read guide review help support untitled error found inc ltd com www http https part time people world thing way back off per via amid
		من في على إلى عن مع هذا هذه التي الذي كان كانت بعد قبل بين حول خلال أن إن ما لا كل أو ثم قد هو هي نحو ضد أكثر غير عند منذ يوم جديد`) {
		m[w] = true
	}
	return m
}()

// Top lists the sites used most lately.
func (u *Use) Top(n int) []Site {
	u.mu.Lock()
	defer u.mu.Unlock()
	out, now := []Site{}, u.Now()
	for k, s := range u.d.Sites {
		if !slices.Contains(u.d.Hidden, k) {
			s.Score = faded(s.Score, s.Last, now, siteLife)
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].URL < out[j].URL
	})
	return out[:min(n, len(out))]
}

func (u *Use) interests() map[string]float64 {
	m, now := map[string]float64{}, u.Now()
	for w, o := range u.d.Words {
		if s := faded(o.Score, o.Last, now, wordLife); s >= known && !slices.Contains(u.d.Muted, w) {
			m[w] = s
		}
	}
	return m
}

// Interests lists the words read about most.
func (u *Use) Interests(n int) []string {
	u.mu.Lock()
	m := u.interests()
	u.mu.Unlock()
	out := []string{}
	for w := range m {
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool {
		if m[out[i]] != m[out[j]] {
			return m[out[i]] > m[out[j]]
		}
		return out[i] < out[j]
	})
	return out[:min(n, len(out))]
}

// Hidden lists the sites that should not be shown.
func (u *Use) Hidden() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string{}, u.d.Hidden...)
}

func (u *Use) Hide(raw string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if s := privacy.Site(raw); s != "" && !slices.Contains(u.d.Hidden, s) {
		u.d.Hidden = append(u.d.Hidden, s)
	}
}

func (u *Use) Mute(w string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if w != "" && !slices.Contains(u.d.Muted, w) {
		u.d.Muted = append(u.d.Muted, w)
	}
}

func (u *Use) Note() string { u.mu.Lock(); defer u.mu.Unlock(); return u.d.Note }
func (u *Use) SetNote(s string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if r := []rune(s); len(r) > 20000 {
		s = string(r[:20000])
	}
	u.d.Note = s
}

func (u *Use) Feeds() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]string{}, u.d.Feeds...)
}

// SetFeed adds or removes a feed of the user's own.
func (u *Use) SetFeed(raw string, on bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.d.Feeds = slices.DeleteFunc(u.d.Feeds, func(f string) bool { return f == raw })
	if on && len(u.d.Feeds) < 20 {
		u.d.Feeds = append(u.d.Feeds, raw)
	}
}
