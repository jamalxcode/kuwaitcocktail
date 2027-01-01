package settings

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestAIs(t *testing.T) {
	st, _ := Open(t.TempDir())
	st.Update(func(s *Settings) {
		s.AIs = []AI{{ID: "a"}, {ID: "a"}, {ID: "a", Kind: "image"}, {Name: "no id"}, {ID: "p", Pin: true}}
		for i := range 20 {
			s.AIs = append(s.AIs, AI{ID: fmt.Sprint(i)})
		}
	})
	l := st.Get().AIs
	if len(l) != 1+recentAIs || l[0].ID != "p" || l[1].ID != "a" || l[2].Kind != "image" || l[3].ID != "0" {
		t.Errorf("%+v", l)
	}
}

func TestSimpleIsForNewUsers(t *testing.T) {
	dir := t.TempDir()
	st, _ := Open(dir)
	if !st.Get().Simple {
		t.Error("someone new starts with every tool")
	}
	if os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"model":"auto"}`), 0o600); true {
		st, _ = Open(dir)
	}
	if s := st.Get(); s.Simple || s.SiteIcons != "seen" {
		t.Error("an update took tools away", s.Simple, s.SiteIcons)
	}
}
