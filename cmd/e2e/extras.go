package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"time"
)

// what a site keeps besides cookies
const roomTest = `<script>document.write(localStorage.k ? ' room kept' : ' room empty'); localStorage.k = '1';
const q = indexedDB.open('auth', 2), add = s => document.body.append(s); let fresh = false;
q.onupgradeneeded = () => { fresh = true; const d = q.result, a = d.createObjectStore('users', { keyPath: 'id' }); a.createIndex('by', 'when'); a.put({ id: 'u', when: new Date(5), key: new Uint8Array([1, 200]), more: new Map([['a', [1, [2]]]]), no: undefined }); d.createObjectStore('plain').put('token', 'k'); };
q.onsuccess = () => { if (fresh) return add(' base empty'); const t = q.result.transaction(['users', 'plain']), g = t.objectStore('users').index('by').get(new Date(5)), p = t.objectStore('plain').get('k');
  t.oncomplete = () => { const v = g.result; add(v && +v.when === 5 && v.key instanceof Uint8Array && v.key[1] === 200 && v.more.get('a')[1][0] === 2 && 'no' in v && p.result === 'token' ? ' base kept' : ' base broken'); }; };</script>`

const articlePage = `<!doctype html><title>Harbour news</title><style>.no{user-select:none;-webkit-user-select:none}#bar{position:fixed;bottom:0;left:0;right:0;background:#eee;padding:20px}</style>
<body class=no oncontextmenu="return false"><h1>The harbour opens again</h1>
<p id=p>Fishing boats returned on <b>Monday morning</b> after the storm had passed.</p><p>Prices at the market fell by a third within two days.</p>
<input id=i value="my secret words"><img alt="A red boat" width=300 height=200 src="/pic.png?w=300" srcset="/pic.png?w=300 300w, /pic.png?w=900 900w">
<p><a id=next href="/next">Next story</a> <a id=out href="/logout">Log out</a></p>
<script>document.addEventListener('copy',e=>e.preventDefault());document.addEventListener('selectstart',e=>e.preventDefault())</script>
<div id=bar>We use cookies to improve your visit. <button>Accept all</button> <button onclick="document.title='Refused';this.parentNode.remove()">Reject all</button></div>`

// tinyPDF is one page with one line on it.
func tinyPDF(line string) []byte {
	s := "BT /F1 24 Tf 60 700 Td (" + line + ") Tj ET"
	objs := []string{"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[3 0 R]/Count 1>>", "<</Type/Page/Parent 2 0 R/MediaBox[0 0 612 792]/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>", fmt.Sprintf("<</Length %d>>stream\n%s\nendstream", len(s), s), "<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>"}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	at := []int{}
	for i, o := range objs {
		at = append(at, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, a := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", a)
	}
	fmt.Fprintf(&b, "trailer<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF", len(objs)+1, x)
	return b.Bytes()
}

// slowly holds the translator back while it is set.
var slowly atomic.Bool

// extraAPI answers what the page translator and the brief ask for.
func extraAPI(w http.ResponseWriter, body string) bool {
	text := ""
	switch {
	case strings.Contains(body, "You translate the text of a web page"):
		for slowly.Load() {
			time.Sleep(20 * time.Millisecond)
		}
		var q struct{ Messages []struct{ Content string } }
		json.Unmarshal([]byte(body), &q)
		var l []map[string]any
		json.Unmarshal([]byte(q.Messages[1].Content), &l)
		for _, p := range l {
			p["t"] = "ترجمة " + p["t"].(string)
		}
		b, _ := json.Marshal(l)
		text = string(b)
	case strings.Contains(body, "You write a short morning brief"):
		text = "- A second metro line opens in Kuwait. [1]\n- Small teams use agents. [2]"
	default:
		return false
	}
	d, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": text}}}})
	fmt.Fprintf(w, "data: %s\n\ndata: {\"choices\":[],\"usage\":{\"cost\":0.002}}\n\ndata: [DONE]\n\n", d)
	return true
}

// extraChecks covers translation, the palette, sleeping tabs, documents, sources, copying,
// pictures, loading ahead and cookie banners.
func extraChecks(r *rig) {
	peek, eval, wait := r.peek, r.host.EvalUI, func(ms int) { time.Sleep(time.Duration(ms) * time.Millisecond) }
	pic := func(name string) { shot(r.host, 0, r.out+"/more-"+name+".jpg") }
	until := func(js string) bool {
		for range 50 {
			if peek("!!("+js+")") == "true" {
				return true
			}
			wait(50)
		}
		return false
	}
	ctx := context.Background()
	call := func(fn string, args map[string]any) string {
		s, err := r.host.Call(ctx, r.front().ID, 0, fn, args)
		if err != nil {
			return err.Error()
		}
		return s
	}
	var ahead, pics atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/doc.pdf":
			w.Header().Set("Content-Type", "application/pdf")
			w.Write(tinyPDF("The harbour budget is nine million dinars"))
		case "/pic.png":
			if q.URL.RawQuery == "" {
				pics.Add(1)
			}
			w.Header().Set("Content-Type", "image/png")
			b, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")
			w.Write(b)
		case "/next", "/logout":
			if q.Header.Get("Purpose") == "prefetch" || strings.Contains(q.Header.Get("Sec-Purpose"), "prefetch") || q.Header.Get("Sec-Fetch-Dest") == "empty" {
				ahead.Add(1)
			}
			if q.URL.Path == "/logout" {
				ahead.Add(100)
			}
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, "<title>Next</title><h1>Another story</h1>")
		default:
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, articlePage)
		}
	}))
	defer srv.Close()
	open := func(p string) {
		r.ui("go", "text", srv.URL+p)
		wait(1300)
	}
	first, old := r.front().ID, map[int]bool{}
	for _, t := range r.app.Agent.Browser.Tabs() {
		old[t.ID] = true
	}
	defer func() {
		for _, t := range r.app.Agent.Browser.Tabs() {
			if !old[t.ID] {
				r.ui("close", "tab", t.ID)
			}
		}
		r.app.Agent.Browser.Activate(first)
		wait(1500)
	}()
	r.ui("new")
	open("/story")

	// Cookies are refused by a banner nobody has listed.
	check(until("cur().title === 'Refused'"), "an unknown cookie banner is refused", peek("cur().title"))

	// Copying where the site forbids it.
	r.ui("freeCopy")
	wait(300)
	got, _ := r.host.RunScript(ctx, r.front().ID, "const e=new MouseEvent('contextmenu',{bubbles:true,cancelable:true});document.querySelector('#p').dispatchEvent(e);return getComputedStyle(document.querySelector('#p')).webkitUserSelect+e.defaultPrevented")
	check(strings.Contains(got, "textfalse"), "copying and right-click are given back", got)

	// The page in another language, in place.
	eval("askTranslate()")
	wait(200)
	pic("translate-ask")
	slowly.Store(true)
	eval("[...$('#turn').querySelectorAll('button')].find(b => b.textContent === 'العربية').click()")
	if until("$('#turn').textContent.includes('sent through OpenRouter')") {
		pic("translate-cost")
		eval("[...$('#turn').querySelectorAll('button')].find(b => b.textContent === 'Translate').click()")
	}
	works := "$('#tools [data-tool=lang]').classList.contains('work') && !!document.querySelector(`.tab[data-id=\"${active}\"] .ring`)"
	check(until("$('#turn').textContent.includes('waiting for the AI')") && peek(works) == "true", "a translation shows that it is under way", peek("$('#turn').textContent"), peek("$('#tools [data-tool=lang]').outerHTML"))
	pic("working")
	eval("kc.translate({ tab: active, to: 'Arabic', percent: 42, ready: 3, of: 8 })")
	wait(200)
	check(strings.Contains(peek("$('#turn').textContent"), "3 of 8 parts ready") && peek("$('#tools [data-tool=lang] span').textContent") == "42%", "and how far it is", peek("$('#turn').textContent"), peek("$('#tools [data-tool=lang]').outerHTML"))
	pic("working-part")
	slowly.Store(false)
	ok := until("$('#turn').textContent.includes('Translated into Arabic')")
	check(peek("("+works+") + $('#tools [data-tool=lang] span').textContent + !!ticks.get(active)") == "falseTranslatetrue", "then a tick, and the button as before", peek("$('#tools [data-tool=lang]').outerHTML"))
	// The same for a tab behind, until it is looked at, and for a message about a job.
	eval("{ const t = tabs.find(t => t.id !== active).id; window.behind = t; kc.work({ key: 'k', tool: 'arch', tab: t, say: 'Asking for it', sign: true }); stayToast(10) }")
	wait(300)
	check(peek("[!$('#toast').hidden, $('#toast').textContent, $('#moreb').classList.contains('work'), !!document.querySelector(`.tab[data-id=\"${behind}\"] .ring`)].join()") == "true,Asking for it,true,true", "a job shows on its tab, its button and in a message that stays", peek("$('#toast').outerHTML"))
	pic("working-sign")
	eval("kc.work({ key: 'k', end: 'ok' })")
	check(until("$('#toast').hidden && !$('#moreb').classList.contains('work') && !document.querySelector('.tab .ring') && !!ticks.get(behind)"), "all of it goes when the job is done", peek("$('#toast').outerHTML"))
	eval("lookedAt(behind)")
	check(until("!ticks.size || !ticks.get(behind)"), "and the tick once it was seen")
	txt := call("article", map[string]any{})
	check(ok && strings.Contains(txt, "ترجمة The harbour") && peek("cur().lang") == "Arabic", "the page is translated in place", peek("$('#turn').textContent"), txt)
	mu.Lock()
	all := strings.Join(bodies, "\n")
	mu.Unlock()
	check(!strings.Contains(all, "my secret words"), "what was typed is not sent to be translated")
	wait(300)
	shot(r.host, r.front().ID, r.out+"/more-translated.jpg")
	pic("translated")
	eval("[...$('#turn').querySelectorAll('button')].find(b => b.textContent === 'Show original').click()")
	wait(400)
	txt = call("article", map[string]any{})
	check(!strings.Contains(txt, "ترجمة") && strings.Contains(txt, "Monday morning") && peek("$('#turn').hidden") == "true", "and comes back as it was", txt)

	// Words of a source.
	got = call("words", map[string]any{"text": "returned on Monday morning after the storm"})
	check(got == `"whole"`, "the words of a source are found across tags", got)
	shot(r.host, r.front().ID, r.out+"/more-source.jpg")
	check(call("words", map[string]any{"text": "this was never written anywhere"}) == `""`, "words that are not there are not found")
	eval("unsure.add('made up words'); log.append(el('div.ai', {}, ...md('It opened [Harbour](https://a.example/1 \"returned on Monday\") and closed [Harbour](https://a.example/1 \"made up words\").')))")
	check(peek("[...log.querySelectorAll('a.src')].map(a => a.className + a.dataset.q).join()") == "srcreturned on Monday,src badmade up words", "sources carry their words", peek("log.innerHTML"))
	pic("sources")
	eval("log.lastChild.remove()")

	// Full-size pictures.
	got = call("pictures", map[string]any{})
	check(strings.Contains(got, "w=900") && strings.Contains(got, "A red boat"), "pictures are found at their largest", got)
	eval("openMedia()")
	check(until("$('#pop').textContent.includes('Save full size')"), "and offered", peek("$('#pop').textContent"))
	pic("pictures")
	eval("closeMenu()")

	// Loading ahead.
	eval("save({ preload: true })")
	wait(200)
	open("/story?2")
	r.host.RunScript(ctx, r.front().ID, "addEventListener('mouseover',e=>document.title+=' '+e.isTrusted+e.target.id,true)")
	for _, id := range []string{"next", "out"} {
		var at struct{ X, Y float64 }
		s, _ := r.host.RunScript(ctx, r.front().ID, "const r=document.querySelector('#"+id+"').getBoundingClientRect();return {x:r.x+r.width/2,y:r.y+r.height/2}")
		json.Unmarshal([]byte(s), &at)
		r.host.(interface {
			Hover(tab int, x, y float64)
		}).Hover(r.front().ID, at.X, at.Y)
		wait(500)
	}
	check(ahead.Load() == 1, "a page is loaded ahead, and no link that acts", ahead.Load(), r.front().Title)
	eval("save({ preload: false })")

	// The palette.
	eval("kc.menu('palette')")
	wait(200)
	pic("palette")
	eval("(i => { i.value = 'ledger'; i.oninput(); i.onkeydown({ key: 'Enter', stopPropagation() {}, preventDefault() {} }); })($('#pop input'))")
	wait(300)
	check(peek("panel") == "ledger", "the palette opens what was named", peek("panel"))
	eval("closePanels()")

	// A PDF is read by the assistant, and a file is attached.
	open("/doc.pdf")
	wait(500)
	var snap struct{ Text string }
	err := r.app.Agent.Browser.Call(ctx, r.front().ID, 0, "article", map[string]any{}, &snap)
	check(err == nil && strings.Contains(snap.Text, "nine million dinars"), "a PDF in a tab can be read", err, snap.Text)
	data, _ := json.Marshal("data:application/pdf;base64," + base64.StdEncoding.EncodeToString(tinyPDF("Attached words here")))
	eval("post('file', { text: 'Report.pdf', value: " + string(data) + " })")
	check(until("$('#quote').textContent.includes('Report.pdf') && $('#quote').textContent.includes('not before')"), "a file is attached and waits for Send", peek("$('#quote').textContent"))
	pic("file")
	eval("post('quote', { value: null })")

	// A tab nobody looks at goes to sleep, and wakes where it was.
	open("/story?3")
	id := r.front().ID
	r.ui("new")
	wait(200)
	r.app.Doze(time.Now())
	r.app.Doze(time.Now().Add(29 * time.Minute))
	early := peek(fmt.Sprintf("tabs.find(t => t.id === %d).doze", id))
	r.app.Doze(time.Now().Add(70 * time.Minute))
	wait(300)
	check(early == "false" && peek(fmt.Sprintf("tabs.find(t => t.id === %d).doze", id)) == "true", "an unused tab goes to sleep")
	pic("asleep")
	r.host.EvalUI(fmt.Sprintf(`$('#tabs [data-id="%d"]').dispatchEvent(new MouseEvent('mouseover', { bubbles: true }))`, id))
	look := ""
	for range 30 {
		if look = peek("$('#bub .shot')?.style.backgroundImage.length > 500"); look == "true" {
			break
		}
		time.Sleep(60 * time.Millisecond)
	}
	check(look == "true" && peek(fmt.Sprintf("tabs.find(t => t.id === %d).doze", id)) == "true", "pointing at it shows how it looked, without waking it", look)
	r.host.EvalUI("unpeek()")
	eval(fmt.Sprintf("post('activate', { tab: %d })", id))
	wait(1500)
	txt = call("article", map[string]any{})
	check(r.front().ID == id && strings.Contains(txt, "harbour") && peek("cur().doze") == "false", "and wakes when it is opened", txt)

	// A report says nothing about where the user was.
	eval("show('settings'); post('report')")
	check(until("$('.report')?.value.length > 100"), "a problem report is shown", peek("$('.report')?.value"))
	got = peek("$('.report').value")
	check(!strings.Contains(got, "127.0.0.1") && !strings.Contains(got, "arbour"), "without addresses or titles", got)
	eval("document.querySelector('.report').scrollIntoView()")
	wait(200)
	pic("report")
	eval("closePanels()")
}
