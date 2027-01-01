package platform

import (
	"context"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTerminal(t *testing.T) {
	p, err := openTerminal([]string{"/bin/sh", "-i"})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var out strings.Builder
	ended := make(chan bool)
	go func() {
		b := make([]byte, 4096)
		for {
			n, err := p.Read(b)
			mu.Lock()
			out.Write(b[:max(n, 0)])
			mu.Unlock()
			if err != nil {
				close(ended)
				return
			}
		}
	}()
	until := func(what string, ok func() bool) {
		t.Helper()
		for range 200 {
			if ok() {
				return
			}
			time.Sleep(25 * time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		t.Fatal("never: ", what, out.String())
	}
	has := func(s string) func() bool {
		return func() bool { mu.Lock(); defer mu.Unlock(); return strings.Contains(out.String(), s) }
	}
	p.Resize(91, 33)
	p.Write([]byte("stty size; echo $((40+2))x; tty -s && echo yes-tty\n"))
	until("size", has("33 91"))
	until("arithmetic", has("42x"))
	until("a real terminal", has("yes-tty\r"))
	until("idle", func() bool { return !p.Busy() })
	p.Write([]byte("sleep 50\n"))
	until("busy", p.Busy)
	p.Write([]byte{3})
	until("control-C", func() bool { return !p.Busy() })
	p.Write([]byte("sleep 50\n"))
	until("busy", p.Busy)
	p.Close()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("closing did not end the programs")
	}
}

func TestNearby(t *testing.T) {
	const ssh = "; comment\n_ssh._tcp                                       PTR     Living\\032Room._ssh._tcp\nLiving\\032Room._ssh._tcp                         SRV     0 0 22 living-room.local. ; Replace with unicast FQDN of target host\nMe._ssh._tcp   SRV 0 0 22 me.local. ;\nBad._ssh._tcp SRV 0 0 22 -oProxyCommand=x. ;\n"
	const rfb = "Living\\032Room._rfb._tcp SRV 0 0 5900 living-room.local. ;\n"
	l := nearby(ssh, rfb, "Me.local")
	if len(l) != 1 || l[0] != (Computer{"Living Room", "living-room.local", true, true}) {
		t.Fatalf("%+v", l)
	}
}

func TestProbe(t *testing.T) {
	for in, want := range map[string]int{"192.168.1.7/24": 253, "10.1.2.3/8": 253, "192.168.1.9/30": 3, "8.8.8.8/24": 0, "fe80::1/64": 0} {
		l := around(netip.MustParsePrefix(in))
		if len(l) != want || slices.Contains(l, netip.MustParsePrefix(in).Addr()) {
			t.Error(in, len(l))
		}
	}
	if l := probe(context.Background(), []netip.Addr{netip.MustParseAddr("127.0.0.77")}); len(l) != 0 {
		t.Error(l)
	}
}
