package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/browser"
	"github.com/jamalxcode/kuwaitcocktail/internal/guard"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
	smallsound "github.com/jamalxcode/kuwaitcocktail/internal/sound"
)

// saving answers the save panel, so that nobody has to.
type saving struct {
	platform.Host
	dir string
}

var copied atomic.Value // what would be on the clipboard; the real one is left alone

func (s saving) Copy(text string) { copied.Store(text) }

var played atomic.Int32 // small sounds, which nobody hears in a test

func (s saving) Play(wav []byte) { played.Add(1) }

func (s saving) SavePath(_ context.Context, name, _ string) (string, error) {
	return filepath.Join(s.dir, name), nil
}

const playerPage = `<!doctype html><title>Player</title><video id="v" controls muted width="640" height="360"></video><script>
const ms=new MediaSource();v.src=URL.createObjectURL(ms);ms.onsourceopen=async()=>{
const all=await Promise.all(['v.mp4','a.mp4'].map(f=>fetch(f).then(r=>r.arrayBuffer())));
const bufs=[ms.addSourceBuffer('video/mp4; codecs="avc1.64000c"'),ms.addSourceBuffer('audio/mp4; codecs="mp4a.40.2"')];
await Promise.all(bufs.map((b,i)=>new Promise(r=>{b.onupdateend=r;b.appendBuffer(all[i])})));ms.endOfStream();v.play().catch(()=>{})}</script>`

// calmPage has ads, and recognizes the computer the way trackers do. FRAME is the same
// page on another site.
const calmPage = `<!doctype html><title>wait</title><div class="ad-slot" id="slot">BUY THIS</div><script src="/ad-shield/e/1.js"></script><p>News</p><div id="onetrust-banner-sdk">Cookies? <button onclick="document.body.dataset.said='yes'">OK</button><button id="onetrust-reject-all-handler" onclick="document.body.dataset.said='no'">Reject</button></div>FRAME<script>
const H=a=>{let h=0;for(const x of a)h=(h*31+x)|0;return h};
const draw="const g=c.getContext('2d');g.fillStyle='#f60';g.fillRect(10,10,100.5,50);g.fillStyle='#069';g.font='18px Arial';g.fillText('Cwm fjord',5,40);const d=g.getImageData(0,0,300,150).data;let h=0;for(const x of d)h=(h*31+x)|0;";
(async()=>{const c=document.createElement('canvas');c.width=300;c.height=150;const pic=new Function('c',draw+'return h')(c);
const o=new OfflineAudioContext(1,5000,44100),s=o.createOscillator(),k=o.createDynamicsCompressor();s.type='triangle';s.frequency.value=10000;s.connect(k);k.connect(o.destination);s.start();
const snd=H(new Uint8Array(new Float32Array((await o.startRendering()).getChannelData(0)).buffer));
const wk=await new Promise(r=>{const w=new Worker(URL.createObjectURL(new Blob(["const c=new OffscreenCanvas(300,150);"+draw+"postMessage(h)"])));w.onmessage=m=>r(m.data);setTimeout(()=>r('none'),1500)});
await new Promise(r=>setTimeout(r,700));
const me={pic,snd,wk,screen:screen.width+'x'+screen.height,page:innerWidth,shown:document.querySelector('#slot').offsetHeight>0,banner:document.querySelector('#onetrust-banner-sdk').offsetHeight>0,said:document.body.dataset.said||''};
if(top!==window)return parent.postMessage(me,'*');
if(document.querySelector('iframe'))me.frame=await new Promise(r=>{onmessage=m=>r(m.data);setTimeout(()=>r(null),3000)});
document.title=JSON.stringify(me)})()</script>`

type seenBy struct {
	Pic, Snd, Wk int64
	Screen       string
	Page         int
	Shown        bool
	Banner       bool
	Said         string
	Frame        *seenBy
}

// probe returns what ffprobe says of a file: its length and kinds of track.
func probe(p string) string {
	b, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration:stream=codec_type", "-of", "csv=p=0", p).CombinedOutput()
	if err != nil {
		return err.Error() + string(b)
	}
	return strings.Join(strings.Fields(string(b)), " ")
}

// mediaPart saves video and sound from pages, and meets bad addresses. Nothing leaves
// the machine: the bad addresses are stopped before they are looked up.
func mediaPart(out string) {
	dir, _ := os.MkdirTemp("", "kc-e2e-media")
	files := http.FileServer(http.Dir("internal/media/testdata"))
	var ads atomic.Int32
	var other string // the same server under another name, so another site
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		html := func(s string) { w.Header().Set("Content-Type", "text/html; charset=utf-8"); io.WriteString(w, s) }
		if feed(w, r, other) || queued(w, r) {
			return
		}
		switch r.URL.Path {
		case "/file":
			http.SetCookie(w, &http.Cookie{Name: "pass", Value: "1", Path: "/"})
			html(`<!doctype html><title>A / film</title><video src="/member.mp4" width="640" height="360" controls></video><a href="/song.mp3">A song</a>`)
		case "/member.mp4":
			if c, err := r.Cookie("pass"); err != nil || c.Value != "1" {
				http.Error(w, "members only", 403)
				return
			}
			http.ServeFile(w, r, "internal/media/testdata/v.mp4")
		case "/slow":
			html(`<!doctype html><title>Slow</title><video src="/slow.mp4" width="640" height="360" controls preload="none"></video>`)
		case "/slow.mp4": // takes its time, as large files do
			b, _ := os.ReadFile("internal/media/testdata/v.mp4")
			w.Header().Set("Content-Type", "video/mp4")
			w.Header().Set("Content-Length", fmt.Sprint(len(b)))
			for i := range 40 {
				w.Write(b[len(b)*i/40 : len(b)*(i+1)/40])
				w.(http.Flusher).Flush()
				select {
				case <-r.Context().Done():
					return
				case <-time.After(150 * time.Millisecond):
				}
			}
		case "/hls":
			html(`<!doctype html><title>Stream</title><video src="/ts.m3u8" width="640" height="360" controls></video>`)
		case "/mse":
			html(playerPage)
		case "/locked.m3u8":
			io.WriteString(w, "#EXTM3U\n#EXT-X-KEY:METHOD=SAMPLE-AES,URI=\"skd://x\"\n#EXTINF:2,\nts0.ts\n#EXT-X-ENDLIST\n")
		case "/locked":
			html(`<!doctype html><title>Locked</title><video src="/locked.m3u8" width="640" height="360"></video>`)
		case "/tor":
			html(`<!doctype html><title>Tor</title><a id="m" href="magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567&dn=Free+film">Magnet</a> <a id="t" href="/free.torrent">File</a>`)
		case "/free.torrent":
			if _, err := r.Cookie("pass"); err != nil {
				http.Error(w, "members only", 403)
				return
			}
			w.Header().Set("Content-Type", "application/x-bittorrent")
			io.WriteString(w, "d4:infod6:lengthi5000000e4:name13:Free song.mp312:piece lengthi16384e6:pieces0:ee")
		case "/calm":
			html(strings.Replace(calmPage, "FRAME", `<iframe src="`+other+`/calm-in"></iframe>`, 1))
		case "/calm-in":
			html(strings.Replace(calmPage, "FRAME", "", 1))
		case "/ad-shield/e/1.js":
			ads.Add(1)
		case "/float":
			html(`<!doctype html><title>Float</title><p>Text</p><iframe src="` + other + `/float-in" width="660" height="380"></iframe>`)
		case "/float-in":
			html(`<!doctype html><title>In</title><video src="/v.mp4" width="640" height="360" muted loop autoplay playsinline disablepictureinpicture></video>`)
		case "/scam":
			html(`<!doctype html><title>!!</title><h1>WARNING: Your Mac is infected with 3 viruses</h1><p>Call Apple Support now: (800) 555-0199</p>`)
		case "/pops":
			html(`<!doctype html><title>Pops</title><script>document.title='notes='+(window.Notification?Notification.permission:'none')+' bridge='+!!window.webkit?.messageHandlers?.kcPlay</script>`)
		default:
			files.ServeHTTP(w, r)
		}
	}))
	other = strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	st, _ := settings.Open(dir)
	st.Update(func(s *settings.Settings) { s.Toured, s.LoadsTab = true, false })
	native, err := platform.New()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	host := saving{native, filepath.Join(dir, "saved")}
	os.Mkdir(host.dir, 0o755)
	app := browser.New(host, st, memory{}, "http://127.0.0.1:1")
	ready := make(chan bool, 1)
	app.OnUIReady = func() { ready <- true }
	ui := func(cmd string, kv ...any) {
		m := map[string]any{"cmd": cmd}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		b, _ := json.Marshal(m)
		app.HandleUI(string(b))
	}
	go func() {
		defer func() {
			fmt.Printf("\n%d failed\n", failed)
			os.RemoveAll(dir)
			os.Exit(min(failed, 1))
		}()
		select {
		case <-ready:
		case <-time.After(20 * time.Second):
			check(false, "media part starts")
			return
		}
		time.Sleep(600 * time.Millisecond)
		eval := func(js string) string { // reads the interface by way of a setting
			native.EvalUI("save({search:'x'+(()=>{try{return " + js + "}catch(e){return 'error '+e}})()})")
			for range 40 {
				time.Sleep(50 * time.Millisecond)
				if s := st.Get().Search; strings.HasPrefix(s, "x") {
					st.Update(func(s *settings.Settings) { s.Search = "duckduckgo" })
					return s[1:]
				}
			}
			return ""
		}
		open := func(p string) {
			ui("go", "text", srv.URL+p)
			time.Sleep(1300 * time.Millisecond)
		}
		look := func() string {
			native.EvalUI("closeMenu();post('media')")
			time.Sleep(700 * time.Millisecond)
			return eval("$('#pop').innerText")
		}
		wait := func(name string) string {
			p := filepath.Join(host.dir, name)
			for range 150 {
				if _, err := os.Stat(p); err == nil {
					time.Sleep(100 * time.Millisecond)
					return p
				}
				time.Sleep(100 * time.Millisecond)
			}
			return "no " + name + "; downloads: " + eval("JSON.stringify([...loads.values()])")
		}
		_, noProbe := exec.LookPath("ffprobe")
		sound := func(p, want, kinds, what string) {
			if _, err := os.Stat(p); err != nil {
				check(false, what, p)
			} else if noProbe == nil {
				got := probe(p)
				check(strings.Contains(got, want) && strings.Count(got, "video") == strings.Count(kinds, "v") && strings.Count(got, "audio") == strings.Count(kinds, "a"), what, got)
			}
		}

		ui("go", "text", srv.URL+"/file") // the first page waits until the blocker is ready
		for range 100 {
			if eval("cur().title") == "A / film" {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		mine := app.Agent.Browser.Tabs()[0].ID
		if os.Getenv("KC_PART") == "queue" {
			queueTest{native: native, into: native.(interface{ SaveInto(string) }).SaveInto, set: func(f func(*settings.Settings)) { st.Update(f) }, dir: host.dir, out: out, tab: func() int { return app.Agent.Browser.Tabs()[0].ID }, eval: eval, open: open, wait: wait,
				shot: func(n string) { shot(host, 0, out+"/"+n+".jpg") }, menu: func(sel string) string { return menuOf(native, app.Agent.Browser.Tabs()[0].ID, sel, "Save Video…") }}.run()
			return
		}
		if _, err := native.Call(context.Background(), mine, 0, "skip", map[string]any{"video": "", "parts": [][2]float64{{0, 4}}}); err != nil {
			check(false, "sponsors", err)
		}
		at, _ := native.RunScript(context.Background(), mine, "const v=document.querySelector('video');v.muted=true;await v.play();await new Promise(r=>setTimeout(r,900));const t=v.currentTime;v.pause();return t>=4?'after':'at '+t")
		check(strings.Contains(at, "after"), "a marked part of a video is jumped over", at)
		txt := look()
		shot(host, 0, out+"/media-menu.jpg")
		check(strings.Contains(txt, "Save video") && strings.Contains(txt, "A song"), "video and sound on a page are listed", txt)
		ui("mediaSave", "id", 0)
		sound(wait("A film.mp4"), "6.0", "v", "a video file is saved, with the site’s cookie")
		open("/hls")
		look()
		ui("mediaSave", "id", 0)
		sound(wait("Stream.mp4"), "6.", "va", "a stream is saved as one file")
		ui("mediaSave", "id", 0, "on", true)
		sound(wait("Stream.m4a"), "6.", "a", "only its sound is saved")
		open("/mse")
		txt = look()
		check(strings.Contains(txt, "Saved as it plays"), "a player fed in parts is recognised", txt)
		ui("mediaSave", "id", 0)
		time.Sleep(3 * time.Second)
		shot(host, 0, out+"/capture.jpg")
		ui("mediaEnd", "on", true)
		sound(wait("Player.mp4"), "6.", "va", "a player fed in parts is saved")
		open("/locked")
		look()
		ui("mediaSave", "id", 0)
		time.Sleep(900 * time.Millisecond)
		l := eval("[...loads.values()].at(-1).error")
		check(strings.Contains(l, "protects"), "a protected stream is refused", l)

		// Right-clicking a video, also where the site has a cover and a menu of its own.
		native.EvalUI("closeMenu()") // a click outside an open menu only closes it
		open("/feed")
		time.Sleep(700 * time.Millisecond)
		post := app.Agent.Browser.Tabs()[0].ID
		m := menuOf(native, post, "#b", "Save Video…")
		check(strings.HasPrefix(m, "Save Video…|Save Only Its Sound…|"), "a right-click on a video offers to save it", m)
		sound(wait("Harbour News - The harbour opens again see it - 2026-12-31.mp4"), "6.", "va", "the one that was clicked is saved, named after its post")
		if noProbe == nil {
			b, _ := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=duration", "-of", "csv=p=0", filepath.Join(host.dir, "Harbour News - The harbour opens again see it - 2026-12-31.mp4")).Output()
			check(len(strings.Fields(string(b))) == 2 && strings.Count("\n"+string(b), "\n6.")+strings.Count("\n"+string(b), "\n5.9") == 2, "and is no longer than it was", string(b))
		}
		menuOf(native, post, "#a", "Save Video…")
		sound(wait("Some Radio - Another post with a film - 2026-12-30.mp4"), "6.0", "v", "the other one is another video")
		m = menuOf(native, post, "#f", "Save Video…")
		sound(wait("Framed.mp4"), "6.0", "v", "one in a frame of another site is saved")
		check(eval("cur().title") == "Home", "the site’s menu stays away from videos", eval("cur().title"))
		m = menuOf(native, post, "#words", "")
		time.Sleep(300 * time.Millisecond)
		check(!strings.Contains(m, "Save Video") && eval("cur().title") == "the site’s own menu", "and keeps the rest of its page", m, eval("cur().title"))

		// A player that is fed in parts runs through by itself, and the page is given back.
		open("/mse")
		native.RunScript(context.Background(), post, "const v=document.querySelector('video');v.muted=false;v.pause();v.currentTime=2;await new Promise(r=>setTimeout(r,300))")
		os.Remove(filepath.Join(host.dir, "Player.mp4"))
		menuOf(native, post, "#v", "Save Video…")
		sound(wait("Player.mp4"), "6.", "va", "a player fed in parts is saved without waiting for it")
		time.Sleep(500 * time.Millisecond)
		got1, _ := native.RunScript(context.Background(), post, "const v=document.querySelector('video');return [v.paused,v.muted,v.playbackRate,Math.round(v.currentTime)].join()")
		check(got1 == `"true,true,1,2"` && eval("$('#capt').hidden") == "true", "and the page is back where it was", got1) // this page starts silent
		open("/mixed")
		menuOf(native, post, "#v", "Save Video…")
		mixed := wait("Mixed.mp4")
		sound(mixed, "6.", "v", "one that changes its quality is saved")
		if noProbe == nil {
			b, _ := exec.Command("ffprobe", "-v", "error", "-show_entries", "frame=width", "-of", "csv=p=0", mixed).Output()
			w := strings.Fields(strings.ReplaceAll(string(b), ",", ""))
			check(len(w) > 100 && len(slices.Compact(w)) == 1, "as one picture of one size", len(w), slices.Compact(w))
		}
		open("/shelf")
		menuOf(native, post, "a", "Save Video…")
		sound(wait("A day at sea.mp4"), "6.", "va", "a picture that leads to a video saves that video")
		time.Sleep(600 * time.Millisecond)
		check(eval("tabs.length+' '+cur().title") == "1 Shelf", "and its page closes again", eval("tabs.length+' '+cur().title"))

		// What the user removes stays away.
		open("/clutter")
		shown := func(want string) bool {
			got := ""
			for range 20 {
				got, _ = native.RunScript(context.Background(), post, "const s=q=>document.querySelector(q)?.getClientRects().length?1:0;return [s('#win'),s('.promo-box'),s('iframe'),s('li:nth-child(2)'),s('#p'),getComputedStyle(document.body).overflowY].join(' ')")
				if strings.Trim(got, `"`) == want {
					return true
				}
				time.Sleep(100 * time.Millisecond)
			}
			fmt.Println("shown", got, "want", want)
			return false
		}
		gone := "Remove This for Good"
		still := slices.Clone(smallsound.Get("pin"))
		clear(still[44:])
		native.Play(still) // for real, but without a sound
		quiet := played.Load()
		ui("settings", "value", map[string]any{"sounds": true})
		time.Sleep(300 * time.Millisecond)
		check(quiet == 0 && played.Load() == 1, "sounds are off at first, and turning them on plays one", quiet, played.Load())
		m = menuOf(native, post, "#join", gone)
		check(strings.HasSuffix(m, "|"+gone), "a right-click anywhere offers to remove it", m)
		check(shown("0 1 1 1 1 auto"), "a window over the page goes, and the page scrolls again")
		check(played.Load() == 2, "with a small sound", played.Load())
		check(strings.Contains(eval("$('#toast').textContent"), "Your first"), "and a count", eval("$('#toast').textContent"))
		shot(host, 0, out+"/removed.jpg")
		menuOf(native, post, "#buy", gone)
		check(shown("0 0 1 1 1 auto"), "an advert goes as a whole")
		for i := range 6 { // it crumples and flies away
			time.Sleep(90 * time.Millisecond)
			shot(native, post, fmt.Sprintf("%s/crumple-%d.jpg", out, i))
		}
		check(strings.Contains(eval("$('#toast').textContent"), "2 so far"), "the count goes up", eval("$('#toast').textContent"))
		left := ""
		for range 20 {
			if left, _ = native.RunScript(context.Background(), post, "return document.documentElement.children.length"); left == "2" {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		check(left == "2", "and leaves nothing on the page", left)
		menuOf(native, post, "iframe", gone)
		check(shown("0 0 0 1 1 auto"), "a frame of another site goes too")
		menuOf(native, post, "li:nth-child(2)", gone)
		check(shown("0 0 0 0 1 auto"), "a part without a lasting name goes for now")
		note := eval("$('#toast').textContent")
		check(strings.Contains(note, "may come back") && strings.Contains(note, "Undo"), "and the message says so", note)
		all, _ := native.Call(context.Background(), post, 0, "remove", map[string]any{"x": 2, "y": 2})
		check(strings.Contains(all, `"done":false`) && shown("0 0 0 0 1 auto"), "the page itself stays", all)
		open("/clutter")
		check(shown("0 0 0 1 1 auto"), "all with a name are gone on the next visit")
		menuOf(native, post, "#p", gone)
		check(shown("0 0 0 1 0 auto"), "a piece of text can go")
		native.EvalUI("$('#toast button').click()")
		check(shown("0 0 0 1 1 auto"), "Undo brings the last one back, only that")
		ui("site")
		time.Sleep(500 * time.Millisecond)
		check(strings.Contains(eval("$('#site').innerText"), "Removed by you"), "the shield counts them", eval("$('#site').innerText"))
		native.EvalUI("[...document.querySelectorAll('#site button')].find(b => b.textContent === 'Show again').click()")
		check(shown("1 1 1 1 1 hidden"), "and shows them all again")
		native.RunScript(context.Background(), post, "document.querySelector('#win').remove()")
		m = menuOf(native, post, "#cover", "Copy Text in Picture")
		began := time.Now()
		for range 300 {
			if copied.Load() != nil {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		words, _ := copied.Load().(string)
		check(words == "The harbour opens at nine\nBring your own boat", "the words in a picture are copied, also below a cover", words, m, time.Since(began))
		fmt.Println("reading took", time.Since(began).Round(100*time.Millisecond))
		time.Sleep(200 * time.Millisecond)
		note = eval("$('#toast').textContent")
		check(strings.Contains(note, "Copied 9 words") && strings.Contains(note, "Translate"), "with an offer to translate them", note)
		shot(host, 0, out+"/words.jpg")

		// A download opens a tab of its own, which tells how far it is.
		open("/slow")
		st.Update(func(s *settings.Settings) { s.LoadsTab = true })
		had := len(app.Agent.Browser.Tabs())
		look()
		ui("mediaSave", "id", 0)
		time.Sleep(3500 * time.Millisecond)
		got := eval("[cur().shows, !$('#loads').hidden, $('#home').hidden, document.querySelector('.tab.dl .ttl').textContent, $('#loads .ld small').textContent, $('#url').value].join('|')")
		check(regexp.MustCompile(`^loads\|true\|true\|\d+% · Slow\.mp4\|127\.0\.0\.1[:\d]* · \d+% · .* of .*/s · (about|less).*left\|Downloads$`).MatchString(got) && len(app.Agent.Browser.Tabs()) == had+1, "a download opens a tab that says how far it is", got)
		shot(host, 0, out+"/loads.jpg")
		native.EvalUI("window.kept = $('#loads .ld .btn')")
		ui("activate", "tab", app.Agent.Browser.Tabs()[0].ID)
		wait("Slow.mp4")
		time.Sleep(400 * time.Millisecond)
		got = eval("[cur().shows, $('#loads').hidden, document.querySelector('.tab.dl .ttl').textContent].join('|')")
		check(got == "|true|✓ Downloads done", "and says so when it is done, from behind", got)
		shot(host, 0, out+"/loads-done.jpg")
		native.EvalUI("show('loads')")
		time.Sleep(400 * time.Millisecond)
		got = eval("[cur().shows, tabs.length, document.querySelector('.tab.dl .ttl').textContent, $('#loads .ld').innerText].join('|')")
		check(strings.HasPrefix(got, fmt.Sprintf("loads|%d|Downloads|MP4\nSlow.mp4", had+1)) && strings.Contains(got, "Done") && strings.Contains(got, "Show in Finder"), "the Downloads button goes to the same tab", got)
		shot(host, 0, out+"/loads-list.jpg")
		ui("go", "text", srv.URL+"/file")
		time.Sleep(900 * time.Millisecond)
		got = eval("[tabs.length, !!tabs.find(t => t.shows), cur().title].join('|')")
		check(got == fmt.Sprintf("%d|true|A / film", had+2), "an address typed there opens beside it", got)
		for _, t := range app.Agent.Browser.Tabs()[1:] {
			ui("close", "tab", t.ID)
		}
		time.Sleep(600 * time.Millisecond)
		check(eval("[tabs.length, !!cur().shows].join('|')") == fmt.Sprintf("%d|false", 1), "it closes like any tab")
		st.Update(func(s *settings.Settings) { s.LoadsTab = false })

		open("/tor") // offered only; nothing is fetched from anyone
		tab := app.Agent.Browser.Tabs()[0].ID
		native.RunScript(context.Background(), tab, "document.querySelector('#m').click()")
		time.Sleep(600 * time.Millisecond)
		txt = eval("$('#torr').hidden+' '+$('#torr').innerText")
		shot(host, 0, out+"/torrent.jpg")
		check(strings.HasPrefix(txt, "false Free film") && strings.Contains(txt, "IP address"), "a magnet link asks first", txt)
		ui("torrentNo")
		native.RunScript(context.Background(), tab, "document.querySelector('#t').click()")
		time.Sleep(900 * time.Millisecond)
		txt = eval("$('#torr').innerText")
		check(strings.Contains(txt, "Free song.mp3") && strings.Contains(txt, "MB"), "a torrent file is opened instead of saved", txt)
		ui("torrentNo")
		native.EvalUI("$('#torr').hidden=true;layout()")

		if os.Getenv("KC_RECORD") != "" { // only where macOS already allows it
			os.Remove(filepath.Join(host.dir, "Player.mp4"))
			open("/mse")
			out1, e1 := native.RunScript(context.Background(), app.Agent.Browser.Tabs()[0].ID, "const v=document.querySelector('video');v.muted=false;v.volume=.05;v.loop=true;await v.play().catch(e=>{v.err=String(e)});await new Promise(r=>setTimeout(r,500));return [v.muted,v.volume,v.paused,v.currentTime,v.err,v.webkitAudioDecodedByteCount].join()")
			fmt.Println("player:", out1, e1, "(silent in a test: macOS credits its sound to the program that started it)")
			ui("record", "id", 1)
			time.Sleep(4 * time.Second)
			shot(host, 0, out+"/recording.jpg")
			ui("recordStop")
			p := wait("Player.mp4")
			time.Sleep(time.Second)
			fmt.Println("recording:", probe(p))
			b, _ := os.ReadFile(p)
			os.WriteFile(out+"/recording.mp4", b, 0o644)
		}

		// Ads, and recognizing this Mac
		calm := func() (s seenBy) {
			for range 50 {
				if json.Unmarshal([]byte(eval("cur().title")), &s) == nil {
					return
				}
				time.Sleep(100 * time.Millisecond)
			}
			check(false, "the test page answers", eval("cur().title+cur().err"))
			return
		}
		ui("go", "text", srv.URL+"/calm")
		time.Sleep(time.Second)
		one := calm()
		check(ads.Load() == 0 && !one.Shown, "an ad is not loaded and its box is gone", fmt.Sprint(ads.Load(), one.Shown))
		check(!one.Banner && one.Said == "no" && one.Frame != nil && one.Frame.Said == "no", "a cookie banner is hidden and told no, in frames too", fmt.Sprintf("%+v %+v", one, one.Frame))
		ui("go", "text", other+"/calm-in")
		time.Sleep(time.Second)
		two := calm()
		ui("go", "text", srv.URL+"/calm")
		time.Sleep(time.Second)
		calm()
		ui("site")
		time.Sleep(600 * time.Millisecond)
		txt = eval("$('#site').innerText")
		shot(host, 0, out+"/site.jpg")
		check(strings.Contains(txt, "Ad blocker") && strings.Contains(txt, "Disguise this Mac"), "both can be turned off for a site", txt)
		ui("sitePlain")
		time.Sleep(1200 * time.Millisecond)
		bare := calm()
		ui("siteAds")
		ui("siteBanners")
		time.Sleep(1200 * time.Millisecond)
		with := calm()
		check(with.Banner && with.Said == "", "banners appear where the user wants them", fmt.Sprintf("%+v", with))
		check(one.Pic != bare.Pic && one.Snd != bare.Snd && one.Wk != bare.Wk, "drawings and sound carry noise, in workers too", fmt.Sprintf("%+v %+v", one, bare))
		check(one.Pic != two.Pic && one.Snd != two.Snd, "two sites see two different computers", fmt.Sprintf("%+v %+v", one, two))
		check(one.Frame != nil && bare.Frame != nil && one.Frame.Pic != bare.Frame.Pic, "a frame sees noise too", fmt.Sprintf("%+v %+v", one.Frame, bare.Frame))
		check(one.Screen != bare.Screen, "the size of the screen is hidden", one.Screen+" "+bare.Screen)
		check(ads.Load() > 0 && with.Shown, "ads appear where the user allows them", fmt.Sprint(ads.Load(), with.Shown))
		ui("siteAds")
		ui("siteBanners")
		ui("sitePlain")
		time.Sleep(1200 * time.Millisecond)
		n := ads.Load()
		ui("nav", "text", "reload")
		time.Sleep(1200 * time.Millisecond)
		again := calm()
		check(!again.Shown && ads.Load() == n && again.Pic != bare.Pic, "and both can be turned on again", fmt.Sprintf("%+v", again))

		if os.Getenv("KC_FLOAT") != "" { // shows a small window for a few seconds
			open("/float")
			time.Sleep(time.Second)
			ui("float")
			time.Sleep(2500 * time.Millisecond)
			txt = eval("$('#floatb').title")
			check(strings.HasPrefix(txt, "Put"), "a video in a frame floats, even if its page forbids it", txt+eval("$('#toast')?.innerText"))
			ui("new")
			time.Sleep(1500 * time.Millisecond)
			check(strings.HasPrefix(eval("$('#floatb').title"), "Put"), "and stays while another tab is used")
			ui("float")
			time.Sleep(2 * time.Second)
			check(strings.HasPrefix(eval("$('#floatb').title"), "Float"), "and goes back")
			ui("close")
			time.Sleep(300 * time.Millisecond)
		}

		open("/pops")
		txt = eval("cur().title")
		check((strings.Contains(txt, "notes=denied") || strings.Contains(txt, "notes=none")) && strings.Contains(txt, "bridge=false"), "sites cannot ask to send notifications", txt)

		// Addresses
		native.EvalUI("closeMenu()")
		warned := func() string { return eval("cur().warn?.kind+' '+$('#fail').innerText.replaceAll('\\n',' ')") }
		ui("go", "text", "https://gogle.com/", "on", true)
		time.Sleep(700 * time.Millisecond)
		txt = warned()
		shot(host, 0, out+"/warn-typo.jpg")
		check(strings.HasPrefix(txt, "typo") && strings.Contains(txt, "Go to google.com"), "a mistyped address is questioned", txt)
		ui("retreat")
		time.Sleep(300 * time.Millisecond)
		txt = eval("cur().url+' '+$('#fail').hidden")
		check(strings.HasSuffix(txt, "/pops true"), "go back returns to the page before", txt)
		ui("go", "text", "https://paypal.com.login-check.xyz/")
		time.Sleep(600 * time.Millisecond)
		txt = warned()
		shot(host, 0, out+"/warn-fake.jpg")
		check(strings.HasPrefix(txt, "brand"), "a well-known name in the wrong place is stopped", txt)
		ui("ownList", "text", "0.0.0.0 blocked.example.com\n")
		time.Sleep(600 * time.Millisecond)
		ui("go", "text", "https://www.blocked.example.com/")
		time.Sleep(600 * time.Millisecond)
		txt = warned()
		check(strings.HasPrefix(txt, "own"), "the user’s own list is used", txt)
		why := app.Agent.Browser.Danger("https://blocked.example.com/x")
		check(why != "", "the assistant may not go there")
		r, c := context.WithTimeout(context.Background(), 20*time.Second)
		id := guard.ID([]byte("e2e"))
		check(native.Rules(r, "threats", id, guard.Rules([]string{"a.com"})) == nil && native.Rules(r, "threats", id, "") == nil && native.Rules(r, "home", guard.ID([]byte("h")), guard.HomeRules()) == nil, "WebKit takes the lists and remembers them")
		native.Rules(r, "threats", "", "")
		time.Sleep(500 * time.Millisecond)
		check(native.Rules(r, "threats", id, "") != nil, "a list that was turned off is deleted")
		c()
		native.EvalUI("kc.menu('settings');setMore=true;sift();setTimeout(()=>{[...document.querySelectorAll('#settings h2')].find(h=>h.textContent.startsWith('Dangerous')).scrollIntoView()},100)")
		time.Sleep(700 * time.Millisecond)
		shot(host, 0, out+"/settings-shield.jpg")
	}()
	app.Run()
}
