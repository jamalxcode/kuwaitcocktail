package browser

import (
	"net"
	"net/url"
	"strings"

	"golang.org/x/net/publicsuffix"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Resolve turns address-bar text into a URL: an address if it looks like one,
// otherwise a search.
func Resolve(text, engine string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	low := strings.ToLower(text)
	if strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://") {
		if u, err := url.Parse(text); err == nil && u.Host != "" {
			return u.String()
		}
	}
	if !strings.ContainsAny(text, " \t\n") && !strings.Contains(low, "://") {
		if u, err := url.Parse("https://" + text); err == nil && u.Host != "" && u.User == nil && looksLikeHost(u.Hostname(), u.Port() != "") {
			if privacy.Local(u.String()) {
				u.Scheme = "http"
			}
			return u.String()
		}
	}
	return agent.SearchURL(engine, text)
}

func looksLikeHost(h string, port bool) bool {
	h = strings.ToLower(strings.TrimSuffix(h, "."))
	if h == "localhost" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".local") || net.ParseIP(h) != nil {
		return true
	}
	if !strings.Contains(h, ".") {
		return port
	}
	suffix, icann := publicsuffix.PublicSuffix(h)
	return h != suffix && (icann || strings.Contains(suffix, ".")) // a real top-level domain
}
