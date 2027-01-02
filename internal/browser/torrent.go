package browser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/guard"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/torrent"
)

// offer is a torrent the user has not agreed to yet.
type offer struct {
	torrent.Info
	magnet string
	file   []byte
}

var runTorrent = (*torrent.Job).Run // tests put their own here

func isMagnet(s string) bool {
	return len(s) > 8 && strings.EqualFold(strings.TrimSpace(s)[:min(7, len(strings.TrimSpace(s)))], "magnet:")
}

// offerMagnet asks before anything is sent; pages can send people to magnet links too.
func (a *App) offerMagnet(win int, link string) {
	link = strings.TrimSpace(link)
	in, err := torrent.Magnet(link)
	a.offerTorrent(win, offer{Info: in, magnet: link}, err)
}

func (a *App) offerFile(win int, b []byte) {
	in, err := torrent.File(b)
	a.offerTorrent(win, offer{Info: in, file: b}, err)
}

func (a *App) offerTorrent(win int, o offer, err error) {
	if err != nil {
		a.toWin(win, "notice", tip("bad", err.Error()))
		return
	}
	a.mu.Lock()
	a.torrent = &o
	a.mu.Unlock()
	a.toWin(win, "torrent", map[string]any{"name": fileName(o.Name, ""), "size": o.Size, "files": len(o.Files), "programs": programs(o.Files)})
}

func programs(files []string) (out []string) {
	for _, f := range files {
		if guard.Risk(f, "", "", false) != "" && len(out) < 3 {
			out = append(out, fileName(f, ""))
		}
	}
	return
}

// torrentLink fetches the .torrent file a page offers as a download.
func (a *App) torrentLink(tab int, link string) {
	a.mu.Lock()
	t := a.get(tab)
	if t == nil {
		a.mu.Unlock()
		return
	}
	win := t.Win
	c := found{page: t.web, box: t.container, tab: tab}
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	var p struct{ Agent string }
	control{a}.Call(ctx, tab, 0, "players", map[string]any{}, &p)
	if c.agent = p.Agent; c.agent == "" {
		c.agent = "Mozilla/5.0"
	}
	if c.page == "" {
		c.page = link
	}
	n := a.Ledger.Begin(privacy.Entry{Host: guard.Host(link), Purpose: "Get a torrent file", Body: "GET " + clipText(link) + "\n(as the page itself does, with the cookies of this site)"})
	r, _, _, err := a.request(ctx, c, link, 0, 0)
	var b []byte
	if err == nil {
		b, err = io.ReadAll(io.LimitReader(r, 10<<20))
		r.Close()
	}
	a.Ledger.Finish(n, map[bool]string{true: "ok", false: fmt.Sprint(err)}[err == nil], 0, 0)
	if err != nil {
		a.toWin(win, "notice", tip("bad load", "The torrent file could not be read: "+err.Error()))
		return
	}
	a.offerFile(win, b)
}

// startTorrent begins after the user agreed, and asks where to save.
func (a *App) startTorrent() {
	a.mu.Lock()
	o := a.torrent
	a.torrent = nil
	a.mu.Unlock()
	if o == nil {
		return
	}
	to, err := a.Host.SavePath(context.Background(), fileName(o.Name, ""), "Save the torrent. Several files arrive as a folder.")
	if err != nil || to == "" {
		return
	}
	dir := to + ".kctorrent" // on the same disk; if the browser quits, doing this again continues
	if !ours(dir) {
		a.toUI("notice", tip("need folder", "There is already something called “"+filepath.Base(dir)+"” there. Choose another name."))
		return
	}
	a.mu.Lock()
	for _, j := range a.jobs {
		if j.path == to && !j.over {
			a.mu.Unlock()
			a.toUI("notice", tip("need load", "This is already being downloaded there"))
			return
		}
	}
	a.mu.Unlock()
	a.queue(found{Host: "Torrent"}, to, false, func(ctx context.Context, n int) { a.runTorrent(ctx, n, o, to, dir) })
}

func (a *App) runTorrent(ctx context.Context, n int, o *offer, to, dir string) {
	what := o.magnet
	if what == "" {
		what = "torrent file “" + o.Name + "”"
	}
	led := a.Ledger.Begin(privacy.Entry{Host: "BitTorrent network", Purpose: "Download a torrent", Body: clipText(what) + "\n(everyone sharing it can see your IP address; parts you have are passed on until it is complete)"})
	c := found{Host: "Torrent"}
	tell := func(s torrent.State) {
		note := s.Note
		if note == "" {
			note = fmt.Sprintf("%d connected", s.Peers)
		}
		b, _ := json.Marshal(map[string]any{"id": n, "name": filepath.Base(to), "from": c.Host, "state": "going", "got": s.Got, "size": s.Size, "error": "", "note": note, "speed": s.Speed})
		a.loading(string(b))
	}
	os.MkdirAll(dir, 0o755)
	job := torrent.Job{Magnet: o.magnet, File: o.file, Dir: dir}
	var at string
	var err error
	for {
		leg, e := a.myTurn(ctx, n)
		if err = e; err != nil {
			break
		}
		if at, err = runTorrent(&job, leg, tell); err == nil || ctx.Err() != nil || leg.Err() == nil {
			break
		}
	} // what is there is kept in a pause
	if err == nil {
		if st, e := os.Stat(at); e == nil && !st.IsDir() && filepath.Ext(to) == "" {
			to += filepath.Ext(at)
			a.mu.Lock()
			a.jobs[n].path = to
			a.mu.Unlock()
		}
		if _, e := os.Lstat(to); e == nil { // never replace a folder; the panel asked about files only
			to = free(to)
			a.mu.Lock()
			a.jobs[n].path = to
			a.mu.Unlock()
		}
		err = os.Rename(at, to)
	}
	if err == nil || ctx.Err() != nil {
		os.RemoveAll(dir)
	}
	a.Ledger.Finish(led, map[bool]string{true: "ok", false: "stopped"}[err == nil], 0, 0)
	var size int64
	if err == nil {
		var names []string
		filepath.WalkDir(to, func(p string, d fs.DirEntry, e error) error {
			if e == nil && !d.IsDir() {
				a.Host.Mark(p)
				names = append(names, d.Name())
				if i, e := d.Info(); e == nil {
					size += i.Size()
				}
			}
			return nil
		})
		if l := programs(names); len(l) > 0 {
			a.toUI("caution", map[string]any{"text": "The torrent contains programs (" + strings.Join(l, ", ") + "). Anyone can put anything in a torrent. Only open them if you trust who made it."})
		}
	}
	a.ended(n, c, to, err, ctx.Err() != nil, size)
}

// ours tells whether the folder is free to use, and so to delete afterwards: it is not
// there, is empty, or holds an earlier try.
func ours(dir string) bool {
	st, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	if err != nil || !st.IsDir() {
		return false
	}
	l, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	known := len(l) == 0
	for _, f := range l {
		switch f.Name() {
		case "state.db":
			known = true
		case "files", ".DS_Store":
		default:
			return false
		}
	}
	return known
}

// free finds a name that is not taken.
func free(p string) string {
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for i := 2; ; i++ {
		q := fmt.Sprintf("%s %d%s", base, i, ext)
		if _, err := os.Lstat(q); err != nil {
			return q
		}
	}
}

func (a *App) torrentCommand(win int, cmd, text string) bool {
	switch cmd {
	case "torrentGo":
		go a.startTorrent()
	case "torrentNo":
		a.mu.Lock()
		a.torrent = nil
		a.mu.Unlock()
	case "torrentFile":
		_, data, _ := strings.Cut(text, ",")
		b, _ := base64.StdEncoding.DecodeString(data)
		a.offerFile(win, b)
	case "go":
		if !isMagnet(text) {
			return false
		}
		a.offerMagnet(win, text)
	default:
		return false
	}
	return true
}
