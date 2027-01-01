// Package guard judges addresses before they open: known traps from blocklists, names that
// imitate or nearly spell well-known ones, and short links. It works on this computer only
// and never asks anyone about an address.
package guard

import (
	_ "embed"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
	"golang.org/x/text/unicode/norm"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Verdict says why an address should not open without asking.
type Verdict struct {
	Kind   string `json:"kind"` // a list (threats, own, gambling, adult), or typo, lookalike, brand, bank, new, short, scam
	Host   string `json:"host"`
	Better string `json:"better"` // the address probably meant
}

// Serious ones are traps whoever opens them, so the assistant may never go there.
func (v Verdict) Serious() bool {
	return slices.Contains([]string{"threats", "own", "shops", "lookalike", "brand", "scam"}, v.Kind)
}

//go:embed known.txt
var knownList string

//go:embed words.txt
var wordList string

var words = map[string]bool{}

type name struct{ site, label, suffix, skel string }

var (
	known  []name
	knownM = map[string]bool{}
	brands = map[string]string{} // word → site
)

func init() {
	for _, l := range strings.Split(knownList, "\n") {
		if strings.HasPrefix(l, "#") {
			continue
		}
		for _, w := range strings.Fields(l) {
			s, hot := strings.CutSuffix(w, "!")
			n := split(s)
			knownM[n.site] = true
			known = append(known, n)
			if hot && len(n.label) > 2 {
				if _, have := brands[n.label]; !have {
					brands[n.label] = n.site
				}
			}
		}
	}
	for _, w := range strings.Fields(wordList) {
		words[w] = true
	}
	for w, s := range map[string]string{"gmail": "google.com", "office365": "office.com", "boubyan": "bankboubyan.com", "gulfbank": "e-gulfbank.com", "usps": "usps.com", "sahel": "sahel.gov.kw"} {
		brands[w] = s
	}
	for _, w := range []string{"live", "line", "visa", "target", "zoom", "crypto", "ledger", "office", "apple-pie", "tap", "chase", "etihad", "signal", "booking", "noon", "zain"} { // everyday words
		delete(brands, w)
	}
}

func split(host string) name {
	site := privacy.Site(host)
	suffix, _ := publicsuffix.PublicSuffix(site)
	label := strings.TrimSuffix(strings.TrimSuffix(site, suffix), ".")
	return name{site, label, suffix, skeleton(label)}
}

// Known reports whether a site is one of the well-known ones.
func Known(site string) bool { return knownM[site] }

// Letters that look like Latin ones.
var twins = func() map[rune]string {
	m := map[rune]string{}
	from := []rune("аᴀɑαбвсϲԁԛеёєгнһіїɩιӏјкκӄмпոорοστтνυѵѡшԝхχуүγʏʐғƒɡɢʟıłøđħ0135$")
	to := strings.Split("a a a a b b c c d q e e e r h h i i i i l j k k k m n n o p o o t t v u v w w w x x y y y y z f f g g l i l o d h o l e s s", " ")
	for i, r := range from {
		if i < len(to) {
			m[r] = to[i]
		}
	}
	m['о'], m['ο'], m['օ'] = "o", "o", "o"
	return m
}()

// skeleton is what a name looks like at a glance.
func skeleton(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if unicode.Is(unicode.Mn, r) { // accents
			continue
		}
		if t, ok := twins[r]; ok {
			b.WriteString(t)
		} else {
			b.WriteRune(r)
		}
	}
	return strings.NewReplacer("rn", "m", "vv", "w").Replace(b.String())
}

func mixed(s string) bool {
	latin, other := false, false
	for _, r := range s {
		switch {
		case r < 128 && unicode.IsLetter(r) || unicode.Is(unicode.Latin, r):
			latin = true
		case unicode.In(r, unicode.Cyrillic, unicode.Greek, unicode.Armenian, unicode.Cherokee):
			other = true
		}
	}
	return latin && other
}

func ascii(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r > 127 }) < 0
}

// near reports whether b is one slip of the finger away from a: a letter missing, extra,
// wrong or swapped with its neighbour. A wrong first letter is rarely a slip.
func near(a, b string) bool {
	if a == b || a == "" || b == "" {
		return false
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	switch len(b) - len(a) {
	case 0:
		if i == 0 {
			return false
		}
		return a[i+1:] == b[i+1:] || i+1 < len(a) && a[i] == b[i+1] && a[i+1] == b[i] && a[i+2:] == b[i+2:]
	case 1:
		return a[i:] == b[i+1:]
	}
	return false
}

// Endings that are usually a slip for another one.
var slips = map[string]string{"cm": "com", "om": "com", "co": "com", "con": "com", "cim": "com", "comm": "com", "vom": "com", "xom": "com", "ocm": "com", "cpm": "com", "ogr": "org", "orq": "org", "og": "org", "ne": "net", "ent": "net", "met": "net"}

// Typo finds the address someone probably meant to type. own are the user's own sites.
func Typo(host string, own []string) string {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if i := strings.LastIndex(host, "."); i > 0 { // endings that do not exist
		if s := slips[host[i+1:]]; s != "" {
			if try := split(host[:i] + "." + s); knownM[try.site] && !knownM[split(host).site] {
				return try.site
			}
		}
	}
	n := split(host)
	if n.label == "" || knownM[n.site] || words[n.label] || slices.Contains(own, n.site) {
		return ""
	}
	check := func(k name) bool {
		if k.suffix != n.suffix {
			return false
		}
		return len(k.label) >= 5 && near(k.label, n.label) || len(k.label) >= 4 && "www"+k.label == n.label
	}
	for _, s := range own {
		if k := split(s); check(k) {
			return k.site
		}
	}
	for _, k := range known {
		if check(k) {
			return k.site
		}
	}
	return ""
}

// Words scams put next to a well-known name.
var bait = regexp.MustCompile(`^(log-?in|sign-?in|verif(y|ied|ication)|secure|security|accounts?|updates?|support|help|help-?desk|billing|wallet|pay|payments?|confirm|unlock|recover|recovery|bonus|gifts?|prize|refund|alert|service|services|customer|online|id|auth|claim|reward|rewards|delivery|track|tracking|invoice|suspended|limited|kw|kuwait)$`)

// Names where another site's name legitimately appears in front.
var relays = map[string]bool{"translate.goog": true, "archive.org": true, "ampproject.org": true, "cloudflare.net": true, "akamaized.net": true, "edgekey.net": true, "googleusercontent.com": true}

// Imitation finds the site an address pretends to be. own are the user's own sites.
func Imitation(host string, own []string) *Verdict {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	n := split(host)
	if n.label == "" || knownM[n.site] || relays[n.site] || slices.Contains(own, n.site) {
		return nil
	}
	shown, err := idna.ToUnicode(n.label)
	if err != nil {
		shown = n.label
	}
	skel := skeleton(shown)
	if mixed(shown) {
		v := &Verdict{Kind: "lookalike", Host: host}
		for _, k := range known {
			if k.skel == skel && (v.Better == "" || k.suffix == n.suffix) {
				v.Better = k.site
			}
		}
		return v
	}
	if skel != n.label { // it reads differently from how it is spelled
		for _, k := range append(splits(own), known...) {
			if k.skel == skel && k.label != shown && len(k.label) > 2 && (k.suffix == n.suffix || !ascii(shown) || len(k.label) > 4) {
				return &Verdict{Kind: "lookalike", Host: host, Better: k.site}
			}
		}
	}
	for _, k := range splits(own) { // close to a site the user keeps
		if k.suffix == n.suffix && len(k.label) >= 6 && near(k.label, n.label) {
			return &Verdict{Kind: "lookalike", Host: host, Better: k.site}
		}
	}
	if front := strings.TrimSuffix(strings.TrimSuffix(host, n.site), "."); front != "" {
		for _, k := range known {
			if brands[k.label] == k.site && strings.Contains("."+front+".", "."+k.site+".") {
				return &Verdict{Kind: "brand", Host: host, Better: k.site}
			}
		}
	}
	words := strings.Split(n.label, "-")
	if len(words) > 1 {
		site, baited := "", false
		for _, w := range words {
			if s := brands[w]; s != "" {
				site = s
			} else if bait.MatchString(w) {
				baited = true
			}
		}
		if site != "" && baited {
			return &Verdict{Kind: "brand", Host: host, Better: site}
		}
	}
	return nil
}

func splits(l []string) (out []name) {
	for _, s := range l {
		out = append(out, split(s))
	}
	return
}

var bankish = regexp.MustCompile(`(^|[.-])(my|web|net|e|i)?-?bank(ing)?\d*([.-]|$)|bank[.-]`)

// Banks that hold something other than money.
var otherBanks = regexp.MustCompile(`(food|blood|data|world|piggy|power|milk|seed|image|photo|question|time|west|sand|river|south)-?bank`)

// Bankish reports whether an address calls itself a bank without being one known here.
func Bankish(host string) bool {
	return bankish.MatchString(host) && !otherBanks.MatchString(host) && !knownM[privacy.Site(host)]
}

var shorteners = func() map[string]bool {
	m := map[string]bool{}
	for _, s := range strings.Fields(`bit.ly tinyurl.com t.co goo.gl ow.ly is.gd v.gd buff.ly rebrand.ly cutt.ly shorturl.at rb.gy tiny.cc t.ly lnkd.in s.id bl.ink short.io soo.gd
		clck.ru shorte.st adf.ly ouo.io bc.vc u.to x.co qr.ae trib.al dlvr.it ift.tt amzn.to ebay.to apple.co fb.me wp.me tr.im urlz.fr kutt.it dub.sh surl.li tny.im 2u.pw n9.cl linktw.in shrtco.de gg.gg`) {
		m[s] = true
	}
	return m
}()

func Short(host string) bool { return shorteners[strings.TrimPrefix(strings.ToLower(host), "www.")] }

// Guard holds the lists and what the user allowed.
type Guard struct {
	mu     sync.RWMutex
	sets   map[string]Set
	fresh  *Fresh
	always map[string]bool // kept
	once   map[string]bool // until the browser quits
}

// Opts are the checks the user has on.
type Opts struct {
	Typed, Link bool     // how the address was reached
	Own         []string // sites the user keeps
	Seen        []string // and has been to
	Names       bool     // typos and imitations
}

func (g *Guard) set(name string, s Set) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.sets == nil {
		g.sets = map[string]Set{}
	}
	if s == nil {
		delete(g.sets, name)
	} else {
		g.sets[name] = s
	}
}

// Allow lets a host open. An empty reply to Allowed means nothing is.
func (g *Guard) Allow(host string, always bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.always == nil {
		g.always = map[string]bool{}
	}
	if g.once == nil {
		g.once = map[string]bool{}
	}
	g.once[host] = true
	if always {
		g.always[host] = true
	}
}

func (g *Guard) Disallow(host string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.always, host)
	delete(g.once, host)
}

// Forget drops what was allowed for this session only.
func (g *Guard) Forget() { g.mu.Lock(); g.once = nil; g.mu.Unlock() }

func (g *Guard) Allowed() (out []string) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	for h := range g.always {
		out = append(out, h)
	}
	slices.Sort(out)
	return
}

// OK reports whether the user allowed a host.
func (g *Guard) OK(host string) bool { g.mu.RLock(); defer g.mu.RUnlock(); return g.ok(host) }

func (g *Guard) ok(host string) bool { return g.always[host] || g.once[host] }

// Check judges an address, leaving out what the user allowed.
func (g *Guard) Check(raw string, o Opts) *Verdict {
	h := Host(raw)
	if h == "" || g.OK(h) {
		return nil
	}
	return g.Judge(raw, o)
}

// Judge is Check without regard to what the user allowed.
func (g *Guard) Judge(raw string, o Opts) *Verdict {
	h := Host(raw)
	if h == "" {
		return nil
	}
	site := privacy.Site(h)
	g.mu.RLock()
	defer g.mu.RUnlock()
	for _, l := range []string{"own", "threats", "shops", "adult", "gambling"} {
		if g.sets[l].Has(h) {
			return &Verdict{Kind: l, Host: h}
		}
	}
	if knownM[site] {
		return nil
	}
	mine := slices.Contains(o.Own, site) || slices.Contains(o.Seen, site)
	if o.Names && !mine {
		if v := Imitation(h, o.Own); v != nil {
			return v
		}
		if o.Typed {
			if b := Typo(h, o.Own); b != "" {
				return &Verdict{Kind: "typo", Host: h, Better: b}
			}
		}
		if o.Link && !o.Typed && Bankish(h) {
			return &Verdict{Kind: "bank", Host: h}
		}
	}
	if !mine && g.fresh.Has(site) {
		return &Verdict{Kind: "new", Host: h}
	}
	return nil
}

// Host is the name to judge, or "" for what is not on the public web.
func Host(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || privacy.Local(raw) {
		return ""
	}
	h := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if net.ParseIP(h) != nil {
		return h
	}
	if a, err := idna.ToASCII(h); err == nil {
		h = a
	}
	return h
}

// Risk judges a download by its name and what the site says it is. Serious warnings
// begin with "!".
func Risk(file, mime, from string, trusted bool) string {
	l := strings.ToLower(file)
	parts := strings.Split(l, ".")
	ext := parts[len(parts)-1]
	runs := slices.Contains(strings.Fields("app dmg pkg mpkg command sh tool scpt applescript workflow action jar py rb pl terminal mobileconfig exe msi bat cmd scr ps1 vbs js iso img xip dylib kext prefpane saver"), ext)
	if len(parts) > 2 && runs {
		if inner := strings.TrimSpace(parts[len(parts)-2]); slices.Contains(strings.Fields("pdf doc docx xls xlsx ppt pptx txt rtf jpg jpeg png gif heic mp3 mp4 mov avi csv html zip"), inner) {
			return "!“" + file + "” ends in ." + ext + ", so it is a program, made to look like a " + strings.ToUpper(inner) + " file. Real documents never come like this."
		}
	}
	program := regexp.MustCompile(`apple-diskimage|x-msdownload|x-msdos|x-mach-binary|apple-installer|x-sh\b|java-archive|x-apple-aspen-config`).MatchString(strings.ToLower(mime))
	if program && !runs && !slices.Contains([]string{"zip", "bin", "gz", "download", "ipa", "apk", "deb", "rpm"}, ext) {
		return "!“" + file + "” is named like a document, but the site says it is a program."
	}
	if ext == "mobileconfig" {
		return "!This is a settings profile. It can send everything this Mac does through someone else. Only install one from your employer or school."
	}
	if (runs || program) && !trusted {
		return "This is a program, from a site that is new to you (" + from + "). Only open it if you meant to get it here."
	}
	return ""
}
