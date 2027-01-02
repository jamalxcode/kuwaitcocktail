package browser

import (
	"context"
	"os/user"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/start"
)

// What the start page shows from elsewhere: weather and prices from the internet and
// appointments from the Mac's calendar. Each is off until the user asks for it, and each
// request for weather or prices is in the ledger.
type outside struct {
	weather  *start.Weather
	place    string
	prices   []start.Quote
	priced   time.Time
	busy     map[string]bool
	tried    map[string]time.Time
	failed   map[string]bool
	events   []platform.Appointment
	eventsNo string
	find     *start.Find
}

const weatherAge, priceAge, eventAge = 30 * time.Minute, 10 * time.Minute, 5 * time.Minute

// firstName is how the user of this Mac is called. It stays in the browser's own page.
func firstName() string {
	u, err := user.Current()
	if err != nil {
		return ""
	}
	n, _, _ := strings.Cut(strings.TrimSpace(u.Name), " ")
	return n
}

// turn reports whether something should be fetched now, and marks it as under way.
func (a *App) turn(what string, age time.Duration, now bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	o := &a.out
	if o.busy == nil {
		o.busy, o.tried, o.failed = map[string]bool{}, map[string]time.Time{}, map[string]bool{}
	}
	if o.busy[what] || !now && time.Since(o.tried[what]).Abs() < age {
		return false
	}
	o.busy[what], o.tried[what] = true, time.Now()
	return true
}

func (a *App) done(what string, ok bool) {
	a.mu.Lock()
	a.out.busy[what], a.out.failed[what] = false, !ok
	a.mu.Unlock()
	a.sendStart()
}

// lookOutside fetches what is wanted and has grown old. now asks again for all of it.
func (a *App) lookOutside(now bool) {
	s := a.Store.Get()
	if c, ok := start.PlaceOf(s.City); s.Weather && ok {
		a.mu.Lock()
		moved := a.out.place != c.Name
		a.mu.Unlock()
		if a.turn("weather", weatherAge, now || moved) {
			go a.readWeather(c)
		}
	}
	if s.Market && a.turn("prices", priceAge, now) {
		go a.readPrices()
	}
	if s.Calendar && a.turn("events", eventAge, now) {
		go a.readEvents(false)
	}
}

func (a *App) readWeather(c start.City) {
	id := a.Ledger.Begin(privacy.Entry{Host: "api.open-meteo.com", Purpose: "Weather for the start page, because you turned it on", Body: "GET " + start.WeatherURL(c) + "\n\nThe middle of " + c.Name + ", not where you are. No cookies."})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	w, err := start.FetchWeather(ctx, c)
	status := "ok"
	if err != nil {
		status = err.Error()
	}
	a.Ledger.Finish(id, status, 0, 0)
	a.mu.Lock()
	if err == nil {
		a.out.weather = &w
	} else if a.out.place != c.Name {
		a.out.weather = nil
	}
	a.out.place = c.Name
	a.mu.Unlock()
	a.done("weather", err == nil)
}

func (a *App) readPrices() {
	l, body := a.habits.Symbols(), ""
	for _, s := range l {
		body += "GET " + start.PriceURL(s) + "\n"
	}
	if len(l) == 0 {
		a.mu.Lock()
		a.out.prices = nil
		a.mu.Unlock()
		a.done("prices", true)
		return
	}
	id := a.Ledger.Begin(privacy.Entry{Host: "query1.finance.yahoo.com", Purpose: "Prices for the start page, because you turned them on", Body: body + "\nYahoo learns which prices you watch, not who you are. No cookies."})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	q := start.FetchPrices(ctx, l)
	status := "ok"
	if len(q) == 0 {
		status = "no answer"
	}
	a.Ledger.Finish(id, status, 0, 0)
	a.mu.Lock()
	if len(q) > 0 {
		a.out.prices, a.out.priced = q, time.Now()
	}
	a.mu.Unlock()
	a.done("prices", len(q) > 0)
}

// readEvents reads today's appointments. Only with ask may macOS show its question.
func (a *App) readEvents(ask bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	l, err := a.Host.Events(ctx, ask)
	a.mu.Lock()
	a.out.events, a.out.eventsNo = l, ""
	if err != nil {
		a.out.events, a.out.eventsNo = nil, err.Error()
	}
	a.mu.Unlock()
	a.done("events", err == nil)
}
