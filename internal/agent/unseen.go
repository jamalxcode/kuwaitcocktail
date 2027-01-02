package agent

import (
	"regexp"
	"strings"
)

// Letters nobody sees can carry orders to an AI, or break up a word so that a check misses
// it. The joiners that Arabic, Persian and emoji need are kept.
func unseen(r rune) bool {
	switch {
	case r == 0xad, r == 0x34f, r == 0x61c, r == 0x115f, r == 0x1160, r == 0x180e, r == 0x200b, r == 0x3164, r == 0xfeff, r == 0xffa0,
		r >= 0x202a && r <= 0x202e, r >= 0x2060 && r <= 0x206f, r >= 0xfff0 && r <= 0xfffb,
		r >= 0xe0000 && r <= 0xe0fff,
		r < 0x20 && r != '\n' && r != '\t', r >= 0x7f && r < 0xa0:
		return true
	}
	return false
}

func seen(s string) string {
	return strings.Map(func(r rune) rune {
		if unseen(r) {
			return -1
		}
		return r
	}, s)
}

// oneLine keeps a title or name from looking like a message of its own.
func oneLine(s string, n int) string {
	return clip(strings.Join(strings.Fields(seen(s)), " "), n)
}

var pageTag = regexp.MustCompile(`(?i)<(\s*/?\s*page)`)
