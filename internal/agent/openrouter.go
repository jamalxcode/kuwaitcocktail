package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

const DefaultAPI = "https://openrouter.ai/api/v1"

// Client talks to OpenRouter. Everything it sends goes in the ledger. Besides it,
// only the update check the user starts opens a connection of its own.
type Client struct {
	API    string
	HasKey func() bool
	Key    func() (string, error) // decrypts; called once per request, never cached
	Ledger *privacy.Ledger
	Limit  func() float64 // dollars a month; 0 is none
	Local  func() string  // address of the AI program on this Mac; "" when off

	costs

	once sync.Once
	http *http.Client

	catMu  sync.Mutex
	models []Model

	zMu      sync.Mutex
	zero     map[string]bool // models with a zero-retention provider
	acts     map[string]bool // and those where one of them takes tools
	spMu     sync.Mutex
	specials map[string][]Special
}

type Model struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Context int     `json:"context"`
	In      float64 `json:"in"`  // $ per million tokens
	Out     float64 `json:"out"` // $ per million tokens
	Vision  bool    `json:"vision"`
	Tools   bool    `json:"tools"`
	ZDR     bool    `json:"zdr"`
	About   string  `json:"about"` // OpenRouter's description
	Good    string  `json:"good"`  // what for
	Local   bool    `json:"local"` // runs on this Mac
	Talks   bool    `json:"talks"` // its zero-retention providers take no tools, so it can only chat with them
}

type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type Message struct {
	Role       string           `json:"role"`
	Content    any              `json:"content"`
	ToolCalls  []ToolCall       `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
	Reasoning  []map[string]any `json:"reasoning_details,omitempty"`

	sites []string // whose content this carries
	bulk  string   // "page" or "image": large, stubbed once stale
	model string   // who wrote it; reasoning is only valid for the same model
}

type Request struct {
	Model    string           `json:"model"`
	Messages []Message        `json:"messages"`
	Tools    []map[string]any `json:"tools,omitempty"`
	Stream   bool             `json:"stream"`
	MaxTok   int              `json:"max_tokens,omitempty"`
	Provider map[string]any   `json:"provider,omitempty"`
	Usage    map[string]any   `json:"usage,omitempty"`
	Cache    map[string]any   `json:"cache_control,omitempty"`

	purpose string
}

type Result struct {
	Text      string
	Calls     []ToolCall
	Reasoning []map[string]any
	Finish    string
	Cost      float64 // dollars
}

var errNoKey = errors.New("Add your OpenRouter API key in Settings to use the AI.")

// APIError carries OpenRouter's status so callers can choose another model.
type APIError struct {
	Code int
	Msg  string
}

// noProvider: nobody who serves the model fits the settings and what was asked for.
func (e *APIError) noProvider() bool {
	m := strings.ToLower(e.Msg)
	return e.Code == 404 && (strings.Contains(m, "data policy") || strings.Contains(m, "no endpoints"))
}

func (e *APIError) Error() string {
	switch {
	case e.Code == 401:
		return "OpenRouter rejected the API key. Check it in Settings."
	case e.Code == 402:
		return "Your OpenRouter account is out of credit."
	case e.noProvider():
		return "No provider serves this model under your privacy settings. Pick another model, or relax zero data retention in Settings. (" + e.Msg + ")"
	}
	return fmt.Sprintf("OpenRouter error %d: %s", e.Code, e.Msg)
}

func (c *Client) client() *http.Client {
	c.once.Do(func() {
		c.http = &http.Client{
			// A redirect could carry the key or a page's content somewhere undisclosed.
			CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("unexpected redirect refused") },
		}
	})
	return c.http
}

func (c *Client) host() string {
	u, _ := url.Parse(c.API)
	return u.Host
}

func apiError(code int, body []byte) *APIError {
	var e struct {
		Error struct {
			Message  string `json:"message"`
			Metadata struct {
				Raw any `json:"raw"`
			} `json:"metadata"`
		} `json:"error"`
	}
	json.Unmarshal(body, &e)
	m := e.Error.Message
	if m == "" {
		m = http.StatusText(code)
	}
	if s, ok := e.Error.Metadata.Raw.(string); ok && s != "" {
		m += ": " + clip(s, 300)
	}
	return &APIError{code, m}
}

// Chat streams a completion, calling onText for each piece of visible text.
func (c *Client) Chat(ctx context.Context, r Request, onText func(string)) (Result, error) {
	r.Stream = true
	r.Usage = map[string]any{"include": true}
	base, here, purpose := c.API, local(r.Model), r.purpose
	model := r.Model
	if here {
		var err error
		if base, err = c.localURL(); err != nil {
			return Result{}, err
		}
		base += "/v1"
		r.Model, r.Provider, r.Usage, r.Cache = strings.TrimPrefix(r.Model, "local/"), nil, nil, nil
		purpose += ", on this Mac"
	} else if !c.HasKey() {
		return Result{}, errNoKey
	}
	body, err := json.Marshal(r)
	if err != nil {
		return Result{}, err
	}
	sites := map[string]bool{}
	for _, m := range r.Messages {
		for _, s := range m.sites {
			sites[s] = true
		}
	}
	list := make([]string, 0, len(sites))
	for s := range sites {
		list = append(list, s)
	}
	sort.Strings(list)

	total := 0.0
	for try := 0; ; try++ {
		e := privacy.Entry{Host: c.host(), Purpose: purpose, Model: model, Sites: list, Bytes: len(body), Body: string(body)}
		key := ""
		if here {
			e.Host, e.Bytes = strings.TrimSuffix(strings.TrimPrefix(base, "http://"), "/v1")+" (this Mac)", 0 // none of it left
		} else if key, err = c.Key(); err != nil {
			return Result{}, err
		} else if key == "" {
			return Result{}, errNoKey
		}
		id := c.Ledger.Begin(e)
		emitted := false
		res, tok, cost, err := c.stream(ctx, base, key, body, func(s string) {
			emitted = true
			if onText != nil {
				onText(s)
			}
		})
		status := "ok"
		if ctx.Err() != nil {
			status = "stopped"
		} else if err != nil {
			status = err.Error()
		}
		c.Ledger.Finish(id, status, tok, cost)
		total += cost
		c.paid(model, cost)
		res.Cost = total
		var ae *APIError
		retry := errors.As(err, &ae) && (ae.Code == 429 || ae.Code >= 500)
		if err == nil || !retry || emitted || try == 2 || ctx.Err() != nil {
			return res, err
		}
		select {
		case <-time.After(time.Duration(1+2*try) * time.Second):
		case <-ctx.Done():
			return res, ctx.Err()
		}
	}
}

func (c *Client) stream(ctx context.Context, base, key string, body []byte, onText func(string)) (res Result, tokens int, cost float64, err error) {
	// Abort if the stream goes silent (OpenRouter sends keep-alive comments).
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	quiet := 120 * time.Second
	if key == "" {
		quiet = 10 * time.Minute // a model on this Mac is first read from disk
	}
	idle := time.AfterFunc(quiet, func() { cancel(&APIError{504, "the model stopped responding"}) })
	defer idle.Stop()

	req, err := http.NewRequestWithContext(ctx, "POST", base+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "KuwaitCocktail")
	resp, err := c.client().Do(req)
	if err != nil {
		if e, ok := context.Cause(ctx).(*APIError); ok {
			err = e
		}
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		return res, 0, 0, apiError(resp.StatusCode, b)
	}

	var text strings.Builder
	calls := map[int]*ToolCall{}
	reason := map[string]map[string]any{}
	var order []string
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	done := false
	for sc.Scan() {
		idle.Reset(quiet)
		data, ok := strings.CutPrefix(sc.Text(), "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			done = true
			break
		}
		var ch struct {
			Error *struct {
				Code    any    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
			Usage *struct {
				Total int     `json:"total_tokens"`
				Cost  float64 `json:"cost"`
			} `json:"usage"`
			Choices []struct {
				Finish *string `json:"finish_reason"`
				Delta  struct {
					Content   *string          `json:"content"`
					Reasoning []map[string]any `json:"reasoning_details"`
					ToolCalls []struct {
						Index int `json:"index"`
						ToolCall
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if json.Unmarshal([]byte(data), &ch) != nil {
			continue
		}
		if ch.Usage != nil {
			tokens, cost = ch.Usage.Total, ch.Usage.Cost
		}
		if ch.Error != nil {
			code, _ := strconv.Atoi(fmt.Sprint(ch.Error.Code))
			if code == 0 {
				code = 502
			}
			return res, tokens, cost, &APIError{code, ch.Error.Message}
		}
		for _, x := range ch.Choices {
			if x.Finish != nil && *x.Finish != "" {
				res.Finish = *x.Finish
			}
			if s := x.Delta.Content; s != nil && *s != "" {
				text.WriteString(*s)
				onText(*s)
			}
			for _, d := range x.Delta.Reasoning {
				k := fmt.Sprint(d["type"], "/", d["index"])
				old := reason[k]
				if old == nil {
					reason[k] = d
					order = append(order, k)
					continue
				}
				for f, v := range d {
					s, isStr := v.(string)
					prev, _ := old[f].(string)
					if isStr && (f == "text" || f == "summary" || f == "data") {
						old[f] = prev + s
					} else if v != nil {
						old[f] = v
					}
				}
			}
			for _, t := range x.Delta.ToolCalls {
				k := calls[t.Index]
				if k == nil {
					k = &ToolCall{Type: "function"}
					calls[t.Index] = k
				}
				if t.ID != "" {
					k.ID = t.ID
				}
				if t.Function.Name != "" {
					k.Function.Name = t.Function.Name
				}
				k.Function.Arguments += t.Function.Arguments
			}
		}
	}
	if e, ok := context.Cause(ctx).(*APIError); ok {
		return res, tokens, cost, e
	}
	if err = sc.Err(); err != nil {
		return
	}
	idx := make([]int, 0, len(calls))
	for i := range calls {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	for n, i := range idx {
		if calls[i].ID == "" {
			calls[i].ID = fmt.Sprintf("call_%d_%d", time.Now().UnixNano(), n)
		}
		res.Calls = append(res.Calls, *calls[i])
	}
	for _, k := range order {
		res.Reasoning = append(res.Reasoning, reason[k])
	}
	res.Text = text.String()
	if !done && res.Finish == "" {
		err = &APIError{502, "the connection was cut off"}
	} else if res.Text == "" && len(res.Calls) == 0 {
		err = &APIError{502, "the model returned an empty answer"}
	}
	return
}

func (c *Client) get(ctx context.Context, path, purpose, key string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	id := c.Ledger.Begin(privacy.Entry{Host: c.host(), Purpose: purpose, Body: "GET " + path + "\n(no content was sent)"})
	err := func() error {
		req, err := http.NewRequestWithContext(ctx, "GET", c.API+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "KuwaitCocktail")
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := c.client().Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
		if err != nil {
			return err
		}
		if resp.StatusCode != 200 {
			return apiError(resp.StatusCode, b)
		}
		return json.Unmarshal(b, out)
	}()
	status := "ok"
	if err != nil {
		status = err.Error()
	}
	c.Ledger.Finish(id, status, 0, 0)
	return err
}

// CheckKey verifies a key without sending anything else.
func (c *Client) CheckKey(ctx context.Context, key string) error {
	var x any
	return c.get(ctx, "/key", "Check API key", key, &x)
}

// Money is the state of the user's OpenRouter account, in dollars.
type Money struct {
	Month float64  `json:"month"` // spent with this key this month
	Left  *float64 `json:"left"`  // nil if OpenRouter does not say
}

func (c *Client) Balance(ctx context.Context) (m Money, err error) {
	key, err := c.Key()
	if err != nil || key == "" {
		return m, errors.Join(err, errNoKey)
	}
	var k struct {
		Data struct {
			Month float64  `json:"usage_monthly"`
			Left  *float64 `json:"limit_remaining"` // only if this key has a limit
		} `json:"data"`
	}
	var t struct {
		Data struct {
			Total *float64 `json:"total_credits"`
			Used  float64  `json:"total_usage"`
		} `json:"data"`
	}
	if err = c.get(ctx, "/key", "Check spending", key, &k); err != nil {
		return
	}
	m.Month, m.Left = k.Data.Month, k.Data.Left
	c.costMu.Lock()
	if !sameMonth(c.asked, time.Now()) {
		c.extra = 0
	}
	c.base, c.at, c.asked = m.Month, c.session, time.Now()
	c.costMu.Unlock()
	if c.get(ctx, "/credits", "Check money left", key, &t) == nil && t.Data.Total != nil { // some keys may not ask
		if left := *t.Data.Total - t.Data.Used; m.Left == nil || left < *m.Left {
			m.Left = &left
		}
	}
	return
}

// retention lists the models that at least one provider serves without keeping anything.
func (c *Client) retention(ctx context.Context) (map[string]bool, error) {
	c.zMu.Lock()
	defer c.zMu.Unlock()
	if c.zero != nil {
		return c.zero, nil
	}
	var zdr struct {
		Data []struct {
			ID     string   `json:"model_id"`
			Params []string `json:"supported_parameters"`
		} `json:"data"`
	}
	if err := c.get(ctx, "/endpoints/zdr", "Load zero-retention list", "", &zdr); err != nil {
		return nil, err
	}
	z, acts := map[string]bool{}, map[string]bool{}
	for _, e := range zdr.Data {
		z[e.ID] = true
		acts[e.ID] = acts[e.ID] || e.Params == nil || slices.Contains(e.Params, "tools")
	}
	c.zero, c.acts = z, acts
	return z, nil
}

// canAct reports whether a zero-retention provider of a model takes tools.
func (c *Client) canAct(id string) bool {
	c.zMu.Lock()
	defer c.zMu.Unlock()
	return c.acts[id]
}

// Models returns the chat-capable catalogue, fetched at most once per session.
func (c *Client) Models(ctx context.Context) ([]Model, error) {
	c.catMu.Lock()
	defer c.catMu.Unlock()
	if c.models != nil {
		return c.models, nil
	}
	var raw struct {
		Data []struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			About   string `json:"description"`
			Context int    `json:"context_length"`
			Arch    struct {
				In  []string `json:"input_modalities"`
				Out []string `json:"output_modalities"`
			} `json:"architecture"`
			Pricing struct {
				Prompt     string `json:"prompt"`
				Completion string `json:"completion"`
			} `json:"pricing"`
			Params []string `json:"supported_parameters"`
		} `json:"data"`
	}
	var wg sync.WaitGroup
	var err, zerr error
	var z map[string]bool
	wg.Add(2)
	go func() { defer wg.Done(); err = c.get(ctx, "/models", "Load model list", "", &raw) }()
	go func() { defer wg.Done(); z, zerr = c.retention(ctx) }()
	wg.Wait()
	if err = errors.Join(err, zerr); err != nil {
		return nil, err
	}
	has := func(l []string, s string) bool {
		for _, x := range l {
			if x == s {
				return true
			}
		}
		return false
	}
	price := func(s string) float64 {
		f, _ := strconv.ParseFloat(s, 64)
		return max(0, f*1e6)
	}
	var out []Model
	for _, m := range raw.Data {
		// :batch variants cannot answer interactively.
		if strings.HasSuffix(m.ID, ":batch") || (len(m.Arch.Out) > 0 && !has(m.Arch.Out, "text")) || has(m.Arch.Out, "audio") && sings.MatchString(m.ID+" "+m.Name+" "+m.About) {
			continue
		}
		text, good := about(m.About)
		out = append(out, Model{m.ID, m.Name, m.Context, price(m.Pricing.Prompt), price(m.Pricing.Completion),
			has(m.Arch.In, "image"), has(m.Params, "tools"), z[m.ID], text, good, false, z[m.ID] && !c.canAct(m.ID)})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	c.models = out
	return out, nil
}

// Lookup finds a model in the catalogue; ok is false if it is unknown.
func (c *Client) Lookup(ctx context.Context, id string) (Model, bool) {
	ms, err := c.Models(ctx)
	if err == nil {
		for _, m := range ms {
			if m.ID == id {
				return m, true
			}
		}
	}
	return Model{}, false
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
