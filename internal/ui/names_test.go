package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// The scripts are joined into one, where a second function of the same name silently takes
// the place of the first.
func TestFunctionNamesAreUnique(t *testing.T) {
	files, _ := filepath.Glob("js/*.js")
	if len(files) < 5 {
		t.Fatal("no scripts found")
	}
	in := map[string]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`(?m)^(?:async )?function\*? ?(\w+)`).FindAllStringSubmatch(string(b), -1) {
			if was := in[m[1]]; was != "" {
				t.Errorf("%s is in %s and in %s", m[1], was, f)
			}
			in[m[1]] = f
		}
	}
}
