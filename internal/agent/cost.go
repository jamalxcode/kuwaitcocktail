package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// What a request will probably cost, and the user's monthly limit.

// Estimate is a range in dollars. Say holds words for what figures cannot tell.
type Estimate struct {
	Low  float64 `json:"low"`
	High float64 `json:"high"`
	Say  string  `json:"say"`
}

func money(n float64) string {
	switch {
	case n <= 0:
		return "$0"
	case n < 0.0001:
		return "less than $0.0001"
	case n < 0.01:
		return fmt.Sprintf("$%.4f", n)
	}
	return fmt.Sprintf("$%.2f", n)
}

func (e Estimate) String() string {
	switch {
	case e.High == 0:
		return e.Say
	case money(e.Low) == money(e.High):
		return strings.TrimSpace("About " + money(e.High) + ". " + e.Say)
	}
	return strings.TrimSpace(money(e.Low) + " to " + money(e.High) + ". " + e.Say)
}

// Estimate works out the cost of a form as it is filled in so far, from the prices
// OpenRouter publishes. Where those do not say, it tells what the last one cost.
func (c *Client) Estimate(ctx context.Context, kind, id string, vals map[string]json.RawMessage) (e Estimate) {
	m, err := c.special(ctx, kind, id)
	if err != nil {
		return
	}
	v := func(n string) (s string) { json.Unmarshal(vals[n], &s); return }
	files := func(n string) (l []struct{}) { json.Unmarshal(vals[n], &l); return }
	switch kind {
	case "video":
		e = videoCost(m, v, string(vals["generate_audio"]) != "false", len(files("pictures"))+len(files("video")) > 0 || v("video") != "")
	case "image":
		e = c.imageCost(ctx, m, v, len(files("pictures")))
	case "music":
		if p, ok := m.rate("request"); ok {
			e.Low, e.High = p, p
		}
	case "embeddings", "rerank", "decisions":
		n := 0
		for k, r := range vals {
			if k != "pictures" && k != "type" {
				n += len([]rune(string(r)))
			}
		}
		if p, ok := m.rate("prompt"); ok {
			r, _ := m.rate("request")
			e.High = p*float64(n)/3 + r // a token is three to four letters, fewer in Arabic
			e.Low = p*float64(n)/5 + r
			if len(files("pictures")) > 0 {
				e.Say = "Pictures add to this."
			}
		}
	}
	if e.High == 0 && e.Say == "" {
		c.costMu.Lock()
		last := c.last[id]
		c.costMu.Unlock()
		if last > 0 {
			e.Say = "Your last one cost " + money(last) + "."
		} else {
			e.Say = "OpenRouter does not publish a figure for this model."
		}
	}
	if kind == "speech" {
		if n := len(spoken(v("input"), m.part)); n > 1 {
			e.Say = fmt.Sprintf("The text is long, so it is read in %d requests and joined. ", n) + e.Say
		}
	}
	return
}

func (m Special) rate(name string) (float64, bool) {
	s, ok := m.prices[name].(string)
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	return max(0, f), err == nil
}

// videoCost reads prices such as duration_seconds_with_audio_4k. Those that name a size
// or sound the user did not choose are left out; the rest give the range.
func videoCost(m Special, v func(string) string, sound, more bool) (e Estimate) {
	type price struct {
		rest string
		n    float64
	}
	var all []price
	least := 0.0
	for k := range m.prices {
		n, ok := m.rate(k)
		if strings.HasPrefix(k, "cents_") || k == "minimum_cents_per_generation" {
			n /= 100
		}
		if k == "minimum_cents_per_generation" {
			least = n
			continue
		}
		for _, p := range []string{"duration_seconds", "video_output_seconds", "cents_per_video_output_second", "cents_per_second_output"} {
			if rest, is := strings.CutPrefix(k, p); is && ok && n > 0 && !strings.Contains(rest, "hdr") {
				all = append(all, price{rest + "_", n})
			}
		}
	}
	keep := func(yes func(string) bool) {
		var l []price
		for _, p := range all {
			if yes(p.rest) {
				l = append(l, p)
			}
		}
		if l != nil {
			all = l
		}
	}
	has := func(s string) func(string) bool { return func(k string) bool { return strings.Contains(k, "_"+s+"_") } }
	if sound {
		keep(has("with_audio"))
	} else {
		keep(has("without_audio"))
	}
	if q := strings.ToLower(v("quality")); q != "" {
		keep(has(q))
	}
	if r := strings.ToLower(v("resolution")); r != "" {
		exact := false
		for _, p := range all {
			exact = exact || has(r)(p.rest)
		}
		if exact {
			keep(has(r))
		} else { // the general price
			keep(func(k string) bool {
				for _, s := range []string{"360p", "480p", "720p", "768p", "1080p", "2k", "4k"} {
					if has(s)(k) {
						return false
					}
				}
				return true
			})
		}
	}
	if len(all) == 0 {
		return
	}
	lo, hi := math.Inf(1), 0.0
	for _, p := range all {
		lo, hi = min(lo, p.n), max(hi, p.n)
	}
	short, long := 0.0, 0.0
	for _, f := range m.Fields {
		if f.Name == "duration" {
			for _, o := range f.Values {
				if n, err := strconv.ParseFloat(o.Value, 64); err == nil {
					if short == 0 || n < short {
						short = n
					}
					long = max(long, n)
				}
			}
		}
	}
	if n, err := strconv.ParseFloat(v("duration"), 64); err == nil {
		short, long = n, n
	}
	if long == 0 {
		return Estimate{Say: money(lo) + " for each second" + map[bool]string{true: ", up to " + money(hi)}[hi > lo] + "."}
	}
	e.Low, e.High = max(least, lo*short), max(least, hi*long)
	if more {
		e.Say = "Pictures or video you add can cost more."
	}
	if v("duration") == "" {
		e.Say = strings.TrimSpace("Choose a length for a closer figure. " + e.Say)
	}
	return
}

type imagePrice struct {
	For     string  `json:"billable"`
	Unit    string  `json:"unit"`
	Cost    float64 `json:"cost_usd"`
	Variant string  `json:"variant"`
}

// imageCost asks for the prices of a picture model the first time, which sends nothing
// but its name.
func (c *Client) imageCost(ctx context.Context, m Special, v func(string) string, pictures int) (e Estimate) {
	c.costMu.Lock()
	l, known := c.pictures[m.ID]
	c.costMu.Unlock()
	if !known {
		var r struct {
			Endpoints []struct {
				Pricing []imagePrice `json:"pricing"`
			} `json:"endpoints"`
		}
		c.get(ctx, "/images/models/"+m.ID+"/endpoints", "Look up a price", "", &r)
		for _, x := range r.Endpoints {
			l = append(l, x.Pricing)
		}
		c.costMu.Lock()
		if c.pictures == nil {
			c.pictures = map[string][][]imagePrice{}
		}
		c.pictures[m.ID] = l
		c.costMu.Unlock()
	}
	size := strings.ToLower(v("resolution"))
	mp := map[string]float64{"": 1, "0.5k": 0.25, "1k": 1, "1.5k": 2.25, "2k": 4, "4k": 16}[size]
	n, _ := strconv.ParseFloat(v("n"), 64)
	n = max(1, n)
	e.Low = math.Inf(1)
	for _, p := range l {
		lo, hi, exact := math.Inf(1), 0.0, false
		for _, x := range p {
			exact = exact || size != "" && strings.EqualFold(x.Variant, size)
		}
		in := 0.0
		for _, x := range p {
			if x.Unit == "image" && (x.For == "input_image" || x.For == "input_reference") {
				in = max(in, x.Cost*float64(pictures))
			}
			if x.For != "output_image" || exact && !strings.EqualFold(x.Variant, size) {
				continue
			}
			cost := x.Cost
			if x.Unit == "megapixel" && mp > 0 {
				cost *= mp
			} else if x.Unit != "image" {
				continue
			}
			lo, hi = min(lo, cost*n), max(hi, cost*n)
		}
		if hi > 0 {
			e.Low, e.High = min(e.Low, lo+in), max(e.High, hi+in)
		}
	}
	if e.High == 0 {
		e.Low = 0
	}
	return
}

// ---- monthly limit

// OverLimit is returned before anything is sent when the user's monthly limit would be
// passed. Going over needs their yes.
type OverLimit struct{ Spent, Next, Limit float64 }

func (o OverLimit) Error() string {
	s := fmt.Sprintf("You have spent %s this month and your limit is %s.", money(o.Spent), money(o.Limit))
	if o.Spent < o.Limit {
		s = fmt.Sprintf("You have spent %s this month. This could cost %s, which passes your limit of %s.", money(o.Spent), money(o.Next), money(o.Limit))
	}
	return s
}

type costs struct {
	costMu   sync.Mutex
	session  float64 // spent since the browser started
	base     float64 // OpenRouter's figure for the month
	at       float64 // session when it was asked for
	asked    time.Time
	extra    float64            // allowed on top of the limit by the user, this month
	last     map[string]float64 // model → cost of the last result
	pictures map[string][][]imagePrice
}

func (c *Client) paid(model string, n float64) {
	c.costMu.Lock()
	defer c.costMu.Unlock()
	c.session += n
	if n > 0 {
		if c.last == nil {
			c.last = map[string]float64{}
		}
		c.last[model] = n
	}
}

func sameMonth(a, b time.Time) bool {
	a, b = a.UTC(), b.UTC()
	return a.Year() == b.Year() && a.Month() == b.Month()
}

// Month is what was spent this month with the user's key, here or elsewhere. It asks
// OpenRouter once an hour at most.
func (c *Client) Month(ctx context.Context) (float64, error) {
	c.costMu.Lock()
	fresh := sameMonth(c.asked, time.Now()) && time.Since(c.asked) < time.Hour
	c.costMu.Unlock()
	if !fresh {
		if _, err := c.Balance(ctx); err != nil {
			return 0, err
		}
	}
	c.costMu.Lock()
	defer c.costMu.Unlock()
	return c.base + c.session - c.at, nil
}

// Allow lets the user go over the limit by an amount until the month or the session ends.
func (c *Client) Allow(more float64) {
	c.costMu.Lock()
	defer c.costMu.Unlock()
	c.extra += more
}

// Gate checks the monthly limit before something that costs about next dollars.
func (c *Client) Gate(ctx context.Context, next float64) error {
	limit := 0.0
	if c.Limit != nil {
		limit = c.Limit()
	}
	if limit <= 0 {
		return nil
	}
	now, err := c.Month(ctx)
	if err != nil {
		return errors.New("Your spending this month could not be checked, so nothing was sent. " + err.Error())
	}
	c.costMu.Lock()
	limit += c.extra
	c.costMu.Unlock()
	if now >= limit || now+next > limit {
		return OverLimit{now, next, limit}
	}
	return nil
}

// month asks the user when the monthly limit is reached during a task.
func (a *Agent) month(ctx context.Context) error {
	if a.Client == nil || local(a.model()) {
		return nil
	}
	err := a.Client.Gate(ctx, 0)
	var over OverLimit
	if !errors.As(err, &over) {
		return err
	}
	v, err := a.ask(ctx, Event{Kind: "limit", Text: over.Error() + " Keep going?", Detail: "Change the limit in Settings.", Options: []string{"Allow $5 more", "Stop here"}})
	if err != nil {
		return err
	}
	if v != "Allow $5 more" {
		return fmt.Errorf("Stopped at your monthly limit.%w", errPaused)
	}
	a.Client.Allow(max(0, over.Spent-over.Limit) + 5)
	return nil
}
