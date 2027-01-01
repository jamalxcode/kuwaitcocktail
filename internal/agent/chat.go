package agent

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Quote is something the user attached to a message: text they selected on a page, or a
// result of another AI. Site content needs the same consent as reading the page.
type Quote struct {
	Tab   int    `json:"tab"`
	URL   string `json:"url"`
	Name  string `json:"name"` // what to call it
	Text  string `json:"text"`
	Image string `json:"image"` // data URL
	Doc   bool   `json:"doc"`   // a whole file
	Note  string `json:"note"`  // about it, for the user
}

// MaxDoc is how many letters of a file are sent.
const MaxDoc = 240000

// attach adds a quote to the conversation once the user agreed to share its site.
func (a *Agent) attach(ctx context.Context, epoch int, q *Quote) error {
	var sites []string
	if privacy.Site(q.URL) != "" {
		t, err := a.find(q.Tab)
		if err != nil {
			t = Tab{URL: q.URL}
		}
		tag, err := a.share(ctx, t, q.URL)
		if errors.Is(err, errDeclined) {
			return fmt.Errorf("Nothing was sent, because the site was not shared.%w", errPaused)
		} else if err != nil {
			return err
		}
		sites = nonEmpty(tag)
	}
	// In parts, so that it never counts as the user's own words.
	parts := []map[string]any{}
	if q.Text != "" {
		parts = append(parts, map[string]any{"type": "text", "text": "The user attached this:\n" + fence(q.Name, a.hide(clip(q.Text, map[bool]int{true: MaxDoc, false: 60000}[q.Doc]), sites))})
	}
	if strings.HasPrefix(q.Image, "data:image/") {
		parts = append(parts, map[string]any{"type": "text", "text": "The user attached this picture."}, map[string]any{"type": "image_url", "image_url": map[string]any{"url": q.Image}})
	}
	a.add(epoch, Message{Role: "user", Content: parts, sites: sites})
	return nil
}

// Chat is a conversation as it is kept: what was said, without page content.
type Chat struct {
	Lines  []Line              `json:"lines"`
	Hidden map[string]string   `json:"hidden,omitempty"` // placeholder → real value
	Origin map[string][]string `json:"origin,omitempty"`
}

type Line struct {
	Role  string   `json:"role"`
	Text  string   `json:"text"`
	Sites []string `json:"sites,omitempty"`
}

func (a *Agent) Export() (c Chat) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, m := range a.msgs {
		if s, ok := m.Content.(string); ok && s != "" && (m.Role == "user" || m.Role == "assistant") {
			c.Lines = append(c.Lines, Line{m.Role, s, m.sites})
		}
	}
	c.Hidden, c.Origin = maps.Clone(a.hidden.value), map[string][]string{}
	for k, v := range a.hidden.origin {
		c.Origin[k] = slices.Sorted(maps.Keys(v))
	}
	return
}

// Load replaces the conversation with a kept one. Consent is not kept: what came from a
// site is asked about again before it is sent.
func (a *Agent) Load(c Chat) {
	a.Reset()
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, l := range c.Lines {
		a.msgs = append(a.msgs, Message{Role: l.Role, Content: l.Text, sites: l.Sites})
	}
	if len(c.Hidden) == 0 {
		return
	}
	a.hidden = secrets{map[string]string{}, map[string]string{}, map[string]map[string]bool{}, map[string]bool{}, map[string]int{}}
	for n, v := range c.Hidden {
		a.hidden.value[n], a.hidden.name[v], a.hidden.origin[n] = v, n, map[string]bool{}
		for _, s := range c.Origin[n] {
			a.hidden.origin[n][s] = true
		}
		kind, num, _ := strings.Cut(n, "-")
		i := 0
		fmt.Sscan(num, &i)
		a.hidden.count[kind] = max(a.hidden.count[kind], i)
	}
}

// Compare asks several models the same question at once. Only the question is sent.
func (a *Agent) Compare(ctx context.Context, id int, question string, models []string) {
	a.emit(Event{Type: "compare", ID: id, Text: question, Steps: models})
	paid := slices.ContainsFunc(models, func(m string) bool { return !local(m) })
	var gate error
	if paid {
		gate = a.Client.Gate(ctx, 0)
	}
	var wg sync.WaitGroup
	for i, m := range models {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := gate
			var r Result
			if err == nil || local(m) {
				r, err = a.Client.Chat(ctx, Request{Model: m, Provider: provider(a.Settings()), purpose: "Compare answers", Messages: []Message{
					{Role: "system", Content: "Answer the user directly, in their language, in plain Markdown. Be complete but brief."}, {Role: "user", Content: question}}},
					func(s string) { a.emit(Event{Type: "comparing", ID: id, Tab: i, Text: s}) })
			}
			e := Event{Type: "compared", ID: id, Tab: i, Text: r.Text, Cost: r.Cost, Ok: err == nil}
			if errors.Is(err, context.Canceled) {
				e.Detail = "Stopped."
			} else if err != nil {
				e.Detail = err.Error()
			}
			a.emit(e)
		}()
	}
	wg.Wait()
}

// Adopt makes a compared answer part of the conversation.
func (a *Agent) Adopt(question, answer, model string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.msgs = append(a.msgs, Message{Role: "user", Content: question}, Message{Role: "assistant", Content: answer, model: model})
}
