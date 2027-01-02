package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/ui"
)

// terminals holds the running terminals. Remote ones are the system's own ssh, so
// keys, passwords and known computers stay where they already are.
type terminals struct {
	terms     map[int]*session
	readMu    sync.Mutex
	reads     map[int]chan string // text asked of the interface
	nextRead  int
	computers []computer
	memos     map[string]*memoSite // notes beside pages, by site
}

type session struct {
	platform.Terminal
	argv       []string
	win        int        // whose interface draws it
	in         *typed     // what the user types
	cols, rows int        // as drawn, 0 if not yet; guarded by App.mu
	gate       *sync.Cond // guards the fields below
	sent       int        // bytes the interface has not drawn yet
	last       time.Time  // of output
	over       bool
	warn       bool // told that something is still running
}

// computer is one the user saved.
type computer struct {
	Name string `json:"name"`
	Addr string `json:"addr"` // user@host or user@host:port
}

// typed waits until the program reads it. Nothing is left out on the way: when too much
// has gathered, nothing more is taken until all of it has been read.
type typed struct {
	mu   sync.Mutex
	more *sync.Cond
	l    []string
	size int
	full bool
	shut bool
}

const maxTyped = 8 << 20 // bytes waiting

func newTyped() *typed {
	q := &typed{}
	q.more = sync.NewCond(&q.mu)
	return q
}

// put reports whether s will arrive, and whether that is the first refusal.
func (q *typed) put(s string) (ok, first bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.shut {
		return false, false
	}
	if q.full || q.size+len(s) > maxTyped {
		first, q.full = !q.full, true
		if len(q.l) == 0 {
			q.full = false // one piece that is too large by itself
		}
		return false, first
	}
	q.l, q.size = append(q.l, s), q.size+len(s)
	q.more.Signal()
	return true, false
}

// take waits for the next piece; false when the terminal is closed.
func (q *typed) take() (string, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.l) == 0 && !q.shut {
		q.more.Wait()
	}
	if q.shut {
		return "", false
	}
	s := q.l[0]
	q.l[0] = ""
	q.l, q.size = q.l[1:], q.size-len(s)
	if len(q.l) == 0 {
		q.l, q.full = nil, false
	}
	return s, true
}

func (q *typed) close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.shut, q.l = true, nil
	q.more.Broadcast()
}

const computersName = "computers"

var addrRe = regexp.MustCompile(`^(?:([A-Za-z0-9_][A-Za-z0-9_.\\-]{0,63})@)?([A-Za-z0-9][A-Za-z0-9.-]{0,252}|\[[0-9A-Fa-f:]+\])(?::(\d{1,5}))?$`)

// sshArgs builds the command for an address. The pattern keeps options out of it.
func sshArgs(addr string) (argv []string, host string, err error) {
	m := addrRe.FindStringSubmatch(strings.TrimSpace(addr))
	if m == nil {
		return nil, "", errors.New("write the address as user@computer, for example someone@mac-mini.local")
	}
	host = strings.Trim(m[2], "[]")
	argv = []string{"/usr/bin/ssh", "-o", "ServerAliveInterval=30", "-o", "ConnectTimeout=15"}
	if m[3] != "" {
		argv = append(argv, "-p", m[3])
	}
	if m[1] != "" {
		argv = append(argv, "-l", m[1])
	}
	return append(argv, "--", host), host, nil
}

func (a *App) openComputers() {
	a.terms, a.reads, a.computers = map[int]*session{}, map[int]chan string{}, []computer{}
	if raw, err := a.Secrets.Get(computersName); err == nil && raw != "" {
		json.Unmarshal([]byte(raw), &a.computers)
	} else if err != nil {
		a.shut[computersName] = true
	}
}

func (a *App) saveComputers() { // call with mu held
	l := slices.Clone(a.computers)
	a.toUI("computers", map[string]any{"list": l})
	a.persist(computersName, func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		if len(a.computers) == 0 {
			return ""
		}
		b, _ := json.Marshal(a.computers)
		return string(b)
	})
}

// openTerm opens a terminal tab: on this Mac, or on a saved or given computer. With exact,
// where is an address, even if another computer is called that. Call with mu held.
func (a *App) openTerm(where string, exact bool) (*tab, error) {
	where = strings.TrimSpace(where)
	var argv []string
	t := &tab{Term: "this Mac", Title: "Terminal"}
	if where != "" {
		if i := slices.IndexFunc(a.computers, func(c computer) bool { return strings.EqualFold(c.Name, where) }); i >= 0 && !exact {
			where = a.computers[i].Addr // once: an address can be another one's name
		}
		var err error
		if argv, _, err = sshArgs(where); err != nil {
			return nil, err
		}
		t.Term, t.Title, t.Remote = where, where, true
		for _, c := range a.computers {
			if c.Addr == where {
				t.Title = c.Name
			}
		}
	}
	p, err := a.Host.Terminal(argv)
	if err != nil {
		return nil, err
	}
	win := a.window.id
	if !a.window.term {
		a.window.term = true
		a.Host.EvalIn(win, ui.Terminal())
		a.toWin(win, "termStyle", json.RawMessage(a.Host.TerminalStyle()))
	}
	a.nextTab++
	t.ID = a.nextTab
	s := &session{Terminal: p, argv: argv, win: win, in: newTyped(), gate: sync.NewCond(new(sync.Mutex)), last: time.Now()}
	a.terms[t.ID] = s
	a.insert(t, a.active)
	a.active, a.overlay = t.ID, false
	a.toUI("closePanels", nil)
	a.show()
	go a.pump(t.ID, s, p)
	go func() {
		for k, ok := s.in.take(); ok; k, ok = s.in.take() {
			a.sendKeys(t.ID, k)
		}
	}()
	if t.Remote {
		a.Ledger.Finish(a.Ledger.Begin(privacy.Entry{Host: where, Purpose: "Remote terminal", Body: "Encrypted login with ssh. What is typed there goes straight to that computer."}), "ok", 0, 0)
	}
	return t, nil
}

// pump carries output to the interface, pausing while that is behind.
func (a *App) pump(id int, s *session, p platform.Terminal) {
	b := make([]byte, 32<<10)
	for {
		n, err := p.Read(b)
		if n > 0 {
			s.gate.L.Lock()
			for s.sent > 512<<10 && !s.over {
				s.gate.Wait()
			}
			s.sent += n
			s.last = time.Now()
			s.gate.L.Unlock()
			a.toWin(s.win, "term", map[string]any{"tab": id, "data": base64.StdEncoding.EncodeToString(b[:n])})
		}
		if err != nil {
			break
		}
	}
	p.Close()
	s.gate.L.Lock()
	s.over = true
	s.gate.L.Unlock()
	a.toWin(s.win, "term", map[string]any{"tab": id, "end": true})
}

func (a *App) closeTerm(id int) {
	if s := a.terms[id]; s != nil {
		delete(a.terms, id)
		s.in.close()
		s.gate.L.Lock()
		s.over = true
		s.gate.Broadcast()
		s.gate.L.Unlock()
		s.Close()
		a.toWin(s.win, "term", map[string]any{"tab": id, "gone": true})
	}
}

// holdsTerm warns once before a tab with a running program is closed.
func (a *App) holdsTerm(id int) bool {
	s := a.terms[id]
	if s == nil || s.warn || s.argv != nil || !s.Busy() {
		return false
	}
	s.warn = true
	time.AfterFunc(5*time.Second, func() { a.mu.Lock(); s.warn = false; a.mu.Unlock() })
	a.toUI("notice", tip("need term", "A program is still running here").with("Close anyway", map[string]any{"cmd": "close", "tab": id}))
	return true
}

func (a *App) sendKeys(id int, keys string) error {
	a.mu.Lock()
	s := a.terms[id]
	a.mu.Unlock()
	if s == nil {
		return errors.New("that terminal is closed")
	}
	s.gate.L.Lock()
	over := s.over
	s.gate.L.Unlock()
	if !over {
		_, err := s.Write([]byte(keys))
		return err
	}
	if !strings.Contains(keys, "\r") {
		return errors.New("that terminal has ended; open a new one")
	}
	p, err := a.Host.Terminal(s.argv) // Return starts it again
	if err != nil {
		return err
	}
	n := &session{Terminal: p, argv: s.argv, win: s.win, in: s.in, gate: sync.NewCond(new(sync.Mutex)), last: time.Now()}
	a.mu.Lock()
	if a.terms[id] != s {
		a.mu.Unlock()
		p.Close()
		return nil
	}
	a.terms[id] = n
	if n.cols, n.rows = s.cols, s.rows; n.cols > 0 { // the interface only tells of changes
		n.Resize(n.cols, n.rows)
	}
	a.mu.Unlock()
	a.toWin(s.win, "term", map[string]any{"tab": id, "again": true})
	go a.pump(id, n, p)
	return nil
}

// termCommand handles what the interface says about terminals. It must not hold mu.
func (a *App) termCommand(cmd string, id, n int, text string, value json.RawMessage) bool {
	a.mu.Lock()
	s := a.terms[id]
	a.mu.Unlock()
	switch cmd {
	case "termIn":
		if s != nil {
			if _, first := s.in.put(text); first { // a program that does not read must not hold up the browser
				a.toWin(s.win, "notice", tip("need term", "This program is not reading what you type. The last part was left out, and so is what you type until it catches up"))
			}
		}
	case "termAck":
		if s != nil {
			s.gate.L.Lock()
			s.sent = max(0, s.sent-n)
			s.gate.Broadcast()
			s.gate.L.Unlock()
		}
	case "termSize":
		var v struct{ Cols, Rows int }
		if json.Unmarshal(value, &v) == nil && s != nil && v.Cols > 1 && v.Rows > 1 && v.Cols < 1000 && v.Rows < 1000 {
			a.mu.Lock()
			if s = a.terms[id]; s != nil {
				s.cols, s.rows = v.Cols, v.Rows
				s.Resize(v.Cols, v.Rows)
			}
			a.mu.Unlock()
		}
	case "termText":
		a.readMu.Lock()
		ch := a.reads[n]
		delete(a.reads, n)
		a.readMu.Unlock()
		if ch != nil {
			ch <- text
		}
	case "nearby":
		go func() {
			n := a.Ledger.Begin(privacy.Entry{Host: "your local network", Purpose: "Look for nearby computers", Body: map[bool]string{false: "Asks which computers offer remote login or screen sharing.", true: "Asks which computers offer remote login or screen sharing, and tries ports 22 and 5900 on each address of your own network."}[text == "every"]})
			l, err := a.Host.Nearby(context.Background(), text == "every")
			a.Ledger.Finish(n, "ok", 0, 0)
			msg := ""
			if err != nil {
				msg = err.Error()
			}
			a.toUI("nearby", map[string]any{"list": l, "error": msg})
		}()
	case "screen":
		go func() {
			_, host, err := sshArgs(text)
			if err == nil {
				err = a.Host.OpenScreen(host)
			}
			if err != nil {
				a.toUI("notice", tip("bad remote", "Screen sharing could not be opened: "+err.Error()))
			}
		}()
	case "term", "computerSave", "computerDelete":
		a.mu.Lock()
		defer a.mu.Unlock()
		switch cmd {
		case "term":
			if _, err := a.openTerm(text, string(value) == `"address"`); err != nil {
				a.toUI("notice", tip("bad term", "The terminal could not be opened: "+err.Error()))
			}
			return true
		case "computerSave":
			var c computer
			json.Unmarshal(value, &c)
			c.Addr, c.Name = strings.TrimSpace(c.Addr), strings.TrimSpace(c.Name)
			if _, _, err := sshArgs(c.Addr); err != nil {
				a.toUI("notice", tip("need remote", "Please "+err.Error()))
				return true
			}
			if c.Name == "" {
				c.Name = c.Addr
			}
			a.computers = append(slices.DeleteFunc(a.computers, func(x computer) bool { return x.Addr == c.Addr }), c)
		case "computerDelete":
			a.computers = slices.DeleteFunc(a.computers, func(x computer) bool { return x.Addr == text })
		}
		a.saveComputers()
	default:
		return false
	}
	return true
}

func (c control) OpenTerminal(computer string) (int, error) {
	c.a.mu.Lock()
	defer c.a.mu.Unlock()
	t, err := c.a.openTerm(computer, false)
	if err != nil {
		return 0, err
	}
	return t.ID, nil
}

func (c control) TermSend(id int, keys string) error { return c.a.sendKeys(id, keys) }

func (c control) TermState(id int) (bool, time.Duration) {
	c.a.mu.Lock()
	s := c.a.terms[id]
	c.a.mu.Unlock()
	if s == nil {
		return false, time.Hour
	}
	s.gate.L.Lock()
	defer s.gate.L.Unlock()
	return s.argv == nil && !s.over && s.Busy(), time.Since(s.last)
}

// TermText asks the emulator, which knows what is really on the screen.
func (c control) TermText(ctx context.Context, id int, what string) (string, error) {
	a := c.a
	a.mu.Lock()
	win := 0
	if s := a.terms[id]; s != nil {
		win = s.win
	}
	a.mu.Unlock()
	ch := make(chan string, 1)
	a.readMu.Lock()
	a.nextRead++
	n := a.nextRead
	a.reads[n] = ch
	a.readMu.Unlock()
	a.toWin(win, "termRead", map[string]any{"tab": id, "id": n, "what": what})
	select {
	case s := <-ch:
		return s, nil
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(5 * time.Second):
		return "", errors.New("the terminal did not answer")
	}
}
