// Package browser is the controller: tabs, the trusted UI's commands, and the
// privacy housekeeping. It is OS-independent.
package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/bookmarks"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
	"github.com/jamalxcode/kuwaitcocktail/internal/ui"
)

const keyName = "openrouter"

type tab struct {
	ID       int     `json:"id"`
	URL      string  `json:"url"`
	Title    string  `json:"title"`
	Loading  bool    `json:"loading"`
	Progress float64 `json:"progress"`
	Back     bool    `json:"back"`
	Forward  bool    `json:"forward"`
	Secure   bool    `json:"secure"`
	Err      string  `json:"err"`

	Once bool `json:"once"` // forget everything when this tab closes

	container   int // 0 until the first page is opened
	dialog, msg string
	web         string // address of the web page on screen, which may still be the previous one
	pending     bool   // URL is where the user or the AI is going, not yet where the tab is
	visit
}

type App struct {
	Host    platform.Host
	Store   *settings.Store
	Secrets platform.Secrets
	Ledger  *privacy.Ledger
	Agent   *agent.Agent
	Client  *agent.Client

	mu        sync.Mutex
	tabs      []*tab
	active    int
	nextTab   int
	nextBox   int
	closed    []string // addresses, for Reopen; memory only
	overlay   bool     // settings or ledger cover the page
	janitor   privacy.Janitor
	dirty     bool
	noBlock   bool // the content blocker failed to start
	OnUIReady func()
	popover   bool // the bookmark menu is open over the page
	marks
	keeper
	tried time.Time // last automatic update check; used by the ticker only
}

func New(h platform.Host, st *settings.Store, sec platform.Secrets, api string) *App {
	a := &App{Host: h, Store: st, Secrets: sec, Ledger: &privacy.Ledger{}}
	a.Client = &agent.Client{API: api, HasKey: func() bool { return sec.Has(keyName) }, Key: func() (string, error) { return sec.Get(keyName) }, Ledger: a.Ledger}
	a.Agent = &agent.Agent{Browser: control{a}, Client: a.Client, Settings: st.Get, Emit: func(e agent.Event) { a.toUI("agent", e) }}
	a.Ledger.OnChange = func() { a.toUI("ledger", a.Ledger.List()) }
	a.tabs = []*tab{{ID: 1}}
	a.active, a.nextTab = 1, 1
	a.openBook()
	a.openKeeper()
	return a
}

func (a *App) Run() {
	go func() {
		for range time.Tick(20 * time.Second) {
			a.Sweep(time.Now())
			a.Book.Clean()
			a.remind()
			if a.updateDue(time.Now()) {
				go a.checkUpdate(true)
			}
		}
	}()
	a.Host.Run(ui.HTML(), blockRules(), a.onEvent)
}

func (a *App) toUI(fn string, v any) {
	b, err := json.Marshal(v)
	if err == nil {
		a.Host.EvalUI("kc." + fn + "(" + string(b) + ")")
	}
}

// push sends tab state to the UI, coalescing bursts. Call with mu held.
func (a *App) push() {
	if a.dirty {
		return
	}
	a.dirty = true
	time.AfterFunc(25*time.Millisecond, func() {
		a.mu.Lock()
		a.dirty = false
		a.keepTabs()
		tabs := make([]tab, len(a.tabs))
		for i, t := range a.tabs {
			tabs[i] = *t
		}
		act := a.active
		mark := a.mark(a.get(act))
		a.mu.Unlock()
		a.toUI("tabs", map[string]any{"tabs": tabs, "active": act, "mark": mark})
	})
}

// show puts the right thing on screen. Call with mu held.
func (a *App) show() {
	t := a.get(a.active)
	if t != nil && t.container == 0 && t.URL != "" && t.Err == "" { // reopened from last time
		a.navigate(t, t.URL)
		return
	}
	if t != nil && t.container != 0 && t.Err == "" && !a.overlay {
		a.Host.ShowTab(t.ID)
	} else {
		a.Host.ShowTab(0)
	}
	a.push()
}

func (a *App) get(id int) *tab {
	for _, t := range a.tabs {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// navigate opens a page in a tab, creating its web view on first use. Call with
// mu held.
func (a *App) navigate(t *tab, url string) {
	if url == "" {
		return
	}
	if a.noBlock && a.Store.Get().BlockTrackers { // never browse unprotected by surprise
		t.URL, t.Loading = url, false
		t.Err = "Tracker blocking could not start, so the page was not opened. Restart the browser, or turn off Block trackers in Settings to continue without it."
		a.show()
		return
	}
	fresh := false
	if t.container == 0 {
		// A new tab on a site that is already open shares its session, so the user
		// stays signed in; any other site starts with an empty cookie jar.
		site := privacy.Site(url)
		for _, o := range a.tabs {
			if o.container != 0 && o.Once == t.Once && privacy.Site(o.URL) == site {
				t.container = o.container
				break
			}
		}
		if t.container == 0 {
			a.nextBox++
			t.container, fresh = a.nextBox, true
		}
		s := a.Store.Get()
		a.Host.OpenTab(t.ID, t.container, s.BlockTrackers, s.FraudWarnings)
	}
	t.URL, t.Err, t.Loading, t.Title, t.pending = url, "", true, "", true
	if fresh && !t.Once && len(a.stays) > 0 {
		a.signIn(t, url) // then navigates
	} else {
		a.Host.Navigate(t.ID, url)
	}
	a.show()
}

func (a *App) open(url string, front bool, after int) *tab { return a.openIn(url, front, after, false) }

func (a *App) openIn(url string, front bool, after int, once bool) *tab {
	a.nextTab++
	t := &tab{ID: a.nextTab, Once: once}
	a.insert(t, after)
	if front {
		a.active = t.ID
	}
	a.navigate(t, url)
	a.show()
	return t
}

func (a *App) insert(t *tab, after int) {
	for i, o := range a.tabs {
		if o.ID == after {
			a.tabs = append(a.tabs[:i+1], append([]*tab{t}, a.tabs[i+1:]...)...)
			return
		}
	}
	a.tabs = append(a.tabs, t)
}

func (a *App) closeTab(id int) {
	for i, t := range a.tabs {
		if t.ID != id {
			continue
		}
		a.tabs = append(a.tabs[:i:i], a.tabs[i+1:]...)
		if t.container != 0 {
			a.Host.CloseTab(id)
			if t.URL != "" && !t.Once {
				a.closed = append(a.closed, t.URL)
				if len(a.closed) > 20 {
					a.closed = a.closed[1:]
				}
			}
			if !t.Once {
				a.leaving(t)
			}
			if !a.dropUnused(t.container) && t.Once {
				a.clean(t.container, t.sites)
			}
		}
		if len(a.tabs) == 0 {
			a.nextTab++
			a.tabs = []*tab{{ID: a.nextTab}}
		}
		if a.active == id {
			a.active = a.tabs[min(i, len(a.tabs)-1)].ID
		}
		a.show()
		return
	}
}

// dropUnused discards a cookie jar no tab uses and reports whether it did.
func (a *App) dropUnused(box int) bool {
	for _, t := range a.tabs {
		if t.container == box {
			return false
		}
	}
	a.janitor.Forget(box)
	delete(a.public, box)
	a.drop(box)
	return true
}

// Sweep removes cookies and storage of sites no tab is on any more.
func (a *App) Sweep(now time.Time) {
	a.mu.Lock()
	open := map[int][]string{}
	for _, t := range a.tabs {
		if t.container != 0 {
			open[t.container] = append(open[t.container], privacy.Site(t.URL), privacy.Site(t.web))
		}
	}
	a.mu.Unlock()
	grace := time.Duration(a.Store.Get().CookieMinutes) * time.Minute
	for box, sites := range open {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		stored, err := a.Host.ContainerSites(ctx, box)
		if err == nil {
			a.mu.Lock()
			gone := slices.DeleteFunc(a.janitor.Expired(box, stored, sites, now, grace), func(s string) bool { return a.stays[privacy.Site(s)] != nil })
			a.mu.Unlock()
			if len(gone) > 0 {
				a.Host.RemoveSites(ctx, box, gone)
			}
		}
		for _, s := range sites {
			a.capture(ctx, box, s)
		}
		cancel()
	}
}

// Erase forgets everything from this session.
func (a *App) Erase() {
	a.Agent.Reset()
	a.mu.Lock()
	for _, t := range a.tabs {
		if t.container != 0 {
			a.Host.CloseTab(t.ID)
		}
	}
	for i := 1; i <= a.nextBox; i++ {
		a.Host.DropContainer(i)
	}
	a.nextTab++
	a.tabs, a.closed, a.janitor = []*tab{{ID: a.nextTab}}, nil, privacy.Janitor{}
	a.active, a.overlay = a.nextTab, false
	clear(a.stays)
	clear(a.public)
	clear(a.last)
	a.saveStays()
	a.show()
	a.mu.Unlock()
	a.Ledger.Clear()
	a.Book.ForgetVisits()
	a.sendBook()
	a.toUI("erased", nil)
}

func (a *App) onEvent(e platform.Event) {
	switch e.Kind {
	case platform.EvUI:
		a.HandleUI(e.Data)
		return
	case platform.EvMenu:
		a.menu(e.Data)
		return
	case platform.EvNoBlock:
		a.mu.Lock()
		a.noBlock = true
		a.mu.Unlock()
		return
	case platform.EvDownload:
		a.toUI("download", json.RawMessage(e.Data))
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if e.Kind == platform.EvPopup {
		var p struct{ Opener, Container int }
		json.Unmarshal([]byte(e.Data), &p)
		from := a.get(p.Opener)
		if from == nil { // opener closed in the meantime
			a.Host.CloseTab(e.Tab)
			return
		}
		a.insert(&tab{ID: e.Tab, container: p.Container, Loading: true, Once: from.Once, web: from.web}, p.Opener)
		a.active = e.Tab
		a.show()
		return
	}
	t := a.get(e.Tab)
	if t == nil {
		return
	}
	switch e.Kind {
	case platform.EvState:
		old := t.URL
		json.Unmarshal([]byte(e.Data), t)
		if privacy.Site(t.URL) != "" {
			t.web = t.URL
		}
		if t.URL == "" || t.Err != "" || t.pending { // keep showing where the user is going
			t.URL = old
		}
		a.track(t)
		a.push()
	case platform.EvCommit:
		t.pending, t.URL = false, e.Data
		if privacy.Site(e.Data) != "" { // about:blank and blob: pages belong to the one before
			t.web = e.Data
		}
		a.push()
		if t.Err != "" {
			t.Err = ""
			a.show()
		}
	case platform.EvHalt: // stopped, or it became a download
		if t.pending && t.web != "" && t.Err == "" {
			t.pending, t.URL = false, t.web
			a.push()
		}
	case platform.EvSignIn:
		delete(a.public, t.container)
	case platform.EvNewTab:
		var n struct {
			URL   string
			Front bool
		}
		json.Unmarshal([]byte(e.Data), &n)
		a.openIn(n.URL, n.Front, t.ID, t.Once)
	case platform.EvClosed:
		a.closeTab(t.ID)
	case platform.EvFail:
		var f struct{ URL, Error string }
		json.Unmarshal([]byte(e.Data), &f)
		t.Err, t.Loading, t.pending = f.Error, false, false
		if f.URL != "" {
			t.URL = f.URL
		}
		a.show()
	case platform.EvCrash:
		t.Err, t.Loading = "This page stopped working.", false
		a.show()
	case platform.EvDialog:
		var d struct{ Kind, Message string }
		if e.Data != "" {
			json.Unmarshal([]byte(e.Data), &d)
		}
		t.dialog, t.msg = d.Kind, d.Message
	}
}

func (a *App) menu(cmd string) {
	if u, ok := strings.CutPrefix(cmd, "open:"); ok {
		if l := strings.ToLower(u); strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") {
			a.mu.Lock()
			a.open(u, true, 0)
			a.mu.Unlock()
		}
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	idx := 0
	for i, t := range a.tabs {
		if t.ID == a.active {
			idx = i
		}
	}
	pick := func(i int) { a.active = a.tabs[i].ID; a.overlay = false; a.toUI("closePanels", nil); a.show() }
	n := len(a.tabs)
	switch cmd {
	case "new":
		a.overlay = false
		a.toUI("closePanels", nil)
		a.open("", true, 0)
		a.toUI("menu", "location")
	case "close":
		a.closeTab(a.active)
	case "reopen":
		a.reopen()
	case "next":
		pick((idx + 1) % n)
	case "prev":
		pick((idx + n - 1) % n)
	case "tab9":
		pick(n - 1)
	case "stopai":
		a.Agent.Stop()
	case "back", "forward", "reload", "zoomin", "zoomout", "zoomreset", "print":
		a.command(a.active, cmd)
	default:
		if len(cmd) == 4 && strings.HasPrefix(cmd, "tab") {
			if i := int(cmd[3] - '1'); i < n {
				pick(i)
			}
			return
		}
		a.toUI("menu", cmd) // location, bookmark, find…, settings, ledger, sidebar, erase
	}
}

// reopen brings back the last closed tab. Call with mu held.
func (a *App) reopen() {
	if k := len(a.closed); k > 0 {
		u := a.closed[k-1]
		a.closed = a.closed[:k-1]
		a.open(u, true, 0)
	}
}

func (a *App) command(id int, cmd string) error {
	t := a.get(id)
	if t != nil && t.Err != "" && cmd == "reload" {
		a.navigate(t, t.URL)
		return nil
	}
	if t == nil || t.container == 0 {
		return errors.New("no page is open in that tab")
	}
	if t.Err != "" && cmd == "back" {
		t.Err = ""
		a.show()
		return nil
	}
	a.Host.Command(id, cmd)
	return nil
}

func (a *App) sendSettings() {
	a.toUI("settings", map[string]any{"s": a.Store.Get(), "slots": settings.Slots, "version": Version})
}

// HandleUI runs a command from the trusted UI.
func (a *App) HandleUI(raw string) {
	var c struct {
		Cmd   string          `json:"cmd"`
		Tab   int             `json:"tab"`
		ID    int             `json:"id"`
		Text  string          `json:"text"`
		On    bool            `json:"on"`
		Value json.RawMessage `json:"value"`
	}
	if json.Unmarshal([]byte(raw), &c) != nil {
		return
	}
	switch c.Cmd {
	// These talk to the agent or the network and must not hold the tab lock.
	case "send":
		a.Agent.Send(c.Text)
		return
	case "stop":
		a.Agent.Stop()
		return
	case "reset":
		a.Agent.Reset()
		return
	case "answer":
		a.Agent.Answer(c.ID, c.Text)
		return
	case "erase":
		a.Erase()
		return
	case "ready":
		a.sendSettings()
		a.sendUpdate()
		go a.sendKeyState("")
		if a.OnUIReady != nil {
			a.OnUIReady()
		}
	case "models":
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			m, err := a.Client.Models(ctx)
			msg := ""
			if err != nil {
				msg = err.Error()
			}
			a.toUI("models", map[string]any{"models": m, "error": msg})
		}()
		return
	case "key":
		go a.setKey(strings.TrimSpace(c.Text))
		return
	case "ledgerBody":
		a.toUI("ledgerBody", map[string]any{"id": c.ID, "body": a.Ledger.Body(c.ID)})
		return
	case "site":
		go a.siteReport()
		return
	case "update":
		go a.checkUpdate(false)
		return
	case "bookDelete": // also the way out when the saved file cannot be opened
		a.deleteBook()
		return
	case "settings":
		if err := a.Store.Update(func(s *settings.Settings) { json.Unmarshal(c.Value, s) }); err != nil {
			a.toUI("notice", "Settings could not be saved: "+err.Error())
		}
		a.sendSettings()
		if !a.Store.Get().AutoBookmarks {
			a.Book.ForgetVisits()
		}
		a.mu.Lock()
		a.keepTabs()
		a.mu.Unlock()
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	t := a.get(c.Tab)
	if t == nil {
		t = a.get(a.active)
	}
	switch c.Cmd {
	case "ready":
		a.show()
		go a.sendBook()
		go a.remind()
	case "layout":
		var i platform.Insets
		if json.Unmarshal(c.Value, &i) == nil {
			a.Host.SetInsets(i)
		}
	case "popover": // an area of the page where the UI shows through
		var r platform.Rect
		json.Unmarshal(c.Value, &r)
		a.popover = r.W > 0
		a.Host.SetPopover(r)
	case "overlay":
		a.overlay = c.On
		a.show()
	case "go":
		a.navigate(t, Resolve(c.Text, a.Store.Get().Search))
		delete(a.public, t.container) // the user is using this tab now
	case "open":
		if l := strings.ToLower(c.Text); strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") {
			a.open(c.Text, true, a.active)
		}
	case "new":
		a.open("", true, 0)
	case "close":
		a.closeTab(c.Tab)
	case "activate":
		if a.get(c.Tab) != nil {
			a.active = c.Tab
			a.show()
		}
	case "move":
		var to int
		json.Unmarshal(c.Value, &to)
		for i, o := range a.tabs {
			if o.ID == c.Tab && to >= 0 && to < len(a.tabs) {
				a.tabs = append(a.tabs[:i:i], a.tabs[i+1:]...)
				a.tabs = append(a.tabs[:to:to], append([]*tab{o}, a.tabs[to:]...)...)
				break
			}
		}
		a.push()
	case "nav":
		a.command(t.ID, c.Text)
	case "reopen":
		a.reopen()
	case "find":
		a.Host.Find(t.ID, c.Text, c.On)
	default:
		a.bookCommand(t, c.Cmd, c.Text, c.Value)
	}
}

func (a *App) sendKeyState(errText string) {
	a.toUI("key", map[string]any{"set": a.Secrets.Has(keyName), "error": errText})
}

func (a *App) setKey(k string) {
	if k != "" {
		if err := a.Client.CheckKey(context.Background(), k); err != nil {
			a.sendKeyState(err.Error())
			return
		}
	}
	if err := a.Secrets.Set(keyName, k); err != nil {
		a.sendKeyState(err.Error())
		return
	}
	a.sendKeyState("")
}

// siteReport tells the user who the current page talks to and what it stored.
func (a *App) siteReport() {
	a.mu.Lock()
	t := *a.get(a.active)
	stay := a.stays[privacy.Site(t.URL)] != nil
	a.mu.Unlock()
	if t.container == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	hosts := map[string]int{}
	control{a}.Call(ctx, t.ID, 0, "hosts", map[string]any{}, &hosts)
	stored, _ := a.Host.ContainerSites(ctx, t.container)
	site := privacy.Site(t.URL)
	third := map[string]int{}
	for h, n := range hosts {
		if s := privacy.Site(h); s != site && s != "" {
			third[s] += n
		}
	}
	if stored == nil {
		stored = []string{}
	}
	a.toUI("site", map[string]any{"site": site, "stay": stay, "third": third, "stored": stored, "minutes": a.Store.Get().CookieMinutes})
}

// control is the agent's view of the browser.
type control struct{ a *App }

func (c control) Tabs() (out []agent.Tab) {
	a, block := c.a, c.a.Store.Get().BlockTrackers
	c.a.mu.Lock()
	defer c.a.mu.Unlock()
	for _, t := range c.a.tabs {
		url := t.URL
		if t.web != "" && t.Err == "" { // what is really on screen decides about consent
			url = t.web
		}
		// A kept sign-in could show in a frame if third-party cookies are allowed.
		public := a.public[t.container] && a.stays[privacy.Site(url)] == nil && (block || len(a.stays) == 0)
		out = append(out, agent.Tab{ID: t.ID, URL: url, Public: public, Title: t.Title, Loading: t.Loading, Active: t.ID == c.a.active})
	}
	return
}
func (c control) Open(url string) int {
	c.a.mu.Lock()
	defer c.a.mu.Unlock()
	t := c.a.open(url, true, c.a.active)
	alone := true // in a new cookie jar, so signed out everywhere
	for _, o := range c.a.tabs {
		alone = alone && (o == t || o.container != t.container)
	}
	if alone && t.container != 0 {
		c.a.public[t.container] = true
	}
	return t.ID
}
func (c control) Activate(id int) error {
	c.a.mu.Lock()
	defer c.a.mu.Unlock()
	if c.a.get(id) == nil {
		return errors.New("that tab is closed")
	}
	c.a.active = id
	c.a.show()
	return nil
}
func (c control) Close(id int) error {
	c.a.mu.Lock()
	defer c.a.mu.Unlock()
	c.a.closeTab(id)
	return nil
}
func (c control) Navigate(id int, url string) error {
	c.a.mu.Lock()
	defer c.a.mu.Unlock()
	t := c.a.get(id)
	if t == nil {
		return errors.New("that tab is closed")
	}
	c.a.navigate(t, url)
	return nil
}
func (c control) Command(id int, name string) error {
	c.a.mu.Lock()
	defer c.a.mu.Unlock()
	return c.a.command(id, name)
}
func (c control) Bookmark(id int, later bool) error {
	c.a.mu.Lock()
	defer c.a.mu.Unlock()
	t := c.a.get(id)
	if t == nil || privacy.Site(t.URL) == "" {
		return errors.New("no page to save")
	}
	c.a.keep(t, map[bool]bookmarks.Kind{true: bookmarks.Later, false: bookmarks.Forever}[later])
	return nil
}
func (c control) Visible(id int) bool {
	c.a.mu.Lock()
	defer c.a.mu.Unlock()
	t := c.a.get(id)
	return t != nil && c.a.active == id && !c.a.overlay && !c.a.popover && t.Err == "" && t.container != 0
}
func (c control) Dialog(id int) (string, string) {
	c.a.mu.Lock()
	defer c.a.mu.Unlock()
	if t := c.a.get(id); t != nil {
		return t.dialog, t.msg
	}
	return "", ""
}

func (c control) Settle(ctx context.Context, id int) {
	sleep := func(d time.Duration) bool {
		select {
		case <-time.After(d):
			return true
		case <-ctx.Done():
			return false
		}
	}
	if !sleep(120 * time.Millisecond) {
		return
	}
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); {
		c.a.mu.Lock()
		t := c.a.get(id)
		wait := t != nil && t.Loading && t.Err == "" && t.dialog == ""
		c.a.mu.Unlock()
		if !wait {
			break
		}
		if !sleep(60 * time.Millisecond) {
			return
		}
	}
	if k, _ := c.Dialog(id); k == "" {
		cctx, cancel := context.WithTimeout(ctx, 11*time.Second)
		defer cancel()
		c.Call(cctx, id, 0, "settle", map[string]any{}, nil)
	}
}

func (c control) Call(ctx context.Context, id, frame int, fn string, args, out any) error {
	c.a.mu.Lock()
	t := c.a.get(id)
	failed := ""
	if t != nil {
		failed = t.Err
		if t.container == 0 && t.URL != "" && failed == "" { // reopened from last time, not loaded yet
			c.a.navigate(t, t.URL)
			c.a.mu.Unlock()
			return errors.New("that tab was asleep and is loading now; try again")
		}
	}
	c.a.mu.Unlock()
	if failed != "" {
		return fmt.Errorf("the page failed to load: %s", failed)
	}
	if _, ok := ctx.Deadline(); !ok { // a hung page must not hang the agent
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
	}
	s, err := c.a.Host.Call(ctx, id, frame, fn, args)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("the page is not responding: %w", err)
		}
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal([]byte(s), out)
}
func (c control) Frames(ctx context.Context, id int) []int {
	f, _ := c.a.Host.Frames(ctx, id)
	return f
}
func (c control) Script(ctx context.Context, id int, js string) (string, error) {
	return c.a.Host.RunScript(ctx, id, js)
}
func (c control) Screenshot(ctx context.Context, id int) ([]byte, error) {
	return c.a.Host.Screenshot(ctx, id)
}
func (c control) Mouse(id int, x, y float64, n int) { c.a.Host.Mouse(id, x, y, n) }
func (c control) Key(id int, k string, m []string) bool {
	return c.a.Host.Key(id, k, m)
}
func (c control) AnswerDialog(id int, ok bool, text string) {
	c.a.Host.AnswerDialog(id, ok, text)
	for i := 0; i < 20; i++ { // until the page has moved on
		if k, _ := c.Dialog(id); k == "" {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
}
