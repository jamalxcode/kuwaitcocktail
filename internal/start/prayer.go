package start

import (
	"math"
	"os"
	"strings"
	"time"
)

// Prayer times are worked out from the sun's position for a city the user picks or,
// until then, the one of this computer's time zone. Nobody is asked.

// City has a place and the angles its authorities use.
type City struct {
	Name         string
	Country      string // ISO code
	Lat, Lon     float64
	Zone         string
	Fajr, Isha   float64 // degrees below the horizon
	IshaMinutes  float64 // after sunset instead, if not 0
	HanafiShadow bool
}

var Cities = []City{
	{"Kuwait City", "KW", 29.3759, 47.9774, "Asia/Kuwait", 18, 17.5, 0, false},
	{"Riyadh", "SA", 24.7136, 46.6753, "Asia/Riyadh", 18.5, 0, 90, false},
	{"Makkah", "SA", 21.4225, 39.8262, "Asia/Riyadh", 18.5, 0, 90, false},
	{"Madinah", "SA", 24.4672, 39.6111, "Asia/Riyadh", 18.5, 0, 90, false},
	{"Jeddah", "SA", 21.4858, 39.1925, "Asia/Riyadh", 18.5, 0, 90, false},
	{"Dammam", "SA", 26.4207, 50.0888, "Asia/Riyadh", 18.5, 0, 90, false},
	{"Dubai", "AE", 25.2048, 55.2708, "Asia/Dubai", 18.2, 18.2, 0, false},
	{"Abu Dhabi", "AE", 24.4539, 54.3773, "Asia/Dubai", 18.2, 18.2, 0, false},
	{"Doha", "QA", 25.2854, 51.5310, "Asia/Qatar", 18, 0, 90, false},
	{"Manama", "BH", 26.2285, 50.5860, "Asia/Bahrain", 19.5, 0, 90, false},
	{"Muscat", "OM", 23.5880, 58.3829, "Asia/Muscat", 19.5, 0, 90, false},
	{"Baghdad", "IQ", 33.3152, 44.3661, "Asia/Baghdad", 18, 17, 0, false},
	{"Amman", "JO", 31.9454, 35.9284, "Asia/Amman", 18, 18, 0, false},
	{"Beirut", "LB", 33.8938, 35.5018, "Asia/Beirut", 19.5, 17.5, 0, false},
	{"Damascus", "SY", 33.5138, 36.2765, "Asia/Damascus", 19.5, 17.5, 0, false},
	{"Jerusalem", "PS", 31.7683, 35.2137, "Asia/Jerusalem", 19.5, 17.5, 0, false},
	{"Cairo", "EG", 30.0444, 31.2357, "Africa/Cairo", 19.5, 17.5, 0, false},
	{"Khartoum", "SD", 15.5007, 32.5599, "Africa/Khartoum", 18, 17, 0, false},
	{"Tunis", "TN", 36.8065, 10.1815, "Africa/Tunis", 18, 18, 0, false},
	{"Algiers", "DZ", 36.7538, 3.0588, "Africa/Algiers", 18, 17, 0, false},
	{"Casablanca", "MA", 33.5731, -7.5898, "Africa/Casablanca", 19, 17, 0, false},
	{"Istanbul", "TR", 41.0082, 28.9784, "Europe/Istanbul", 18, 17, 0, false},
	{"Karachi", "PK", 24.8607, 67.0011, "Asia/Karachi", 18, 18, 0, true},
	{"Dhaka", "BD", 23.8103, 90.4125, "Asia/Dhaka", 18, 18, 0, true},
	{"Jakarta", "ID", -6.2088, 106.8456, "Asia/Jakarta", 20, 18, 0, false},
	{"Kuala Lumpur", "MY", 3.1390, 101.6869, "Asia/Kuala_Lumpur", 18, 18, 0, false},
	{"Delhi", "", 28.6139, 77.2090, "Asia/Kolkata", 18, 18, 0, true},
	{"London", "", 51.5074, -0.1278, "Europe/London", 18, 17, 0, false},
	{"Paris", "", 48.8566, 2.3522, "Europe/Paris", 12, 12, 0, false},
	{"Berlin", "", 52.5200, 13.4050, "Europe/Berlin", 18, 17, 0, false},
	{"New York", "", 40.7128, -74.0060, "America/New_York", 15, 15, 0, false},
	{"Chicago", "", 41.8781, -87.6298, "America/Chicago", 15, 15, 0, false},
	{"Los Angeles", "", 34.0522, -118.2437, "America/Los_Angeles", 15, 15, 0, false},
	{"Toronto", "", 43.6532, -79.3832, "America/Toronto", 15, 15, 0, false},
	{"Sydney", "", -33.8688, 151.2093, "Australia/Sydney", 18, 17, 0, false},
}

// Zone is the time zone this computer is set to, such as Asia/Kuwait.
var Zone = func() string {
	l, _ := os.Readlink("/etc/localtime")
	_, z, _ := strings.Cut(l, "zoneinfo/")
	return z
}

// CityOf finds a city by name. Without one it is the first of this time zone, but only
// where most people pray; elsewhere the user has to ask for it.
func CityOf(name string) (City, bool) {
	z := Zone()
	for _, c := range Cities {
		if name == c.Name || name == "" && c.Zone == z && c.Country != "" {
			return c, true
		}
	}
	return City{}, false
}

type Prayer struct {
	Name string    `json:"name"`
	At   time.Time `json:"at"`
}

// Prayers are those of a day there.
func (c City) Prayers(day time.Time) []Prayer {
	loc, err := time.LoadLocation(c.Zone)
	if err != nil {
		loc = time.Local
	}
	day = day.In(loc)
	y, m, d := day.Date()
	noon := time.Date(y, m, d, 12, 0, 0, 0, loc)
	rad, deg := math.Pi/180, 180/math.Pi
	// The sun's declination and the equation of time, for the hour t of this day.
	sun := func(t float64) (decl, eq float64) {
		n := float64(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix())/86400 + 2440587.5 + t/24 - 2451545
		g, q := 357.529+.98560028*n, 280.459+.98564736*n
		l := q + 1.915*math.Sin(g*rad) + .020*math.Sin(2*g*rad)
		e := 23.439 - .00000036*n
		ra := math.Atan2(math.Cos(e*rad)*math.Sin(l*rad), math.Cos(l*rad)) * deg / 15
		eq = math.Mod(q/15-ra, 24)
		if eq > 12 {
			eq -= 24
		} else if eq < -12 {
			eq += 24
		}
		return math.Asin(math.Sin(e*rad)*math.Sin(l*rad)) * deg, eq
	}
	mid := func(t float64) float64 { _, eq := sun(t); return 12 - eq - c.Lon/15 } // in UTC
	// when the sun is alt degrees high, before (-1) or after (1) noon
	at := func(alt func(decl float64) float64, t, side float64) float64 {
		for range 3 {
			decl, _ := sun(t)
			x := (math.Sin(alt(decl)*rad) - math.Sin(c.Lat*rad)*math.Sin(decl*rad)) / (math.Cos(c.Lat*rad) * math.Cos(decl*rad))
			if x < -1 || x > 1 {
				return math.NaN()
			}
			t = mid(t) + side*math.Acos(x)*deg/15
		}
		return t
	}
	low := func(a float64) func(float64) float64 { return func(float64) float64 { return -a } }
	_, off := noon.Zone()
	base := 12 - float64(off)/3600
	rise, set := at(low(.833), base-6, -1), at(low(.833), base+6, 1)
	shadow := 1.0
	if c.HanafiShadow {
		shadow = 2
	}
	asr := at(func(decl float64) float64 {
		return math.Atan(1/(shadow+math.Tan(math.Abs(c.Lat-decl)*rad))) * deg
	}, base+3, 1)
	fajr, isha := at(low(c.Fajr), base-7, -1), set+c.IshaMinutes/60
	if c.IshaMinutes == 0 {
		isha = at(low(c.Isha), base+7, 1)
	}
	// Far north the sun may not sink that low: then a share of the night is used.
	night := 24 - (set - rise)
	if p := c.Fajr / 60 * night; math.IsNaN(fajr) || rise-fajr > p && c.Lat > 48 {
		fajr = rise - p
	}
	if p := c.Isha / 60 * night; c.IshaMinutes == 0 && (math.IsNaN(isha) || isha-set > p && c.Lat > 48) {
		isha = set + p
	}
	out := []Prayer{}
	for _, p := range []struct {
		n string
		t float64
	}{{"Fajr", fajr}, {"Sunrise", rise}, {"Dhuhr", mid(base) + 1.0/60}, {"Asr", asr}, {"Maghrib", set}, {"Isha", isha}} {
		if !math.IsNaN(p.t) {
			out = append(out, Prayer{p.n, time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Add(time.Duration(p.t * float64(time.Hour))).Round(time.Minute).In(loc)})
		}
	}
	return out
}
