package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

// The user can check whether their AIs work: one small sum for each, which must come
// back through a tool as browsing does, then a few everyday tasks for those that can. Nothing about the user is in it. Before it
// starts they see what it costs at most, and it never goes over the amount they chose.

const (
	maxTrials = 10
	trialIn   = 400  // tokens, on the high side
	trialOut  = 1500 // room for models that think first
)

// Trial is how one model did.
type Trial struct {
	Model string  `json:"model"`
	State string  `json:"state"` // waiting, works, talks, failed or skipped
	Note  string  `json:"note,omitempty"`
	Cost  float64 `json:"cost"`
	Secs  float64 `json:"secs"` // for one answer, on average
	Pass  int     `json:"pass"`
	Of    int     `json:"of"`
}

// Trials lists the models the user has in use, and what testing them costs at most.
func (c *Client) Trials(ctx context.Context, s settings.Settings) (l []string, most float64) {
	add := func(id string) {
		if id != "" && id != "auto" && !slices.Contains(l, id) && len(l) < maxTrials {
			l = append(l, id)
			most += c.trialCost(ctx, id) * float64(allTasks)
		}
	}
	if s.Model != "auto" {
		add(s.Model)
	}
	for _, x := range s.AIs {
		if x.Kind == "" {
			add(x.ID)
		}
	}
	add(s.Router)
	for _, sl := range settings.Slots {
		add(s.Slots[sl.ID])
	}
	return
}

func (c *Client) trialCost(ctx context.Context, id string) float64 {
	m, _ := c.Lookup(ctx, id)
	return (m.In*trialIn + m.Out*trialOut) / 1e6
}

// Test tries the models one after the other and stops before limit dollars are spent.
func (c *Client) Test(ctx context.Context, s settings.Settings, models []string, limit float64, tell func(Trial)) (spent float64) {
	tool := []map[string]any{spec("report", "Report the result.", param{"sum", "integer", "The sum", true})}
	for _, id := range models {
		t := Trial{Model: id, State: "waiting"}
		tell(t)
		most := c.trialCost(ctx, id)
		_, known := c.Lookup(ctx, id)
		why := ""
		switch err := c.Gate(ctx, most); {
		case ctx.Err() != nil:
			why = "Stopped."
		case local(id):
		case err != nil:
			why = err.Error()
		case !known:
			why = "OpenRouter no longer offers it, or its list could not be loaded."
		case spent+most > limit:
			why = "Left out, because it could go over the amount you chose."
		}
		if why != "" {
			t.State, t.Note = "skipped", why
			tell(t)
			continue
		}
		start := time.Now()
		say := map[bool]string{true: "Add 17 and 25, then call the tool report with the sum.", false: "What is 17 plus 25? Answer with the number only."}
		ask := func(tools []map[string]any, text string) (Result, error) {
			cx, cancel := context.WithTimeout(ctx, 90*time.Second)
			defer cancel()
			r, err := c.Chat(cx, Request{Model: id, Tools: tools, MaxTok: trialOut, Provider: provider(s), purpose: "Test your AIs",
				Messages: []Message{{Role: "user", Content: text}}}, nil)
			spent += r.Cost
			t.Cost += r.Cost
			return r, err
		}
		r, err := ask(tool, say[true])
		var ae *APIError
		if errors.As(err, &ae) && ae.noProvider() && spent+most <= limit { // as the chat does
			if r, err = ask(nil, say[false]); err == nil {
				t.State, t.Note = "talks", "With your privacy settings it can only chat, not see or use pages."
			}
		}
		t.Secs = time.Since(start).Seconds()
		switch {
		case err != nil:
			t.State, t.Note = "failed", err.Error()
			if errors.Is(err, context.Canceled) {
				t.State, t.Note = "skipped", "Stopped."
			} else if errors.Is(err, context.DeadlineExceeded) {
				t.Note = "No answer within 90 seconds."
			}
		case t.State == "talks":
			if !strings.Contains(r.Text, "42") {
				t.State, t.Note = "failed", "It answered, but not with the right number."
			}
		case len(r.Calls) == 0:
			t.State, t.Note = "talks", "It answered, but did not use the tool it was given. It may be weak at operating pages."
			if r.Text == "" {
				t.State, t.Note = "failed", "It sent an empty answer."
			}
		default:
			var v struct{ Sum any }
			json.Unmarshal([]byte(r.Calls[0].Function.Arguments), &v)
			if t.State = "works"; fmt.Sprint(v.Sum) != "42" {
				t.State, t.Note = "failed", "It used the tool with the wrong number."
			}
		}
		if t.State == "works" {
			t.Pass, t.Of = 1, 1
			tell(t)
			c.everyday(ctx, &t, func() bool { return spent+most <= limit }, func(text string) (Result, error) { return ask(everydayTools, text) })
			t.Secs = time.Since(start).Seconds() / float64(t.Of)
		}
		tell(t)
	}
	return spent
}

// everyday gives a model the other tasks, as far as the money goes.
func (c *Client) everyday(ctx context.Context, t *Trial, room func() bool, ask func(string) (Result, error)) {
	var can, missed []string
	for i, d := range everydays {
		if ctx.Err() != nil || !room() {
			missed = append(missed, fmt.Sprintf("%d tasks left out, because of the amount you chose", len(everydays)-i))
			break
		}
		t.Of++
		switch r, err := ask(d.ask); {
		case err != nil:
			missed = append(missed, "one answer did not arrive")
		case d.right(r.Calls):
			t.Pass++
			can = append(can, d.name)
		default:
			missed = append(missed, d.miss)
		}
	}
	if len(can) > 0 {
		t.Note = "It " + strings.Join(can, ", ") + "."
	}
	if len(missed) > 0 {
		t.Note = strings.TrimSpace(t.Note + " But: " + strings.Join(missed, "; ") + ".")
	}
}
