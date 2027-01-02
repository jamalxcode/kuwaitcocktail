package browser

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Small things that give the user more of a page.

// ---- archived copies

var archiveAPI = "https://archive.org/wayback/available?url="

// archived opens the newest public copy of a page in the Internet Archive. Asking tells
// the archive which page it is, so it only happens when the user presses the button.
func (a *App) archived(win int) {
	a.mu.Lock()
	t := a.get(a.wins[win].active)
	page, id := "", 0
	if t != nil && t.Term == "" {
		if page, id = t.URL, t.ID; page == "" {
			page = t.web
		}
	}
	a.mu.Unlock()
	u, err := url.Parse(page)
	if err != nil || privacy.Site(page) == "" || privacy.Local(page) {
		a.toUI("notice", tip("need globe", "Open a web page first"))
		return
	}
	u.Fragment, u.User = "", nil
	q := u.Query() // marks that tell where a reader came from, or who they are
	for k := range q {
		if strings.HasPrefix(k, "utm_") || slices.Contains([]string{"fbclid", "gclid", "mc_eid", "mc_cid", "igshid"}, k) {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	life, ok := a.life.now(), false
	end := a.working(win, "arch", "arch", id, "Asking the Internet Archive for a copy…")
	defer func() { end(ok) }()
	ask := archiveAPI + url.QueryEscape(u.String())
	led := a.Ledger.Begin(privacy.Entry{Host: "archive.org", Purpose: "Look for an archived copy", Sites: []string{privacy.Site(page)}, Body: "GET " + ask})
	var r struct {
		Snaps struct {
			Closest struct {
				Available bool   `json:"available"`
				URL       string `json:"url"`
			} `json:"closest"`
		} `json:"archived_snapshots"`
	}
	err = getJSON(ask, &r)
	a.Ledger.Finish(led, map[bool]string{true: "ok", false: fmt.Sprint(err)}[err == nil], 0, 0)
	if life.Err() != nil { // erased meanwhile
		return
	}
	s, err2 := url.Parse(r.Snaps.Closest.URL)
	switch {
	case err != nil:
		a.toUI("notice", tip("bad arch", "The Internet Archive did not answer. Try again later"))
	case !r.Snaps.Closest.Available || err2 != nil || s.Hostname() != "web.archive.org":
		a.toUI("notice", tip("need arch", "The Internet Archive has no copy of this page"))
	default:
		ok, s.Scheme = true, "https"
		a.mu.Lock()
		a.open(s.String(), true, id)
		a.mu.Unlock()
	}
}

var extraClient = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) > 3 || r.URL.Hostname() != via[0].URL.Hostname() {
		return errors.New("unexpected redirect refused")
	}
	return nil
}}

func getJSON(u string, out any) error {
	r, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return err
	}
	r.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)")
	p, err := extraClient.Do(r)
	if err != nil {
		return err
	}
	defer p.Body.Close()
	if p.StatusCode == 404 { // nothing known
		return nil
	}
	if p.StatusCode != 200 {
		return errors.New("answered " + p.Status)
	}
	return json.NewDecoder(io.LimitReader(p.Body, 4<<20)).Decode(out)
}

// ---- sponsors in videos

var sponsorAPI = "https://sponsor.ajay.app/api/skipSegments/"

var skipKinds = []string{"sponsor", "selfpromo", "interaction", "intro"}

var videoID = regexp.MustCompile(`^[\w-]{11}$`)

func videoOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || privacy.Site(raw) != "youtube.com" {
		return ""
	}
	id := u.Query().Get("v")
	if u.Path != "/watch" {
		if d, v := path.Split(u.Path); d == "/shorts/" || d == "/embed/" || d == "/live/" {
			id = v
		}
	}
	if !videoID.MatchString(id) {
		return ""
	}
	return id
}

// sponsors tells a YouTube page which parts of its video to jump over. Only the first four
// letters of a hash of the video's name are sent, which hundreds of videos share.
func (a *App) sponsors(id int, video string) {
	sum := sha256.Sum256([]byte(video))
	kinds, _ := json.Marshal(skipKinds)
	ask := sponsorAPI + hex.EncodeToString(sum[:])[:4] + "?categories=" + url.QueryEscape(string(kinds))
	led := a.Ledger.Begin(privacy.Entry{Host: "sponsor.ajay.app", Purpose: "Find sponsors in a video", Body: "GET " + ask + "\n(part of a hash that many videos share; not which one)"})
	var r []struct {
		VideoID  string `json:"videoID"`
		Segments []struct {
			Segment  [2]float64 `json:"segment"`
			Category string     `json:"category"`
			Action   string     `json:"actionType"`
		} `json:"segments"`
	}
	err := getJSON(ask, &r)
	a.Ledger.Finish(led, map[bool]string{true: "ok", false: fmt.Sprint(err)}[err == nil], 0, 0)
	parts := [][2]float64{}
	for _, v := range r {
		if v.VideoID != video {
			continue
		}
		for _, s := range v.Segments {
			if (s.Action == "" || s.Action == "skip") && s.Segment[0] >= 0 && s.Segment[1] > s.Segment[0] && len(parts) < 100 {
				parts = append(parts, s.Segment)
			}
		}
	}
	if len(parts) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	a.Host.Call(ctx, id, 0, "skip", map[string]any{"video": video, "parts": parts})
}

// settled is called when a page has loaded, or moved on without loading. Call with mu held.
func (a *App) settled(t *tab) {
	if slices.Contains(a.behind, t) {
		return
	}
	s := a.Store.Get()
	if v := videoOf(t.web); s.SkipSponsors && v != t.video {
		if t.video = v; v != "" {
			go a.sponsors(t.ID, v)
		}
	}
}

// loosen applies what the user wants of every page as soon as it appears. Call with mu held.
func (a *App) loosen(t *tab) {
	s := a.Store.Get()
	free, pre := s.FreeCopy || a.freed[privacy.Site(t.web)], s.Preload && !t.Once && !slices.Contains(a.behind, t)
	if !free && !pre {
		return
	}
	id := t.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		a.Host.Call(ctx, id, 0, "loosen", map[string]any{"free": free, "preload": pre})
	}()
}

// ---- full-size pictures

type picture struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	W     int    `json:"w"`
	H     int    `json:"h"`
	Host  string `json:"host"`

	try   []string // addresses, the largest first
	page  string
	agent string
	box   int
}

var (
	wpSize    = regexp.MustCompile(`-\d{2,4}x\d{2,4}(\.\w{3,4})$`)
	shopSize  = regexp.MustCompile(`_(?:\d{2,4}x\d{0,4}|x\d{2,4}|pico|icon|thumb|small|compact|medium|large|grande)(?:_crop_\w+)?(?:@\dx)?(\.\w{3,4})$`)
	amazon    = regexp.MustCompile(`\._[^/]*_(\.\w{3,4})$`)
	cloudSize = regexp.MustCompile(`/upload/(?:[a-z]{1,2}_[^/]+/)+`)
)

// larger lists where the original of a picture is likely to be.
func larger(raw string) (out []string) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return
	}
	add := func(x url.URL) {
		if s := x.String(); s != raw && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	h, x := u.Hostname(), *u
	x.RawPath = ""
	switch {
	case strings.Contains(h, "media-amazon.") || strings.Contains(h, "images-amazon."):
		x.Path = amazon.ReplaceAllString(x.Path, "$1")
	case h == "cdn.shopify.com" || strings.Contains(u.Path, "/cdn/shop/"):
		x.Path = shopSize.ReplaceAllString(x.Path, "$1")
	case strings.Contains(u.Path, "/upload/") && strings.Contains(h, "cloudinary"):
		x.Path = cloudSize.ReplaceAllString(x.Path, "/upload/")
	case h == "pbs.twimg.com":
		q := x.Query()
		q.Set("name", "orig")
		x.RawQuery = q.Encode()
	case strings.Contains(u.Path, "/wp-content/"):
		x.Path = wpSize.ReplaceAllString(x.Path, "$1")
	}
	add(x)
	q, had := x.Query(), false
	for _, k := range []string{"w", "h", "width", "height", "wid", "hei", "size", "resize", "fit", "quality", "q", "imwidth", "crop", "dpr"} {
		if had = had || q.Has(k); q.Has(k) {
			q.Del(k)
		}
	}
	if had {
		x.RawQuery = q.Encode()
		add(x)
	}
	return
}

// findPictures lists the largest pictures of a page.
func (a *App) findPictures(ctx context.Context, t tab) []picture {
	var p struct {
		URL, Agent, Title string
		List              []struct {
			Title string
			W, H  int
			Src   []string
		}
	}
	if (control{a}).Call(ctx, t.ID, 0, "pictures", map[string]any{}, &p) != nil {
		return nil
	}
	l := []picture{}
	for i, x := range p.List {
		k := picture{ID: i, Title: x.Title, W: x.W, H: x.H, page: p.URL, agent: p.Agent, box: t.container}
		if k.Title == "" {
			k.Title = p.Title
		}
		for _, s := range x.Src {
			k.try = append(k.try, larger(s)...)
		}
		for _, s := range x.Src {
			if !slices.Contains(k.try, s) {
				k.try = append(k.try, s)
			}
		}
		if len(k.try) == 0 {
			continue
		}
		k.try = k.try[:min(len(k.try), 8)]
		k.Host = privacy.Site(k.try[0])
		l = append(l, k)
	}
	return l
}

// savePicture gets the largest version that is really there, and asks where to put it.
func (a *App) savePicture(win, id int) {
	a.mu.Lock()
	w := a.wins[win]
	if w == nil {
		a.mu.Unlock()
		return
	}
	i := slices.IndexFunc(w.pictures, func(p picture) bool { return p.ID == id })
	if i < 0 {
		a.mu.Unlock()
		return
	}
	p := w.pictures[i]
	a.mu.Unlock()
	end := a.working(win, "picture", "film", 0, "Looking for the full-size picture…")
	defer end(true)
	life := a.life.now()
	ctx, cancel := context.WithTimeout(life, time.Minute)
	defer cancel()
	led := a.Ledger.Begin(privacy.Entry{Host: p.Host, Purpose: "Save a picture from a page", Body: "GET " + clipText(strings.Join(p.try, "\nGET ")) + "\n(as the page itself does, with the cookies of this site)"})
	var best []byte
	kind := ""
	for n, u := range p.try {
		r, _, k, err := a.request(ctx, found{page: p.page, agent: p.agent, box: p.box}, u, 0, 0)
		if err != nil {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(r, 80<<20))
		r.Close()
		if d := http.DetectContentType(b); err == nil && (strings.HasPrefix(k, "image/") || strings.HasPrefix(d, "image/")) && len(b) > len(best) {
			if best, kind = b, k; !strings.HasPrefix(k, "image/") {
				kind = d
			}
		}
		if best != nil && n >= 2 { // the likeliest come first
			break
		}
	}
	if best == nil {
		a.Ledger.Finish(led, "no picture", 0, 0)
		if life.Err() != nil {
			return
		}
		a.toUI("notice", tip("bad", "The site did not give out this picture"))
		return
	}
	a.Ledger.Finish(led, "ok", 0, 0)
	ext := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/gif": ".gif", "image/avif": ".avif", "image/svg+xml": ".svg", "image/heic": ".heic"}[kind]
	if ext == "" {
		ext = ".jpg"
	}
	end(true) // the rest is up to the user
	a.Host.Save(fileName(p.Title, ext), best)
}

// extraCommand handles these. It must not hold mu.
func (a *App) extraCommand(win int, cmd string, id int) bool {
	switch cmd {
	case "archive":
		go a.archived(win)
	case "pictureSave":
		go a.savePicture(win, id)
	case "freeCopy": // on this site, until the browser is closed
		a.mu.Lock()
		t := a.get(a.wins[win].active)
		site := ""
		if t != nil {
			if site = privacy.Site(t.web); site != "" {
				a.freed[site], t.Locked = true, false
				a.push()
				a.loosen(t)
			}
		}
		a.mu.Unlock()
		if site == "" {
			a.toUI("notice", tip("need globe", "Open a web page first"))
		} else {
			a.toUI("notice", tip("good copy", "You can now select, copy and right-click on "+site))
		}
	default:
		return false
	}
	return true
}
