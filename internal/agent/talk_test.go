package agent

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

// DeepSeek R1 has zero-retention providers, but none of them takes tools.
func TestModelWithoutToolsStillAnswers(t *testing.T) {
	var bodies []string
	refuse := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			io.WriteString(w, `{"data":[{"id":"d/r1","supported_parameters":["tools"]},{"id":"d/v4","supported_parameters":["tools"]}]}`)
			return
		case "/endpoints/zdr":
			io.WriteString(w, `{"data":[{"model_id":"d/r1","supported_parameters":["seed"]},{"model_id":"d/v4","supported_parameters":["seed"]},{"model_id":"d/v4","supported_parameters":["tools"]}]}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		if refuse || strings.Contains(string(b), `"tools"`) {
			w.WriteHeader(404)
			io.WriteString(w, `{"error":{"message":"No endpoints found matching your data policy (Zero data retention)."}}`)
			return
		}
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Ten pages.\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	a, _ := rig(&fake{url: "https://a.com/"}, func(Event) string { return "" })
	s := settings.Defaults()
	s.Model = "d/r1"
	a.Settings = func() settings.Settings { return s }
	a.Client = &Client{API: srv.URL, HasKey: func() bool { return true }, Key: func() (string, error) { return "sk", nil }, Ledger: &privacy.Ledger{}}
	said, notes := "", 0
	a.Emit = func(e Event) {
		if e.Type == "text" {
			said += e.Text
		}
		if e.Type == "note" {
			notes++
		}
	}
	if err := a.run(context.Background(), "ten start pages", nil); err != nil || said != "Ten pages." || notes != 1 || len(bodies) != 2 {
		t.Fatal(err, said, notes, len(bodies))
	}
	if !strings.Contains(bodies[1], `"zdr":true`) || !strings.Contains(bodies[1], "ten start pages") {
		t.Fatal("privacy settings must stay", bodies[1])
	}
	if err := a.run(context.Background(), "more", nil); err != nil || notes != 1 || len(bodies) != 3 {
		t.Fatal("it is remembered", err, notes, len(bodies))
	}
	refuse = true
	if err := a.run(context.Background(), "again", nil); err == nil || !strings.Contains(err.Error(), "privacy settings") {
		t.Fatal(err)
	}
	r1, _ := a.Client.Lookup(context.Background(), "d/r1")
	v4, _ := a.Client.Lookup(context.Background(), "d/v4")
	if !r1.Talks || !r1.ZDR || v4.Talks {
		t.Fatal(r1, v4)
	}
}
