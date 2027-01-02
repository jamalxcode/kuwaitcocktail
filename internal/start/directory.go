package start

import (
	"sort"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Link is a website in the directory.
type Link struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Category is a shelf of the directory. News is the news topic its users care about.
type Category struct {
	Name  string `json:"name"`
	Sites []Link `json:"sites"`
	News  string `json:"-"`
}

func shelf(name, news string, l ...string) Category {
	c := Category{Name: name, News: news}
	for i := 0; i < len(l); i += 2 {
		c.Sites = append(c.Sites, Link{l[i], "https://" + l[i+1] + "/"})
	}
	return c
}

// Directory comes with the browser, so looking through it tells nobody anything.
var Directory = []Category{
	shelf("AI", "AI", "Claude", "claude.ai", "ChatGPT", "chatgpt.com", "Gemini", "gemini.google.com", "Perplexity", "www.perplexity.ai", "OpenRouter", "openrouter.ai", "Hugging Face", "huggingface.co", "Midjourney", "www.midjourney.com", "Suno", "suno.com", "ElevenLabs", "elevenlabs.io"),
	shelf("Build", "Building & startups", "GitHub", "github.com", "Stack Overflow", "stackoverflow.com", "MDN", "developer.mozilla.org", "Go", "go.dev", "Cloudflare", "www.cloudflare.com", "Vercel", "vercel.com", "Supabase", "supabase.com", "Product Hunt", "www.producthunt.com", "Hacker News", "news.ycombinator.com"),
	shelf("News", "World", "BBC", "www.bbc.com", "Al Jazeera", "www.aljazeera.com", "الجزيرة", "www.aljazeera.net", "Reuters", "www.reuters.com", "AP News", "apnews.com", "The Guardian", "www.theguardian.com", "Arab Times", "www.arabtimesonline.com", "Kuwait Times", "kuwaittimes.com"),
	shelf("Mail & office", "", "Gmail", "mail.google.com", "Outlook", "outlook.live.com", "iCloud", "www.icloud.com", "Proton", "proton.me", "Google Docs", "docs.google.com", "Microsoft 365", "www.microsoft365.com", "Notion", "www.notion.com", "Calendar", "calendar.google.com"),
	shelf("Social", "", "YouTube", "www.youtube.com", "X", "x.com", "Instagram", "www.instagram.com", "Reddit", "www.reddit.com", "LinkedIn", "www.linkedin.com", "WhatsApp", "web.whatsapp.com", "TikTok", "www.tiktok.com", "Threads", "www.threads.com"),
	shelf("Entertainment", "", "Netflix", "www.netflix.com", "Shahid", "shahid.mbc.net", "Disney+", "www.disneyplus.com", "Prime Video", "www.primevideo.com", "Spotify", "open.spotify.com", "Apple Music", "music.apple.com", "Anghami", "www.anghami.com", "Internet Archive", "archive.org"),
	shelf("Shopping", "Business", "Amazon", "www.amazon.com", "noon", "www.noon.com", "Ubuy Kuwait", "www.ubuy.com.kw", "X-cite", "www.xcite.com", "eBay", "www.ebay.com", "AliExpress", "www.aliexpress.com", "IKEA", "www.ikea.com", "Etsy", "www.etsy.com"),
	shelf("Design", "", "Figma", "www.figma.com", "Canva", "www.canva.com", "Dribbble", "dribbble.com", "Behance", "www.behance.net", "Pinterest", "www.pinterest.com", "Unsplash", "unsplash.com", "Google Fonts", "fonts.google.com", "Coolors", "coolors.co"),
	shelf("Learn", "Science", "Wikipedia", "www.wikipedia.org", "Khan Academy", "www.khanacademy.org", "Coursera", "www.coursera.org", "MIT OpenCourseWare", "ocw.mit.edu", "TED", "www.ted.com", "Duolingo", "www.duolingo.com", "Wolfram Alpha", "www.wolframalpha.com", "Google Scholar", "scholar.google.com"),
	shelf("Travel & maps", "", "Google Maps", "maps.google.com", "Kuwait Airways", "www.kuwaitairways.com", "Jazeera Airways", "www.jazeeraairways.com", "Booking", "www.booking.com", "Airbnb", "www.airbnb.com", "Skyscanner", "www.skyscanner.com", "Tripadvisor", "www.tripadvisor.com", "Windy", "www.windy.com"),
	shelf("Finance", "Business", "Yahoo Finance", "finance.yahoo.com", "Boursa Kuwait", "www.boursakuwait.com.kw", "TradingView", "www.tradingview.com", "Bloomberg", "www.bloomberg.com", "XE", "www.xe.com", "CoinMarketCap", "coinmarketcap.com"),
	shelf("Tools", "Technology", "Google Translate", "translate.google.com", "DeepL", "www.deepl.com", "Speedtest", "www.speedtest.net", "VirusTotal", "www.virustotal.com", "Have I Been Pwned", "haveibeenpwned.com", "remove.bg", "www.remove.bg", "Down for everyone", "downforeveryoneorjustme.com"),
}

// Shelves returns the directory with what the user uses first.
func (u *Use) Shelves() []Category {
	top := map[string]float64{}
	for _, s := range u.Top(maxSites) {
		top[privacy.Site(s.URL)] = s.Score
	}
	used := func(l Link) float64 { return top[privacy.Site(l.URL)] }
	out, sum := make([]Category, len(Directory)), map[string]float64{}
	for i, c := range Directory {
		c.Sites = append([]Link{}, c.Sites...)
		for _, l := range c.Sites {
			sum[c.Name] += used(l)
		}
		sort.SliceStable(c.Sites, func(i, j int) bool { return used(c.Sites[i]) > used(c.Sites[j]) })
		out[i] = c
	}
	sort.SliceStable(out, func(i, j int) bool { return sum[out[i].Name] > sum[out[j].Name] })
	return out
}
