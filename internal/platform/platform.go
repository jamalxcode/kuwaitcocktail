// Package platform is the only OS-specific layer of Kuwait Cocktail. Everything
// above it (tabs, agent, privacy, UI) is portable Go and HTML.
//
// To port the browser, implement Host for the new OS: macOS uses WKWebView
// (the engine Safari uses); Windows would use WebView2.
package platform

import (
	"context"
	"io"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/media"
)

// Event is something the engine or window reports. Events are delivered in order
// on a goroutine that is never the UI thread.
type Event struct {
	Kind string // see the constants below
	Tab  int    // or the window, for EvUI, EvMenu, EvWinFront and EvWinClose
	Data string // JSON (EvUI, EvState, ...) or plain text (EvMenu)
}

const (
	EvUI       = "ui"       // message from the trusted browser UI
	EvState    = "state"    // url/title/loading/... changed; url is the page on screen, never a pending one
	EvCommit   = "commit"   // main frame shows a new document; Data is its address
	EvHalt     = "halt"     // a navigation ended without a new document
	EvSignIn   = "signin"   // something was typed into a password or code field
	EvPopup    = "popup"    // page opened a window; Tab is the new, existing view
	EvNewTab   = "newtab"   // user cmd-clicked a link
	EvClosed   = "closed"   // page called window.close()
	EvFail     = "fail"     // navigation failed
	EvFront    = "front"    // the user clicked in a page that was not the active one
	EvCrash    = "crash"    // web content process died
	EvDialog   = "dialog"   // alert/confirm/prompt opened ("" when it closes)
	EvMenu     = "menu"     // menu command or shortcut
	EvNoBlock  = "noblock"  // the content blocker could not start
	EvDownload = "download" // a download started, moved on or ended
	EvSelect   = "select"   // the user chose an AI action for the selected text; Data says which
	EvWinFront = "winfront" // the user went to this window
	EvWinClose = "winclose" // a window was closed
	EvGate     = "gate"     // a page wants to open; waits for Answer, where "" lets it
	EvRisk     = "risk"     // a download begins; waits for Answer: a warning, after "!" if serious, or "-" to drop it
	EvPass     = "pass"     // the user is about to type a password
	EvScam     = "scam"     // the page reads like a fake virus warning
	EvPopBlock = "popblock" // a second window for one click was refused
	EvRecEnd   = "recend"   // the system ended the recording; data says why
	EvMagnet   = "magnet"   // a link to a torrent
	EvFloat    = "float"    // a video went out of its page or came back
	EvSkipped  = "skipped"  // part of a video was jumped over
	EvPicked   = "picked"   // text was selected, where as JSON in fractions of the page; "" when no longer
	EvNoCopy   = "nocopy"   // the page kept the user from selecting or copying
	EvQuit     = "quit"     // the user quits; waits for Leave, but not for long
	EvGave     = "gave"     // the user gave a file to the page
	EvGone     = "gone"     // the user wants what lies at a point of the page gone
	EvClip     = "clip"     // the user chose to save the video that was right-clicked
	EvPlayed   = "played"   // data the page gave its player, while Capture is on
)

// Secrets stores credentials encrypted, bound to this machine's hardware. An
// implementation must refuse to store rather than fall back to plaintext.
type Secrets interface {
	Has(name string) bool            // without decrypting
	Get(name string) (string, error) // decrypts; "" when absent
	Set(name, value string) error    // "" deletes
}

// Rect insets of the page area inside the window, in points.
type Insets struct{ Top, Right, Bottom, Left float64 }

// Rect is an area in points from the top left corner of the page area.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`

	Light bool `json:"light"` // for a popover: only clicks inside it go to the UI

	// For a popover: where it lies from what opened it (up, down, left or right; "" for no
	// arrow), and how far along its edge the arrow is.
	Side string  `json:"side"`
	Tail float64 `json:"tail"`
}

// View places a tab. The Rect is in fractions of the page area; views next to each
// other are Gap points apart.
type View struct {
	Tab int `json:"tab"`
	Rect
	Bar  float64 `json:"bar"` // points left free at the top
	Fit  bool    `json:"-"`   // zoom out until the whole width shows
	Mute bool    `json:"-"`
}

const Gap = 8

type Cookie struct {
	Name     string  `json:"name"`
	Value    string  `json:"value"`
	Domain   string  `json:"domain"`
	Path     string  `json:"path"`
	Expires  float64 `json:"expires"` // Unix seconds; 0 for a session cookie
	Secure   bool    `json:"secure"`
	HTTPOnly bool    `json:"httpOnly"`
	SameSite string  `json:"sameSite"`
}

// Terminal is a running shell or remote login.
type Terminal interface {
	io.ReadWriteCloser // Close also ends what runs in it
	Resize(cols, rows int)
	Busy() bool // something other than the shell is in front
}

// Computer is one found on the local network.
type Computer struct {
	Name   string `json:"name"`
	Host   string `json:"host"`
	Login  bool   `json:"login"`
	Screen bool   `json:"screen"`
}

// Appointment is an entry of the user's calendar for today.
type Appointment struct {
	Title string    `json:"title"`
	Where string    `json:"where,omitempty"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
	Day   bool      `json:"day,omitempty"` // all day
}

type Host interface {
	// Events reads today's appointments. Only with ask may the system put its question to
	// the user; without permission the error says so.
	Events(ctx context.Context, ask bool) ([]Appointment, error)
	// Run shows the window and blocks on the OS event loop. Call from main().
	Run(uiHTML string, blockRules string, onEvent func(Event))
	EvalUI(js string) // in every window
	EvalIn(win int, js string)
	// Run opens window 1. Each window has its own interface and its own tabs on screen.
	OpenWindow(win int)
	CloseWindow(win int)
	SetInsets(win int, i Insets)
	// SetPopover lets the UI beneath show through the page in one rounded area and
	// sends all clicks on the page area to the UI, or only those inside if it is Light. An empty Rect ends it.
	SetPopover(win int, r Rect)
	// SetNote does the same for a message, beside any popover. It fades in and out.
	SetNote(win int, r Rect)
	SetTabs(titles []string, active int) // for the Window menu
	Quit()
	Leave() // the answer to EvQuit: nothing is left to save
	// Install replaces the running app with the one in a disk image that was already
	// checked, and arranges for it to start when this process ends. The one it replaces
	// is put away at keep, in place of what was there.
	Install(image, version, keep string) error
	// Kept is the version put away at keep, or "". Revert brings it back, which puts
	// the running one away in turn.
	Kept(keep string) string
	Revert(keep string) error
	// Confirm asks a yes or no question and waits. It works before Run too.
	Confirm(title, text, yes, no string) bool
	// FillPassword asks for a sign-in in a sheet that password managers can fill, and puts it
	// into the page. It tells which fields were filled: both, user, pass or none; "" means
	// the user changed their mind. The sign-in itself is never returned.
	FillPassword(ctx context.Context, tab int) (string, error)

	// Terminal runs a program in a pseudo-terminal; no arguments means the user's shell.
	Terminal(argv []string) (Terminal, error)
	// Nearby lists computers on the local network that offer remote login or screen
	// sharing: those that announce it or, with every, also those that answer when
	// each address is tried. It uses the network, so only call it for the user.
	Nearby(ctx context.Context, every bool) ([]Computer, error)
	// TerminalStyle is how the user's own terminal app looks, as JSON: font (size, and
	// files with base64 data, weight and style) and theme (colours by xterm.js name).
	// Web pages cannot use fonts the user installed, hence the data. "{}" if unknown.
	TerminalStyle() string
	OpenScreen(host string) error // the system's own screen sharing app

	// Record listens to the microphone, which the user is asked about once. StopRecord
	// returns what was said as 16 kHz mono 16-bit sound. It never reaches disk.
	Record(ctx context.Context) error
	StopRecord(ctx context.Context) ([]byte, error)
	Download(id int, cmd string) // "stop" one, or "show" its file

	// Save asks the user where to put a file, and writes it there.
	Save(name string, data []byte)
	// SavePath only asks; "" means the user changed their mind.
	SavePath(ctx context.Context, name, msg string) (string, error)
	Reveal(path string) // in the file manager
	Busy(jobs int)      // that quitting would cut short
	Mark(path string)   // as coming from the web, so that the system checks it before it opens

	// Answer replies to EvGate and EvRisk. To let a page open with something left out,
	// it is "~" and "a" for the ad blocker, "c" for the one of
	// cookie banners, "n" for the noise against fingerprinting.
	Answer(question int, s string)
	// Rules adds a named set of blocking rules to all tabs, known by id. Without rules
	// it uses the one compiled before, or fails; without id it removes the set.
	Rules(ctx context.Context, name, id, rules string) error
	// Capture reloads the page and reports what it feeds its player, until turned off.
	Capture(tab int, on bool)
	// Film records a tab and this browser's sound, or only the sound. With crop it
	// follows the largest video on the page. It returns once it has begun.
	Film(ctx context.Context, tab int, crop, sound bool, path string) error
	// StopFilm finishes the file and reports whether any sound was heard.
	StopFilm(ctx context.Context) (heard bool, err error)
	// Convert joins pieces into one MP4, or their sound into one M4A.
	Convert(ctx context.Context, pieces []media.Piece, out string, sound bool) error

	// Containers are isolated in-memory cookie jars. Nothing in them reaches disk.
	OpenTab(tab, container int, blockTrackers, fraudWarning bool)
	CloseTab(tab int)
	// Sleep closes a tab's page but remembers where it was and its history, unless the
	// page is using the camera or microphone. Wake, after OpenTab, puts that back or
	// opens the address if there is nothing to put back.
	Sleep(ctx context.Context, tab int) (bool, error)
	Wake(tab int, url string)
	// Seed runs a script in the isolated world before each page of a tab. "" ends it.
	Seed(tab int, js string)
	// Text reads a PDF, Word, RTF or OpenDocument file on this computer. Pages of a PDF
	// that are only pictures are recognised. It returns the words and how many pages.
	Text(ctx context.Context, name string, data []byte) (string, int, error)

	// Region is a picture of part of a page, in points of the page, drawn width pixels wide.
	Region(ctx context.Context, tab int, r Rect, width float64) ([]byte, error)
	Copy(text string) // to the clipboard
	Play(wav []byte)  // a small sound
	// Show puts these tabs on screen and the rest away; where none is, the UI beneath
	// shows. The keyboard goes to front, or to the UI if that is not among them.
	Show(win int, views []View, front int)
	// Tile places windows on the screen of the one in use. Tab is the window here.
	Tile(windows []View)
	DropContainer(container int)
	ContainerSites(ctx context.Context, container int) ([]string, error)
	Cookies(ctx context.Context, container int) ([]Cookie, error)
	SetCookies(ctx context.Context, container int, drop, set []Cookie) error
	RemoveSites(ctx context.Context, container int, sites []string) error

	Navigate(tab int, url string)
	Command(tab int, name string) // back forward reload stop zoomin zoomout zoomreset print
	Find(tab int, text string, backwards bool)

	// Call runs an async function from page.js in the isolated agent world.
	Call(ctx context.Context, tab, frame int, fn string, args any) (string, error)
	// RunScript runs arbitrary JS in the page's own world.
	RunScript(ctx context.Context, tab int, body string) (string, error)
	Frames(ctx context.Context, tab int) ([]int, error)
	Screenshot(ctx context.Context, tab int) ([]byte, error) // JPEG, 1 px per CSS px
	// Mouse and Key send real input events; they need the tab to be visible.
	Mouse(tab int, x, y float64, clicks int)
	Key(tab int, key string, mods []string) bool
	AnswerDialog(tab int, accept bool, text string)
}
