package browser

import (
	"strings"
	"testing"
	"time"
)

func TestFullRecordingIsToldAndKept(t *testing.T) {
	was := micMost
	micMost = 60 * time.Millisecond
	defer func() { micMost = was }()
	a, h, list, words := talkApp(t)
	close(list)
	close(words)
	say(a, "start")
	until(t, "full", func() bool { return h.count(`"full"`) > 0 })
	if h.listening() {
		t.Error("still listening")
	}
	say(a, "text")
	until(t, "the words", func() bool { return h.count("something private") == 1 })
}

func TestTypedTakesAllOrSaysSo(t *testing.T) {
	q := newTyped()
	big := strings.Repeat("x", maxTyped-1)
	if ok, _ := q.put(big); !ok {
		t.Fatal("refused what fits")
	}
	if ok, first := q.put("ab"); ok || !first {
		t.Error("the first refusal is told", ok, first)
	}
	if ok, first := q.put("c"); ok || first {
		t.Error("nothing gets past what was left out", ok, first)
	}
	if s, ok := q.take(); !ok || s != big {
		t.Error("lost")
	}
	if ok, _ := q.put("d"); !ok {
		t.Error("it takes more once all was read")
	}
	q.close()
	if _, ok := q.take(); ok {
		t.Error("closed")
	}
}
