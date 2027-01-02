package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"time"
)

// memosChecks looks at the ring around the page in use, the pictures of tabs, and the notes
// beside a page.
func memosChecks(r *rig) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, "<title>Page "+q.URL.Path[1:]+"</title><body style='margin:0;background:linear-gradient(#bfe3ff,#f6d3a8);font:20px system-ui;padding:40px;height:900px'><h1>The harbour</h1><input id=i>")
	}))
	defer srv.Close()
	other := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	wait := func(ms int) { time.Sleep(time.Duration(ms) * time.Millisecond) }
	until := func(js string) bool {
		for range 50 {
			if r.peek("!!("+js+")") == "true" {
				return true
			}
			wait(60)
		}
		return false
	}
	eval := r.host.EvalUI
	pic := func(name string) {
		if d := os.Getenv("KC_PICS"); d != "" {
			ahead()
			wait(200)
			picture(d + "/" + name + ".png")
		}
	}
	eval("closePanels(); toggleSide(true); post('arrange', { text: 'one' })")
	r.ui("new")
	wait(300)
	r.ui("go", "text", srv.URL+"/one")
	check(until("cur().title === 'Page one' && !cur().loading"), "a page for the notes")
	one := r.front().ID

	// The ring.
	ring := "getComputedStyle($('#rim')).boxShadow"
	eval("post('nav', { text: 'focus' })")
	check(until("document.body.classList.contains('keys') && $('#rim').classList.contains('lit')"), "the page that gets the keys glows", r.peek("document.body.className"))
	wait(300)
	lit := r.peek(ring)
	pic("glow")
	eval("raw('focus'); setTimeout(() => $('#url').focus(), 60)")
	check(until("!document.body.classList.contains('keys')"), "and stops when they go to the address bar")
	wait(300)
	check(r.peek(ring) != lit && r.peek("$('#rim').style.getPropertyValue('--c') === hue(cur().url)") == "true", "in the colour of its tab", r.peek(ring))
	pic("glow-off")
	eval("$('#url').blur()")

	// A look at a tab, also the one on screen.
	look := func(id int) {
		eval(fmt.Sprintf(`$('#tabs [data-id="%d"]').dispatchEvent(new MouseEvent('mouseover', { bubbles: true }))`, id))
	}
	look(one)
	wait(350)
	early := r.peek("bubFor")
	check(early == "" && until("bubFor === 'peek' && $('#bub .shot')?.style.backgroundImage.length > 500"), "half a second on a tab shows its page, also the one in use", early, r.peek("$('#bub').innerHTML.slice(0, 200)"))
	wait(200)
	pic("peek-own")
	eval("unpeek()")

	// Notes.
	check(r.peek("$('#memos').hidden") == "true", "no notes, no strip")
	wide := r.peek("area.width")
	eval("runTool('memo')")
	check(until("!$('#memos').hidden && document.activeElement.matches('#memos textarea')"), "the Notes tool starts one", r.peek("document.activeElement.outerHTML.slice(0, 90)"))
	type_ := func(s string) {
		eval("(() => { const a = document.activeElement; a.value = '" + s + "'; a.dispatchEvent(new Event('input', { bubbles: true })) })()")
	}
	type_(`Ask for the blue boat.\nOpens at nine, bring coffee`)
	check(until("memoSites['127.0.0.1']?.list.length === 1") && r.peek("document.activeElement.matches('#memos textarea')") == "true", "it is kept while it is written", r.peek("JSON.stringify(memoSites)"))
	check(r.peek("area.width < "+wide+" - 200") == "true", "and the page makes room", wide, r.peek("area.width"))
	eval("$('#memos [data-add]').click()")
	check(until("document.querySelectorAll('.memo').length === 2"), "a second one")
	wait(150)
	eval("document.activeElement.closest('.memo').querySelector('.foot .p-sky').click()")
	type_("رقم الحجز ٤٢")
	check(until("memoSites['127.0.0.1'].list[1]?.color === 'sky'"), "in another colour", r.peek("JSON.stringify(memoSites)"))
	eval("document.activeElement.blur(); post('nav', { text: 'focus' })")
	wait(400)
	pic("notes")
	if os.Getenv("KC_PICS") != "" {
		eval("document.documentElement.style.colorScheme = 'dark'")
		wait(300)
		pic("notes-dark")
		eval("document.documentElement.style.colorScheme = ''")
	}
	text, _ := r.host.RunScript(ctxFor(4), one, "return document.documentElement.outerHTML + document.body.innerText")
	check(!strings.Contains(text, "blue boat"), "the page knows nothing of them")
	r.ui("go", "text", other+"/two")
	check(until("cur().title === 'Page two' && $('#memos').hidden"), "another site has its own")
	r.ui("go", "text", srv.URL+"/three")
	check(until("cur().title === 'Page three' && document.querySelectorAll('.memo').length === 2 && $('.memo textarea').value.includes('blue boat')"), "they are back with the site", r.peek("$('#memos').innerHTML.slice(0, 200)"))
	eval("$('#memos [data-shut]').click()")
	check(until("$('#memos').hidden && memoSites['127.0.0.1'].shut && $('#tools [data-tool=memo]').dataset.n === '2'"), "put away, the tool still counts them")
	eval("runTool('memo')")
	check(until("!$('#memos').hidden && !memoSites['127.0.0.1'].shut"), "and brings them back")
	eval("$('.memo .bin').click()")
	check(until("document.querySelectorAll('.memo').length === 1 && $('#toast').textContent.includes('Note removed')"), "one can go")
	eval("$('#toast button').click()")
	check(until("document.querySelectorAll('.memo').length === 2 && $('.memo textarea').value.includes('blue boat')"), "and Undo puts it back in its place", r.peek("JSON.stringify(memoSites)"))
	eval("palette(); $('#pop input').value = 'blue boat'; $('#pop input').oninput()")
	check(until("$('#pop').innerText.includes('Note on 127.0.0.1')"), "⌘K finds them", r.peek("$('#pop').innerText"))
	eval("closeMenu(); show('settings')")
	check(until("$('#settings').innerText.includes('2 notes on one site')") && r.peek("$('#memos').hidden") == "true", "the settings count them")
	eval("closePanels(); wipeMemos(); wipeMemos()")
	check(until("$('#memos').hidden && !Object.keys(memoSites).length"), "and can delete all")
}
