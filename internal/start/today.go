package start

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Task is a line of the user's list for today.
type Task struct {
	ID   string    `json:"id"`
	Text string    `json:"text"`
	Done time.Time `json:"done,omitzero"`
}

// Tasks lists what is to do. What was done goes away the next day.
func (u *Use) Tasks() []Task {
	u.mu.Lock()
	defer u.mu.Unlock()
	y, m, d := u.Now().Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, u.Now().Location())
	u.d.Tasks = slices.DeleteFunc(u.d.Tasks, func(t Task) bool { return !t.Done.IsZero() && t.Done.Before(day) })
	return append([]Task{}, u.d.Tasks...)
}

func (u *Use) AddTask(text string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if text = short(text, 200); text != "" && len(u.d.Tasks) < 100 {
		u.d.Tasks = append(u.d.Tasks, Task{ID: strconv.FormatInt(u.Now().UnixNano(), 36), Text: text})
	}
}

// SetTask ticks a task off or back on, or removes it.
func (u *Use) SetTask(id string, done, gone bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	i := slices.IndexFunc(u.d.Tasks, func(t Task) bool { return t.ID == id })
	switch {
	case i < 0:
	case gone:
		u.d.Tasks = slices.Delete(u.d.Tasks, i, i+1)
	case done:
		u.d.Tasks[i].Done = u.Now()
	default:
		u.d.Tasks[i].Done = time.Time{}
	}
}

// Private reports whether a site is about letters, money or health.
func Private(host string) bool { return private(strings.ToLower(host)) }

// More sites whose kind is known, besides the directory.
var also = map[string]string{
	"AI":            "anthropic.com openai.com deepseek.com mistral.ai x.ai grok.com poe.com cursor.com replicate.com runwayml.com",
	"Build":         "gitlab.com npmjs.com pypi.org netlify.com docker.com digitalocean.com atlassian.net stackexchange.com w3schools.com",
	"News":          "cnn.com nytimes.com washingtonpost.com ft.com economist.com cnbc.com sky.com alarabiya.net alqabas.com alraimedia.com kuna.net.kw france24.com dw.com theverge.com arstechnica.com techcrunch.com",
	"Social":        "facebook.com twitter.com snapchat.com telegram.org discord.com pinterest.com bsky.app tumblr.com quora.com",
	"Entertainment": "twitch.tv hulu.com max.com soundcloud.com imdb.com rottentomatoes.com steampowered.com osn.com starzplay.com deezer.com vimeo.com crunchyroll.com",
	"Shopping":      "amazon.co.uk amazon.de amazon.ae amazon.sa namshi.com talabat.com shein.com temu.com walmart.com bestbuy.com apple.com newegg.com eureka.com.kw blink.com.kw farfetch.com",
	"Finance":       "investing.com marketwatch.com coinbase.com binance.com morningstar.com nbk.com kfh.com boubyan.com paypal.com wise.com stripe.com",
	"Travel & maps": "expedia.com trivago.com emirates.com qatarairways.com agoda.com flightradar24.com openstreetmap.org uber.com",
	"Learn":         "wikipedia.org udemy.com edx.org brilliant.org britannica.com arxiv.org nature.com",
}

var hints = []struct {
	kind string
	re   *regexp.Regexp
}{
	{"Finance", regexp.MustCompile(`(^|[.-])(bank|banking|finance|invest\w*|trading|stocks?|crypto|exchange|markets?)([.-]|$)`)},
	{"Shopping", regexp.MustCompile(`(^|[.-])(shop|store|cart|deals|boutique|mall)([.-]|$)`)},
	{"News", regexp.MustCompile(`(^|[.-])(news|times|daily|herald|tribune|gazette|post)([.-]|$)|news\.`)},
	{"AI", regexp.MustCompile(`\.ai$|(^|[.-])(ai|gpt|llm)([.-]|$)`)},
	{"Learn", regexp.MustCompile(`\.edu(\.\w+)?$|\.ac\.\w+$|(^|[.-])(learn|academy|school|university|wiki)([.-]|$)`)},
	{"Travel & maps", regexp.MustCompile(`(^|[.-])(travel|hotels?|flights?|airways|airlines|maps?)([.-]|$)`)},
	{"Entertainment", regexp.MustCompile(`\.tv$|(^|[.-])(movies?|films?|music|games?|video|play)([.-]|$)`)},
	{"Build", regexp.MustCompile(`\.dev$|(^|[.-])(dev|developer|docs|api|git)([.-]|$)`)},
	{"Mail & office", regexp.MustCompile(`(^|[.-])(mail|webmail|office|calendar)([.-]|$)`)},
}

const other = "Other"

var kindOf = func() map[string]string {
	m := map[string]string{}
	for _, c := range Directory {
		for _, l := range c.Sites {
			m[hostOf(l.URL)] = c.Name
		}
	}
	for k, l := range also {
		for _, h := range strings.Fields(l) {
			m[h] = k
		}
	}
	return m
}()

func hostOf(raw string) string {
	_, h, _ := strings.Cut(raw, "://")
	h, _, _ = strings.Cut(h, "/")
	return strings.TrimPrefix(strings.ToLower(h), "www.")
}

// Kind says what sort of website an address is, from a list that comes with the browser and
// from the name itself.
func Kind(raw string) string {
	h := hostOf(raw)
	if k := kindOf[h]; k != "" {
		return k
	}
	if k := kindOf[privacy.Site(raw)]; k != "" {
		return k
	}
	for _, x := range hints {
		if x.re.MatchString(h) {
			return x.kind
		}
	}
	return other
}

// KindSite is a website in a group. Used ones come from the user's browsing, the rest from
// the directory.
type KindSite struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Used bool   `json:"used,omitempty"`
}
type KindGroup struct {
	Name  string     `json:"name"`
	Sites []KindSite `json:"sites"`
}

// Kinds sorts the websites in use into groups and fills those up from the directory. The
// groups used most come first. With sorted off, only the directory is left.
func (u *Use) Kinds(sorted bool) []KindGroup {
	top := []Site{}
	if sorted {
		top = u.Top(maxSites)
	}
	u.mu.Lock()
	moved := u.d.Moved
	u.mu.Unlock()
	names := []string{}
	for _, c := range Directory {
		names = append(names, c.Name)
	}
	names = append(names, other)
	by, sum, have := map[string][]KindSite{}, map[string]float64{}, map[string]bool{}
	for _, s := range top {
		k := moved[privacy.Site(s.URL)]
		if !slices.Contains(names, k) {
			k = Kind(s.URL)
		}
		if sum[k] += s.Score; len(by[k]) < 12 {
			by[k] = append(by[k], KindSite{s.Title, s.URL, true})
		}
		have[hostOf(s.URL)] = true
	}
	for _, c := range Directory {
		for _, l := range c.Sites {
			if !have[hostOf(l.URL)] && len(by[c.Name]) < 12 {
				by[c.Name] = append(by[c.Name], KindSite{l.Name, l.URL, false})
			}
		}
	}
	slices.SortStableFunc(names, func(x, y string) int {
		switch {
		case sum[x] > sum[y]:
			return -1
		case sum[x] < sum[y]:
			return 1
		}
		return 0
	})
	out := []KindGroup{}
	for _, n := range names {
		if len(by[n]) > 0 {
			out = append(out, KindGroup{n, by[n]})
		}
	}
	return out
}

// Move puts a website into another group, for good.
func (u *Use) Move(raw, kind string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	s := privacy.Site(raw)
	if s == "" || len(u.d.Moved) >= 500 {
		return
	}
	m := map[string]string{s: short(kind, 40)}
	for k, v := range u.d.Moved {
		if k != s {
			m[k] = v
		}
	}
	u.d.Moved = m
}
