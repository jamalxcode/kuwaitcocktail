package browser

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/start"
)

// What the start page knows about the user, encrypted like the bookmarks.
const startName = "start"

const newsAge = 30 * time.Minute

type news struct {
	all    []start.Story // in memory only
	at     time.Time
	tried  time.Time
	busy   bool
	failed []string
}

func (a *App) openStart() {
	raw, err := a.Secrets.Get(startName)
	if err != nil {
		raw = ""
	}
	a.habits = start.Load(raw)
	if err != nil || !a.Store.Get().LearnUse {
		return
	}
	var seen []start.Site // the bookmarks have counted visits for longer
	l, _ := a.Book.List()
	for _, b := range l {
		if b.Visits > 1 {
			u, _ := url.Parse(b.URL)
			seen = append(seen, start.Site{URL: u.Scheme + "://" + u.Host + "/", Title: b.Title, Score: float64(min(b.Visits, 10)), Last: b.Last})
		}
	}
	if len(seen) > 0 && a.habits.Seed(seen) {
		a.saveStart()
	}
}

func (a *App) saveStart() { a.persist(startName, a.habits.Save) }

// learn counts a stay on a page for the start page. Call with mu held.
func (a *App) learn(t *tab, site bool) {
	s := a.Store.Get()
	if !s.LearnUse || privacy.Site(t.URL) == privacy.Site(Resolve("a b", s.Search)) {
		return
	}
	if t.undo == nil {
		t.undo = map[string][]func(){}
	}
	k := privacy.Site(t.URL)
	if site {
		t.undo[k] = append(t.undo[k], a.habits.Visit(t.URL, t.Title))
	} else {
		t.undo[k] = append(t.undo[k], a.habits.Read(t.URL, t.Title))
	}
	a.saveStart()
}

func (a *App) feeds() (out []start.Feed) {
	off := a.Store.Get().NewsOff
	for _, f := range start.Feeds {
		if !off[f.Topic] {
			out = append(out, f)
		}
	}
	for _, f := range a.habits.Feeds() {
		if u, err := url.Parse(f); err == nil {
			out = append(out, start.Feed{Topic: "Yours", Name: strings.TrimPrefix(u.Hostname(), "www."), URL: f})
		}
	}
	return
}

// sendStart gives the start page what it shows.
func (a *App) sendStart() {
	a.mu.Lock()
	n := a.news
	a.mu.Unlock()
	on := map[string]bool{}
	for _, f := range a.feeds() {
		on[f.Name] = true
	}
	var all []start.Story
	if a.Store.Get().News {
		for _, s := range n.all {
			if on[s.Feed] {
				all = append(all, s)
			}
		}
	}
	stories := a.habits.Pick(all, 24)
	a.mu.Lock()
	a.stories = stories
	a.mu.Unlock()
	a.toUI("start", map[string]any{"pins": a.habits.Pins(), "own": a.habits.Own(), "order": a.habits.Order(), "rising": start.Rising(all, 6, time.Now()), "prayer": a.prayer(time.Now()),
		"top": a.habits.Top(12), "words": a.habits.Interests(12), "shelves": a.habits.Shelves(), "stories": stories,
		"note": a.habits.Note(), "feeds": a.habits.Feeds(), "topics": start.Topics(), "at": n.at, "busy": n.busy, "failed": n.failed})
}

// prayer lists today's prayer times, and the next one.
func (a *App) prayer(now time.Time) map[string]any {
	names := []string{}
	for _, c := range start.Cities {
		names = append(names, c.Name)
	}
	m := map[string]any{"cities": names}
	c, ok := start.CityOf(a.Store.Get().City)
	if !ok {
		return m
	}
	l, next := []map[string]any{}, false
	for _, p := range c.Prayers(now) {
		x := map[string]any{"name": p.Name, "clock": p.At.Format("15:04"), "at": p.At}
		if !next && p.At.After(now) && p.Name != "Sunrise" {
			next, x["next"] = true, true
		}
		l = append(l, x)
	}
	if t := c.Prayers(now.Add(24 * time.Hour)); !next && len(t) > 0 {
		m["tomorrow"] = map[string]any{"name": t[0].Name, "clock": t[0].At.Format("15:04"), "at": t[0].At}
	}
	m["city"], m["list"] = c.Name, l
	return m
}

// brief has the AI sum up the headlines on the page, once the user has seen the price.
func (a *App) brief(win int, lang string, ok agent.Consent) {
	a.mu.Lock()
	if a.briefing {
		a.mu.Unlock()
		return
	}
	a.briefing = true
	l := []agent.Headline{}
	for _, s := range a.stories {
		l = append(l, agent.Headline{Title: s.Title, Source: s.Source, URL: s.URL})
	}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.briefing = false
		a.mu.Unlock()
	}()
	if len(l) == 0 {
		a.toWin(win, "brief", map[string]any{"error": "There are no headlines yet. Press Refresh first."})
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	text, cost, err := a.Agent.Brief(ctx, l, lang, ok)
	var need agent.NeedsOK
	switch {
	case errors.As(err, &need):
		a.toWin(win, "brief", map[string]any{"ask": need.Title, "detail": need.Detail})
	case err != nil:
		a.toWin(win, "brief", map[string]any{"error": err.Error(), "over": errors.As(err, new(agent.OverLimit))})
	default:
		a.toWin(win, "brief", map[string]any{"text": text, "cost": cost, "at": time.Now()})
	}
	if cost > 0 {
		a.balance()
	}
}

// readNews fetches the headlines if they are old, or now if the user asked. Builds
// without a version number never do this by themselves.
func (a *App) readNews(now bool) {
	a.mu.Lock()
	if !a.Store.Get().News || a.news.busy || !now && (!number.MatchString(Version) || time.Since(a.news.tried).Abs() < newsAge) {
		a.mu.Unlock()
		return
	}
	a.news.busy, a.news.tried = true, time.Now()
	a.mu.Unlock()
	a.sendStart()
	feeds, body := a.feeds(), "The same for everyone who uses these topics. No cookies and nothing about you were sent.\n"
	for _, f := range feeds {
		body += "\nGET " + f.URL
	}
	id := a.Ledger.Begin(privacy.Entry{Host: "news publishers", Purpose: "Fetch headlines for the start page", Body: body})
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	all, failed := start.Fetch(ctx, feeds)
	status := "ok"
	if len(all) == 0 && len(feeds) > 0 {
		status = "no publisher answered"
	}
	a.Ledger.Finish(id, status, 0, 0)
	a.mu.Lock()
	a.news.busy, a.news.failed = false, failed
	if len(all) > 0 || len(feeds) == 0 {
		a.news.all, a.news.at = all, time.Now()
	}
	a.mu.Unlock()
	a.sendStart()
}

// startCommand handles the start page. It must not hold mu.
func (a *App) startCommand(win int, cmd, text string, on bool, value json.RawMessage) bool {
	switch cmd {
	case "start":
		go func() { a.sendStart(); a.readNews(on) }()
		return true
	case "startNote":
		a.habits.SetNote(text)
		a.saveStart()
		return true // the page that wrote it shows it already
	case "brief":
		var ok agent.Consent
		json.Unmarshal(value, &ok)
		go a.brief(win, map[bool]string{true: "Arabic", false: "English"}[text == "ar"], ok)
		return true
	case "startPin":
		var v struct{ Name, Before string }
		json.Unmarshal(value, &v)
		a.habits.Pin(start.Link{Name: v.Name, URL: text}, on, v.Before)
		a.saveIcons()
	case "startOwn":
		var v *start.Shelf
		if json.Unmarshal(value, &v) != nil {
			return true
		}
		a.habits.SetOwn(text, v)
	case "startOrder":
		var v []string
		if json.Unmarshal(value, &v) != nil {
			return true
		}
		a.habits.SetOrder(v)
	case "startHide":
		a.habits.Hide(text)
	case "startMute":
		a.habits.Mute(text)
	case "startForget":
		a.habits.Forget()
	case "startFeed":
		text = strings.TrimSpace(text)
		if on {
			if !strings.Contains(text, "://") {
				text = "https://" + text
			}
			if u, err := url.Parse(text); err != nil || u.Scheme != "https" || privacy.Site(text) == "" || privacy.Local(text) {
				a.toUI("notice", "Write the https address of an RSS or Atom feed")
				return true
			}
		}
		a.habits.SetFeed(text, on)
		if on {
			defer func() { go a.readNews(true) }()
		}
	default:
		return false
	}
	a.saveStart()
	go a.sendStart()
	return true
}
