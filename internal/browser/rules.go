package browser

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"strings"
)

// Advertising and tracking hosts and paths; see the file for source and licence.
// Refresh it with: make blocklist.
//
//go:embed blocklist.txt
var blocklist string

const anyHost = `^https?://([^/:]+\.)?`

// filter turns the EasyList pattern after "||" into a WebKit one. There "^" is a
// separator and "*" is anything.
func filter(p string) string {
	p = regexp.QuoteMeta(p)
	p = strings.ReplaceAll(p, `\*`, `.*`)
	return anyHost + strings.ReplaceAll(p, `\^`, `[/:?&=]`)
}

// blockRules is a WebKit content rule list: no trackers, no third-party cookies.
func blockRules() string {
	type m = map[string]any
	third := []string{"third-party"}
	var rules []m
	for _, l := range strings.Split(blocklist, "\n") {
		kind, rest, _ := strings.Cut(l, " ")
		switch kind {
		case "h":
			rules = append(rules, m{"trigger": m{"url-filter": anyHost + regexp.QuoteMeta(rest) + `[/:?]`, "load-type": third}, "action": m{"type": "block"}})
		case "p":
			rules = append(rules, m{"trigger": m{"url-filter": filter(rest), "load-type": third}, "action": m{"type": "block"}})
		case "x": // breakage known to the list's authors
			p, sites, _ := strings.Cut(rest, " ")
			t := m{"url-filter": filter(p)}
			if sites != "" {
				var on []string
				for _, s := range strings.Split(sites, ",") {
					on = append(on, "*"+s)
				}
				t["if-domain"] = on
			}
			rules = append(rules, m{"trigger": t, "action": m{"type": "ignore-previous-rules"}})
		}
	}
	// Last, so that no exception lifts it.
	rules = append(rules, m{"trigger": m{"url-filter": ".*", "load-type": third}, "action": m{"type": "block-cookies"}})
	b, _ := json.Marshal(rules)
	return string(b)
}
