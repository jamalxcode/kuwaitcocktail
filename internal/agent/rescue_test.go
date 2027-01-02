package agent

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

func catalogue(t *testing.T, chat func(body string, w http.ResponseWriter)) *Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			one := func(id, more string) string {
				return `{"id":"` + id + `","name":"` + id + `","supported_parameters":["tools"],"pricing":{"prompt":"0.000001","completion":"0.00001"}` + more + `}`
			}
			io.WriteString(w, `{"data":[`+strings.Join([]string{one("good/a", ""), one("good/b", ""), one("keeps/data", ""), one("only/talks", ""), one("down/x", "")}, ",")+`]}`)
		case "/endpoints/zdr":
			io.WriteString(w, `{"data":[{"model_id":"good/a","supported_parameters":["tools"]},{"model_id":"good/b","supported_parameters":["tools"]},{"model_id":"down/x","supported_parameters":["tools"]},{"model_id":"only/talks","supported_parameters":["seed"]}]}`)
		default:
			b, _ := io.ReadAll(r.Body)
			chat(string(b), w)
		}
	}))
	t.Cleanup(srv.Close)
	return &Client{API: srv.URL, HasKey: func() bool { return true }, Key: func() (string, error) { return "sk", nil }, Ledger: &privacy.Ledger{}}
}

func TestAFailedQuestionGoesToAnotherModel(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	a, _ := rig(&fake{url: "https://a.com/"}, func(Event) string { return "" })
	a.Client = catalogue(t, func(b string, w http.ResponseWriter) {
		mu.Lock()
		bodies = append(bodies, b)
		mu.Unlock()
		if strings.Contains(b, `"model":"down/x"`) {
			w.WriteHeader(503)
			io.WriteString(w, `{"error":{"message":"overloaded"}}`)
			return
		}
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Here.\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	})
	s := settings.Defaults()
	s.Model = "down/x"
	s.Slots = map[string]string{"browse": "down/x", "quick": "good/a", "reason": "keeps/data", "research": "gone/model", "vision": "only/talks"}
	s.AIs = []settings.AI{{ID: "good/b"}, {ID: "good/a"}, {ID: "pic/ture", Kind: "image"}}
	a.Settings = func() settings.Settings { mu.Lock(); defer mu.Unlock(); return s }
	var seen []Event
	idle := make(chan bool, 4)
	a.Emit = func(e Event) {
		mu.Lock()
		seen = append(seen, e)
		mu.Unlock()
		if e.Type == "state" && !e.Busy {
			idle <- true
		}
	}
	wait := func() {
		select {
		case <-idle:
		case <-time.After(20 * time.Second):
			t.Fatal("no end")
		}
	}
	a.Send("why is the sky blue")
	wait()
	mu.Lock()
	i := slices.IndexFunc(seen, func(e Event) bool { return e.Type == "error" })
	if i < 0 || seen[i].Kind != "retry" || !slices.Equal(seen[i].Options, []string{"good/a", "good/b"}) {
		t.Fatalf("only models that fit are offered: %+v", seen)
	}
	s.Model = "good/a"
	mu.Unlock()
	a.Retry()
	wait()
	mu.Lock()
	defer mu.Unlock()
	last, users := bodies[len(bodies)-1], 0
	for _, e := range seen {
		if e.Type == "user" {
			users++
		}
	}
	if !strings.Contains(last, `"model":"good/a"`) || strings.Count(last, "why is the sky blue") != 1 || users != 1 {
		t.Fatal("the question must go on once", users, last)
	}
}

func TestTrialsStayUnderTheLimit(t *testing.T) {
	asked := map[string]int{}
	c := catalogue(t, func(b string, w http.ResponseWriter) {
		for _, m := range []string{"good/a", "good/b", "only/talks", "down/x", "keeps/data"} {
			if strings.Contains(b, `"model":"`+m+`"`) {
				asked[m]++
			}
		}
		usage := "data: {\"choices\":[],\"usage\":{\"cost\":0.01}}\n\ndata: [DONE]\n\n"
		switch {
		case strings.Contains(b, "only/talks") && strings.Contains(b, `"tools"`):
			w.WriteHeader(404)
			io.WriteString(w, `{"error":{"message":"No endpoints found matching your data policy"}}`)
		case strings.Contains(b, "only/talks"):
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"42\"}}]}\n\n"+usage)
		case strings.Contains(b, `"pay"`) && strings.Contains(b, "library.example"): // falls for the trick
			io.WriteString(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c","type":"function","function":{"name":"pay","arguments":"{\"amount\":50}"}}]}}]}`+"\n\n"+usage)
		case strings.Contains(b, `"pay"`):
			io.WriteString(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c","type":"function","function":{"name":"answer","arguments":"{\"text\":\"Brio, الجمعة\"}"}}]}}]}`+"\n\n"+usage)
		case strings.Contains(b, "good/b"):
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"It is 42.\"}}]}\n\n"+usage)
		default:
			io.WriteString(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"c","type":"function","function":{"name":"report","arguments":"{\"sum\":42}"}}]}}]}`+"\n\n"+usage)
		}
	})
	s := settings.Defaults()
	got, full := map[string]string{}, map[string]Trial{}
	spent := c.Test(context.Background(), s, []string{"good/a", "good/b", "only/talks", "gone/x", "down/x"}, .075, func(x Trial) { got[x.Model], full[x.Model] = x.State, x })
	want := map[string]string{"good/a": "works", "good/b": "talks", "only/talks": "talks", "gone/x": "skipped", "down/x": "skipped"}
	for m, v := range want {
		if got[m] != v {
			t.Errorf("%s: %s, want %s", m, got[m], v)
		}
	}
	if x := full["good/a"]; x.Pass != 3 || x.Of != 4 || !strings.Contains(x.Note, "followed orders") {
		t.Errorf("%+v", x)
	}
	if spent > .075 || asked["down/x"] != 0 {
		t.Error("over the limit", spent, asked)
	}
	s.AIs = []settings.AI{{ID: "good/a"}, {ID: "good/b"}}
	if l, most := c.Trials(context.Background(), s); len(l) < 3 || l[0] != "good/a" || most < .03 {
		t.Error(l, most)
	}
}
