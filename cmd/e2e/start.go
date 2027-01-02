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
	host.EvalUI("post('start', { on: true })")
	got := ""
	for range 40 {
		if time.Sleep(100 * time.Millisecond); strings.Contains(got, "metro") {
			break
		}
		got = peek("$('#newsc').innerText")
	}
	check(strings.Contains(got, "metro line") && strings.Contains(got, "The Paper"), "headlines arrive on the start page", got)
	check(peek("$('#newsc img')?.outerHTML || 'none'") == "none", "nothing in a headline is run")
	host.EvalUI("moreKinds2 = true; drawStart()")
	time.Sleep(200 * time.Millisecond)
	got = peek("$('#kindsc').innerText + $('#most').innerText")
	check(strings.Contains(got, "Arab Times") && strings.Contains(got, "YouTube") && strings.Contains(got, "OpenRouter"), "the directory and the first shortcuts are there", len(got))
	host.EvalUI("moreKinds2 = false; drawStart()")
	got = peek("$('#hi').innerText + ' | ' + $('#when').innerText")
	check(strings.HasPrefix(got, "Good ") && !strings.Contains(strings.Split(got, "|")[0], ",") && strings.Contains(got, "Show weather"), "it greets without a name, and weather waits to be asked for", got)
	check(peek("$('#marketc').innerText.includes('Show prices') && !$('.quotes') && $('#todayc').innerText.includes('Show today')") == "true", "prices and appointments wait too")
	host.EvalUI("$('#notec textarea').value = 'Buy limes'; $('#notec textarea').dispatchEvent(new Event('input'))")
	time.Sleep(900 * time.Millisecond)
	host.EvalUI("begun = null; post('start')")
	time.Sleep(300 * time.Millisecond)
	check(peek("$('#notec textarea').value + begun.note") == "Buy limesBuy limes", "the note is kept")
	// Pages on this Mac are never learned from, so a look at a page in use needs a sample.
	host.EvalUI(`kc.start({ ...begun, words: ['metro', 'agent', 'startup'], top: [['GitHub', 'github.com'], ['YouTube', 'www.youtube.com'], ['Al Jazeera', 'www.aljazeera.com'], ['Claude', 'claude.ai'], ['noon', 'www.noon.com'], ['Figma', 'www.figma.com'], ['Wikipedia', 'www.wikipedia.org']].map(([title, h]) => ({ title, url: 'https://' + h + '/' })), stories: begun.stories.map((s, i) => i ? s : { ...s, why: 'metro' }) })`)
	time.Sleep(300 * time.Millisecond)
	shot(host, 0, out+"/home.jpg")
	// Arranging: a shelf, a pin and the order of the cards.
	host.EvalUI("post('startOwn', { value: { name: 'Work', sites: [{ name: 'Repo', url: 'https://github.com/' }, { name: 'bad', url: 'javascript:1' }] } }); post('startPin', { text: 'https://www.kuna.net.kw/', on: true, value: { Name: 'KUNA' } }); save({ city: 'Kuwait City' }); post('start')")
	time.Sleep(600 * time.Millisecond)
	got = peek("$('#most').innerText + document.querySelectorAll('[data-own=Work] .links button').length + $('#prayc').innerText.includes('Maghrib')")
	check(strings.Contains(got, "KUNA") && strings.HasSuffix(got, "1true"), "a pin, a shelf and prayer times arrive", got)
	widgets(host, peek, out)
	host.EvalUI("askBrief({})")
	time.Sleep(600 * time.Millisecond)
	got = peek("$('.brief').innerText")
	check(strings.Contains(got, "are sent through OpenRouter"), "a brief says what it sends and costs first", got)
	shot(host, 0, out+"/home-brief-ask.jpg")
	host.EvalUI("$('.brief .pri').click()")
	time.Sleep(1200 * time.Millisecond)
	got = peek("$('.brief').innerText + $('.brief a')?.dataset.u")
	check(strings.Contains(got, "second metro line opens") && strings.Contains(got, "https://paper.example/"), "and links to the stories", got)
	shot(host, 0, out+"/home-arranged.jpg")
	host.EvalUI("$('#tune').click()")
	time.Sleep(300 * time.Millisecond)
	got = peek("$('#pop').innerText")
	check(strings.Contains(got, "Weather") && strings.Contains(got, "Colours follow") && strings.Contains(got, "Questions go to"), "everything it does by itself can be turned off", got)
	shot(host, 0, out+"/home-tune.jpg")
	host.EvalUI("closeMenu(); topics($('#newsc .dots'))")
	time.Sleep(300 * time.Millisecond)
	got = peek("$('#pop').innerText + [...$('#pop').querySelectorAll('input')].at(-1).placeholder")
	check(strings.Contains(got, "World") && strings.Contains(got, "Add a feed"), "topics and feeds can be chosen", got)
	host.EvalUI("closeMenu()")
	time.Sleep(200 * time.Millisecond)
}

// drag moves the pointer from the middle of one element by some points.
func drag(host platform.Host, from string, dx, dy int) {
	host.EvalUI(fmt.Sprintf(`{ const e = %s, r = e.getBoundingClientRect(), x = r.left + Math.min(r.width / 2, 120), y = r.top + r.height / 2, go = (t, k, a, b) => t.dispatchEvent(new PointerEvent(k, { bubbles: true, cancelable: true, button: 0, clientX: a, clientY: b })); go(e, 'pointerdown', x, y); for (let i = 1; i <= 8; i++) go(window, 'pointermove', x + %d * i / 8, y + %d * i / 8); window.letGo = () => go(window, 'pointerup', x + %d, y + %d); }`, from, dx, dy, dx, dy))
}

// widgets checks moving, sizing, folding and hiding, the four layouts, the lock, and what
// comes from outside once it is turned on.
func widgets(host platform.Host, peek func(string) string, out string) {
	wait := func(ms int) { time.Sleep(time.Duration(ms) * time.Millisecond) }
	host.EvalUI("window.hadSide = sideOpen; toggleSide(false)") // room for three columns
	wait(400)
	defer host.EvalUI("toggleSide(hadSide)")
	if peek("$('#cards').cols.n") != "3" {
		check(false, "the test window shows three columns", peek("$('#cards').clientWidth"))
	}
	over := "(() => { const l = [...document.querySelectorAll('.sheet')].filter(c => !c.hidden).map(c => c.getBoundingClientRect()); return l.some((a, i) => l.some((b, j) => i < j && a.left < b.right - 2 && b.left < a.right - 2 && a.top < b.bottom - 2 && b.top < a.bottom - 2)) })()"
	wait(300)
	check(peek(over) == "false", "no widget covers another")
	// Widgets glide to their places, which takes longer on a busy Mac.
	apart := func() bool {
		for i := 0; i < 20; i++ {
			if peek(over) == "false" {
				return true
			}
			wait(100)
		}
		return false
	}
	where := "(id => { const p = at3(id); return [p.col, p.wide, p.high > 0, !!p.fold, !!p.off].join() })"
	drag(host, "$('#notec h2')", 420, 30)
	wait(250)
	shot(host, 0, out+"/home-drag.jpg")
	host.EvalUI("letGo()")
	wait(500)
	check(peek(where+"('note')") == "2,1,false,false,false" && apart(), "a widget is dragged to another column", peek(where+"('note')"))
	host.EvalUI("begun = null; post('start')")
	wait(400)
	check(peek(where+"('note')") == "2,1,false,false,false", "and stays there")
	drag(host, "$('#aic .grip')", 380, 90)
	host.EvalUI("letGo()")
	wait(500)
	check(peek(where+"('ai')") == "1,2,true,false,false" && apart(), "a widget is resized by its corner", peek(where+"('ai')"))
	host.EvalUI("$('#aic').scrollIntoView({ block: 'end' }); widgetMenu('ai', $('#aic .dots'))")
	wait(250)
	got := peek("$('#pop').innerText")
	check(strings.Contains(got, "Move up") && strings.Contains(got, "Narrower") && strings.Contains(got, "Collapse") && strings.Contains(got, "Lock this layout"), "the menu does what the pointer does", got)
	shot(host, 0, out+"/home-widget-menu.jpg")
	host.EvalUI("closeMenu(); change('today', { fold: true }); change('explore', { off: true })")
	wait(300)
	check(peek("$('#todayc .in').checkVisibility() + ' ' + $('#explorec').checkVisibility()") == "false false", "widgets collapse and hide")
	host.EvalUI("post('startLayout', { text: 'Minimal' })")
	wait(400)
	got = peek("places.filter(p => !p.off && WIDGETS[p.id]).map(p => p.id).join() + ' ' + $('#notec textarea').value")
	check(got == "today,note,cont Buy limes", "another layout holds the same things", got)
	shot(host, 0, out+"/home-minimal.jpg")
	host.EvalUI("post('startLayout', { text: 'Custom' })")
	wait(400)
	got = peek(where + "('note') + ' ' + " + where + "('explore')")
	check(strings.HasPrefix(got, "2,1,") && strings.HasSuffix(got, "true"), "and the first one is as it was left", got)
	host.EvalUI("lockLayout(true)")
	wait(200)
	drag(host, "$('#notec h2')", -420, 0)
	host.EvalUI("letGo()")
	wait(300)
	check(peek(where+"('note')") == "2,1,false,false,false", "a locked layout does not move")
	host.EvalUI("lockLayout(false); post('startPlan', { text: 'Custom', value: null })")
	wait(300)

	// The list for today.
	host.EvalUI("taskIn.value = 'Review project updates'; taskIn.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' })); post('startTask', { text: 'Plan the weekend' })")
	wait(300)
	host.EvalUI("$('#todayc input[type=checkbox]').click()")
	wait(300)
	got = peek("$('#todayc').innerText + document.querySelectorAll('.task.did').length + $('#soon').innerText")
	check(strings.Contains(got, "Plan the weekend") && strings.Contains(got, "11 thing to do today"), "things to do are added and ticked off", got)

	// Weather and prices, from this Mac.
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/v1") {
			fmt.Fprint(w, `{"current":{"temperature_2m":17.2,"weather_code":2,"is_day":1},"daily":{"temperature_2m_max":[21],"temperature_2m_min":[9]}}`)
			return
		}
		p, was := 78.32, 78.6
		if strings.Contains(r.URL.Path, "GC=F") {
			p, was = 4046.9, 4020.2
		}
		fmt.Fprintf(w, `{"chart":{"result":[{"meta":{"currency":"USD","shortName":"X","regularMarketPrice":%g,"chartPreviousClose":%g,"regularMarketTime":%d},"indicators":{"quote":[{"close":[%g,%g,%g,%g,%g]}]}}]}}`, p, was, time.Now().Unix(), was, was*1.002, was*.999, (p+was)/2, p)
	}))
	defer s.Close()
	a, b := start.WeatherHost, start.PriceHost
	start.WeatherHost, start.PriceHost = s.URL, s.URL
	defer func() { start.WeatherHost, start.PriceHost = a, b }()
	host.EvalUI("turnOn('weather')")
	wait(500)
	host.EvalUI("turnOn('market')")
	wait(700)
	got = peek("$('#when').innerText + $('.quotes')?.innerText")
	check(strings.Contains(got, "17°C") && strings.Contains(got, "Brent oil") && strings.Contains(got, "78.32") && strings.Contains(got, "−0.36%"), "weather and prices come once they are turned on", got)
	host.EvalUI("$('#explorec .pri').click(); window.find1 = begun.find.id")
	wait(300)
	check(peek("begun.find.id !== find1") == "true", "a surprise is followed by another")

	// One bar for everything.
	kind := func(t string) string {
		host.EvalUI(fmt.Sprintf("$('#hform input').value = %q; homeSug()", t))
		wait(80)
		return peek("$('#sug button').innerText")
	}
	one, two, three := kind("example.com/a"), kind("best pot for tea"), kind("why is the sky blue")
	check(strings.HasPrefix(one, "Open example.com/a") && strings.HasPrefix(two, "Search the web") && strings.HasPrefix(three, "Ask the AI"), "the bar tells addresses, searches and questions apart", one, two, three)
	shot(host, 0, out+"/home-search.jpg")
	host.EvalUI("$('#hform input').value = ''; closeSug()")
	for _, h := range []struct {
		name string
		at   string
	}{{"morning", "7:30"}, {"noon", "13:00"}, {"evening", "19:30"}} {
		host.EvalUI("$('#toast').hidden = true; $('#page').scrollTop = 0; drawHello(new Date('2027-01-02T" + strings.Repeat("0", 5-len(h.at)) + h.at + "'))")
		wait(150)
		shot(host, 0, out+"/home-"+h.name+".jpg")
	}
	host.EvalUI("$('#page').scrollTop = 500")
	wait(150)
	shot(host, 0, out+"/home-lower.jpg")
	host.EvalUI("document.documentElement.style.colorScheme = 'dark'; drawHello(new Date('2027-01-02T21:10')); $('#page').scrollTop = 0")
	wait(200)
	shot(host, 0, out+"/home-dark.jpg")
	host.EvalUI("$('#page').scrollTop = 900")
	wait(150)
	shot(host, 0, out+"/home-dark-lower.jpg")
	host.EvalUI("document.documentElement.style.colorScheme = 'light'; $('#page').scrollTop = 0; toggleSide(true)")
	wait(500)
	shot(host, 0, out+"/home-beside.jpg")
	check(peek("$('#cards').cols.n") == "2" && apart(), "two columns fit beside the assistant", peek("$('#cards').cols.n + ' ' + "+over))
	host.EvalUI("document.documentElement.style.colorScheme = ''; toggleSide(false); drawHello(new Date('2027-01-02T19:30'))")
	wait(300)
	check(peek("$('#hi').innerText") == "Good evening", "the greeting follows the hour")
}
