package start

import (
	"slices"
	"strconv"
	"time"
)

// Day is one the user counts down to.
type Day struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Date string `json:"date"` // as 2027-02-25, wherever the user is
}

// Clock shows the time somewhere else.
type Clock struct {
	Zone string `json:"zone"` // such as Asia/Tokyo
	Name string `json:"name"`
}

const mostClocks = 12

// Days lists what is counted down to, soonest first. Days long gone are dropped.
func (u *Use) Days() []Day {
	u.mu.Lock()
	defer u.mu.Unlock()
	old := u.Now().AddDate(0, 0, -30).Format(time.DateOnly)
	u.d.Days = slices.DeleteFunc(u.d.Days, func(d Day) bool { return d.Date < old })
	slices.SortStableFunc(u.d.Days, func(a, b Day) int { return compare(a.Date, b.Date) })
	return append([]Day{}, u.d.Days...)
}

func compare(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// AddDay counts down to a day. It reports whether that is possible.
func (u *Use) AddDay(name, date string) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	name = short(name, 80)
	if _, err := time.Parse(time.DateOnly, date); err != nil || name == "" || len(u.d.Days) >= mostClocks || date < u.Now().Format(time.DateOnly) {
		return false
	}
	if !slices.ContainsFunc(u.d.Days, func(d Day) bool { return d.Name == name && d.Date == date }) {
		u.d.Days = append(u.d.Days, Day{strconv.FormatInt(u.Now().UnixNano(), 36), name, date})
	}
	return true
}

func (u *Use) DropDay(id string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.d.Days = slices.DeleteFunc(u.d.Days, func(d Day) bool { return d.ID == id })
}

func (u *Use) Clocks() []Clock {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]Clock{}, u.d.Clocks...)
}

// SetClock adds or removes a place. It reports whether the place is known.
func (u *Use) SetClock(c Clock, on bool) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	same := func(x Clock) bool { return x.Name == c.Name }
	if !on {
		u.d.Clocks = slices.DeleteFunc(u.d.Clocks, same)
		return true
	}
	if _, err := time.LoadLocation(c.Zone); err != nil || c.Zone == "" || c.Zone == "Local" || len(u.d.Clocks) >= mostClocks {
		return false
	}
	if c.Name = short(c.Name, 60); c.Name != "" && !slices.ContainsFunc(u.d.Clocks, same) {
		u.d.Clocks = append(u.d.Clocks, c)
	}
	return true
}
