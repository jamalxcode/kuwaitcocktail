//go:build darwin

package platform

/*
#cgo CFLAGS: -fobjc-arc -mmacosx-version-min=14.5 -Wno-unguarded-availability-new
#cgo LDFLAGS: -mmacosx-version-min=14.5 -framework Cocoa -framework WebKit -framework QuartzCore -framework AVFoundation -framework CoreMedia -framework CoreVideo -framework ScreenCaptureKit -framework PDFKit -framework EventKit -framework Vision
#include <stdlib.h>
#include "cocoa.h"
*/
import "C"

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/jamalxcode/kuwaitcocktail/internal/media"
	"github.com/jamalxcode/kuwaitcocktail/internal/page"
)

func init() { runtime.LockOSThread() } // AppKit must own the main thread

type reply struct {
	val string
	err error
}

var (
	mu      sync.Mutex
	nextTok int
	waiting = map[int]chan reply{}

	evMu    sync.Mutex
	evCond  = sync.NewCond(&evMu)
	evQueue []Event
)

type cocoa struct{}

// New returns the macOS host (WebKit).
func New() (Host, error) { return cocoa{}, nil }

//export kcEvent
func kcEvent(kind *C.char, tab C.int, data *C.char) {
	e := Event{C.GoString(kind), int(tab), C.GoString(data)}
	evMu.Lock()
	evQueue = append(evQueue, e)
	evMu.Unlock()
	evCond.Signal()
}

//export kcReply
func kcReply(token C.int, val *C.char, errText *C.char) {
	mu.Lock()
	ch := waiting[int(token)]
	delete(waiting, int(token))
	mu.Unlock()
	if ch == nil {
		return // caller gave up
	}
	r := reply{val: C.GoString(val)}
	if errText != nil {
		r.err = errors.New(C.GoString(errText))
	}
	ch <- r
}

func await(ctx context.Context, start func(token C.int)) (string, error) {
	ch := make(chan reply, 1)
	mu.Lock()
	nextTok++
	tok := nextTok
	waiting[tok] = ch
	mu.Unlock()
	start(C.int(tok))
	select {
	case r := <-ch:
		return r.val, r.err
	case <-ctx.Done():
		mu.Lock()
		delete(waiting, tok)
		mu.Unlock()
		return "", ctx.Err()
	}
}

func with(s string, f func(*C.char)) {
	c := C.CString(s)
	defer C.free(unsafe.Pointer(c))
	f(c)
}

func (cocoa) Run(ui, rules string, on func(Event)) {
	go func() {
		for {
			evMu.Lock()
			for len(evQueue) == 0 {
				evCond.Wait()
			}
			e := evQueue[0]
			evQueue = evQueue[1:]
			evMu.Unlock()
			on(e)
		}
	}()
	with(ui, func(u *C.char) {
		with(page.JS, func(p *C.char) {
			with(rules, func(r *C.char) {
				with(fmt.Sprintf("%x", sha256.Sum256([]byte(rules)))[:16], func(id *C.char) { C.kcRun(u, p, r, id) })
			})
		})
	})
}

func (cocoa) SetTabs(titles []string, active int) {
	b, _ := json.Marshal(titles)
	with(string(b), func(c *C.char) { C.kcTabsMenu(c, C.int(active)) })
}

// TabsMenu reads back what the Window menu lists.
func (cocoa) TabsMenu(ctx context.Context) (string, error) {
	return await(ctx, func(t C.int) { C.kcTabsMenuText(t) })
}
func (cocoa) Quit()  { C.kcQuit() }
func (cocoa) Leave() { C.kcLeave() }
func (cocoa) Save(name string, data []byte) {
	p := C.CBytes(data)
	defer C.free(p)
	with(name, func(c *C.char) { C.kcSave(c, p, C.long(len(data))) })
}
func (cocoa) EvalUI(js string)            { with(js, func(c *C.char) { C.kcEvalUI(0, c) }) }
func (cocoa) EvalIn(win int, js string)   { with(js, func(c *C.char) { C.kcEvalUI(C.int(win), c) }) }
func (cocoa) OpenWindow(win int)          { C.kcOpenWindow(C.int(win)) }
func (cocoa) CloseWindow(win int)         { C.kcCloseWindow(C.int(win)) }
func (cocoa) Download(id int, cmd string) { with(cmd, func(c *C.char) { C.kcLoad(C.int(id), c) }) }
func (cocoa) Record(ctx context.Context) error {
	_, err := await(ctx, func(t C.int) { C.kcRecord(t) })
	return err
}
func (cocoa) StopRecord(ctx context.Context) ([]byte, error) {
	s, err := await(ctx, func(t C.int) { C.kcRecordStop(t) })
	if err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(s)
}
func (cocoa) SavePath(ctx context.Context, name, msg string) (string, error) {
	return await(ctx, func(t C.int) { with(name, func(n *C.char) { with(msg, func(m *C.char) { C.kcSavePath(n, m, t) }) }) })
}
func (cocoa) Busy(n int) { C.kcBusy(C.int(n)) }

// SaveInto answers the panel of downloads, for tests.
func (cocoa) SaveInto(dir string)      { with(dir, func(d *C.char) { C.kcSaveInto(d) }) }
func (cocoa) Reveal(path string)       { with(path, func(p *C.char) { C.kcReveal(p) }) }
func (cocoa) Mark(path string)         { with(path, func(p *C.char) { C.kcMark(p) }) }
func (cocoa) Answer(q int, s string)   { with(s, func(c *C.char) { C.kcAnswer(C.int(q), c) }) }
func (cocoa) Capture(tab int, on bool) { C.kcCapture(C.int(tab), C.bool(on)) }
func (cocoa) Film(ctx context.Context, tab int, crop, sound bool, path string) error {
	_, err := await(ctx, func(t C.int) {
		with(path, func(p *C.char) { C.kcFilm(C.int(tab), C.bool(crop), C.bool(sound), p, t) })
	})
	return err
}
func (cocoa) StopFilm(ctx context.Context) (bool, error) {
	s, err := await(ctx, func(t C.int) { C.kcFilmStop(t) })
	return s != "silent", err
}
func (cocoa) Rules(ctx context.Context, name, id, rules string) error {
	_, err := await(ctx, func(t C.int) {
		with(name, func(n *C.char) { with(id, func(i *C.char) { with(rules, func(r *C.char) { C.kcRules(n, i, r, t) }) }) })
	})
	return err
}
func (cocoa) Convert(ctx context.Context, pieces []media.Piece, out string, sound bool) error {
	b, _ := json.Marshal(pieces)
	_, err := await(ctx, func(t C.int) {
		with(string(b), func(p *C.char) { with(out, func(o *C.char) { C.kcConvert(p, o, C.bool(sound), t) }) })
	})
	return err
}
func (cocoa) SetInsets(win int, i Insets) {
	C.kcInsets(C.int(win), C.double(i.Top), C.double(i.Right), C.double(i.Bottom), C.double(i.Left))
}
func (cocoa) SetPopover(win int, r Rect) {
	C.kcPopover(C.int(win), C.double(r.X), C.double(r.Y), C.double(r.W), C.double(r.H), C.bool(r.Light),
		C.int(slices.Index([]string{"up", "down", "left", "right"}, r.Side)), C.double(r.Tail))
}
func (cocoa) SetNote(win int, r Rect) {
	C.kcNote(C.int(win), C.double(r.X), C.double(r.Y), C.double(r.W), C.double(r.H))
}

// Languages are the ones the user reads, by the system settings.
func Languages() []string {
	s := C.kcLanguages()
	defer C.free(unsafe.Pointer(s))
	return strings.Fields(C.GoString(s))
}

// Prefer has websites asked for in a language, from the next start of a page process. Call
// it before New; "" goes by the Mac.
func Prefer(lang string) { with(lang, func(l *C.char) { C.kcPrefer(l) }) }

func (cocoa) Confirm(title, text, yes, no string) (ok bool) {
	with(title, func(a *C.char) {
		with(text, func(b *C.char) {
			with(yes, func(c *C.char) { with(no, func(d *C.char) { ok = bool(C.kcConfirm(a, b, c, d)) }) })
		})
	})
	return
}
func (cocoa) FillPassword(ctx context.Context, tab int) (string, error) {
	return await(ctx, func(t C.int) { C.kcFill(C.int(tab), t) })
}
func (cocoa) Events(ctx context.Context, ask bool) (out []Appointment, err error) {
	s, err := await(ctx, func(t C.int) { C.kcEvents(C.bool(ask), t) })
	if err != nil {
		return nil, err
	}
	var l []struct {
		Title, Where string
		Start, End   float64
		Day          bool
	}
	err = json.Unmarshal([]byte(s), &l)
	for _, e := range l {
		out = append(out, Appointment{e.Title, e.Where, time.Unix(int64(e.Start), 0), time.Unix(int64(e.End), 0), e.Day})
	}
	return out, err
}
func (cocoa) OpenTab(t, c int, block, fraud bool) {
	C.kcOpenTab(C.int(t), C.int(c), C.bool(block), C.bool(fraud))
}
func (cocoa) CloseTab(t int) { C.kcCloseTab(C.int(t)) }
func (cocoa) Sleep(ctx context.Context, tab int) (bool, error) {
	s, err := await(ctx, func(t C.int) { C.kcSleep(C.int(tab), t) })
	return s == "asleep", err
}
func (cocoa) Wake(t int, url string) { with(url, func(c *C.char) { C.kcWake(C.int(t), c) }) }
func (cocoa) Seed(t int, js string)  { with(js, func(c *C.char) { C.kcSeed(C.int(t), c) }) }
func (cocoa) Text(ctx context.Context, name string, data []byte) (string, int, error) {
	p := C.CBytes(data)
	defer C.free(p)
	s, err := await(ctx, func(t C.int) { with(name, func(c *C.char) { C.kcText(c, p, C.long(len(data)), t) }) })
	if err != nil {
		return "", 0, err
	}
	var r struct {
		Text  string
		Pages int
	}
	err = json.Unmarshal([]byte(s), &r)
	return r.Text, r.Pages, err
}
func (cocoa) Tile(v []View) {
	n := flat(v)
	C.kcTile(&n[0], C.int(len(v)))
}
func (cocoa) Show(win int, v []View, front int) {
	n := flat(v)
	C.kcShow(C.int(win), &n[0], C.int(len(v)), C.int(front), Gap)
}
func flat(v []View) []C.double {
	n := make([]C.double, 0, len(v)*8+1)
	is := map[bool]C.double{true: 1}
	for _, p := range v {
		n = append(n, C.double(p.Tab), C.double(p.X), C.double(p.Y), C.double(p.W), C.double(p.H), C.double(p.Bar), is[p.Fit], is[p.Mute])
	}
	return append(n, 0) // never empty
}
func (cocoa) DropContainer(c int) { C.kcDropContainer(C.int(c)) }

func (cocoa) ContainerSites(ctx context.Context, c int) (out []string, err error) {
	s, err := await(ctx, func(t C.int) { C.kcContainerSites(C.int(c), t) })
	if err == nil {
		err = json.Unmarshal([]byte(s), &out)
	}
	return
}

func (cocoa) RemoveSites(ctx context.Context, c int, sites []string) error {
	b, _ := json.Marshal(sites)
	_, err := await(ctx, func(t C.int) { with(string(b), func(s *C.char) { C.kcRemoveSites(C.int(c), s, t) }) })
	return err
}

func (cocoa) Cookies(ctx context.Context, c int) (out []Cookie, err error) {
	s, err := await(ctx, func(t C.int) { C.kcCookies(C.int(c), t) })
	if err == nil {
		err = json.Unmarshal([]byte(s), &out)
	}
	return
}
func (cocoa) SetCookies(ctx context.Context, c int, drop, set []Cookie) error {
	d, _ := json.Marshal(append([]Cookie{}, drop...))
	s, _ := json.Marshal(append([]Cookie{}, set...))
	_, err := await(ctx, func(t C.int) {
		with(string(d), func(d *C.char) { with(string(s), func(s *C.char) { C.kcSetCookies(C.int(c), d, s, t) }) })
	})
	return err
}
func (cocoa) Navigate(t int, u string) { with(u, func(c *C.char) { C.kcNavigate(C.int(t), c) }) }
func (cocoa) Command(t int, n string)  { with(n, func(c *C.char) { C.kcCommand(C.int(t), c) }) }
func (cocoa) Find(t int, s string, back bool) {
	with(s, func(c *C.char) { C.kcFind(C.int(t), c, C.bool(back)) })
}

func (cocoa) Call(ctx context.Context, tab, frame int, fn string, args any) (string, error) {
	b, err := json.Marshal(args)
	if err != nil {
		return "", err
	}
	return await(ctx, func(t C.int) {
		with(fn, func(f *C.char) {
			with(string(b), func(a *C.char) { C.kcCall(C.int(tab), C.int(frame), f, a, t) })
		})
	})
}

func (cocoa) RunScript(ctx context.Context, tab int, body string) (string, error) {
	return await(ctx, func(t C.int) { with(body, func(b *C.char) { C.kcScript(C.int(tab), b, t) }) })
}

func (cocoa) Frames(ctx context.Context, tab int) (out []int, err error) {
	s, err := await(ctx, func(t C.int) { C.kcFrames(C.int(tab), t) })
	if err == nil {
		err = json.Unmarshal([]byte(s), &out)
	}
	return
}

func (cocoa) Screenshot(ctx context.Context, tab int) ([]byte, error) {
	s, err := await(ctx, func(t C.int) { C.kcShot(C.int(tab), t) })
	if err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(s)
}

func (cocoa) Region(ctx context.Context, tab int, r Rect, width float64) ([]byte, error) {
	s, err := await(ctx, func(t C.int) {
		C.kcRegion(C.int(tab), C.double(r.X), C.double(r.Y), C.double(r.W), C.double(r.H), C.double(width), t)
	})
	if err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(s)
}
func (cocoa) Copy(s string) { with(s, func(c *C.char) { C.kcCopy(c) }) }
func (cocoa) Play(wav []byte) {
	if len(wav) > 0 {
		C.kcPlay(unsafe.Pointer(&wav[0]), C.int(len(wav)))
	}
}

// Press clicks at a point of the window the way the user would, for tests.
func (cocoa) Press(x, y float64) { C.kcPress(C.double(x), C.double(y), 0) }
func (cocoa) Point(x, y float64) { C.kcPoint(C.double(x), C.double(y)) }
func (cocoa) Drag(x, y, x2, y2 float64) {
	C.kcDrag(C.double(x), C.double(y), C.double(x2), C.double(y2))
}
func (cocoa) PressCmd(x, y float64, shift bool) {
	mods := 1 << 20
	if shift {
		mods |= 1 << 17
	}
	C.kcPress(C.double(x), C.double(y), C.int(mods))
}

// Menu right-clicks in a page, returns what the menu offers and chooses pick, for tests.
func (cocoa) Menu(ctx context.Context, tab int, x, y float64, pick string) (string, error) {
	return await(ctx, func(t C.int) {
		with(pick, func(p *C.char) { C.kcMenu(C.int(tab), C.double(x), C.double(y), p, t) })
	})
}
func (cocoa) Hover(tab int, x, y float64) {
	C.kcHover(C.int(tab), C.double(x), C.double(y))
}

func (cocoa) Mouse(t int, x, y float64, clicks int) {
	C.kcMouse(C.int(t), C.double(x), C.double(y), C.int(clicks))
}

// name -> characters, macOS virtual key code
var keys = map[string]struct {
	ch   string
	code int
}{
	"enter": {"\r", 36}, "tab": {"\t", 48}, "escape": {"\x1b", 53}, "backspace": {"\x7f", 51},
	"delete": {"\uF728", 117}, "space": {" ", 49}, "arrowup": {"\uF700", 126}, "arrowdown": {"\uF701", 125},
	"arrowleft": {"\uF702", 123}, "arrowright": {"\uF703", 124}, "home": {"\uF729", 115},
	"end": {"\uF72B", 119}, "pageup": {"\uF72C", 116}, "pagedown": {"\uF72D", 121},
}

var letterCodes = map[string]int{"a": 0, "s": 1, "d": 2, "f": 3, "h": 4, "g": 5, "z": 6, "x": 7, "c": 8, "v": 9,
	"b": 11, "q": 12, "w": 13, "e": 14, "r": 15, "y": 16, "t": 17, "1": 18, "2": 19, "3": 20, "4": 21, "6": 22,
	"5": 23, "9": 25, "7": 26, "8": 28, "0": 29, "o": 31, "u": 32, "i": 34, "p": 35, "l": 37, "j": 38, "k": 40,
	"/": 44, "n": 45, "m": 46, ".": 47}

func (cocoa) Key(t int, key string, mods []string) bool {
	k, ok := keys[strings.ToLower(key)]
	if !ok {
		if len([]rune(key)) != 1 {
			return false
		}
		k.ch, k.code = key, letterCodes[strings.ToLower(key)]
	}
	m := 0
	for _, s := range mods {
		switch strings.ToLower(s) {
		case "shift":
			m |= 1 << 17
		case "ctrl", "control":
			m |= 1 << 18
		case "alt", "option":
			m |= 1 << 19
		case "cmd", "meta", "command":
			m |= 1 << 20
		}
	}
	with(k.ch, func(c *C.char) { C.kcKey(C.int(t), c, C.int(k.code), C.int(m)) })
	return true
}

func (cocoa) AnswerDialog(t int, ok bool, text string) {
	with(text, func(c *C.char) { C.kcDialog(C.int(t), C.bool(ok), c) })
}
