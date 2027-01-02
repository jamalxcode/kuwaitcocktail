package browser

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Updates are accepted only if they carry a signature made with the key that belongs
// to this one. That key stays on the developer's Mac, so taking over the repository
// is not enough to send out a false update. Releases are signed by cmd/sign.
var (
	UpdateKey = "ALjFwigJ938vW8TWj4Um7qtAi/bZLXEin0kNmsrfFcI="
	assetURL  = "https://github.com/jamalxcode/kuwaitcocktail/releases/download/"
)

// UpdateMessage is what gets signed: the version too, so that an old release cannot
// be passed off as a new one.
func UpdateMessage(version string, sum []byte) []byte {
	return fmt.Appendf(nil, "Kuwait Cocktail %s %x", version, sum)
}

func verifyUpdate(file, version, sig string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	key, err := base64.StdEncoding.DecodeString(UpdateKey)
	s, err2 := base64.StdEncoding.DecodeString(strings.TrimSpace(sig))
	if err != nil || err2 != nil || len(key) != ed25519.PublicKeySize || !ed25519.Verify(key, UpdateMessage(version, h.Sum(nil)), s) {
		return errors.New("the download is not signed by the developer, so it was not installed")
	}
	return nil
}

type download struct{ version, file, sig string } // verified and waiting for a restart

func updateDir() string { return filepath.Join(os.TempDir(), "KuwaitCocktail-update") }

// fetchUpdate downloads and checks the new version. Nothing is changed yet.
func (a *App) fetchUpdate() {
	a.mu.Lock()
	version := a.Store.Get().Latest
	if a.fetching || !newer(version, Version) {
		a.mu.Unlock()
		return
	}
	if a.ready != nil && a.ready.version == version {
		a.mu.Unlock()
		a.toUI("install", map[string]any{"version": version, "ready": true})
		return
	}
	a.fetching = true
	a.mu.Unlock()
	d, err := a.download(version)
	a.mu.Lock()
	a.fetching, a.ready = false, d
	a.mu.Unlock()
	if err != nil {
		a.toUI("install", map[string]any{"version": version, "error": err.Error()})
		return
	}
	a.toUI("install", map[string]any{"version": version, "ready": true})
}

func (a *App) download(version string) (*download, error) {
	a.toUI("install", map[string]any{"version": version, "percent": 0})
	dir := updateDir()
	os.RemoveAll(dir)
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	d := &download{version: version, file: filepath.Join(dir, "update.dmg")}
	url := assetURL + "v" + version + "/Kuwait-Cocktail-" + version + ".dmg"
	id := a.Ledger.Begin(privacy.Entry{Host: "github.com", Purpose: "Download version " + version, Body: "GET " + url + "\nGET " + url + ".sig\n(no content was sent)"})
	err := func() error {
		var sig strings.Builder
		if err := get(url+".sig", &sig, 1<<10, nil); err != nil {
			return err
		}
		d.sig = sig.String()
		f, err := os.OpenFile(d.file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		defer f.Close()
		last := 0
		if err := get(url, f, 300<<20, func(p int) {
			if p >= last+4 {
				last = p
				a.toUI("install", map[string]any{"version": version, "percent": p})
			}
		}); err != nil {
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
		return verifyUpdate(d.file, version, d.sig)
	}()
	if err != nil {
		os.RemoveAll(dir)
		a.Ledger.Finish(id, err.Error(), 0, 0)
		return nil, err
	}
	a.Ledger.Finish(id, "ok", 0, 0)
	return d, nil
}

func get(url string, w io.Writer, limit int64, progress func(int)) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "KuwaitCocktail")
	c := http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error { // GitHub keeps files on another host
		if h := r.URL.Hostname(); len(via) > 4 || r.URL.Scheme != "https" || h != "github.com" && !strings.HasSuffix(h, ".githubusercontent.com") {
			return errors.New("unexpected redirect refused")
		}
		return nil
	}}
	r, err := c.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("GitHub answered %s", r.Status)
	}
	var n int64
	b := make([]byte, 128<<10)
	for {
		k, err := r.Body.Read(b)
		if n += int64(k); n > limit {
			return errors.New("the download is larger than expected")
		}
		if _, err := w.Write(b[:k]); err != nil {
			return err
		}
		if progress != nil && r.ContentLength > 0 {
			progress(int(n * 100 / r.ContentLength))
		}
		if err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
	}
}

// keepsOld is where the version before the last update stays.
func (a *App) keepsOld() string { return filepath.Join(a.Store.Dir(), "Earlier version") }

// goBack brings back the version used before the last update.
func (a *App) goBack() {
	a.mu.Lock()
	busy := a.fetching
	a.fetching = true
	a.mu.Unlock()
	if busy {
		return
	}
	old := a.Host.Kept(a.keepsOld())
	takes := old == "0.17.1" || newer(old, "0.17.1") // versions before that would leave the sign-ins on disk
	if err := a.Host.Revert(a.keepsOld()); err != nil {
		a.mu.Lock()
		a.fetching = false
		a.mu.Unlock()
		a.toUI("notice", tip("bad update", "The earlier version could not be brought back: "+err.Error()))
		return
	}
	if takes {
		a.HandOver()
	}
	a.Host.Quit()
}

// installUpdate replaces the app and starts the new one.
func (a *App) installUpdate() {
	a.mu.Lock()
	d := a.ready
	busy := a.fetching
	a.fetching = d != nil || busy
	a.mu.Unlock()
	if d == nil || busy {
		return
	}
	err := verifyUpdate(d.file, d.version, d.sig) // again, as it may have waited for days
	if err == nil {
		err = a.Host.Install(d.file, d.version, a.keepsOld())
	}
	a.mu.Lock()
	a.fetching, a.ready = false, nil
	a.mu.Unlock()
	os.RemoveAll(updateDir())
	if err != nil {
		a.toUI("install", map[string]any{"version": d.version, "error": err.Error()})
		return
	}
	a.HandOver()
	a.Host.Quit()
}
