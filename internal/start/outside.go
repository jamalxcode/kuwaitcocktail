package start

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // pictures of publishers
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// What the start page can fetch besides headlines. Weather and prices only once the user
// has asked for them.

// Hosts asked; tests use one on this Mac.
var (
	WeatherHost = "https://api.open-meteo.com"
	PriceHost   = "https://query1.finance.yahoo.com"
)

const agentName = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Safari/605.1.15"

func get(ctx context.Context, address string, most int64) ([]byte, error) {
	r, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", agentName)
	p, err := Client.Do(r)
	if err != nil {
		return nil, err
	}
	defer p.Body.Close()
	if p.StatusCode != 200 {
		return nil, fmt.Errorf("answered %d", p.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(p.Body, most+1))
	if int64(len(b)) > most {
		return nil, errors.New("too large")
	}
	return b, err
}

// PlaceOf finds a city by name, or without one the first of this computer's time zone.
func PlaceOf(name string) (City, bool) {
	z := Zone()
	for _, c := range Cities {
		if name == c.Name || name == "" && c.Zone == z {
			return c, true
		}
	}
	return City{}, false
}

type Weather struct {
	Temp float64   `json:"temp"`
	High float64   `json:"high"`
	Low  float64   `json:"low"`
	Code int       `json:"code"` // of the World Meteorological Organization
	Day  bool      `json:"day"`
	At   time.Time `json:"at"`
}

// WeatherURL names the city's middle to a tenth of a degree, about ten kilometres.
func WeatherURL(c City) string {
	return fmt.Sprintf("%s/v1/forecast?latitude=%.1f&longitude=%.1f&current=temperature_2m,weather_code,is_day&daily=temperature_2m_max,temperature_2m_min&timezone=auto&forecast_days=1", WeatherHost, c.Lat, c.Lon)
}

func FetchWeather(ctx context.Context, c City) (w Weather, err error) {
	b, err := get(ctx, WeatherURL(c), 64<<10)
	if err != nil {
		return w, err
	}
	var d struct {
		Current *struct {
			T     float64 `json:"temperature_2m"`
			Code  int     `json:"weather_code"`
			IsDay int     `json:"is_day"`
		}
		Daily struct {
			Max []float64 `json:"temperature_2m_max"`
			Min []float64 `json:"temperature_2m_min"`
		}
	}
	if err = json.Unmarshal(b, &d); err != nil || d.Current == nil {
		return w, errors.New("the answer could not be read")
	}
	w = Weather{Temp: d.Current.T, High: d.Current.T, Low: d.Current.T, Code: d.Current.Code, Day: d.Current.IsDay == 1, At: time.Now()}
	if len(d.Daily.Max) > 0 && len(d.Daily.Min) > 0 {
		w.High, w.Low = d.Daily.Max[0], d.Daily.Min[0]
	}
	return w, nil
}

type Quote struct {
	Symbol   string    `json:"symbol"`
	Name     string    `json:"name"`
	Price    float64   `json:"price"`
	Change   float64   `json:"change"` // percent since the last close
	Currency string    `json:"currency"`
	Points   []float64 `json:"points"`
	At       time.Time `json:"at"`
}

var symbol = regexp.MustCompile(`^[A-Z0-9.^=-]{1,15}$`)

// Known are symbols with plain names.
var Known = []Link{{"Kuwait Premier", "^BKP.KW"}, {"Brent oil", "BZ=F"}, {"Gold", "GC=F"}, {"Silver", "SI=F"}, {"S&P 500", "^GSPC"}, {"Nasdaq", "^IXIC"}, {"Dow Jones", "^DJI"}, {"FTSE 100", "^FTSE"}, {"Bitcoin", "BTC-USD"}, {"Euro in dollars", "EURUSD=X"}, {"Pound in dollars", "GBPUSD=X"}, {"Dollar in dinars", "KWD=X"}}

func (u *Use) Symbols() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.d.Symbols != nil {
		return append([]string{}, u.d.Symbols...)
	}
	if Zone() == "Asia/Kuwait" {
		return []string{"^BKP.KW", "BZ=F", "GC=F"}
	}
	return []string{"^GSPC", "BZ=F", "GC=F"}
}

// SetSymbol adds or removes one. It reports whether that made sense.
func (u *Use) SetSymbol(s string, on bool) bool {
	l := u.Symbols()
	s = strings.ToUpper(strings.TrimSpace(s))
	l = slices.DeleteFunc(l, func(x string) bool { return x == s })
	if on {
		if !symbol.MatchString(s) || len(l) >= 12 {
			return false
		}
		l = append(l, s)
	}
	u.mu.Lock()
	u.d.Symbols = l
	u.mu.Unlock()
	return true
}

func PriceURL(s string) string { return priceURL(s, "range=10d&interval=1d") }

func priceURL(s, span string) string {
	return PriceHost + "/v8/finance/chart/" + url.PathEscape(s) + "?" + span
}

// fetchPrice reads the last days' closes. Where there are none, as for some indexes, it
// reads the day itself. The closes come first because the "previous close" given for oil
// and metals belongs to the old contract for a while after a new one starts.
func fetchPrice(ctx context.Context, s string) (Quote, error) {
	q, err := readPrice(ctx, s, PriceURL(s), true)
	if err == nil && len(q.Points) < 2 {
		if day, err := readPrice(ctx, s, priceURL(s, "range=1d&interval=15m"), false); err == nil {
			return day, nil
		}
	}
	return q, err
}

func readPrice(ctx context.Context, s, address string, days bool) (q Quote, err error) {
	b, err := get(ctx, address, 1<<20)
	if err != nil {
		return q, err
	}
	var d struct {
		Chart struct {
			Result []struct {
				Meta struct {
					Currency  string
					ShortName string
					Price     float64 `json:"regularMarketPrice"`
					Before    float64 `json:"chartPreviousClose"`
					Time      int64   `json:"regularMarketTime"`
					Offset    int64   `json:"gmtoffset"`
				}
				Timestamp  []int64
				Indicators struct {
					Quote []struct{ Close []*float64 }
				}
			}
		}
	}
	if err = json.Unmarshal(b, &d); err != nil || len(d.Chart.Result) == 0 || d.Chart.Result[0].Meta.Price == 0 {
		return q, errors.New("the answer could not be read")
	}
	r := d.Chart.Result[0]
	q = Quote{Symbol: s, Name: plain(r.Meta.ShortName, 40), Price: r.Meta.Price, Currency: r.Meta.Currency, At: time.Unix(r.Meta.Time, 0), Points: []float64{}}
	for _, k := range Known {
		if k.URL == s {
			q.Name = k.Name
		}
	}
	if q.Name == "" {
		q.Name = s
	}
	before := r.Meta.Before
	if len(r.Indicators.Quote) > 0 {
		date := func(t int64) int64 { return (t + r.Meta.Offset) / 86400 }
		for i, v := range r.Indicators.Quote[0].Close {
			if v == nil || days && (i >= len(r.Timestamp) || date(r.Timestamp[i]) >= date(r.Meta.Time)) {
				continue // the day of the price is added below
			}
			if q.Points = append(q.Points, *v); days {
				before = *v
			}
		}
	}
	if days {
		q.Points = append(q.Points, q.Price)
	}
	if before > 0 {
		q.Change = (q.Price/before - 1) * 100
	}
	return q, nil
}

// FetchPrices reads the latest prices. Those that did not answer are missing.
func FetchPrices(ctx context.Context, symbols []string) []Quote {
	got := make([]Quote, len(symbols))
	var wg sync.WaitGroup
	for i, s := range symbols {
		wg.Go(func() { got[i], _ = fetchPrice(ctx, s) })
	}
	wg.Wait()
	return slices.DeleteFunc(got, func(q Quote) bool { return q.Symbol == "" })
}

// Front picks stories whose pictures are fetched: those most outlets carry, whatever the
// user reads. So a publisher that is asked for a picture learns nothing about interests.
func Front(all []Story, n int, now time.Time) (out []Story) {
	type hot struct {
		Story
		v float64
	}
	var l []hot
	for _, g := range gather(all) {
		s, heat := g.told(now)
		for _, x := range g.stories { // any report's picture will do
			if s.pic == "" {
				s.pic = x.pic
			}
		}
		if s.pic != "" && now.Sub(s.Time) < 36*time.Hour {
			l = append(l, hot{s, heat - now.Sub(s.Time).Hours()/48})
		}
	}
	slices.SortStableFunc(l, func(a, b hot) int {
		if a.v > b.v {
			return -1
		}
		if a.v < b.v {
			return 1
		}
		return strings.Compare(a.URL, b.URL)
	})
	for _, x := range l[:min(n, len(l))] {
		out = append(out, x.Story)
	}
	return
}

// Picture is the address of a story's picture.
func (s Story) Picture() string { return s.pic }

const picWide, picHigh = 720, 405

// Pictures fetches one for each story and returns them by address of the story, drawn anew
// so that nothing but the picture is left.
func Pictures(ctx context.Context, l []Story) map[string]string {
	out, mu := map[string]string{}, sync.Mutex{}
	var wg sync.WaitGroup
	for _, s := range l {
		wg.Go(func() {
			b, err := get(ctx, s.pic, 6<<20)
			if err != nil {
				return
			}
			if p := shrink(b); p != "" {
				mu.Lock()
				out[s.URL] = p
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return out
}

// shrink cuts a picture to the widget's shape and size.
func shrink(b []byte) string {
	c, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || c.Width < 200 || c.Height < 110 || c.Width*c.Height > 40_000_000 {
		return ""
	}
	m, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return ""
	}
	r := m.Bounds()
	w, h := r.Dx(), r.Dx()*picHigh/picWide
	if h > r.Dy() {
		h = r.Dy()
		w = h * picWide / picHigh
	}
	x0, y0 := r.Min.X+(r.Dx()-w)/2, r.Min.Y+(r.Dy()-h)/3 // faces are rather at the top
	W := min(picWide, w)
	H := max(1, h*W/w)
	o := image.NewRGBA(image.Rect(0, 0, W, H))
	for y := range H {
		ya, yb := y0+y*h/H, max(y0+(y+1)*h/H, y0+y*h/H+1)
		for x := range W {
			xa, xb := x0+x*w/W, max(x0+(x+1)*w/W, x0+x*w/W+1)
			var R, G, B, n uint32
			for j := ya; j < yb; j++ {
				for i := xa; i < xb; i++ {
					p, q, s, _ := m.At(i, j).RGBA()
					R, G, B, n = R+p>>8, G+q>>8, B+s>>8, n+1
				}
			}
			o.SetRGBA(x, y, color.RGBA{uint8(R / n), uint8(G / n), uint8(B / n), 255})
		}
	}
	var buf bytes.Buffer
	if jpeg.Encode(&buf, o, &jpeg.Options{Quality: 82}) != nil {
		return ""
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

var firstImage = regexp.MustCompile(`(?i)<img[^>]+src=["']([^"']+)["']`)

// picture finds the one a feed gives with a story.
func (e entry) picture(base *url.URL) string {
	l := []string{}
	for _, m := range append(append(e.Media, e.Group...), e.Thumbs...) {
		if m.Medium == "" && m.Type == "" || m.Medium == "image" || strings.HasPrefix(m.Type, "image/") {
			l = append(l, m.URL)
		}
	}
	for _, x := range e.Files {
		if strings.HasPrefix(x.Type, "image/") {
			l = append(l, x.URL)
		}
	}
	for _, t := range []string{e.Encoded, e.About, e.Body, e.Summary} {
		if m := firstImage.FindStringSubmatch(t); m != nil {
			l = append(l, strings.ReplaceAll(m[1], "&amp;", "&"))
		}
	}
	for _, s := range l {
		if u, err := base.Parse(strings.TrimSpace(s)); err == nil && u.Host != "" && (u.Scheme == "https" && !privacy.Local(u.String()) || u.Scheme == base.Scheme && u.Host == base.Host) {
			return u.String()
		}
	}
	return ""
}
