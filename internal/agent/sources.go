package agent

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// An answer names the words on a page that each claim rests on. Before the user sees them
// as a source, they are looked up in what the AI really read.

var cited = regexp.MustCompile(`\]\((https?://[^\s)]+)\s+"([^\n]*?)"\)`)

// letters leaves only what counts when comparing words.
func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// unfounded lists quotations in an answer that stand in nothing the AI was given.
func (a *Agent) unfounded(text string) (out []string) {
	l := cited.FindAllStringSubmatch(text, -1)
	if len(l) == 0 {
		return nil
	}
	var all strings.Builder
	a.mu.Lock()
	for _, m := range a.msgs {
		switch c := m.Content.(type) {
		case string:
			if m.Role == "tool" {
				all.WriteString(letters(c) + " ")
			}
		case []map[string]any:
			for _, p := range c {
				if s, ok := p["text"].(string); ok {
					all.WriteString(letters(s) + " ")
				}
			}
		}
	}
	a.mu.Unlock()
	read := all.String()
	for _, m := range l {
		if q := letters(m[2]); q != "" && !strings.Contains(read, q) && !slices.Contains(out, m[2]) {
			out = append(out, m[2])
		}
	}
	return
}
