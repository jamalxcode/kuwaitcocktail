// Package privacy contains the rules and records behind Kuwait Cocktail's
// privacy promises: what left the machine, and which site data may stay.
package privacy

import (
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/publicsuffix"
)

// Entry is one request the browser itself (not a web page) sent out.
type Entry struct {
	ID       int       `json:"id"`
	Time     time.Time `json:"time"`
	Host     string    `json:"host"`
	Purpose  string    `json:"purpose"`
	Model    string    `json:"model,omitempty"`
	Sites    []string  `json:"sites"` // sites whose content was included
	Bytes    int       `json:"bytes"`
	Status   string    `json:"status"`
	Cost     float64   `json:"cost"`
	Tokens   int       `json:"tokens"`
	Body     string    `json:"-"` // exact body, without the API key
	Answered bool      `json:"answered"`
}

// Ledger lives in memory only and is gone when the browser quits.
type Ledger struct {
	mu       sync.Mutex
	entries  []Entry
	next     int
	OnChange func()
}

const keepEntries, keepBodies = 500, 40

func (l *Ledger) Begin(e Entry) int {
	l.mu.Lock()
	l.next++
	e.ID, e.Time, e.Status = l.next, time.Now(), "sending"
	if e.Sites == nil {
		e.Sites = []string{}
	}
	l.entries = append(l.entries, e)
	if n := len(l.entries) - keepEntries; n > 0 {
		l.entries = append([]Entry{}, l.entries[n:]...)
	}
	if n := len(l.entries) - keepBodies; n > 0 {
		l.entries[n-1].Body = ""
	}
	l.mu.Unlock()
	l.changed()
	return e.ID
}

func (l *Ledger) Finish(id int, status string, tokens int, cost float64) {
	l.mu.Lock()
	for i := range l.entries {
		if l.entries[i].ID == id {
			e := &l.entries[i]
			e.Status, e.Tokens, e.Cost, e.Answered = status, tokens, cost, true
		}
	}
	l.mu.Unlock()
	l.changed()
}

func (l *Ledger) List() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Entry{}, l.entries...)
}

func (l *Ledger) Body(id int) string {
	for _, e := range l.List() {
		if e.ID == id {
			return e.Body
		}
	}
	return ""
}

// Find lists the entries whose body holds the text, ignoring case.
func (l *Ledger) Find(text string) []int {
	out := []int{}
	if text = strings.ToLower(text); text == "" {
		return out
	}
	for _, e := range l.List() {
		if strings.Contains(strings.ToLower(e.Body), text) {
			out = append(out, e.ID)
		}
	}
	return out
}

func (l *Ledger) Clear() {
	l.mu.Lock()
	l.entries = nil
	l.mu.Unlock()
	l.changed()
}

func (l *Ledger) changed() {
	if l.OnChange != nil {
		l.OnChange()
	}
}

// Site returns the registrable domain of a URL or host ("mail.google.com" →
// "google.com"), or "" for blank and non-web pages.
func Site(raw string) string {
	h := raw
	if strings.Contains(raw, ":") || strings.Contains(raw, "/") {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			return ""
		}
		h = u.Hostname()
	}
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	if net.ParseIP(h) != nil {
		return h
	}
	if d, err := publicsuffix.EffectiveTLDPlusOne(h); err == nil {
		return d
	}
	return h
}

// Local reports whether a URL points at this machine or a private network.
func Local(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	if h == "" {
		return false
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()
	}
	return !strings.Contains(h, ".") || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") ||
		strings.HasSuffix(h, ".internal") || strings.HasSuffix(h, ".lan") || strings.HasSuffix(h, ".home.arpa")
}

// Janitor decides when a site's cookies and storage have outlived their purpose.
type Janitor struct{ seen map[int]map[string]time.Time }

// Expired returns the stored sites in a container that no open tab is on and that
// were last in use longer than grace ago. The grace period lets sign-in redirects
// through another site finish.
func (j *Janitor) Expired(container int, stored, open []string, now time.Time, grace time.Duration) (out []string) {
	if j.seen == nil {
		j.seen = map[int]map[string]time.Time{}
	}
	seen := j.seen[container]
	if seen == nil {
		seen = map[string]time.Time{}
		j.seen[container] = seen
	}
	for _, s := range open {
		seen[s] = now
	}
	for _, rec := range stored {
		s := Site(rec)
		last, ok := seen[s]
		if !ok {
			seen[s] = now // first sighting starts the clock
			continue
		}
		if now.Sub(last) > grace {
			out = append(out, rec)
			delete(seen, s)
		}
	}
	return
}

// Touch notes that a site is in use, or about to be.
func (j *Janitor) Touch(container int, site string, now time.Time) {
	if seen := j.seen[container]; seen != nil {
		seen[site] = now
	}
}

func (j *Janitor) Forget(container int) { delete(j.seen, container) }
