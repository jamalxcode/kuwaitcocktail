package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// talk is the conversation as the interface shows it, kept in memory so that a window
// opened later can show it too, and the chats the user chose to keep.
type talk struct {
	talkMu sync.Mutex
	id     int64 // of this chat; 0 until something is said
	events []agent.Event
	quote  *agent.Quote // attached to the next message
	chats  []savedChat  // newest first
}

type savedChat struct {
	ID     int64         `json:"id"`
	Title  string        `json:"title"`
	Time   time.Time     `json:"time"`
	Events []agent.Event `json:"events"`
	Chat   agent.Chat    `json:"chat"`
}

const (
	chatsName = "chats"
	maxChats  = 200
	maxEvents = 5000
)

func (a *App) openChats() {
	raw, err := a.Secrets.Get(chatsName)
	if err == nil && raw != "" {
		err = json.Unmarshal([]byte(raw), &a.talk.chats)
	}
	if err != nil {
		a.shut[chatsName] = true
	}
}

// hear passes what the assistant says to every window, and remembers it.
func (a *App) hear(e agent.Event) {
	if e.Type == "made" && e.Out != nil {
		a.madeMu.Lock()
		a.made.init()
		a.made.files[e.ID] = e.Out.Files
		a.madeMu.Unlock()
	}
	if e.Type == "error" {
		a.mishaps.add("Assistant, "+e.Detail, e.Text)
		defer a.toUI("agent", e)
		e.Kind, e.Options = "", nil // trying again is for now, not for a chat opened later
	}
	told := e.Type == "error"
	if e.Type == "stepdone" && e.Undo {
		a.toUI("agent", e)
		e.Undo = false // only for now, too
		told = true
	}
	a.talk.talkMu.Lock()
	l := a.talk.events
	switch e.Type {
	case "state", "finished", "comparing", "cost", "undone":
	case "text":
		i := len(l) - 1
		for i >= 0 && (l[i].Type != "text" || l[i].ID != e.ID) && i > len(l)-20 {
			i--
		}
		if i >= 0 && l[i].Type == "text" && l[i].ID == e.ID {
			l[i].Text += e.Text
			break
		}
		fallthrough
	default:
		if len(l) < maxEvents {
			a.talk.events = append(l, e)
		}
		if a.talk.id == 0 && (e.Type == "user" || e.Type == "compare") {
			a.talk.id = time.Now().UnixMilli()
		}
	}
	a.talk.talkMu.Unlock()
	if !told {
		a.toUI("agent", e)
	}
	if e.Type == "state" && !e.Busy {
		a.keepChat()
		go a.balance()
	}
}

// replay shows the conversation in a window that was just opened.
func (a *App) replay(win int) {
	a.talk.talkMu.Lock()
	l, q := slices.Clone(a.talk.events), a.talk.quote
	a.talk.talkMu.Unlock()
	busy, tab := a.Agent.Busy()
	if len(l) > 0 || busy {
		a.toWin(win, "replay", append(l, agent.Event{Type: "state", Busy: busy, Tab: tab}))
	}
	if q != nil {
		a.toWin(win, "quote", q)
	}
}

// keepChat saves the conversation if the user wants chats kept.
func (a *App) keepChat() {
	if !a.Store.Get().SaveChats {
		return
	}
	chat := a.Agent.Export()
	a.talk.talkMu.Lock()
	defer a.talk.talkMu.Unlock()
	if a.talk.id == 0 {
		return
	}
	c := savedChat{ID: a.talk.id, Time: time.Now(), Chat: chat}
	for _, e := range a.talk.events {
		switch e.Type {
		case "user", "compare":
			if c.Title == "" {
				c.Title = clip(e.Text, 80)
			}
		case "made": // pictures, sound and video are only kept where the user saves them
			e = agent.Event{Type: "text", ID: e.ID, Text: "*" + e.Text + " made something here. It was not kept with the chat.*"}
		case "text", "error", "compared", "hidden":
		default:
			continue
		}
		c.Events = append(c.Events, e)
	}
	a.talk.chats = append([]savedChat{c}, slices.DeleteFunc(a.talk.chats, func(x savedChat) bool { return x.ID == c.ID })...)
	a.talk.chats = a.talk.chats[:min(len(a.talk.chats), maxChats)]
	a.saveChats()
}

func clip(s string, n int) string {
	if r := []rune(strings.Join(strings.Fields(s), " ")); len(r) > n {
		return string(r[:n]) + "…"
	}
	return strings.Join(strings.Fields(s), " ")
}

func (a *App) saveChats() {
	a.persist(chatsName, func() string {
		a.talk.talkMu.Lock()
		defer a.talk.talkMu.Unlock()
		if len(a.talk.chats) == 0 {
			return ""
		}
		b, _ := json.Marshal(a.talk.chats)
		return string(b)
	})
}

func (a *App) sendChats() {
	type row struct {
		ID    int64     `json:"id"`
		Title string    `json:"title"`
		Time  time.Time `json:"time"`
	}
	l := []row{}
	a.talk.talkMu.Lock()
	for _, c := range a.talk.chats {
		l = append(l, row{c.ID, c.Title, c.Time})
	}
	a.talk.talkMu.Unlock()
	a.toUI("chats", l)
}

// newChat forgets the conversation everywhere but in the kept chats.
func (a *App) newChat() {
	a.dropMade()
	a.Agent.Reset()
	a.talk.talkMu.Lock()
	a.talk.id, a.talk.events, a.talk.quote = 0, nil, nil
	a.talk.talkMu.Unlock()
	a.toUI("cleared", nil)
}

func (a *App) dropChats() {
	a.talk.talkMu.Lock()
	a.talk.id, a.talk.events, a.talk.quote, a.talk.chats = 0, nil, nil, nil
	a.talk.talkMu.Unlock()
	a.saveChats()
}

func (a *App) setQuote(q *agent.Quote) {
	a.talk.talkMu.Lock()
	a.talk.quote = q
	a.talk.talkMu.Unlock()
	a.toUI("quote", q)
}

func (a *App) ask(text string, q *agent.Quote) {
	if busy, _ := a.Agent.Busy(); !busy {
		a.mu.Lock()
		a.aiWin, a.aiGroup = a.window.id, aiGroup+groupName(text)
		a.mu.Unlock()
	} else if q != nil {
		a.toUI("notice", "The assistant is busy. Try again when it has finished")
		return
	}
	a.Agent.SendWith(text, q)
}

// aboutSelection sends the text the user selected on a page, with what to do with it.
func (a *App) aboutSelection(id int, what string) {
	c := control{a}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var s struct{ URL, Text string }
	for _, f := range append([]int{0}, c.Frames(ctx, id)...) {
		s.Text = ""
		if c.Call(ctx, id, f, "selection", map[string]any{}, &s) == nil && strings.TrimSpace(s.Text) != "" {
			break
		}
	}
	if strings.TrimSpace(s.Text) == "" {
		a.toUI("notice", "Select some text on the page first")
		return
	}
	q := &agent.Quote{Tab: id, URL: s.URL, Text: s.Text, Name: "Selection from " + privacy.Site(s.URL)}
	lang := a.Store.Get().Language
	other := map[bool]string{true: "Arabic", false: "English"}[lang == "English"]
	task := map[string]string{
		"explain":   "Explain the attached text simply and briefly.",
		"translate": "Translate the attached text into " + lang + ", or into " + other + " if it already is in " + lang + ". Answer with the translation only.",
		"rewrite":   "Rewrite the attached text so that it reads clearly and naturally. Keep its language and meaning. Answer with the new text only.",
	}[what]
	if task == "" { // the user writes the question
		a.setQuote(q)
		return
	}
	a.ask(task, q)
}

// chatCommand handles the messages about the conversation. It must not hold mu.
func (a *App) chatCommand(cmd string, id int, text string, on bool, value json.RawMessage) bool {
	switch cmd {
	case "send":
		a.talk.talkMu.Lock()
		q := a.talk.quote
		a.talk.talkMu.Unlock()
		if busy, _ := a.Agent.Busy(); q != nil && !busy {
			a.setQuote(nil)
		}
		a.ask(text, q)
	case "quote":
		var q *agent.Quote
		json.Unmarshal(value, &q)
		if q != nil {
			q.URL, q.Tab = "", 0 // from the chat itself; only a page has an address
		}
		a.setQuote(q)
	case "selection":
		a.mu.Lock()
		t := a.active
		a.mu.Unlock()
		go a.aboutSelection(t, text)
	case "chats":
		a.sendChats()
	case "chatOpen":
		if busy, _ := a.Agent.Busy(); busy {
			a.toUI("notice", "Stop the current task first")
			return true
		}
		a.talk.talkMu.Lock()
		i := slices.IndexFunc(a.talk.chats, func(c savedChat) bool { return c.ID == int64(id) })
		var c savedChat
		if i >= 0 {
			c = a.talk.chats[i]
		}
		a.talk.talkMu.Unlock()
		if i < 0 {
			return true
		}
		a.newChat()
		a.Agent.Load(c.Chat)
		a.talk.talkMu.Lock()
		a.talk.id, a.talk.events = c.ID, slices.Clone(c.Events)
		a.talk.talkMu.Unlock()
		a.toUI("replay", c.Events)
	case "chatDelete", "chatsClear":
		a.talk.talkMu.Lock()
		a.talk.chats = slices.DeleteFunc(a.talk.chats, func(c savedChat) bool { return cmd == "chatsClear" || c.ID == int64(id) })
		if cmd == "chatsClear" || a.talk.id == int64(id) {
			a.talk.id = 0 // it is not saved again until something new is said
		}
		a.talk.talkMu.Unlock()
		a.saveChats()
		a.sendChats()
	case "compare":
		var models []string
		json.Unmarshal(value, &models)
		text = strings.TrimSpace(text)
		if text == "" || len(models) < 2 || len(models) > 3 {
			return true
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		a.madeMu.Lock()
		a.made.init()
		a.made.stop[id] = cancel
		a.madeMu.Unlock()
		go func() {
			defer cancel()
			a.Agent.Compare(ctx, id, text, models)
			a.madeMu.Lock()
			delete(a.made.stop, id)
			a.madeMu.Unlock()
			a.keepChat()
			a.balance()
		}()
	case "adopt":
		var v struct{ Answer, Model string }
		json.Unmarshal(value, &v)
		a.Agent.Adopt(text, v.Answer, v.Model)
		a.keepChat()
	case "mic":
		go a.dictate(text)
	default:
		return false
	}
	return true
}

// dictate runs the microphone: "start", then "text" to turn what was said into words,
// "file" to get the recording itself, or "drop".
func (a *App) dictate(what string) {
	win := int(a.inUse.Load())
	say := func(state string, more map[string]any) {
		m := map[string]any{"state": state}
		for k, v := range more {
			m[k] = v
		}
		a.toWin(win, "mic", m)
	}
	fail := func(err error) { say("off", map[string]any{"error": err.Error()}) }
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	s := a.Store.Get()
	if what == "start" {
		if err := a.Host.Record(ctx); err != nil {
			fail(err)
			return
		}
		say("on", nil)
		if m, err := a.Client.Choose(ctx, s, "transcription", s.Voice); err == nil {
			say("on", map[string]any{"model": m.Name, "keeps": s.ZDR && !m.ZDR})
		}
		return
	}
	pcm, err := a.Host.StopRecord(ctx)
	if what == "drop" {
		say("off", nil)
		return
	}
	if err == nil && len(pcm) < 16000*2/3 {
		err = errors.New("Nothing was recorded. Hold on a little longer before pressing again.")
	}
	if err != nil {
		fail(err)
		return
	}
	data := "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(agent.Wav(pcm, 16000))
	if what == "file" {
		say("file", map[string]any{"data": data, "name": "Recording.wav"})
		return
	}
	say("working", nil)
	m, err := a.Client.Choose(ctx, s, "transcription", s.Voice)
	if err != nil {
		fail(err)
		return
	}
	file, _ := json.Marshal([]agent.Input{{Name: "Recording.wav", Data: data}})
	out, err := a.Client.Make(ctx, s, "transcription", m.ID, map[string]json.RawMessage{"file": file}, agent.Consent{}, func(string) {})
	if err != nil {
		fail(err)
		return
	}
	if out.Text == agent.Silence {
		out.Text = ""
	}
	say("text", map[string]any{"text": out.Text})
}
