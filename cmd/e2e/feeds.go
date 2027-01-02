package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
)

// A reader of feeds without accounts keeps everything in the browser: the list of feeds and,
// much larger, the text of their articles. The user gives it a file with their feeds. After
// an update, and after quitting, the feeds have to be there.

// told lets a test report what only a person can do, such as choosing a file in a panel.
type told struct{ platform.Host }

var happens func(platform.Event)

func (t told) Run(html, rules string, on func(platform.Event)) {
	happens = on
	t.Host.Run(html, rules, on)
}

const feedsPage = `<!doctype html><title>Reader</title><p id=p>…</p><script>
const q = indexedDB.open('reader', 2); let db;
q.onupgradeneeded = () => { q.result.createObjectStore('kv'); q.result.createObjectStore('bodies'); };
const show = () => { const t = db.transaction(['kv', 'bodies']), a = t.objectStore('kv').get('subs'), b = t.objectStore('bodies').count(); t.oncomplete = () => p.textContent = (a.result ? a.result.length : 0) + ' feeds, ' + b.result + ' texts' + (a.result?.at(-1).more ? ', one more' : ''); };
q.onsuccess = () => { db = q.result; show(); };
const words = n => { let s = ''; while (s.length < n) s += Math.random().toString(36).slice(2) + ' <p>قارب</p> '; return s; };
// feeds: how many; each: the characters of text they come with
const give = (feeds, each) => { const t = db.transaction(['kv', 'bodies'], 'readwrite'); t.objectStore('kv').put(Array.from({ length: feeds }, (_, i) => ({ id: i, url: 'https://feed' + i + '.example/rss', title: 'Feed ' + i, items: Array.from({ length: 20 }, (_, j) => ({ t: 'Story ' + j, l: 'https://feed' + i + '.example/' + j })) })), 'subs');
  for (let i = 0; i < feeds; i++) t.objectStore('bodies').put({ a: words(each) }, 'f' + i); t.oncomplete = show; };
const more = () => { const t = db.transaction('kv', 'readwrite'), s = t.objectStore('kv'), g = s.get('subs'); g.onsuccess = () => s.put([...g.result, { id: -1, more: true }], 'subs'); t.oncomplete = show; };
</script>`

func feedsChecks(r *rig) {
	if u := os.Getenv("KC_READER"); u != "" {
		feedsLive(r, u)
		return
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if q.URL.Path == "/other" {
			io.WriteString(w, "<title>Other</title>Another place")
			return
		}
		io.WriteString(w, feedsPage)
	}))
	defer srv.Close()
	site := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	start := func(part, what string, want string, m map[string]string) map[string]string {
		f := fmt.Sprintf("%s/%s-%d.json", r.out, part, time.Now().UnixNano())
		m["site"], m["want"] = site, want
		b, _ := json.Marshal(m)
		os.WriteFile(f, b, 0o600)
		defer os.Remove(f)
		defer os.Remove(f + ".out")
		c := exec.Command(os.Args[0])
		c.Env = append(os.Environ(), "KC_PART="+part, "KC_LEFT="+f, "KC_BOX="+f+".out")
		b, err := c.CombinedOutput()
		gone := time.Now().UnixMilli()
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "took") {
				fmt.Println(what, l)
			}
			if at, ok := strings.CutPrefix(l, "quits "); ok {
				var ms int64
				fmt.Sscan(at, &ms)
				fmt.Println(what, "quitting took", gone-ms, "ms")
				check(gone-ms < 5000, what+": quitting does not keep the user waiting", gone-ms, "ms")
			}
		}
		check(err == nil && !strings.Contains(string(b), "FAIL"), what, err, string(b))
		left, _ := os.ReadFile(f + ".out")
		got := map[string]string{}
		json.Unmarshal(left, &got)
		return got
	}
	hand := func() map[string]string {
		began := time.Now()
		r.app.HandOver()
		s, _ := r.app.Secrets.Get("update")
		fmt.Println("packing took", time.Since(began).Round(time.Millisecond), len(s)/1e6, "MB")
		return map[string]string{"update": s}
	}
	give := func(feeds, each int) {
		r.host.RunScript(ctxFor(20), r.front().ID, fmt.Sprintf("give(%d, %d)", feeds, each))
		pageText(r, fmt.Sprint(feeds, " feeds, ", feeds, " texts"))
	}

	// Without having given a file: an update keeps it all the same.
	r.ui("go", "text", site+"/")
	pageText(r, "0 feeds")
	give(120, 60_000) // 7 MB, more than fitted before
	check(r.peek("String(book.stay || '')") == "", "nothing is kept without a reason")
	start("feeds-after", "after an update the feeds are there", "120 feeds, 120 texts", hand())
	// Asleep, its page is closed by the time of the update.
	r.ui("new")
	r.ui("go", "text", srv.URL+"/other")
	pageText(r, "Another place")
	r.app.Doze(time.Now())
	r.app.Doze(time.Now().Add(70 * time.Minute))
	time.Sleep(300 * time.Millisecond)
	check(r.peek("tabs.some(t => t.doze)") == "true", "the reader is asleep")
	start("feeds-after", "the feeds of a sleeping tab are there too", "120 feeds, 120 texts", hand())
	r.ui("go", "text", site+"/")
	pageText(r, "120 feeds")
	give(300, 250_000) // 75 MB
	start("feeds-after", "of a huge store, the feeds are kept rather than the texts", "300 feeds, 0 texts", hand())

	// With a file.
	site = srv.URL // another site, which has nothing yet
	r.ui("new")
	r.ui("go", "text", site+"/")
	pageText(r, "0 feeds")
	happens(platform.Event{Kind: platform.EvGave, Tab: r.front().ID})
	time.Sleep(400 * time.Millisecond)
	give(120, 60_000)
	asked := ""
	for range 60 {
		if asked = r.peek("$('#pop .stayq')?.innerText || ''"); asked != "" {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	check(strings.Contains(asked, "Keep what you added to 127.0.0.1?"), "after a file, a box says that the site is kept", asked)
	shot(r.host, 0, r.out+"/feeds-ask.jpg")
	m := map[string]string{}
	for range 60 {
		for _, n := range []string{"signins", "storage", "databases"} {
			m[n], _ = r.app.Secrets.Get(n)
		}
		if strings.Contains(m["databases"], "feed119.example") {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	left := start("feeds-leave", "a change just before quitting", "120 feeds, 120 texts", m)
	start("feeds-after", "after quitting the feeds are there, with the last change", "121 feeds, 120 texts, one more", left)
	r.host.EvalUI("[...document.querySelectorAll('.stayq button')].find(b => b.textContent.startsWith('No')).click()")
	for range 30 {
		if m["databases"], _ = r.app.Secrets.Get("databases"); m["databases"] == "" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	check(m["databases"] == "", "after a no, nothing is left on disk", len(m["databases"]))
}

func feedsOpen(r *rig) {
	site, _ := r.app.Secrets.Get("site")
	want, _ := r.app.Secrets.Get("want")
	began := time.Now()
	r.ui("new")
	r.ui("go", "text", site+"/other") // the tab's first page is another one
	pageText(r, "Another place")
	r.ui("go", "text", site+"/")
	got := pageText(r, want)
	fmt.Println("took", time.Since(began).Round(time.Millisecond))
	check(strings.TrimSpace(strings.Trim(got, `"`)) == want, "the feeds", got)
}

func feedsLeave(r *rig) {
	feedsOpen(r)
	r.host.RunScript(ctxFor(5), r.front().ID, "more()")
	pageText(r, "one more")
	fmt.Println("quits", time.Now().UnixMilli())
	r.host.Quit()
	time.Sleep(20 * time.Second)
	check(false, "quits")
}

// feedsLive gives a real reader a file of feeds, updates the browser, and looks again.
func feedsLive(r *rig, url string) {
	file, _ := os.ReadFile(os.Getenv("KC_OPML"))
	text, _ := json.Marshal(string(file))
	look := "const db = await new Promise(ok => { const q = indexedDB.open('salareader'); q.onsuccess = () => ok(q.result) }), all = s => new Promise(ok => { const q = db.transaction(s).objectStore(s).getAll(); q.onsuccess = () => ok(q.result) }); const kv = await all('kv'), bodies = await all('bodies'); db.close(); return JSON.stringify({ kv: JSON.stringify(kv).length, bodies: JSON.stringify(bodies).length, texts: bodies.length, mine: (JSON.stringify(kv).match(/feed-of-mine/g) || []).length })"
	if left, _ := r.app.Secrets.Get("site"); left != "" {
		r.ui("go", "text", url)
		time.Sleep(6 * time.Second)
		s, err := r.host.RunScript(ctxFor(10), r.front().ID, look)
		fmt.Println("after", s, err)
		shot(r.host, 0, r.out+"/feeds-live.jpg")
		return
	}
	r.ui("go", "text", url)
	time.Sleep(6 * time.Second)
	id := r.front().ID
	happens(platform.Event{Kind: platform.EvGave, Tab: id})
	time.Sleep(500 * time.Millisecond)
	_, err := r.host.RunScript(ctxFor(10), id, "const d = new DataTransfer(); d.items.add(new File(["+string(text)+"], 'mine.opml', { type: 'text/x-opml' })); const f = document.querySelector('#opmlFile'); f.files = d.files; f.dispatchEvent(new Event('change', { bubbles: true }))")
	fmt.Println("given", err)
	time.Sleep(25 * time.Second)
	s, err := r.host.RunScript(ctxFor(10), id, look)
	fmt.Println("before", s, err, "box:", r.peek("$('#pop .stayq')?.innerText || ''"), "kept:", r.peek("String(book.stay)"))
	for part, names := range map[string][]string{"an update": {"update"}, "quitting": {"signins", "storage", "databases"}} {
		if part == "an update" {
			r.app.HandOver()
		}
		m := map[string]string{"site": url}
		for _, n := range names {
			m[n], _ = r.app.Secrets.Get(n)
			fmt.Println(n, len(m[n]))
		}
		f := r.out + "/feeds-live.json"
		b, _ := json.Marshal(m)
		os.WriteFile(f, b, 0o600)
		c := exec.Command(os.Args[0])
		c.Env = append(os.Environ(), "KC_LEFT="+f)
		b, _ = c.CombinedOutput()
		os.Remove(f)
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "after") {
				fmt.Println(part, l)
			}
		}
	}
}
