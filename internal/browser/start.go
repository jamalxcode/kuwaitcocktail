package browser

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/start"
)

// What the start page knows about the user, encrypted like the bookmarks.
const startName, newsName = "start", "news"

const newsAge = 30 * time.Minute

type news struct {
	all    []start.Story // in memory only
	at     time.Time
	tried  time.Time
	busy   bool
	failed []string
	pics   map[string]string  // story → its picture
	stop   context.CancelFunc // ends what is being fetched
	round  int                // goes up when everything is erased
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

// openNews brings back the last headlines, so that the page has some at once. They are the
// same for everyone who reads these topics.
func (a *App) openNews() {
	if s := a.Store.Get(); s.News && !s.StartStill["keep"] {
		raw, _ := a.Secrets.Get(newsName)
		a.news.all, a.news.at = start.Unpack(raw, time.Now())
	}
}

// saveNews puts the headlines away, or removes them if they should not be kept.
func (a *App) saveNews() {
	if s := a.Store.Get(); (!s.News || s.StartStill["keep"]) && !a.Secrets.Has(newsName) {
		return
	}
	a.persist(newsName, func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		if s := a.Store.Get(); !s.News || s.StartStill["keep"] || len(a.news.all) == 0 {
			return ""
		}
		return start.Pack(a.news.all, a.news.at)
	})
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
	s := a.Store.Get()
	still := s.StartStill
	stories := []start.Story{}
	if still["news"] {
		stories = a.habits.Latest(all, 24)
	} else {
		stories = a.habits.Pick(all, 24)
	}
	place := ""
	if c, ok := start.PlaceOf(s.City); ok {
		place = c.Name
	}
	layout, plan := a.habits.Layout(s.StartOff)
	a.mu.Lock()
	a.stories = stories
	if a.out.find == nil {
		f := a.habits.Surprise(!still["explore"])
		a.out.find = &f
	}
	o, pics := a.out, map[string]string{}
	for _, x := range stories {
		if p := n.pics[x.URL]; p != "" {
			pics[x.URL] = p
		}
		for _, r := range x.More { // the picture may have come with another report
			if p := n.pics[r.URL]; p != "" && pics[x.URL] == "" {
				pics[x.URL] = p
			}
		}
	}
	recent, left := a.goOn(12)
	failing := map[string]bool{"weather": o.failed["weather"], "prices": o.failed["prices"]}
	a.mu.Unlock()
	var sky *start.Weather
	if s.Weather && o.place == place {
		sky = o.weather
	}
	var prices []start.Quote
	if s.Market {
		prices = o.prices
	}
	var events []platform.Appointment
	if s.Calendar {
		events = o.events
	}
	a.toUI("start", map[string]any{"name": s.Name, "place": place, "layout": layout, "plan": plan, "layouts": start.Layouts, "tasks": a.habits.Tasks(), "days": a.habits.Days(), "clocks": a.habits.Clocks(), "hidden": a.habits.Hidden(), "kinds": a.habits.Kinds(!still["kinds"]), "weather": sky,
		"prices": prices, "symbols": a.habits.Symbols(), "known": start.Known, "priced": o.priced, "events": events, "eventsNo": o.eventsNo, "find": o.find, "pics": pics, "recent": recent, "left": left, "failing": failing,
		"pins": a.habits.Pins(), "own": a.habits.Own(), "rising": start.Rising(all, 6, time.Now()), "prayer": a.prayer(time.Now()),
		"top": a.habits.Top(12), "words": a.habits.Interests(12), "stories": stories,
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
	life := a.life.now()
	if was := a.briefing[win]; was != nil && was.Err() == nil {
		a.mu.Unlock()
		return // this window shows that it is being written
	}
	if a.briefing == nil {
		a.briefing = map[int]context.Context{}
	}
	a.briefing[win] = life
	l := []agent.Headline{}
	for _, s := range a.stories {
		l = append(l, agent.Headline{Title: s.Title, Source: s.Source, URL: s.URL})
	}
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		if a.briefing[win] == life {
			delete(a.briefing, win)
		}
		a.mu.Unlock()
	}()
	if len(l) == 0 {
		a.toWin(win, "brief", map[string]any{"error": "There are no headlines yet. Press Refresh first."})
		return
	}
	ctx, cancel := context.WithTimeout(life, 2*time.Minute)
	defer cancel()
	text, cost, err := a.Agent.Brief(ctx, l, lang, ok)
	if life.Err() != nil { // erased meanwhile
		return
	}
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

// stopNews ends what is being fetched; what still arrives is not taken. Call with mu held.
func (a *App) stopNews() {
	if a.news.stop != nil {
		a.news.stop()
	}
	if a.news.busy {
		a.news.tried = time.Time{} // turned on again, it starts over
	}
	a.news.stop, a.news.busy, a.news.pics = nil, false, nil
	a.news.round++
}

var fetchNews, fetchPictures = start.Fetch, start.Pictures

// readNews fetches the headlines if they are old, or now if the user asked. Builds
// without a version number never do this by themselves.
func (a *App) readNews(now bool) {
	a.mu.Lock()
	if !a.Store.Get().News || a.news.busy || !now && (!number.MatchString(Version) || time.Since(a.news.tried).Abs() < newsAge) {
		a.mu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	a.news.busy, a.news.tried, a.news.stop = true, time.Now(), cancel
	round := a.news.round
	a.mu.Unlock()
	a.sendStart()
	feeds, body := a.feeds(), "The same for everyone who uses these topics. No cookies and nothing about you were sent.\n"
	for _, f := range feeds {
		body += "\nGET " + f.URL
	}
	id := a.Ledger.Begin(privacy.Entry{Host: "news publishers", Purpose: "Fetch headlines for the start page", Body: body})
	all, failed := fetchNews(ctx, feeds, func(l []start.Story) { // the first time there is nothing else to show
		a.mu.Lock()
		none := len(a.news.all) == 0 && a.news.round == round
		if none {
			a.news.all = l
		}
		a.mu.Unlock()
		if none {
			a.sendStart()
		}
	})
	status := "ok"
	if len(all) == 0 && len(feeds) > 0 {
		status = "no publisher answered"
	}
	a.Ledger.Finish(id, status, 0, 0)
	a.mu.Lock()
	if a.news.round != round { // erased or turned off meanwhile
		a.mu.Unlock()
		return
	}
	a.news.busy, a.news.failed = false, failed
	if len(all) > 0 || len(feeds) == 0 {
		a.news.all, a.news.at = all, time.Now()
	}
	a.mu.Unlock()
	a.saveNews()
	a.sendStart()
	a.readPictures(all, round)
}

// readPictures fetches those of the stories most outlets carry. Which they are depends on
// the news alone, so nobody who is asked learns what the user reads.
func (a *App) readPictures(all []start.Story, round int) {
	if a.Store.Get().StartStill["pics"] {
		a.mu.Lock()
		a.news.pics = nil
		a.mu.Unlock()
		return
	}
	front := start.Front(all, 4, time.Now())
	if len(front) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	a.mu.Lock()
	if a.news.round != round {
		a.mu.Unlock()
		return
	}
	a.news.stop = cancel
	a.mu.Unlock()
	body := "Pictures of the stories most outlets carry, whatever you read. No cookies.\n"
	for _, s := range front {
		body += "\nGET " + s.Picture()
	}
	id := a.Ledger.Begin(privacy.Entry{Host: "news publishers", Purpose: "Fetch pictures of the main stories", Body: body})
	pics := fetchPictures(ctx, front)
	a.Ledger.Finish(id, "ok", 0, 0)
	a.mu.Lock()
	if a.news.round == round {
		a.news.pics = pics
	}
	a.mu.Unlock()
	a.sendStart()
}

// startCommand handles the start page. It must not hold mu.
func (a *App) startCommand(win int, cmd, text string, on bool, value json.RawMessage) bool {
	switch cmd {
	case "start":
		go func() { a.sendStart(); a.lookOutside(false); a.readNews(on) }()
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
	case "startPlan": // how the widgets stand; null goes back to how it came
		var v *start.Layout
		if json.Unmarshal(value, &v) != nil {
			return true
		}
		a.habits.SetLayout(text, v)
		if v != nil {
			a.saveStart()
			return true // the page shows it already; other windows when they ask
		}
	case "startLayout":
		a.habits.Choose(text)
	case "startTask":
		a.habits.AddTask(text)
	case "startTick":
		var v struct{ Done, Gone bool }
		json.Unmarshal(value, &v)
		a.habits.SetTask(text, v.Done, v.Gone)
	case "startDay":
		var v struct {
			Date string
			Gone bool
		}
		json.Unmarshal(value, &v)
		if v.Gone {
			a.habits.DropDay(text)
		} else if !a.habits.AddDay(text, v.Date) {
			a.toWin(win, "notice", tip("need day", "Write a name and choose a day from today on. There is room for 12."))
			return true
		}
	case "startClock":
		var v string
		json.Unmarshal(value, &v)
		if !a.habits.SetClock(start.Clock{Zone: v, Name: text}, on) {
			a.toWin(win, "notice", tip("need place", "That place is not known. Try a large city nearby."))
			return true
		}
	case "startMove":
		var v string
		json.Unmarshal(value, &v)
		a.habits.Move(text, v)
	case "startFind":
		f := a.habits.Surprise(!a.Store.Get().StartStill["explore"])
		a.mu.Lock()
		a.out.find = &f
		a.mu.Unlock()
	case "startSymbol":
		if !a.habits.SetSymbol(text, on) {
			a.toUI("notice", tip("need bars", "Write a symbol as Yahoo Finance does, such as AAPL or BTC-USD. There is room for 12."))
			return true
		}
		if a.Store.Get().Market {
			defer func() {
				if a.turn("prices", 0, true) {
					go a.readPrices()
				}
			}()
		}
	case "startAgain": // look outside again, after a switch was turned on
		go a.lookOutside(true)
		return true
	case "startCalendar":
		if a.turn("events", 0, true) {
			go a.readEvents(true)
		}
		return true
	case "startPast": // forget one page to go on with, or all of them
		a.mu.Lock()
		a.forgetRecent(func(p recentPage) bool { return text == "" || p.URL == text })
		a.mu.Unlock()
	case "startResume":
		a.mu.Lock()
		if w := a.wins[win]; w != nil {
			open := a.openNow()
			for i := len(a.lately) - 1; i >= 0; i-- {
				if p := &a.lately[i]; p.Open {
					p.Open = false
					if open[p.URL] {
						continue
					}
					a.nextTab++ // each loads when it is first looked at
					a.tabs = append(a.tabs, &tab{ID: a.nextTab, URL: p.URL, Title: p.Title, Win: win})
				}
			}
			a.show()
		}
		a.mu.Unlock()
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
				a.toUI("notice", tip("need news", "Write the https address of an RSS or Atom feed"))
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
