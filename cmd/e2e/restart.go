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
	"sync/atomic"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
)

// Signing in works as at YouTube: the site sends the user to another one for the password,
// which sends them back. Then a second program starts, once as the new version after an
// update and once as after quitting, and has to be signed in at both.

// agrees says yes to every question.
type agrees struct{ platform.Host }

func (agrees) Confirm(_, _, _, _ string) bool { return true }

const loginForm = `<title>Log in</title><form action=/in method=post><input name=username autocomplete=username><input name=pw type=password autocomplete=current-password><button>Go</button></form>`

func restartChecks(r *rig) {
	var out atomic.Bool // the site has ended the session
	srv := httptest.NewServer(nil)
	defer srv.Close()
	door := srv.URL + "/door"                                     // where the password goes
	site := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1) // the site itself
	srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		enter := func() {
			http.SetCookie(w, &http.Cookie{Name: "login", Value: "someone", HttpOnly: true, Path: "/", SameSite: http.SameSiteLaxMode})
		}
		c, err := q.Cookie("login")
		switch {
		case q.URL.Path == "/in": // at the door
			enter()
			http.Redirect(w, q, site+"/back", http.StatusSeeOther)
		case q.URL.Path == "/back":
			enter()
			http.Redirect(w, q, "/home", http.StatusSeeOther)
		case q.URL.Path == "/new": // the site replaces its cookie, as YouTube does
			http.SetCookie(w, &http.Cookie{Name: "login", Value: "renewed", HttpOnly: true, Path: "/"})
			io.WriteString(w, "<title>New</title>Renewed")
		case q.URL.Path == "/stuck": // a logo and no more
			io.WriteString(w, `<body style="background:#000"><svg width=60 height=60 style="position:fixed;top:45%;left:45%"><circle cx=30 cy=30 r=28 fill="#eee"/></svg><p style="display:none">Something went wrong</p>`)
		case q.URL.Path == "/door" && err == nil && !out.Load():
			io.WriteString(w, "<title>Door</title>Known as "+c.Value)
		case q.URL.Path == "/door":
			io.WriteString(w, loginForm)
		case err == nil && !out.Load():
			io.WriteString(w, "<title>Home</title>Welcome "+c.Value+roomTest)
		default:
			io.WriteString(w, `<title>Home</title><p>Hello, stranger</p><a href="`+door+`">Sign in</a>`)
		}
	})
	until := func(js string) bool {
		for range 50 {
			if r.peek("!!("+js+")") == "true" {
				return true
			}
			time.Sleep(150 * time.Millisecond)
		}
		return false
	}
	text := func(want string) string {
		got := ""
		for range 40 {
			if got, _ = r.host.RunScript(ctxFor(3), r.front().ID, "return document.body.innerText"); strings.Contains(got, want) {
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
		return got
	}
	signIn := func() {
		r.ui("go", "text", site+"/home")
		text("stranger")
		r.host.RunScript(ctxFor(5), r.front().ID, "document.querySelector('a').click()")
		for range 40 {
			if s, _ := r.host.RunScript(ctxFor(3), r.front().ID, "return !!document.forms[0]"); s == "true" {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		r.host.RunScript(ctxFor(5), r.front().ID, "const p = document.querySelector('[type=password]'); p.value = 'not-a-real-one'; p.dispatchEvent(new Event('input', { bubbles: true })); p.form.submit()")
		text("Welcome")
	}

	// The user says no.
	signIn()
	check(until("$('#pop .stayq')"), "after signing in, a box asks about staying signed in", r.peek("JSON.stringify(cur())"))
	got := r.peek("$('#pop .stayq')?.innerText")
	check(strings.Contains(got, "Stay signed in to localhost?") && strings.Contains(got, "through 127.0.0.1"), "and names both sites", got)
	shot(r.host, 0, r.out+"/restart-ask.jpg")
	check(r.peek("$('#kept').className + $('#kept').innerText") == "keptKept", "the key says that it is kept", r.peek("$('#kept').className + $('#kept').innerText"))
	r.host.EvalUI("[...document.querySelectorAll('.stayq button')].find(b => b.textContent.startsWith('No')).click()")
	check(until("$('#kept').className === 'lost'") && until("!book.stay.length"), "after a no, nothing is kept", r.peek("$('#kept').className + JSON.stringify(book.stay)"))
	time.Sleep(300 * time.Millisecond)
	check(r.peek("$('#pop').hidden") == "true", "and the box does not come back")
	shot(r.host, 0, r.out+"/restart-lost.jpg")
	time.Sleep(300 * time.Millisecond)
	left, _ := r.app.Secrets.Get("signins")
	check(left == "", "not on disk either", left)

	// Then changes their mind with the key.
	r.host.EvalUI("$('#kept').click()")
	check(until("$('#pop').textContent.includes('Stay signed in to localhost')"), "the key has the choice")
	shot(r.host, 0, r.out+"/restart-key.jpg")
	r.host.EvalUI("[...document.querySelectorAll('#pop button')].find(b => b.textContent.startsWith('Stay signed in')).click()")
	check(until("$('#kept').className === 'kept'"), "and it is kept again")
	r.ui("unstay", "text", "localhost")
	r.app.Book.Clear()

	// Without an answer both stay. A fresh start of the question: forget the site first.
	r.ui("forget")
	time.Sleep(1200 * time.Millisecond)
	r.ui("new")
	signIn()
	check(until("book.stay.join() === '127.0.0.1,localhost'"), "both sites are kept by themselves", r.peek("book.stay.join()"))
	r.host.EvalUI("closeMenu()")
	time.Sleep(1200 * time.Millisecond)
	r.app.Sweep(time.Now())
	time.Sleep(300 * time.Millisecond)

	start := func(part string, names ...string) {
		m := map[string]string{"site": site, "door": door}
		for _, n := range names {
			m[n], _ = r.app.Secrets.Get(n)
		}
		f := r.out + "/" + part + ".json"
		b, _ := json.Marshal(m)
		os.WriteFile(f, b, 0o600)
		defer os.Remove(f)
		c := exec.Command(os.Args[0])
		c.Env = append(os.Environ(), "KC_PART="+part, "KC_LEFT="+f)
		b, err := c.CombinedOutput()
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "PASS") && !strings.Contains(l, "UI starts") {
				fmt.Println(l)
			}
		}
		check(err == nil && strings.Contains(string(b), "0 failed"), part+" starts well", err, string(b))
	}
	// On a busy Mac the page may still have been making its database when it was first read.
	// It is read again every 20 seconds, and when the browser quits, which this one does not.
	for range 50 {
		if s, _ := r.app.Secrets.Get("databases"); strings.Contains(s, "token") {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	start("restart-quit", "signins", "storage", "databases")
	// A browser that quits right after the cookie was replaced, and right after a sign-in.
	quit := func(what, want string, m map[string]string) {
		f := r.out + "/restart-box.json"
		in, _ := json.Marshal(m)
		os.WriteFile(f+".in", in, 0o600)
		defer os.Remove(f + ".in")
		defer os.Remove(f)
		c := exec.Command(os.Args[0])
		c.Env = append(os.Environ(), "KC_PART=restart-leave", "KC_LEFT="+f+".in", "KC_BOX="+f)
		began := time.Now()
		b, err := c.CombinedOutput()
		gone := time.Now().UnixMilli()
		left, _ := os.ReadFile(f)
		var got map[string]string
		json.Unmarshal(left, &got)
		at := strings.LastIndex(string(b), "quits ")
		took := int64(99999)
		if at >= 0 {
			var ms int64
			fmt.Sscan(string(b)[at+6:], &ms)
			took = gone - ms
		}
		check(err == nil && strings.Contains(got["signins"], want), what, err, got["signins"], time.Since(began), string(b))
		check(took < 3000, "without keeping the user waiting", took, "ms")
	}
	signins, _ := r.app.Secrets.Get("signins")
	quit("a cookie replaced just before quitting is kept", "renewed", map[string]string{"go": site + "/new", "signins": signins})
	quit("so is a sign-in just before quitting", "someone", map[string]string{"go": door, "type": "yes"})
	r.app.HandOver()
	left, _ = r.app.Secrets.Get("update")
	check(strings.Contains(left, "someone"), "an update takes the sign-in along")
	start("restarted", "update")

	// The site ends the session.
	out.Store(true)
	r.ui("nav", "text", "reload")
	check(until("$('#offer').textContent === 'Sign in again' && !$('#offer').hidden"), "a site that signed the user out is noticed", r.peek("JSON.stringify(cur())"))
	time.Sleep(400 * time.Millisecond)
	shot(r.host, 0, r.out+"/restart-again.jpg")
	r.host.EvalUI("$('#offer').click()")
	n := -1
	for range 50 {
		if n = fillSheet("me@mail.example", "not-a-real-one", r.out+"/restart-sheet.png"); n >= 0 {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	check(n == 2, "one button leads to the password box", n)
	v := ""
	for range 20 {
		if v, _ = r.host.RunScript(ctxFor(3), r.front().ID, "return document.forms[0].username.value"); strings.Contains(v, "me@mail.example") {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	check(strings.Contains(v, "me@mail.example"), "which fills in the page", v)

	// A kept site that shows nothing but its logo can be started again.
	out.Store(false)
	r.ui("go", "text", site+"/home")
	text("Welcome")
	for i := range 3 { // the browser's own look, every 20 seconds, may come in between
		r.host.EvalUI("$('#toast').hidden = true; $('#toast').textContent = ''")
		page := fmt.Sprint("/stuck?", i)
		r.ui("go", "text", site+page)
		until("cur().url.endsWith('" + page + "') && !cur().loading && cur().kept")
		r.app.FindStuck(ctxFor(5))
		time.Sleep(200 * time.Millisecond)
		if !strings.Contains(r.peek("$('#toast').textContent"), "stuck") {
			break
		}
	}
	check(!strings.Contains(r.peek("$('#toast').textContent"), "stuck"), "a page gets some time before it counts as stuck", r.peek("$('#toast').textContent"))
	r.app.FindStuck(ctxFor(5))
	check(until("!$('#toast').hidden && $('#toast').textContent.includes('localhost seems to be stuck')"), "one that stays empty is noticed", r.peek("$('#toast').textContent + JSON.stringify(cur())"))
	shot(r.host, 0, r.out+"/restart-stuck.jpg")
	was := r.app.Host
	r.app.Host = agrees{was}
	r.host.EvalUI("$('#toast button').click()")
	now := text("stranger")
	r.app.Host = was
	empty, _ := r.host.RunScript(ctxFor(5), r.front().ID, "return localStorage.length + '/' + (await indexedDB.databases()).length")
	check(strings.Contains(now, "stranger") && strings.Trim(empty, `"`) == "0/0", "starting again clears the session and what was stored", now, empty)
	check(until("cur().kept && !document.querySelector('.tab .ring')"), "and the site is still to be kept", r.peek("JSON.stringify(cur())"))
	box, _ := r.app.Secrets.Get("signins")
	check(!strings.Contains(box, `"localhost":[{`), "nothing of the old session is left on disk", box)
	r.ui("go", "text", site+"/home")
	text("stranger")
	r.app.FindStuck(ctxFor(5))
	r.app.FindStuck(ctxFor(5))
	check(!strings.Contains(r.peek("$('#toast').hidden ? '' : $('#toast').textContent"), "stuck"), "a page with something on it is left alone")
}

// leaveAtOnce quits as the user would, without giving the browser time to notice anything.
func leaveAtOnce(r *rig) {
	to, _ := r.app.Secrets.Get("go")
	r.ui("go", "text", to)
	if r.app.Secrets.Has("type") {
		for range 50 {
			if s, _ := r.host.RunScript(ctxFor(3), r.front().ID, "return !!document.forms[0]"); s == "true" {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		r.host.RunScript(ctxFor(5), r.front().ID, "const p = document.querySelector('[type=password]'); p.value = 'not-a-real-one'; p.dispatchEvent(new Event('input', { bubbles: true })); p.form.submit()")
		pageText(r, "Welcome")
	} else {
		pageText(r, "Renewed")
	}
	fmt.Println("quits", time.Now().UnixMilli())
	r.host.Quit()
	time.Sleep(10 * time.Second) // it is gone before this ends
	check(false, "quits")
}

func pageText(r *rig, want string) string {
	got := ""
	for range 40 {
		got, _ = r.host.RunScript(ctxFor(3), r.front().ID, "return document.body.innerText")
		if strings.Contains(got, want) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	return got
}

func restartedChecks(r *rig) {
	got := pageText(r, "base kept")
	check(strings.Contains(got, "Welcome someone") && strings.Contains(got, "room kept") && strings.Contains(got, "base kept"), "after an update the page is open and still signed in", got)
	check(!r.app.Secrets.Has("update"), "and nothing of it is left on disk")
}

func reopenedChecks(r *rig) {
	site, _ := r.app.Secrets.Get("site")
	door, _ := r.app.Secrets.Get("door")
	r.ui("go", "text", site+"/home")
	got := pageText(r, "base kept")
	check(strings.Contains(got, "Welcome someone") && strings.Contains(got, "room kept") && strings.Contains(got, "base kept"), "after quitting, the site still knows the user", got)
	r.ui("new")
	r.ui("go", "text", door)
	got = pageText(r, "Known")
	check(strings.Contains(got, "Known as someone"), "and so does the one that had the password", got)
}
