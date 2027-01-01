package browser

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
)

func ids(l []*tab) (out []int) {
	for _, t := range l {
		out = append(out, t.ID)
	}
	return
}

func TestWindows(t *testing.T) {
	a, h := bookApp(t, box{})
	a.HandleUI(`{"cmd":"new"}`) // tabs 1 and 2 in window 1
	a.onEvent(platform.Event{Kind: platform.EvMenu, Tab: 1, Data: "window"})
	if !slices.Equal(h.wins, []int{2}) || a.window.id != 2 || len(a.mine()) != 1 || len(a.tabs) != 3 {
		t.Fatal(h.wins, a.window.id, ids(a.mine()))
	}
	a.handle(2, `{"cmd":"new"}`)
	a.handle(1, `{"cmd":"activate","tab":1}`)
	if a.wins[1].active != 1 || a.wins[2].active != 4 || a.window.id != 1 {
		t.Error("each window has its own tab in use", a.wins[1].active, a.wins[2].active)
	}
	a.handle(2, `{"cmd":"layout","value":{"Top":1}}`)
	if a.window.id != 1 {
		t.Error("a window resizing by itself is not the one in use")
	}
	a.handle(1, `{"cmd":"detach","tab":2}`)
	if a.wins[3] == nil || a.wins[3].active != 2 || a.wins[1].active != 1 {
		t.Error("moved to its own window", a.wins)
	}
	a.handle(1, `{"cmd":"detach","tab":1}`)
	if len(a.wins) != 3 {
		t.Error("the only tab stays")
	}
	a.onEvent(platform.Event{Kind: platform.EvWinClose, Tab: 2})
	if len(a.wins) != 2 || !slices.Equal(ids(a.tabs), []int{1, 2}) {
		t.Error("its tabs close with it", ids(a.tabs))
	}
	a.handle(3, `{"cmd":"close","tab":2}`)
	if len(a.wins) != 1 || !slices.Contains(h.wins, -3) {
		t.Error("the window closes with its last tab", h.wins)
	}
	a.onEvent(platform.Event{Kind: platform.EvWinClose, Tab: 1})
	if len(a.tabs) != 1 || len(a.wins) != 1 {
		t.Error("the last window keeps its tabs for next time")
	}
}

func TestWindowsComeBack(t *testing.T) {
	sec := box{}
	a, _ := bookApp(t, sec)
	a.HandleUI(`{"cmd":"settings","value":{"reopenTabs":true}}`)
	load(a, "https://a.com/")
	a.HandleUI(`{"cmd":"group","text":"Trip"}`)
	a.HandleUI(`{"cmd":"window"}`)
	load(a, "https://b.com/")
	until(t, "saved", func() bool { return strings.Contains(sec.peek("tabs"), "b.com") })
	h := &host{}
	b := New(h, a.Store, sec, "")
	if len(b.wins) != 2 || len(h.wins) != 0 || b.tabs[0].Group != "Trip" {
		t.Fatal(b.wins, h.wins, b.tabs)
	}
	b.handle(1, `{"cmd":"ready"}`)
	if !slices.Equal(h.wins, []int{2}) {
		t.Error(h.wins)
	}
}

func TestTabGroups(t *testing.T) {
	a, _ := bookApp(t, box{})
	for range 4 {
		a.HandleUI(`{"cmd":"new"}`)
	}
	put := func(id int, g string) {
		b, _ := json.Marshal(map[string]any{"cmd": "group", "tab": id, "text": g})
		a.HandleUI(string(b))
	}
	is := func(what string, order []int, groups string) {
		t.Helper()
		var g []string
		for _, x := range a.tabs {
			g = append(g, x.Group)
		}
		if !slices.Equal(ids(a.tabs), order) || strings.Join(g, ",") != groups {
			t.Error(what, ids(a.tabs), g)
		}
	}
	put(2, "A")
	put(4, "A")
	is("gathered", []int{1, 2, 4, 3, 5}, ",A,A,,")
	a.HandleUI(`{"cmd":"move","tab":5,"value":2}`)
	is("dropped inside a group", []int{1, 2, 5, 4, 3}, ",A,A,A,")
	a.HandleUI(`{"cmd":"move","tab":5,"value":0}`)
	is("taken out", []int{5, 1, 2, 4, 3}, ",,A,A,")
	a.HandleUI(`{"cmd":"groupName","text":"A","value":"B"}`)
	is("renamed", []int{5, 1, 2, 4, 3}, ",,B,B,")
	a.HandleUI(`{"cmd":"groupClose","text":"B"}`)
	until(t, "closed", func() bool { a.mu.Lock(); defer a.mu.Unlock(); return len(a.tabs) == 3 })
	is("closed", []int{5, 1, 3}, ",,")
	a.tabs[0].URL, a.tabs[2].URL = "https://x.com/1", "https://www.x.com/2"
	a.HandleUI(`{"cmd":"groupSites"}`)
	is("by site", []int{5, 3, 1}, "x.com,x.com,")
}

func TestAITabsGetAGroup(t *testing.T) {
	a, _ := bookApp(t, box{})
	a.aiWin, a.aiGroup = 1, aiGroup+"Find flights"
	c := control{a}
	c.Open("https://a.com/", false)
	a.HandleUI(`{"cmd":"new"}`)
	c.Open("https://b.com/", false)
	n := 0
	for i, x := range a.tabs {
		if x.Group == "✦ Find flights" {
			n++
			if i > 2 {
				t.Error("not together", ids(a.tabs))
			}
		}
	}
	if n != 2 {
		t.Error(n)
	}
}

func TestBackup(t *testing.T) {
	a, _ := bookApp(t, box{})
	a.Book.Keep("https://secret.example/", "Secret", "forever")
	a.HandleUI(`{"cmd":"settings","value":{"language":"Arabic"}}`)
	a.computers = []computer{{Name: "Mini", Addr: "me@mini.local"}}
	if _, err := a.backup("short"); err == nil {
		t.Error("weak password")
	}
	f, err := a.backup("correct horse")
	if err != nil || strings.Contains(string(f), "secret.example") {
		t.Fatal(err)
	}
	b, _ := bookApp(t, box{})
	b.Book.Keep("https://mine.example/", "Mine", "forever")
	if _, err := b.restore("wrong horse!", f); err == nil {
		t.Error("wrong password")
	}
	if b.Store.Get().Language == "Arabic" {
		t.Error("changed by a failed restore")
	}
	n, err := b.restore("correct horse", f)
	l, _ := b.Book.List()
	if err != nil || n != 1 || len(l) != 2 || b.Store.Get().Language != "Arabic" || len(b.computers) != 1 {
		t.Error(n, err, l, b.computers)
	}
	f[len(f)-10] ^= 1
	if _, err := b.restore("correct horse", f); err == nil {
		t.Error("damaged")
	}
}

func TestChatsAreKeptOnlyIfWanted(t *testing.T) {
	sec := box{}
	a, _ := bookApp(t, sec)
	say := func(id int, q string) {
		a.hear(agent.Event{Type: "user", Text: q})
		a.hear(agent.Event{Type: "text", ID: id, Text: "ans"})
		a.hear(agent.Event{Type: "text", ID: id, Text: "wer"})
		a.hear(agent.Event{Type: "step", ID: 90, Text: "Read x"})
		a.hear(agent.Event{Type: "state"})
	}
	say(1, "first question")
	time.Sleep(60 * time.Millisecond)
	if sec.peek("chats") != "" {
		t.Fatal("off by default")
	}
	a.HandleUI(`{"cmd":"reset"}`)
	a.HandleUI(`{"cmd":"settings","value":{"saveChats":true}}`)
	say(2, "second question")
	until(t, "saved", func() bool { return strings.Contains(sec.peek("chats"), "second question") })
	if s := sec.peek("chats"); strings.Contains(s, "first") || !strings.Contains(s, `"answer"`) || strings.Contains(s, "Read x") {
		t.Error(s)
	}
	b := New(&host{}, a.Store, sec, "")
	if len(b.talk.chats) != 1 {
		t.Fatal(b.talk.chats)
	}
	j, _ := json.Marshal(map[string]any{"cmd": "chatOpen", "id": b.talk.chats[0].ID})
	b.HandleUI(string(j))
	if len(b.talk.events) != 2 || b.talk.id != b.talk.chats[0].ID {
		t.Error(b.talk.events)
	}
	b.Erase()
	until(t, "erased", func() bool { return sec.peek("chats") == "" })
}
