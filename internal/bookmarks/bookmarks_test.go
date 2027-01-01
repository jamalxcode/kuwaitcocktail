package bookmarks

import (
	"strings"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func setup(t *testing.T) (*Book, *clock) {
	c := &clock{time.Date(2027, 1, 1, 9, 0, 0, 0, time.UTC)}
	b, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	b.Now = func() time.Time { return c.t }
	return b, c
}

func kinds(b *Book) string {
	l, _ := b.List()
	var s []string
	for _, it := range l {
		s = append(s, string(it.Kind)+" "+it.URL)
	}
	return strings.Join(s, ", ")
}

func TestVisitTwice(t *testing.T) {
	b, c := setup(t)
	b.Visit("https://www.news.com/a/story?x=1", "A story")
	b.Visit("https://www.news.com/b", "Same visit") // minutes later
	if kinds(b) != "" {
		t.Fatal("saved after one visit", kinds(b))
	}
	c.t = c.t.Add(time.Hour)
	b.Visit("https://www.news.com/b", "Another story")
	if kinds(b) != "auto https://www.news.com/" {
		t.Fatal(kinds(b))
	}
	if l, _ := b.List(); l[0].Title != "news.com" {
		t.Error("a story's title must not name the site", l[0].Title)
	}
}

func TestVisitDoesNotDuplicateLater(t *testing.T) {
	b, c := setup(t)
	b.Keep("https://a.com/", "A", Later)
	for i := 0; i < 3; i++ {
		b.Visit("https://a.com/x", "X")
		c.t = c.t.Add(time.Hour)
	}
	if kinds(b) != "later https://a.com/" {
		t.Fatal(kinds(b))
	}
}

func TestUndoVisit(t *testing.T) {
	b, c := setup(t)
	b.Visit("https://a.com/", "A")()
	if b.Save() != "" {
		t.Fatal("first visit not undone", b.Save())
	}
	b.Visit("https://a.com/", "A")
	c.t = c.t.Add(time.Hour)
	undo := b.Visit("https://a.com/", "A")
	b.Keep("https://a.com/page", "P", Forever) // saved meanwhile, must survive
	undo()
	if kinds(b) != "forever https://a.com/page" {
		t.Fatal(kinds(b))
	}
}

func TestNoDuplicates(t *testing.T) {
	b, _ := setup(t)
	for _, u := range []string{"https://www.a.com/x/", "http://a.com/x", "https://a.com/x?utm_source=mail&fbclid=1", "https://a.com/x#part"} {
		b.Keep(u, "X", Forever)
	}
	if l, _ := b.List(); len(l) != 1 {
		t.Fatal(kinds(b))
	}
	b.Keep("https://a.com/x?id=2", "other", Forever)
	b.Keep("https://a.com/x", "X", Later) // changing your mind replaces
	if kinds(b) != "later https://www.a.com/x/, forever https://a.com/x?id=2" {
		t.Fatal(kinds(b))
	}
	b.Keep("javascript:alert(1)", "", Forever)
	b.Keep("", "", Forever)
	if l, _ := b.List(); len(l) != 2 {
		t.Fatal("only web pages")
	}
}

func TestLaterGoesWhenOpened(t *testing.T) {
	b, c := setup(t)
	b.Keep("https://a.com/x", "X", Later)
	b.Keep("https://b.com/", "B", Forever)
	if b.Opened("https://b.com/") || !b.Opened("https://a.com/x#top") || kinds(b) != "forever https://b.com/" {
		t.Fatal(kinds(b))
	}
	b.Remind("https://a.com/x", "X", c.t.Add(time.Hour))
	if b.Opened("https://a.com/x") {
		t.Fatal("the reminder is still to come")
	}
	c.t = c.t.Add(2 * time.Hour)
	if len(b.Due()) != 1 || !b.Opened("https://a.com/x") || len(b.Due()) != 0 {
		t.Fatal("due reminder")
	}
	b.Remind("https://b.com", "B", c.t)
	if b.Opened("https://b.com/") || len(b.Due()) != 0 || kinds(b) != "forever https://b.com/" {
		t.Fatal("a kept page stays after its reminder")
	}
}

func TestNever(t *testing.T) {
	b, c := setup(t)
	b.Visit("https://a.com/", "")
	c.t = c.t.Add(time.Hour)
	b.Visit("https://a.com/", "")
	b.Keep("https://a.com/mine", "M", Forever)
	b.SetNever("a.com", true)
	for i := 0; i < 3; i++ {
		c.t = c.t.Add(time.Hour)
		b.Visit("https://a.com/", "")
	}
	if kinds(b) != "forever https://a.com/mine" || strings.Contains(b.Save(), `"a.com":"`) {
		t.Fatal(b.Save())
	}
}

func TestCleanAndOrder(t *testing.T) {
	b, c := setup(t)
	twice := func(u string) { b.Visit(u, ""); c.t = c.t.Add(time.Hour); b.Visit(u, ""); c.t = c.t.Add(time.Hour) }
	twice("https://old.com/")
	b.Keep("https://kept.com/", "K", Forever)
	b.Visit("https://once.com/", "")
	c.t = c.t.Add(80 * 24 * time.Hour)
	twice("https://new.com/")
	b.Visit("https://new.com/", "")
	if kinds(b) != "auto https://new.com/, auto https://old.com/, forever https://kept.com/" {
		t.Fatal("most visited first:", kinds(b))
	}
	c.t = c.t.Add(11 * 24 * time.Hour)
	b.Clean()
	if kinds(b) != "auto https://new.com/, forever https://kept.com/" || strings.Contains(b.Save(), "once.com") {
		t.Fatal(b.Save())
	}
}

func TestForgetAndReload(t *testing.T) {
	b, c := setup(t)
	b.Visit("https://a.com/", "")
	b.Visit("https://b.com/", "")
	b.Keep("https://x.a.com/1", "1", Later)
	b.SetNever("a.com", true)
	b.Forget("a.com")
	s := b.Save()
	if strings.Contains(s, "a.com") || !strings.Contains(s, "b.com") {
		t.Fatal(s)
	}
	b.Remind("https://c.com/", "C", c.t.Add(time.Hour))
	n, err := Load(b.Save())
	if err != nil || n.Save() != b.Save() {
		t.Fatal("reload", err, n.Save(), b.Save())
	}
	if _, err := Load("{broken"); err == nil {
		t.Fatal("damage must be reported")
	}
}
