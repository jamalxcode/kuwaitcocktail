package ui

import (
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
