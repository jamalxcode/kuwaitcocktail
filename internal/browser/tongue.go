package browser

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Every page is asked for in the user's language, but some sites go by the country
// instead. The ones known to are given their own language cookie before they open; on
// others, a front page in another language is swapped once for the one they offer.

// wants is the language websites should come in, or "" to leave it to them.
func (a *App) wants() string {
	switch l := a.Store.Get().SiteLang; {
	case l == "none":
		return ""
	case l != "":
		return l
	case len(a.Reads) > 0:
		return shortLang(a.Reads[0])
	}
	return ""
}

var linkedIn = map[string]string{"en": "en-us", "ar": "ar-ae", "fr": "fr-fr", "es": "es-es", "de": "de-de", "it": "it-it", "pt": "pt-br", "tr": "tr-tr", "ru": "ru-ru", "zh": "zh-cn", "ja": "ja-jp", "ko": "ko-kr", "hi": "hi-in"}

// tongueCookie is what tells a site the language, if it needs telling.
func tongueCookie(site, lang string) *platform.Cookie {
	if v := linkedIn[lang]; site == "linkedin.com" && v != "" {
		return &platform.Cookie{Name: "lang", Value: "v=2&lang=" + v, Domain: ".linkedin.com", Path: "/", Secure: true, SameSite: "none"}
	}
	return nil
}

// speak puts that cookie in the tab's jar unless the site has one: then the user may have
// chosen there. It must not hold mu.
func (a *App) speak(tab int, u string) {
	c := tongueCookie(privacy.Site(u), a.wants())
	if c == nil {
		return
	}
	a.mu.Lock()
	t := a.get(tab)
	box := 0
	if t != nil {
		box = t.container
	}
	a.mu.Unlock()
	if box == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	l, err := a.Host.Cookies(ctx, box)
	if err != nil || slices.ContainsFunc(l, func(x platform.Cookie) bool {
		return x.Name == c.Name && privacy.Site("https://"+strings.TrimPrefix(x.Domain, ".")) == "linkedin.com"
	}) {
		return
	}
	a.Host.SetCookies(ctx, box, nil, []platform.Cookie{*c})
}

func isFront(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Path == "" || u.Path == "/") && u.RawQuery == ""
}

// swap is the address of the same front page in the wanted language. Call with mu held.
func (a *App) swap(t *tab, lang string, alts map[string]string) string {
	want, site := a.wants(), privacy.Site(t.web)
	if want == "" || lang == "" || shortLang(lang) == want || !t.front || a.swapped[site] || slices.Contains(a.behind, t) {
		return ""
	}
	region := ""
	if len(a.Reads) > 0 {
		if _, r, ok := strings.Cut(strings.ToLower(a.Reads[0]), "-"); ok {
			region = want + "-" + r
		}
	}
	best, rank := "", 9
	for k, u := range alts {
		k = strings.ToLower(strings.ReplaceAll(k, "_", "-"))
		if shortLang(k) != want || privacy.Site(u) != site || !strings.HasPrefix(u, "https://") || u == t.web {
			continue
		}
		r := 3
		switch k {
		case region:
			r = 0
		case want:
			r = 1
		case want + "-us", want + "-gb":
			r = 2
		}
		if r < rank || r == rank && u < best {
			best, rank = u, r
		}
	}
	if best != "" {
		a.swapped[site] = true
	}
	return best
}
