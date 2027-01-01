package agent

import (
	"context"
	"slices"
	"testing"
)

func TestUndo(t *testing.T) {
	a, _ := rig(&fake{}, func(Event) string { return "" })
	var order []int
	var got []Event
	a.Emit = func(e Event) { got = append(got, e) }
	keep := func(id int, ok bool, err error) bool {
		a.reversible(func(context.Context) error { order = append(order, id); return err })
		return a.keepUndo(id, ok)
	}
	if !keep(1, true, nil) || keep(2, false, nil) || !keep(3, true, errMoved) || !keep(4, true, nil) || a.keepUndo(5, true) {
		t.Error("only finished, reversible steps are kept")
	}
	a.busy = true
	a.Undo(0)
	if len(order) != 0 || got[0].Ok || got[0].Text == "" {
		t.Error("undone while working", order, got)
	}
	a.busy, got = false, nil
	a.Undo(1)
	a.Undo(0)
	a.Undo(0)
	if !slices.Equal(order, []int{1, 4, 3}) {
		t.Error("newest first, each once", order)
	}
	if len(got) != 3 || !got[1].Ok || got[2].Ok || got[2].Text != errMoved.Error() {
		t.Error(got)
	}
}
