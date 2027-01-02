package browser

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/start"
)

// slowHost answers when it is told to.
type slowHost struct {
	*host
	asked, answer chan struct{}
	removing      chan struct{}
	stopped       chan struct{}
}

func (h *slowHost) ContainerSites(context.Context, int) ([]string, error) {
	h.asked <- struct{}{}
	<-h.answer
	return []string{"example.com", "other.com"}, nil
}
func (h *slowHost) RemoveSites(ctx context.Context, c int, s []string) error {
	if h.removing != nil {
		h.removing <- struct{}{}
		<-h.answer
	}
	return h.host.RemoveSites(ctx, c, s)
}
func (h *slowHost) StopFilm(context.Context) (bool, error) { h.stopped <- struct{}{}; return true, nil }

func soon(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(what)
}

func TestEraseEndsRecordingAndCapture(t *testing.T) {
	a, h := bookApp(t, box{})
	h.folder = t.TempDir()
	s := &slowHost{host: h, stopped: make(chan struct{}, 9)}
	a.Host = s
	load(a, "https://films.example.com/")
	a.record(1, false, false)
	a.mu.Lock()
	r := a.rec
	dir := t.TempDir()
	f, _ := os.Create(filepath.Join(dir, "fed"))
	n := a.newJob(filepath.Join(h.folder, "half.mp4"), func() {})
	a.playing = &capture{found: found{tab: a.active, Host: "films.example.com"}, id: n, path: "half.mp4", dir: dir, files: map[int64]*fed{1: {f: f}}}
	a.mu.Unlock()
	if r == nil {
		t.Fatal("not recording")
	}
	a.Erase()
	select {
	case <-s.stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("the recording went on")
	}
	soon(t, "still recording or saving", func() bool { a.mu.Lock(); defer a.mu.Unlock(); return a.rec == nil && a.playing == nil })
	soon(t, "what was recorded is lost", func() bool { _, err := os.Stat(r.to); return err == nil })
	if _, err := os.Stat(dir); err == nil {
		t.Error("parts left behind")
	}
	a.progress(n, found{Host: "films.example.com"}, "half.mp4", "going", 1, 0, "") // one that came late
	time.Sleep(30 * time.Millisecond)
	a.mu.Lock()
	if len(a.loads) != 0 || a.active == 0 {
		t.Error("listed after erasing", a.loads)
	}
	a.mu.Unlock()
	load(a, "https://films.example.com/") // the next one works
	a.record(1, false, false)
	a.mu.Lock()
	if a.rec == nil {
		t.Error("the place is still taken")
	}
	a.mu.Unlock()
}

func TestMovingNeverTouchesOtherFiles(t *testing.T) {
	d := t.TempDir()
	from, to, other := filepath.Join(d, "a"), filepath.Join(d, "film.mp4"), filepath.Join(d, "film.mp4.part")
	os.WriteFile(from, []byte("film"), 0o600)
	os.WriteFile(other, []byte("mine"), 0o600)
	if err := carryOver(from, to); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(other)
	c, _ := os.ReadFile(to)
	l, _ := os.ReadDir(d)
	if string(b) != "mine" || string(c) != "film" || len(l) != 3 {
		t.Error(string(b), string(c), l)
	}
}

func TestCookiesOfASiteJustOpened(t *testing.T) {
	a, h := bookApp(t, box{})
	s := &slowHost{host: h, asked: make(chan struct{}), answer: make(chan struct{})}
	load(a, "https://elsewhere.com/")
	a.Sweep(time.Now().Add(-9 * time.Hour)) // both sites are seen for the first time
	a.Host = s
	done := make(chan bool)
	go func() { a.Sweep(time.Now()); done <- true }()
	<-s.asked
	a.mu.Lock()
	a.get(a.active).URL = "https://example.com/"
	a.mu.Unlock()
	s.answer <- struct{}{}
	<-done
	if got := <-h.removed; strings.Contains(got, "example.com") || !strings.Contains(got, "other.com") {
		t.Error("removed", got)
	}

	a, h = bookApp(t, box{}) // on its way there, while its cookies are being removed
	load(a, "https://elsewhere.com/")
	a.Sweep(time.Now().Add(-9 * time.Hour))
	s = &slowHost{host: h, asked: make(chan struct{}, 1), answer: make(chan struct{}), removing: make(chan struct{})}
	a.Host = s
	go func() { a.Sweep(time.Now()); done <- true }()
	s.answer <- struct{}{}
	<-s.removing
	went := make(chan bool, 1)
	go func() { a.visiting(a.active, "https://example.com/"); went <- true }()
	select {
	case <-went:
		t.Error("did not wait")
	case <-time.After(50 * time.Millisecond):
	}
	s.answer <- struct{}{}
	<-done
	<-went
}

func TestResumeOpensOnlyWhatIsMissing(t *testing.T) {
	a, _ := bookApp(t, box{})
	load(a, "https://one.example.com/")
	a.mu.Lock()
	a.lately = []recentPage{{URL: "https://one.example.com/", At: time.Now(), Open: true}, {URL: "https://two.example.com/", At: time.Now(), Open: true}}
	a.mu.Unlock()
	a.startCommand(1, "startResume", "", false, nil)
	urls := func() (l []string) {
		a.mu.Lock()
		defer a.mu.Unlock()
		for _, t := range a.tabs {
			l = append(l, t.URL)
		}
		return
	}
	if l := urls(); !slices.Equal(l, []string{"https://one.example.com/", "https://two.example.com/"}) {
		t.Fatal(l)
	}
	a.mu.Lock() // one that was never loaded comes back too
	a.nextTab++
	id := a.nextTab
	a.tabs = append(a.tabs, &tab{ID: id, URL: "https://three.example.com/", Win: 1})
	a.closeTab(id)
	a.reopen()
	a.mu.Unlock()
	if l := urls(); len(l) != 3 || l[2] != "https://three.example.com/" && l[1] != "https://three.example.com/" {
		t.Error(l)
	}
}

func TestPagesGoAfterAWeekWithoutQuitting(t *testing.T) {
	a, _ := bookApp(t, box{})
	a.mu.Lock()
	a.lately = []recentPage{{URL: "https://new.com/", At: time.Now()}, {URL: "https://old.com/", At: time.Now().Add(-8 * 24 * time.Hour)}}
	a.mu.Unlock()
	a.Sweep(time.Now())
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.lately) != 1 || a.lately[0].URL != "https://new.com/" {
		t.Error(a.lately)
	}
}

func TestTwelveKeptInPlace(t *testing.T) {
	a, _ := bookApp(t, box{})
	a.mu.Lock()
	a.tabs, a.panes = nil, nil
	for i := 1; i <= 13; i++ {
		a.tabs = append(a.tabs, &tab{Win: 1, ID: i, URL: "https://a.com/", container: i, Stay: i <= 12, spot: i - 1})
	}
	a.active, a.nextTab = 1, 13
	a.mu.Unlock()
	a.HandleUI(`{"cmd":"arrange","text":"grid"}`)
	want := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}
	is := func(what string, active, views int) {
		t.Helper()
		a.mu.Lock()
		defer a.mu.Unlock()
		if v := a.views(); !slices.Equal(a.panes, want) || len(v) != views || a.active != active || views == 1 && v[0].Tab != active {
			t.Fatal(what, a.panes, v, a.active)
		}
	}
	is("all", 1, 12)
	a.HandleUI(`{"cmd":"activate","tab":13}`)
	is("the thirteenth alone", 13, 1)
	a.HandleUI(`{"cmd":"paneBig","tab":13}`)
	is("and back", 1, 12)
	a.HandleUI(`{"cmd":"activate","tab":13}`)
	a.HandleUI(`{"cmd":"activate","tab":5}`)
	is("or by another tab", 5, 12)
}

func TestNewsStaysErased(t *testing.T) {
	a, _ := bookApp(t, box{})
	began, pics := make(chan struct{}), 0
	was, pic := fetchNews, fetchPictures
	defer func() { fetchNews, fetchPictures = was, pic }()
	fetchNews = func(ctx context.Context, _ []start.Feed, soon func([]start.Story)) ([]start.Story, []string) {
		began <- struct{}{}
		<-ctx.Done() // ended by erasing, with something in hand
		l := []start.Story{{Title: "Old", Feed: "BBC"}}
		soon(l)
		return l, nil
	}
	fetchPictures = func(context.Context, []start.Story) map[string]string { pics++; return nil }
	a.HandleUI(`{"cmd":"settings","value":{"news":true}}`)
	done := make(chan bool)
	go func() { a.readNews(true); done <- true }()
	<-began
	a.Erase()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("went on")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.news.all) != 0 || a.news.busy || pics != 0 {
		t.Error(a.news, pics)
	}
}
