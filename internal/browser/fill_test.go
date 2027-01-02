package browser

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
)

func (h *host) Kept(string) string  { return h.kept }
func (h *host) Revert(string) error { h.reverted++; return nil }
func (h *host) Confirm(title, _, _, _ string) bool {
	h.asked = append(h.asked, title)
	return h.yes
}

func TestAVersionThatNeverStartsOffersTheOneBefore(t *testing.T) {
	a, h := bookApp(t, box{})
	h.kept = "0.0.1"
	for range 2 {
		if a.failing() || len(h.asked) > 0 {
			t.Fatal("asked too early")
		}
	}
	if a.failing() || len(h.asked) != 1 || h.reverted != 0 { // the user says no
		t.Fatal(h.asked, h.reverted)
	}
	a.failing()
	h.yes = true
	if !a.failing() || h.reverted != 1 {
		t.Fatal("not brought back")
	}
	a.failing()
	a.started()
	if _, err := os.Stat(a.startNote()); err == nil {
		t.Fatal("a good start is still held against it")
	}
	h.kept, h.asked = "", nil
	for range 4 {
		a.failing()
	}
	if len(h.asked) > 0 {
		t.Fatal("offers what is not there")
	}
}

func TestWebsitesComeInTheWantedLanguage(t *testing.T) {
	a, h := bookApp(t, box{})
	a.Reads = []string{"en-KW", "ar-KW"}
	load(a, "https://www.linkedin.com/")
	id := a.active
	a.mu.Lock()
	jar := a.get(id).container
	a.mu.Unlock()
	a.speak(id, "https://www.linkedin.com/")
	has := func(v string) bool {
		l, _ := h.Cookies(nil, jar)
		return slices.ContainsFunc(l, func(c platform.Cookie) bool {
			return c.Name == "lang" && strings.HasSuffix(c.Value, v) && c.Domain == ".linkedin.com"
		})
	}
	if !has("en-us") {
		t.Fatal("LinkedIn was not told")
	}
	was, _ := h.Cookies(nil, jar)
	h.SetCookies(nil, jar, was, []platform.Cookie{{Name: "lang", Domain: ".linkedin.com", Path: "/", Value: "v=2&lang=ar-ae"}})
	if a.speak(id, "https://www.linkedin.com/jobs"); has("en-us") {
		t.Error("the user's own choice there was undone")
	}
	alts := map[string]string{"ar": "https://shop.example/ar/", "en": "https://shop.example/en/", "en-kw": "https://shop.example/kw-en/", "en-us": "https://elsewhere.example2/"}
	a.mu.Lock()
	defer a.mu.Unlock()
	x := &tab{}
	x.web, x.front = "https://shop.example/ar/", false
	if a.swap(x, "ar", alts) != "" {
		t.Error("a page the user chose was changed")
	}
	if x.front = true; a.swap(x, "en", alts) != "" {
		t.Error("changed for nothing")
	}
	if u := a.swap(x, "ar", alts); u != "https://shop.example/kw-en/" {
		t.Error(u)
	}
	if a.swap(x, "ar", alts) != "" {
		t.Error("changed twice: the user may have gone back")
	}
	if !isFront("https://a.example") || isFront("https://a.example/ar/") || isFront("https://a.example/?x=1") {
		t.Error("front pages")
	}
}
