package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"time"
)

// The browser before an update signs in and hands over; a second program then starts as the
// new version and has to be signed in, in the same tabs.

const loginForm = `<title>Log in</title><form action=/in><input name=pw type=password><button>Go</button></form>`

func restartChecks(r *rig) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		c, err := q.Cookie("login")
		switch {
		case q.URL.Path == "/in":
			http.SetCookie(w, &http.Cookie{Name: "login", Value: "someone", HttpOnly: true, Path: "/"})
			http.Redirect(w, q, "/home", http.StatusSeeOther)
		case err == nil:
			io.WriteString(w, "<title>Home</title>Welcome "+c.Value+roomTest)
		default:
			io.WriteString(w, loginForm)
		}
	}))
	defer srv.Close()
	r.ui("go", "text", srv.URL+"/home")
	time.Sleep(1500 * time.Millisecond)
	r.host.RunScript(ctxFor(5), r.front().ID, "const p = document.querySelector('input'); p.value = 'not-a-real-one'; p.dispatchEvent(new Event('input', { bubbles: true })); p.form.submit()")
	until := func(js string) bool {
		for range 40 {
			if r.peek("!!("+js+")") == "true" {
				return true
			}
			time.Sleep(150 * time.Millisecond)
		}
		return false
	}
	check(until("!$('#offer').hidden && $('#offer').textContent === 'Stay signed in'"), "after signing in, the address bar offers to stay signed in", r.peek("$('#offer').textContent + JSON.stringify(cur())"))
	shot(r.host, 0, r.out+"/restart-offer.jpg")
	time.Sleep(time.Second) // the page writes its storage
	r.app.HandOver()
	left, _ := r.app.Secrets.Get("update")
	check(strings.Contains(left, "someone"), "an update takes the sign-in along")
	f := r.out + "/restart.json"
	os.WriteFile(f, []byte(left), 0o600)
	defer os.Remove(f)
	c := exec.Command(os.Args[0])
	c.Env = append(os.Environ(), "KC_PART=restarted", "KC_LEFT="+f)
	b, err := c.CombinedOutput()
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(l, "PASS") && !strings.Contains(l, "UI starts") {
			fmt.Println(l)
		}
	}
	check(err == nil && strings.Contains(string(b), "0 failed"), "the new version starts well", err, string(b))

	r.ui("stay")
	check(until("$('#offer').hidden"), "the offer goes once it is taken")
}

func restartedChecks(r *rig) {
	got := ""
	for range 40 {
		got, _ = r.host.RunScript(ctxFor(3), r.front().ID, "return document.body.innerText")
		if strings.Contains(got, "base kept") {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	check(strings.Contains(got, "Welcome someone") && strings.Contains(got, "room kept") && strings.Contains(got, "base kept"), "after an update the page is open and still signed in", got)
	check(!r.app.Secrets.Has("update"), "and nothing of it is left on disk")
}
