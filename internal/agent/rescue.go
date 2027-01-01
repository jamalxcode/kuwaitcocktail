package agent

import (
	"context"
	"errors"
	"slices"
	"time"
)

// When a model fails, the question is not lost: it can go to another model that works
// under the same privacy settings, or to the same one again.

// pending question, kept until the next one.
type question struct {
	text     string
	quote    *Quote
	attached bool // the quote is in the conversation already
	added    bool // and so are the words
}

// rescue is what may follow an error: nothing, trying again, or other models too.
func (a *Agent) rescue(err error) (again bool, ways []string) {
	var ae *APIError
	switch {
	case errors.Is(err, errNoKey) || errors.Is(err, errPaused) || errors.As(err, new(OverLimit)):
		return false, nil
	case errors.As(err, &ae):
		if ae.Code == 401 || ae.Code == 402 { // no model would do better
			return false, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		return true, a.ways(ctx, a.model())
	}
	return true, nil
}

// ways lists up to three models that can do the whole job under the user's settings.
// Those chosen for the router come first, then the ones used lately.
func (a *Agent) ways(ctx context.Context, failed string) (out []string) {
	s := a.Settings()
	ids := []string{s.Slots["browse"], s.Slots["quick"], s.Slots["reason"], s.Slots["research"], s.Slots["vision"]}
	for _, x := range s.AIs {
		if x.Kind == "" {
			ids = append(ids, x.ID)
		}
	}
	for _, id := range ids {
		if id == "" || id == "auto" || id == failed || slices.Contains(out, id) || len(out) == 3 {
			continue
		}
		if !local(id) {
			m, ok := a.Client.Lookup(ctx, id)
			if !ok || !m.Tools || s.ZDR && (!m.ZDR || m.Talks) {
				continue
			}
		}
		out = append(out, id)
	}
	return
}

// Retry goes on with the question that failed, with the model chosen now.
func (a *Agent) Retry() {
	a.mu.Lock()
	q := a.asked
	busy := a.busy
	a.mu.Unlock()
	if !busy && q.text != "" {
		a.begin(q)
	}
}
