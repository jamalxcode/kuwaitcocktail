// Package browser is the controller: tabs, the trusted UI's commands, and the
// privacy housekeeping. It is OS-independent.
package browser

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/bookmarks"
	"github.com/jamalxcode/kuwaitcocktail/internal/guard"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
	"github.com/jamalxcode/kuwaitcocktail/internal/start"
	"github.com/jamalxcode/kuwaitcocktail/internal/ui"
)

const keyName = "openrouter"

type tab struct {
	ID       int            `json:"id"`
	URL      string         `json:"url"`
	Title    string         `json:"title"`
	Site     string         `json:"site"` // for the interface: what its notes belong to
	Loading  bool           `json:"loading"`
	Progress float64        `json:"progress"`
	Back     bool           `json:"back"`
	Forward  bool           `json:"forward"`
	Secure   bool           `json:"secure"`
	Err      string         `json:"err"`
	Warn     *guard.Verdict `json:"warn"` // why it was stopped
	gone     string         // a name nobody has, as told once

	Term   string `json:"term"` // the computer, if this is a terminal
	Remote bool   `json:"remote"`

	Shows string `json:"shows"` // one of the browser's own pages: "loads" is the list of downloads

	Stay  bool `json:"stay"`  // keeps its place among several on screen
	Fit   bool `json:"fit"`   // made smaller until its whole width shows
	Muted bool `json:"muted"` // without sound
	Sound bool `json:"sound"` // plays some
	spot  int  // the place it keeps

	Once  bool   `json:"once"` // forget everything when this tab closes
	Group string `json:"group"`
	Win   int    `json:"-"`    // the window it is in
	Lang  string `json:"lang"` // translated into
	Doze  bool   `json:"doze"` // asleep, for the interface

	// For the key in the address bar.
	Entered bool     `json:"entered"` // signed in here, which is forgotten on quitting
	Kept    bool     `json:"kept"`    // stays signed in here
	Unsaved bool     `json:"unsaved"` // but it could not be written
	Ask     *stayAsk `json:"ask"`     // whether to stay signed in

	container   int // 0 until the first page is opened
	from        int // the jar it had before an update
	dialog, msg string
	web         string    // address of the web page on screen, which may still be the previous one
	typed       bool      // the user typed the address on its way
	linked      bool      // opened by a link
	asleep      bool      // its page is closed until someone looks
	front       bool      // the user asked for a site, not for one of its pages
	filled      bool      // its page is given the storage of kept sites
	heading     string    // the origin it is going to
	look        time.Time // when its storage is next worth reading
	left        *leftRoom // what its page stored before it was put to sleep
	snap        []byte    // how it looked then; only in memory
	seen        time.Time // last on screen
	video       string    // whose sponsors were looked up
	pending     bool      // URL is where the user or the AI is going, not yet where the tab is
	visit
	signs
	Pin bool `json:"pin"`
}

type App struct {
	Reads   []string // languages the user reads
	Host    platform.Host
	Store   *settings.Store
	Secrets platform.Secrets
	Ledger  *privacy.Ledger
	Agent   *agent.Agent
	Client  *agent.Client

	mu        sync.Mutex
	*window   // the one in use
	wins      map[int]*window
	nextWin   int
	inUse     atomic.Int32 // its number, readable without mu
	tabs      []*tab       // of all windows, in order
	behind    []*tab       // pages the AI reads out of sight; never shown, saved or counted
	nextTab   int
	nextBox   int
	closed    []string // addresses, for Reopen; memory only
	janitor   privacy.Janitor
	dirty     bool
	noBlock   bool // the content blocker failed to start
	floating  int  // the tab whose video is in a window of its own
	OnUIReady func()
	marks
	keeper
	terminals
	scores
	homepage string // what the My website button opens; "" until chosen
	habits   *start.Use
	lately   []recentPage // newest first
	out      outside
	news     news
	removing map[boxed]chan struct{} // sites whose cookies are being removed
	shield
	saver
	staying
	rooms    rooms
	icons    icons
	pdf      pdf
	turning  *translating
	freed    map[string]bool         // sites where copying was forced
	swapped  map[string]bool         // sites whose front page was changed to the user's language
	stories  []start.Story           // headlines on the start page
	briefing map[int]context.Context // windows a briefing is being written for
	life     life
	mic      mic
	madeMu   sync.Mutex
	made     made
	talk     talk
	loads    map[int]json.RawMessage // downloads of this session
	aiWin    int                     // the window the assistant's task began in
	aiGroup  string                  // where the tabs it opens go
	fetching bool                    // an update is being downloaded or installed
	ready    *download               // and can be installed
	mishaps  mishaps                 // for a problem report
	trying   context.CancelFunc      // ends the test of the AIs
	bookWas  string                  // the bookmarks before one was removed, for Undo
	tried    time.Time               // last automatic update check; used by the ticker only
}

func New(h platform.Host, st *settings.Store, sec platform.Secrets, api string) *App {
	a := &App{Host: h, Store: st, Secrets: sec, Ledger: &privacy.Ledger{}}
	a.Client = &agent.Client{API: api, HasKey: func() bool { return sec.Has(keyName) }, Key: func() (string, error) { return sec.Get(keyName) }, Ledger: a.Ledger}
	a.Agent = &agent.Agent{Browser: control{a}, Client: a.Client, Settings: st.Get, Done: a.taskDone, Emit: a.hear}
	a.Ledger.OnChange = func() { a.toUI("ledger", a.Ledger.List()) }
	a.wins, a.loads = map[int]*window{}, map[int]json.RawMessage{}
	a.addWindow()
	a.use(1)
	a.tabs = []*tab{{ID: 1, Win: 1}}
	a.active, a.nextTab = 1, 1
	a.Client.Limit = func() float64 { return st.Get().MonthLimit }
	a.Client.Local = func() string {
		if s := st.Get(); s.LocalAI {
			return s.LocalURL
		}
		return ""
	}
	a.freed, a.swapped = map[string]bool{}, map[string]bool{}
	a.openBook()
	a.openKeeper()
	a.openIcons()
	a.openShield()
	a.openComputers()
	a.openMemos()
	a.openResults()
	a.openHome()
	a.openStart()
	a.openNews()
	a.openRecent()
	a.openChats()
	return a
}

func (a *App) Run() {
	go sweepMedia()
	go func() {
		for range time.Tick(20 * time.Second) {
			a.Sweep(time.Now())
			a.watchSignIns(context.Background())
			a.keepRooms()
			a.FindStuck(context.Background())
			a.Doze(time.Now())
			a.Book.Clean()
			a.remind()
			if a.updateDue(time.Now()) {
				go a.checkUpdate(true)
			}
			if a.listsDue(time.Now()) {
				go a.refresh(false)
			}
		}
	}()
	if a.failing() {
		return
	}
	a.Host.Run(ui.HTML(), blockRules(), a.onEvent)
}

func (a *App) toUI(fn string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	js := "kc." + fn + "(" + string(b) + ")"
	if slices.Contains(here, fn) {
		a.Host.EvalIn(int(a.inUse.Load()), js)
	} else {
		a.Host.EvalUI(js)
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
		type state struct {
			win  int
			data map[string]any
		}
		var all []state
		for _, w := range a.wins {
			l := a.tabsOf(w)
			tabs := make([]tab, len(l))
			for i, t := range l {
				tabs[i] = *t
				tabs[i].Doze, tabs[i].Site = t.asleep, privacy.Site(cmp.Or(t.web, t.URL))
				kept := a.stays[privacy.Site(t.web)] != nil
				tabs[i].Entered, tabs[i].Kept, tabs[i].Unsaved = a.entered[t.container] && !t.Once && !kept, kept && !t.Once, kept && a.unsaved
			}
			views, edges := a.laidOut(w)
			all = append(all, state{w.id, map[string]any{"big": a.isBig(w), "edges": edges, "tabs": tabs, "active": w.active, "mark": a.mark(a.get(w.active)), "panes": views, "windows": len(a.wins)}})
		}
		var names []string
		at := 0
		for i, t := range a.mine() {
			name := t.Title
			if name == "" {
				name = "New Tab"
				if s := privacy.Site(t.URL); s != "" {
					name = s
				}
			}
			names = append(names, name)
			if t.ID == a.active {
				at = i
			}
		}
		a.mu.Unlock()
		a.Host.SetTabs(names, at)
		for _, x := range all {
			a.toWin(x.win, "tabs", x.data)
		}
	})
}

func (a *App) get(id int) *tab {
	for _, t := range a.tabs {
		if t.ID == id {
			return t
		}
	}
	for _, t := range a.behind {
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
	t.Shows = ""
	if t.container == 0 {
		// A new tab on a site that is already open shares its session, so the user
		// stays signed in; any other site starts with an empty cookie jar.
		site := privacy.Site(url)
		for _, o := range a.tabs {
			if !slices.Contains(a.behind, t) && o.container != 0 && o.Once == t.Once && privacy.Site(o.URL) == site {
				t.container = o.container
				break
			}
		}
		if t.container == 0 && t.from == 0 && !t.Once && !slices.Contains(a.behind, t) { // a tab from before an update may have a session there
			for _, o := range a.tabs {
				if o != t && a.moved[o.from] != nil && o.container == 0 && privacy.Site(o.URL) == site {
					t.from = o.from
					break
				}
			}
		}
		c := a.luggageOf(t)
		if t.container == 0 && c != nil {
			t.container = c.box
		}
		if t.container == 0 {
			a.nextBox++
			t.container, fresh = a.nextBox, true
			if c != nil {
				c.box = t.container
				if c.Entered {
					a.entered[t.container] = true
				}
			}
		}
		s := a.Store.Get()
		a.Host.OpenTab(t.ID, t.container, s.BlockTrackers, s.FraudWarnings)
		a.furnish(t)
	} else if t.asleep {
		s := a.Store.Get()
		a.Host.OpenTab(t.ID, t.container, s.BlockTrackers, s.FraudWarnings)
		t.asleep, t.filled, t.left = false, false, nil
		a.furnish(t)
	}
	t.URL, t.Err, t.Warn, t.Loading, t.Title, t.pending = url, "", nil, true, "", true
	t.front = isFront(url)
	if fresh && !t.Once && (len(a.stays) > 0 || a.luggageOf(t) != nil) && !slices.Contains(a.behind, t) {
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
		a.winOf(t).active = t.ID
	}
	a.navigate(t, url)
	a.show()
	return t
}

func (a *App) insert(t *tab, after int) {
	t.Win = a.window.id
	for i, o := range a.tabs {
		if o.ID == after {
			t.Win = o.Win
			if t.Group == "" && i+1 < len(a.tabs) && a.tabs[i+1].Win == o.Win && a.tabs[i+1].Group == o.Group {
				t.Group = o.Group // opened inside a group
			}
			a.tabs = append(a.tabs[:i+1], append([]*tab{t}, a.tabs[i+1:]...)...)
			if o.Pin {
				a.gather()
			}
			return
		}
	}
	a.tabs = append(a.tabs, t)
}

func (a *App) closeTab(id int) {
	for i, t := range a.behind {
		if t.ID == id {
			a.behind = slices.Delete(a.behind, i, i+1)
			if t.container != 0 {
				a.Host.CloseTab(id)
				a.dropUnused(t.container)
			}
			return
		}
	}
	for i, t := range a.tabs {
		if t.ID != id {
			continue
		}
		a.closeTerm(id)
		if a.floating == id {
			a.floating = 0
			a.toUI("floating", false)
		}
		if a.playing != nil && a.playing.tab == id {
			go a.endCapture(true)
		}
		if a.rec != nil && a.rec.tab == id {
			go a.stopRecording("")
		}
		w := a.wins[t.Win]
		at := slices.Index(a.tabsOf(a.winOf(t)), t)
		a.tabs = append(a.tabs[:i:i], a.tabs[i+1:]...)
		if t.URL != "" && !t.Once && !t.own() { // also one from last time that was never loaded
			a.closed = append(a.closed, t.URL)
			if len(a.closed) > 50 {
				a.closed = a.closed[1:]
			}
			if slices.ContainsFunc(a.lately, func(p recentPage) bool { return p.URL == t.URL }) { // only what was looked at
				a.remember(t, true)
			}
		}
		if t.container != 0 {
			a.Host.CloseTab(id)
			if !t.Once {
				a.leaving(t)
			}
			a.passOn(t)
			if !a.dropUnused(t.container) && t.Once {
				a.clean(t.container, t.sites)
			}
		}
		if w == nil { // its window is gone
			return
		}
		if len(a.tabsOf(w)) == 0 {
			if len(a.wins) > 1 {
				a.winClosed(w.id)
				a.Host.CloseWindow(w.id)
				return
			}
			a.nextTab++
			a.tabs = append(a.tabs, &tab{ID: a.nextTab, Win: w.id})
		}
		a.refill(w, id, at)
		a.show()
		return
	}
}

// dropUnused discards a cookie jar no tab uses and reports whether it did.
func (a *App) dropUnused(box int) bool {
	for _, t := range append(a.tabs[:len(a.tabs):len(a.tabs)], a.behind...) {
		if t.container == box {
			return false
		}
	}
	a.unclaimed()
	a.janitor.Forget(box)
	delete(a.entered, box)
	delete(a.public, box)
	delete(a.rooms.put, box)
	a.drop(box)
	return true
}

// Sweep removes cookies and storage of sites no tab is on any more.
func (a *App) Sweep(now time.Time) {
	a.mu.Lock()
	a.ageRecent(now)
	open := a.inBoxes()
	a.mu.Unlock()
	grace := time.Duration(a.Store.Get().CookieMinutes) * time.Minute
	for box := range open {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		stored, err := a.Host.ContainerSites(ctx, box)
		if err == nil {
			a.mu.Lock() // asking took a moment: what counts is where the tabs are now
			gone := slices.DeleteFunc(a.janitor.Expired(box, stored, a.inBoxes()[box], now, grace), func(s string) bool { return a.stays[privacy.Site(s)] != nil })
			done := a.removes(box, gone)
			a.mu.Unlock()
			if len(gone) > 0 {
				a.Host.RemoveSites(ctx, box, gone)
			}
			done()
		}
		a.mu.Lock()
		kept := a.inJar(a.inBoxes()[box])
		a.mu.Unlock()
		for _, s := range kept {
			a.capture(ctx, box, s)
		}
		cancel()
	}
}

// inBoxes lists the sites that tabs are on, by container. Call with mu held.
func (a *App) inBoxes() map[int][]string {
	open := map[int][]string{}
	for _, t := range a.tabs {
		if t.container != 0 {
			open[t.container] = append(open[t.container], privacy.Site(t.URL), privacy.Site(t.web))
		}
	}
	return open
}

type boxed struct {
	box  int
	site string
}

// removes notes the sites being cleaned until done is called, so that a page opened
// right then waits and does not lose what it stores. Call with mu held, done without.
func (a *App) removes(box int, sites []string) (done func()) {
	c := make(chan struct{})
	if a.removing == nil {
		a.removing = map[boxed]chan struct{}{}
	}
	for _, s := range sites {
		a.removing[boxed{box, privacy.Site(s)}] = c
	}
	return func() {
		a.mu.Lock()
		maps.DeleteFunc(a.removing, func(_ boxed, v chan struct{}) bool { return v == c })
		a.mu.Unlock()
		close(c)
	}
}

// visiting tells that a tab is on its way to a site: its cookies are not removed any more,
// and if that is under way, it waits. It must not hold mu.
func (a *App) visiting(id int, url string) {
	a.mu.Lock()
	var c chan struct{}
	if t := a.get(id); t != nil && t.container != 0 {
		if s := privacy.Site(url); s != "" {
			a.janitor.Touch(t.container, s, time.Now())
			c = a.removing[boxed{t.container, s}]
		}
	}
	a.mu.Unlock()
	if c != nil {
		select {
		case <-c:
		case <-time.After(3 * time.Second):
		}
	}
}

// Erase forgets everything from this session.
func (a *App) Erase() {
	a.life.end()
	a.dropMic(0)
	a.dropMade()
	a.Agent.Reset()
	a.dropChats()
	a.mu.Lock()
	a.dropMedia()
	for _, t := range append(a.tabs[:len(a.tabs):len(a.tabs)], a.behind...) {
		a.closeTerm(t.ID)
		if t.container != 0 {
			a.Host.CloseTab(t.ID)
		}
	}
	for i := 1; i <= a.nextBox; i++ {
		a.Host.DropContainer(i)
	}
	a.nextTab++
	a.behind = nil
	for id := range a.wins {
		if id != a.window.id {
			delete(a.wins, id)
			a.Host.CloseWindow(id)
		}
	}
	a.tabs, a.closed, a.janitor = []*tab{{ID: a.nextTab, Win: a.window.id}}, nil, privacy.Janitor{}
	clear(a.loads)
	a.active, a.overlay = a.nextTab, false
	a.aiWin, a.aiGroup = 0, ""
	clear(a.stays)
	clear(a.public)
	clear(a.last)
	clear(a.moved)
	clear(a.entered)
	a.acc = newAccounts()
	clear(a.signing)
	clear(a.again)
	clear(a.not)
	a.saveNot()
	a.Secrets.Set(carryName, "")
	a.saveStays()
	a.dropIcons("")
	clear(a.rooms.kept)
	clear(a.rooms.dbs)
	clear(a.rooms.put)
	a.saveRooms()
	a.pdf = pdf{}
	clear(a.freed)
	a.bookWas = ""
	for _, h := range a.traps.Allowed() {
		a.traps.Disallow(h)
	}
	a.traps.Forget()
	clear(a.new)
	a.forgetRecent(func(recentPage) bool { return true })
	a.stopNews()
	a.news = news{round: a.news.round}
	a.saveNews()
	a.window.clips, a.window.pictures = nil, nil
	a.saveShield()
	a.show()
	a.mu.Unlock()
	a.Ledger.Clear()
	a.mishaps.clear()
	a.Book.ForgetVisits()
	a.habits.Forget()
	a.saveStart()
	go a.sendStart()
	a.sendBook()
	a.Store.Update(func(s *settings.Settings) { // pinned AIs are a setting, the rest a trace of use
		s.AIs = slices.DeleteFunc(s.AIs, func(x settings.AI) bool { return !x.Pin })
	})
	a.sendSettings()
	a.toUI("erased", nil)
}

func (a *App) onEvent(e platform.Event) {
	a.noteTrouble(e)
	switch e.Kind {
	case platform.EvUI:
		a.handle(e.Tab, e.Data)
		return
	case platform.EvMenu:
		a.mu.Lock()
		a.use(e.Tab)
		a.mu.Unlock()
		a.menu(e.Data)
		return
	case platform.EvWinFront:
		a.mu.Lock()
		a.use(e.Tab)
		a.push()
		a.mu.Unlock()
		return
	case platform.EvQuit:
		go func() {
			a.lastSave()
			a.Host.Leave()
		}()
		return
	case platform.EvWinClose:
		a.mu.Lock()
		a.winClosed(e.Tab)
		a.mu.Unlock()
		return
	case platform.EvSelect:
		go a.aboutSelection(e.Tab, e.Data)
		return
	case platform.EvGone:
		go a.remove(e.Tab, e.Data)
		return
	case platform.EvClip:
		go a.saveClip(e.Tab, e.Data)
		return
	case platform.EvNoBlock:
		a.mu.Lock()
		a.noBlock = true
		a.mu.Unlock()
		return
	case platform.EvDownload:
		a.loading(e.Data)
		return
	case platform.EvGate:
		a.gate(e)
		return
	case platform.EvFloat:
		a.floated(e.Tab, e.Data)
		return
	case platform.EvRecEnd:
		go a.stopRecording(e.Data)
		return
	case platform.EvMagnet:
		a.mu.Lock()
		t := a.get(e.Tab)
		if t != nil && slices.Contains(a.behind, t) {
			t = nil // what the AI reads out of sight starts nothing
		}
		a.mu.Unlock()
		if t != nil {
			a.offerMagnet(t.Win, e.Data)
		}
		return
	case platform.EvRisk:
		a.risk(e)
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
		t := &tab{ID: e.Tab, container: p.Container, Loading: true, Once: from.Once, web: from.web, linked: true}
		if slices.Contains(a.behind, from) {
			a.behind = append(a.behind, t)
			return
		}
		a.insert(t, p.Opener)
		a.winOf(t).active = e.Tab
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
		a.settled(t)
		a.look(t)
		a.push()
	case platform.EvCommit:
		if t.Warn != nil && e.Data == "about:blank" { // emptied on purpose
			return
		}
		t.pending, t.URL = false, e.Data
		if privacy.Site(e.Data) != "" { // about:blank and blob: pages belong to the one before
			t.web, t.Lang = e.Data, ""
			a.arrived(t)
			a.movedIn(t, e.Data)
			a.loosen(t)
			a.conceal(t, "")
			t.video, t.signs = "", signs{}
		}
		a.push()
		if t.Err != "" {
			t.Err, t.Warn = "", nil
			a.show()
		}
	case platform.EvHalt: // stopped, or it became a download
		if t.pending && t.web != "" && t.Err == "" {
			t.pending, t.URL = false, t.web
			a.push()
		}
	case platform.EvPass:
		a.password(t, e.Data)
		if !t.Login {
			t.Login = true
			a.push()
		}
	case platform.EvScam:
		a.fake(t)
	case platform.EvPopBlock:
		a.toWin(t.Win, "notice", tip("good shield", "A pop-up from "+privacy.Site(t.web)+" was stopped"))
	case platform.EvSkipped:
		a.toWin(t.Win, "notice", tip("good fwd", "Skipped a sponsor. Go back to watch it"))
	case platform.EvPicked:
		a.picked(t, e.Data)
	case platform.EvNoCopy:
		if !t.Locked && !a.Store.Get().FreeCopy && !a.freed[privacy.Site(t.web)] && !slices.Contains(a.behind, t) {
			t.Locked = true
			a.push()
		}
	case platform.EvPlayed:
		a.played(t.ID, e.Data)
	case platform.EvGave:
		go a.gave(t.ID)
	case platform.EvSignIn:
		delete(a.public, t.container)
		if host, ok := strings.CutPrefix(e.Data, "password:"); ok {
			a.typedPassword(t, host)
		}
		if !a.entered[t.container] {
			a.entered[t.container] = true
			a.push()
		}
	case platform.EvNewTab:
		var n struct {
			URL   string
			Front bool
		}
		json.Unmarshal([]byte(e.Data), &n)
		a.openIn(n.URL, n.Front, t.ID, t.Once).linked = true
	case platform.EvClosed:
		a.closeTab(t.ID)
	case platform.EvFail:
		var f struct{ URL, Error string }
		json.Unmarshal([]byte(e.Data), &f)
		if t.Warn != nil {
			return
		}
		t.Err, t.Loading, t.pending = f.Error, false, false
		if f.URL != "" {
			t.URL = f.URL
		}
		a.show()
	case platform.EvFront:
		if w := a.winOf(t); slices.Contains(w.panes, t.ID) && !w.overlay {
			w.active = t.ID
			a.show()
		}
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
	if cmd == "older" || cmd == "fillPass" {
		a.mu.Lock()
		win := a.window.id
		a.mu.Unlock()
		if cmd == "older" {
			go a.older(win)
		} else {
			go a.fillPassword(win)
		}
		return
	}
	if what, ok := strings.CutPrefix(cmd, "sel:"); ok {
		a.mu.Lock()
		id := a.active
		a.mu.Unlock()
		go a.aboutSelection(id, what)
		return
	}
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
	if id := map[string]string{"terminal": "term", "window": "window", "reopen": "undo", "zoomin": "in", "zoomout": "out", "print": "print"}[cmd]; id != "" {
		a.toUI("used", id)
	}
	idx, l := 0, a.mine()
	for i, t := range l {
		if t.ID == a.active {
			idx = i
		}
	}
	pick := func(i int) { a.active = l[i].ID; a.overlay = false; a.toUI("closePanels", nil); a.show() }
	n := len(l)
	switch cmd {
	case "new":
		a.overlay = false
		a.toUI("closePanels", nil)
		a.open("", true, 0)
		a.toUI("menu", "location")
	case "window":
		a.newWindow(nil)
	case "close":
		if !a.holdsTerm(a.active) {
			a.chime("close")
			a.closeTab(a.active)
		}
	case "terminal":
		if _, err := a.openTerm("", false); err != nil {
			a.toUI("notice", tip("bad", err.Error()))
		}
	case "reopen":
		a.reopen()
	case "web":
		a.toUI("closePanels", nil)
		a.overlay = false
		a.web()
	case "home":
		a.overlay = false
		a.toUI("closePanels", nil)
		a.home()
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
		if s, ok := strings.CutPrefix(cmd, "pick"); ok {
			if i, err := strconv.Atoi(s); err == nil && i >= 0 && i < n {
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
	if t.Warn != nil && cmd == "back" {
		a.retreat(t)
		return nil
	}
	if t.Err != "" && cmd == "back" {
		t.Err = ""
		a.show()
		return nil
	}
	if strings.HasPrefix(cmd, "zoom") {
		t.Fit = false // the user chose a size
		a.push()
	}
	a.Host.Command(id, cmd)
	return nil
}

func (a *App) sendSettings() {
	a.toUI("settings", map[string]any{"s": a.Store.Get(), "slots": settings.Slots, "version": Version})
}

// HandleUI runs a command from the trusted UI.
func (a *App) HandleUI(raw string) { a.handle(0, raw) }

// passive messages come from windows by themselves; any other means the user is there.
var passive = []string{"layout", "popover", "note", "ready", "termAck", "termSize", "termText", "estimate", "uiError", "kept", "peek", "memoSet"}

func (a *App) handle(win int, raw string) {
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
	a.mu.Lock()
	if a.wins[win] == nil {
		win = a.window.id
	} else if !slices.Contains(passive, c.Cmd) {
		a.use(win)
	}
	w := a.wins[win]
	a.mu.Unlock()
	if a.signCommand(win, c.Cmd, c.Tab, c.ID, c.Text) || a.extraCommand(win, c.Cmd, c.ID) || a.docCommand(win, c.Cmd, c.Text, c.Value) || a.helpCommand(win, c.Cmd, c.Text, c.Value) || a.chatCommand(c.Cmd, c.ID, c.Text, c.On, c.Value) || a.backupCommand(c.Cmd, c.Text, c.Value) || a.startCommand(win, c.Cmd, c.Text, c.On, c.Value) || a.termCommand(c.Cmd, c.Tab, c.ID, c.Text, c.Value) || a.makeCommand(win, c.Cmd, c.ID, c.Text, c.Value) || a.mediaCommand(win, c.Cmd, c.ID, c.Text, c.On) || a.loadsCommand(c.Cmd, c.Text, c.ID) || a.torrentCommand(win, c.Cmd, c.Text) || a.memoCommand(c.Cmd, c.ID, c.Text, c.On, c.Value) {
		return
	}
	switch c.Cmd {
	// These talk to the agent or the network and must not hold the tab lock.
	case "stop":
		a.Agent.Stop()
		return
	case "reset":
		a.newChat()
		return
	case "answer":
		a.Agent.Answer(c.ID, c.Text)
		return
	case "erase":
		a.Erase()
		return
	case "fillPass":
		go a.fillPassword(win)
		return
	case "older":
		go a.older(win)
		return
	case "ready":
		a.started()
		a.sendSettings()
		a.sendUpdate()
		a.replay(win)
		a.ruleOnce.Do(func() {
			ready := make(chan struct{})
			a.mu.Lock()
			a.adsReady = ready
			a.mu.Unlock()
			go func() {
				for _, n := range []string{"home", "easyads", "easyhide", "bannerblock", "bannerhide"} {
					a.rule(n)
				}
				close(ready)
				for _, n := range []string{"own", "threats", "ads"} {
					a.rule(n)
				}
			}()
		})
		go a.sendKeyState("")
		a.sendIcons()
		if a.OnUIReady != nil {
			a.OnUIReady()
		}
	case "models":
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
			defer cancel()
			m, err := a.Client.Models(ctx)
			msg := ""
			if s := a.Store.Get(); s.LocalAI {
				l, lerr := a.Client.LocalModels(ctx, s.LocalURL)
				m = append(l, m...)
				if len(l) > 0 { // enough to choose from
					err = nil
				} else if lerr != nil && len(m) > 0 {
					a.toWin(win, "notice", tip("bad", "AIs on this Mac: "+lerr.Error()))
				}
			}
			if err != nil {
				msg = err.Error()
			}
			a.toUI("models", map[string]any{"models": m, "error": msg})
		}()
		return
	case "localFind":
		go a.findLocal(c.Text)
		return
	case "key":
		go a.setKey(strings.TrimSpace(c.Text))
		return
	case "ledgerBody":
		a.toUI("ledgerBody", map[string]any{"id": c.ID, "body": a.Ledger.Body(c.ID)})
		return
	case "ledgerFind":
		a.toUI("ledgerFound", map[string]any{"text": c.Text, "ids": a.Ledger.Find(c.Text)})
		return
	case "site":
		go a.siteReport()
		return
	case "update":
		go a.checkUpdate(false)
		return
	case "updateGet":
		go a.fetchUpdate()
		return
	case "updateInstall":
		go a.installUpdate()
		return
	case "rate":
		a.mu.Lock()
		a.rate(c.ID, c.On)
		a.mu.Unlock()
		return
	case "resultsClear":
		a.mu.Lock()
		a.results = agent.Results{}
		a.saveResults()
		a.mu.Unlock()
		return
	case "bookDelete": // also the way out when the saved file cannot be opened
		a.deleteBook()
		return
	case "settings":
		was := a.Store.Get()
		if err := a.Store.Update(func(s *settings.Settings) { json.Unmarshal(c.Value, s) }); err != nil {
			a.toUI("notice", tip("bad", "Settings could not be saved: "+err.Error()))
		}
		a.settingsChanged(was)
		a.mu.Lock()
		a.next() // more may go at once now
		a.mu.Unlock()
		return
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	t := a.get(c.Tab)
	if t == nil {
		t = a.get(a.active)
	}
	if t == nil || a.shieldCommand(t, c.Cmd, c.Text) || a.groupCommand(t, c.Cmd, c.Text, text(c.Value)) || a.paneCommand(t, c.Cmd, c.ID, c.Value) {
		return
	}
	switch c.Cmd {
	case "ready":
		w.shown = ""
		a.show()
		for _, o := range a.wins { // the other windows of last time
			if o.waiting {
				o.waiting = false
				a.Host.OpenWindow(o.id)
			}
		}
		for _, d := range a.loads {
			a.toWin(win, "download", d)
		}
		a.sendHome()
		go a.sendBook()
		go a.remind()
		a.sendShield()
		a.toUI("computers", map[string]any{"list": a.computers})
		a.sendMemos()
		a.toUI("results", map[string]any{"results": a.results, "tips": a.tips()})
	case "layout":
		var i platform.Insets
		if json.Unmarshal(c.Value, &i) == nil {
			a.Host.SetInsets(win, i)
		}
	case "popover": // an area of the page where the UI shows through
		var r platform.Rect
		json.Unmarshal(c.Value, &r)
		w.popover = r.W > 0 && !r.Light
		a.Host.SetPopover(win, r)
	case "note": // where a message shows through the page
		var r platform.Rect
		json.Unmarshal(c.Value, &r)
		a.Host.SetNote(win, r)
	case "window":
		a.newWindow(nil)
	case "loadsClear":
		for id, d := range a.loads {
			if !underway(d) {
				delete(a.loads, id)
			}
		}
		a.toUI("loadsCleared", nil)
	case "overlay":
		a.overlay = c.On
		a.show()
	case "go":
		if t.own() { // a terminal keeps its tab, and so do the downloads
			a.open(Resolve(c.Text, a.Store.Get().Search), true, t.ID)
			return
		}
		t.typed, t.linked = c.On, false
		delete(a.signing, t.ID) // somewhere else now
		a.navigate(t, Resolve(c.Text, a.Store.Get().Search))
		delete(a.public, t.container) // the user is using this tab now
	case "beside": // a click with the command key
		if c.Text != "" {
			a.openIn(Resolve(c.Text, a.Store.Get().Search), c.On, t.ID, t.Once)
		}
	case "loads":
		a.openLoads(true)
	case "open":
		if l := strings.ToLower(c.Text); strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") {
			a.open(c.Text, true, a.active)
		}
	case "new":
		a.open("", true, 0)
	case "close":
		if !a.holdsTerm(c.Tab) {
			a.chime("close")
			a.closeTab(c.Tab)
		}
	case "activate":
		if a.get(c.Tab) != nil {
			a.active = c.Tab
			a.show()
		}
	case "move":
		var to int
		json.Unmarshal(c.Value, &to)
		a.move(t, to)
		a.sortPanes()
		a.show()
	case "arrange":
		if slices.Contains(arrangements, c.Text) {
			a.arrangeAll(c.Text)
		}
	case "tile":
		a.tile(a.Store.Get().TabLayout)
	case "home":
		a.home()
	case "web":
		a.web()
	case "setHome":
		a.setHome(c.Text)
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

func text(v json.RawMessage) (s string) { json.Unmarshal(v, &s); return }

// findLocal looks for an AI program on this Mac, at the address given or the usual ones.
func (a *App) findLocal(addr string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	places := agent.LocalPlaces
	if strings.TrimSpace(addr) != "" {
		places = []string{addr}
	}
	var first error
	for _, p := range places {
		l, err := a.Client.LocalModels(ctx, p)
		if err == nil {
			p, _ = agent.LocalAddress(p)
			a.Store.Update(func(s *settings.Settings) { s.LocalAI, s.LocalURL = true, p })
			a.sendSettings()
			a.toUI("local", map[string]any{"found": len(l)})
			return
		}
		if first == nil {
			first = err
		}
	}
	msg := first.Error()
	if len(places) > 1 {
		msg = "No AI program answered. Install Ollama or LM Studio, get a model in it, and leave it running"
	}
	a.toUI("local", map[string]any{"error": msg})
}

// loading keeps the download list for windows opened later. Memory only.
// own tells whether the browser itself draws what is in the tab.
func (t *tab) own() bool { return t.Term != "" || t.Shows != "" }

// openLoads shows the downloads in a tab of their own, one for each window. Call with mu held.
func (a *App) openLoads(front bool) {
	l := a.mine()
	i := slices.IndexFunc(l, func(t *tab) bool { return t.Shows == "loads" })
	var t *tab
	if i >= 0 {
		t = l[i]
	} else {
		a.nextTab++
		t = &tab{ID: a.nextTab, Shows: "loads", Title: "Downloads"}
		a.insert(t, a.active)
	}
	if front {
		a.active, a.overlay = t.ID, false
		a.toWin(a.window.id, "closePanels", nil)
	}
	a.show()
}

func (a *App) loading(data string) {
	var d struct {
		ID    int
		Name  string
		State string
		Again bool
	}
	json.Unmarshal([]byte(data), &d)
	busy, _ := a.Agent.Busy()
	a.mu.Lock()
	j := a.jobs[d.ID]
	if j == nil && d.State == "waiting" { // WebKit's own
		a.haveJobs()
		j = &job{id: d.ID, path: d.Name, native: true, again: d.Again}
		j.reset()
		a.jobs[d.ID] = j
		a.count()
	}
	if j != nil && (j.gone || d.State == "going" && (j.over || j.state != "" && j.state != "going")) { // came late
		if j.native && !underway(json.RawMessage(data)) {
			a.over(d.ID)
		}
		a.mu.Unlock()
		return
	}
	if j != nil && j.state != "" { // what can be done with it
		var m map[string]any
		json.Unmarshal([]byte(data), &m)
		m["pause"], m["again"] = !j.film, j.again
		b, _ := json.Marshal(m)
		data = string(b)
	}
	if a.loads[d.ID] == nil && underway(json.RawMessage(data)) && a.Store.Get().LoadsTab {
		first := !slices.ContainsFunc(slices.Collect(maps.Values(a.loads)), underway)
		film := j != nil && j.film           // saved as it plays, so its page stays on screen
		a.openLoads(first && !busy && !film) // nor does a second one, or one while the AI works, take the user away
	}
	if d.State == "done" && !strings.Contains(string(a.loads[d.ID]), `"state":"done"`) {
		a.chime("done")
	}
	a.loads[d.ID] = json.RawMessage(data)
	a.toUI("download", json.RawMessage(data))
	if j != nil && j.native {
		if d.State == "waiting" {
			a.next()
		} else if !underway(json.RawMessage(data)) {
			a.over(d.ID)
		}
	}
	a.mu.Unlock()
}

// underway tells whether a download in the list has not ended.
func underway(d json.RawMessage) bool {
	var s struct{ State string }
	json.Unmarshal(d, &s)
	return s.State == "going" || s.State == "waiting" || s.State == "paused"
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
	if k != "" {
		a.balance()
	}
}

// balance shows what was spent this month and what is left. It is asked for after
// a task and when a key is saved, never at other times.
func (a *App) balance() {
	if !a.Secrets.Has(keyName) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if m, err := a.Client.Balance(ctx); err == nil {
		a.toUI("money", m)
	}
}

// siteReport tells the user who the current page talks to and what it stored.
func (a *App) siteReport() {
	a.mu.Lock()
	t := *a.get(a.active)
	stay := a.stays[privacy.Site(t.URL)] != nil
	lifted := a.eased(t.URL)
	gone := len(a.gone[privacy.Site(t.URL)])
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
	a.toUI("site", map[string]any{"site": site, "stay": stay, "third": third, "stored": stored, "minutes": a.Store.Get().CookieMinutes,
		"ads": strings.Contains(lifted, "a"), "banners": strings.Contains(lifted, "c"), "plain": strings.Contains(lifted, "n"), "gone": gone})
}

// control is the agent's view of the browser.
type control struct{ a *App }

func (c control) Tabs() (out []agent.Tab) {
	a, block := c.a, c.a.Store.Get().BlockTrackers
	c.a.mu.Lock()
	defer c.a.mu.Unlock()
	for i, t := range append(c.a.tabs[:len(c.a.tabs):len(c.a.tabs)], c.a.behind...) {
		url := t.URL
		if t.web != "" && t.Err == "" { // what is really on screen decides about consent
			url = t.web
		}
		// A kept sign-in could show in a frame if third-party cookies are allowed.
		public := a.public[t.container] && a.stays[privacy.Site(url)] == nil && (block || len(a.stays) == 0)
		out = append(out, agent.Tab{ID: t.ID, URL: url, Once: t.Once, Public: public, Title: t.Title, Loading: t.Loading, Active: t.ID == c.a.active, Hidden: i >= len(c.a.tabs), Term: t.Term, Remote: t.Remote})
	}
	return
}
func (c control) Open(url string, hidden bool) int {
	c.a.mu.Lock()
	defer c.a.mu.Unlock()
	if hidden {
		c.a.nextTab++
		t := &tab{ID: c.a.nextTab}
		c.a.behind = append(c.a.behind, t)
		if len(c.a.behind) > 8 { // enough for one task
			c.a.closeTab(c.a.behind[0].ID)
		}
		c.a.navigate(t, url)
		if t.container != 0 {
			c.a.public[t.container] = true
		}
		return t.ID
	}
	var t *tab
	c.a.in(c.a.wins[c.a.aiWin], func() {
		after := c.a.active
		for _, o := range c.a.mine() { // next to what it opened before
			if c.a.aiGroup != "" && o.Group == c.a.aiGroup {
				after = o.ID
			}
		}
		t = c.a.open(url, true, after)
	})
	if c.a.aiGroup != "" {
		t.Group = c.a.aiGroup
		c.a.gather()
		c.a.push()
	}
	alone := c.a.luggageOf(t) == nil // in a new cookie jar, so signed out everywhere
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
	t := c.a.get(id)
	if t == nil {
		return errors.New("that tab is closed")
	}
	if i := slices.Index(c.a.behind, t); i >= 0 { // bring it out
		c.a.behind = slices.Delete(c.a.behind, i, i+1)
		c.a.in(c.a.wins[c.a.aiWin], func() { c.a.insert(t, c.a.active) })
	}
	c.a.winOf(t).active = id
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
	return t != nil && c.a.winOf(t).active == id && !c.a.winOf(t).overlay && !c.a.winOf(t).popover && t.Err == "" && t.container != 0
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
		if t.asleep {
			a := c.a
			a.wake(t)
			a.mu.Unlock()
			return errors.New("that tab was asleep and is loading now; try again")
		}
		t.seen = time.Now()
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
	if frame == 0 && (fn == "snapshot" || fn == "article") {
		s = c.a.withPDF(ctx, id, s)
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

// settingsChanged does what new settings ask for. It must not hold mu.
func (a *App) settingsChanged(was settings.Settings) {
	if !was.Sounds {
		a.chime("pin") // so that turning them on lets one be heard
	}
	a.sendSettings()
	go a.listsChanged(was)
	if !a.Store.Get().AutoBookmarks {
		a.Book.ForgetVisits()
	}
	if was.LearnUse && !a.Store.Get().LearnUse {
		a.habits.Forget()
		a.saveStart()
	}
	a.mu.Lock()
	if now := a.Store.Get(); was.News != now.News || was.StartStill["keep"] != now.StartStill["keep"] {
		a.saveNews()
	}
	if now := a.Store.Get(); !now.News && was.News || now.StartStill["pics"] && !was.StartStill["pics"] && !a.news.busy {
		a.stopNews()
	}
	if was.KeepRecent != a.Store.Get().KeepRecent {
		a.saveRecent()
	}
	a.keepTabs()
	if how := a.Store.Get().SiteIcons; how != was.SiteIcons {
		if clear(a.icons.tried); how == "off" {
			a.dropIcons("")
		}
	}
	a.mu.Unlock()
}
