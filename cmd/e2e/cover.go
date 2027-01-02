package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"
)

// coverChecks puts another window over the browser, as switching to another desktop does.
// WebKit may then stop drawing a silent page, but not one that plays.
func coverChecks(r *rig) {
	film, err := os.ReadFile(os.Getenv("KC_VIDEO"))
	if err != nil {
		check(false, "KC_VIDEO is a video with sound", err)
		return
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if strings.HasSuffix(q.URL.Path, ".mp4") {
			w.Header().Set("Content-Type", "video/mp4")
			http.ServeContent(w, q, "a.mp4", time.Time{}, strings.NewReader(string(film)))
			return
		}
		w.Header().Set("Content-Type", "text/html")
		// Far too quiet to hear.
		io.WriteString(w, `<title>Film</title><video loop playsinline src=a.mp4 width=400></video><script>const v=document.querySelector('video');v.volume=.001;let n=0;const f=()=>{n++;v.requestVideoFrameCallback(f)};v.requestVideoFrameCallback(f)</script>`)
	}))
	defer srv.Close()
	ask := func(js string) string {
		ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		got, err := r.host.RunScript(ctx, r.front().ID, "return ("+js+")")
		if err != nil {
			return err.Error()
		}
		return string(got)
	}
	cover(false)
	r.ui("go", "text", srv.URL+"/")
	time.Sleep(1500 * time.Millisecond)
	cover(true)
	time.Sleep(1500 * time.Millisecond)
	got := ask("document.visibilityState")
	check(strings.Contains(got, "hidden"), "a silent page rests while it is covered", got)
	cover(false)
	time.Sleep(time.Second)
	got = ask("(document.querySelector('video').play(), document.visibilityState)")
	time.Sleep(1500 * time.Millisecond)
	cover(true)
	time.Sleep(1500 * time.Millisecond)
	a := ask("document.visibilityState + document.querySelector('video').getVideoPlaybackQuality().totalVideoFrames")
	time.Sleep(time.Second)
	b := ask("document.visibilityState + document.querySelector('video').getVideoPlaybackQuality().totalVideoFrames")
	check(strings.Contains(a, "visible") && strings.Contains(b, "visible") && a != b, "a page that plays with sound goes on being drawn", got, a, b)
	ask("document.querySelector('video').pause()")
	for range 30 { // WebKit reports silence after a while
		time.Sleep(500 * time.Millisecond)
		if got = ask("document.visibilityState"); strings.Contains(got, "hidden") {
			break
		}
	}
	check(strings.Contains(got, "hidden"), "and rests once it is paused", got)
	cover(false)
}
