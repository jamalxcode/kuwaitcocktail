package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

// nextPage is like a feed of short videos: the one in view, whose parts are numbered with
// gaps and whose sound is called a video, and the next one, larger and loading already.
const nextPage = `<!doctype html><title>Short</title><div style="height:380px"><video muted id="v" width="640" height="360"></video></div><video muted id="w" width="640" height="360"></video><script>
const feed=(v,f,secs)=>{const ms=new MediaSource();v.src=URL.createObjectURL(ms);ms.onsourceopen=async()=>{const all=await Promise.all([f,'/a.mp4'].map(f=>fetch(f).then(r=>r.arrayBuffer()).then(b=>new Uint8Array(b))));
for(const u of all){let n=0;for(let i=0;i<u.length-8;i++)if(String.fromCharCode(...u.slice(i,i+4))==='mfhd')u[i+11]=n+=2}
const bufs=['avc1.64000c','mp4a.40.2'].map(c=>ms.addSourceBuffer('video/mp4; codecs="'+c+'"'));await Promise.all(bufs.map((b,i)=>new Promise(r=>{b.onupdateend=r;b.appendBuffer(all[i])})));if(secs)ms.duration=secs;else ms.endOfStream()}};
feed(w,'/v.mp4',30);feed(v,'/low.mp4')</script>`

// namedPage names the file of its video in its data. THIS is the video, FILE its address.
const namedPage = `<!doctype html><title>Named</title><script id="__UNIVERSAL_DATA_FOR_REHYDRATION__" type="application/json">{"__DEFAULT_SCOPE__":{"webapp.video-detail":{"itemInfo":{"itemStruct":{"id":"THIS","video":{"playAddr":"","bitrateInfo":[{"PlayAddr":{"Width":10,"Height":10,"DataSize":"9","UrlList":["http://127.0.0.1:1/small.mp4"]}},{"PlayAddr":{"Width":640,"Height":360,"DataSize":"1","UrlList":["FILE"]}}]}}}}}}</script>
<div id="xgwrapper-0-SHOWN"><video muted id="v" width="640" height="360"></video></div><script>
const ms=new MediaSource();v.src=URL.createObjectURL(ms);ms.onsourceopen=async()=>{const b=ms.addSourceBuffer('video/mp4; codecs="avc1.64000c"');const d=await fetch('/low.mp4').then(r=>r.arrayBuffer());b.onupdateend=()=>{b.onupdateend=null;ms.endOfStream()};b.appendBuffer(d)}</script>`

// bulk is the content of the large files.
var bulk = bytes.Repeat([]byte("Kuwait Cocktail "), 1<<18) // 4 MB

var asked struct {
	sync.Mutex
	l []string
}

type slowFile struct{ *bytes.Reader }

func (s slowFile) Read(b []byte) (int, error) {
	time.Sleep(50 * time.Millisecond)
	return s.Reader.Read(b[:min(len(b), 32<<10)])
}

func queued(w http.ResponseWriter, r *http.Request) bool {
	html := func(s string) { w.Header().Set("Content-Type", "text/html; charset=utf-8"); io.WriteString(w, s) }
	page := func(id, shown, file string) {
		html(strings.NewReplacer("THIS", id, "SHOWN", shown, "FILE", "http://"+r.Host+file).Replace(namedPage))
	}
	const a, b = "7725000000000000001", "7725000000000000002"
	switch p := r.URL.Path; {
	case p == "/next":
		html(nextPage)
	case p == "/named":
		page(a, a, "/member.mp4")
	case p == "/named-further":
		page(a, b, "/gone.mp4")
	case p == "/@_/video/"+b:
		page(b, b, "/member.mp4")
	case p == "/named-gone":
		page(a, a, "/gone.mp4")
	case p == "/gone.mp4":
		http.Error(w, "gone", 404)
	case p == "/files":
		html(`<!doctype html><title>Files</title>` + func() (s string) {
			for i := range 5 {
				s += fmt.Sprintf(`<p><a id="f%d" href="/bulk/file-%d.zip">File %d</a>`, i+1, i+1, i+1)
			}
			return
		}())
	case strings.HasPrefix(p, "/bulk/"):
		asked.Lock()
		asked.l = append(asked.l, filepath.Base(p)+" "+r.Header.Get("Range"))
		asked.Unlock()
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", "attachment")
		w.Header().Set("ETag", `"one"`)
		http.ServeContent(w, r, "", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), slowFile{bytes.NewReader(bulk)})
	default:
		return false
	}
	return true
}

type queueTest struct {
	native platform.Host
	into   func(string) // where WebKit’s downloads go
	set    func(func(*settings.Settings))
	dir    string
	out    string
	tab    func() int
	eval   func(string) string
	open   func(string)
	wait   func(string) string
	shot   func(string)
	menu   func(string) string
}

func (q queueTest) run() {
	wide := func(p string) string {
		b, _ := exec.Command("ffprobe", "-v", "error", "-select_streams", "v", "-show_entries", "stream=width,duration", "-of", "csv=p=0", p).Output()
		return strings.TrimSpace(string(b))
	}
	_, none := exec.LookPath("ffprobe")
	q.open("/next")
	q.menu("#v")
	if got := wide(q.wait("Short.mp4")) + " " + probe(filepath.Join(q.dir, "Short.mp4")); none == nil {
		check((strings.HasPrefix(got, "160,6.") || strings.HasPrefix(got, "160,5.9")) && strings.Contains(got, "audio"), "beside the next video of a feed the right one is saved, whole", got)
	}
	for i, p := range []string{"/named", "/named-further", "/named-gone"} {
		os.Remove(filepath.Join(q.dir, "Named.mp4"))
		q.open(p)
		q.native.RunScript(context.Background(), q.tab(), "document.documentElement.dataset.same='yes'")
		q.menu("#v")
		got := wide(q.wait("Named.mp4"))
		same, _ := q.native.RunScript(context.Background(), q.tab(), "return document.documentElement.dataset.same||'no'")
		want := []string{`320 "yes"`, `320 "yes"`, `160 "no"`}[i]
		if none == nil {
			w, _, _ := strings.Cut(got, ",")
			check(w+" "+same == want, "a file the page names is fetched, or else saved as it plays", p, got, same)
		}
	}

	// A torrent is added from the same page, and asks first.
	q.native.EvalUI("show('loads')")
	time.Sleep(400 * time.Millisecond)
	q.native.EvalUI("torRow.hidden = false; torLink.value = 'magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=Free+film'")
	time.Sleep(200 * time.Millisecond)
	q.shot("queue-torrent")
	q.native.EvalUI("torRow.querySelector('.btn').click()")
	time.Sleep(500 * time.Millisecond)
	offer := q.eval("[$('#torr').hidden, $('#torr').innerText.slice(0, 9), cur().shows, torRow.hidden].join()")
	check(offer == "false,Free film,loads,true", "a magnet link is added from the Downloads page, and asks first", offer)
	q.native.EvalUI("post('torrentNo'); $('#torr').hidden = true; layout(); post('close', { tab: active })")
	time.Sleep(300 * time.Millisecond)

	// Downloads of WebKit itself stand in the queue.
	q.native.EvalUI("post('loadsClear')")
	q.set(func(s *settings.Settings) { s.LoadsAtOnce = 2 })
	q.into(q.dir)
	defer q.into("")
	q.open("/files")
	tab := q.tab()
	for i := range 4 {
		q.native.RunScript(context.Background(), tab, fmt.Sprintf("document.querySelector('#f%d').click()", i+1))
		time.Sleep(250 * time.Millisecond)
	}
	states := func() string {
		return q.eval("[...loads.values()].map(d => d.name.slice(5, 6) + d.state).join(' ')")
	}
	is := func(want, what string) {
		got := ""
		for range 30 {
			if got = states(); got == want {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		check(got == want, what, got)
	}
	is("1going 2going 3waiting 4waiting", "two go at once and the others wait")
	q.native.EvalUI("show('loads')")
	time.Sleep(500 * time.Millisecond)
	got := q.eval("[...document.querySelectorAll('#loads .ld')].map(e => e.innerText.replace(/\\s+/g, ' ')).join('|') + '#' + $('#loads .ldsum span').textContent + '#' + $('#loadb i:not(.ring)').textContent")
	check(strings.Contains(got, "ZIP file-4.zip 127.0.0.1 · Waiting for its turn · 4.2 MB Start now Cancel") && strings.Contains(got, "Pause Cancel") && strings.Contains(got, "2 going · 2 waiting") && strings.HasSuffix(got, "#4"), "the list says so", got)
	q.shot("queue")
	click := func(js string) { q.native.EvalUI(js); time.Sleep(300 * time.Millisecond) }
	name := func(n int) string {
		return fmt.Sprintf("[...document.querySelectorAll('#loads .ld')].find(e => e.textContent.includes('file-%d'))", n)
	}
	click(name(1) + ".click(); loadTools[0].click()")
	is("1paused 2going 3going 4waiting", "the chosen one pauses and the next begins")
	click("loadTools[1].click()")
	is("1waiting 2going 3going 4waiting", "resumed, it waits for its turn")
	click(name(4) + ".querySelectorAll('.btn')[1].click()")
	is("1waiting 2going 3going 4stopped", "one that waits can be cancelled")
	click(name(4) + ".click(); loadTools[1].click()")
	click("chosen.clear(); loadTools[0].click()")
	is("1paused 2paused 3paused 4paused", "all pause at once")
	click("document.documentElement.style.colorScheme = 'dark'; " + name(2) + ".click()")
	q.shot("queue-paused")
	click("document.documentElement.style.colorScheme = ''; chosen.clear()")
	click("loadFind.value = 'file-3'; drawLoads()")
	got = q.eval("$('#loads .lds').innerText.match(/file-\\d/g).join()")
	check(got == "file-3", "the search finds one", got)
	click("loadFind.value = ''; drawLoads(); " + name(4) + ".click(); loadTools[2].click()")
	is("1paused 2paused 3paused", "one is taken off the list")
	_, err := os.Stat(filepath.Join(q.dir, "file-4.zip"))
	check(err != nil, "and leaves nothing behind")
	old := filepath.Join(q.dir, "file-5.zip")
	os.WriteFile(old, []byte("mine"), 0o644)
	q.set(func(s *settings.Settings) { s.LoadsAtOnce = 1 })
	click("post('loadsDo', { text: 'resume ' + [...loads.keys()][0] })")
	q.native.RunScript(context.Background(), tab, "document.querySelector('#f5').click()")
	time.Sleep(400 * time.Millisecond)
	click(name(5) + ".querySelectorAll('.btn')[1].click()")
	click(name(5) + ".querySelector('.btn').click()")
	is("1going 2paused 3paused 5waiting", "a cancelled one waits again")
	click(name(5) + ".querySelectorAll('.btn')[1].click()")
	b, _ := os.ReadFile(old)
	check(string(b) == "mine", "a file it would have replaced is still there", string(b))
	for i := range 12 { // at any moment of WebKit's own work
		q.native.EvalUI(fmt.Sprintf("post('loadsDo', { text: '%s ' + [...loads.keys()][0] })", []string{"pause", "resume"}[i%2]))
		time.Sleep(time.Duration(i*i) * time.Millisecond)
	}
	click("for (const w of ['pause', 'resume', 'pause', 'resume', 'pause']) post('loadsDo', { text: w + ' ' + [...loads.keys()][0] }); chosen.clear(); post('loadsClear')")
	time.Sleep(700 * time.Millisecond)
	is("1paused 2paused 3paused", "the last word counts when buttons are pressed quickly")
	q.set(func(s *settings.Settings) { s.LoadsAtOnce = 2 })
	click("chosen.clear(); drawLoads(); loadTools[1].click()")
	for range 200 {
		if states() == "1done 2done 3done" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	is("1done 2done 3done", "all go on to the end")
	for i := range 3 {
		b, err := os.ReadFile(filepath.Join(q.dir, fmt.Sprintf("file-%d.zip", i+1)))
		check(err == nil && bytes.Equal(b, bulk), "a paused file is whole in the end", i+1, len(b), len(bulk), err)
	}
	asked.Lock()
	l := strings.Join(asked.l, ", ")
	asked.Unlock()
	check(strings.Contains(l, "file-1.zip bytes=") && strings.Contains(l, "file-2.zip bytes="), "they went on where they were", l)
	click("loadTools[3].click()")
	got = q.eval("$('#loads').innerText")
	check(states() == "" && strings.Contains(got, "Your download list is empty") && strings.Contains(got, "As soon as you download something"), "clearing leaves an empty list", got)
	q.shot("queue-empty")
	q.native.EvalUI("post('close', { tab: active })")
	q.set(func(s *settings.Settings) { s.LoadsAtOnce = 3 })
	time.Sleep(300 * time.Millisecond)
}
