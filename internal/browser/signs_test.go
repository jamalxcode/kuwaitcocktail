package browser

import (
	"slices"
	"testing"
)

func TestPinDuplicateAndCloseOthers(t *testing.T) {
	a, _ := bookApp(t, box{})
	load(a, "https://a.com/")
	for _, u := range []string{"https://b.com/", "https://c.com/", "https://d.com/"} {
		a.HandleUI(`{"cmd":"new"}`)
		load(a, u)
	}
	count := func(n int) func() bool {
		return func() bool { a.mu.Lock(); defer a.mu.Unlock(); return len(a.tabs) == n }
	}
	a.HandleUI(`{"cmd":"pin","tab":3}`)
	if !slices.Equal(ids(a.tabs), []int{3, 1, 2, 4}) || !a.tabs[0].Pin {
		t.Error("pinned tabs come first", ids(a.tabs))
	}
	a.HandleUI(`{"cmd":"closeOthers","tab":2}`)
	until(t, "closed", count(2))
	a.mu.Lock()
	if !slices.Equal(ids(a.tabs), []int{3, 2}) {
		t.Error("the pinned tab and the chosen one stay", ids(a.tabs))
	}
	a.mu.Unlock()
	a.HandleUI(`{"cmd":"reopenMany","id":2}`)
	until(t, "reopened", count(4))
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.tabs[2].URL != "https://a.com/" || a.tabs[3].URL != "https://d.com/" {
		t.Error("they come back in the same order", a.tabs[2].URL, a.tabs[3].URL)
	}
}

func TestForeignLanguage(t *testing.T) {
	a, _ := bookApp(t, box{})
	a.Reads = []string{"en-KW", "ar-KW"}
	a.HandleUI(`{"cmd":"settings","value":{"noTranslate":{"fr":true}}}`)
	for lang, want := range map[string]string{"en": "", "ar": "", "": "", "fr": "", "es": "es", "pt-BR": "pt", "DE_de": "de"} {
		if got := a.foreign(lang); got != want {
			t.Errorf("%q: %q, want %q", lang, got, want)
		}
	}
}
