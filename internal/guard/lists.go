package guard

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"
)

// Source is a public list the browser downloads. The lists are HaGeZi's, under GPL-3.0;
// they are not part of this program.
type Source struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	About string `json:"about"`
	URL   string `json:"url"`
	Least int    `json:"-"` // fewer entries mean that something went wrong
	Rules bool   `json:"-"` // also blocks parts of pages
}

const hagezi = "https://raw.githubusercontent.com/hagezi/dns-blocklists/main/wildcard/"

var Sources = []Source{
	{"threats", "Dangerous sites", "Malware, phishing, scams and hidden mining: about 130,000 addresses from HaGeZi’s Threat Intelligence Feeds.", hagezi + "tif.mini-onlydomains.txt", 50000, true},
	{"shops", "Fake shops", "Shops and services that take money and send nothing: about 10,000 addresses.", hagezi + "fake-onlydomains.txt", 3000, false},
	{"ads", "More ads and trackers", "About 120,000 more addresses, from HaGeZi’s Pro list. If a site misbehaves, try without it.", hagezi + "pro.mini-onlydomains.txt", 50000, true},
	{"gambling", "Gambling", "Asks before gambling sites open.", hagezi + "gambling.mini-onlydomains.txt", 20000, false},
	{"adult", "Adult sites", "Asks before adult sites open.", hagezi + "nsfw-onlydomains.txt", 30000, false},
	{"new", "Brand-new sites", "Asks before sites registered in the last week open; many scams are that young. A large download: about 17 MB a day.", "https://cdn.jsdelivr.net/gh/hagezi/nrd@latest/domains/nrd7.txt", 300000, false},
}

// Set is a list of host names, kept as sorted hashes to save memory.
type Set []uint64

func hash(s string) uint64 { h := fnv.New64a(); io.WriteString(h, s); return h.Sum64() }

func NewSet(hosts []string) Set {
	s := make(Set, 0, len(hosts))
	for _, h := range hosts {
		s = append(s, hash(h))
	}
	slices.Sort(s)
	return slices.Compact(s)
}

// Has reports whether a host or a domain it belongs to is listed.
func (s Set) Has(host string) bool {
	for h := host; len(s) > 0 && strings.Contains(h, "."); _, h, _ = strings.Cut(h, ".") {
		if _, ok := slices.BinarySearch(s, hash(h)); ok {
			return true
		}
	}
	return false
}

// Fresh is the list of new domains. With millions of entries it stays on disk, five
// bytes for each.
type Fresh struct {
	f *os.File
	n int64
}

const small = 5

func short5(h uint64) uint64 { return h >> 24 }

func (f *Fresh) Has(site string) bool {
	if f == nil || site == "" {
		return false
	}
	want := short5(hash(site))
	lo, hi := int64(0), f.n
	for lo < hi {
		mid := (lo + hi) / 2
		var b [8]byte
		if _, err := f.f.ReadAt(b[3:], mid*small); err != nil {
			return false
		}
		switch v := binary.BigEndian.Uint64(b[:]); {
		case v == want:
			return true
		case v < want:
			lo = mid + 1
		default:
			hi = mid
		}
	}
	return false
}

var domain = regexp.MustCompile(`^([a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9_])?\.)+[a-z0-9-]{2,}$`)

// Parse reads host names from a plain list, a hosts file or simple ||ad.block^ rules.
func Parse(r io.Reader, each func(host string)) error {
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		l := strings.ToLower(strings.TrimSpace(sc.Text()))
		if i := strings.IndexAny(l, "#!"); i >= 0 {
			l = strings.TrimSpace(l[:i])
		}
		if s, ok := strings.CutPrefix(l, "||"); ok {
			s, l = l, strings.TrimSuffix(s, "^")
			_ = s
		}
		w := strings.Fields(l)
		if len(w) > 1 && net.ParseIP(w[0]) != nil { // a line of a hosts file
			w = w[1:]
		}
		for _, h := range w {
			h = strings.TrimPrefix(strings.TrimPrefix(h, "https://"), "http://")
			h, _, _ = strings.Cut(h, "/")
			h = strings.TrimPrefix(strings.TrimPrefix(h, "*."), ".")
			if len(h) < 254 && domain.MatchString(h) && net.ParseIP(h) == nil && h != "localhost.localdomain" {
				each(h)
			}
		}
	}
	return sc.Err()
}

// careful drops entries that would block whole endings or the best-known sites: a
// mistake, or worse, in a list must not do that.
func careful(h string) bool {
	suffix, icann := publicsuffix.PublicSuffix(h)
	return !(h == suffix && icann) && !knownM[h]
}

// File is where a list is kept.
func File(dir, id string) string { return filepath.Join(dir, "lists", id+".txt") }

// State describes a list on disk.
type State struct {
	Source
	On    bool      `json:"on"`
	Count int       `json:"count"`
	Time  time.Time `json:"time"`
	Error string    `json:"error"`
}

// Fetch downloads a list, checks it and keeps it. The makers do not sign their lists, so
// the check is on the contents: enough entries, nothing but names, no sudden collapse.
func Fetch(ctx context.Context, c *http.Client, s Source, dir string) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", s.URL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "KuwaitCocktail")
	r, err := c.Do(req)
	if err != nil {
		return 0, err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return 0, fmt.Errorf("the site answered %s", r.Status)
	}
	size := &counter{r: io.LimitReader(r.Body, 200<<20)}
	if err := os.MkdirAll(filepath.Join(dir, "lists"), 0o700); err != nil {
		return 0, err
	}
	tmp := File(dir, s.ID) + ".new"
	defer os.Remove(tmp)
	n := 0
	before := Meta(dir)[s.ID].Count
	if s.ID == "new" {
		var all []uint64
		if err = Parse(size, func(h string) {
			if careful(h) {
				all = append(all, short5(hash(h)))
			}
		}); err != nil {
			return size.n, err
		}
		slices.Sort(all)
		all = slices.Compact(all)
		n = len(all)
		b := make([]byte, 0, n*small)
		for _, v := range all {
			b = append(b, byte(v>>32), byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
		}
		err = os.WriteFile(tmp, b, 0o600)
	} else {
		var b bytes.Buffer
		if err = Parse(size, func(h string) {
			if careful(h) {
				b.WriteString(h + "\n")
				n++
			}
		}); err != nil {
			return size.n, err
		}
		err = os.WriteFile(tmp, b.Bytes(), 0o600)
	}
	if err != nil {
		return size.n, err
	}
	if n < s.Least || n < before/2 {
		return size.n, errors.New("the list looks incomplete, so the earlier one stays")
	}
	if err := os.Rename(tmp, File(dir, s.ID)); err != nil {
		return size.n, err
	}
	m := Meta(dir)
	m[s.ID] = Info{n, time.Now()}
	j, _ := json.Marshal(m)
	return size.n, os.WriteFile(filepath.Join(dir, "lists", "lists.json"), j, 0o600)
}

type counter struct {
	r io.Reader
	n int64
}

func (c *counter) Read(b []byte) (int, error) { n, err := c.r.Read(b); c.n += int64(n); return n, err }

type Info struct {
	Count int       `json:"count"`
	Time  time.Time `json:"time"`
}

func Meta(dir string) map[string]Info {
	m := map[string]Info{}
	if b, err := os.ReadFile(filepath.Join(dir, "lists", "lists.json")); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

// Drop deletes a list.
func Drop(dir, id string) { os.Remove(File(dir, id)) }

// Load puts a list in use, or takes it out, and returns its text for blocking rules.
func (g *Guard) Load(dir, id string, on bool) ([]byte, error) {
	if id == "new" {
		var f *Fresh
		if on {
			if h, err := os.Open(File(dir, id)); err == nil {
				if st, err := h.Stat(); err == nil {
					f = &Fresh{h, st.Size() / small}
				}
			}
		}
		g.mu.Lock()
		old := g.fresh
		g.fresh = f
		g.mu.Unlock()
		if old != nil {
			old.f.Close()
		}
		return nil, nil
	}
	if !on {
		g.set(id, nil)
		return nil, nil
	}
	b, err := os.ReadFile(File(dir, id))
	if err != nil {
		return nil, err
	}
	if id != "ads" { // those are only parts of pages
		g.set(id, NewSet(strings.Fields(string(b))))
	}
	return b, nil
}

// SetOwn uses the user's own list and returns how many names it holds.
func (g *Guard) SetOwn(text string) int {
	var l []string
	Parse(strings.NewReader(text), func(h string) { l = append(l, h) })
	s := NewSet(l)
	g.set("own", s)
	return len(s)
}

type rule = map[string]any

const maxRules = 149000 // WebKit refuses more than 150,000

// Rules turns host names into WebKit blocking rules. They block what other sites load
// from these hosts; going there is judged by Check.
func Rules(hosts []string) string {
	l := make([]rule, 0, len(hosts))
	for _, h := range hosts[:min(len(hosts), maxRules)] {
		l = append(l, rule{"trigger": rule{"url-filter": `^[a-z]+://([^/:]+\.)?` + regexp.QuoteMeta(h) + `[/:?]`, "load-type": []string{"third-party"}}, "action": rule{"type": "block"}})
	}
	b, _ := json.Marshal(l)
	return string(b)
}

// HomeRules keep websites on the internet away from devices on the home network.
func HomeRules() string {
	places := []string{`127\.`, `10\.`, `192\.168\.`, `169\.254\.`, `0\.0\.0\.0`, `localhost[:/]`, `[^/:]+\.local[:/]`, `[^/:]+\.localhost[:/]`, `[^/:]+\.lan[:/]`, `[^/:.]+[:/]`, `\[`}
	for i := 16; i < 32; i++ {
		places = append(places, fmt.Sprintf(`172\.%d\.`, i))
	}
	home := []string{}
	for _, p := range places {
		home = append(home, `^[a-z]+://`+p)
	}
	l := []rule{}
	for _, p := range home {
		l = append(l, rule{"trigger": rule{"url-filter": p, "load-type": []string{"third-party"}, "unless-top-url": home}, "action": rule{"type": "block"}})
	}
	b, _ := json.Marshal(l)
	return string(b)
}

// ID names a set of rules by its contents.
func ID(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(append([]byte("2"), b...)))[:16] }
