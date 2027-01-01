package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Icons of websites. They come from pages that are open anyway: one written into the page, or
// the logo it shows. Nothing is requested for them unless the user lets the browser ask the
// site. They are encrypted on disk, and only those of bookmarks and sites pinned to the start
// page are kept, so the file says nothing that those do not say already.

type icons struct {
	by    map[string]string // host → picture, as a data: address
	tried map[string]bool   // hosts looked at in this session
	sent  string            // last version written
}

const (
	iconsName = "icons"
	maxIcons  = 500
	iconHead  = "data:image/png;base64,"
)

func iconHost(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Host), "www.")
}

func (a *App) openIcons() {
	a.icons = icons{map[string]string{}, map[string]bool{}, ""}
	raw, err := a.Secrets.Get(iconsName)
	if err == nil && raw != "" {
		err = json.Unmarshal([]byte(raw), &a.icons.by)
		a.icons.sent = raw
	}
	if err != nil || a.icons.by == nil { // they can be found again
		a.icons.by = map[string]string{}
	}
}

// saveIcons writes those worth keeping, if they changed.
func (a *App) saveIcons() {
	keep := map[string]bool{}
	l, _ := a.Book.List()
	for _, b := range l {
		keep[iconHost(b.URL)] = true
	}
	for _, p := range a.habits.Pins() {
		keep[iconHost(p.URL)] = true
	}
	a.mu.Lock()
	got := map[string]string{}
	for h, s := range a.icons.by {
		if keep[h] {
			got[h] = s
		}
	}
	text := ""
	if len(got) > 0 && a.Store.Get().SiteIcons != "off" {
		b, _ := json.Marshal(got)
		text = string(b)
	}
	same := text == a.icons.sent
	a.icons.sent = text
	a.mu.Unlock()
	if !same {
		a.persist(iconsName, func() string { a.mu.Lock(); defer a.mu.Unlock(); return a.icons.sent })
	}
}

// cleanIcon decodes what a page handed over and draws it again, so that only a small picture
// is left whatever it was.
func cleanIcon(s string) string {
	data, ok := strings.CutPrefix(s, iconHead)
	if !ok || len(data) > 64<<10 {
		return ""
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return ""
	}
	if c, err := png.DecodeConfig(bytes.NewReader(b)); err != nil || c.Width > 64 || c.Height > 64 {
		return ""
	}
	m, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return ""
	}
	var out bytes.Buffer
	if png.Encode(&out, m) != nil {
		return ""
	}
	return iconHead + base64.StdEncoding.EncodeToString(out.Bytes())
}

// findIcon looks for the icon of a page that has loaded, once per site and session.
func (a *App) findIcon(ctx context.Context, id int, page string) {
	how, h := a.Store.Get().SiteIcons, iconHost(page)
	a.mu.Lock()
	t := a.get(id)
	ok := how != "off" && h != "" && t != nil && !t.Once && t.web == page && !a.icons.tried[h] && !slices.Contains(a.behind, t)
	if ok {
		a.icons.tried[h] = true
	}
	a.mu.Unlock()
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	raw, err := a.Host.Call(ctx, id, 0, "icon", map[string]any{"ask": how == "ask"})
	var s string
	if err != nil || json.Unmarshal([]byte(raw), &s) != nil {
		return
	}
	if s = cleanIcon(s); s == "" {
		return
	}
	a.mu.Lock()
	t = a.get(id)
	fresh := a.icons.by[h] != s && len(a.icons.by) < maxIcons && t != nil && iconHost(t.web) == h
	if fresh {
		a.icons.by[h] = s
	}
	a.mu.Unlock()
	if fresh {
		a.toUI("icons", map[string]string{h: s})
		a.saveIcons()
	}
}

// sendIcons gives a new window all of them.
func (a *App) sendIcons() {
	a.mu.Lock()
	m := maps.Clone(a.icons.by)
	a.mu.Unlock()
	a.toUI("icons", m)
}

// dropIcons forgets the icons of one site, or all with "". Call with mu held.
func (a *App) dropIcons(site string) {
	maps.DeleteFunc(a.icons.by, func(h, _ string) bool { return site == "" || h == site || strings.HasSuffix(h, "."+site) })
	clear(a.icons.tried)
	go func() {
		a.toUI("icons", nil)
		a.sendIcons()
		a.saveIcons()
	}()
}
