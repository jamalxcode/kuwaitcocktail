// Kuwait Cocktail: a private WebKit browser with an AI that can operate it.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/browser"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

func main() {
	host, err := platform.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	dir = filepath.Join(dir, "Kuwait Cocktail")
	st, err := settings.Open(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "settings were unreadable, using defaults:", err)
	}
	platform.Prefer(st.Get().SiteLang)
	app := browser.New(host, st, platform.NewSecrets(dir), agent.DefaultAPI)
	app.Reads = platform.Languages()
	app.Run()
}
