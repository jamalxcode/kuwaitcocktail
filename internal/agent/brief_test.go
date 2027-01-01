package agent

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCite(t *testing.T) {
	l := []Headline{{"One", "BBC", "https://a.example/1"}, {"Two", "AP", "https://b.example/(2)"}}
	if got := cite("- Ports shut. [1, 2] [9]\n- See [this](https://evil.example/)", l); got != "- Ports shut.  [BBC](https://a.example/1) [AP](https://b.example/%282%29) \n- See [this]" {
		t.Fatalf("%q", got)
	}
}

func TestTranslatePieces(t *testing.T) {
	var all []Piece
	for i := range 90 {
		all = append(all, Piece{i, strings.Repeat("word ", 30)})
	}
	n := 0
	for _, b := range batch(all) {
		n += len(b)
		if len(b) > batchPieces {
			t.Fatal(len(b))
		}
	}
	if n != 90 {
		t.Fatal(n)
	}
	sent := []Piece{{0, "Write to jo@example.com"}, {1, "a ⟦1⟧link⟦2⟧"}, {2, "last"}}
	raw, _ := json.Marshal(sent)
	hidden, hid := veil(string(raw))
	if strings.Contains(hidden, "jo@example.com") || len(hid) != 1 {
		t.Fatal(hidden)
	}
	k := ""
	for x := range hid {
		k = x
	}
	got, left := matched("Sure:\n```json\n[{\"i\":0,\"t\":\"اكتب إلى "+k+"\"},{\"i\":1,\"t\":\"رابط ⟦1⟧\"},{\"i\":2,\"t\":\"cut", sent, hid)
	if len(got) != 1 || got[0].T != "اكتب إلى jo@example.com" || len(left) != 2 {
		t.Fatal(got, left)
	}
}

func TestUnfounded(t *testing.T) {
	a := &Agent{msgs: []Message{{Role: "tool", Content: "The port “reopened” on Monday, officials said."}}}
	bad := a.unfounded(`It did [x](https://x.example/ "port reopened on Monday") and [y](https://x.example/ "closed for good").`)
	if len(bad) != 1 || bad[0] != "closed for good" {
		t.Fatal(bad)
	}
}
