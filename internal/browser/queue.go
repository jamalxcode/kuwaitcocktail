package browser

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// The download queue. Every download is waiting, going or paused until it ends; only so
// many go at once. Those of WebKit itself stand in the same queue as the browser's own.

type job struct {
	id     int
	path   string
	over   bool
	stop   context.CancelFunc
	ctx    context.Context
	state  string // waiting, going or paused; empty for a recording, which never waits
	run    func(context.Context)
	begun  bool          // run was called
	open   chan struct{} // closed when it is its turn
	leg    context.Context
	cut    context.CancelFunc // ends the leg: what runs until the next pause
	film   bool               // saved as it plays: one at a time, and it can't pause
	native bool               // WebKit's
	again  bool               // can be tried again
	gone   bool               // taken off the list
}

// newJob gives a file being made its place among the downloads. Call with mu held.
func (a *App) newJob(to string, stop context.CancelFunc) int {
	a.haveJobs()
	maps.DeleteFunc(a.jobs, func(n int, j *job) bool { return j.over && !j.gone && a.loads[n] == nil }) // cleared from the list
	a.nextDL++
	a.jobs[a.nextDL] = &job{id: a.nextDL, stop: stop, path: to}
	a.count()
	return a.nextDL
}

func (a *App) haveJobs() {
	if a.jobs == nil {
		a.jobs, a.nextDL = map[int]*job{}, 1000000
	}
}

// reset makes a job ready to run from the start.
func (j *job) reset() {
	j.ctx, j.stop = context.WithCancel(context.Background())
	j.state, j.over, j.begun, j.open = "waiting", false, false, make(chan struct{})
}

// queue adds a download. run is called when it is its turn, and has to see to it that
// ended is called.
func (a *App) queue(c found, to string, film bool, run func(ctx context.Context, n int)) int {
	a.mu.Lock()
	n := a.newJob(to, nil)
	j := a.jobs[n]
	j.reset()
	j.film, j.again, j.run = film, true, func(ctx context.Context) { run(ctx, n) }
	a.mu.Unlock()
	a.progress(n, c, to, "waiting", 0, 0, "")
	a.mu.Lock()
	a.next()
	a.mu.Unlock()
	return n
}

// next lets downloads begin while there is room. Call with mu held.
func (a *App) next() {
	going, film := 0, a.playing != nil
	for _, j := range a.jobs {
		if !j.over && j.state == "going" {
			going++
			film = film || j.film
		}
	}
	most := 3
	if a.Store != nil {
		most = max(1, a.Store.Get().LoadsAtOnce)
	}
	for _, n := range slices.Sorted(maps.Keys(a.jobs)) {
		if j := a.jobs[n]; going < most && !j.over && j.state == "waiting" && !(film && j.film) {
			a.begin(j)
			going++
			film = film || j.film
		}
	}
}

func (a *App) begin(j *job) {
	j.state = "going"
	j.leg, j.cut = context.WithCancel(j.ctx)
	a.markLoad(j.id, "going")
	if j.native {
		a.Host.Download(j.id, "start")
		return
	}
	close(j.open)
	if !j.begun {
		j.begun = true
		go j.run(j.ctx)
	}
}

// markLoad changes what the list says of a download. Call with mu held.
func (a *App) markLoad(n int, state string) {
	var d map[string]any
	if json.Unmarshal(a.loads[n], &d) != nil || d == nil {
		return
	}
	d["state"], d["error"] = state, ""
	if state == "waiting" && !a.jobs[n].begun && !a.jobs[n].native {
		d["got"], d["size"] = 0, 0
	}
	delete(d, "speed")
	b, _ := json.Marshal(d)
	a.loads[n] = b
	a.toUI("download", json.RawMessage(b))
}

// myTurn waits while a download is paused. What it returns ends with the next pause.
func (a *App) myTurn(ctx context.Context, n int) (context.Context, error) {
	for {
		a.mu.Lock()
		j := a.jobs[n]
		if j == nil || j.state == "" || j.state == "going" && j.leg != nil {
			leg := ctx
			if j != nil && j.leg != nil {
				leg = j.leg
			}
			a.mu.Unlock()
			return leg, ctx.Err()
		}
		open := j.open
		a.mu.Unlock()
		select {
		case <-open:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// over notes that a job has ended. Call with mu held.
func (a *App) over(n int) {
	if j := a.jobs[n]; j != nil {
		j.over = true
	}
	a.count()
	a.next()
}

// count tells the window system how many jobs quitting would cut short.
func (a *App) count() {
	n := 0
	for _, j := range a.jobs {
		if !j.over {
			n++
		}
	}
	a.Host.Busy(n)
}

// halt stops a download that has not ended. Call with mu held.
func (a *App) halt(j *job) {
	switch {
	case j.over:
	case j.native:
		a.Host.Download(j.id, "stop")
	case a.playing != nil && a.playing.id == j.id:
		go a.endCapture(false)
	case j.state != "" && !j.begun:
		j.stop()
		a.markLoad(j.id, "stopped")
		a.over(j.id)
	case j.stop != nil:
		j.stop()
	}
}

// loadsDo carries out a command for some downloads: show, stop, pause, resume, again or
// drop, which takes them off the list.
func (a *App) loadsDo(what string, ids []int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var gone []int
	for _, n := range ids {
		j := a.jobs[n]
		if what == "drop" {
			if j != nil {
				j.gone = true
				a.halt(j)
			}
			delete(a.loads, n)
			gone = append(gone, n)
			continue
		}
		if j == nil { // such as a page kept as a file
			a.Host.Download(n, what)
			continue
		}
		switch what {
		case "show":
			if j.native {
				a.Host.Download(n, what)
			} else {
				a.Host.Reveal(j.path)
			}
		case "stop":
			a.halt(j)
		case "pause":
			if j.over || j.state != "going" && j.state != "waiting" || j.film && j.state == "going" {
				continue
			}
			was := j.state
			j.state = "paused"
			if was == "going" {
				j.open = make(chan struct{})
				j.cut()
			}
			if j.native {
				a.Host.Download(n, what)
			}
			a.markLoad(n, "paused")
		case "resume":
			if j.over {
				continue
			}
			if j.state == "waiting" && !(j.film && a.filming()) { // the user wants this one now
				a.begin(j)
			} else if j.state == "paused" {
				j.state = "waiting"
				a.markLoad(n, "waiting")
			}
		case "again":
			if j.over && j.again {
				j.reset()
				a.markLoad(n, "waiting")
				a.count()
			}
		}
	}
	if gone != nil {
		a.toUI("loadsGone", gone)
	}
	a.next()
}

// filming tells whether something is being saved as it plays. Call with mu held.
func (a *App) filming() bool {
	for _, j := range a.jobs {
		if j.film && !j.over && j.state == "going" {
			return true
		}
	}
	return a.playing != nil
}

func (a *App) loadsCommand(cmd, text string, id int) bool {
	switch cmd {
	case "loadDo":
		a.loadsDo(text, []int{id})
	case "loadsDo": // as in "pause 4,7"
		what, list, _ := strings.Cut(text, " ")
		var ids []int
		for _, s := range strings.Split(list, ",") {
			if n, err := strconv.Atoi(s); err == nil {
				ids = append(ids, n)
			}
		}
		a.loadsDo(what, ids)
	default:
		return false
	}
	return true
}
