package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/media"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// found is a video or sound found on a page.
type found struct {
	ID    int     `json:"id"`
	Title string  `json:"title"`
	Sound bool    `json:"sound"`
	Kind  string  `json:"kind"` // file, stream, played (kept while it plays), locked or live
	Secs  float64 `json:"secs"`
	High  int     `json:"high"`
	Host  string  `json:"host"`

	src, page, agent string
	lists            []string // streams it may be, oldest first
	sure             bool     // they are this video's own
	at               float64  // how far the user had watched
	own              bool     // its tab was opened only to save it
	once             bool     // from a private tab
	tab, box, frame  int
}

// saver holds what is being saved from pages. Guarded by App.mu.
type saver struct {
	nextDL  int
	jobs    map[int]*job
	playing *capture
	rec     *recording
	torrent *offer
}

// capture keeps what a page feeds its player.
type capture struct {
	found
	sound bool
	id    int // in the download list
	path  string
	dir   string
	files map[int64]*fed
	got   int64
	drm   bool
	src   string  // of the player that shows it
	all   float64 // how long that says it is
	part  float64 // how much of it is there
	told  time.Time
}

type fed struct {
	f    *os.File
	kind string
	src  string // of the player it was for
	n    int64
}

const mostFed = 12 << 30

var playlistURL = regexp.MustCompile(`(?i)\.m3u8([?#]|$)`)

// findMedia lists what the page in use plays.
func (a *App) findMedia(win int) {
	a.mu.Lock()
	t := *a.get(a.active)
	a.mu.Unlock()
	var l []found
	pics := []picture{}
	if t.container != 0 && t.Err == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		c := control{a}
		for i, f := range append([]int{0}, c.Frames(ctx, t.ID)...) {
			if i > 0 && f == 0 {
				continue
			}
			var p struct {
				URL, Title, Agent string
				Lists             []string
				Players           []struct {
					Src, Title                string
					Sound, Live, Locked, Link bool
					Secs                      float64
					Size, High                int
					Lists                     []string
					Sure                      bool
				}
			}
			if c.Call(ctx, t.ID, f, "players", map[string]any{}, &p) != nil {
				continue
			}
			for _, x := range p.Players {
				k := found{Title: x.Title, Sound: x.Sound, Secs: x.Secs, High: x.High, src: x.Src, page: p.URL, agent: p.Agent, tab: t.ID, box: t.container, frame: f, lists: x.Lists, sure: x.Sure, once: t.Once}
				if k.Title == "" {
					k.Title = t.Title
				}
				k.sort(x.Locked, x.Live)
				if x.Link || x.Secs > 0 || x.Size > 0 || k.Kind != "played" {
					l = append(l, k)
				}
			}
			if len(p.Players) == 0 && len(p.Lists) > 0 {
				l = append(l, found{Title: t.Title, Kind: "stream", src: p.Lists[0], Host: privacy.Site(p.Lists[0]), page: p.URL, agent: p.Agent, tab: t.ID, box: t.container, frame: f})
			}
		}
		pics = append(pics, a.findPictures(ctx, t)...)
		cancel()
	}
	for i := range l {
		l[i].ID = i
	}
	a.mu.Lock()
	if w := a.wins[win]; w != nil {
		w.clips, w.pictures = l, pics
	}
	busy := a.playing != nil
	a.mu.Unlock()
	if l == nil {
		l = []found{}
	}
	a.toWin(win, "media", map[string]any{"list": l, "busy": busy, "pictures": pics})
}

// sort tells how a video can be saved, and from where.
func (k *found) sort(locked, live bool) {
	switch {
	case locked:
		k.Kind = "locked"
	case playlistURL.MatchString(k.src):
		k.Kind = "stream"
	case strings.HasPrefix(k.src, "http"):
		k.Kind = "file"
	case live:
		k.Kind = "live"
	case strings.HasPrefix(k.src, "data:"):
		k.Kind = "file"
	case len(k.lists) > 0: // which of them is settled when it is saved
		k.Kind, k.src = "stream", k.lists[0]
	default:
		k.Kind = "played"
	}
	k.Host = privacy.Site(k.page)
	if u, err := url.Parse(k.src); err == nil && u.Host != "" {
		k.Host = u.Hostname()
	}
}

// saveClip saves the video the user right-clicked.
func (a *App) saveClip(tab int, data string) {
	var d struct {
		Ref   string
		Frame int
		Sound bool
		Own   bool // the tab was opened for it
		Words bool // read the words in this picture instead
	}
	a.mu.Lock()
	t := a.get(tab)
	if json.Unmarshal([]byte(data), &d) != nil || t == nil {
		a.mu.Unlock()
		return
	}
	win, box, once := a.winOf(t).id, t.container, t.Once
	a.mu.Unlock()
	if d.Words {
		a.copyPicture(tab, d.Frame, d.Ref)
		return
	}
	end := a.working(win, "clip", "film", tab, "Finding this video…")
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	var p struct {
		URL, Title, Agent, Link string
		At                      float64
		Player                  struct {
			Src                       string
			Sound, Live, Locked, Sure bool
			Secs                      float64
			High                      int
			Lists                     []string
		}
	}
	if err := (control{a}).Call(ctx, tab, d.Frame, "clip", map[string]any{"ref": d.Ref}, &p); err != nil {
		end(false)
		a.toWin(win, "notice", tip("need film", "This video can’t be read yet. Start playing it, then right-click it again"))
		return
	}
	if p.Link != "" {
		if d.Own {
			end(false)
			return
		}
		ref := ""
		id := control{a}.Open(p.Link, false)
		(control{a}).Settle(ctx, id)
		if (control{a}).Call(ctx, id, 0, "main", map[string]any{}, &ref); ref == "" {
			end(false)
			a.toWin(win, "notice", tip("need film", "The video has not started on its page. Start playing it, then right-click it"))
			return
		}
		end(true)
		b, _ := json.Marshal(map[string]any{"ref": ref, "sound": d.Sound, "own": true})
		a.saveClip(id, string(b))
		return
	}
	x := p.Player
	c := found{Title: p.Title, Secs: x.Secs, High: x.High, src: x.Src, page: p.URL, agent: p.Agent, tab: tab, box: box, frame: d.Frame, lists: x.Lists, sure: x.Sure, at: p.At, own: d.Own, once: once}
	c.sort(x.Locked, x.Live)
	c = a.pinned(ctx, c)
	end(true)
	switch c.Kind {
	case "locked":
		a.toWin(win, "notice", tip("bad film", "The site protects this video. It can’t be saved"))
	case "live":
		a.toWin(win, "notice", tip("need film", "This is live, so it can’t be saved. You can record it instead").with("Record…", map[string]any{"cmd": "media"}))
	default:
		a.saveFound(c, d.Sound)
	}
}

var (
	codeIn  = regexp.MustCompile(`[A-Za-z0-9_-]{10,}`)
	digitIn = regexp.MustCompile(`\d`)
)

// streamsIn keeps the first address of every stream: a player asks for its main playlist
// before those of each quality, which share a number or code with it.
func streamsIn(lists []string) (out []string) {
	of := map[string]bool{}
	for _, l := range lists {
		known, codes := false, []string{}
		for _, c := range codeIn.FindAllString(l, -1) {
			if !strings.HasPrefix(c, "eyJ") && len(digitIn.FindAllString(c, 4)) == 4 {
				codes = append(codes, c)
				known = known || of[c]
			}
		}
		for _, c := range codes {
			of[c] = true
		}
		if !known {
			out = append(out, l)
		}
	}
	return
}

// pinned finds which stream a player shows when its page loaded several: the one that is
// as long as the video.
func (a *App) pinned(ctx context.Context, c found) found {
	if c.Kind != "stream" || len(c.lists) == 0 {
		return c
	}
	l := streamsIn(c.lists)
	use := func(u string) found {
		c.src, c.lists = u, nil
		if p, err := url.Parse(u); err == nil {
			c.Host = p.Hostname()
		}
		return c
	}
	if len(l) == 1 {
		return use(l[0])
	}
	l = l[max(0, len(l)-24):]
	secs, get := make([]float64, len(l)), a.getter(c)
	var wg sync.WaitGroup
	for i, u := range l {
		wg.Go(func() { secs[i], _ = media.Length(ctx, get, u) })
	}
	wg.Wait()
	best := 1.5 // seconds apart at most
	for _, s := range secs {
		if s > 0 && c.Secs > 0 {
			best = min(best, math.Abs(s-c.Secs))
		}
	}
	for i, s := range secs {
		if s > 0 && c.Secs > 0 && best < 1.5 && math.Abs(s-c.Secs) <= best+.05 {
			return use(l[i])
		}
	}
	if c.sure {
		return use(l[0])
	}
	c.Kind, c.src, c.lists = "played", "", nil
	c.Host = privacy.Site(c.page)
	return c
}

var unsafeName = regexp.MustCompile(`[/:\\\x00-\x1f\x{202a}-\x{202e}\x{2066}-\x{2069}]+`)

func fileName(title, ext string) string {
	s := strings.Trim(strings.Join(strings.Fields(unsafeName.ReplaceAllString(title, " ")), " "), ".")
	if r := []rune(s); len(r) > 100 {
		s = strings.TrimSpace(string(r[:100]))
	}
	if s == "" {
		s = "Saved"
	}
	return s + ext
}

func extOf(src string) string {
	if u, err := url.Parse(src); err == nil {
		switch e := strings.ToLower(path.Ext(u.Path)); e {
		case ".mp4", ".m4v", ".mov", ".webm", ".mp3", ".m4a", ".aac", ".wav", ".flac", ".ogg", ".oga", ".opus":
			return e
		}
	}
	return ""
}

// saveMedia asks where, then saves one of the clips found, as it is or only its sound.
func (a *App) saveMedia(win, id int, sound bool) {
	a.mu.Lock()
	w := a.wins[win]
	if w == nil || id < 0 || id >= len(w.clips) {
		a.mu.Unlock()
		return
	}
	c := w.clips[id]
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	c = a.pinned(ctx, c)
	cancel()
	a.saveFound(c, sound)
}

func (a *App) saveFound(c found, sound bool) {
	ext := ".mp4"
	if sound {
		ext = ".m4a"
	}
	said := "" // where the site says the file is, which saves playing it
	if c.Kind == "played" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		(control{a}).Call(ctx, c.tab, c.frame, "given", map[string]any{"src": c.src, "secs": c.Secs}, &said)
		cancel()
		if strings.HasPrefix(said, "http") {
			c.Kind, c.src = "file", said
		}
	}
	convert := c.Kind != "file" || sound && !c.Sound
	if !convert {
		if e := extOf(c.src); e != "" {
			ext = e
		} else if c.Sound {
			ext = ".mp3"
		}
	}
	msg := "Save from " + c.Host
	if c.Kind == "played" {
		msg += ". Its page starts over and runs through without sound. Keep it open until it is done."
	}
	to, err := a.Host.SavePath(context.Background(), fileName(c.Title, ext), msg)
	if err != nil || to == "" {
		return
	}
	a.queue(c, to, c.Kind == "played", func(ctx context.Context, n int) {
		if c.Kind == "played" {
			a.startCapture(c, sound, n, to)
			return
		}
		dir, err := os.MkdirTemp("", "kc-media-")
		if err == nil {
			defer os.RemoveAll(dir)
			err = a.fetchMedia(ctx, c, sound, convert, n, dir, to)
		}
		if err != nil && said != "" && ctx.Err() == nil { // then as it plays, when that can begin
			c.Kind, c.src, c.Host = "played", "", privacy.Site(c.page)
			a.mu.Lock()
			if j := a.jobs[n]; j != nil {
				j.reset()
				j.film = true
				a.markLoad(n, "waiting")
				a.next()
			}
			a.mu.Unlock()
			return
		}
		a.saved(n, c, to, err, ctx.Err() != nil)
	})
}

// saved tells how it ended.
func (a *App) saved(n int, c found, to string, err error, stopped bool) {
	size := int64(0)
	if err == nil && !stopped {
		a.Host.Mark(to)
		if st, err := os.Stat(to); err == nil {
			size = st.Size()
		}
	}
	a.ended(n, c, to, err, stopped, size)
}

func (a *App) ended(n int, c found, to string, err error, stopped bool, size int64) {
	state, msg := "done", ""
	if stopped {
		state = "stopped"
	} else if err != nil {
		state, msg = "failed", err.Error()
	}
	a.mu.Lock()
	a.over(n)
	a.mu.Unlock()
	a.progress(n, c, to, state, size, size, msg)
}

func (a *App) progress(n int, c found, to, state string, got, size int64, msg string) {
	b, _ := json.Marshal(map[string]any{"id": n, "name": filepath.Base(to), "from": c.Host, "state": state, "got": got, "size": size, "error": msg})
	a.loading(string(b))
}

func (a *App) fetchMedia(ctx context.Context, c found, sound, convert bool, n int, dir, to string) error {
	led := a.Ledger.Begin(privacy.Entry{Host: c.Host, Purpose: "Save from a page", Body: "GET " + clipText(c.src) + "\n(as the page itself does, with the cookies of this site)"})
	err := a.fetchInto(ctx, c, sound, convert, n, dir, to)
	a.Ledger.Finish(led, map[bool]string{true: "ok", false: fmt.Sprint(err)}[err == nil], 0, 0)
	return err
}

func clipText(s string) string {
	if len(s) > 500 {
		return s[:500] + "…"
	}
	return s
}

func (a *App) fetchInto(ctx context.Context, c found, sound, convert bool, n int, dir, to string) error {
	last := time.Time{}
	tell := func(got, size int64) {
		if time.Since(last) > 250*time.Millisecond {
			last = time.Now()
			a.progress(n, c, to, "going", got, size, "")
		}
	}
	a.progress(n, c, to, "going", 0, 0, "")
	get := func(ctx context.Context, u string, from, size int64) (io.ReadCloser, error) {
		if _, err := a.myTurn(ctx, n); err != nil { // a pause lets the parts on their way arrive
			return nil, err
		}
		return a.getter(c)(ctx, u, from, size)
	}
	stream := func(src string) error {
		p, err := media.HLS(ctx, get, src, dir, sound, func(got int64, done float64) { tell(got, int64(float64(got)/max(done, .001))) })
		if err != nil {
			return err
		}
		return a.finish(ctx, p, sound, dir, to)
	}
	if c.Kind == "stream" {
		return stream(c.src)
	}
	tmp := filepath.Join(dir, "file"+extOf(c.src))
	if head, data, ok := strings.Cut(c.src, ","); ok && strings.HasPrefix(head, "data:") {
		b := []byte(data)
		if strings.HasSuffix(head, ";base64") {
			b, _ = base64.StdEncoding.DecodeString(data)
		}
		if err := os.WriteFile(tmp, b, 0o600); err != nil {
			return err
		}
	} else {
		kind, err := a.fetchFile(ctx, c, n, tmp, tell)
		if err != nil {
			return err
		}
		if strings.Contains(kind, "mpegurl") {
			return stream(c.src)
		}
		if strings.HasPrefix(kind, "text/") || strings.Contains(kind, "json") || strings.Contains(kind, "dash+xml") {
			return errors.New("The site sent a page instead of the file")
		}
		if filepath.Ext(tmp) == "" {
			was := tmp
			tmp += ".mp4"
			if c.Sound {
				tmp = was + map[bool]string{true: ".m4a", false: ".mp3"}[strings.Contains(kind, "mp4")]
			}
			if err := os.Rename(was, tmp); err != nil {
				return err
			}
		}
	}
	if convert {
		return a.finish(ctx, []media.Piece{{Path: tmp, At: -1}}, sound, dir, to)
	}
	return move(tmp, to)
}

// fetchFile gets one file. After a pause, or when the connection was lost, it goes on where
// it was, if the site lets it and the file is still the same.
func (a *App) fetchFile(ctx context.Context, c found, n int, to string, tell func(got, size int64)) (string, error) {
	f, err := os.Create(to)
	if err != nil {
		return "", err
	}
	defer f.Close()
	have, whole, tries := int64(0), int64(0), 0
	for {
		leg, err := a.myTurn(ctx, n)
		if err != nil {
			return "", err
		}
		r, size, kind, err := a.request(leg, c, c.src, have, -1)
		if err == nil && (strings.Contains(kind, "mpegurl") || strings.HasPrefix(kind, "text/")) {
			r.Close()
			return kind, nil
		}
		if err == nil && have > 0 && size != whole { // another file by now
			r.Close()
			have = 0
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				return "", err
			}
			if err := f.Truncate(0); err != nil {
				return "", err
			}
			continue
		}
		was := have
		if err == nil {
			whole = size
			var m int64
			m, err = io.Copy(f, &meter{r: r, tell: func(n int64) { tell(was+n, size) }})
			r.Close()
			have += m
			if err == nil && (whole == 0 || have >= whole) {
				return kind, nil
			}
		} else if leg.Err() == nil && have == 0 {
			return "", err
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if leg.Err() != nil { // paused
			continue
		}
		if have > was {
			tries = 0
		}
		if tries++; tries > 4 {
			return "", errors.New("The connection was lost")
		}
		select {
		case <-time.After(time.Duration(tries) * time.Second):
		case <-leg.Done():
		}
	}
}

type meter struct {
	r    io.Reader
	n    int64
	tell func(int64)
}

func (m *meter) Read(b []byte) (int, error) {
	n, err := m.r.Read(b)
	m.n += int64(n)
	m.tell(m.n)
	return n, err
}

func (a *App) finish(ctx context.Context, p []media.Piece, sound bool, dir, to string) error {
	tmp := filepath.Join(dir, "out"+map[bool]string{true: ".m4a", false: ".mp4"}[sound])
	if err := a.Host.Convert(ctx, p, tmp, sound); err != nil {
		return err
	}
	return move(tmp, to)
}

// move also works across disks, and replaces what was there only when all is well.
func move(from, to string) error {
	if os.Rename(from, to) == nil {
		return os.Chmod(to, 0o644)
	}
	return carryOver(from, to)
}

func carryOver(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Dir(to), ".kc-*.part") // a name nobody has
	if err != nil {
		return err
	}
	part := out.Name()
	out.Chmod(0o644) // some disks know no such thing
	_, err = io.Copy(out, in)
	if e := out.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(part, to)
	}
	if err != nil {
		os.Remove(part)
	}
	return err
}

func (a *App) getter(c found) media.Get {
	return func(ctx context.Context, u string, from, n int64) (io.ReadCloser, error) {
		r, _, _, err := a.request(ctx, c, u, from, n)
		return r, err
	}
}

// request fetches as the page would: same cookies, same referrer, and no way from a
// website into the home network. n is how many bytes, 0 for all, or -1 for all from there on.
// The size returned is that of the whole file, if all is asked for.
func (a *App) request(ctx context.Context, c found, raw string, from, n int64) (io.ReadCloser, int64, string, error) {
	home := privacy.Local(c.page)
	jar, _ := a.Host.Cookies(ctx, c.box)
	dress := func(r *http.Request) error {
		u := r.URL
		if u.Scheme != "https" && u.Scheme != "http" || !home && privacy.Local(u.String()) {
			return errors.New("The page points to a place it may not reach")
		}
		if v := (control{a}).Danger(u.String()); v != "" {
			return errors.New(v)
		}
		r.Header.Del("Cookie")
		if site := privacy.Site(u.String()); site == privacy.Site(c.page) {
			for _, k := range jar {
				h, d := u.Hostname(), strings.TrimPrefix(k.Domain, ".")
				if (h == d || strings.HasPrefix(k.Domain, ".") && strings.HasSuffix(h, "."+d)) && strings.HasPrefix(u.Path+"/", k.Path) && (!k.Secure || u.Scheme == "https") {
					r.AddCookie(&http.Cookie{Name: k.Name, Value: k.Value})
				}
			}
		}
		r.Header.Set("User-Agent", c.agent)
		if p, err := url.Parse(c.page); err == nil && p.Host != "" {
			r.Header.Set("Referer", p.Scheme+"://"+p.Host+"/")
			if p.Host != u.Host {
				r.Header.Set("Origin", p.Scheme+"://"+p.Host)
			}
		}
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if err != nil {
		return nil, 0, "", err
	}
	if err := dress(req); err != nil {
		return nil, 0, "", err
	}
	if n > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, from+n-1))
	} else if n < 0 && from > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
	}
	client := mediaClient
	if home {
		client = homeClient
	}
	cl := http.Client{Transport: client, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 10 {
			return errors.New("Too many redirects")
		}
		return dress(r)
	}}
	r, err := cl.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, 0, "", err
	}
	if r.StatusCode != 200 && r.StatusCode != 206 {
		r.Body.Close()
		return nil, 0, "", fmt.Errorf("The site refused: %s", r.Status)
	}
	body := io.ReadCloser(r.Body)
	if n > 0 && r.StatusCode == 200 { // it ignored the range
		io.CopyN(io.Discard, body, from)
		body = struct {
			io.Reader
			io.Closer
		}{io.LimitReader(r.Body, n), r.Body}
	}
	size := max(0, r.ContentLength)
	if n < 0 && from > 0 {
		if r.StatusCode == 200 {
			if _, err := io.CopyN(io.Discard, body, from); err != nil {
				body.Close()
				return nil, 0, "", errors.New("The connection was lost")
			}
		} else if size > 0 {
			size += from
		}
	}
	kind, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return body, size, kind, nil
}

func transport(home bool) *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	d := &net.Dialer{Timeout: 20 * time.Second}
	if !home { // a public name may still point to a device at home
		d.Control = func(_, addr string, _ syscall.RawConn) error {
			h, _, _ := net.SplitHostPort(addr)
			if ip := net.ParseIP(h); ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()) {
				return errors.New("The page points to a place it may not reach")
			}
			return nil
		}
	}
	t.DialContext, t.ResponseHeaderTimeout = d.DialContext, 40*time.Second
	return t
}

var mediaClient, homeClient = transport(false), transport(true)

// ---- saving while it plays

func (a *App) startCapture(c found, sound bool, n int, to string) {
	a.mu.Lock()
	t := a.get(c.tab)
	away := t == nil || t.asleep || strings.SplitN(t.web, "#", 2)[0] != strings.SplitN(c.page, "#", 2)[0] && c.frame == 0
	secret := t == nil && c.once || t != nil && t.Once
	a.mu.Unlock()
	if away && !secret && c.page != "" { // it had to wait, and the user went on
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		c.tab, c.frame, c.own, c.at = control{a}.Open(c.page, false), 0, true, 0
		(control{a}).Settle(ctx, c.tab)
		cancel()
	}
	dir, err := os.MkdirTemp("", "kc-media-")
	a.mu.Lock()
	if a.playing != nil || err != nil || a.get(c.tab) == nil {
		a.mu.Unlock()
		os.RemoveAll(dir)
		a.saved(n, c, to, errors.New("Its page is closed. Open it and save the video again"), false)
		return
	}
	a.playing = &capture{found: c, sound: sound, id: n, path: to, dir: dir, files: map[int64]*fed{}}
	a.mu.Unlock()
	a.progress(n, c, to, "going", 0, 0, "")
	a.toUI("capture", map[string]any{"got": 0})
	a.Host.Capture(c.tab, true)
	go a.hasten(c, n)
}

// hasten has the player load everything, then puts it together. If the player does not go
// along, the user still can let it run and press Save now.
func (a *App) hasten(c found, n int) {
	last, moved := 0.0, time.Now()
	time.Sleep(1500 * time.Millisecond) // the old page goes
	for time.Since(moved) < 2*time.Minute {
		time.Sleep(400 * time.Millisecond)
		a.mu.Lock()
		p := a.playing
		mine := p != nil && p.id == n
		a.mu.Unlock()
		if !mine {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		var s struct {
			End, All float64
			Done     bool
			Src      string
		}
		err := (control{a}).Call(ctx, c.tab, max(0, c.frame), "hasten", map[string]any{"secs": c.Secs}, &s)
		cancel()
		if err != nil {
			continue
		}
		if s.End > last {
			last, moved = s.End, time.Now()
		}
		if s.All > 0 {
			a.mu.Lock()
			p.part, p.src, p.all = min(1, s.End/s.All), s.Src, s.All
			a.mu.Unlock()
		}
		if s.Done {
			time.Sleep(700 * time.Millisecond) // the last parts are on their way
			a.finishCapture(true, true)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			(control{a}).Call(ctx, c.tab, max(0, c.frame), "rest", map[string]any{"at": c.at}, nil)
			cancel()
			if c.own {
				(control{a}).Close(c.tab)
			}
			return
		}
	}
}

// played keeps a part. Call with mu held.
func (a *App) played(tab int, data string) {
	c := a.playing
	if c == nil || c.tab != tab {
		return
	}
	var p struct {
		ID   int64
		Type string
		Src  string
		Data []byte
		End  int
		DRM  int
	}
	if json.Unmarshal([]byte(data), &p) != nil {
		return
	}
	switch {
	case p.DRM > 0:
		c.drm = true
		go a.endCapture(true)
	case p.End > 0:
		go a.toUI("capture", map[string]any{"got": c.got, "all": true})
	case p.Type != "":
		if len(c.files) < 64 {
			c.files[p.ID] = &fed{kind: p.Type, src: p.Src}
		}
	case len(p.Data) > 0 && c.files[p.ID] != nil && c.got < mostFed:
		f := c.files[p.ID]
		if f.f == nil {
			f.f, _ = os.Create(filepath.Join(c.dir, fmt.Sprint("fed", len(c.dir)+int(c.got))))
		}
		if f.f != nil {
			f.f.Write(p.Data)
		}
		f.n += int64(len(p.Data))
		c.got += int64(len(p.Data))
		if time.Since(c.told) > 500*time.Millisecond {
			c.told = time.Now()
			size := int64(0)
			if c.part > .01 {
				size = int64(float64(c.got) / c.part)
			}
			go a.toUI("capture", map[string]any{"got": c.got, "part": c.part})
			go a.progress(c.id, c.found, c.path, "going", c.got, size, "")
		}
	}
}

// endCapture puts together what was played, or throws it away.
func (a *App) endCapture(keep bool) { a.finishCapture(keep, false) }

// finishCapture is told whether all of it should be there.
func (a *App) finishCapture(keep, whole bool) {
	a.mu.Lock()
	c := a.playing
	a.playing = nil
	a.mu.Unlock()
	if c == nil {
		return
	}
	defer os.RemoveAll(c.dir)
	a.Host.Capture(c.tab, false)
	a.toUI("capture", nil)
	known := false // advertisements and the next videos have players of their own
	for _, f := range c.files {
		known = known || f.f != nil && f.src != "" && f.src == c.src
	}
	var video, sound *fed // the longest is the one
	for _, f := range c.files {
		if f.f == nil {
			continue
		}
		f.f.Close()
		if known && f.src != c.src {
			continue
		}
		at := &video
		if onlySound(f.kind) {
			at = &sound
		}
		if *at == nil || f.n > (*at).n {
			*at = f
		}
	}
	err := media.ErrProtected
	if keep && !c.drm {
		err = a.assemble(c, video, sound, whole)
	}
	a.saved(c.id, c.found, c.path, err, !keep)
}

var pictureCodec = regexp.MustCompile(`(?i)avc|hvc|hev|dvh|vp0?[89]|av01|mp4v`)

// onlySound reads what a page says of a part. Some call the sound of a video video/mp4 too.
func onlySound(kind string) bool {
	return strings.HasPrefix(kind, "audio/") || strings.Contains(kind, "codecs") && !pictureCodec.MatchString(kind)
}

func (a *App) assemble(c *capture, video, sound *fed, whole bool) error {
	var all []media.Piece
	use := []*fed{video, sound}
	if c.sound && sound != nil {
		use = []*fed{sound}
	}
	for i, f := range use {
		if f == nil {
			continue
		}
		if strings.Contains(f.kind, "mpeg") || strings.Contains(f.kind, "aac") {
			name := f.f.Name() + map[bool]string{true: ".mp3", false: ".aac"}[strings.Contains(f.kind, "mpeg")]
			os.Rename(f.f.Name(), name)
			all = append(all, media.Piece{Path: name, At: -1, Track: i})
			continue
		}
		p, err := media.Pieces(f.f.Name(), c.dir, i)
		if err != nil {
			return err
		}
		all = append(all, p...)
	}
	if len(all) == 0 {
		return errors.New("Nothing was played, or the site uses a player that can’t be saved")
	}
	tmp := filepath.Join(c.dir, "out"+map[bool]string{true: ".m4a", false: ".mp4"}[c.sound])
	if err := a.Host.Convert(context.Background(), all, tmp, c.sound); err != nil {
		return err
	}
	if whole { // a file that is not what it seems is worse than none
		for _, got := range media.Seconds(tmp) {
			if got < c.all*.9-1 {
				return fmt.Errorf("Only %.0f of %.0f seconds arrived. Try again", got, c.all)
			}
		}
	}
	return move(tmp, c.path)
}

// ---- recording

type recording struct {
	tab, id  int
	dir, to  string
	tmp      string
	from     found
	stopping bool
	quiet    bool          // everything was erased: not listed
	ready    chan struct{} // closed once it runs, or did not start
}

// record films a tab until it is told to stop. Nothing leaves this Mac.
func (a *App) record(win int, crop, sound bool) {
	a.mu.Lock()
	t := a.get(a.active)
	busy := a.rec != nil
	var id int
	var c found
	if t != nil {
		id, c = t.ID, found{Title: t.Title, Host: privacy.Site(t.web)}
	}
	ok := t != nil && t.container != 0 && t.Err == ""
	a.mu.Unlock()
	if busy || !ok {
		a.toWin(win, "notice", tip("need film", map[bool]string{true: "A recording is already running", false: "Open a page to record first"}[busy]))
		return
	}
	ext := map[bool]string{true: ".m4a", false: ".mp4"}[sound]
	to, err := a.Host.SavePath(context.Background(), fileName(c.Title, ext), "The recording starts when you press Save.")
	if err != nil || to == "" {
		return
	}
	dir, err := os.MkdirTemp("", "kc-media-")
	if err != nil {
		a.toWin(win, "notice", tip("bad film", "No room for a recording: "+err.Error()))
		return
	}
	a.mu.Lock()
	if a.rec != nil || a.get(id) == nil { // or its tab was closed meanwhile
		a.mu.Unlock()
		os.RemoveAll(dir)
		return
	}
	a.newJob(to, func() {})
	r := &recording{tab: id, id: a.nextDL, dir: dir, to: to, tmp: filepath.Join(dir, "rec"+ext), from: c, ready: make(chan struct{})}
	a.rec = r
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	defer close(r.ready)
	if err := a.Host.Film(ctx, id, crop, sound, r.tmp); err != nil {
		a.mu.Lock()
		a.rec = nil
		a.over(r.id)
		a.mu.Unlock()
		os.RemoveAll(dir)
		a.toWin(win, "notice", tip("bad", err.Error()))
		return
	}
	a.toUI("recording", map[string]any{"sound": sound, "site": c.Host})
}

func (a *App) stopRecording(why string) {
	a.mu.Lock()
	r := a.rec
	if r == nil || r.stopping {
		a.mu.Unlock()
		return
	}
	r.stopping = true
	a.mu.Unlock()
	<-r.ready
	a.mu.Lock()
	on := a.rec == r
	a.mu.Unlock()
	if !on { // it never began
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	heard, err := a.Host.StopFilm(ctx)
	if err == nil {
		err = move(r.tmp, r.to)
	}
	os.RemoveAll(r.dir)
	a.mu.Lock()
	a.rec = nil
	a.mu.Unlock()
	a.toUI("recording", nil)
	if r.quiet {
		if err == nil {
			a.Host.Mark(r.to)
			a.toUI("notice", tip("need film", "The recording was stopped. What it had is saved where you chose"))
		} else {
			a.toUI("notice", tip("bad film", "The recording was stopped and could not be saved: "+err.Error()))
		}
		return
	}
	a.saved(r.id, r.from, r.to, err, false)
	if err == nil && !heard {
		a.toUI("notice", tip("need film", "The recording is saved, but it has no sound: nothing was heard from this browser"))
	}
	if why != "" {
		a.toUI("notice", tip("need film", "The recording ended: "+why))
	}
}

// dropMedia ends what is recorded or saved from a page when everything is erased. A recording
// is a file the user asked for, so what it has is kept; the rest goes. Call with mu held.
func (a *App) dropMedia() {
	if r := a.rec; r != nil {
		r.quiet = true
		a.over(r.id)
		go a.stopRecording("")
	}
	for _, j := range a.jobs {
		if !j.over && (j.state == "waiting" || j.state == "paused") {
			j.gone = true
			a.halt(j)
		}
	}
	if c := a.playing; c != nil {
		a.playing = nil
		a.over(c.id)
		for _, f := range c.files {
			if f.f != nil {
				f.f.Close()
			}
		}
		os.RemoveAll(c.dir)
		a.Host.Capture(c.tab, false)
		a.toUI("capture", nil)
	}
}

func (a *App) mediaCommand(win int, cmd string, id int, text string, on bool) bool {
	switch cmd {
	case "media":
		go a.findMedia(win)
	case "float":
		go a.float(win)
	case "mediaSave":
		go a.saveMedia(win, id, on)
	case "record":
		go a.record(win, id == 1, on)
	case "recordStop":
		go a.stopRecording("")
	case "mediaEnd":
		go a.endCapture(on)
	default:
		return false
	}
	return true
}

// sweepMedia removes what a saving cut short by a crash or by quitting left behind.
func sweepMedia() {
	l, _ := filepath.Glob(filepath.Join(os.TempDir(), "kc-media-*"))
	for _, d := range l {
		if st, err := os.Stat(d); err == nil && time.Since(st.ModTime()) > 6*time.Hour {
			os.RemoveAll(d)
		}
	}
}
