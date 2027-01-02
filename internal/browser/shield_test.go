package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/guard"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
	"github.com/jamalxcode/kuwaitcocktail/internal/torrent"
)

func (h *host) answer() string {
	boxMu.Lock()
	defer boxMu.Unlock()
	if len(h.answers) == 0 {
		return "none"
	}
	return h.answers[len(h.answers)-1]
}

func gateTo(a *App, url string, link bool) {
	b, _ := json.Marshal(map[string]any{"id": 1, "url": url, "link": link})
	a.onEvent(platform.Event{Kind: platform.EvGate, Tab: a.active, Data: string(b)})
}

func (a *App) now() (string, string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	t := a.get(a.active)
	if t.Warn == nil {
		return "", t.URL
	}
	return t.Warn.Kind, t.URL
}

func TestWarnings(t *testing.T) {
	sec := box{}
	a, h := bookApp(t, sec)
	<-a.loaded
	load(a, "https://example.com/")
	gateTo(a, "https://my-bank.xyz/x", true)
	if k, _ := a.now(); k != "bank" || h.answer() != "bank" {
		t.Fatal(k, h.answer())
	}
	a.HandleUI(`{"cmd":"retreat"}`)
	if k, u := a.now(); k != "" || u != "https://example.com/" {
		t.Error("go back", k, u)
	}
	gateTo(a, "https://my-bank.xyz/x", false)
	if h.answer() != "" {
		t.Error("without a link", h.answer())
	}
	a.HandleUI(`{"cmd":"go","text":"gogle.com","on":true}`)
	gateTo(a, "https://gogle.com/", false)
	if k, _ := a.now(); k != "typo" {
		t.Error(k)
	}
	a.HandleUI(`{"cmd":"meant"}`)
	if k, u := a.now(); k != "" || u != "https://google.com" {
		t.Error("meant", k, u)
	}
	gateTo(a, "https://google.com/", false)
	if h.answer() != "" {
		t.Error("google", h.answer())
	}
	a.HandleUI(`{"cmd":"ownList","text":"bad.com"}`)
	gateTo(a, "https://www.bad.com/", false)
	a.HandleUI(`{"cmd":"allow","text":"always"}`)
	gateTo(a, "https://www.bad.com/", false)
	if h.answer() != "" || (control{a}).Danger("https://www.bad.com/") == "" {
		t.Error("always allowed by the user, never for the assistant", h.answer())
	}
	for range 100 {
		if strings.Contains(sec.peek("guard"), "www.bad.com") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	b := New(&host{}, a.Store, sec, "")
	<-b.loaded
	if !slices.Equal(b.traps.Allowed(), []string{"www.bad.com"}) || b.own != "bad.com" {
		t.Error("not kept", sec.peek("guard"))
	}
	a.Erase()
	if len(a.traps.Allowed()) != 0 {
		t.Error("erase keeps sites")
	}
	gateTo(a, "https://a.com/", false) // whatever happens, WebKit gets its answer
	a.onEvent(platform.Event{Kind: platform.EvGate, Tab: 999, Data: `{"id":5,"url":"https://a.com"}`})
	if h.answer() != "closed" {
		t.Error("closed tab", h.answer())
	}
}

func TestFakeAlarm(t *testing.T) {
	a, h := bookApp(t, box{})
	load(a, "https://odd-site.xyz/")
	a.onEvent(platform.Event{Kind: platform.EvScam, Tab: a.active})
	if k, _ := a.now(); k != "scam" || h.gone[len(h.gone)-1] != "about:blank" {
		t.Error(k, h.gone)
	}
	a.onEvent(platform.Event{Kind: platform.EvCommit, Tab: a.active, Data: "about:blank"})
	if k, _ := a.now(); k != "scam" {
		t.Error("the warning went away")
	}
	a.HandleUI(`{"cmd":"nav","text":"back"}`)
	if k, u := a.now(); k != "" || u != "" {
		t.Error("back", k, u)
	}
}

func TestShortLinks(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" {
			t.Error("cookies")
		}
		if r.URL.Path == "/stuck" {
			return
		}
		w.Header().Set("Location", "https://somewhere.example/page")
		w.WriteHeader(301)
	}))
	defer s.Close()
	asked := 0
	log := func(string) func(string) { asked++; return func(string) {} }
	if to, err := follow(s.URL+"/x", log); err != nil || to != "https://somewhere.example/page" || asked != 1 {
		t.Error(to, err, asked)
	}
	if _, err := follow(s.URL+"/stuck", log); err == nil {
		t.Error("no destination")
	}
	a, h := bookApp(t, box{})
	a.Store.Update(func(s *settings.Settings) { s.ShortLinks = false })
	gateTo(a, "https://bit.ly/x", true)
	if h.answer() != "" {
		t.Error("turned off", h.answer())
	}
}

func TestListsAndRules(t *testing.T) {
	a, h := bookApp(t, box{})
	if a.listsDue(time.Now()) {
		t.Error("a build without a version number went online")
	}
	Version = "1.0.0"
	due := a.listsDue(time.Now())
	Version = "dev"
	if !due || a.listsDue(time.Now()) {
		t.Error("due", due)
	}
	dir := a.Store.Dir()
	os.MkdirAll(filepath.Join(dir, "lists"), 0o700)
	os.WriteFile(guard.File(dir, "threats"), []byte("evil.com\n"), 0o600)
	a.useList("threats")
	a.rule("home")
	if !strings.Contains(h.rules["threats"], "evil") || !strings.Contains(h.rules["home"], "192") {
		t.Error(h.rules)
	}
	gateTo(a, "https://evil.com/", false)
	if h.answer() != "threats" {
		t.Error(h.answer())
	}
	was := a.Store.Get()
	a.Store.Update(func(s *settings.Settings) {
		json.Unmarshal([]byte(`{"lists":{"threats":false},"homeShield":false}`), s)
	})
	if was.Lists["threats"] == false || !a.Store.Get().Lists["ads"] {
		t.Error("settings", was.Lists, a.Store.Get().Lists)
	}
	a.listsChanged(was)
	a.HandleUI(`{"cmd":"home"}`)
	gateTo(a, "https://evil.com/", false)
	if h.rules["threats"] != "" || h.rules["home"] != "" || h.answer() != "" {
		t.Error("turned off", h.rules, h.answer())
	}
}

func TestSavedNames(t *testing.T) {
	for in, want := range map[string]string{"A / b: c": "A b c.mp4", "": "Saved.mp4", "..": "Saved.mp4", "فيلم": "فيلم.mp4", "x\u202ey": "x y.mp4"} {
		if got := fileName(in, ".mp4"); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

// A website must not use the browser to fetch from the home network.
func TestSavingStaysOutside(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "secret") }))
	defer s.Close()
	a, _ := bookApp(t, box{})
	c := found{page: "https://site.example/", agent: "x"}
	if _, _, _, err := a.request(t.Context(), c, s.URL, 0, 0); err == nil {
		t.Error("reached a local address")
	}
	c.page = s.URL
	r, _, _, err := a.request(t.Context(), c, s.URL, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 9)
	if n, _ := r.Read(b); string(b[:n]) != "cre" {
		t.Error(string(b[:n]))
	}
}

func TestTorrentOffer(t *testing.T) {
	a, h := bookApp(t, box{})
	before := a.nextTab
	m := "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=../x"
	a.HandleUI(`{"cmd":"go","text":"` + m + `"}`)
	if a.torrent == nil || a.torrent.magnet != m || a.nextTab != before || len(h.gone) != 0 {
		t.Fatal(a.torrent, h.gone)
	}
	if len(a.Ledger.List()) != 0 {
		t.Error("something was sent before the user agreed")
	}
	a.HandleUI(`{"cmd":"torrentNo"}`)
	a.startTorrent() // nothing was agreed to
	if a.jobs != nil {
		t.Error("started")
	}
	h.answers = nil
	a.onEvent(platform.Event{Kind: platform.EvRisk, Tab: a.active, Data: `{"id":1,"name":"a.torrent","mime":"","url":"http://127.0.0.1:1/a.torrent"}`})
	if h.answer() != "-" {
		t.Error(h.answer())
	}
	d := t.TempDir()
	if !ours(d) || !ours(filepath.Join(d, "none")) {
		t.Error("an unused folder")
	}
	os.WriteFile(filepath.Join(d, "state.db"), nil, 0o644)
	if !ours(d) {
		t.Error("an earlier try")
	}
	os.WriteFile(filepath.Join(d, "holiday.jpg"), nil, 0o644)
	if ours(d) {
		t.Error("someone’s own folder would be deleted")
	}
	if p := free(filepath.Join(t.TempDir(), "a.mp4")); filepath.Base(p) != "a 2.mp4" {
		t.Error(p)
	}
}

func TestTorrentSaved(t *testing.T) {
	a, h := bookApp(t, box{})
	h.folder = t.TempDir()
	old := runTorrent
	defer func() { runTorrent = old }()
	var fail error
	runTorrent = func(j *torrent.Job, _ context.Context, tell func(torrent.State)) (string, error) {
		tell(torrent.State{Got: 1, Size: 2})
		at := filepath.Join(j.Dir, "files", "Film")
		os.MkdirAll(at, 0o755)
		os.WriteFile(filepath.Join(j.Dir, "state.db"), nil, 0o644)
		os.WriteFile(filepath.Join(at, "film.mp4"), []byte("film"), 0o644)
		return at, fail
	}
	start := func() {
		a.offerMagnet(1, "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=Film")
		a.startTorrent()
		idle(t, a)
	}
	has := func(p string) bool { _, err := os.Stat(filepath.Join(h.folder, p)); return err == nil }
	fail = errors.New("offline")
	start()
	if has("Film") || !has("Film.kctorrent/files/Film/film.mp4") {
		t.Error("a failed download must keep its pieces")
	}
	fail = nil
	start()
	start() // again: the first one stays
	if !has("Film/film.mp4") || !has("Film 2/film.mp4") || has("Film.kctorrent") {
		t.Error("not moved into place")
	}
	os.MkdirAll(filepath.Join(h.folder, "Film.kctorrent"), 0o755)
	os.WriteFile(filepath.Join(h.folder, "Film.kctorrent", "mine.txt"), nil, 0o644)
	start()
	if !has("Film.kctorrent/mine.txt") || has("Film 3") {
		t.Error("a folder of the user was touched")
	}
	for _, j := range a.jobs {
		if !j.over {
			t.Error("still counted as running")
		}
	}
}

func TestRecording(t *testing.T) {
	a, h := bookApp(t, box{})
	h.folder = t.TempDir()
	load(a, "https://example.com/")
	a.record(1, true, false)
	a.record(1, true, false) // one at a time
	a.stopRecording("")
	a.stopRecording("")
	if b, _ := os.ReadFile(filepath.Join(h.folder, "T.mp4")); string(b) != "film" || a.rec != nil {
		t.Error(string(b))
	}
}

func TestNameNobodyHas(t *testing.T) {
	was := lookup
	defer func() { lookup = was }()
	asked := 0
	lookup = func(_ context.Context, h string) ([]string, error) {
		if asked++; h == "dmo.zz" {
			return nil, &net.DNSError{Err: "no such host", Name: h, IsNotFound: true}
		} else if h == "slow.example" {
			return nil, &net.DNSError{Err: "timeout", Name: h, IsTimeout: true}
		}
		return []string{"192.0.2.1"}, nil
	}
	a, h := bookApp(t, box{})
	load(a, "https://example.org/")
	gateTo(a, "http://dmo.zz/", false)
	if e := a.get(a.active).Err; h.answer() != "missing" || !strings.Contains(e, "no website called dmo.zz") {
		t.Fatal(h.answer(), e)
	}
	gateTo(a, "http://dmo.zz/", false)
	if h.answer() != "" {
		t.Fatal("a second try goes through", h.answer())
	}
	for _, u := range []string{"http://slow.example/", "http://neverssl.com/"} {
		if gateTo(a, u, false); h.answer() != "" {
			t.Fatal(u, h.answer())
		}
	}
	n := asked
	for _, u := range []string{"https://example.org/", "http://localhost:8080/", "http://192.168.1.1/"} {
		gateTo(a, u, false)
	}
	if asked != n {
		t.Fatal("looked up without need")
	}
}

func init() { // tests stay off the network
	lookup = func(context.Context, string) ([]string, error) { return []string{"192.0.2.1"}, nil }
}
