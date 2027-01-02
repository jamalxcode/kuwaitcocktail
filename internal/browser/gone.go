package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// ---- parts of pages the user wants gone

// removal is the last one, which the message about it can take back.
type removal struct {
	tab       int
	site, sel string
}

// remove takes away what lies at a point of a page, and from then on every time the site is
// opened. The rules are kept encrypted like the rest of the shield, and not given to
// WebKit as blocking rules, which it would write to disk with the names of the sites.
func (a *App) remove(tab int, data string) {
	var at struct{ X, Y float64 }
	a.mu.Lock()
	t := a.get(tab)
	if json.Unmarshal([]byte(data), &at) != nil || t == nil || t.container == 0 {
		a.mu.Unlock()
		return
	}
	win, site, once := a.winOf(t).id, privacy.Site(t.web), t.Once
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var got struct {
		Sel  string // how to find it again; "" if the site gives no lasting name
		Done bool
	}
	err := (control{a}).Call(ctx, tab, 0, "remove", map[string]any{"x": at.X, "y": at.Y, "pic": a.lookOf(ctx, tab, at.X, at.Y)}, &got)
	if err != nil || !got.Done || site == "" {
		a.toWin(win, "notice", tip("need", "That is most of the page, so it stays. Right-click a smaller part of it"))
		return
	}
	a.mu.Lock()
	a.removed = removal{tab, site, got.Sel}
	total := 0
	if got.Sel != "" && !once && !slices.Contains(a.gone[site], got.Sel) {
		if a.gone == nil {
			a.gone = map[string][]string{}
		}
		a.gone[site] = append(slices.Clone(a.gone[site]), got.Sel)
		if n := len(a.gone[site]); n > 200 {
			a.gone[site] = a.gone[site][n-200:]
		}
		a.saveShield()
		a.sendShield()
		for _, l := range a.gone {
			total += len(l)
		}
	}
	a.mu.Unlock()
	a.chime("crumple")
	say := tip("good shield", "Removed for good on "+site)
	say.Count = total
	if once {
		say.Text = "Removed. This tab keeps nothing, so it is back on the next visit"
	} else if got.Sel == "" {
		say = tip("need shield", "Removed for now. The site gives this part no name to know it by, so it may come back")
	}
	a.toWin(win, "notice", say.with("Undo", map[string]any{"cmd": "goneUndo"}))
}

// lookOf returns a picture of the part that is about to go, to crumple it up. It is "" when
// there is nothing to show, or the user wants less movement.
func (a *App) lookOf(ctx context.Context, tab int, x, y float64) string {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	var p struct{ X, Y, W, H float64 }
	if (control{a}).Call(ctx, tab, 0, "part", map[string]any{"x": x, "y": y}, &p) != nil || p.W < 8 || p.H < 8 {
		return ""
	}
	b, err := a.Host.Region(ctx, tab, platform.Rect{X: p.X, Y: p.Y, W: p.W, H: p.H}, min(1600, 2*p.W))
	if err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(b)
}

// unremove takes back the last one. Call with mu held.
func (a *App) unremove() {
	r := a.removed
	a.removed = removal{}
	if r.tab == 0 {
		return
	}
	if r.sel != "" {
		a.gone[r.site] = slices.DeleteFunc(slices.Clone(a.gone[r.site]), func(s string) bool { return s == r.sel })
	}
	a.showAgain(r.site, "last")
}

// showAgain puts what is left of the rules of a site into its open pages, and brings back the
// last part that was removed, or all. Call with mu held.
func (a *App) showAgain(site, back string) {
	if len(a.gone[site]) == 0 {
		delete(a.gone, site)
	}
	a.saveShield()
	a.sendShield()
	for _, t := range a.tabs {
		if t.container != 0 && privacy.Site(t.web) == site {
			a.conceal(t, back)
		}
	}
}

// conceal leaves out of a page what the user removed on its site. Call with mu held.
func (a *App) conceal(t *tab, back string) {
	l := slices.Clone(a.gone[privacy.Site(t.web)])
	if len(l) == 0 && back == "" {
		return
	}
	id := t.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		a.Host.Call(ctx, id, 0, "conceal", map[string]any{"list": append([]string{}, l...), "back": back})
	}()
}

// goneCounts tells the interface how many parts are removed on which site. Call with mu held.
func (a *App) goneCounts() [][2]any {
	l := [][2]any{}
	for _, s := range slices.Sorted(maps.Keys(a.gone)) {
		l = append(l, [2]any{s, len(a.gone[s])})
	}
	return l
}

// ---- words in pictures

// copyPicture reads the words in a picture on this Mac and puts them on the clipboard.
func (a *App) copyPicture(tab int, frame int, ref string) {
	a.mu.Lock()
	t := a.get(tab)
	if t == nil {
		a.mu.Unlock()
		return
	}
	win, box := a.winOf(t).id, t.container
	a.mu.Unlock()
	end := a.working(win, "words", "find", tab, "Reading the picture on this Mac…")
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	var p struct {
		URL, Agent string
		Src        []string
		X, Y, W, H float64
		Wide       float64
		Whole      bool // all of it is on screen
	}
	err := (control{a}).Call(ctx, tab, frame, "picked", map[string]any{"ref": ref}, &p)
	var b []byte
	if err == nil && !(p.Whole && frame == 0) { // the page shows only a part
		b = a.pictureOf(ctx, found{page: p.URL, agent: p.Agent, box: box}, p.Src)
	}
	if err == nil && len(b) == 0 && frame == 0 {
		b, err = a.Host.Region(ctx, tab, platform.Rect{X: p.X, Y: p.Y, W: p.W, H: p.H}, min(4000, max(p.Wide, 2*p.W)))
	}
	text := ""
	if err == nil {
		text, _, err = a.Host.Text(ctx, "picture.png", b)
	}
	text = strings.TrimSpace(text)
	end(err == nil)
	switch {
	case err != nil:
		a.toWin(win, "notice", tip("bad find", "This picture could not be read"))
	case text == "":
		a.toWin(win, "notice", tip("need find", "This Mac finds no words in this picture"))
	default:
		a.Host.Copy(text)
		a.mu.Lock()
		a.inPicture = &agent.Quote{Tab: tab, URL: p.URL, Text: text, Name: "Words in a picture from " + privacy.Site(p.URL)}
		a.mu.Unlock()
		n := len(strings.Fields(text))
		a.toWin(win, "notice", tip("good copy", fmt.Sprintf("Copied %d %s from the picture", n, map[bool]string{true: "word", false: "words"}[n == 1])).with("Translate", map[string]any{"cmd": "picTranslate"}))
	}
}

// pictureOf gets a picture as its page does.
func (a *App) pictureOf(ctx context.Context, c found, src []string) []byte {
	for _, u := range src {
		c.Host = privacy.Site(u)
		led := a.Ledger.Begin(privacy.Entry{Host: c.Host, Purpose: "Read a picture of a page", Body: "GET " + clipText(u) + "\n(as the page itself does, with the cookies of this site)"})
		r, _, _, err := a.request(ctx, c, u, 0, 0)
		var b []byte
		if err == nil {
			b, err = io.ReadAll(io.LimitReader(r, 80<<20))
			r.Close()
		}
		a.Ledger.Finish(led, map[bool]string{true: "ok", false: fmt.Sprint(err)}[err == nil], 0, 0)
		if err == nil && (strings.HasPrefix(http.DetectContentType(b), "image/") || strings.Contains(string(b[:min(len(b), 32)]), "ftyp")) {
			return b
		}
	}
	return nil
}
