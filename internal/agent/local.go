package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// AIs on this Mac, served by Ollama, LM Studio or anything else that speaks the same
// language on a local port. Their IDs start with "local/". Nothing goes to OpenRouter,
// no key is used, and nothing leaves the Mac.

func local(model string) bool { return strings.HasPrefix(model, "local/") }

// LocalPlaces are where Ollama, LM Studio and llama.cpp listen.
var LocalPlaces = []string{"http://127.0.0.1:11434", "http://127.0.0.1:1234", "http://127.0.0.1:8080"}

// LocalAddress checks that an address is on this Mac and returns it in plain form.
func LocalAddress(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s != "" && !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Port() == "" {
		return "", errors.New("write an address such as http://127.0.0.1:11434")
	}
	if ip := net.ParseIP(u.Hostname()); u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return "", errors.New("only addresses on this Mac can be used here, so that nothing leaves it")
	}
	return "http://" + strings.Replace(u.Host, "localhost", "127.0.0.1", 1), nil
}

func (c *Client) localURL() (string, error) {
	if c.Local == nil || c.Local() == "" {
		return "", errors.New("AIs on this Mac are turned off in Settings.")
	}
	return LocalAddress(c.Local())
}

// LocalModels lists what is installed at an address.
func (c *Client) LocalModels(ctx context.Context, addr string) ([]Model, error) {
	base, err := LocalAddress(addr)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	id := c.Ledger.Begin(privacy.Entry{Host: strings.TrimPrefix(base, "http://") + " (this Mac)", Purpose: "List AIs on this Mac", Body: "GET /v1/models\n(no content was sent)"})
	var r struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	err = func() error {
		req, err := http.NewRequestWithContext(ctx, "GET", base+"/v1/models", nil)
		if err != nil {
			return err
		}
		resp, err := c.client().Do(req)
		if err != nil {
			return errors.New("no AI program answered at " + base)
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return errors.New("the program at " + base + " does not offer AIs")
		}
		return json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 8<<20)).Decode(&r)
	}()
	status := "ok"
	if err != nil {
		status = err.Error()
	}
	c.Ledger.Finish(id, status, 0, 0)
	if err != nil {
		return nil, err
	}
	out := []Model{}
	for _, m := range r.Data {
		if strings.Contains(strings.ToLower(m.ID), "embed") {
			continue
		}
		out = append(out, Model{ID: "local/" + m.ID, Name: "This Mac: " + strings.TrimSuffix(m.ID, ":latest"), Tools: true, ZDR: true, Local: true,
			About: "Runs on this Mac. Nothing you write leaves it, and it costs nothing. Small models may struggle to operate websites.", Good: "private questions and writing"})
	}
	if len(out) == 0 {
		return nil, errors.New("the program at " + base + " has no AI installed yet")
	}
	return out, nil
}
