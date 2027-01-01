package settings

import (
	"fmt"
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
