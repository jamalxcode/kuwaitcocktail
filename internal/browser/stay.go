package browser

import (
	"context"
	"encoding/json"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Staying signed in. Where the user types a password, the browser waits for the page after
// it and then keeps the sign-in, of that site and of the one the password was given to:
// signing in to YouTube happens at Google. A box says so and takes no for an answer.

type staying struct {
	signing map[int]*signing // tab → a password was typed there, and the page after it is awaited
	not     map[string]bool  // sites the user said no to
	unsaved bool             // the last attempt to write sign-ins failed
	again   map[int]*again   // tab → the user is signing in again with one button
	writing atomic.Int32     // captures and writes under way
	filling bool             // the box for passwords is open
}

type signing struct {
	site string // that got the password
	when time.Time
	turn int // its number, see accounts
}

type again struct {
	until time.Time
	done  []string // addresses at which the box has been opened
}

// stayAsk is the question in the box.
type stayAsk struct {
	Site string   `json:"site"`
	Also string   `json:"also"` // where the password went, if that is another site
	Kept bool     `json:"kept"` // already, unless the user says no
	File bool     `json:"file"` // it is about what the site made of a file
	all  []string // new ones
}

const notName = "stayno"

// Signing in to these happens at another site, which has to be kept too.
var partners = map[string][]string{
	"youtube.com": {"google.com"}, "outlook.com": {"live.com", "microsoftonline.com"}, "office.com": {"live.com", "microsoftonline.com"}, "microsoft.com": {"live.com", "microsoftonline.com"}, "cloud.microsoft": {"live.com", "microsoftonline.com"},
}

// A page on the way through a sign-in, not yet the site itself.
var onTheWay = regexp.MustCompile(`^(accounts?|login|signin|auth|sso|id|idp|idmsa)\.`)

func hostName(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

func (a *App) openStaying() {
	a.signing, a.not, a.again = map[int]*signing{}, map[string]bool{}, map[int]*again{}
	if raw, err := a.Secrets.Get(notName); err == nil && raw != "" {
		json.Unmarshal([]byte(raw), &a.not)
	}
	if a.not == nil {
		a.not = map[string]bool{}
	}
	for s := range maps.Clone(a.stays) { // versions before 0.17.2 kept only the site itself
		for _, p := range partners[s] {
			if a.stays[p] == nil && !a.not[p] {
				a.stays[p] = []platform.Cookie{}
			}
		}
	}
}

func (a *App) saveNot() {
	a.persist(notName, func() string {
		a.mu.Lock()
		defer a.mu.Unlock()
		if len(a.not) == 0 {
			return ""
		}
		b, _ := json.Marshal(a.not)
		return string(b)
	})
}

// typedPassword notes that a password was typed into a page or a frame of it. Call with mu held.
func (a *App) typedPassword(t *tab, host string) {
	if site := privacy.Site(host); site != "" && !t.Once && !slices.Contains(a.behind, t) {
		a.acc.count++
		for _, s := range []string{site, privacy.Site(t.web)} {
			a.acc.from[boxed{t.container, s}] = a.acc.count
		}
		a.signing[t.ID] = &signing{site, time.Now(), a.acc.count}
	}
}

// signedIn looks whether a sign-in has come through. asks: the page still wants a name or
// password. Call with mu held.
func (a *App) signedIn(t *tab, asks bool) {
	g, site := a.signing[t.ID], privacy.Site(t.web)
	if g == nil || asks || site == "" || onTheWay.MatchString(hostName(t.web)) {
		return
	}
	delete(a.signing, t.ID)
	a.acc.from[boxed{t.container, site}] = max(g.turn, a.acc.from[boxed{t.container, site}])
	if time.Since(g.when) > 10*time.Minute || t.Once || a.not[site] {
		return
	}
	how := a.Store.Get().StayIn
	if how == "off" {
		return
	}
	var add []string
	for _, s := range []string{site, g.site} {
		if a.stays[s] == nil && !slices.Contains(add, s) {
			add = append(add, s)
		}
	}
	if len(add) == 0 {
		return
	}
	q := &stayAsk{Site: site, all: add, Kept: how != "ask" && !agent.Bank(t.web) && !agent.Bank("https://"+g.site+"/")}
	if g.site != site {
		q.Also = g.site
	}
	if q.Kept {
		a.stayAt(t, add)
	}
	t.Ask = q
	a.push()
}

// watchSignIns asks pages that did not change their address after a password.
func (a *App) watchSignIns(ctx context.Context) {
	a.mu.Lock()
	var l []int
	for id := range a.signing {
		if t := a.get(id); t == nil {
			delete(a.signing, id)
		} else if !t.Loading && !t.asleep {
			l = append(l, id)
		}
	}
	a.mu.Unlock()
	for _, id := range l {
		one, cancel := context.WithTimeout(ctx, 5*time.Second)
		raw, err := a.Host.Call(one, id, 0, "about", map[string]any{})
		cancel()
		var s struct{ Login, Ident bool }
		if err != nil || json.Unmarshal([]byte(raw), &s) != nil {
			continue
		}
		a.mu.Lock()
		if t := a.get(id); t != nil {
			a.signedIn(t, s.Login || s.Ident)
		}
		a.mu.Unlock()
	}
}

// passOn hands an awaited sign-in to the page that opened a pop-up for it. Call with mu
// held, as the pop-up closes.
func (a *App) passOn(t *tab) {
	g := a.signing[t.ID]
	delete(a.signing, t.ID)
	delete(a.again, t.ID)
	if g == nil {
		return
	}
	for _, o := range a.tabs {
		if o != t && o.container == t.container && o.container != 0 && a.signing[o.ID] == nil {
			a.signing[o.ID] = g
			return
		}
	}
}

// stayAt keeps the sign-ins of sites that are open in a tab's jar. Call with mu held.
func (a *App) stayAt(t *tab, sites []string) {
	for _, s := range sites {
		if a.stays[s] == nil {
			a.stays[s] = []platform.Cookie{}
		}
		delete(a.not, s)
	}
	box, id := t.container, t.ID
	a.writing.Add(1)
	go func() {
		defer a.writing.Add(-1)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, s := range sites {
			a.capture(ctx, box, s)
		}
		a.captureRoom(ctx, id)
		a.saveStays() // also when there are no cookies
		a.saveNot()
		a.sendBook()
		a.mu.Lock()
		a.push()
		a.mu.Unlock()
	}()
}

// unstayAt lets sign-ins go the usual way, a few minutes after leaving. Call with mu held.
func (a *App) unstayAt(sites []string) {
	for _, s := range sites {
		delete(a.stays, s)
	}
	clear(a.public) // jars may still hold that sign-in
	a.saveStays()
	a.saveRooms()
	a.saveNot()
	a.push()
	go a.sendBook()
}

// stayCommand handles what the user answers. Call with mu held.
func (a *App) stayCommand(t *tab, cmd, text string) bool {
	site := privacy.Site(t.URL)
	switch cmd {
	case "stay":
		if site == "" {
			return true
		}
		t.Once, t.Ask = false, nil
		a.stayAt(t, append([]string{site}, partners[site]...))
	case "unstay":
		if text != "" {
			site = text
		}
		a.not[site] = true
		a.unstayAt([]string{site})
	case "stayYes", "stayNo":
		q := t.Ask
		if q == nil {
			return true
		}
		t.Ask = nil
		if cmd == "stayNo" {
			a.not[q.Site] = true
			if q.Kept {
				a.unstayAt(q.all)
			} else {
				a.saveNot()
			}
		} else if !q.Kept {
			a.stayAt(t, q.all)
		}
	case "anew":
		go a.startOver(t.ID)
	case "again":
		a.again[t.ID] = &again{until: time.Now().Add(5 * time.Minute)}
		id := t.ID
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if s, err := a.Host.Call(ctx, id, 0, "enter", map[string]any{}); err != nil || s != "true" {
				a.toWin(t.Win, "notice", tip("need key", "The way to sign in was not found on this page. Press it yourself, and the password box opens by itself"))
			}
		}()
	default:
		return false
	}
	a.push()
	return true
}

// openBox opens the box for passwords by itself while the user signs in again. Call with
// mu held.
func (a *App) openBox(t *tab) {
	g := a.again[t.ID]
	if g == nil || a.filling || a.winOf(t).active != t.ID || slices.Contains(g.done, t.web) {
		return
	}
	if time.Now().After(g.until) || len(g.done) > 2 {
		delete(a.again, t.ID)
		return
	}
	g.done = append(g.done, t.web)
	go a.fillPassword(t.Win)
}

// inJar lists the kept sites whose cookies matter in a jar: those open there, and where
// they sign in. Call with mu held.
func (a *App) inJar(open []string) (l []string) {
	for _, s := range open {
		for _, x := range append([]string{s}, partners[s]...) {
			if a.stays[x] != nil && !slices.Contains(l, x) {
				l = append(l, x)
			}
		}
	}
	return
}

func (a *App) keeps(url string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stays[privacy.Site(url)] != nil
}

// lastSave writes down the sign-ins as they are now, because the browser is about to quit.
// Sites replace their cookies as they go, and an old one may no longer be good.
func (a *App) lastSave() {
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	a.watchSignIns(ctx) // a password typed just now
	a.mu.Lock()
	open, pages := map[int][]string{}, []int{}
	for _, t := range a.tabs {
		if t.container != 0 && !t.Once {
			open[t.container] = append(open[t.container], privacy.Site(t.URL), privacy.Site(t.web))
			if a.stays[privacy.Site(t.web)] != nil {
				pages = append(pages, t.ID)
			}
		}
	}
	for box, l := range open {
		open[box] = a.inJar(l)
	}
	a.mu.Unlock()
	for box, l := range open {
		for _, s := range l {
			a.capture(ctx, box, s)
		}
	}
	var wg sync.WaitGroup
	for _, id := range pages {
		wg.Go(func() { a.captureRoom(ctx, id) })
	}
	wg.Wait()
	for a.writing.Load() > 0 && ctx.Err() == nil {
		time.Sleep(5 * time.Millisecond)
	}
}
