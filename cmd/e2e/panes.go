package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"
)

// panesChecks uses the bar over each page with the mouse, as a person would.
func panesChecks(r *rig) {
	film, _ := os.ReadFile(os.Getenv("KC_VIDEO"))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if strings.HasSuffix(q.URL.Path, ".mp4") {
			w.Header().Set("Content-Type", "video/mp4")
			http.ServeContent(w, q, "a.mp4", time.Time{}, strings.NewReader(string(film)))
			return
		}
		w.Header().Set("Content-Type", "text/html")
		n := q.URL.Path[1:]
		io.WriteString(w, "<title>Page "+n+"</title><body style='background:#eef;font:20px system-ui'><h1>Page "+n+"</h1><p>Some words to fill the page with, and a few more after that.</p>")
		if n == "b" {
			io.WriteString(w, "<video src=a.mp4 loop playsinline width=200></video>")
		}
	}))
	defer srv.Close()
	hand := r.host.(interface {
		Press(x, y float64)
		Drag(x, y, x2, y2 float64)
		Point(x, y float64)
	})
	wait := func(ms int) { time.Sleep(time.Duration(ms) * time.Millisecond) }
	until := func(js string) bool {
		for range 40 {
			if r.peek("!!("+js+")") == "true" {
				return true
			}
			wait(60)
		}
		return false
	}
	point := func(js string) (x, y float64) { // the middle of something in the interface
		var p [2]float64
		json.Unmarshal([]byte(r.peek("(() => { const b = ("+js+").getBoundingClientRect(); return JSON.stringify([b.left + b.width / 2, b.top + b.height / 2]) })()")), &p)
		return p[0], p[1]
	}
	drag := func(x, y, x2, y2 float64) {
		ahead()
		hand.Drag(x, y, x2, y2)
		wait(600)
	}
	press := func(js string) {
		ahead()
		x, y := point(js)
		hand.Press(x, y)
		wait(350)
	}
	page := func(id int, js string) string {
		s, err := r.host.RunScript(ctxFor(4), id, "return "+js)
		if err != nil {
			return err.Error()
		}
		return s
	}
	cover(false)
	r.ui("go", "text", srv.URL+"/a")
	wait(900)
	ids := map[string]int{"a": r.front().ID}
	for _, n := range []string{"b", "c", "d"} {
		r.app.Agent.Browser.Open(srv.URL+"/"+n, false)
		wait(300)
		for _, t := range r.app.Agent.Browser.Tabs() {
			if strings.HasSuffix(t.URL, "/"+n) {
				ids[n] = t.ID
			}
		}
	}
	check(r.peek("document.querySelectorAll('.pbar').length") == "0", "one page alone has no bar")
	r.host.EvalUI("toggleSide(false); post('arrange', { text: 'grid' })")
	check(until("document.querySelectorAll('.pbar').length === 4 && edges.length === 3"), "each of four pages has a bar", r.peek("JSON.stringify([panes, edges])"))
	wait(900)
	bar := func(n, b string) string { return fmt.Sprintf("paneBars.get(%d).%s", ids[n], b) }
	check(r.peek("[...paneBars.values()].map(b => b.name.textContent).sort().join()") == "Page a,Page b,Page c,Page d", "with its name", r.peek("[...paneBars.values()].map(b => b.name.textContent).join()"))
	shot(r.host, 0, r.out+"/panes-bars.jpg")
	tall := page(ids["a"], "innerHeight")
	check(r.peek(fmt.Sprintf("Math.abs($('#panes').children[0].offsetHeight - %s) < 2", tall)) == "true", "the page begins under its bar", tall, r.peek("$('#panes').children[0].offsetHeight"))

	order := func() string { return r.peek("panes.map(p => tabOf(p.tab).title.slice(-1)).join('')") }
	x, y := point(bar("a", "name"))
	x2, y2 := point(bar("d", "name"))
	drag(x, y, x2, y2+60) // ends over the page itself
	check(until("panes.map(p => tabOf(p.tab).title.slice(-1)).join('') === 'dbca'"), "a page dragged onto another changes places with it", order())
	check(r.peek("tabs.map(t => t.title.slice(-1)).join('')") == "dbca", "in the tab bar too", r.peek("tabs.map(t => t.title).join()"))

	// A drag that the system breaks off changes nothing.
	r.host.EvalUI(fmt.Sprintf(`(() => { const at = e => { const b = e.getBoundingClientRect(); return { bubbles: true, clientX: b.left + b.width / 2, clientY: b.top + b.height / 2 } }, e = paneBars.get(%d).name, to = at(paneBars.get(%d).name);
		e.dispatchEvent(new PointerEvent('pointerdown', at(e))); dispatchEvent(new PointerEvent('pointermove', to)); window.over = !!document.querySelector('.pbar.to'); dispatchEvent(new PointerEvent('pointercancel', to)) })()`, ids["a"], ids["d"]))
	wait(400)
	check(r.peek("over") == "true" && order() == "dbca", "a drag that is broken off moves nothing", order(), r.peek("over"))

	was := page(ids["d"], "innerWidth")
	wait(300)
	x, y = point("[...document.querySelectorAll('.edge')].find(e => !e.d.down)")
	drag(x, y, x+120, y)
	wait(600)
	now := page(ids["d"], "innerWidth")
	var w0, w1 float64
	fmt.Sscan(was, &w0)
	fmt.Sscan(now, &w1)
	check(w1 > w0+100 && w1 < w0+140, "an edge can be dragged", was, now)
	x, y = point("[...document.querySelectorAll('.edge')].find(e => e.d.down)")
	drag(x, y, x, y-80)
	check(until("panes[0].h < .47 && panes[2].h > .53"), "up and down as well", r.peek("JSON.stringify(panes)"))
	wait(500)
	shot(r.host, 0, r.out+"/panes-sized.jpg")
	r.host.EvalUI("document.querySelector('.edge').dispatchEvent(new MouseEvent('dblclick'))")
	check(until("panes.every(p => p.w === .5 && p.h === .5)"), "a double-click makes all the same", r.peek("JSON.stringify(panes)"))

	// The buttons above a page: what each does is told after 400 ms, and narrow ones put some away.
	over := func(b, kind string) {
		r.host.EvalUI(bar("c", b) + ".dispatchEvent(new PointerEvent('" + kind + "'))")
	}
	over("at.fit", "pointerenter")
	wait(250)
	early := r.peek("bubFor")
	check(early == "" && until("bubFor === 'say' && $('#bub').innerText.includes('Shows the full width')"), "what a button does is told after a moment", early, r.peek("$('#bub').innerText"))
	if d := os.Getenv("KC_PICS"); d != "" {
		ahead()
		picture(d + "/say.png")
	}
	over("at.fit", "pointerleave")
	check(r.peek("bubFor + $('#bub').hidden") == "true", "and goes with the pointer")
	over("at.fit", "pointerenter")
	over("at.fit", "pointerleave")
	wait(500)
	check(r.peek("bubFor") == "", "passing over it tells nothing", r.peek("bubFor"))
	shows := func(w int) string {
		r.host.EvalUI(fmt.Sprintf("%s.style.width = '%dpx'", bar("c", "e"), w))
		return r.peek("['fit', 'more', 'window', 'big', 'x'].filter(n => " + bar("c", "at") + "[n].checkVisibility()).join()")
	}
	check(shows(400) == "fit,more,window,big,x" && shows(260) == "more,big,x" && shows(170) == "more,x", "in narrow ones the rest is in the menu", shows(400), shows(260), shows(170))
	if d := os.Getenv("KC_PICS"); d != "" {
		picture(d + "/narrow.png")
	}
	r.host.EvalUI("layout()")
	x, y = point(bar("c", "at.x"))
	hand.Point(x, y)
	check(until("getComputedStyle("+bar("c", "at.x")+").backgroundColor === 'rgb(217, 45, 51)'"), "Close turns red under the pointer", r.peek("getComputedStyle("+bar("c", "at.x")+").backgroundColor"))
	if d := os.Getenv("KC_PICS"); d != "" {
		picture(d + "/red.png")
		r.host.EvalUI("document.documentElement.style.colorScheme = 'dark'")
		wait(300)
		picture(d + "/dark.png")
		r.host.EvalUI("document.documentElement.style.colorScheme = ''")
	}
	x, y = point(bar("c", "at.more"))
	hand.Point(x, y)
	check(until("getComputedStyle("+bar("c", "at.more")+").backgroundColor !== 'rgba(0, 0, 0, 0)'"), "other buttons light up")
	shape := "(" + bar("c", "at.big") + ".querySelector('path').getAttribute('d') === SIGNS.small) + " + bar("c", "at.big") + ".ariaLabel"
	check(r.peek(shape) == "falseMaximize", "a page can be maximized", r.peek(shape))

	press(bar("c", "at.big"))
	check(until("bigOn && panes.length === 1 && active === "+fmt.Sprint(ids["c"])), "one page can fill the space", r.peek("JSON.stringify(panes)"))
	wait(300)
	shot(r.host, 0, r.out+"/panes-big.jpg")
	check(r.peek(shape) == "trueRestore", "the button then restores", r.peek(shape))
	if d := os.Getenv("KC_PICS"); d != "" {
		picture(d + "/big.png")
	}
	press(bar("c", "at.big"))
	check(until("!bigOn && panes.length === 4"), "and go back", r.peek("JSON.stringify(panes)"))

	width := page(ids["a"], "innerWidth")
	press(bar("a", "at.more"))
	r.host.EvalUI("[...document.querySelectorAll('#pop button')].find(b => b.textContent === 'Fit to box').click()")
	wait(600)
	fit := page(ids["a"], "innerWidth")
	fmt.Sscan(width, &w0)
	fmt.Sscan(fit, &w1)
	check(w1 > w0*1.5 && r.peek(fmt.Sprintf("tabOf(%d).fit", ids["a"])) == "true", "a page is made smaller until its full width shows", width, fit)
	shot(r.host, 0, r.out+"/panes-fit.jpg")
	r.ui("paneFit", "tab", ids["a"])
	wait(400)
	check(page(ids["a"], "innerWidth") == width, "and as it was again", page(ids["a"], "innerWidth"))

	r.ui("paneStay", "tab", ids["b"])
	until(fmt.Sprintf("tabOf(%d).stay", ids["b"]))
	// A message stands below the bars, over the page, and its button takes the click there.
	placed := order()
	r.ui("paneSwap", "tab", ids["a"], "id", ids["b"])
	check(until("$('#toast').classList.contains('in') && $('#toast').textContent.includes('kept in place')"), "a page kept in place says so", r.peek("$('#toast').outerHTML"))
	wait(400)
	check(r.peek("(() => { const t = $('#toast').getBoundingClientRect(), u = $('#url').getBoundingClientRect(), p = Math.min(...[...document.querySelectorAll('.pbar')].map(b => b.getBoundingClientRect().bottom - UNDER)); return t.top > u.bottom && t.top > p && t.left >= area.left && t.right <= area.right && $('#toast').classList.contains('need') })()") == "true", "the message leaves the address bar free", r.peek("JSON.stringify([$('#toast').getBoundingClientRect(), $('#url').getBoundingClientRect()])"))
	if d := os.Getenv("KC_PICS"); d != "" {
		ahead()
		picture(d + "/toast.png")
	}
	press("$('#toast .btn')")
	check(until(fmt.Sprintf("!tabOf(%d).stay", ids["b"])) && until("$('#toast').hidden") && order() != placed, "its button puts it right", order(), placed)
	r.ui("paneSwap", "tab", ids["a"], "id", ids["b"])
	r.ui("paneStay", "tab", ids["b"])
	until(fmt.Sprintf("tabOf(%d).stay", ids["b"]))
	// A bar that comes in above moves the page, and with it the place cut out for a message.
	r.host.EvalUI("toast('Version 9 is available.', 'good update')")
	time.Sleep(400 * time.Millisecond)
	apart := "(() => { const b = $('#toast').getBoundingClientRect(), [x, y] = toastAt.split(','); return Math.round(b.left - area.left - x) + ' ' + Math.round(b.top - area.top - y) })()"
	r.host.EvalUI("window.was = area.top; $('#due .ttl').textContent = 'x'; $('#due').hidden = false; layout()")
	check(r.peek("area.top > was + 10") == "true" && r.peek(apart) == "0 0", "a message stays on its place when a bar comes in above", r.peek(apart))
	if d := os.Getenv("KC_PICS"); d != "" {
		ahead()
		time.Sleep(400 * time.Millisecond)
		picture(d + "/toast4.png")
	}
	r.host.EvalUI("$('#due').hidden = true; layout(); pop(spot($('#star')), [el('div.note', {}, 'A menu')])")
	r.host.EvalUI("$('#due').hidden = false; layout()")
	check(r.peek("cutAt.in === area.left + ' ' + area.top") == "true", "and so does a menu")
	r.host.EvalUI("closeMenu(); $('#due').hidden = true; layout()")
	r.host.EvalUI("toast('Saved', 'good'); stayToast(150); $('#toast').onmouseenter()")
	wait(500)
	stays := r.peek("$('#toast').hidden")
	r.host.EvalUI("stayToast(50)")
	if d := os.Getenv("KC_PICS"); d != "" {
		r.host.EvalUI("show('settings'); toast('You have the newest version.', 'good update')")
		wait(600)
		picture(d + "/toast2.png")
		r.host.EvalUI("document.documentElement.style.colorScheme = 'dark'; toast('Download failed: the site did not answer', 'bad load', 'See downloads', () => {})")
		wait(600)
		picture(d + "/toast3.png")
		r.host.EvalUI("document.documentElement.style.colorScheme = ''; untoast(); closePanels()")
		wait(600)
	}
	check(stays == "false" && until("$('#toast').hidden"), "a message stays while it is pointed at, and then goes", stays)
	r.ui("paneSwap", "tab", ids["d"], "id", ids["b"])
	wait(300)
	check(order() == "dbca", "one kept in place does not move", order())
	r.ui("close", "tab", ids["d"])
	check(until("panes.length === 3") && r.peek("tabOf(panes[1].tab).title") == "Page b", "also when the one before it closes", order())
	r.ui("paneStay", "tab", ids["b"])

	page(ids["b"], "(document.querySelector('video').volume = .001, document.querySelector('video').play(), 1)")
	check(until("tabOf("+fmt.Sprint(ids["b"])+").sound && !"+bar("b", "at.sound.hidden")), "a page with sound has a loudspeaker", page(ids["b"], "JSON.stringify([document.querySelector('video').paused, document.querySelector('video').currentTime, document.querySelector('video').muted, document.querySelector('video').error?.message, document.visibilityState])"), r.peek("JSON.stringify(tabOf("+fmt.Sprint(ids["b"])+"))"))
	press(bar("b", "at.sound"))
	check(until("tabOf("+fmt.Sprint(ids["b"])+").muted") && muted() == 1, "which silences that page only", muted())
	press(bar("b", "at.sound"))
	check(until("!tabOf("+fmt.Sprint(ids["b"])+").muted") && muted() == 0, "and back", muted())
	page(ids["b"], "(document.querySelector('video').pause(), 1)")

	page(ids["a"], "(window.mark = 1)")
	pick := func(what string) {
		press(bar("a", "at.more"))
		r.host.EvalUI("[...document.querySelectorAll('#pop button')].find(b => b.textContent === '" + what + "').click()")
	}
	pick("Reload")
	wait(600)
	check(page(ids["a"], "typeof window.mark") == `"undefined"`, "a page is loaded again from its menu")
	r.host.Navigate(ids["a"], srv.URL+"/e")
	check(until("tabOf("+fmt.Sprint(ids["a"])+").title === 'Page e'"), "it goes on")
	pick("Back")
	check(until("tabOf("+fmt.Sprint(ids["a"])+").title === 'Page a'"), "and back from its menu")

	press(bar("c", "at.x"))
	check(until("panes.length === 2"), "a page is closed from its bar", order())
	press(bar("b", "at.window"))
	check(until("winsOpen === 2"), "and opened in a window of its own")
	wait(500)
	n := 0
	for _, t := range r.app.Agent.Browser.Tabs() {
		if t.ID == ids["b"] {
			n++
		}
	}
	check(n == 1, "with the page it had", n)

	r.host.EvalUI("for (const s of ['going', 'done']) kc.download({ id: s === 'going' ? 911 : 912, name: s + '.pdf', from: 'a.example', state: 'going', got: 1, size: 9, error: '' }); kc.download({ id: 912, name: 'done.pdf', from: 'a.example', state: 'done', got: 9, size: 9, error: '' })")
	wait(200)
	r.host.EvalIn(1, "post('loadsClear')")
	wait(300)
	for w := 1; w <= 2; w++ {
		r.host.EvalIn(w, "save({ search: 'list ' + [...loads.keys()].join() + ' ' + [...pace.keys()].join() })")
		wait(300)
		check(r.st.Get().Search == "list 911 911", "the list is cleared in every window", w, r.st.Get().Search)
	}

	// A tab let go by the system stays where it is.
	r.host.EvalIn(1, "post('new')")
	wait(500)
	r.host.EvalIn(1, `(() => { const l = [...document.querySelectorAll('#tabs .tab')], at = e => { const b = e.getBoundingClientRect(); return { bubbles: true, clientX: b.left + 20, clientY: b.top + 9 } };
		window.was = tabs.map(t => t.id).join(); l[0].dispatchEvent(new PointerEvent('pointerdown', at(l[0]))); dispatchEvent(new PointerEvent('pointercancel', at(l[0]))); dispatchEvent(new PointerEvent('pointermove', { ...at(l.at(-1)), clientX: 900 })); save({ search: 'same ' + (l.length > 1) + (was === tabs.map(t => t.id).join()) }) })()`)
	wait(300)
	check(r.st.Get().Search == "same truetrue", "a tab drag that is broken off moves nothing", r.st.Get().Search)

	// Files keep their order, also when the first is the largest.
	in1 := func(js string) string {
		r.host.EvalIn(1, "save({ search: 'x' + ("+js+") })")
		wait(300)
		return r.st.Get().Search[1:]
	}
	r.host.EvalIn(1, `openForm({ id: 'a/b', name: 'B', kind: 'video', fields: [{ name: 'pics', label: 'Pictures', type: 'files', accept: 'image/*', max: 4 }] });
		{ const f = (n, size) => new File([new Uint8Array(size)], n + '.png', { type: 'image/png' }), give = (...l) => $('#form').onpaste({ clipboardData: { files: l }, preventDefault() {} }); give(f(1, 2e7), f(2, 5)); give(f(3, 1e7), f(4, 5), f(5, 5)) }`)
	wait(1500)
	got := in1("typed().pics.map(x => x.name[0]).join('')")
	check(got == "1234", "files stay in the order they were given", got)

	got = in1("(() => { const k = key, l = ledger; key = { set: false }; ledger = [{ bytes: 500, cost: .01 }]; drawSent(); const t = $('#sent').textContent; key = k; ledger = l; drawSent(); return t })()")
	check(got != "" && !strings.Contains(got, "Nothing"), "what was sent is told without a key too", got)
	r.host.EvalIn(1, "show('settings'); bkPw.value = bkPw2.value = '🔒'.repeat(5); [...document.querySelectorAll('#page button')].find(b => b.textContent === 'Save backup').click()")
	wait(200)
	got = in1("$('#toast').textContent + bkPw.value.length")
	check(strings.Contains(got, "at least 10") && strings.HasSuffix(got, "10"), "five signs are not ten", got)

	// A question that was not sent stays in the box.
	got = in1(`(() => { const k = key, c = cmp; key = { set: false }; cmp = ['a/b', 'c/d']; ta.value = 'my question'; $('#comp').onsubmit({ preventDefault() {} }); const a = ta.value; key = { set: true }; cmp = ['a/b']; $('#comp').onsubmit({ preventDefault() {} }); const b = ta.value; key = k; cmp = c; drawCmp(); ta.value = ''; return a + '|' + b })()`)
	check(got == "my question|my question", "a comparison that cannot start keeps the question", got)

	// A new chat does not get what was asked in the one before.
	got = in1(`(() => { const p = window.post, k = key; let sent = ''; const was = chat; chat = t => { sent = t; }; making = { kind: 'image', open() { sent = 'opened'; }, said: 'old words' }; $('#newchat').click(); kc.specials({ kind: 'image', error: 'no' }); chat = was; making = null; return '<' + sent + '>' })()`)
	check(got == "<>", "a new chat starts without the last question", got)

	// A recording that is full says so, and one for a form ends with it.
	got = in1(`(() => { recTo = null; kc.mic({ state: 'on', full: 13, model: 'Hear' }); const t = $('#micbar').textContent; kc.mic({ state: 'off' }); return t + $('#micbar').hidden })()`)
	check(strings.Contains(got, "13 minutes") && strings.Contains(got, "microphone is off") && strings.HasSuffix(got, "true"), "a full recording says so", got)

	// Undo and redo on the start page, with another layout in between.
	r.host.EvalIn(1, "closePanels(); post('new')")
	wait(900)
	got = in1(`(() => { const on = begun.layout, other = begun.layouts.find(n => n !== on), id = places[0].id, was = !!at3(id).fold; change(id, { fold: !was });
		begun.layout = other; setPlaces(); takeBack(undone, redone); const a = !!at3(id).fold === was; takeBack(redone, undone); const b = !!at3(id).fold === !was; takeBack(undone, redone); return [begun.layout === on, a, b].join() })()`)
	check(got == "true,true,true", "what was taken back in another layout can be done again", got)

	// A closed terminal stays closed, and one that is started again keeps its size.
	r.host.EvalIn(1, "post('term')")
	wait(1500)
	in1("active")
	r.host.EvalIn(1, `post('termIn', { tab: active, text: 'exit\r' })`)
	wait(900)
	r.host.EvalIn(1, `post('termIn', { tab: active, text: '\r' })`)
	wait(1500)
	r.host.EvalIn(1, `post('termIn', { tab: active, text: 'stty size\r' })`)
	wait(900)
	got = in1("(() => { const t = T.get(active); return termText(t, 'all').includes(t.x.rows + ' ' + t.x.cols) + ' ' + (t.x.cols !== 100) })()")
	check(got == "true true", "a terminal started again keeps its size", got)
	got = in1("(() => { const id = active, n = T.size; kc.term({ tab: id, gone: true }); kc.term({ tab: id, data: btoa('late') }); kc.term({ tab: id, end: true }); return n - T.size })()")
	check(got == "1", "late output does not bring a closed terminal back", got)
	r.host.EvalIn(1, "post('close', { tab: active })")
	wait(400)

	// Erasing leaves nothing that was being written or handed on.
	r.host.EvalIn(1, "ta.value = 'a draft'; fi.value = 'words'; handoff = { kind: 'image', text: 'secret' }; making = { kind: 'image' }")
	wait(100)
	r.host.EvalIn(1, "post('erase')")
	wait(1200)
	got = in1("[ta.value, fi.value, bkPw.value, handoff, making, !!spec].join()")
	check(got == ",,,,,false", "erasing takes drafts and waiting files too", got)
}
