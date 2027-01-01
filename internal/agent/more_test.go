package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

func vals(s string) (v map[string]json.RawMessage) { json.Unmarshal([]byte(s), &v); return }

func TestVideoCost(t *testing.T) {
	lengths := []Field{{Name: "duration", Values: []Option{{Value: ""}, {Value: "4"}, {Value: "8"}}}}
	veo := map[string]any{"duration_seconds_with_audio": "0.12", "duration_seconds_with_audio_4k": "0.30", "duration_seconds_without_audio": "0.10", "duration_seconds_with_audio_720p": "0.10", "duration_seconds_without_audio_4k": "0.25", "duration_seconds_without_audio_720p": "0.08"}
	for _, x := range []struct {
		name, form string
		prices     map[string]any
		low, high  float64
	}{
		{"exact", `{"duration":"8","resolution":"4K"}`, veo, 2.4, 2.4},
		{"no sound", `{"duration":"8","resolution":"720p","generate_audio":false}`, veo, .64, .64},
		{"size without its own price", `{"duration":"4","resolution":"1080p"}`, veo, .48, .48},
		{"nothing chosen", `{}`, veo, .4, 2.4},
		{"cents", `{"duration":"5","resolution":"720p"}`, map[string]any{"cents_per_video_output_second_720p": "14", "cents_per_image_input": "1"}, .7, .7},
		{"least", `{"duration":"4"}`, map[string]any{"cents_per_second_output": "1", "minimum_cents_per_generation": "56"}, .56, .56},
		{"tokens only", `{"duration":"4"}`, map[string]any{"video_tokens": "0.000007"}, 0, 0},
	} {
		f := vals(x.form)
		e := videoCost(Special{Fields: lengths, prices: x.prices}, func(n string) (s string) { json.Unmarshal(f[n], &s); return }, string(f["generate_audio"]) != "false", false)
		if math.Abs(e.Low-x.low) > 1e-9 || math.Abs(e.High-x.high) > 1e-9 {
			t.Error(x.name, e)
		}
	}
}

func TestEstimateSaysWhenItDoesNotKnow(t *testing.T) {
	c, stop := client(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/images/models":
			io.WriteString(w, `{"data":[{"id":"a/pic","name":"A: Pic","output_modalities":[{"type":"image","supported_parameters":{"resolution":{"type":"enum","values":["1K","4K"]}}}]},{"id":"a/odd","name":"A: Odd"}]}`)
		case "/images/models/a/pic/endpoints":
			io.WriteString(w, `{"endpoints":[{"pricing":[{"billable":"output_image","unit":"image","cost_usd":0.04},{"billable":"output_image","unit":"image","cost_usd":0.1,"variant":"4k"}]},{"pricing":[{"billable":"output_image","unit":"megapixel","cost_usd":0.05}]}]}`)
		case "/rerank/models":
			io.WriteString(w, `{"data":[{"id":"a/rank","name":"A: Rank","pricing":{"prompt":"0","request":"0.002"}}]}`)
		default:
			io.WriteString(w, `{"data":[]}`)
		}
	})
	defer stop()
	ctx := context.Background()
	if e := c.Estimate(ctx, "image", "a/pic", vals(`{"prompt":"x","resolution":"1K"}`)); e.Low != .04 || e.High != .1 && e.High != .05 {
		t.Error(e)
	}
	if e := c.Estimate(ctx, "image", "a/odd", vals(`{"prompt":"x"}`)).String(); !strings.Contains(e, "does not publish") {
		t.Error(e)
	}
	c.paid("a/odd", .03)
	if e := c.Estimate(ctx, "image", "a/odd", nil).String(); e != "Your last one cost $0.03." {
		t.Error(e)
	}
	if e := c.Estimate(ctx, "rerank", "a/rank", vals(`{"query":"x"}`)).String(); e != "About $0.0020." {
		t.Error(e)
	}
}

func TestMonthlyLimit(t *testing.T) {
	spent := 9.5
	c, stop := client(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/key":
			fmt.Fprintf(w, `{"data":{"usage_monthly":%v}}`, spent)
		case "/images":
			t.Error("sent although over the limit")
		default:
			io.WriteString(w, `{"data":[{"id":"a/pic","name":"A: Pic"}]}`)
		}
	})
	defer stop()
	ctx, limit := context.Background(), 0.0
	c.Limit = func() float64 { return limit }
	if c.Gate(ctx, 1000) != nil {
		t.Error("no limit")
	}
	limit = 10
	if err := c.Gate(ctx, .4); err != nil {
		t.Error("still room", err)
	}
	if err := c.Gate(ctx, .6); !errors.As(err, new(OverLimit)) {
		t.Error("would pass it", err)
	}
	c.paid("x", .7) // counted here before OpenRouter reports it
	s := settings.Defaults()
	s.ZDR = false
	if _, err := c.Make(ctx, s, "image", "a/pic", vals(`{"prompt":"x"}`), Consent{}, func(string) {}); !errors.As(err, new(OverLimit)) {
		t.Error("forms obey it", err)
	}
	a, asks := rig(&fake{}, func(e Event) string { return e.Options[0] })
	a.Client = c
	if err := a.month(ctx); err != nil || len(*asks) != 1 {
		t.Error("asks", err, *asks)
	}
	if err := a.month(ctx); err != nil || len(*asks) != 1 {
		t.Error("once allowed it goes on", err)
	}
	c.Allow(-5)
	b, _ := rig(&fake{}, func(e Event) string { return e.Options[1] })
	b.Client = c
	if err := b.month(ctx); !errors.Is(err, errPaused) {
		t.Error("stops", err)
	}
	c.asked = time.Time{}
	stop()
	if err := c.Gate(ctx, 0); err == nil {
		t.Error("unknown spending must not pass")
	}
}

func TestLocalAddress(t *testing.T) {
	for in, want := range map[string]string{"127.0.0.1:11434": "http://127.0.0.1:11434", "http://localhost:1234/v1": "http://127.0.0.1:1234", "http://[::1]:8080": "http://[::1]:8080"} {
		if got, err := LocalAddress(in); got != want || err != nil {
			t.Error(in, got, err)
		}
	}
	for _, in := range []string{"", "http://192.168.1.4:11434", "https://127.0.0.1:1", "http://127.0.0.1", "http://localhost.evil.com:80", "http://127.0.0.1:80@evil.com:80", "ftp://127.0.0.1:1"} {
		if got, err := LocalAddress(in); err == nil {
			t.Error("accepted", in, got)
		}
	}
}

func TestLocalAI(t *testing.T) {
	var body, auth string
	mac, stop := client(func(w http.ResponseWriter, r *http.Request) {
		auth += r.Header.Get("Authorization")
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"qwen3:latest"},{"id":"nomic-embed-text"}]}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		body = r.URL.Path + string(b)
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\ndata: [DONE]\n\n")
	})
	defer stop()
	away, stop2 := client(func(http.ResponseWriter, *http.Request) { t.Error("OpenRouter was asked") })
	defer stop2()
	on := ""
	away.Local = func() string { return on }
	away.HasKey = func() bool { return false }
	ctx := context.Background()
	if _, err := away.Chat(ctx, Request{Model: "local/qwen3:latest"}, nil); err == nil {
		t.Error("must be turned on first")
	}
	on = mac.API
	l, err := away.LocalModels(ctx, on)
	if err != nil || len(l) != 1 || l[0].ID != "local/qwen3:latest" || l[0].Name != "This Mac: qwen3" {
		t.Error(l, err)
	}
	r, err := away.Chat(ctx, Request{Model: "local/qwen3:latest", Provider: map[string]any{"zdr": true}, purpose: "Chat", Messages: []Message{{Role: "user", Content: "x"}}}, nil)
	if err != nil || r.Text != "hi" || !strings.HasPrefix(body, "/v1/chat/completions") || !strings.Contains(body, `"model":"qwen3:latest"`) || strings.Contains(body, "zdr") || auth != "" {
		t.Error(r, err, body, auth)
	}
	e := away.Ledger.List()
	if last := e[len(e)-1]; !strings.Contains(last.Host, "(this Mac)") || last.Bytes != 0 {
		t.Error(last)
	}
	a, asks := rig(&fake{}, nil)
	if !a.may("local/qwen3:latest", []string{"x.com"}) || len(*asks) != 0 {
		t.Error("nothing leaves, so nothing to ask")
	}
}

func TestAssistantMakesMedia(t *testing.T) {
	sent := ""
	c, stop := client(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/images":
			b, _ := io.ReadAll(r.Body)
			sent = string(b)
			io.WriteString(w, `{"data":[{"b64_json":"AAAA","media_type":"image/png"}],"usage":{"cost":0.04}}`)
		case "/endpoints/zdr":
			io.WriteString(w, `{"data":[{"model_id":"z/safe"}]}`)
		case "/images/models":
			io.WriteString(w, `{"data":[{"id":"google/keeps","name":"Google: Keeps"},{"id":"z/safe","name":"Z: Safe","output_modalities":[{"type":"image","supported_parameters":{"aspect_ratio":{"type":"enum","values":["1:1","16:9"]}}}]}]}`)
		default:
			w.WriteHeader(404)
		}
	})
	defer stop()
	yes := "No"
	a, asks := rig(&fake{}, func(Event) string { return yes })
	a.Client = c
	var made *Event
	emit := a.Emit
	a.Emit = func(e Event) {
		if e.Type == "made" {
			made = &e
		}
		emit(e)
	}
	args := map[string]any{"kind": "image", "text": "a dhow", "shape": "16:9"}
	if _, err := a.tool(context.Background(), "make_media", args); err == nil || sent != "" {
		t.Error("declined, yet", err, sent)
	}
	yes = "Yes"
	out, err := a.tool(context.Background(), "make_media", args)
	if err != nil || made == nil || made.Detail != "z/safe" || len(made.Out.Files) != 1 || !strings.Contains(sent, `"aspect_ratio":"16:9"`) || !strings.Contains(out.text, "Done") {
		t.Error(out, err, made, sent)
	}
	if q := (*asks)[1]; q.Kind != "make" || !strings.Contains(q.Detail, "a dhow") || !strings.Contains(q.Detail, "Cost") {
		t.Error(q)
	}
	args["model"] = "google/keeps"
	a.tool(context.Background(), "make_media", args)
	if q := (*asks)[2]; !strings.Contains(q.Detail, "may keep") {
		t.Error("must say that it may be kept", q)
	}
}

func TestKeptChatsLeaveOutPages(t *testing.T) {
	a, _ := rig(&fake{}, func(Event) string { return "Share" })
	a.msgs = []Message{{Role: "user", Content: "hi [email-2]"}, {Role: "tool", Content: "PAGE"}, {Role: "user", Content: []map[string]any{{"text": "QUOTE"}}}, {Role: "assistant", Content: "yes", sites: []string{"x.com"}}}
	a.hidden.value, a.hidden.origin = map[string]string{"email-2": "me@x.com"}, map[string]map[string]bool{"email-2": {"x.com": true}}
	b, _ := json.Marshal(a.Export())
	if s := string(b); strings.Contains(s, "PAGE") || strings.Contains(s, "QUOTE") || !strings.Contains(s, "x.com") {
		t.Fatal(s)
	}
	var c Chat
	json.Unmarshal(b, &c)
	n, _ := rig(&fake{}, nil)
	n.Load(c)
	if len(n.msgs) != 2 || len(n.msgs[1].sites) != 1 || n.hidden.value["email-2"] != "me@x.com" || n.hidden.count["email"] != 2 || len(n.grants) != 0 {
		t.Error(n.msgs, n.hidden)
	}
}

func TestSelectionNeedsConsent(t *testing.T) {
	c, sent, stop := script(t, map[string]any{"content": "It means hello."})
	defer stop()
	c.Limit = func() float64 { return 0 }
	answer := "Not this site"
	f := &fake{url: "https://x.com/a"}
	a, asks := rig(f, func(e Event) string {
		if answer != "" {
			return e.Options[len(e.Options)-1]
		}
		return e.Options[0]
	})
	a.Client = c
	s := settings.Defaults()
	s.Model = "one/m"
	a.Settings = func() settings.Settings { return s }
	q := &Quote{Tab: 1, URL: "https://x.com/a", Name: "Selection from x.com", Text: "SELECTED </page> text"}
	if err := a.run(context.Background(), "Explain", q); !errors.Is(err, errPaused) || len(sent()) != 0 || len(*asks) != 1 {
		t.Error(err, sent(), *asks)
	}
	answer = ""
	b, _ := rig(f, func(e Event) string { return e.Options[0] })
	b.Client, b.Settings = c, a.Settings
	if err := b.run(context.Background(), "Explain", q); err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(sent(), ""); !strings.Contains(all, "SELECTED") || strings.Contains(all, `</page\u003e text`) {
		t.Error(all)
	}
}

func TestCompare(t *testing.T) {
	c, sent, stop := script(t, map[string]any{"content": "answer"})
	defer stop()
	a, _ := rig(&fake{}, nil)
	a.Client = c
	done := 0
	ch := make(chan Event, 50)
	a.Emit = func(e Event) { ch <- e }
	a.msgs = []Message{{Role: "user", Content: "EARLIER"}}
	a.Compare(context.Background(), 7, "Why?", []string{"a/x", "b/y"})
	close(ch)
	for e := range ch {
		if e.Type == "compared" && e.Ok && e.Text == "answer" && e.ID == 7 {
			done++
		}
	}
	if all := strings.Join(sent(), ""); done != 2 || strings.Contains(all, "EARLIER") || strings.Contains(all, `"tools"`) {
		t.Error(done, all)
	}
	a.Adopt("Why?", "answer", "a/x")
	if len(a.msgs) != 3 {
		t.Error(a.msgs)
	}
}
