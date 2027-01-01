package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/browser"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/start"
)

// startPage checks the page that local home shows, with a publisher on this Mac.
func startPage(host platform.Host, app *browser.App, peek func(string) string, out string) {
	was := start.Feeds
	defer func() { start.Feeds = was }()
	titles := []string{"Kuwait opens a second metro line", "Small teams ship faster with agents", "A telescope finds water on a distant moon", "The new chip that sips power", "Gulf clubs draw in the cup final", "<img src=x onerror=alert(1)> & friends"}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "<rss>")
		for i, t := range titles {
			fmt.Fprintf(w, "<item><title><![CDATA[%s]]></title><link>https://paper.example/%d</link><pubDate>%s</pubDate></item>", t, i, time.Now().Add(-time.Duration(i)*time.Hour).Format(time.RFC1123Z))
		}
		fmt.Fprint(w, "</rss>")
	}))
	defer s.Close()
	start.Feeds = []start.Feed{{Topic: "World", Name: "The Paper", URL: s.URL}}
	host.EvalUI("$('#newsc .btn').click()")
	got := ""
	for range 40 {
		if time.Sleep(100 * time.Millisecond); strings.Contains(got, "metro") {
			break
		}
		got = peek("$('#newsc').innerText")
	}
	check(strings.Contains(got, "metro line") && strings.Contains(got, "The Paper"), "headlines arrive on the start page", got)
	check(peek("$('#newsc img')?.outerHTML || 'none'") == "none", "nothing in a headline is run")
	got = peek("$('#cards').innerText")
	check(strings.Contains(got, "OpenRouter") && strings.Contains(got, "Arab Times"), "the directory is there", len(got))
	host.EvalUI("$('#notec textarea').value = 'Buy limes'; $('#notec textarea').dispatchEvent(new Event('input'))")
	time.Sleep(900 * time.Millisecond)
	host.EvalUI("begun = null; post('start')")
	time.Sleep(300 * time.Millisecond)
	check(peek("$('#notec textarea').value + begun.note") == "Buy limesBuy limes", "the note is kept")
	// Pages on this Mac are never learned from, so a look at a page in use needs a sample.
	host.EvalUI(`kc.start({ ...begun, words: ['metro', 'agent', 'startup'], top: [['GitHub', 'github.com'], ['YouTube', 'www.youtube.com'], ['Al Jazeera', 'www.aljazeera.com'], ['Claude', 'claude.ai'], ['noon', 'www.noon.com'], ['Figma', 'www.figma.com'], ['Wikipedia', 'www.wikipedia.org']].map(([title, h]) => ({ title, url: 'https://' + h + '/' })), stories: begun.stories.map((s, i) => i ? s : { ...s, why: 'metro' }) })`)
	time.Sleep(300 * time.Millisecond)
	shot(host, 0, out+"/home.jpg")
	host.EvalUI("$('#tune').click()")
	time.Sleep(300 * time.Millisecond)
	got = peek("$('#pop').innerText")
	check(strings.Contains(got, "Directory") && strings.Contains(got, "World") && peek("$('#pop input').placeholder.slice(0, 10)") == "Add a feed", "its parts and topics can be chosen", got)
	shot(host, 0, out+"/home-tune.jpg")
	host.EvalUI("[...$('#pop').querySelectorAll('button')].find(b => b.textContent === 'Directory').click()")
	time.Sleep(600 * time.Millisecond)
	check(peek("$('#cards').querySelectorAll('.shelf').length + ' left'") == "0 left", "a part that is not wanted goes away")
	host.EvalUI("closeMenu(); save({ startOff: { shelves: false } }); post('start')")
	time.Sleep(200 * time.Millisecond)
}
