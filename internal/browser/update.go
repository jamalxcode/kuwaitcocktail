package browser

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Version is set by the Makefile.
var Version = "dev"

var (
	updateURL = "https://raw.githubusercontent.com/jamalxcode/kuwaitcocktail/main/CHANGELOG.md"
	release   = regexp.MustCompile(`(?m)^## (\d+)\.(\d+)\.(\d+)\b`)
	number    = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)
)

// checkUpdate asks GitHub for the newest version, only when the user presses the
// button. The request says nothing about the user beyond their IP address.
func (a *App) checkUpdate() {
	id := a.Ledger.Begin(privacy.Entry{Host: "raw.githubusercontent.com", Purpose: "Check for updates", Body: "GET " + updateURL + "\n(no content was sent)"})
	latest, err := latestVersion()
	status, msg := "ok", ""
	if err != nil {
		status, msg = err.Error(), err.Error()
	}
	a.Ledger.Finish(id, status, 0, 0)
	a.toUI("update", map[string]any{"latest": latest, "newer": newer(latest, Version), "error": msg})
}

func latestVersion() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", updateURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "KuwaitCocktail")
	c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("unexpected redirect refused") }}
	r, err := c.Do(req)
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return "", fmt.Errorf("GitHub answered %s", r.Status)
	}
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return "", err
	}
	m := release.FindSubmatch(b)
	if m == nil {
		return "", errors.New("no version was found")
	}
	return fmt.Sprintf("%s.%s.%s", m[1], m[2], m[3]), nil
}

func newer(a, b string) bool {
	x, y := number.FindStringSubmatch(a), number.FindStringSubmatch(b)
	if x == nil || y == nil {
		return false
	}
	for i := 1; i < 4; i++ {
		p, _ := strconv.Atoi(x[i])
		q, _ := strconv.Atoi(y[i])
		if p != q {
			return p > q
		}
	}
	return false
}
