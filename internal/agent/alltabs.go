package agent

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

const (
	mostTabs  = 12
	allTabs   = 72000 // characters from all of them together
	leastEach = 4000
)

var anyRef = regexp.MustCompile(`\[(f\d+-)?\d+\] `)

// readTabs reads every ordinary tab for a question about all of them, after one question
// that names the sites. Terminals, visit-once tabs, banks, email and dangerous pages stay out.
func (a *Agent) readTabs(ctx context.Context) (output, error) {
	var l []Tab
	var ask, left []string
	out := func(why string) { left = append(left, why) }
	secret := 0
	for _, t := range a.Browser.Tabs() {
		switch {
		case t.Hidden || t.Term != "" || !strings.HasPrefix(t.URL, "http"):
		case t.Once || strict(t.URL):
			secret++ // not even named
		case a.Browser.Danger(t.URL) != "":
			out("a page the browser considers dangerous")
		case len(l) == mostTabs:
			out("tab " + fmt.Sprint(t.ID) + ", because there are too many")
		default:
			l = append(l, t)
			if tag := a.tag(t, t.URL); !a.shared(tag) && !slices.Contains(ask, tag) {
				ask = append(ask, tag)
			}
		}
	}
	if secret > 0 {
		out(fmt.Sprintf("%d private tabs (bank, email or visit-once), which are only read one at a time when the user asks", secret))
	}
	if len(l) == 0 {
		return output{}, errors.New("there are no open web pages to read; left out: " + strings.Join(append(left, "nothing else"), "; "))
	}
	if len(ask) > 0 {
		m := a.model()
		a.mu.Lock()
		no := a.denied[vendor(m)+" all tabs"]
		a.mu.Unlock()
		v := ""
		if !no {
			var err error
			v, err = a.ask(ctx, Event{Kind: "share", Text: fmt.Sprintf("Share your %d open tabs with the AI?", len(l)),
				Detail:  "Pages from " + strings.Join(ask, ", ") + " will be sent through OpenRouter to " + vendor(m) + ". Passwords and card fields are never included. Bank, email and visit-once tabs are left out.",
				Options: []string{"Share", "Don't share"}})
			if err != nil {
				return output{}, err
			}
		}
		if v != "Share" {
			if v != later {
				a.mu.Lock()
				a.denied[vendor(m)+" all tabs"] = true
				a.mu.Unlock()
			}
			return output{}, fmt.Errorf("%w to share the open tabs with you. Continue without them", errDeclined)
		}
		a.grant(m, ask)
	}
	each := max(leastEach, allTabs/len(l))
	got, sites := make([]string, len(l)), make([][]string, len(l))
	var wg sync.WaitGroup
	for i, t := range l {
		wg.Go(func() {
			var s snapshot
			var err error
			for try := range 8 { // a sleeping tab loads first
				if s, err = a.snapshot(ctx, t); err == nil && strings.TrimSpace(s.Text) != "" || ctx.Err() != nil || try == 7 {
					break
				}
				if err != nil && !strings.Contains(err.Error(), "asleep") && !strings.Contains(err.Error(), "loading") {
					break
				}
				select {
				case <-ctx.Done():
				case <-time.After(700 * time.Millisecond):
				}
			}
			site := privacy.Site(t.URL)
			switch tag := a.tag(t, s.URL); {
			case err != nil:
				got[i] = fmt.Sprintf("Tab %d (%s) could not be read.", t.ID, site)
			case !a.shared(tag) || strict(s.URL) || a.Browser.Danger(s.URL) != "": // it went somewhere else meanwhile
				got[i] = fmt.Sprintf("Tab %d has moved to another site that was not shared.", t.ID)
			default:
				r := []rune(anyRef.ReplaceAllString(s.Text, ""))
				more := ""
				if len(r) > each {
					r, more = r[:each], "\n(cut here; switch_tab and read_page show the rest)"
				}
				got[i] = fence(s.URL, fmt.Sprintf("Tab %d: %s\n\n%s%s", t.ID, oneLine(s.Title, 200), string(r), more))
				sites[i] = append(s.sites, nonEmpty(tag)...)
			}
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return output{}, ctx.Err()
	}
	head := fmt.Sprintf("%d open tabs. Answer across all of them in one reply and link each claim to the page it comes from.", len(l))
	if len(left) > 0 {
		head += " Left out: " + strings.Join(left, "; ") + ". Say so if it matters."
	}
	o := output{text: head + "\n\n" + strings.Join(got, "\n\n"), bulk: "page"}
	for _, x := range sites {
		for _, s := range x {
			if !slices.Contains(o.sites, s) {
				o.sites = append(o.sites, s)
			}
		}
	}
	return o, nil
}
