package browser

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

func TestLarger(t *testing.T) {
	for in, want := range map[string]string{
		"https://m.media-amazon.com/images/I/71abc._AC_SX300_.jpg":        "https://m.media-amazon.com/images/I/71abc.jpg",
		"https://cdn.shopify.com/s/files/1/a/shoe_400x400.jpg?v=3":        "https://cdn.shopify.com/s/files/1/a/shoe.jpg?v=3",
		"https://blog.example/wp-content/uploads/2026/cat-300x200.png":    "https://blog.example/wp-content/uploads/2026/cat.png",
		"https://res.cloudinary.com/x/image/upload/w_300,c_fill/v1/a.jpg": "https://res.cloudinary.com/x/image/upload/v1/a.jpg",
		"https://pbs.twimg.com/media/Abc?format=jpg&name=small":           "https://pbs.twimg.com/media/Abc?format=jpg&name=orig",
		"https://img.example/p.jpg?w=300&id=7":                            "https://img.example/p.jpg?id=7",
	} {
		if got := larger(in); !slices.Contains(got, want) {
			t.Error(in, got)
		}
	}
	if got := larger("https://img.example/p.jpg"); len(got) != 0 {
		t.Error(got)
	}
}

func TestVideoOf(t *testing.T) {
	for in, want := range map[string]string{
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ&t=3":      "dQw4w9WgXcQ",
		"https://www.youtube.com/shorts/dQw4w9WgXcQ":           "dQw4w9WgXcQ",
		"https://www.youtube.com/watch?v=short":                "",
		"https://youtube.com.evil.example/watch?v=dQw4w9WgXcQ": "",
	} {
		if got := videoOf(in); got != want {
			t.Error(in, got)
		}
	}
}

// Only part of a hash may leave, and nothing that says which video it is.
func TestSponsorsAsk(t *testing.T) {
	asked := ""
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.String() + r.Header.Get("Referer") + r.Header.Get("Cookie")
		w.WriteHeader(404)
	}))
	defer s.Close()
	old := sponsorAPI
	sponsorAPI = s.URL + "/"
	defer func() { sponsorAPI = old }()
	a := blank(t)
	a.sponsors(1, "dQw4w9WgXcQ")
	if !strings.HasPrefix(asked, "/") || strings.Index(asked, "?") != 5 || strings.Contains(asked, "dQw4") {
		t.Fatal(asked)
	}
}

func blank(t *testing.T) *App {
	st, _ := settings.Open(t.TempDir())
	return New(&host{}, st, box{}, "")
}
