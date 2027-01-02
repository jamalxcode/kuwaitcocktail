package browser

import (
	"strings"
	"testing"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
)

func TestAddressesCannotCarryOptions(t *testing.T) {
	for _, bad := range []string{"", "-oProxyCommand=x", "a@-oProxyCommand=x", "a b", "a@b;ls", "-l@b", "a@b -p 1", "a@b:x"} {
		if v, _, err := sshArgs(bad); err == nil {
			t.Errorf("%q accepted: %q", bad, v)
		}
	}
	v, host, err := sshArgs("someone@mac-mini.local:2222")
	if err != nil || host != "mac-mini.local" || !strings.HasSuffix(strings.Join(v, " "), "-p 2222 -l someone -- mac-mini.local") {
		t.Error(v, err)
	}
}

// Pages the AI looks up are never shown, listed or kept, and share no sign-ins.
func TestLookupsStayOutOfSight(t *testing.T) {
	a, h := bookApp(t, box{})
	load(a, "https://news.com/")
	c := control{a}
	id := c.Open("https://news.com/", true)
	a.mu.Lock()
	t1, t2 := a.tabs[0], a.get(id)
	if len(a.tabs) != 1 || a.active != t1.ID || t1.container == t2.container {
		t.Error("the lookup touched the user's tabs", len(a.tabs), a.active)
	}
	a.mu.Unlock()
	var hidden agent.Tab
	for _, x := range c.Tabs() {
		if x.ID == id {
			hidden = x
		}
	}
	if !hidden.Hidden || !hidden.Public {
		t.Error(hidden)
	}
	until(t, "window menu", func() bool { boxMu.Lock(); defer boxMu.Unlock(); return len(h.menu) == 1 })
	c.Close(id)
	if len(c.Tabs()) != 1 || len(a.closed) != 0 {
		t.Error("closing a lookup left something behind")
	}
	id = c.Open("https://other.com/", true)
	c.Activate(id)
	if len(a.tabs) != 2 || a.active != id || len(a.behind) != 0 {
		t.Error("a lookup can be brought out")
	}
}
