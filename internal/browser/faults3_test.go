package browser

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/start"
)

// talker is a computer with a microphone and terminals, and remembers what was shown.
type talker struct {
	*host
	mu    sync.Mutex
	mic   bool
	said  []string
	argvs []string
	terms []*pipe
}

func (h *talker) EvalIn(win int, js string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.said = append(h.said, fmt.Sprint(win, " ", js))
}
func (h *talker) EvalUI(js string) { h.EvalIn(0, js) }
func (h *talker) Record(context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.mic {
		return errors.New("in use")
	}
	h.mic = true
	return nil
}
func (h *talker) StopRecord(context.Context) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.mic {
		return nil, errors.New("nothing")
	}
	h.mic = false
	return make([]byte, 32000), nil
}
func (h *talker) listening() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.mic }
func (h *talker) count(s string) (n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, x := range h.said {
		if strings.Contains(x, s) {
			n++
		}
	}
	return
}
func (h *talker) last(s string) (out string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, x := range h.said {
		if strings.Contains(x, s) {
			out = x
		}
	}
	return
}

func (h *talker) TerminalStyle() string { return "{}" }
func (h *talker) Terminal(argv []string) (platform.Terminal, error) {
	r, w := io.Pipe()
	p := &pipe{out: r, end: w, hold: make(chan bool)}
	h.mu.Lock()
	h.argvs, h.terms = append(h.argvs, strings.Join(argv, " ")), append(h.terms, p)
	h.mu.Unlock()
	return p, nil
}

// pipe is a terminal whose program reads only once hold is closed.
type pipe struct {
	out  *io.PipeReader
	end  *io.PipeWriter
	hold chan bool
	mu   sync.Mutex
	got  strings.Builder
	size string
}

func (p *pipe) Read(b []byte) (int, error) { return p.out.Read(b) }
func (p *pipe) Write(b []byte) (int, error) {
	<-p.hold
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.got.Write(b)
}
func (p *pipe) Close() error       { p.end.Close(); return nil }
func (p *pipe) Busy() bool         { return false }
func (p *pipe) Resize(c, r int)    { p.mu.Lock(); p.size = fmt.Sprint(c, "x", r); p.mu.Unlock() }
func (p *pipe) has() (s, z string) { p.mu.Lock(); defer p.mu.Unlock(); return p.got.String(), p.size }

// talkApp has a pretend OpenRouter whose slow answers wait for the channels.
func talkApp(t *testing.T) (a *App, h *talker, list, words chan bool) {
	a, b := bookApp(t, box{keyName: "k"})
	h = &talker{host: b}
	a.Host = h
	list, words = make(chan bool), make(chan bool)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/transcriptions/models"):
			<-list
			io.WriteString(w, `{"data":[{"id":"a/hear","name":"A: Hear","input_modalities":[{"type":"audio"}],"output_modalities":[{"type":"transcription"}]}]}`)
		case strings.HasSuffix(r.URL.Path, "/transcriptions"):
			io.Copy(io.Discard, r.Body)
			<-words
			io.WriteString(w, `{"text":"something private"}`)
		case strings.HasSuffix(r.URL.Path, "/chat/completions"):
			io.Copy(io.Discard, r.Body)
			<-words
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"The brief\"}}]}\n\ndata: [DONE]\n\n")
		case strings.HasSuffix(r.URL.Path, "/endpoints/zdr"):
			io.WriteString(w, `{"data":[{"model_id":"a/hear"}]}`)
		default:
			io.WriteString(w, `{"data":[]}`)
		}
	}))
	t.Cleanup(srv.Close)
	a.Client.API = srv.URL
	return
}

func say(a *App, what string) { a.HandleUI(`{"cmd":"mic","text":"` + what + `"}`) }

func TestErasingEndsTheMicrophone(t *testing.T) {
	a, h, list, _ := talkApp(t)
	defer close(list)
	say(a, "start")
	until(t, "listening", func() bool { return h.count(`"state":"on"`) > 0 })
	a.Erase()
	until(t, "the microphone is off", func() bool { return !h.listening() })
	until(t, "the interface knows", func() bool { return h.count(`"state":"off"`) > 0 })
}

func TestErasedWordsDoNotComeBack(t *testing.T) {
	a, h, list, words := talkApp(t)
	close(list)
	say(a, "start")
	until(t, "listening", func() bool { return h.count(`"model"`) > 0 })
	say(a, "text")
	until(t, "working", func() bool { return h.count(`"state":"working"`) > 0 })
	time.Sleep(50 * time.Millisecond)
	a.Erase()
	close(words)
	time.Sleep(150 * time.Millisecond)
	if h.count("something private") != 0 {
		t.Error("they did")
	}
	say(a, "start") // and it can be used again
	until(t, "listening again", h.listening)
}

func TestCancelledRecordingStaysCancelled(t *testing.T) {
	a, h, list, _ := talkApp(t)
	say(a, "start")
	until(t, "listening", func() bool { return h.count(`"state":"on"`) > 0 })
	say(a, "drop")
	until(t, "off", func() bool { return h.count(`"state":"off"`) > 0 && !h.listening() })
	close(list)
	time.Sleep(150 * time.Millisecond)
	if s := h.last("kc.mic("); !strings.Contains(s, `"off"`) {
		t.Error(s)
	}
}

func TestClosingItsWindowEndsTheMicrophone(t *testing.T) {
	a, h, list, _ := talkApp(t)
	defer close(list)
	a.HandleUI(`{"cmd":"window"}`)
	until(t, "window", func() bool { a.mu.Lock(); defer a.mu.Unlock(); return len(a.wins) == 2 })
	a.mu.Lock()
	a.use(2)
	a.mu.Unlock()
	say(a, "start")
	until(t, "listening", func() bool { return h.count(`"state":"on"`) > 0 })
	a.mu.Lock()
	a.winClosed(2)
	a.mu.Unlock()
	until(t, "off", func() bool { return !h.listening() })
}

func TestEachWindowGetsItsBrief(t *testing.T) {
	a, h, _, words := talkApp(t)
	a.mu.Lock()
	a.wins[2] = &window{id: 2}
	a.stories = []start.Story{{Title: "News", URL: "https://a.example/", Source: "A"}}
	a.mu.Unlock()
	ask := func(win int) { a.startCommand(win, "brief", "", false, []byte(`{"allow":true,"keep":true}`)) }
	ask(1)
	time.Sleep(50 * time.Millisecond)
	ask(2)
	time.Sleep(50 * time.Millisecond)
	words <- true
	select {
	case words <- true:
	case <-time.After(time.Second):
	}
	until(t, "both", func() bool {
		return strings.Contains(h.last("1 kc.brief("), "The brief") && strings.Contains(h.last("2 kc.brief("), "The brief")
	})
	ask(1)
	time.Sleep(50 * time.Millisecond)
	n := h.count("kc.brief(")
	a.Erase()
	close(words)
	time.Sleep(100 * time.Millisecond)
	if h.count("kc.brief(") != n {
		t.Error("a brief came after erasing")
	}
}

func TestSavedComputersAreNotMixedUp(t *testing.T) {
	a, h, _, _ := talkApp(t)
	a.HandleUI(`{"cmd":"computerSave","value":{"name":"office","addr":"studio"}}`)
	a.HandleUI(`{"cmd":"computerSave","value":{"name":"studio","addr":"elsewhere"}}`)
	a.HandleUI(`{"cmd":"term","text":"office"}`)
	a.HandleUI(`{"cmd":"term","text":"studio","value":"address"}`) // the Connect button of the first
	a.HandleUI(`{"cmd":"term","text":"Studio"}`)
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, want := range []string{"-- studio", "-- studio", "-- elsewhere"} {
		if i >= len(h.argvs) || !strings.HasSuffix(h.argvs[i], want) {
			t.Error(i, want, h.argvs)
		}
	}
}

func TestTypingIsNotLost(t *testing.T) {
	a, h, _, _ := talkApp(t)
	a.HandleUI(`{"cmd":"term"}`)
	id, p := a.active, h.terms[0]
	want := ""
	for i := range 3000 {
		k := fmt.Sprint(i, ";")
		want += k
		a.HandleUI(fmt.Sprintf(`{"cmd":"termIn","tab":%d,"text":"%s"}`, id, k))
	}
	close(p.hold)
	until(t, "all of it", func() bool { s, _ := p.has(); return s == want })
}

func TestRestartedTerminalKeepsItsSize(t *testing.T) {
	a, h, _, _ := talkApp(t)
	a.HandleUI(`{"cmd":"term"}`)
	id := a.active
	a.HandleUI(fmt.Sprintf(`{"cmd":"termSize","tab":%d,"value":{"cols":143,"rows":51}}`, id))
	h.terms[0].end.Close()
	until(t, "ended", func() bool { return h.count(`"end":true`) > 0 })
	a.HandleUI(fmt.Sprintf(`{"cmd":"termIn","tab":%d,"text":"\r"}`, id))
	until(t, "again", func() bool { return h.count(`"again":true`) > 0 })
	if _, z := h.terms[1].has(); z != "143x51" {
		t.Error(z)
	}
}
