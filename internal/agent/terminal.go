package agent

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Terminals are shared like sites: one consent per computer.
func termTag(t Tab) string { return "the terminal on " + t.Term }

// Commands that only look, without anything a shell would act on. Everything else
// is shown to the user first, whatever the approval setting.
var looking = regexp.MustCompile(`^(ls( -[A-Za-z0-9]+)*( [A-Za-z0-9_./~-]+)*|pwd|whoami|id|date|uptime|hostname|sw_vers|uname( -[a-z]+)?|df( -h)?|ps( aux| -ef)?|which [A-Za-z0-9_.-]+|git status|git branch|ver)$`)

func (a *Agent) terminalTool(ctx context.Context, t Tab, name string, args map[string]any) (output, error) {
	b, tag := a.Browser, termTag(t)
	if err := a.consent(ctx, tag, "Share this terminal with the AI?",
		"What "+tag+" shows, including earlier output, will be sent through OpenRouter to "+vendor(a.model())+". Passwords you type are not shown, so they are not sent. Every command that could change something is still shown to you first."); err != nil {
		return output{}, err
	}
	result := func(text string) output {
		if strings.TrimSpace(text) == "" {
			text = "(no output)"
		}
		if r := []rune(text); len(r) > pageChunk { // the end matters most
			text = "… earlier output left out\n" + string(r[len(r)-pageChunk:])
		}
		return output{text: fence(tag, text), sites: []string{tag}, bulk: "page"}
	}
	switch name {
	case "read_page", "read_terminal":
		s, err := b.TermText(ctx, t.ID, "all")
		return result(s), err

	case "run_command":
		cmd := strings.Trim(str(args, "command"), "\n")
		if cmd == "" || strings.ContainsFunc(cmd, func(r rune) bool {
			return r < ' ' && r != '\n' || r == 127 || r >= 0x80 && r < 0xa0 || r >= 0x200b && r <= 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
		}) {
			return output{}, errors.New("the command is empty or holds control characters")
		}
		if busy, _ := b.TermState(t.ID); busy {
			return output{}, errors.New("a program is running there; use read_terminal, or terminal_keys to answer or stop it")
		}
		v := free
		if !looking.MatchString(cmd) {
			v = verdict{why: clip(str(args, "why"), 300), always: true}
			if v.why == "" {
				v.why = "This can change things on " + t.Term + "."
			}
			if len(cmd) > 4000 {
				return output{}, errors.New("that is too long for the user to check; split it up")
			}
		}
		if err := a.approve(ctx, "Run on "+t.Term+":\n"+cmd, v, ""); err != nil {
			return output{}, err
		}
		if busy, _ := b.TermState(t.ID); busy {
			return output{}, errors.New("a program was started there meanwhile")
		}
		prompt, err := b.TermText(ctx, t.ID, "mark")
		if err != nil {
			return output{}, err
		}
		if err := b.TermSend(t.ID, "\x15"+strings.ReplaceAll(cmd, "\n", "\r")+"\r"); err != nil { // ^U clears a half-typed line
			return output{}, err
		}
		done, err := a.termDone(ctx, t, strings.TrimSpace(prompt), time.Duration(min(max(num(args, "seconds", 30), 1), 300))*time.Second)
		if err != nil {
			return output{}, err
		}
		s, err := b.TermText(ctx, t.ID, "since")
		out := result(s)
		if !done {
			out.text += "\nIt is still running or waits for input. Use read_terminal later, or terminal_keys. If it wants a password, ask the user to type it in the terminal."
		}
		return out, err

	case "terminal_keys":
		text, key := str(args, "text"), strings.ToLower(str(args, "key"))
		code, ok := termKeys[key]
		if key != "" && !ok {
			return output{}, errors.New("unknown key")
		}
		if text == "" && key == "" || strings.ContainsFunc(text, func(r rune) bool { return r < ' ' || r == 127 }) {
			return output{}, errors.New("give plain text, a key, or both")
		}
		v := verdict{why: "this answers or controls the program running there", always: true}
		if text == "" && (strings.HasPrefix(key, "page") || key == "up" || key == "down") {
			v = free
		}
		what := "Type “" + text + "”"
		if text == "" {
			what = "Press " + key
		} else if key != "" {
			what += " and press " + key
		}
		if err := a.approve(ctx, what+" on "+t.Term, v, ""); err != nil {
			return output{}, err
		}
		if err := b.TermSend(t.ID, text+code); err != nil {
			return output{}, err
		}
		if _, err := a.termDone(ctx, t, "", 2*time.Second); err != nil {
			return output{}, err
		}
		s, err := b.TermText(ctx, t.ID, "all")
		return result(s), err
	}
	return output{}, errors.New("this tab is a terminal; use run_command, read_terminal or terminal_keys, or switch to another tab")
}

var termKeys = map[string]string{"enter": "\r", "ctrl_c": "\x03", "ctrl_d": "\x04", "escape": "\x1b", "tab": "\t", "space": " ", "backspace": "\x7f",
	"up": "\x1b[A", "down": "\x1b[B", "right": "\x1b[C", "left": "\x1b[D", "page_up": "\x1b[5~", "page_down": "\x1b[6~"}

// termDone waits until a command has finished: the shell is in front again, or on
// another computer, the prompt is back.
func (a *Agent) termDone(ctx context.Context, t Tab, prompt string, limit time.Duration) (bool, error) {
	for end, start := time.Now().Add(limit), time.Now(); time.Now().Before(end); {
		select {
		case <-time.After(100 * time.Millisecond):
		case <-ctx.Done():
			return false, ctx.Err()
		}
		busy, quiet := a.Browser.TermState(t.ID)
		if busy || quiet < 350*time.Millisecond || time.Since(start) < 500*time.Millisecond {
			continue
		}
		if !t.Remote {
			return true, nil
		}
		if s, err := a.Browser.TermText(ctx, t.ID, "last"); err == nil && prompt != "" && (strings.TrimSpace(s) == prompt || quiet > 2*time.Second && strings.HasSuffix(strings.TrimSpace(s), prompt[len(prompt)-1:])) {
			return true, nil
		}
	}
	return false, nil
}

func (a *Agent) openTerminal(ctx context.Context, computer string) (output, error) {
	computer = strings.TrimSpace(computer)
	if computer != "" {
		if err := a.approve(ctx, "Connect to "+computer, verdict{why: "this opens a remote login to another computer", always: true, nav: true}, ""); err != nil {
			return output{}, err
		}
	}
	id, err := a.Browser.OpenTerminal(computer)
	if err != nil {
		return output{}, err
	}
	a.setTab(id)
	t, err := a.cur()
	if err != nil {
		return output{}, err
	}
	if _, err := a.termDone(ctx, t, "", 3*time.Second); err != nil {
		return output{}, err
	}
	out, err := a.terminalTool(ctx, t, "read_terminal", nil)
	return a.after(fmt.Sprintf("Opened tab %d, %s. ", id, termTag(t)), out, err)
}
