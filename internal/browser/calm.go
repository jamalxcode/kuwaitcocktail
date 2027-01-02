package browser

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// ---- ads, banners and the disguise, which the user can lift for a site

// eased tells the window system what to leave out on a page: "a" the ad blocker, "c" the
// one for cookie banners, "n" the noise that disguises this Mac. Call with mu held.
func (a *App) eased(url string) string {
	s, site, out := a.Store.Get(), privacy.Site(url), ""
	if !s.BlockAds || slices.Contains(a.adSites, site) {
		out += "a"
	}
	if !s.HideBanners || slices.Contains(a.bannerSites, site) {
		out += "c"
	}
	if !s.Disguise || slices.Contains(a.plainSites, site) {
		out += "n"
	}
	return out
}

// ease lifts or restores one of them for a site. Call with mu held.
func (a *App) ease(what, site string, lift bool) {
	l := map[string]*[]string{"a": &a.adSites, "c": &a.bannerSites, "n": &a.plainSites}[what]
	*l = slices.DeleteFunc(slices.Clone(*l), func(s string) bool { return s == site })
	if lift && site != "" {
		*l = append(*l, site)
		slices.Sort(*l)
	}
	a.saveShield()
	a.sendShield()
}

// ---- the floating player

// float takes the video of a tab out into a window above all others, or puts it back.
func (a *App) float(win int) {
	a.mu.Lock()
	id, out := a.floating, a.floating != 0
	if !out {
		id = a.active
	}
	t := a.get(id)
	ok := t != nil && t.container != 0 && t.Err == ""
	a.mu.Unlock()
	if !ok {
		a.toWin(win, "notice", tip("need float", "There is no video to float here"))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := control{a}
	best, frame := 0.0, 0
	for i, f := range append([]int{0}, c.Frames(ctx, id)...) {
		if i > 0 && f == 0 {
			continue
		}
		if out {
			c.Call(ctx, id, f, "unfloat", map[string]any{}, nil)
			continue
		}
		var n float64
		if c.Call(ctx, id, f, "floatable", map[string]any{}, &n) == nil && n > best {
			best, frame = n, f
		}
	}
	if out {
		a.floated(id, "floatoff") // also if the page is gone
		return
	}
	if best == 0 {
		a.toWin(win, "notice", tip("need float", "There is no video to float here. Start playing it, then try again"))
		return
	}
	if err := c.Call(ctx, id, frame, "float", map[string]any{}, nil); err != nil {
		a.toWin(win, "notice", tip("bad float", "This video can’t float: "+strings.TrimPrefix(err.Error(), "Error: ")))
	}
}

// floated follows the floating window. When the user sends the video back to its page,
// the tab comes to the front.
func (a *App) floated(tab int, what string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case what == "floaton":
		a.floating = tab
	case a.floating != tab:
		return
	default:
		a.floating = 0
		if t := a.get(tab); what == "floatback" && t != nil && !slices.Contains(a.behind, t) {
			a.use(t.Win)
			a.active = tab
			a.show()
			a.push()
		}
	}
	a.toUI("floating", a.floating != 0)
}
