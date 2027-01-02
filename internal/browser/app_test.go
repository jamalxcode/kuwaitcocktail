package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/media"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

type host struct {
	loads []string // what was asked of WebKit’s downloads
	platform.Host
	opened    int
	removed   chan string
	jar       map[int][]platform.Cookie
	gone      []string
	menu      []string
	saved     []string
	wins      []int
	answers   []string
	rules     map[string]string
	folder    string
	capturing bool
	tiled     []platform.View
	kept      string
	left      bool
	asked     []string
	yes       bool
	reverted  int
}

func (h *host) Tile(v []platform.View)         { h.tiled = v }
func (h *host) EvalUI(string)                  {}
func (h *host) EvalIn(int, string)             {}
func (h *host) OpenWindow(w int)               { h.wins = append(h.wins, w) }
func (h *host) CloseWindow(w int)              { h.wins = append(h.wins, -w) }
func (h *host) SetInsets(int, platform.Insets) {}
func (h *host) Download(n int, what string)    { h.loads = append(h.loads, fmt.Sprint(n, " ", what)) }
func (h *host) Show(int, []platform.View, int) {}
func (h *host) SetTabs(l []string, _ int)      { boxMu.Lock(); h.menu = l; boxMu.Unlock() }
func (h *host) OpenTab(int, int, bool, bool)   { h.opened++ }
func (h *host) Navigate(_ int, u string)       { boxMu.Lock(); h.gone = append(h.gone, u); boxMu.Unlock() }

type noKey struct{}

func (noKey) Has(string) bool            { return false }
func (noKey) Get(string) (string, error) { return "", nil }
func (noKey) Set(string, string) error   { return nil }

func TestNoBrowsingWithoutTheBlocker(t *testing.T) {
	st, _ := settings.Open(t.TempDir())
	h := &host{}
	a := New(h, st, noKey{}, "")
	a.onEvent(platform.Event{Kind: platform.EvNoBlock})
	a.HandleUI(`{"cmd":"go","text":"example.com"}`)
	if h.opened != 0 || !strings.Contains(a.tabs[0].Err, "Tracker blocking") {
		t.Fatal("opened a page without the promised protection")
	}
	a.HandleUI(`{"cmd":"settings","value":{"blockTrackers":false}}`)
	a.HandleUI(`{"cmd":"nav","text":"reload"}`)
	if h.opened != 1 || a.tabs[0].Err != "" {
		t.Fatal("turning blocking off must let the page open", a.tabs[0].Err)
	}
}

type box map[string]string

var boxMu sync.Mutex // the app saves in the background

func (b box) Has(k string) bool            { return b.peek(k) != "" }
func (b box) Get(k string) (string, error) { return b.peek(k), b.err() }
func (b box) Set(k, v string) error {
	boxMu.Lock()
	defer boxMu.Unlock()
	b[k] = v
	return nil
}
func (b box) peek(k string) string {
	boxMu.Lock()
	defer boxMu.Unlock()
	return b[k]
}
func (b box) err() error {
	if b.peek("broken") != "" {
		return errors.New("locked")
	}
	return nil
}

func (h *host) Cookies(_ context.Context, c int) ([]platform.Cookie, error) {
	boxMu.Lock()
	defer boxMu.Unlock()
	return append([]platform.Cookie{}, h.jar[c]...), nil
}
func (h *host) SetCookies(_ context.Context, c int, drop, set []platform.Cookie) error {
	boxMu.Lock()
	defer boxMu.Unlock()
	if h.jar == nil {
		h.jar = map[int][]platform.Cookie{}
	}
	h.jar[c] = append(slices.DeleteFunc(h.jar[c], func(k platform.Cookie) bool { return slices.Contains(drop, k) }), set...)
	return nil
}
func (h *host) CloseTab(int) {}
func (h *host) Leave()       { boxMu.Lock(); h.left = true; boxMu.Unlock() }
func (h *host) Call(context.Context, int, int, string, any) (string, error) {
	return "", errors.New("no page")
}
func (h *host) Busy(int)               {}
func (h *host) Mark(string)            {}
func (h *host) Capture(_ int, on bool) { boxMu.Lock(); h.capturing = on; boxMu.Unlock() }
func (h *host) Answer(q int, s string) {
	boxMu.Lock()
	h.answers = append(h.answers, s)
	boxMu.Unlock()
}
func (h *host) Rules(_ context.Context, name, id, rules string) error {
	boxMu.Lock()
	defer boxMu.Unlock()
	if id != "" && rules == "" {
		return errors.New("not there")
	}
	if h.rules == nil {
		h.rules = map[string]string{}
	}
	h.rules[name] = rules
	return nil
}
func (h *host) Film(_ context.Context, _ int, _, _ bool, p string) error {
	return os.WriteFile(p, []byte("film"), 0o600)
}
func (h *host) StopFilm(context.Context) (bool, error) { return true, nil }
func (h *host) SavePath(_ context.Context, name, _ string) (string, error) {
	return filepath.Join(h.folder, name), nil
}
func (h *host) Convert(_ context.Context, p []media.Piece, out string, sound bool) error {
	b, err := os.ReadFile(p[0].Path)
	if err == nil {
		err = os.WriteFile(out, b, 0o600)
	}
	return err
}
func (h *host) Save(n string, _ []byte) { h.saved = append(h.saved, n) }
func (h *host) DropContainer(int)       {}
func (h *host) Events(context.Context, bool) ([]platform.Appointment, error) {
	return []platform.Appointment{{Title: "Call", Start: time.Now()}}, nil
}
func (h *host) SetPopover(int, platform.Rect) {}
func (h *host) SetNote(int, platform.Rect)    {}
func (h *host) Command(int, string)           {}
func (h *host) ContainerSites(context.Context, int) ([]string, error) {
	return []string{"example.com", "other.com"}, nil
}
func (h *host) RemoveSites(_ context.Context, c int, s []string) error {
	h.removed <- fmt.Sprint(c, s)
	return nil
}

func bookApp(t *testing.T, sec box) (*App, *host) {
	stay = time.Millisecond
	st, _ := settings.Open(t.TempDir())
	h := &host{removed: make(chan string, 9)}
	return New(h, st, sec, ""), h
}

// load opens a page in the active tab and waits until the visit has counted.
func load(a *App, url string) {
	b, _ := json.Marshal(map[string]any{"cmd": "go", "text": url})
	a.HandleUI(string(b))
	a.onEvent(platform.Event{Kind: platform.EvCommit, Tab: a.active, Data: url})
	s, _ := json.Marshal(map[string]any{"url": url, "title": "T", "loading": false})
	a.onEvent(platform.Event{Kind: platform.EvState, Tab: a.active, Data: string(s)})
	time.Sleep(20 * time.Millisecond)
}

func saved(a *App) string {
	l, _ := a.Book.List()
	s := ""
	for _, it := range l {
		s += string(it.Kind) + " " + it.URL + ";"
	}
	return s
}

func TestBookmarkMenu(t *testing.T) {
	sec := box{}
	a, h := bookApp(t, sec)
	now := time.Now()
	a.Book.Now = func() time.Time { return now }
	load(a, "https://example.com/")
	a.HandleUI(`{"cmd":"new"}`)
	now = now.Add(time.Hour)
	load(a, "https://example.com/page")
	if saved(a) != "auto https://example.com/;" {
		t.Fatal("second visit", saved(a))
	}
	a.HandleUI(`{"cmd":"once"}`)
	if saved(a) != "" || !strings.Contains(a.Book.Save(), "example.com") {
		t.Fatal("visit once takes back this visit and only this one", a.Book.Save())
	}
	a.HandleUI(`{"cmd":"close","tab":` + fmt.Sprint(a.active) + `}`)
	if len(a.closed) != 0 {
		t.Fatal("a tab visited once can be reopened")
	}
	a.HandleUI(`{"cmd":"later"}`)
	load(a, "https://other.com/")
	load(a, "https://example.com/") // going back in the tab it was saved from
	if saved(a) != "later https://example.com/;" {
		t.Fatal("lost too early", saved(a))
	}
	a.HandleUI(`{"cmd":"new"}`)
	load(a, "https://example.com/")
	if strings.Contains(saved(a), "later") {
		t.Fatal("opened again", saved(a))
	}
	a.HandleUI(`{"cmd":"forever"}`)
	a.closed = []string{"https://example.com/x", "https://other.com/"}
	a.HandleUI(`{"cmd":"forget"}`)
	if saved(a) != "" || len(a.closed) != 1 || len(a.on("example.com")) != 0 {
		t.Fatal("forget", saved(a), a.closed)
	}
	if got := <-h.removed; !strings.Contains(got, "[example.com]") {
		t.Fatal("cookies of the site, and only those", got)
	}
	for i := 0; i < 50 && strings.Contains(sec.peek("bookmarks"), "example.com"); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if strings.Contains(sec.peek("bookmarks"), "example.com") {
		t.Fatal("still on disk", sec.peek("bookmarks"))
	}
}

func TestVisitsNotCounted(t *testing.T) {
	a, _ := bookApp(t, box{})
	load(a, "https://duckduckgo.com/?q=private")
	a.HandleUI(`{"cmd":"settings","value":{"autoBookmarks":false}}`)
	load(a, "https://example.com/")
	if s := a.Book.Save(); s != "" {
		t.Fatal(s)
	}
}

func TestPagesTheAIOpensAreNotVisits(t *testing.T) {
	hang := make(chan bool)
	api := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-hang }))
	defer api.Close()
	defer close(hang)
	st, _ := settings.Open(t.TempDir())
	stay = time.Millisecond
	a := New(&host{}, st, box{"openrouter": "k"}, api.URL)
	a.Agent.Send("look around")
	load(a, "https://example.com/")
	busy, _ := a.Agent.Busy()
	a.Agent.Stop()
	if s := a.Book.Save(); !busy || s != "" {
		t.Fatal(busy, s)
	}
}

func TestDamagedBookmarksAreNotOverwritten(t *testing.T) {
	sec := box{"bookmarks": "sealed", "broken": "1"}
	a, _ := bookApp(t, sec)
	load(a, "https://example.com/")
	a.HandleUI(`{"cmd":"forever"}`)
	time.Sleep(50 * time.Millisecond)
	if sec.peek("bookmarks") != "sealed" {
		t.Fatal("overwrote a file it could not read")
	}
}

func TestFavoritesMoveToEncryptedBookmarks(t *testing.T) {
	dir := t.TempDir()
	st, _ := settings.Open(dir)
	st.Update(func(s *settings.Settings) { s.Favorites = []settings.Favorite{{Title: "A", URL: "https://a.com/"}} })
	sec := box{}
	a := New(&host{}, st, sec, "")
	for i := 0; i < 50 && len(st.Get().Favorites) > 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	if saved(a) != "forever https://a.com/;" || !strings.Contains(sec.peek("bookmarks"), "a.com") || strings.Contains(string(b), "a.com") {
		t.Fatal(saved(a), string(b))
	}
}

func TestMorning(t *testing.T) {
	now := time.Date(2027, 1, 31, 22, 0, 0, 0, time.Local)
	for in, want := range map[string]string{`1`: "2027-02-01 09:00", `7`: "2027-02-07 09:00", `"2027-03-05"`: "2027-03-05 09:00", `""`: "0001-01-01 00:00", `"2027-01-31"`: "", `"x"`: "", `-1`: ""} {
		at, ok := morning(json.RawMessage(in), now)
		if ok != (want != "") || ok && at.Format("2006-01-02 15:04") != want {
			t.Error(in, at, ok)
		}
	}
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 100; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(what)
}

func state(a *App, url string, loading bool) {
	s, _ := json.Marshal(map[string]any{"url": url, "loading": loading})
	a.onEvent(platform.Event{Kind: platform.EvState, Tab: a.active, Data: string(s)})
}

func TestConsentFollowsThePageOnScreen(t *testing.T) {
	a, _ := bookApp(t, box{})
	load(a, "https://evil.com/")
	if u := a.Agent.Browser.Tabs()[0].URL; u != "https://evil.com/" {
		t.Fatal(u)
	}
	a.HandleUI(`{"cmd":"go","text":"https://bank.com/"}`)
	state(a, "https://evil.com/", true) // bank.com has not answered yet
	if u := a.Agent.Browser.Tabs()[0].URL; u != "https://evil.com/" || a.tabs[0].URL != "https://bank.com/" {
		t.Fatal(u, a.tabs[0].URL)
	}
	a.onEvent(platform.Event{Kind: platform.EvHalt, Tab: a.active})
	if a.tabs[0].URL != "https://evil.com/" {
		t.Fatal("a stopped load must not leave its address behind")
	}
	a.onEvent(platform.Event{Kind: platform.EvCommit, Tab: a.active, Data: "about:blank"})
	if u := a.Agent.Browser.Tabs()[0].URL; u != "https://evil.com/" {
		t.Fatal("a blank page written by a site still belongs to it", u)
	}
}

func TestStaySignedIn(t *testing.T) {
	sec := box{}
	a, h := bookApp(t, sec)
	load(a, "https://mail.example.com/")
	sid := platform.Cookie{Name: "sid", Value: "s1", Domain: ".example.com", Path: "/"}
	h.SetCookies(nil, 1, nil, []platform.Cookie{sid, {Name: "x", Value: "AD", Domain: "ads.net", Path: "/"}})
	a.HandleUI(`{"cmd":"stay"}`)
	until(t, "saved", func() bool { return strings.Contains(sec.peek("signins"), "s1") })
	if strings.Contains(sec.peek("signins"), "AD") {
		t.Fatal("only the chosen site's cookies")
	}
	// The latest cookies are read before the jar goes.
	h.SetCookies(nil, 1, []platform.Cookie{sid}, []platform.Cookie{{Name: "sid", Value: "s2", Domain: ".example.com", Path: "/"}})
	a.HandleUI(`{"cmd":"close","tab":1}`)
	until(t, "saved on close", func() bool { return strings.Contains(sec.peek("signins"), "s2") })

	b, h2 := bookApp(t, sec) // next launch
	b.HandleUI(`{"cmd":"go","text":"https://news.com/"}`)
	until(t, "navigated", func() bool { boxMu.Lock(); defer boxMu.Unlock(); return len(h2.gone) == 1 })
	if c, _ := h2.Cookies(nil, 1); len(c) != 1 || c[0].Value != "s2" {
		t.Fatal("not signed in", c)
	}
	load(b, "https://example.com/")
	b.HandleUI(`{"cmd":"forget"}`)
	until(t, "forgotten", func() bool { return sec.peek("signins") == "" })
	time.Sleep(50 * time.Millisecond)
	if sec.peek("signins") != "" {
		t.Fatal("came back")
	}
}

func TestOnlyUntouchedAITabsArePublic(t *testing.T) {
	a, _ := bookApp(t, box{})
	load(a, "https://mine.com/")
	c := a.Agent.Browser
	public := func(id int) bool {
		for _, t := range c.Tabs() {
			if t.ID == id {
				return t.Public
			}
		}
		return false
	}
	if id := c.Open("https://mine.com/x", false); public(id) {
		t.Error("it shares the user's session")
	}
	id := c.Open("https://news.com/", false)
	if !public(id) || public(1) {
		t.Error("a fresh jar is public, the user's tab is not")
	}
	a.stays["news.com"] = []platform.Cookie{}
	if public(id) {
		t.Error("signed in by a kept sign-in")
	}
	delete(a.stays, "news.com")
	a.onEvent(platform.Event{Kind: platform.EvSignIn, Tab: id})
	if public(id) {
		t.Error("someone signed in")
	}
}

func TestReopenTabs(t *testing.T) {
	sec := box{}
	a, _ := bookApp(t, sec)
	load(a, "https://a.com/")
	time.Sleep(60 * time.Millisecond)
	if sec.peek("tabs") != "" {
		t.Fatal("off by default")
	}
	a.HandleUI(`{"cmd":"settings","value":{"reopenTabs":true}}`)
	a.HandleUI(`{"cmd":"new"}`)
	load(a, "https://secret.com/")
	a.HandleUI(`{"cmd":"once"}`)
	until(t, "saved", func() bool {
		v := sec.peek("tabs")
		return strings.Contains(v, "a.com") && !strings.Contains(v, "secret.com")
	})

	h := &host{}
	b := New(h, a.Store, sec, "")
	if len(b.tabs) != 1 || b.tabs[0].URL != "https://a.com/" || h.opened != 0 {
		t.Fatal("restored without loading")
	}
	b.HandleUI(`{"cmd":"ready"}`)
	if h.opened != 1 {
		t.Fatal("the tab in front loads")
	}
	b.HandleUI(`{"cmd":"settings","value":{"reopenTabs":false}}`)
	until(t, "deleted", func() bool { return sec.peek("tabs") == "" })
}

func TestUpdateCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "# Changelog\n\n## 0.10.0 – x\n\n## 0.9.0\n")
	}))
	defer srv.Close()
	updateURL = srv.URL
	v, err := latestVersion()
	if err != nil || v != "0.10.0" || !newer(v, "0.9.1") || newer(v, "0.10.0") || newer("0.9.0", v) || newer(v, "dev") {
		t.Fatal(v, err)
	}

	a, _ := bookApp(t, box{})
	now := time.Now()
	if a.updateDue(now) {
		t.Fatal("a build without a version must not check")
	}
	Version = "0.9.1"
	defer func() { Version = "dev" }()
	if !a.updateDue(now) || a.updateDue(now.Add(time.Minute)) || !a.updateDue(now.Add(2*time.Hour)) {
		t.Fatal("retry an hour after a failure, not sooner")
	}
	a.checkUpdate(true)
	if s := a.Store.Get(); s.Latest != "0.10.0" || len(a.Ledger.List()) != 1 {
		t.Fatal("remembered, and in the ledger", s.Latest)
	}
	if a.updateDue(now.Add(5*time.Hour)) || !a.updateDue(now.Add(25*time.Hour)) {
		t.Fatal("once a day")
	}
	a.Store.Update(func(s *settings.Settings) { s.AutoUpdate = false })
	if a.updateDue(now.Add(99 * time.Hour)) {
		t.Fatal("turned off")
	}
}
