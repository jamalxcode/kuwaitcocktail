package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
)

// mic is the browser's one recording from the microphone, from the press on its button
// until the words or the sound have arrived.
type mic struct {
	micMu sync.Mutex // guards the fields; never held while the system is asked something
	hold  sync.Mutex // one at a time stops the recorder
	turn  int        // goes up with every step, so that answers to an earlier one are dropped
	state string     // "", "opening", "on", "working" or "ending"
	win   int        // whose interface shows it
	stop  context.CancelFunc
	pcm   []byte         // what was heard, once it is full
	about map[string]any // the AI it would go to
}

// micMost is how long one recording can be. The recorder's own limit is a little higher.
var micMost = 13 * time.Minute

// tell shows a state in the window of the recording. Call with micMu held.
func (a *App) tellMic(state string, more map[string]any) {
	m := map[string]any{"state": state}
	for k, v := range more {
		m[k] = v
	}
	a.toWin(a.mic.win, "mic", m)
}

// dictate runs the microphone: "start", then "text" to turn what was said into words,
// "file" to get the recording itself, or "drop".
func (a *App) dictate(win int, what string) {
	switch what {
	case "start":
		a.openMic(win)
	case "drop":
		a.dropMic(0)
	default:
		a.endMic(win, what == "file")
	}
}

func (a *App) openMic(win int) {
	m := &a.mic
	m.micMu.Lock()
	if m.state != "" {
		why, work := "", m.state == "working"
		if work {
			why = "Your last recording is still being turned into text"
		} else if m.win != win {
			why = "The microphone is in use in another window"
		}
		m.micMu.Unlock()
		if why != "" {
			n := tip("need mic", why)
			if work {
				n = n.with("Cancel it", map[string]any{"cmd": "mic", "text": "drop"})
			}
			a.toWin(win, "notice", n)
		}
		return
	}
	ctx, stop := context.WithCancel(a.life.now())
	m.turn++
	me := m.turn
	m.state, m.win, m.stop, m.pcm, m.about = "opening", win, stop, nil, nil
	m.micMu.Unlock()

	wait, cancel := context.WithTimeout(ctx, 3*time.Minute) // macOS may ask the user
	defer cancel()
	err := a.Host.Record(wait)
	m.micMu.Lock()
	if err != nil || m.turn != me {
		wanted := m.turn == me
		m.state = "ending"
		m.micMu.Unlock()
		a.Host.StopRecord(context.Background()) // also if it would only begin later
		m.micMu.Lock()
		defer m.micMu.Unlock()
		m.state = ""
		if wanted {
			a.tellMic("off", map[string]any{"error": err.Error()})
		}
		return
	}
	m.state = "on"
	a.tellMic("on", nil)
	m.micMu.Unlock()
	time.AfterFunc(micMost, func() { a.fullMic(me) })

	s := a.Store.Get()
	if x, err := a.Client.Choose(wait, s, "transcription", s.Voice); err == nil {
		m.micMu.Lock()
		if m.turn == me {
			m.about = map[string]any{"model": x.Name, "keeps": s.ZDR && !x.ZDR}
			a.tellMic("on", m.about)
		}
		m.micMu.Unlock()
	}
}

// fullMic stops listening once a recording is as long as it can be. What was said is kept
// for the user to send or drop.
func (a *App) fullMic(turn int) {
	m := &a.mic
	m.hold.Lock()
	defer m.hold.Unlock()
	m.micMu.Lock()
	on := m.turn == turn && m.state == "on"
	m.micMu.Unlock()
	if !on {
		return
	}
	pcm, err := a.Host.StopRecord(context.Background())
	m.micMu.Lock()
	defer m.micMu.Unlock()
	if err == nil && (m.state == "on" || m.state == "working") {
		m.pcm = pcm
	}
	if m.turn != turn {
		return
	}
	if err != nil {
		m.turn++
		m.state = ""
		a.tellMic("off", map[string]any{"error": err.Error()})
		return
	}
	full := map[string]any{"full": int(micMost.Minutes())}
	for k, v := range m.about {
		full[k] = v
	}
	m.about = full
	a.tellMic("on", full)
}

func (a *App) endMic(win int, file bool) {
	m := &a.mic
	m.micMu.Lock()
	if m.state != "on" {
		if m.state == "" {
			m.win = win
			a.tellMic("off", map[string]any{"error": "Nothing is being recorded."})
		}
		m.micMu.Unlock()
		return
	}
	m.stop()
	ctx, stop := context.WithTimeout(a.life.now(), 3*time.Minute)
	defer stop()
	m.turn++
	me := m.turn
	m.state, m.stop = "working", stop
	m.micMu.Unlock()

	done := func(state string, more map[string]any) {
		m.micMu.Lock()
		defer m.micMu.Unlock()
		if m.turn == me { // not dropped or erased meanwhile
			m.state, m.pcm = "", nil
			a.tellMic(state, more)
		}
	}
	fail := func(err error) { done("off", map[string]any{"error": err.Error()}) }

	m.hold.Lock()
	m.micMu.Lock()
	pcm := m.pcm
	m.micMu.Unlock()
	var err error
	if pcm == nil {
		pcm, err = a.Host.StopRecord(context.Background())
	}
	m.hold.Unlock()
	if err == nil && len(pcm) < 16000*2/3 {
		err = errors.New("Nothing was recorded. Hold on a little longer before pressing again.")
	}
	if err != nil {
		fail(err)
		return
	}
	data := "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(agent.Wav(pcm, 16000))
	if file {
		done("file", map[string]any{"data": data, "name": "Recording.wav"})
		return
	}
	m.micMu.Lock()
	if m.turn == me {
		a.tellMic("working", nil)
	}
	m.micMu.Unlock()
	s := a.Store.Get()
	x, err := a.Client.Choose(ctx, s, "transcription", s.Voice)
	if err != nil {
		fail(err)
		return
	}
	in, _ := json.Marshal([]agent.Input{{Name: "Recording.wav", Data: data}})
	out, err := a.Client.Make(ctx, s, "transcription", x.ID, map[string]json.RawMessage{"file": in}, agent.Consent{}, func(string) {})
	if err != nil {
		fail(err)
		return
	}
	if out.Text == agent.Silence {
		out.Text = ""
	}
	done("text", map[string]any{"text": out.Text})
}

// dropMic switches the microphone off and forgets what was heard, also what is being
// turned into text. With win, only if it belongs to that window. It does not wait.
func (a *App) dropMic(win int) {
	m := &a.mic
	m.micMu.Lock()
	defer m.micMu.Unlock()
	if m.state == "" || m.state == "ending" || win != 0 && m.win != win {
		return
	}
	was := m.state
	m.turn++
	m.stop()
	m.state, m.pcm, m.about = "ending", nil, nil
	a.tellMic("off", nil)
	go func() {
		m.hold.Lock()
		a.Host.StopRecord(context.Background())
		m.hold.Unlock()
		if was != "opening" { // openMic is still there to end that
			m.micMu.Lock()
			m.state = ""
			m.micMu.Unlock()
		}
	}()
}
