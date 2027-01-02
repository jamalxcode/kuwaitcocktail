package ui

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestPageIsWhole(t *testing.T) {
	l, _ := scripts.ReadDir("js")
	for _, f := range l {
		if !slices.Contains(parts, strings.TrimSuffix(f.Name(), ".js")) {
			t.Error("not in parts, so it would never run:", f.Name())
		}
	}
	h := HTML()
	if strings.Contains(h, "{{") && strings.Contains(h, "}}") && (strings.Contains(h, "{{S") || strings.Contains(h, "{{NONCE") || strings.Contains(h, "{{PICS") || strings.Contains(h, "{{ICON")) {
		t.Error("a placeholder was left")
	}
	if strings.Count(h, "<script") != 1 || strings.Count(h, "</script>") != 1 || strings.Count(h, "</style>") != 1 {
		t.Error("the page needs exactly one script and one style")
	}
}

// Two handlers of one name: the second would silently replace the first.
func TestHandlersHaveNamesOfTheirOwn(t *testing.T) {
	b, err := os.ReadFile("js/messages.js")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^  (?:async )?(\w+)\([^)]*\) \{`).FindAllStringSubmatch(string(b), -1) {
		if m[1] != "if" && m[1] != "for" && seen[m[1]] {
			t.Error("twice:", m[1])
		}
		seen[m[1]] = true
	}
	if len(seen) < 20 {
		t.Error("found only", len(seen))
	}
}
