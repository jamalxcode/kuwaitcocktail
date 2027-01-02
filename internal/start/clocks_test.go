package start

import (
	"testing"
	"time"
)

func TestDaysAndClocks(t *testing.T) {
	u := Load("")
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.Local)
	u.Now = func() time.Time { return now }
	if !u.AddDay("National Day", "2027-02-25") || !u.AddDay("Trip", "2027-01-10") || u.AddDay("Past", "2026-12-01") || u.AddDay("", "2027-03-01") || u.AddDay("Odd", "tomorrow") {
		t.Fatal("wrong days were taken or refused")
	}
	if !u.SetClock(Clock{"Asia/Tokyo", "Tokyo"}, true) || u.SetClock(Clock{"Moon/Base", "Moon"}, true) || u.SetClock(Clock{"../etc/passwd", "x"}, true) {
		t.Fatal("wrong places were taken or refused")
	}
	u = Load(u.Save())
	u.Now = func() time.Time { return now }
	if d := u.Days(); len(d) != 2 || d[0].Name != "Trip" {
		t.Fatal(d)
	}
	if c := u.Clocks(); len(c) != 1 || c[0].Zone != "Asia/Tokyo" {
		t.Fatal(c)
	}
	b := Load("")
	b.Now = u.Now
	b.Merge(u.Save())
	if len(b.Days()) != 2 || len(b.Clocks()) != 1 {
		t.Fatal("a backup loses them")
	}
	now = now.AddDate(0, 3, 0)
	if len(u.Days()) != 0 {
		t.Fatal("old days stay")
	}
}

func TestNewsIsKept(t *testing.T) {
	now := time.Now()
	l := []Story{{Title: "A", URL: "https://a.example/1", Feed: "F", about: "b", minor: true, pic: "https://a.example/p.jpg"}}
	got, at := Unpack(Pack(l, now), now.Add(time.Hour))
	if len(got) != 1 || got[0].Feed != "F" || got[0].about != "b" || !got[0].minor || got[0].pic == "" || !at.Equal(now) {
		t.Fatal(got, at)
	}
	if got, _ := Unpack(Pack(l, now), now.Add(4*24*time.Hour)); got != nil {
		t.Fatal("old news is shown")
	}
}

// A layout saved before a widget existed offers it, hidden.
func TestNewWidgetsReachOldLayouts(t *testing.T) {
	u := Load(`{"layouts":{"Custom":{"places":[{"id":"note","col":0,"wide":1}]}}}`)
	_, l := u.Layout(nil)
	if len(l.Places) != len(Widgets) || l.Places[0].ID != "note" || l.Places[0].Off || !l.Places[1].Off {
		t.Fatal(l)
	}
}
