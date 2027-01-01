package browser

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

func TestOnlySignedUpdatesAreKept(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	pub, key, _ := ed25519.GenerateKey(nil)
	_, other, _ := ed25519.GenerateKey(nil)
	oldKey, oldURL, oldV := UpdateKey, assetURL, Version
	defer func() { UpdateKey, assetURL, Version = oldKey, oldURL, oldV }()
	UpdateKey, Version = base64.StdEncoding.EncodeToString(pub), "1.0.0"
	image := strings.Repeat("image", 100000)
	sum := sha256.Sum256([]byte(image))
	sign := func(k ed25519.PrivateKey, v string) string {
		return base64.StdEncoding.EncodeToString(ed25519.Sign(k, UpdateMessage(v, sum[:])))
	}
	body, sig := image, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/v1.1.0/Kuwait-Cocktail-1.1.0.dmg.sig") {
			w.Write([]byte(sig + "\n"))
		} else {
			w.Write([]byte(body))
		}
	}))
	defer srv.Close()
	assetURL = srv.URL + "/"
	a, _ := bookApp(t, box{})
	a.Store.Update(func(s *settings.Settings) { s.Latest = "1.1.0" })
	for name, c := range map[string]struct {
		sig, body string
		ok        bool
	}{
		"signed":        {sign(key, "1.1.0"), image, true},
		"someone else":  {sign(other, "1.1.0"), image, false},
		"other version": {sign(key, "1.0.9"), image, false},
		"changed":       {sign(key, "1.1.0"), image + "x", false},
		"unsigned":      {"", image, false},
	} {
		sig, body, a.ready = c.sig, c.body, nil
		a.fetchUpdate()
		_, err := os.Stat(updateDir())
		if (a.ready != nil) != c.ok || (err == nil) != c.ok {
			t.Error(name, a.ready, err)
		}
	}
}
