//go:build darwin

package platform

/*
#include <stdlib.h>
#include <fcntl.h>
#include <unistd.h>
#include <sys/ioctl.h>

static int kcPty(char *name, int n) {
  int m = posix_openpt(O_RDWR | O_NOCTTY);
  if (m < 0) return -1;
  fcntl(m, F_SETFD, FD_CLOEXEC);
  if (grantpt(m) || unlockpt(m) || ptsname_r(m, name, n)) { close(m); return -1; }
  return m;
}
char *kcTermStyle(void);
static void kcPtySize(int fd, int cols, int rows) {
  struct winsize w = {.ws_row = rows, .ws_col = cols};
  ioctl(fd, TIOCSWINSZ, &w);
}
*/
import "C"

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

type pty struct {
	m    *os.File
	pid  int
	once sync.Once
}

func (cocoa) Terminal(argv []string) (Terminal, error) { return openTerminal(argv) }

func (cocoa) TerminalStyle() string {
	s := C.kcTermStyle()
	defer C.free(unsafe.Pointer(s))
	return C.GoString(s)
}

func openTerminal(argv []string) (Terminal, error) {
	var name [128]C.char
	fd := C.kcPty(&name[0], 128)
	if fd < 0 {
		return nil, errors.New("macOS did not provide a terminal")
	}
	m := os.NewFile(uintptr(fd), "terminal")
	s, err := os.OpenFile(C.GoString(&name[0]), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		m.Close()
		return nil, err
	}
	defer s.Close()
	home, _ := os.UserHomeDir()
	c := &exec.Cmd{Dir: home, Stdin: s, Stdout: s, Stderr: s, SysProcAttr: &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}}
	if len(argv) == 0 {
		c.Path = os.Getenv("SHELL")
		if !filepath.IsAbs(c.Path) {
			c.Path = "/bin/zsh"
		}
		c.Args = []string{"-" + filepath.Base(c.Path)} // a login shell, as in Terminal
	} else {
		c.Path, c.Args = argv[0], argv
	}
	c.Env = append(slices.DeleteFunc(os.Environ(), func(e string) bool { return strings.HasPrefix(e, "TERM") }),
		"TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=KuwaitCocktail")
	if os.Getenv("LANG") == "" && os.Getenv("LC_ALL") == "" { // apps opened from Finder have none
		c.Env = append(c.Env, "LANG=en_US.UTF-8")
	}
	C.kcPtySize(fd, 100, 30)
	if err := c.Start(); err != nil {
		m.Close()
		return nil, err
	}
	go c.Wait()
	return &pty{m: m, pid: c.Process.Pid}, nil
}

func (p *pty) Read(b []byte) (int, error)  { return p.m.Read(b) }
func (p *pty) Write(b []byte) (int, error) { return p.m.Write(b) }
func (p *pty) Resize(cols, rows int) {
	if c, err := p.m.SyscallConn(); err == nil {
		c.Control(func(fd uintptr) { C.kcPtySize(C.int(fd), C.int(cols), C.int(rows)) })
	}
}
func (p *pty) front() (g int) {
	if c, err := p.m.SyscallConn(); err == nil {
		c.Control(func(fd uintptr) { g = int(C.tcgetpgrp(C.int(fd))) })
	}
	return
}
func (p *pty) Busy() bool { g := p.front(); return g > 0 && g != p.pid }
func (p *pty) Close() error {
	p.once.Do(func() {
		if g := p.front(); g > 1 {
			syscall.Kill(-g, syscall.SIGHUP)
		}
		syscall.Kill(-p.pid, syscall.SIGHUP)
		go func() { // the read ends once the programs have gone
			time.Sleep(300 * time.Millisecond)
			p.m.Close()
		}()
	})
	return nil
}

func (cocoa) Nearby(ctx context.Context, every bool) ([]Computer, error) {
	var found []Computer
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	var out [2][]byte
	for i, s := range []string{"_ssh._tcp", "_rfb._tcp"} {
		wg.Go(func() { out[i], _ = exec.CommandContext(ctx, "/usr/bin/dns-sd", "-Z", s, "local.").Output() })
	}
	if every {
		wg.Go(func() { found = probe(ctx, neighbours()) })
	}
	wg.Wait()
	self, _ := os.Hostname()
	l := nearby(string(out[0]), string(out[1]), self)
	if len(found) == 0 {
		return l, nil
	}
	known := map[string]bool{}
	ctx, done := context.WithTimeout(context.Background(), 2*time.Second)
	defer done()
	for _, c := range l {
		a, _ := net.DefaultResolver.LookupHost(ctx, c.Host)
		for _, ip := range a {
			known[ip] = true
		}
	}
	for _, c := range found {
		if !known[c.Host] {
			l = append(l, c)
		}
	}
	return l, nil
}

// neighbours lists the addresses around this Mac on its own private networks, at most
// 254 for each. VPNs and public networks are left alone.
func neighbours() (out []netip.Addr) {
	l, _ := net.Interfaces()
	for _, i := range l {
		if i.Flags&net.FlagUp == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if p, err := netip.ParsePrefix(a.String()); err == nil {
				out = append(out, around(p)...)
			}
		}
	}
	return
}

func around(p netip.Prefix) (out []netip.Addr) {
	me := p.Addr()
	if !me.Is4() || !me.IsPrivate() && !me.IsLinkLocalUnicast() {
		return
	}
	p = netip.PrefixFrom(me, max(p.Bits(), 24)).Masked()
	for a := p.Addr(); p.Contains(a); a = a.Next() {
		if b := a.As4()[3]; a != me && b != 0 && b != 255 {
			out = append(out, a)
		}
	}
	return
}

// probe finds which addresses accept remote login or screen sharing. It only opens
// the connection and closes it again.
func probe(ctx context.Context, l []netip.Addr) []Computer {
	found := make([]Computer, len(l))
	turn := make(chan bool, 64)
	var wg sync.WaitGroup
	for i, a := range l {
		wg.Go(func() {
			turn <- true
			defer func() { <-turn }()
			var c Computer
			open := func(port uint16) bool {
				d := net.Dialer{Timeout: 350 * time.Millisecond}
				s, err := d.DialContext(ctx, "tcp", netip.AddrPortFrom(a, port).String())
				if err == nil {
					s.Close()
				}
				return err == nil
			}
			if c.Login, c.Screen = open(22), open(5900); !c.Login && !c.Screen {
				return
			}
			c.Host, c.Name = a.String(), a.String()
			ctx, done := context.WithTimeout(ctx, time.Second)
			defer done()
			if n, _ := net.DefaultResolver.LookupAddr(ctx, c.Host); len(n) > 0 && plain.MatchString(n[0]) {
				c.Name = strings.TrimSuffix(strings.TrimSuffix(n[0], "."), ".local")
			}
			found[i] = c
		})
	}
	wg.Wait()
	return slices.DeleteFunc(found, func(c Computer) bool { return c.Host == "" })
}

var plain = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,200}$`)

var srv = regexp.MustCompile(`(?m)^(\S+)\._(?:ssh|rfb)\._tcp\S*\s+SRV\s+\d+\s+\d+\s+\d+\s+([A-Za-z0-9._-]+)`)

// nearby reads dns-sd's zone listing. Names come from other computers, so only
// plain host names are accepted.
func nearby(ssh, rfb, self string) []Computer {
	out := []Computer{}
	for i, text := range []string{ssh, rfb} {
		for _, m := range srv.FindAllStringSubmatch(text, -1) {
			host := strings.TrimSuffix(m[2], ".")
			if strings.EqualFold(strings.TrimSuffix(host, ".local"), strings.TrimSuffix(self, ".local")) || strings.HasPrefix(host, "-") {
				continue
			}
			at := slices.IndexFunc(out, func(c Computer) bool { return c.Host == host })
			if at < 0 {
				at = len(out)
				out = append(out, Computer{Name: unescape(m[1]), Host: host})
			}
			out[at].Login = out[at].Login || i == 0
			out[at].Screen = out[at].Screen || i == 1
		}
	}
	return out
}

// unescape turns DNS escapes such as \032 back into characters.
func unescape(s string) string {
	var b []byte
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b = append(b, s[i])
		} else if i+3 < len(s) && s[i+1] >= '0' && s[i+1] <= '2' {
			b = append(b, (s[i+1]-'0')*100+(s[i+2]-'0')*10+s[i+3]-'0')
			i += 3
		} else {
			i++
			b = append(b, s[i])
		}
	}
	return string(b)
}

func (cocoa) OpenScreen(host string) error { return exec.Command("/usr/bin/open", "vnc://"+host).Run() }
