package start

import (
	"encoding/json"
	"time"
)

// keptStory is a story with what the page does not need to know.
type keptStory struct {
	Story
	Feed  string   `json:"feed"`
	About string   `json:"about,omitempty"`
	Geo   []string `json:"geo,omitempty"`
	Minor bool     `json:"minor,omitempty"`
	Pic   string   `json:"pic,omitempty"`
}

type keptNews struct {
	At  time.Time   `json:"at"`
	All []keptStory `json:"all"`
}

const keepNews = 3 * 24 * time.Hour

// Pack makes the headlines ready to be put away, so that the next start has something to
// show at once.
func Pack(all []Story, at time.Time) string {
	k := keptNews{At: at}
	for _, s := range all[:min(len(all), 600)] {
		k.All = append(k.All, keptStory{s, s.Feed, s.about, s.geo, s.minor, s.pic})
	}
	b, _ := json.Marshal(k)
	return string(b)
}

// Unpack brings them back, unless they are too old to be news.
func Unpack(raw string, now time.Time) (all []Story, at time.Time) {
	var k keptNews
	if raw == "" || json.Unmarshal([]byte(raw), &k) != nil || now.Sub(k.At).Abs() > keepNews {
		return nil, time.Time{}
	}
	for _, s := range k.All {
		x := s.Story
		x.Feed, x.about, x.geo, x.minor, x.pic = s.Feed, s.About, s.Geo, s.Minor, s.Pic
		all = append(all, x)
	}
	return all, k.At
}
