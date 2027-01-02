package browser

import (
	"strings"
	"testing"
)

func TestNotesBesidePages(t *testing.T) {
	sec := box{}
	a, h := bookApp(t, sec)
	a.HandleUI(`{"cmd":"memoSet","id":5,"text":"Ask about the boat","value":{"site":"harbour.example","home":"https://www.harbour.example/a/secret?q=1","color":"rose"}}`)
	a.HandleUI(`{"cmd":"memoSet","id":3,"text":"Earlier","value":{"site":"harbour.example"}}`)
	a.HandleUI(`{"cmd":"memoSet","id":9,"text":"  ","value":{"site":"harbour.example"}}`)
	a.HandleUI(`{"cmd":"memoSet","id":9,"text":"not a site","value":{"site":"https://x.example/"}}`)
	a.HandleUI(`{"cmd":"memoShut","on":true,"value":{"site":"harbour.example"}}`)
	until(t, "kept", func() bool { return strings.Contains(sec.peek(memosName), `"shut":true`) })
	b := New(h, a.Store, sec, "")
	m := b.memos["harbour.example"]
	if len(b.memos) != 1 || m == nil || !m.Shut || m.Home != "https://www.harbour.example" || len(m.List) != 2 || m.List[0].ID != 3 || m.List[1].Color != "rose" {
		t.Fatalf("%+v", m)
	}

	// They move with a backup, and those already there stay as they are.
	f, err := b.backup("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := bookApp(t, box{})
	c.HandleUI(`{"cmd":"memoSet","id":3,"text":"Mine","value":{"site":"harbour.example"}}`)
	if _, err := c.restore("correct horse", f); err != nil {
		t.Fatal(err)
	}
	if l := c.memos["harbour.example"].List; len(l) != 2 || l[0].Text != "Mine" || l[1].Text != "Ask about the boat" {
		t.Error(l)
	}

	// The last one takes the name of the site with it.
	b.HandleUI(`{"cmd":"memoSet","id":3,"text":"","value":{"site":"harbour.example"}}`)
	b.HandleUI(`{"cmd":"memoSet","id":5,"text":"","value":{"site":"harbour.example"}}`)
	until(t, "forgotten", func() bool { return sec.peek(memosName) == "" })

	// What cannot be opened is not written over.
	bad := box{memosName: "{"}
	d := New(h, a.Store, bad, "")
	if d.HandleUI(`{"cmd":"memoSet","id":5,"text":"x","value":{"site":"harbour.example"}}`); !d.shut[memosName] {
		t.Error("a damaged list should be left alone")
	}
}
