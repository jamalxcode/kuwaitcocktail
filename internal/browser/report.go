package browser

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

// A problem report says what went wrong without saying where the user was. It is put
// together when asked for, shown in full, and sent by nobody but the user.

type mishap struct {
	at         time.Time
	what, text string
	times      int
}

// mishaps are the latest errors, in memory only.
type mishaps struct {
	mu sync.Mutex
	l  []mishap
}

const maxMishaps = 40

func (m *mishaps) add(what, text string) {
	text = clip(scrub(text), 300)
	m.mu.Lock()
	defer m.mu.Unlock()
	if n := len(m.l); n > 0 && m.l[n-1].what == what && m.l[n-1].text == text {
		m.l[n-1].times++
		m.l[n-1].at = time.Now()
		return
	}
	if m.l = append(m.l, mishap{time.Now(), what, text, 1}); len(m.l) > maxMishaps {
		m.l = slices.Delete(m.l, 0, 1)
	}
}

func (m *mishaps) clear() { m.mu.Lock(); m.l = nil; m.mu.Unlock() }

var scrubs = []struct {
	re *regexp.Regexp
	to string
}{
	{regexp.MustCompile(`(?i)\b[a-z][a-z0-9+.-]*://[^\s"'<>)]+`), "(address)"},
	{regexp.MustCompile(`(?i)[\w.%+-]+@[\w.-]+`), "(email)"},
	{regexp.MustCompile(`(/Users|/home|/private|/var|/Volumes|~)/[^\n"'<>):]*`), "(file)"},
	{regexp.MustCompile(`“[^”]*”|"[^"]*"`), "(words)"}, // names and titles are quoted
	{regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b`), "(computer)"},
	{regexp.MustCompile(`[A-Za-z0-9_-]{32,}`), "(key)"},
	{regexp.MustCompile(`\+?\d[\d ()-]{6,}\d`), "(number)"},
}

var domain = regexp.MustCompile(`(?i)\b[\p{L}\d-]+(\.[\p{L}\d-]+)*\.[\p{L}][\p{L}-]{1,}\b`)

// scrub takes out everything that could tell where the user was or who they are.
func scrub(s string) string {
	for _, x := range scrubs {
		s = x.re.ReplaceAllString(s, x.to)
	}
	return domain.ReplaceAllStringFunc(s, func(h string) string {
		if slices.Contains([]string{"openrouter.ai", "github.com", "raw.githubusercontent.com"}, strings.ToLower(h)) {
			return h
		}
		return "(site)"
	})
}

func (a *App) report() string {
	var b strings.Builder
	sys, _ := exec.Command("/usr/bin/sw_vers", "-productVersion").Output()
	fmt.Fprintf(&b, "Kuwait Cocktail %s\n%s %s, %s\n", Version, map[bool]string{true: "macOS", false: runtime.GOOS}[runtime.GOOS == "darwin"], strings.TrimSpace(string(sys)), runtime.GOARCH)
	a.mu.Lock()
	fmt.Fprintf(&b, "%d tabs in %d windows\n", len(a.tabs), len(a.wins))
	a.mu.Unlock()

	// Only what was changed, and only switches and numbers: lists could name sites.
	now, was := map[string]any{}, map[string]any{}
	n, _ := json.Marshal(a.Store.Get())
	d, _ := json.Marshal(settings.Defaults())
	json.Unmarshal(n, &now)
	json.Unmarshal(d, &was)
	b.WriteString("\nSettings that were changed\n")
	some := false
	var keys []string
	for k := range now {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if slices.Contains([]string{"lastCheck", "latest", "toured", "sidebarWidth", "localURL", "city"}, k) {
			continue
		}
		switch v := now[k].(type) {
		case bool, float64, string:
			if v != was[k] {
				some = true
				fmt.Fprintf(&b, "- %s: %s\n", k, scrub(fmt.Sprint(v)))
			}
		}
	}
	if !some {
		b.WriteString("- none\n")
	}

	type line struct {
		at time.Time
		s  string
	}
	var l []line
	a.mishaps.mu.Lock()
	for _, m := range a.mishaps.l {
		s := m.what + ": " + m.text
		if m.times > 1 {
			s += fmt.Sprintf(" (%d times)", m.times)
		}
		l = append(l, line{m.at, s})
	}
	a.mishaps.mu.Unlock()
	for _, e := range a.Ledger.List() {
		if e.Answered && e.Status != "ok" {
			l = append(l, line{e.Time, strings.TrimSpace("Request, "+scrub(e.Purpose+" "+e.Model)) + ": " + clip(scrub(e.Status), 300)})
		}
	}
	slices.SortStableFunc(l, func(x, y line) int { return x.at.Compare(y.at) })
	b.WriteString("\nErrors since the browser was opened\n")
	for _, x := range l[max(0, len(l)-maxMishaps):] {
		fmt.Fprintf(&b, "- %s %s\n", x.at.Format("15:04"), x.s)
	}
	if len(l) == 0 {
		b.WriteString("- none\n")
	}
	return b.String()
}

// noteTrouble keeps what a report may need from the events of pages.
func (a *App) noteTrouble(e platform.Event) {
	switch e.Kind {
	case platform.EvCrash:
		a.mishaps.add("Page", "stopped working")
	case platform.EvFail:
		var f struct{ Error string }
		json.Unmarshal([]byte(e.Data), &f)
		a.mishaps.add("Page did not load", f.Error)
	}
}

// helpCommand handles reports, tests of the AIs and the earlier version. It must not hold mu.
func (a *App) helpCommand(win int, cmd string, text string, value json.RawMessage) bool {
	switch cmd {
	case "uiError":
		a.mishaps.add("Interface", text)
	case "report":
		go func() { a.toWin(win, "report", a.report()) }()
	case "kept":
		go func() {
			if v := a.Host.Kept(a.keepsOld()); v != Version {
				a.toWin(win, "kept", v)
			}
		}()
	case "goBack":
		go a.goBack()
	case "trials":
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			l, most := a.Client.Trials(ctx, a.Store.Get())
			a.toWin(win, "trials", map[string]any{"models": l, "most": most})
		}()
	case "trial":
		var v struct {
			Limit  float64  `json:"limit"`
			Models []string `json:"models"`
		}
		if json.Unmarshal(value, &v) != nil || v.Limit <= 0 {
			return true
		}
		ctx, cancel := context.WithCancel(context.Background())
		a.mu.Lock()
		if a.trying != nil {
			a.mu.Unlock()
			cancel()
			return true
		}
		a.trying = cancel
		a.mu.Unlock()
		go func() {
			spent := a.Client.Test(ctx, a.Store.Get(), v.Models, v.Limit, func(t agent.Trial) { a.toUI("trial", t) })
			cancel()
			a.mu.Lock()
			a.trying = nil
			a.mu.Unlock()
			a.toUI("trialEnd", spent)
			a.balance()
		}()
	case "trialStop":
		a.mu.Lock()
		if a.trying != nil {
			a.trying()
		}
		a.mu.Unlock()
	case "retry":
		a.Agent.Retry()
	default:
		return false
	}
	return true
}
