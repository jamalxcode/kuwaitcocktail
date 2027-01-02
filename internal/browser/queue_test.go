package browser

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
	"github.com/jamalxcode/kuwaitcocktail/internal/torrent"
)

// untilSo waits for something that happens beside the test.
func untilSo(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 500 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never: " + what)
}

// idle waits until every download has ended.
func idle(t *testing.T, a *App) {
	t.Helper()
	untilSo(t, "every download ends", func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		for _, j := range a.jobs {
			if !j.over {
				return false
			}
		}
		return true
	})
}

func states(a *App, ids ...int) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var l []string
	for _, n := range ids {
		_, s, _ := strings.Cut(string(a.loads[n]), `"state":"`)
		s, _, _ = strings.Cut(s, `"`)
		l = append(l, s)
	}
	return strings.Join(l, " ")
}

func TestQueue(t *testing.T) {
	a, _ := bookApp(t, box{})
	a.Store.Update(func(s *settings.Settings) { s.LoadsAtOnce = 2 })
	ends := map[int]chan error{}
	runs := atomic.Int32{}
	add := func(film bool) int {
		c := found{Host: "a.example"}
		end := make(chan error, 4)
		n := a.queue(c, "/nowhere/x", film, func(ctx context.Context, n int) {
			runs.Add(1)
			select {
			case err := <-end:
				a.ended(n, c, "x", err, false, 1)
			case <-ctx.Done():
				a.ended(n, c, "x", ctx.Err(), true, 1)
			}
		})
		ends[n] = end
		return n
	}
	is := func(want string, ids ...int) {
		t.Helper()
		for range 200 {
			if states(a, ids...) == want {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Errorf("%s, not %s", states(a, ids...), want)
	}
	one, two, three, four := add(false), add(false), add(false), add(false)
	is("going going waiting waiting", one, two, three, four)
	a.loadsDo("pause", []int{one})
	is("paused going going waiting", one, two, three, four)
	a.loadsDo("resume", []int{one})
	is("waiting going going waiting", one, two, three, four)
	ends[two] <- nil
	is("going done going waiting", one, two, three, four) // the oldest first
	a.loadsDo("resume", []int{four})                      // out of turn
	is("going done going going", one, two, three, four)
	a.loadsDo("stop", []int{one})
	ends[three] <- errors.New("offline")
	is("stopped done failed going", one, two, three, four)
	a.loadsDo("again", []int{one, two, three})
	is("going waiting waiting going", one, two, three, four)
	a.loadsDo("pause", []int{one, two, three, four})
	is("paused paused paused paused", one, two, three, four)
	a.progress(four, found{}, "x", "going", 5, 9, "")
	is("paused", four) // what came late changes nothing
	a.loadsDo("drop", []int{one, two, three, four})
	idle(t, a)
	time.Sleep(20 * time.Millisecond)
	a.mu.Lock()
	if len(a.loads) != 0 {
		t.Error(a.loads)
	}
	a.mu.Unlock()

	// Saving as it plays goes one after another, and can't pause.
	f1, f2, f3 := add(true), add(true), add(false)
	is("going waiting going", f1, f2, f3)
	a.loadsDo("pause", []int{f1})
	is("going waiting", f1, f2)
	ends[f1] <- nil
	ends[f3] <- nil
	is("done going done", f1, f2, f3)
	ends[f2] <- nil
	idle(t, a)
}

func TestQueueTakesWebKitsOwn(t *testing.T) {
	a, h := bookApp(t, box{})
	a.Store.Update(func(s *settings.Settings) { s.LoadsAtOnce = 1 })
	say := func(n int, state string) {
		a.loading(fmt.Sprintf(`{"id":%d,"name":"f","from":"x","state":"%s","got":1,"size":2,"error":"","again":true}`, n, state))
	}
	say(1, "waiting")
	say(2, "waiting")
	if s := states(a, 1, 2); s != "going waiting" {
		t.Error(s)
	}
	say(1, "done")
	if s := states(a, 1, 2); s != "done going" {
		t.Error(s)
	}
	a.loadsDo("pause", []int{2})
	a.loadsDo("resume", []int{2})
	say(2, "failed")
	a.loadsDo("again", []int{2})
	a.loadsDo("stop", []int{2})
	say(2, "stopped")
	a.loadsDo("show", []int{1})
	if got := strings.Join(h.loads, " "); got != "1 start 2 start 2 pause 2 start 2 start 2 stop 1 show" {
		t.Error(got)
	}
	idle(t, a)
}

// A file goes on where it was after a pause and when the connection is lost.
func TestFileGoesOn(t *testing.T) {
	want := bytes.Repeat([]byte("0123456789abcdef"), 1<<16)
	var ranges []string
	var tries atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ranges = append(ranges, r.Header.Get("Range"))
		if len(ranges) < 3 {
			var from int
			fmt.Sscanf(r.Header.Get("Range"), "bytes=%d-", &from)
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Content-Length", fmt.Sprint(len(want)-from))
			if from > 0 {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(want)-1, len(want)))
				w.WriteHeader(206)
			}
			w.Write(want[from : from+300000])
			w.(http.Flusher).Flush()
			tries.Add(1)
			if len(ranges) == 1 { // the line drops
				time.Sleep(50 * time.Millisecond)
				panic(http.ErrAbortHandler)
			}
			<-r.Context().Done() // until it is paused
			return
		}
		w.Header().Set("Content-Type", "video/mp4")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(want))
	}))
	defer srv.Close()
	a, h := bookApp(t, box{})
	h.folder = t.TempDir()
	a.saveFound(found{Title: "Film", Kind: "file", src: srv.URL + "/f.mp4", page: srv.URL, agent: "x"}, false)
	n := 1000001
	untilSo(t, "the second try", func() bool { return tries.Load() == 2 })
	time.Sleep(300 * time.Millisecond)
	a.loadsDo("pause", []int{n})
	if s := states(a, n); s != "paused" {
		t.Error(s)
	}
	a.loadsDo("resume", []int{n})
	idle(t, a)
	got, err := os.ReadFile(filepath.Join(h.folder, "Film.mp4"))
	if err != nil || !bytes.Equal(got, want) {
		t.Error(err, len(got), len(want), states(a, n))
	}
	if len(ranges) != 3 || ranges[0] != "" || ranges[1] != "bytes=300000-" || ranges[2] != "bytes=600000-" {
		t.Error(ranges)
	}
}

func TestSoundCalledVideo(t *testing.T) {
	for kind, want := range map[string]bool{`audio/mp4; codecs="mp4a.40.2"`: true, `video/mp4; codecs="mp4a.40.5"`: true, `video/mp4; codecs="hvc1.1.6.L150"`: false, `video/mp4; codecs="avc1.64001f, mp4a.40.2"`: false, `video/mp4`: false} {
		if onlySound(kind) != want {
			t.Error(kind)
		}
	}
}

// Torrents wait, pause and go on like everything else, and keep their pieces in a pause.
func TestTorrentInQueue(t *testing.T) {
	a, h := bookApp(t, box{})
	h.folder = t.TempDir()
	a.Store.Update(func(s *settings.Settings) { s.LoadsAtOnce = 1 })
	old := runTorrent
	defer func() { runTorrent = old }()
	var runs atomic.Int32
	finish := make(chan bool)
	runTorrent = func(j *torrent.Job, ctx context.Context, tell func(torrent.State)) (string, error) {
		runs.Add(1)
		at := filepath.Join(j.Dir, "files", "film.mp4")
		if b, _ := os.ReadFile(at); runs.Load() == 2 && string(b) != "half" {
			t.Error("the pieces are gone after a pause")
		}
		os.MkdirAll(filepath.Dir(at), 0o755)
		os.WriteFile(at, []byte("half"), 0o644)
		tell(torrent.State{Got: 1, Size: 2})
		select {
		case <-finish:
			return at, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	add := func(name string) {
		a.offerMagnet(1, "magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn="+name)
		a.startTorrent()
	}
	add("One")
	add("Two")
	one, two := 1000001, 1000002
	if s := states(a, one, two); s != "going waiting" {
		t.Error(s)
	}
	a.loadsDo("pause", []int{two})
	untilSo(t, "it runs", func() bool { return runs.Load() == 1 })
	a.loadsDo("pause", []int{one})
	if s := states(a, one, two); s != "paused paused" {
		t.Error(s)
	}
	a.loadsDo("resume", []int{one})
	untilSo(t, "it goes on", func() bool { return runs.Load() == 2 })
	finish <- true
	untilSo(t, "it is done", func() bool { return states(a, one) == "done" })
	if b, err := os.ReadFile(filepath.Join(h.folder, "One.mp4")); string(b) != "half" {
		t.Error(err)
	}
	a.loadsDo("drop", []int{one, two})
	idle(t, a)
}
