package platform

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

const fake = "sk-or-test-not-a-real-key-0123456789"

func open(t *testing.T) vault {
	v := vault{t.TempDir()}
	if err := v.Set("k", fake); errors.Is(err, errNoEnclave) {
		if v.Has("k") {
			t.Fatal("wrote a file without an enclave")
		}
		t.Skip("no Secure Enclave here")
	} else if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestVaultRoundTrip(t *testing.T) {
	v := open(t)
	if got, err := v.Get("k"); err != nil || got != fake {
		t.Fatal(err)
	}
	if got, err := (vault{v.dir}).Get("k"); err != nil || got != fake { // as after a relaunch
		t.Fatal(err)
	}
	files, _ := os.ReadDir(v.dir)
	if len(files) != 1 {
		t.Fatal("unexpected files", files)
	}
	b, _ := os.ReadFile(v.path("k"))
	if bytes.Contains(b, []byte(fake)) || bytes.Contains(b, []byte("sk-or")) {
		t.Fatal("plaintext on disk")
	}
	if st, _ := os.Stat(v.path("k")); st.Mode().Perm() != 0o600 {
		t.Fatal("readable by others", st.Mode())
	}
	if err := v.Set("k", ""); err != nil || v.Has("k") {
		t.Fatal("not removed", err)
	}
	if got, err := v.Get("k"); got != "" || err != nil {
		t.Fatal("absent key", got, err)
	}
}

func TestVaultRefusesTampering(t *testing.T) {
	v := open(t)
	good, _ := os.ReadFile(v.path("k"))
	for _, field := range []string{"enclaveKey", "peer", "salt", "box"} {
		var m map[string]any
		json.Unmarshal(good, &m)
		s := []byte(m[field].(string))
		i := len(s) / 2
		if s[i] == 'A' {
			s[i] = 'B'
		} else {
			s[i] = 'A'
		}
		m[field] = string(s)
		b, _ := json.Marshal(m)
		if got, err := unseal("k", b); err == nil || got != "" {
			t.Error("opened with altered", field)
		}
	}
	if _, err := unseal("other", good); err == nil {
		t.Error("opened under another name")
	}
	for _, b := range []string{"", "{}", fake} {
		if _, err := unseal("k", []byte(b)); err == nil || strings.Contains(err.Error(), "sk-or") {
			t.Error("bad file", b, err)
		}
	}
}

func TestVaultSealsAreUnique(t *testing.T) {
	open(t)
	a, _ := seal("k", fake)
	b, _ := seal("k", fake)
	if bytes.Equal(a, b) {
		t.Error("sealing must use fresh keys")
	}
}

func TestVaultHoldsLargeValues(t *testing.T) { // bookmarks
	v := open(t)
	big := strings.Repeat("https://example.com/كويت ", 1_200_000) // or the databases of a site, 32 MB
	began := time.Now()
	if err := v.Set("big", big); err != nil {
		t.Fatal(err)
	}
	if got, err := v.Get("big"); err != nil || got != big {
		t.Fatal(err, len(got))
	}
	if d := time.Since(began); d > 3*time.Second {
		t.Error("slow", d)
	} else {
		t.Log(d)
	}
}

func TestVaultUpgradesOldFiles(t *testing.T) {
	v := open(t)
	b, _ := os.ReadFile(v.path("k"))
	old := bytes.Replace(b, []byte(`"version" : 2`), []byte(`"version" : 1`), 1)
	if bytes.Equal(old, b) {
		t.Fatal("version not found")
	}
	os.WriteFile(v.path("k"), old, 0o600)
	if got, err := v.Get("k"); err != nil || got != fake {
		t.Fatal(err)
	}
	if now, _ := os.ReadFile(v.path("k")); !bytes.Contains(now, []byte(`"version" : 2`)) {
		t.Fatal("not upgraded")
	}
}
