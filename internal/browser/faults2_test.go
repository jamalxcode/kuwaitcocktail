package browser

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/bookmarks"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
	"github.com/jamalxcode/kuwaitcocktail/internal/start"
)

func TestEachWindowSavesWhatItShows(t *testing.T) {
	a, h := bookApp(t, box{})
	h.folder = t.TempDir()
	a.mu.Lock()
	a.wins[2] = &window{id: 2}
	a.wins[1].clips = []found{{Title: "First", Kind: "file", src: "ftp://x/a.mp4"}}
	a.wins[2].clips = []found{{Title: "Second", Kind: "file", src: "ftp://x/b.mp4"}}
	a.mu.Unlock()
	a.saveMedia(1, 0, false)
	a.saveMedia(2, 0, false)
	a.saveMedia(3, 0, false)
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.loads) != 2 || !strings.Contains(string(a.loads[1000001]), "First") || !strings.Contains(string(a.loads[1000002]), "Second") {
		t.Error(len(a.loads), string(a.loads[1000001]), string(a.loads[1000002]))
	}
}

func TestEndedJobsAreForgotten(t *testing.T) {
	a, _ := bookApp(t, box{})
	for range 20 {
		a.mu.Lock()
		n := a.newJob("x", func() {})
		a.mu.Unlock()
		a.saved(n, found{}, "x", nil, false)
		a.mu.Lock()
		if a.jobs[n] == nil {
			t.Fatal("one still listed is gone")
		}
		a.mu.Unlock()
		a.HandleUI(`{"cmd":"loadsClear"}`)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.jobs) > 1 {
		t.Error(len(a.jobs))
	}
}

func TestRestoreIsAllOrNothing(t *testing.T) {
	a, _ := bookApp(t, box{})
	a.Book.Keep("https://kept.example/", "Kept", "forever")
	a.HandleUI(`{"cmd":"settings","value":{"language":"Arabic","newsOff":{"Sport":true},"blockAds":false}}`)
	f, err := a.backup("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := bookApp(t, box{})
	b.HandleUI(`{"cmd":"settings","value":{"newsOff":{"World":true},"noTranslate":{"fr":true},"tools":{"print":9}}}`)
	dir := b.Store.Dir()
	os.MkdirAll(filepath.Join(dir, "settings.json.tmp"), 0o700) // nothing can be written there
	if _, err := b.restore("correct horse", f); err == nil {
		t.Fatal("said it worked")
	}
	l, _ := b.Book.List()
	if s := b.Store.Get(); len(l) != 0 || s.Language == "Arabic" || !s.NewsOff["World"] {
		t.Error("half restored", l, s.Language, s.NewsOff)
	}
	os.Remove(filepath.Join(dir, "settings.json.tmp"))
	if _, err := b.restore("correct horse", f); err != nil {
		t.Fatal(err)
	}
	s := b.Store.Get()
	if !s.NewsOff["Sport"] || s.NewsOff["World"] || s.NoTranslate["fr"] || s.Tools["print"] != 0 || s.BlockAds {
		t.Error("left from before", s.NewsOff, s.NoTranslate, s.Tools)
	}
	if again, _ := settings.Open(dir); again.Get().Language != "Arabic" {
		t.Error("not written")
	}
	s.NoTranslate = map[string]bool{"fr": true} // a backup from before there was such a setting
	if o, err := s.Restored([]byte(`{"language":"French"}`)); err != nil || !o.NoTranslate["fr"] || o.Language != "French" {
		t.Error(o, err)
	}
}

func TestRestoreKeepsExclusions(t *testing.T) {
	item := func(u string, k bookmarks.Kind) bookmarks.Item {
		return bookmarks.Item{URL: u, Title: "x", Site: "never.com", Kind: k, Visits: 5, Created: time.Now(), Last: time.Now()}
	}
	raw, _ := json.Marshal(map[string]any{"items": []bookmarks.Item{item("https://never.com/", bookmarks.Auto), item("https://never.com/mine", bookmarks.Forever)}})
	b, _ := bookmarks.Load("")
	b.SetNever("never.com", true)
	if n, err := b.Merge(string(raw)); n != 1 || err != nil {
		t.Error(n, err)
	}
	if l, _ := b.List(); len(l) != 1 || l[0].URL != "https://never.com/mine" {
		t.Error(l)
	}
}

func TestNewsTurnedOffStops(t *testing.T) {
	a, _ := bookApp(t, box{})
	began, pics := make(chan struct{}), 0
	was, pic := fetchNews, fetchPictures
	defer func() { fetchNews, fetchPictures = was, pic }()
	fetchNews = func(ctx context.Context, _ []start.Feed, _ func([]start.Story)) ([]start.Story, []string) {
		began <- struct{}{}
		<-ctx.Done()
		return []start.Story{{Title: "Late"}}, nil
	}
	fetchPictures = func(context.Context, []start.Story) map[string]string { pics++; return nil }
	done := make(chan bool)
	for range 2 { // and it can be turned on again
		a.HandleUI(`{"cmd":"settings","value":{"news":true}}`)
		go func() { a.readNews(true); done <- true }()
		<-began
		a.HandleUI(`{"cmd":"settings","value":{"news":false}}`)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("went on")
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if pics != 0 || a.news.busy || len(a.news.all) != 0 {
		t.Error(pics, a.news.busy, a.news.all)
	}
}
