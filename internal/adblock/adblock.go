// Package adblock turns EasyList's filters into WebKit content rules: some stop ads from
// loading, others take boxes off the page. Its list of cookie banners works the same way.
package adblock

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// The filters as their authors write them, less those WebKit has no use for; see the
// file for source and licence. Refresh it with: make blocklist.
//
//go:embed adlist.txt
var List string

// Cookies has the filters against cookie banners.
//
//go:embed cookielist.txt
var Cookies string

const (
	anyHost = `^https?://([^/:]+\.)?`
	chunk   = 400 // selectors in one rule
)

type m = map[string]any

var (
	kinds = map[string]string{"script": "script", "image": "image", "stylesheet": "style-sheet", "font": "font", "media": "media",
		"xmlhttprequest": "fetch", "websocket": "websocket", "ping": "ping", "other": "other", "subdocument": "document"}
	plain  = regexp.MustCompile(`^[\x21-\x7e]+$`)
	domain = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+$`)
	site   = regexp.MustCompile(`^\|\|([a-z0-9-]+(?:\.[a-z0-9-]+)+)\^?$`)
	// Selectors only ad blockers understand.
	odd = regexp.MustCompile(`:-abp-|:has-text|:upward|:remove|:style|:matches-|:xpath|:contains|:nth-ancestor|:min-text|[{}]|/\*`)
)

// filter is a line about addresses.
type filter struct {
	allow   bool
	url     string // WebKit's form
	kinds   []string
	party   string
	on, off []string // sites it applies to, or not
	page    string   // an exception for a whole site: "generichide", "elemhide" or "document"
	host    string
}

func sites(s, sep string) (on, off []string, ok bool) {
	for _, d := range strings.Split(s, sep) {
		n, not := strings.CutPrefix(strings.TrimSpace(d), "~")
		if !domain.MatchString(n) {
			return nil, nil, false
		}
		if not {
			off = append(off, n)
		} else {
			on = append(on, n)
		}
	}
	return on, off, true
}

func parse(l string) (f filter, ok bool) {
	l, f.allow = strings.CutPrefix(l, "@@")
	if !plain.MatchString(l) || strings.Contains(l, "##") || strings.Contains(l, "#@#") {
		return f, false
	}
	p, opts := l, ""
	if i := strings.LastIndex(l, "$"); i >= 0 {
		p, opts = l[:i], l[i+1:]
	}
	not := map[string]bool{}
	for _, o := range strings.Split(opts, ",") {
		n, neg := strings.CutPrefix(o, "~")
		switch {
		case o == "":
		case kinds[n] != "" && neg:
			not[kinds[n]] = true
		case kinds[n] != "":
			f.kinds = append(f.kinds, kinds[n])
		case n == "third-party":
			f.party = map[bool]string{false: "third-party", true: "first-party"}[neg]
		case o == "generichide" || o == "elemhide" || o == "document":
			f.page = o
		case n == "object":
		case strings.HasPrefix(o, "domain="):
			if f.on, f.off, ok = sites(o[7:], "|"); !ok {
				return f, false
			}
		default: // rewrite, csp, popup…
			return f, false
		}
	}
	if f.page != "" && !f.allow || len(f.on) > 0 && len(f.off) > 0 || strings.HasPrefix(p, "/") && strings.HasSuffix(p, "/") && len(p) > 1 && strings.ContainsAny(p, `\[(`) {
		return f, false
	}
	if len(not) > 0 {
		for _, k := range slices.Sorted(maps.Values(kinds)) {
			if !not[k] && len(f.kinds) < len(kinds) {
				f.kinds = append(f.kinds, k)
			}
		}
	}
	if x := site.FindStringSubmatch(p); x != nil {
		f.host = x[1]
	}
	if f.page != "" {
		if f.host != "" {
			f.on = []string{f.host}
		}
		return f, len(f.on) > 0
	}
	start, end := "", ""
	if s, is := strings.CutPrefix(p, "||"); is {
		p, start = s, anyHost
	} else if s, is := strings.CutPrefix(p, "|"); is {
		p, start = s, "^"
	}
	if s, is := strings.CutSuffix(p, "|"); is {
		p, end = s, "$"
	}
	p = strings.Trim(p, "*")
	if len(strings.Trim(p, "^/")) < 3 && len(f.on) == 0 { // far too much would match
		return f, false
	}
	p = strings.ReplaceAll(regexp.QuoteMeta(p), `\*`, `.*`)
	f.url = start + strings.ReplaceAll(p, `\^`, `[/:?&=]`) + end
	if f.url == "" {
		f.url = ".*"
	}
	return f, true
}

func wild(l []string) (out []string) {
	for _, d := range l {
		out = append(out, "*"+d)
	}
	return
}

func (f filter) rules() (out []m) {
	action := m{"type": "block"}
	if f.allow {
		action = m{"type": "ignore-previous-rules"}
	}
	add := func(types []string, frame bool) {
		t := m{"url-filter": f.url, "resource-type": types}
		if frame { // never the page the user opens
			t["load-context"] = []string{"child-frame"}
		}
		if f.party != "" {
			t["load-type"] = []string{f.party}
		}
		if len(f.on) > 0 {
			t["if-domain"] = wild(f.on)
		} else if len(f.off) > 0 {
			t["unless-domain"] = wild(f.off)
		}
		out = append(out, m{"trigger": t, "action": action})
	}
	types := f.kinds
	if len(types) == 0 {
		types = slices.Sorted(maps.Values(kinds))
	}
	parts := slices.DeleteFunc(slices.Clone(types), func(k string) bool { return k == "document" })
	if len(parts) > 0 {
		add(parts, false)
	}
	if len(parts) < len(types) {
		add([]string{"document"}, true)
	}
	return
}

// hide is a line about what is on the page.
type hide struct {
	on, off  []string
	selector string
	except   bool
}

func cosmetic(l string) (h hide, ok bool) {
	where, sel, is := strings.Cut(l, "##")
	if w, s, ex := strings.Cut(l, "#@#"); ex && (!is || len(w) < len(where)) {
		where, sel, h.except, is = w, s, true, true
	}
	if !is || sel == "" || odd.MatchString(sel) || strings.HasPrefix(sel, "+js") {
		return h, false
	}
	if nested(sel) { // not valid, and one such would void the whole rule
		return h, false
	}
	h.selector = sel
	if where != "" {
		if h.on, h.off, ok = sites(where, ","); !ok {
			return h, false
		}
	}
	return h, len(h.on) == 0 || len(h.off) == 0
}

// nested tells whether a :has() is inside another.
func nested(s string) bool {
	_, s, ok := strings.Cut(s, ":has(")
	for ok {
		deep := 1
		for i := 0; i < len(s) && deep > 0; i++ {
			switch s[i] {
			case '(':
				deep++
			case ')':
				deep--
			}
			if strings.HasPrefix(s[i:], ":has(") {
				return true
			}
			if deep == 0 {
				s = s[i+1:]
			}
		}
		_, s, ok = strings.Cut(s, ":has(")
	}
	return false
}

// Keep reports whether a line of EasyList is of use here.
func Keep(l string) bool {
	_, a := cosmetic(l)
	_, b := parse(l)
	return a || b && !strings.HasPrefix(l, "!")
}

// Block makes the rules that keep ads from loading.
func Block(list string) string {
	var block, allow []m
	var free []string
	for l := range strings.SplitSeq(list, "\n") {
		if l == "" || l[0] == '!' {
			continue
		}
		f, ok := parse(l)
		switch {
		case !ok || f.page == "generichide" || f.page == "elemhide":
		case f.page == "document":
			free = append(free, f.on...)
		case f.allow:
			allow = append(allow, f.rules()...)
		case f.host != "" && len(f.kinds) == 0 && len(f.on)+len(f.off) == 0: // most of them
			block = append(block, m{"trigger": m{"url-filter": anyHost + regexp.QuoteMeta(f.host) + `[/:?]`, "load-type": []string{"third-party"}}, "action": m{"type": "block"}})
		default:
			block = append(block, f.rules()...)
		}
	}
	block = append(block, allow...)
	if len(free) > 0 {
		block = append(block, m{"trigger": m{"url-filter": ".*", "if-domain": wild(free)}, "action": m{"type": "ignore-previous-rules"}})
	}
	b, _ := json.Marshal(block)
	return string(b)
}

// Hide makes the rules that take ad boxes off pages.
func Hide(list string) string {
	var generic []string
	var noGeneric, none []string
	some := map[string][]string{}   // selector → sites where it is left alone
	bySite := map[string][]string{} // site → selectors
	type pair struct{ site, selector string }
	not := map[pair]bool{}
	for l := range strings.SplitSeq(list, "\n") {
		if l == "" || l[0] == '!' {
			continue
		}
		if f, ok := parse(l); ok && f.page != "" {
			if f.page == "generichide" {
				noGeneric = append(noGeneric, f.on...)
			} else {
				none = append(none, f.on...)
			}
			continue
		}
		h, ok := cosmetic(l)
		switch {
		case !ok:
		case h.except:
			some[h.selector] = append(some[h.selector], h.on...)
			for _, d := range h.on {
				not[pair{d, h.selector}] = true
			}
		case len(h.on) > 0:
			for _, d := range h.on {
				bySite[d] = append(bySite[d], h.selector)
			}
		default:
			generic = append(generic, h.selector)
			some[h.selector] = append(some[h.selector], h.off...)
		}
	}
	var rules []m
	add := func(sel []string, key string, l []string) {
		t := m{"url-filter": ".*"}
		if len(l) > 0 {
			t[key] = wild(l)
		}
		rules = append(rules, m{"trigger": t, "action": m{"type": "css-display-none", "selector": strings.Join(sel, ", ")}})
	}
	ignore := func(l []string) {
		if len(l) > 0 {
			rules = append(rules, m{"trigger": m{"url-filter": ".*", "if-domain": wild(l)}, "action": m{"type": "ignore-previous-rules"}})
		}
	}
	var all []string
	slices.SortFunc(generic, cmp.Compare[string])
	for _, s := range slices.Compact(generic) {
		if x := some[s]; len(x) > 0 {
			add([]string{s}, "unless-domain", x)
		} else {
			all = append(all, s)
		}
	}
	for c := range slices.Chunk(all, chunk) {
		add(c, "", nil)
	}
	ignore(noGeneric)
	for _, d := range slices.Sorted(maps.Keys(bySite)) {
		l := slices.DeleteFunc(bySite[d], func(s string) bool { return not[pair{d, s}] })
		if len(l) > 0 {
			add(l, "if-domain", []string{d})
		}
	}
	ignore(none)
	b, _ := json.Marshal(rules)
	return string(b)
}
