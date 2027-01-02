package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

func TestPersonalDetails(t *testing.T) {
	for in, want := range map[string]string{
		"mail someone.a@mail.example.com now":                            "email",
		"Call +965 5123 4567 or 2222 3344":                               "phone phone",
		"هاتف ٩٩١٢٣٤٥٦ فقط":                                              "phone",
		"Tel: 99123456":                                                  "phone",
		"(212) 555-0188":                                                 "phone",
		"Civil ID 284010112340":                                          "id", // named as one, whatever its check digit
		"SSN 078-05-1120":                                                "id",
		"Passport No. A1234567":                                          "id",
		"card 4111 1111 1111 1111 exp":                                   "card",
		"card 4111 1111 1111 1112 exp":                                   "",
		"KW81CBKU0000000000001234560101 is it":                           "account",
		"IBAN GB82 WEST 1234 5698 7654 32 thanks":                        "account",
		"On 2027-01-01, 1,250.500 KWD, 3.14159265, item 12345, v10.15.7": "",
		"https://x.com/p/99123456?id=55123456 $55123456":                 "",
		"2026 2027 and 1999-2003":                                        "",
	} {
		var got []string
		for _, p := range personal(in) {
			got = append(got, p.kind)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q: %q, want %q", in, strings.Join(got, " "), want)
		}
	}
	ok := 0
	for c := range 10 { // exactly one check digit fits
		if civilID(fmt.Sprintf("28401011234%d", c)) {
			ok++
		}
	}
	if ok > 1 {
		t.Error("civil ID check digits", ok)
	}
}

func TestHiddenDetailsCanBeUsedButNotLeaked(t *testing.T) {
	f := &fake{url: "https://shop.com/", label: "Email"}
	a, asks := rig(f, func(Event) string { return "Allow" })
	a.grant("one/m", []string{"shop.com", "other.com"})
	s := a.hide("Write to me@x.com or me@x.com, +96551234567", []string{"shop.com"})
	if s != "Write to [email-1] or [email-1], [phone-1]" {
		t.Fatal(s)
	}
	got := a.unhide(map[string]any{"text": "hi [email-1]", "url": "https://shop.com/?e=%5Bemail-1%5D"})
	if got["text"] != "hi me@x.com" || got["url"] != "https://shop.com/?e=me%40x.com" {
		t.Fatal(got)
	}
	if v := a.carry("shop.com", 5); v != free {
		t.Error("its own site already has it", v)
	}
	if v := a.carry("other.com", 5); !v.always {
		t.Error("giving it to another site must ask", v)
	}
	a.add(0, Message{Role: "user", Content: "use me@x.com"})
	if s := a.hide("me@x.com", nil); s != "me@x.com" {
		t.Error("the user gave this to the AI", s)
	}
	out, err := a.reveal(context.Background(), []string{"[phone-1]"}, "to check")
	if err != nil || !strings.Contains(out.text, "+96551234567") || len(*asks) != 1 || a.hide("+96551234567", nil) != "+96551234567" {
		t.Error("the user may allow it", out, err, len(*asks))
	}
}

func TestPersonalDetailsAreCoveredInPictures(t *testing.T) {
	f := &fake{url: "https://shop.com/", private: `[{"text":"me@x.com","before":"","rects":[[20,20,30,30]]},{"text":"2027-01-01","before":"","rects":[[0,0,8,8]]}]`}
	a, _ := rig(f, nil)
	_, _, hidden, err := a.picture(context.Background(), f.Tabs()[0])
	if err != nil || !hidden {
		t.Error(hidden, err)
	}
}

func TestBanksAndEmailAlwaysAsk(t *testing.T) {
	for u, want := range map[string]bool{"https://mail.google.com/mail/u/0": true, "https://www.google.com/search": false, "https://online.nbk.com/": true, "https://outlook.live.com/mail/0/": true,
		"https://webmail.acme.org/": true, "https://ebanking.acme.com/": true, "https://www.somebank.com/": true, "https://www.kuna.net.kw/": false, "https://github.com/": false, "https://proton.me/": true, "https://riverbanks.org/": false} {
		if strict(u) != want {
			t.Error(u, strict(u))
		}
	}
	for site, want := range map[string]int{"nbk.com": 1, "kuna.net.kw": 0} {
		a, asks := rig(&fake{url: "https://www." + site + "/"}, func(Event) string { return "Allow" })
		a.Settings = func() settings.Settings { s := settings.Defaults(); s.Approval = settings.ApproveNone; return s }
		if err := a.approve(context.Background(), "Click", free, site); err != nil || len(*asks) != want {
			t.Error(site, len(*asks), err)
		}
	}
}

func TestTerminalCommands(t *testing.T) {
	for cmd, asksFirst := range map[string]bool{"ls -la": false, "pwd": false, "git status": false, "rm -rf x": true, "ls; rm x": true, "ls $(rm x)": true, "cat ~/.ssh/id_rsa": true, "ls > x": true, "ls\nrm x": true, "curl http://x": true} {
		f := &fake{term: "this Mac"}
		a, asks := rig(f, func(Event) string { return "Don't allow" })
		a.Settings = func() settings.Settings { s := settings.Defaults(); s.Approval = settings.ApproveNone; return s }
		a.grant("one/m", []string{"the terminal on this Mac"})
		a.step(context.Background(), "run_command", map[string]any{"command": cmd, "why": "test"})
		if (len(*asks) == 1) != asksFirst || (len(f.sent) == 0) != asksFirst {
			t.Errorf("%q: asked %d, sent %q", cmd, len(*asks), f.sent)
		}
	}
	f := &fake{term: "this Mac"}
	a, asks := rig(f, func(Event) string { return "Don't share" })
	if out := a.step(context.Background(), "read_page", nil); strings.Contains(out.text, "x.com") || len(*asks) != 1 {
		t.Error("terminal text needs consent", out.text)
	}
	a.grant("one/m", []string{"the terminal on this Mac"})
	for _, bad := range []string{"", "ls \x1b[A", "echo \u202etxt"} {
		if out := a.step(context.Background(), "run_command", map[string]any{"command": bad}); !out.failed {
			t.Errorf("%q accepted", bad)
		}
	}
}

// script answers chat requests in turn and records what it was sent.
func script(t *testing.T, turns ...map[string]any) (*Client, func() []string, func()) {
	var mu sync.Mutex
	var got []string
	c, stop := client(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, string(b))
		d := turns[min(len(got), len(turns))-1]
		mu.Unlock()
		j, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": d}}})
		fmt.Fprintf(w, "data: %s\n\ndata: {\"usage\":{\"cost\":0.01}}\n\ndata: [DONE]\n\n", j)
	})
	return c, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string{}, got...) }, stop
}

func call(name string, args map[string]any) map[string]any {
	b, _ := json.Marshal(args)
	return map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "c" + name, "function": map[string]any{"name": name, "arguments": string(b)}}}}
}

func TestQuestionsAreAnsweredInTheChat(t *testing.T) {
	f := &fake{url: "https://mine.com/", text: "Roya is a company. Call +96551234567"}
	c, sent, stop := script(t, call("web_search", map[string]any{"query": "Roya"}), map[string]any{"content": "It is a company."})
	defer stop()
	done := make(chan bool, 9)
	var mu sync.Mutex
	var events []Event
	a := &Agent{Browser: f, Client: c, Settings: func() settings.Settings { s := settings.Defaults(); s.Model = "one/m"; return s }}
	a.Emit = func(e Event) {
		mu.Lock()
		events = append(events, e)
		mu.Unlock()
		if e.Type == "state" && !e.Busy {
			done <- true
		}
	}
	a.Send("who is Roya?")
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("stuck")
	}
	mu.Lock()
	defer mu.Unlock()
	answer := ""
	for _, e := range events {
		if e.Type == "ask" {
			t.Error("asked", e.Text)
		}
		if e.Type == "text" {
			answer += e.Text
		}
	}
	all := strings.Join(sent(), "\n")
	if answer != "It is a company." || fmt.Sprint(f.opened) != "[https://duckduckgo.com/?q=Roya true]" || len(f.closed) != 1 || strings.Contains(all, "51234567") || !strings.Contains(all, "[phone-1]") {
		t.Error(answer, f.opened, f.closed)
	}
}

func TestANewMessageIsNotHeldUpByACard(t *testing.T) {
	c, sent, stop := script(t, call("read_page", nil), map[string]any{"content": "Both answers."})
	defer stop()
	done := make(chan bool, 9)
	var a *Agent
	var once sync.Once
	a = &Agent{Browser: &fake{url: "https://mine.com/"}, Client: c, Settings: func() settings.Settings { s := settings.Defaults(); s.Model = "one/m"; return s }}
	a.Emit = func(e Event) {
		if e.Type == "ask" { // the user ignores the card and asks something else
			once.Do(func() { go a.Send("second question") })
		}
		if e.Type == "state" && !e.Busy {
			done <- true
		}
	}
	a.Send("first question")
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the second question waited for the card")
	}
	l := sent()
	if len(l) != 2 || !strings.Contains(l[1], "second question") || strings.Contains(l[1], "PAGE-TEXT") {
		t.Error(len(l))
	}
}

func TestPlansOnlyForLongTasks(t *testing.T) {
	a, asks := rig(&fake{url: "https://a.com/"}, func(Event) string { return "Start" })
	plan := func(n int) output {
		steps := []any{}
		for i := range n {
			steps = append(steps, fmt.Sprint("step ", i))
		}
		return a.step(context.Background(), "show_plan", map[string]any{"steps": steps})
	}
	if plan(2); len(*asks) != 0 {
		t.Error("a short task needs no plan")
	}
	if out := plan(5); len(*asks) != 1 || len((*asks)[0].Steps) != 5 || !strings.Contains(out.text, "agreed") {
		t.Error(out.text)
	}
}

func TestTips(t *testing.T) {
	r := Results{}
	add := func(m string, good, bad int, cost float64) {
		for i := range good + bad {
			r.Add(Outcome{Slot: "browse", Model: m, Good: i < good, Cost: cost})
		}
	}
	add("now", 4, 0, .1)
	if _, ok := r.Tip("browse", "now", "strong"); ok {
		t.Error("too early to judge")
	}
	add("now", 5, 1, 0.1)
	if _, ok := r.Tip("browse", "now", "strong"); ok {
		t.Error("nothing to suggest")
	}
	add("cheap", 9, 1, .02)
	if tip, ok := r.Tip("browse", "now", "strong"); !ok || tip.Model != "cheap" || !strings.Contains(tip.Why, "80% less") {
		t.Error(tip)
	}
	add("weak", 1, 9, .01)
	if tip, _ := r.Tip("browse", "weak", "strong"); tip.Model != "cheap" && tip.Model != "now" {
		t.Error(tip)
	}
	o := Outcome{Slot: "quick", Model: "x", Good: true}
	r.Add(o)
	r.Rate(&o, false)
	r.Rate(&o, false)
	if r["quick"]["x"].Good != 0 {
		t.Error("rated twice")
	}
}

func TestBalance(t *testing.T) {
	c, stop := client(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/key") {
			io.WriteString(w, `{"data":{"usage_monthly":1.5,"limit_remaining":null}}`)
		} else {
			io.WriteString(w, `{"data":{"total_credits":10,"total_usage":3.25}}`)
		}
	})
	defer stop()
	c.Ledger = &privacy.Ledger{}
	m, err := c.Balance(context.Background())
	if err != nil || m.Month != 1.5 || m.Left == nil || *m.Left != 6.75 || len(c.Ledger.List()) != 2 {
		t.Error(m, err)
	}
}
