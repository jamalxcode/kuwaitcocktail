// Command blocklist refreshes internal/browser/blocklist.txt from EasyPrivacy and
// EasyList. Run with: make blocklist. The lists of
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
	"sort"
	"strings"
	"time"
)

const base = "https://raw.githubusercontent.com/easylist/easylist/master/"

var (
	block = []string{"easyprivacy/easyprivacy_trackingservers.txt", "easyprivacy/easyprivacy_trackingservers_general.txt", "easyprivacy/easyprivacy_trackingservers_thirdparty.txt",
		"easyprivacy/easyprivacy_trackingservers_international.txt", "easyprivacy/easyprivacy_trackingservers_admiral.txt", "easyprivacy/easyprivacy_trackingservers_mining.txt",
		"easyprivacy/easyprivacy_trackingservers_notifications.txt", "easyprivacy/easyprivacy_thirdparty.txt", "easyprivacy/easyprivacy_thirdparty_international.txt",
		"easylist/easylist_adservers.txt", "easylist/easylist_thirdparty.txt"}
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

func main() {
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
	fmt.Fprintf(&b, "# Derived from EasyList and EasyPrivacy (https://easylist.to) by The EasyList authors,\n# used under CC BY-SA 3.0 (https://creativecommons.org/licenses/by-sa/3.0/); this file is under the same licence.\n# Reduced and reformatted by cmd/blocklist on %s.\n# h host | p path filter | x exception, then the sites it applies to\n", time.Now().Format("2006-01-02"))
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
	if len(hosts) < 10000 {
		fmt.Fprintln(os.Stderr, "the lists look incomplete; nothing was written")
		os.Exit(1)
	}
	if err := os.WriteFile("internal/browser/blocklist.txt", []byte(b.String()), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
