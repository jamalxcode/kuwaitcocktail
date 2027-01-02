package browser

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// fillPassword opens the sheet into which Apple Passwords or 1Password can fill a sign-in.
// What is entered goes from there straight into the page: it never comes through here,
// the interface or the AI.
func (a *App) fillPassword(win int) {
	a.mu.Lock()
	var t *tab
	if w := a.wins[win]; w != nil {
		t = a.get(w.active)
	}
	id, u, bad := 0, "", true
	if t != nil {
		id, u, bad = t.ID, t.web, t.Err != "" || t.Warn != nil || t.Term != ""
	}
	a.mu.Unlock()
	no := ""
	switch {
	case bad || !strings.HasPrefix(u, "http"):
		no = "Open the page you want to sign in to first"
	case !strings.HasPrefix(u, "https://") && !privacy.Local(u):
		no = "This page is not encrypted, so no password is filled in here"
	case (control{a}).Danger(u) != "":
		no = "This page is on a list of dangerous sites, so no password is filled in here"
	}
	if no != "" {
		a.toWin(win, "notice", tip("need key", no))
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	a.mu.Lock()
	busy := a.filling
	a.filling = true
	a.mu.Unlock()
	if busy {
		return
	}
	defer func() { a.mu.Lock(); a.filling = false; a.mu.Unlock() }()
	s, err := a.Host.FillPassword(ctx, id)
	if err != nil {
		a.toWin(win, "notice", tip("bad key", "Nothing was filled in: "+err.Error()))
		return
	}
	if v := map[string]string{"both": "Filled in. Check the page and sign in", "pass": "Password filled in. Check the page and sign in", "user": "Name filled in. Go on, and fill in the password on the next page", "none": "There is no place for a sign-in on this page"}[strings.Trim(s, `"`)]; v != "" {
		a.toWin(win, "notice", tip("good key", v))
	}
}

// older goes back to the version before the last update, after asking.
func (a *App) older(win int) {
	v := a.Host.Kept(a.keepsOld())
	if v == "" || v == Version {
		a.toWin(win, "notice", tip("need update", "There is no earlier version on this Mac. One is kept each time the browser updates itself"))
		return
	}
	if a.Host.Confirm("Go back to version "+v+"?", "The browser restarts. Bookmarks, settings and your key stay. Version "+Version+" is kept, so you can return to it the same way.", "Go Back", "Cancel") {
		a.goBack()
	}
}

// A new version that never gets as far as showing its window could not offer a way back
// from inside. So each start is noted until the interface is there, and after two that
// were not the user is asked before anything else happens.

func (a *App) startNote() string { return filepath.Join(a.Store.Dir(), "Starting") }

// failing reports whether the user chose the earlier version over this one.
func (a *App) failing() bool {
	n := 0
	if b, err := os.ReadFile(a.startNote()); err == nil {
		if v, c, _ := strings.Cut(string(b), " "); v == Version {
			n, _ = strconv.Atoi(c)
		}
	}
	if n >= 2 {
		n = 0
		if v := a.Host.Kept(a.keepsOld()); v != "" && v != Version && a.Host.Confirm("Kuwait Cocktail did not start properly twice", "Version "+Version+" may have a problem on this Mac. You can go back to version "+v+", which you used before. Your bookmarks, settings and key stay.", "Go Back to "+v, "Try Again") {
			if err := a.Host.Revert(a.keepsOld()); err == nil {
				os.Remove(a.startNote())
				return true
			}
		}
	}
	os.WriteFile(a.startNote(), []byte(Version+" "+strconv.Itoa(n+1)), 0o600)
	return false
}

func (a *App) started() { os.Remove(a.startNote()) }
