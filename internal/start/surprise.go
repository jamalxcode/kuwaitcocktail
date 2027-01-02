package start

import (
	"math"
	"math/rand/v2"
	"slices"
)

// Find is something worth a look: a website, a tool, photographs or a fact. They come with
// the browser, so being surprised tells nobody anything until the user opens one.
type Find struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Text  string `json:"text"`
	URL   string `json:"url,omitempty"`
	Pic   string `json:"pic,omitempty"`

	about []string // groups and words it suits
}

func find(id, kind, title, text, url string, about ...string) Find {
	return Find{ID: id, Kind: kind, Title: title, Text: text, URL: url, about: about}
}

var Finds = append([]Find{
	{ID: "coast", Kind: "photos", Title: "Discover Kuwait’s coast", Text: "Beaches, islands and clear water, just beyond the city.", URL: "https://commons.wikimedia.org/wiki/Category:Coasts_of_Kuwait", Pic: "coast", about: []string{"kuwait", "Travel & maps", "travel"}},
	{ID: "towers", Kind: "fact", Title: "Kuwait Towers hold water", Text: "The largest of the three towers is a water tower as well as a place to eat with a view. They opened to the public in 1979.", URL: "https://en.wikipedia.org/wiki/Kuwait_Towers", Pic: "skyline", about: []string{"kuwait", "Travel & maps", "design"}},
},
	find("apod", "photos", "Astronomy Picture of the Day", "A new picture of the universe every day since 1995, explained by an astronomer.", "https://apod.nasa.gov/apod/", "space", "science", "Learn"),
	find("potd", "photos", "Picture of the day", "The photograph that Wikimedia Commons chose for today, free to use.", "https://commons.wikimedia.org/wiki/Commons:Picture_of_the_day", "photo", "Design"),
	find("earth", "photos", "Earth from above", "Satellite pictures of storms, deserts and cities, with the story behind each.", "https://earthobservatory.nasa.gov/", "space", "climate", "Travel & maps"),
	find("archive", "photos", "Old photographs, free to use", "Forgotten pictures, books and maps whose copyright has ended.", "https://publicdomainreview.org/", "history", "book", "Design"),
	find("rijks", "photos", "Walk through the Rijksmuseum", "Hundreds of thousands of works, close enough to see the brush strokes.", "https://www.rijksmuseum.nl/en/collection", "art", "Design"),
	find("radio", "website", "Radio from anywhere", "Turn a globe and hear what is on air in any city.", "https://radio.garden/", "music", "Entertainment", "Travel & maps"),
	find("neal", "website", "Small wonders of the web", "Playful pages about space, size and money. Start with the depth of the sea.", "https://neal.fun/", "game", "Entertainment"),
	find("windy", "website", "Watch the wind", "Wind, waves and storms moving over a live map of the world.", "https://www.windy.com/", "weather", "Travel & maps"),
	find("ships", "website", "Ships on the sea right now", "See which ships are crossing the Gulf, and where they are going.", "https://www.marinetraffic.com/", "shipping", "oil", "Finance", "Travel & maps"),
	find("flights", "website", "Planes above you right now", "Point at a plane on the map to see where it comes from.", "https://www.flightradar24.com/", "flight", "travel", "Travel & maps"),
	find("quanta", "website", "Science, told well", "Long and clear stories about mathematics, physics and life.", "https://www.quantamagazine.org/", "science", "math", "Learn"),
	find("pudding", "website", "Essays you can play with", "Questions about culture, answered with pictures that move as you read.", "https://pudding.cool/", "data", "music", "Design"),
	find("atlas", "website", "Strange places", "Hidden and unusual places around the world, described by people who went there.", "https://www.atlasobscura.com/", "travel", "history", "Travel & maps"),
	find("seats", "website", "Museums without the queue", "Thousands of museums and streets to walk through from your chair.", "https://artsandculture.google.com/", "art", "history", "Design"),
	find("gutenberg", "website", "A library with no fines", "More than 70,000 free books, from Sherlock Holmes to the classics.", "https://www.gutenberg.org/", "book", "Learn"),
	find("lichess", "website", "Free chess, no adverts", "Play, learn and solve puzzles. Run by a charity.", "https://lichess.org/", "game", "chess", "Entertainment"),
	find("world", "website", "The world in charts", "How health, energy and income have changed, with every number explained.", "https://ourworldindata.org/", "data", "economy", "Learn", "Finance"),
	find("excalidraw", "tool", "A whiteboard in a tab", "Draw a quick diagram that looks drawn by hand. No account needed.", "https://excalidraw.com/", "design", "Build", "Design"),
	find("photopea", "tool", "Edit photos in the browser", "Opens Photoshop files and works without installing anything.", "https://www.photopea.com/", "photo", "design", "Design"),
	find("squoosh", "tool", "Make pictures smaller", "Shrinks a picture in front of you. It stays on your computer.", "https://squoosh.app/", "photo", "Build", "Design"),
	find("regex", "tool", "Understand a regular expression", "Type one and see each part explained as you go.", "https://regex101.com/", "code", "developer", "Build"),
	find("caniuse", "tool", "Does it work in every browser?", "Check any web feature before you build on it.", "https://caniuse.com/", "code", "developer", "Build"),
	find("transform", "tool", "Turn one format into another", "JSON to code, pictures to components, and many more.", "https://transform.tools/", "code", "developer", "Build"),
	find("desmos", "tool", "Draw a formula", "A graph calculator that answers as you type.", "https://www.desmos.com/calculator", "math", "Learn"),
	find("temps", "tool", "A meeting across time zones", "Put cities side by side and find an hour that suits all.", "https://www.worldtimebuddy.com/", "work", "Mail & office", "Travel & maps"),
	find("pwned", "tool", "Was your email in a leak?", "Looks up known leaks. Worth doing once a year.", "https://haveibeenpwned.com/", "security", "privacy", "Tools"),
	find("arena", "tool", "Compare AIs without their names", "Two AIs answer, you choose the better one, then you learn who they were.", "https://lmarena.ai/", "ai", "model", "AI"),
	find("papers", "tool", "New papers on AI, each day", "What researchers published, sorted by what others found worth reading.", "https://huggingface.co/papers", "ai", "model", "AI"),
	find("honey", "fact", "Honey hardly ever spoils", "It holds too little water and too much acid for bacteria. Keep the lid on, because it draws water from the air.", "https://en.wikipedia.org/wiki/Honey", "food", "science"),
	find("venus", "fact", "A day on Venus is longer than its year", "It turns once in 243 Earth days and circles the sun in 225.", "https://en.wikipedia.org/wiki/Venus", "space", "science"),
	find("octopus", "fact", "An octopus has three hearts", "Two serve the gills and one the rest of the body. Its blood is blue, because it carries oxygen with copper.", "https://en.wikipedia.org/wiki/Octopus", "animal", "science"),
	find("dinar", "fact", "The highest-valued currency", "One Kuwaiti dinar buys more dollars than one unit of any other currency in circulation.", "https://en.wikipedia.org/wiki/Kuwaiti_dinar", "kuwait", "money", "oil", "Finance"),
	find("cleo", "fact", "Cleopatra is closer to us than to the pyramids", "She lived about 2,500 years after the Great Pyramid was built, and about 2,000 years before the Moon landing.", "https://en.wikipedia.org/wiki/Cleopatra", "history", "egypt", "Learn"),
	find("bug", "fact", "The bug that was a moth", "In 1947 engineers at Harvard taped a moth from a relay into the log book: the first actual case of a bug being found.", "https://en.wikipedia.org/wiki/Software_bug", "code", "developer", "Build"),
	find("algebra", "fact", "Algebra has an Arabic name", "It comes from al-jabr in the title of a book by al-Khwarizmi, written in Baghdad around 820. His own name gave us “algorithm”.", "https://en.wikipedia.org/wiki/Al-Khwarizmi", "math", "history", "Learn", "Build"),
	find("pearls", "fact", "Before oil there were pearls", "In the early 1900s hundreds of pearling boats sailed from Kuwait each summer.", "https://en.wikipedia.org/wiki/Pearl_hunting", "kuwait", "history", "oil"),
	find("banana", "fact", "Bananas are berries, strawberries are not", "A botanist’s berry grows from a single ovary and has its seeds inside.", "https://en.wikipedia.org/wiki/Berry_(botany)", "food", "science"),
	find("light", "fact", "Sunlight is older than it looks", "It needs about eight minutes to reach you, after many thousands of years on its way out of the sun’s core.", "https://en.wikipedia.org/wiki/Sunlight", "space", "science"),
)

// Surprise chooses one that suits what the user does, and not one seen lately.
func (u *Use) Surprise(mine bool) Find {
	words, groups := map[string]float64{}, map[string]float64{}
	if mine {
		for _, s := range u.Top(40) {
			groups[Kind(s.URL)] += s.Score
		}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if mine {
		words = u.interests()
	}
	if len(u.d.Found) >= len(Finds)*3/4 {
		u.d.Found = slices.Clone(u.d.Found[len(u.d.Found)/2:])
	}
	if len(u.d.Found) == 0 {
		u.d.Found = []string{Finds[0].ID}
		return Finds[0]
	}
	best, at := -1.0, Finds[0]
	for _, f := range Finds {
		if slices.Contains(u.d.Found, f.ID) {
			continue
		}
		v := 1.0
		for _, a := range f.about {
			v += math.Sqrt(words[a]) + math.Sqrt(groups[a])/2
		}
		if x := math.Pow(rand.Float64(), 1/v); x > best { // the better it suits, the likelier
			best, at = x, f
		}
	}
	u.d.Found = append(u.d.Found, at.ID)
	return at
}
