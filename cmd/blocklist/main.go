// Command blocklist refreshes internal/browser/blocklist.txt from EasyPrivacy, and
// the filters in internal/adblock from EasyList and its cookie list. Run with: make blocklist. The lists of
// dangerous sites are different: the browser downloads those (internal/guard).
package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/adblock"
)

const base = "https://raw.githubusercontent.com/easylist/easylist/master/"

var (
	block = []string{"easyprivacy/easyprivacy_trackingservers.txt", "easyprivacy/easyprivacy_trackingservers_general.txt", "easyprivacy/easyprivacy_trackingservers_thirdparty.txt",
		"easyprivacy/easyprivacy_trackingservers_international.txt", "easyprivacy/easyprivacy_trackingservers_admiral.txt", "easyprivacy/easyprivacy_trackingservers_mining.txt",
		"easyprivacy/easyprivacy_trackingservers_notifications.txt", "easyprivacy/easyprivacy_thirdparty.txt", "easyprivacy/easyprivacy_thirdparty_international.txt"}
	ads     = []string{"easylist_adservers", "easylist_thirdparty", "easylist_general_block", "easylist_specific_block", "easylist_general_hide", "easylist_specific_hide", "easylist_allowlist", "easylist_allowlist_dimensions", "easylist_allowlist_general_hide"}
	banners = []string{"easylist_cookie_thirdparty", "easylist_cookie_general_block", "easylist_cookie_specific_block", "easylist_cookie_international_specific_block", "easylist_cookie_general_hide",
		"easylist_cookie_specific_hide", "easylist_cookie_international_specific_hide", "easylist_cookie_allowlist", "easylist_cookie_allowlist_general_hide"}
	allow = []string{"easyprivacy/easyprivacy_allowlist.txt", "easyprivacy/easyprivacy_allowlist_international.txt", "easylist/easylist_allowlist.txt"}

	rule  = regexp.MustCompile(`^\|\|([a-z0-9][a-z0-9.-]*\.[a-z0-9-]+)([\^/:?][\x21-\x7e]*)?$`)
	types = regexp.MustCompile(`^(script|image|xmlhttprequest|subdocument|stylesheet|font|media|ping|other|websocket|object|third-party)$`)
)

func lines(path string) []string {
	r, err := http.Get(base + path)
	if err == nil && r.StatusCode != 200 {
		err = fmt.Errorf("%s: %s", path, r.Status)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	var out []string
	for s := bufio.NewScanner(bytes.NewReader(b)); s.Scan(); {
		out = append(out, strings.TrimSpace(s.Text()))
	}
	return out
}

// split separates a filter from its options; ok is false for ones not supported.
func split(l string) (pattern string, domains []string, ok bool) {
	pattern, opts, _ := strings.Cut(l, "$")
	for _, o := range strings.Split(opts, ",") {
		if d, is := strings.CutPrefix(o, "domain="); is {
			domains = strings.Split(d, "|")
			for _, d := range domains {
				if strings.ContainsAny(d, "~*/") {
					return "", nil, false
				}
			}
		} else if o != "" && !types.MatchString(o) {
			return "", nil, false
		}
	}
	return pattern, domains, rule.MatchString(pattern)
}

const credit = "Derived from EasyList and EasyPrivacy (https://easylist.to) by The EasyList authors,\n%[1]s used under CC BY-SA 3.0 (https://creativecommons.org/licenses/by-sa/3.0/); this file is under the same licence.\n%[1]s Reduced%[3]s by cmd/blocklist on %[2]s.\n"

// filters keeps a list as it is written, without what is of no use here.
func filters(to string, files []string, least int) {
	var b strings.Builder
	b.WriteString("! " + fmt.Sprintf(credit, "!", time.Now().Format("2006-01-02"), ""))
	n, all := 0, 0
	for _, f := range files {
		for _, l := range lines(f) {
			if l == "" || l[0] == '!' {
				continue
			}
			all++
			if adblock.Keep(l) {
				n++
				b.WriteString(l + "\n")
			}
		}
	}
	fmt.Println(to, n, "of", all)
	if n < least {
		fmt.Fprintln(os.Stderr, "the list looks incomplete; nothing was written")
		os.Exit(1)
	}
	if err := os.WriteFile("internal/adblock/"+to, []byte(b.String()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func main() {
	// The allow list of EasyPrivacy may also lift a rule for ads.
	var a, c []string
	for _, f := range ads {
		a = append(a, "easylist/"+f+".txt")
	}
	for _, f := range banners {
		c = append(c, "easylist_cookie/"+f+".txt")
	}
	filters("adlist.txt", append(slices.Clone(allow[:2]), a...), 60000)
	filters("cookielist.txt", c, 15000)
	hosts, paths, excepts := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, f := range block {
		for _, l := range lines(f) {
			p, d, ok := split(l)
			if !ok || d != nil || strings.HasPrefix(l, "@@") {
				continue
			}
			if m := rule.FindStringSubmatch(p); m[2] == "" || m[2] == "^" {
				hosts[m[1]] = true
			} else {
				paths[p[2:]] = true
			}
		}
	}
	for _, f := range allow {
		for _, l := range lines(f) {
			l, is := strings.CutPrefix(l, "@@")
			if p, d, ok := split(l); is && ok {
				excepts[p[2:]+" "+strings.Join(d, ",")] = true
			}
		}
	}
	covered := func(h string) bool { // a parent domain is listed already
		for {
			_, rest, ok := strings.Cut(h, ".")
			if !ok {
				return false
			}
			if hosts[rest] {
				return true
			}
			h = rest
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# "+credit+"# h host | p path filter | x exception, then the sites it applies to\n", "#", time.Now().Format("2006-01-02"), " and reformatted")
	write := func(kind string, set map[string]bool, skip func(string) bool) {
		var l []string
		for k := range set {
			if skip == nil || !skip(k) {
				l = append(l, kind+" "+strings.TrimSpace(k))
			}
		}
		sort.Strings(l)
		b.WriteString(strings.Join(l, "\n") + "\n")
		fmt.Println(kind, len(l))
	}
	write("h", hosts, covered)
	write("p", paths, nil)
	write("x", excepts, nil)
	if len(hosts) < 5000 {
		fmt.Fprintln(os.Stderr, "the lists look incomplete; nothing was written")
		os.Exit(1)
	}
	if err := os.WriteFile("internal/browser/blocklist.txt", []byte(b.String()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
