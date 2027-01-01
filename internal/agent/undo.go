package agent

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Steps the user can take back. Only what can really be reversed is offered: words typed
// into a field, a choice in a list, moving between pages, opening or closing a tab. What was
// sent, bought or deleted on a site is never claimed to be undone.
type step struct {
	id   int
	back func(context.Context) error
}

const maxUndo = 40

var errMoved = errors.New("the page has moved on since, so this can no longer be undone")

// reversible notes how to take back the step that is being done.
func (a *Agent) reversible(back func(context.Context) error) {
	a.mu.Lock()
	a.back = back
	a.mu.Unlock()
}

// keepUndo files it under the finished step and says whether there was one.
func (a *Agent) keepUndo(id int, ok bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	back := a.back
	a.back = nil
	if back == nil || !ok {
		return false
	}
	if a.undos = append(a.undos, step{id, back}); len(a.undos) > maxUndo {
		a.undos = a.undos[1:]
	}
	return true
}

// Undo takes back one step of the last task, or with 0 all of them, the newest first.
func (a *Agent) Undo(id int) {
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		a.emit(Event{Type: "undone", ID: id, Text: "Stop the assistant first"})
		return
	}
	var do, rest []step
	for _, s := range a.undos {
		if id == 0 || s.id == id {
			do = append(do, s)
		} else {
			rest = append(rest, s)
		}
	}
	a.undos = rest
	a.pages = map[int]string{} // the assistant reads again what it thought it knew
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for i := len(do) - 1; i >= 0; i-- {
		err := do[i].back(ctx)
		e := Event{Type: "undone", ID: do[i].id, Ok: err == nil}
		if err != nil {
			e.Text = fmt.Sprint(err)
		}
		a.emit(e)
	}
}

// backFrom returns a tab from the page it is on now to the one before.
func (a *Agent) backFrom(id int, was string) {
	now, err := a.find(id)
	if err != nil || was == "" || now.URL == "" || stripHash(now.URL) == stripHash(was) {
		return
	}
	a.reversible(func(ctx context.Context) error {
		if t, err := a.find(id); err != nil || stripHash(t.URL) != stripHash(now.URL) {
			return errMoved
		}
		if err := a.Browser.Command(id, "back"); err != nil {
			return err
		}
		a.Browser.Settle(ctx, id)
		return nil
	})
}

type value struct {
	Doc   string `json:"doc"`
	Value string `json:"value"`
	Plain bool   `json:"plain"` // can be put back as it was
}

// fieldBack puts back what a field held, unless the page or the field changed since.
func (a *Agent) fieldBack(ctx context.Context, tab, frame, ref int, fn, arg string, was value) {
	var now value
	if !was.Plain || a.Browser.Call(ctx, tab, frame, "value", map[string]any{"ref": ref}, &now) != nil || now.Doc != was.Doc {
		return
	}
	a.reversible(func(ctx context.Context) error {
		var v value
		if a.Browser.Call(ctx, tab, frame, "value", map[string]any{"ref": ref}, &v) != nil || v.Doc != was.Doc {
			return errMoved
		}
		if v.Value != now.Value {
			return errors.New("this was changed again since, so it was left as it is")
		}
		return a.Browser.Call(ctx, tab, frame, fn, map[string]any{"ref": ref, arg: was.Value}, nil)
	})
}
