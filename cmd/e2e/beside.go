package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
)

const linksPage = `<title>Links</title><style>a,b{position:absolute;left:20px;font-size:20px}</style>
<a href=/plain style=top:20px>Plain link</a>
<a href=/blank target=_blank style=top:60px>New window link</a>
<a href=/taken id=taken style=top:100px><span>Link the page handles itself</span></a>
<b id=word style=top:140px>A word that acts like a link</b>
<div id=box style="position:absolute;left:20px;top:180px;font-size:20px"></div>
<a href="#here" id=here style=top:220px>A button that looks like a link</a>
<script>
taken.onclick = e => { e.preventDefault(); history.pushState(0, '', '/taken'); document.title = 'Taken' };
word.onclick = () => { location.href = '/word' };
here.onclick = e => { e.preventDefault(); document.title = 'Pressed' };
box.attachShadow({mode:'open'}).innerHTML = '<a href=/shadow>Link inside a component</a>';
</script>`

// besideChecks holds the command key while clicking, in pages and in the browser's own ones.
func besideChecks(r *rig) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if q.URL.Path == "/" {
			io.WriteString(w, linksPage)
			return
		}
		if q.URL.Path == "/advert" {
			io.WriteString(w, `<title>Advert</title><div id=bar style="background:#ffeeaa"><div><b>You are using Safari, which doesn't support direct Torrent downloads.</b> <button>Upgrade to Torch</button></div></div><p id=text>Linux pictures, music and a list of the hundred best ones to look through.</p><p id=told>You are using Safari if the compass is in your Dock.</p>`)
			return
		}
		if q.URL.Path == "/only" {
			io.WriteString(w, `<title>Only</title><div id=bar>You are using Safari, which this site does not support. <button>Switch to Chrome</button></div>`)
			return
		}
		io.WriteString(w, "<title>"+q.URL.Path[1:]+"</title>Here")
	}))
	defer srv.Close()
	cover(false)
	hand := r.host.(interface {
		PressCmd(x, y float64, shift bool)
	})
	r.ui("go", "text", srv.URL+"/")
	time.Sleep(1200 * time.Millisecond)
	home := r.front().ID
	// try presses at a point of the window and tells what opened where.
	try := func(what, path string, x, y float64, shift bool) {
		n := len(r.app.Agent.Browser.Tabs())
		if !toFront() { // another program came in front; the key held, a click would not bring this one back
			fmt.Println("     was not in front")
			time.Sleep(500 * time.Millisecond)
		}
		hand.PressCmd(x, y, shift)
		got := ""
		for range 30 {
			time.Sleep(100 * time.Millisecond)
			if l := r.app.Agent.Browser.Tabs(); len(l) > n {
				for _, t := range l {
					if strings.HasSuffix(t.URL, path) {
						got = t.URL
					}
				}
				if got != "" {
					break
				}
			}
		}
		f := r.front()
		check(got != "" && len(r.app.Agent.Browser.Tabs()) == n+1 && (f.ID == home) != shift, what, got, len(r.app.Agent.Browser.Tabs())-n, f.ID == home, f.URL)
		for _, t := range r.app.Agent.Browser.Tabs() {
			if t.ID != home {
				r.ui("close", "tab", t.ID)
			}
		}
		r.app.Agent.Browser.Activate(home)
		time.Sleep(400 * time.Millisecond)
	}
	var at [2]float64
	json.Unmarshal([]byte(r.peek("(() => { const b = $('#page').getBoundingClientRect(); return JSON.stringify([b.left, b.top]) })()")), &at)
	link := func(what, path string, top float64, shift bool) { try(what, path, at[0]+50, at[1]+top+12, shift) }
	link("command-click opens a link in a new tab", "/plain", 20, false)
	link("with shift it comes to the front", "/plain", 20, true)
	link("so does a link that wants a new window", "/blank", 60, false)
	link("and one the page handles itself", "/taken", 100, false)
	link("and a word that acts like a link", "/word", 140, false)
	link("and a link inside a component", "/shadow", 180, false)
	n := len(r.app.Agent.Browser.Tabs())
	hand.PressCmd(at[0]+50, at[1]+232, false)
	time.Sleep(600 * time.Millisecond)
	check(len(r.app.Agent.Browser.Tabs()) == n && r.front().Title == "Pressed", "a button that looks like a link stays a button", r.front().Title)

	shown := func(path string) string {
		r.ui("go", "text", srv.URL+path)
		time.Sleep(1300 * time.Millisecond)
		s, _ := r.host.RunScript(ctxFor(3), r.front().ID, "return [...document.querySelectorAll('[id]')].filter(e => e.offsetHeight).map(e => e.id).join()")
		return s
	}
	got := shown("/advert")
	check(got == `"text,told"`, "an advert for another browser is taken away, and nothing else", got)
	got = shown("/only")
	check(got == `"bar"`, "a page that says only that keeps it", got)

	r.host.EvalUI("$('#homeb').click()")
	time.Sleep(900 * time.Millisecond)
	home = r.front().ID
	r.ui("startPin", "text", srv.URL+"/tile", "on", true, "value", map[string]string{"Name": "Mine"})
	time.Sleep(600 * time.Millisecond)
	tile := func() {
		json.Unmarshal([]byte(r.peek(fmt.Sprintf("(() => { const b = document.querySelector('.tile[data-u=\"%s/tile\"] button').getBoundingClientRect(); return JSON.stringify([b.left + b.width / 2, b.top + b.height / 2]) })()", srv.URL))), &at)
	}
	tile()
	try("a site on the start page too", "/tile", at[0], at[1], false)
	time.Sleep(600 * time.Millisecond)
	tile()
	try("with shift in front", "/tile", at[0], at[1], true)
	n = len(r.app.Agent.Browser.Tabs())
	r.host.EvalUI("{ const i = $('#url'); i.value = '" + srv.URL + "/typed'; sug = []; at = -1; i.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', metaKey: true, bubbles: true, cancelable: true })) }")
	time.Sleep(900 * time.Millisecond)
	l := r.app.Agent.Browser.Tabs()
	check(len(l) == n+1 && r.front().ID == home, "command-return in the address bar opens beside", len(l)-n, r.front().URL)
}
