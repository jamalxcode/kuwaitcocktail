package browser

import (
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/sound"
)

// Notes beside pages. They belong to a site and come back with it. The interface draws them
// next to the page and not in it, so the site cannot read them or know of them, and the AI
// is not told of them either.

type memo struct {
	ID    int    `json:"id"`
	Text  string `json:"text"`
	Color string `json:"color,omitempty"`
}

type memoSite struct {
	Home string `json:"home"` // where its notes were first written
	Shut bool   `json:"shut,omitempty"`
	List []memo `json:"list"`
}

const (
	memosName = "memos"
	maxMemos  = 50     // on one site
	maxMemo   = 20_000 // characters
)

func (a *App) openMemos() {
	a.memos = map[string]*memoSite{}
	if raw, err := a.Secrets.Get(memosName); err != nil || raw != "" && json.Unmarshal([]byte(raw), &a.memos) != nil {
		a.shut[memosName] = true
	}
	for s, m := range a.memos {
		if m == nil {
			delete(a.memos, s)
		}
	}
}

// saveMemos writes them and tells every window. Call with mu held.
func (a *App) saveMemos() {
	a.sendMemos()
	a.persist(memosName, func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		if len(a.memos) == 0 {
			return ""
		}
		b, _ := json.Marshal(a.memos)
		return string(b)
	})
}

// sendMemos must be called with mu held.
func (a *App) sendMemos() { a.toUI("memos", map[string]any{"sites": a.memos}) }

// memoCommand changes the notes. It must not hold mu.
func (a *App) memoCommand(cmd string, id int, text string, on bool, value json.RawMessage) bool {
	var v struct{ Site, Home, Color string }
	json.Unmarshal(value, &v)
	a.mu.Lock()
	defer a.mu.Unlock()
	switch cmd {
	case "memoSet": // writes one; without words it goes
		a.setMemo(v.Site, v.Home, memo{id, text, v.Color})
	case "memoShut":
		if m := a.memos[v.Site]; m != nil && m.Shut != on {
			m.Shut = on
			a.saveMemos()
		}
	case "memosDelete":
		clear(a.memos)
		a.shut[memosName] = false
		a.saveMemos()
	default:
		return false
	}
	return true
}

// setMemo must be called with mu held.
func (a *App) setMemo(site, home string, n memo) {
	if site == "" || n.ID == 0 || privacy.Site(site) != site {
		return
	}
	if r := []rune(n.Text); len(r) > maxMemo {
		n.Text = string(r[:maxMemo])
	}
	m, empty := a.memos[site], strings.TrimSpace(n.Text) == ""
	i := -1
	if m != nil {
		i = slices.IndexFunc(m.List, func(o memo) bool { return o.ID == n.ID })
	}
	switch {
	case i < 0 && empty:
		return
	case i < 0:
		if m == nil {
			if privacy.Site(home) != site {
				home = "https://" + site
			} else if u, err := url.Parse(home); err == nil { // not the page, which can say more than the site
				home = u.Scheme + "://" + u.Host
			}
			m = &memoSite{Home: home}
			a.memos[site] = m
		}
		if len(m.List) >= maxMemos {
			return
		}
		at, _ := slices.BinarySearchFunc(m.List, n.ID, func(o memo, id int) int { return o.ID - id }) // also one that is put back
		m.List = slices.Insert(m.List, at, n)
	case empty:
		if m.List = slices.Delete(m.List, i, i+1); len(m.List) == 0 {
			delete(a.memos, site)
		}
	case m.List[i] == n:
		return
	default:
		m.List[i] = n
	}
	a.saveMemos()
}

// mergeMemos adds those of a backup to the ones here. Call with mu held.
func (a *App) mergeMemos(from map[string]*memoSite) {
	for _, s := range slices.Sorted(maps.Keys(from)) {
		if m := from[s]; m != nil {
			for _, n := range m.List {
				if o := a.memos[s]; o == nil || !slices.ContainsFunc(o.List, func(x memo) bool { return x.ID == n.ID }) {
					a.setMemo(s, m.Home, n)
				}
			}
		}
	}
}

// chime plays a small sound, if the user wants those.
func (a *App) chime(name string) {
	if a.Store.Get().Sounds {
		a.Host.Play(sound.Get(name))
	}
}
