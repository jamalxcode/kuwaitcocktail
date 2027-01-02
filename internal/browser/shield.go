package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/adblock"
	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/guard"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

// shield is what stands between the user and bad addresses. Fields other than traps
// are guarded by App.mu.
type shield struct {
	traps                            guard.Guard
	dir                              string
	own                              string          // the user's own list, as written
	new                              map[string]bool // sites of this session → first visit ever
	listsErr                         map[string]string
	listsBusy                        bool
	listsTry                         time.Time // used by the ticker only
	loaded                           chan struct{}
	ruleOnce                         sync.Once
	ruleMu                           sync.Mutex          // one change of rules at a time
	adsReady                         chan struct{}       // closed once the ad blocker is in use; nil before it is started
	gone                             map[string][]string // parts of pages the user removed, by site
	removed                          removal
	inPicture                        *agent.Quote // the words copied last from a picture
	adSites, bannerSites, plainSites []string     // where ads, cookie banners, or no disguise, are wanted
}

const guardName = "guard"

type sealed struct {
	Allow   []string            `json:"allow"`
	Own     string              `json:"own"`
	Ads     []string            `json:"ads,omitempty"`
	Plain   []string            `json:"plain,omitempty"`
	Banners []string            `json:"banners,omitempty"`
	Gone    map[string][]string `json:"gone,omitempty"`
}

func (a *App) openShield() {
	a.dir, a.new, a.listsErr, a.loaded = a.Store.Dir(), map[string]bool{}, map[string]string{}, make(chan struct{})
	var s sealed
	raw, err := a.Secrets.Get(guardName)
	if err == nil && raw != "" {
		err = json.Unmarshal([]byte(raw), &s)
	}
	if err != nil {
		a.shut[guardName] = true
	}
	for _, h := range s.Allow {
		a.traps.Allow(h, true)
	}
	a.own, a.adSites, a.bannerSites, a.plainSites = s.Own, s.Ads, s.Banners, s.Plain
	a.gone = s.Gone
	lists := a.Store.Get().Lists
	go func() {
		defer close(a.loaded)
		a.traps.SetOwn(s.Own)
		for _, l := range guard.Sources {
			if lists[l.ID] {
				a.traps.Load(a.dir, l.ID, true)
			}
		}
	}()
}

func (a *App) saveShield() {
	a.persist(guardName, func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		s := sealed{a.traps.Allowed(), a.own, a.adSites, a.plainSites, a.bannerSites, a.gone}
		if len(s.Gone)+len(s.Allow)+len(s.Ads)+len(s.Banners)+len(s.Plain) == 0 && s.Own == "" {
			return ""
		}
		b, _ := json.Marshal(s)
		return string(b)
	})
}

// opts tells the checks what the user knows already.
func (a *App) opts() guard.Opts {
	kept, seen := a.Book.Sites()
	return guard.Opts{Own: kept, Seen: seen, Names: a.Store.Get().Mistypes}
}

// gate decides whether a page may open. Redirects pass here too.
func (a *App) gate(e platform.Event) {
	var q struct {
		ID        int
		URL, From string
		Link      bool
	}
	json.Unmarshal([]byte(e.Data), &q)
	<-a.loaded // the lists are read at launch, within a moment
	a.mu.Lock()
	ready := a.adsReady
	a.mu.Unlock()
	if ready != nil { // takes seconds once after an update of the browser
		select {
		case <-ready:
		case <-time.After(10 * time.Second):
		}
	}
	nobody := missing(q.URL)
	a.speak(e.Tab, q.URL)
	a.visiting(e.Tab, q.URL)
	a.mu.Lock()
	defer a.mu.Unlock()
	t := a.get(e.Tab)
	if t == nil {
		a.Host.Answer(q.ID, "closed")
		return
	}
	a.headsFor(t, origin(q.URL))
	s := a.Store.Get()
	o := a.opts()
	link := q.Link || t.linked
	o.Typed, o.Link = t.typed, link
	h := guard.Host(q.URL)
	v := a.traps.Check(q.URL, o)
	if v == nil && s.ShortLinks && guard.Short(h) && !a.traps.OK(h) && !slices.Contains(a.behind, t) {
		v = &guard.Verdict{Kind: "short", Host: h}
		go a.unshorten(t.ID, q.URL)
	}
	if v == nil && nobody && t.gone != h { // a second try goes through, as a proxy may know better
		t.gone = h
		a.Host.Answer(q.ID, "missing")
		t.Err, t.URL, t.Loading, t.pending = "There is no website called "+h+". Check the spelling, or search for it instead.", q.URL, false, false
		a.show()
		a.push()
		return
	}
	if v == nil {
		ease := a.eased(q.URL)
		if ease != "" {
			ease = "~" + ease
		}
		a.Host.Answer(q.ID, ease)
		return
	}
	a.Host.Answer(q.ID, v.Kind)
	a.warn(t, v, q.URL)
}

var lookup = net.DefaultResolver.LookupHost

// missing reports whether an unencrypted address leads to a name nobody has. WebKit
// would say that the site is not secure, and ask whether to go on to nowhere.
func missing(addr string) bool {
	u, err := url.Parse(addr)
	if err != nil || u.Scheme != "http" || privacy.Local(addr) || net.ParseIP(u.Hostname()) != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err = lookup(ctx, u.Hostname())
	var d *net.DNSError
	return errors.As(err, &d) && d.IsNotFound && !d.IsTimeout
}

// warn shows a page of the browser's own instead. Call with mu held.
func (a *App) warn(t *tab, v *guard.Verdict, url string) {
	t.Warn, t.Err, t.URL, t.Loading, t.pending = v, warning(*v), url, false, false
	a.show()
	a.push()
}

func warning(v guard.Verdict) string {
	switch v.Kind {
	case "threats":
		return "This site is on a public list of dangerous sites: malware, phishing or scams."
	case "own":
		return "This site is on your own block list."
	case "shops":
		return "This site is on a public list of fake shops and services."
	case "gambling":
		return "This is a gambling site."
	case "adult":
		return "This is an adult site."
	case "typo":
		return "This address is one letter away from " + v.Better + "."
	case "lookalike":
		if v.Better == "" {
			return "This address mixes letters of different alphabets that look the same, as fakes do."
		}
		return "This address is made to look like " + v.Better + ", but it is a different site."
	case "brand":
		return "This address mentions " + v.Better + ", but it does not belong to it."
	case "bank":
		return "A link led to this address, which calls itself a bank. Banks are best opened from a bookmark or by typing the address."
	case "new":
		return "This site was registered in the last few days. Many scam sites are that young."
	case "short":
		return "A short link hides where it goes."
	case "scam":
		return "This page reads like a fake virus warning. No website can tell whether a Mac is infected. Do not call the number and do not install anything."
	}
	return "This site was stopped."
}

// unshorten finds out where a short link goes, without cookies and without visiting
// the place itself.
func (a *App) unshorten(id int, link string) {
	to, err := follow(link, func(u string) func(string) {
		n := a.Ledger.Begin(privacy.Entry{Host: guard.Host(u), Purpose: "See where a short link goes", Body: "GET " + u + "\n(no cookies were sent)"})
		return func(s string) { a.Ledger.Finish(n, s, 0, 0) }
	})
	a.mu.Lock()
	defer a.mu.Unlock()
	t := a.get(id)
	if t == nil || t.Warn == nil || t.Warn.Kind != "short" || t.URL != link {
		return
	}
	v := *t.Warn
	if err != nil {
		v.Better = "?"
		t.Warn, t.Err = &v, "A short link hides where it goes, and the browser could not find out: "+err.Error()+"."
		a.push()
		return
	}
	o := a.opts()
	o.Link = true
	site := privacy.Site(to)
	if bad := a.traps.Check(to, o); bad == nil && (guard.Known(site) || slices.Contains(o.Own, site) || slices.Contains(o.Seen, site)) {
		a.navigate(t, to) // nothing to think about
		return
	} else if bad != nil {
		a.warn(t, bad, to)
		return
	}
	v.Better = to
	t.Warn, t.Err = &v, "This short link leads to "+site+"."
	a.push()
}

var shortClient = http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func follow(link string, log func(string) func(string)) (string, error) {
	for range 6 {
		req, err := http.NewRequest("GET", link, nil)
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", "KuwaitCocktail")
		done := log(link)
		r, err := shortClient.Do(req)
		if err != nil {
			done("failed")
			return "", errors.New("the service did not answer")
		}
		r.Body.Close()
		done("ok")
		to, err := r.Location()
		if err != nil || to.Scheme != "http" && to.Scheme != "https" {
			return "", errors.New("the service did not say")
		}
		link = to.String()
		if !guard.Short(to.Hostname()) {
			return link, nil
		}
	}
	return "", errors.New("it only leads to more short links")
}

// commit notes whether the user is on a site for the first time. Call with mu held.
func (a *App) arrived(t *tab) {
	t.typed, t.linked = false, false
	site := privacy.Site(t.web)
	if _, been := a.new[site]; !been && site != "" {
		o := a.opts()
		a.new[site] = !guard.Known(site) && !slices.Contains(o.Own, site) && !slices.Contains(o.Seen, site) && a.stays[site] == nil && !privacy.Local(t.web)
	}
}

// password warns before a password goes to a site the user has never been to.
func (a *App) password(t *tab, host string) {
	site := privacy.Site(host)
	if site == "" {
		site = privacy.Site(t.web)
	}
	if !a.Store.Get().Mistypes || guard.Known(site) || site == privacy.Site(t.web) && !a.new[site] || slices.Contains(a.behind, t) {
		return
	}
	a.toWin(t.Win, "caution", map[string]any{"text": "First time at " + site + ". Make sure that this is the address you expect before you type a password."})
}

// fake puts a page that pretends to be a virus alarm out of sight, and silences it.
func (a *App) fake(t *tab) {
	h := guard.Host(t.web)
	o := a.opts()
	site := privacy.Site(t.web)
	if h == "" || t.Warn != nil || a.traps.OK(h) || guard.Known(site) || slices.Contains(o.Own, site) || !a.Store.Get().Mistypes {
		return
	}
	url := t.web
	a.warn(t, &guard.Verdict{Kind: "scam", Host: h}, url)
	t.web = ""
	a.Host.Navigate(t.ID, "about:blank")
}

// risk answers whether a download needs a warning.
func (a *App) risk(e platform.Event) {
	var q struct {
		ID              int
		Name, MIME, URL string
	}
	json.Unmarshal([]byte(e.Data), &q)
	a.mu.Lock()
	o, from := a.opts(), guard.Host(q.URL)
	if t := a.get(e.Tab); t != nil && from == "" {
		from = guard.Host(t.web)
	}
	a.mu.Unlock()
	site := privacy.Site(from)
	if strings.HasPrefix(q.URL, "http") && (strings.Contains(q.MIME, "bittorrent") || strings.HasSuffix(strings.ToLower(q.Name), ".torrent")) {
		a.Host.Answer(q.ID, "-") // the browser takes it from here
		go a.torrentLink(e.Tab, q.URL)
		return
	}
	a.Host.Answer(q.ID, guard.Risk(q.Name, q.MIME, site, guard.Known(site) || slices.Contains(o.Own, site) || slices.Contains(o.Seen, site)))
}

func (a *App) shieldCommand(t *tab, cmd, text string) bool {
	switch cmd {
	case "allow": // open it anyway
		if t.Warn == nil {
			return true
		}
		if t.Warn.Kind == "short" && strings.HasPrefix(t.Warn.Better, "http") {
			a.navigate(t, t.Warn.Better)
			return true
		}
		a.traps.Allow(t.Warn.Host, text == "always")
		if text == "always" {
			a.saveShield()
			a.sendShield()
		}
		a.navigate(t, t.URL)
	case "meant":
		if t.Warn != nil && t.Warn.Better != "" && t.Warn.Kind != "short" {
			a.navigate(t, "https://"+t.Warn.Better)
		}
	case "retreat":
		a.retreat(t)
	case "disallow":
		a.traps.Disallow(text)
		a.saveShield()
		a.sendShield()
	case "ownList":
		a.own = text
		n := a.traps.SetOwn(text)
		a.saveShield()
		a.sendShield()
		a.toUI("notice", tip("good shield", fmt.Sprintf("Your list now holds %d addresses", n)))
		go a.rule("own")
	case "siteAds", "siteBanners", "sitePlain": // on for the site, or lifted
		what := map[string]string{"siteAds": "a", "siteBanners": "c", "sitePlain": "n"}[cmd]
		if text != "" { // from the settings
			a.ease(what, text, false)
			break
		}
		if t.container != 0 && t.Err == "" {
			a.ease(what, privacy.Site(t.web), !strings.Contains(a.eased(t.web), what))
			a.command(t.ID, "reload")
		}
	case "goneUndo":
		a.unremove()
	case "goneAll":
		delete(a.gone, text)
		a.showAgain(text, "all")
	case "listsNow":
		go a.refresh(true)
	case "shield":
		a.sendShield()
	default:
		return false
	}
	return true
}

// retreat leaves a warning: to the page before, or home. Call with mu held.
func (a *App) retreat(t *tab) {
	if t.web == "" {
		if t.ID != a.active {
			a.closeTab(t.ID)
			return
		}
		a.home()
		return
	}
	t.Warn, t.Err, t.URL = nil, "", t.web
	t.typed, t.linked = false, false
	a.show()
	a.push()
}

// ---- lists

// sendShield tells the UI about lists and permissions. Call with mu held.
func (a *App) sendShield() {
	on, meta := a.Store.Get().Lists, guard.Meta(a.dir)
	var l []guard.State
	for _, s := range guard.Sources {
		l = append(l, guard.State{Source: s, On: on[s.ID], Count: meta[s.ID].Count, Time: meta[s.ID].Time, Error: a.listsErr[s.ID]})
	}
	a.toUI("shield", map[string]any{"lists": l, "allowed": append([]string{}, a.traps.Allowed()...), "ads": append([]string{}, a.adSites...), "banners": append([]string{}, a.bannerSites...), "plain": append([]string{}, a.plainSites...), "own": a.own, "busy": a.listsBusy, "gone": a.goneCounts()})
}

// listsDue reports whether the daily download should run. Like the update check, builds
// without a version number never do this by themselves.
func (a *App) listsDue(now time.Time) bool {
	s := a.Store.Get()
	if !s.ListUpdates || !number.MatchString(Version) || now.Sub(a.listsTry) < time.Hour {
		return false
	}
	meta := guard.Meta(a.dir)
	for id, on := range s.Lists {
		if on && now.Sub(meta[id].Time).Abs() > 24*time.Hour {
			a.listsTry = now
			return true
		}
	}
	return false
}

var listClient = http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("unexpected redirect refused") }}

// refresh downloads the lists in use that are older than a day, or all of them.
func (a *App) refresh(all bool) {
	a.mu.Lock()
	if a.listsBusy {
		a.mu.Unlock()
		return
	}
	a.listsBusy = true
	a.sendShield()
	a.mu.Unlock()
	meta := guard.Meta(a.dir)
	for _, s := range guard.Sources {
		if !a.Store.Get().Lists[s.ID] || !all && time.Since(meta[s.ID].Time).Abs() < 24*time.Hour {
			continue
		}
		u, _ := url.Parse(s.URL)
		n := a.Ledger.Begin(privacy.Entry{Host: u.Hostname(), Purpose: "Update the list “" + s.Name + "”", Body: "GET " + s.URL + "\n(no content was sent)"})
		_, err := guard.Fetch(context.Background(), &listClient, s, a.dir)
		status, msg := "ok", ""
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			status, msg = err.Error(), err.Error()
		}
		a.Ledger.Finish(n, status, 0, 0)
		a.mu.Lock()
		a.listsErr[s.ID] = msg
		a.mu.Unlock()
		if err == nil {
			a.useList(s.ID)
		}
	}
	a.mu.Lock()
	a.listsBusy = false
	a.sendShield()
	a.mu.Unlock()
}

// useList puts a list in use as the settings say.
func (a *App) useList(id string) {
	on := a.Store.Get().Lists[id]
	a.traps.Load(a.dir, id, on)
	a.rule(id)
}

// listsChanged follows a change in the settings.
func (a *App) listsChanged(was settings.Settings) {
	now := a.Store.Get()
	if was.HomeShield != now.HomeShield {
		a.rule("home")
	}
	if was.BlockAds != now.BlockAds {
		a.rule("easyads")
		a.rule("easyhide")
	}
	if was.HideBanners != now.HideBanners {
		a.rule("bannerblock")
		a.rule("bannerhide")
	}
	missing := false
	meta := guard.Meta(a.dir)
	for _, s := range guard.Sources {
		if was.Lists[s.ID] != now.Lists[s.ID] {
			a.useList(s.ID)
			missing = missing || now.Lists[s.ID] && meta[s.ID].Count == 0
		}
	}
	if missing { // just turned on, so get it
		a.refresh(false)
	}
	a.mu.Lock()
	a.sendShield()
	a.mu.Unlock()
}

// rule brings one set of blocking rules in every tab up to date.
func (a *App) rule(name string) {
	a.ruleMu.Lock()
	defer a.ruleMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	s := a.Store.Get()
	var src []byte
	switch name {
	case "home":
		if s.HomeShield {
			src = []byte(guard.HomeRules())
		}
	case "own":
		a.mu.Lock()
		src = []byte(a.own)
		a.mu.Unlock()
	case "easyads", "easyhide":
		if s.BlockAds {
			src = []byte("1" + name + adblock.List) // the number changes with the code that makes the rules
		}
	case "bannerblock", "bannerhide":
		if s.HideBanners {
			src = []byte("1" + name + adblock.Cookies)
		}
	case "threats", "ads":
		if s.Lists[name] {
			src, _ = os.ReadFile(guard.File(a.dir, name))
		}
	default:
		return
	}
	make := func() string {
		switch name {
		case "home":
			return string(src)
		case "easyads":
			return adblock.Block(adblock.List)
		case "easyhide":
			return adblock.Hide(adblock.List)
		case "bannerblock":
			return adblock.Block(adblock.Cookies)
		case "bannerhide":
			return adblock.Hide(adblock.Cookies)
		}
		var l []string
		guard.Parse(strings.NewReader(string(src)), func(h string) { l = append(l, h) })
		if len(l) == 0 {
			return ""
		}
		return guard.Rules(l)
	}
	if len(src) > 0 {
		id := guard.ID(src)
		if a.Host.Rules(ctx, name, id, "") == nil { // compiled before
			return
		}
		if r := make(); r != "" {
			if err := a.Host.Rules(ctx, name, id, r); err != nil {
				a.mu.Lock()
				a.listsErr[name] = "WebKit could not use the list: " + err.Error()
				a.mu.Unlock()
				if strings.HasPrefix(name, "easy") || strings.HasPrefix(name, "banner") {
					a.toUI("notice", tip("bad shield-bad", "The ad and banner blocker could not start: "+err.Error()))
				}
			}
			return
		}
	}
	a.Host.Rules(ctx, name, "", "")
}

// Danger tells the assistant why it must stay away from an address, whatever the user
// allowed for themselves.
func (c control) Danger(u string) string {
	a := c.a
	a.mu.Lock()
	defer a.mu.Unlock()
	o := a.opts()
	if v := a.traps.Judge(u, o); v != nil && v.Serious() {
		return warning(*v)
	}
	return ""
}
