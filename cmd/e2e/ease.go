package main

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

// paras are different each time, because the reader leaves out repeated lines.
func paras(n int, text string) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "<p>%d. %s</p>", i+1, text)
	}
	return b.String()
}

var long = paras(14, "The old harbour was the heart of the town, and this is the story of the people who worked there and of what they built with their hands.")

var easePages = map[string]string{
	"/logo": `<!doctype html><title>Logo</title><link rel=icon href="/fav.png"><header><a href="/"><svg width=40 height=40 viewBox="0 0 10 10"><circle cx=5 cy=5 r=5 fill="#0a7"/></svg></a></header><p>A page with a logo</p>`,
	"/file": `<!doctype html><title>File</title><link rel=icon href="/fav.png"><p>A page with an icon file</p>`,
	"/es":   `<!doctype html><html lang="en"><title>El puerto</title><article>` + paras(10, "El puerto era el corazón de la ciudad, y los hombres que trabajaban en las barcas salían por la mañana con una sonrisa para buscar las perlas.") + `</article>`,
	"/wall": `<!doctype html><title>The harbour</title><script type="application/ld+json">{"@type":"NewsArticle","isAccessibleForFree":false}</script><article>` + long + `</article><div class="paywall" style="padding:40px">Subscribe to continue reading</div>`,
	"/shut": `<!doctype html><title>Closed</title><style>body{-webkit-user-select:none;user-select:none;font:20px/1.6 serif}</style><article>` + long + `</article>`,
	"/shop": `<!doctype html><title>Brass coffee pot</title><script type="application/ld+json">{"@context":"https://schema.org","@type":"Product","name":"Brass coffee pot"}</script><h1>Brass coffee pot</h1><p>12.500 KD</p>`,
	"/form": `<!doctype html><title>Permit</title><style>input,select{font-size:18px;margin:6px;display:block}</style><form><label>Name <input name=name value="Old name"></label><label>Street <input name=street></label><label>Block <input name=block></label><label>Area <select name=area><option>Salmiya<option>Hawalli</select></label></form>`,
	"/read": `<!doctype html><title>Harbour story</title><style>body{font:22px/1.7 serif;margin:60px}</style><article><h1>Harbour story</h1>` + long + `</article>`,
}

// easeChecks covers what makes the browser easier to use: calmer bars, offers that fit the
// page, one box for everything, a short list of AIs, undo, the tab menu, looks and tips.
func easeChecks(r *rig) {
	peek, eval, ui := r.peek, r.host.EvalUI, r.ui
	wait := func(ms int) { time.Sleep(time.Duration(ms) * time.Millisecond) }
	pic := func(name string) { shot(r.host, 0, r.out+"/ease-"+name+".jpg") }
	until := func(js string) bool {
		for range 60 {
			if peek("!!("+js+")") == "true" {
				return true
			}
			wait(60)
		}
		return false
	}
	var iconAsks atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if strings.HasSuffix(q.URL.Path, ".png") || strings.HasSuffix(q.URL.Path, ".ico") {
			iconAsks.Add(1)
			m := image.NewRGBA(image.Rect(0, 0, 32, 32))
			draw.Draw(m, m.Bounds(), image.NewUniform(color.RGBA{220, 30, 30, 255}), image.Point{}, draw.Src)
			png.Encode(w, m)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, easePages[q.URL.Path])
	}))
	defer srv.Close()
	b, old, first := r.app.Agent.Browser, map[int]bool{}, r.front().ID
	for _, t := range b.Tabs() {
		old[t.ID] = true
	}
	defer func() {
		for _, t := range b.Tabs() {
			if !old[t.ID] {
				ui("close", "tab", t.ID)
			}
		}
		b.Activate(first)
		wait(200)
	}()
	open := func(p string) { ui("go", "text", srv.URL+p); wait(500) }

	// Bars.
	eval("closePanels(); toggleSide(true); clearChat()")
	r.app.Book.Clear()
	ui("new")
	check(until("$('#marks').hidden"), "the bookmark bar waits for a bookmark")
	got := peek("[...$('#tools').querySelectorAll('.ib:not([hidden]) span')].map(s => s.textContent).join() + ' ' + !!$('#tools [data-tool=trash]')")
	check(got == "Find,Smaller,Larger,Save,Float,Translate,Print,Summarize,Notes,Terminal,Remote,Window,Telegram,Downloads,Reopen,Ledger,More,Update false", "tools have names, and erasing is not among them", got)
	got = peek("[...$('#tools').querySelectorAll('.ib:not([hidden])')].filter(b => b.scrollWidth > b.clientWidth + 1 || b.querySelector('span').scrollWidth > b.querySelector('span').clientWidth).map(b => b.textContent).join()")
	check(got == "", "and the names fit", got)
	pic("start")
	eval("$('#tools').dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 30, clientY: 300 }))")
	wait(150)
	pic("bar-menu")
	got = peek("$('#pop').innerText")
	check(strings.Contains(got, "Tabs at the top") && strings.Contains(got, "Tools on the right") && strings.Contains(got, "Hide the names"), "right-click arranges the bars", got)
	eval("[...document.querySelectorAll('#pop button')].find(b => b.textContent.startsWith('Hide the names')).click()")
	check(until("!$('#tools').classList.contains('names')"), "names can be hidden")
	eval("save({ barLabels: true })")
	eval("used('arch'); used('arch')")
	was := peek("$('#tools [data-tool=arch]').hidden")
	eval("used('arch')")
	check(was == "true" && until("!$('#tools [data-tool=arch]').hidden") && strings.Contains(peek("$('#toast').textContent"), "now in the tools bar"), "a tool used three times joins the bar", was)
	pic("joined")
	eval("$('#toast button').click()")
	check(until("$('#tools [data-tool=arch]').hidden && S.tools.arch === -1"), "unless the user says no")
	eval("$('#viewb').click()")
	wait(150)
	pic("views")
	got = peek("[...document.querySelectorAll('.looks button')].map(b => b.textContent).join()")
	check(got == "One tab,Grid,Columns,Rows,One large", "one button shows the ways to arrange tabs", got)
	eval("closeMenu()")

	// What is offered depends on the page.
	check(strings.HasPrefix(peek("$('#empty').innerText"), "What should we do?\nFind the best price for…"), "an empty tab suggests where to begin", peek("$('#empty').innerText"))
	eval("[...document.querySelectorAll('#empty button')][0].click()")
	check(peek("ta.value") == "Find the best price for ", "and lets the user finish the sentence", peek("ta.value"))
	eval("ta.value = ''; ta.oninput()")
	open("/es")
	check(until("$('#offer').textContent === 'Translate' && !$('#offer').hidden"), "a page in Spanish offers a translation", peek("JSON.stringify(cur())"))
	check(strings.Contains(peek("$('#offer').title + $('#empty').innerText"), "Spanish. Click") && strings.Contains(peek("$('#empty').innerText"), "Translate this page"), "and says why", peek("$('#offer').title"))
	pic("translate")
	eval("$('#offer').dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }))")
	wait(100)
	eval("[...document.querySelectorAll('#pop button')].at(-1).click()")
	check(until("S.noTranslate?.es && $('#offer').hidden"), "never again, if the user wants")
	open("/read")
	check(until("cur().page === 'article'") && peek("$('#offer').hidden + cur().tongue") == "true", "an English article offers nothing", peek("JSON.stringify(cur())"))
	// Menus stand next to the button they came from, and point at it.
	const beside = `(b => { const m = [...document.querySelectorAll('#pop,#bm')].find(m => !m.hidden)?.getBoundingClientRect(), t = $('#tail'), k = t.getBoundingClientRect(), x = k.left + k.width / 2, y = k.top + k.height / 2;
		if (!m) return 'no menu'; const far = Math.max(b.left - m.right, m.left - b.right, b.top - m.bottom, m.top - b.bottom), on = t.className === 'up' || t.className === 'down' ? x >= b.left && x <= b.right : y >= b.top && y <= b.bottom;
		return far > 0 && far <= 13 && on && m.left >= 0 && m.top >= 0 && m.right <= innerWidth && m.bottom <= innerHeight && !t.hidden ? 'yes ' + t.className : JSON.stringify([far, t.className, x, y, b, m]); })($('%s').getBoundingClientRect())`
	for _, m := range [][3]string{{"views", "#viewb", "$('#viewb').click()"}, {"more", "#moreb", "moreTools()"}, {"bookmark", "#star", "openMenu()"}, {"home", "#webb", "$('#webb').dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }))"}} {
		eval(m[2])
		wait(150)
		got = peek(fmt.Sprintf(beside, m[1]))
		check(strings.HasPrefix(got, "yes") && peek("$('"+m[1]+"').classList.contains('held')") == "true", "the "+m[0]+" menu is next to its button", got)
		pic("near-" + m[0])
		eval("closeMenu()")
	}
	check(peek("$('#tail').hidden && !document.querySelector('.held')") == "true", "and nothing is left behind when it closes")
	eval("post('arrange', { text: 'cols' })")
	eval("post('new')")
	if until("document.body.classList.contains('split')") {
		eval("document.documentElement.style.colorScheme = 'dark'; $('#viewb').click()")
		wait(300)
		got = peek(fmt.Sprintf(beside, "#viewb"))
		check(strings.HasPrefix(got, "yes"), "also with tabs side by side", got)
		pic("near-split")
		eval("document.documentElement.style.colorScheme = ''; closeMenu()")
	} else {
		check(false, "tabs side by side", peek("JSON.stringify(panes)"))
	}
	eval("post('arrange', { text: 'one' })")
	eval("post('close', { tab: active })")
	until("!document.body.classList.contains('split') && cur().page === 'article'")
	check(strings.HasPrefix(peek("$('#empty').innerText"), "About this article"), "the assistant knows an article", peek("$('#empty').innerText"))
	open("/shop")
	check(until("$('#empty').innerText.startsWith('Thinking of buying this?')"), "and a shop", peek("$('#empty').innerText"))
	pic("shop")
	open("/wall")
	check(until("$('#offer').textContent === 'Archived copy'"), "a paywall offers an archived copy", peek("JSON.stringify(cur())"))
	pic("wall")
	ui("go", "text", strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)+"/shut") // another test allowed copying on the other name
	wait(600)
	id := r.front().ID
	check(until("cur().page === 'article'") && peek("cur().locked") == "false", "a closed page looks like any other at first")
	b.Mouse(id, 300, 200, 1)
	b.Key(id, "a", []string{"cmd"})
	check(until("$('#offer').textContent === 'Allow copying'"), "until the user tries to select", peek("JSON.stringify(cur())"))
	eval("$('#offer').click()")
	check(until("!cur().locked && $('#offer').hidden"), "then copying can be allowed")

	// Selected text.
	open("/read")
	until("cur().page === 'article'")
	id = r.front().ID
	b.Mouse(id, 180, 230, 2)
	check(until("bubFor === 'sel' && $('#bub').innerText.includes('Explain')"), "selecting shows a small bubble", peek("bubFor"))
	pic("bubble")
	got = peek("(() => { const b = $('#bub').getBoundingClientRect(), p = $('#page').getBoundingClientRect(); return b.left >= p.left && b.right <= p.right && b.top >= p.top && b.bottom <= p.bottom; })()")
	check(got == "true", "inside the page", got)
	b.Mouse(id, 500, 420, 1)
	check(until("bubFor === ''"), "and goes away again", peek("bubFor"))

	// One box for everything.
	tries := `["Make a picture of this page", "draw a cat on a boat", "please create a short funny video about tea", "Make me a song about the sea", "Read this page aloud", "read aloud: good morning", "ارسم قطة على قارب", "اقرأ الصفحة بصوت عال", "make a list of video sites", "how do I make a video?", "draw a conclusion from this", "Create a table of image sizes", "read this article and tell me the risks", "اقرأ الصفحة ولخصها", "Design a better schedule", "Write a song review"].map(t => { const w = wants(t); return w ? w.kind + (w.page ? '*' : '') : '-'; }).join()`
	got = peek(tries)
	check(got == "image*,image,video,music,speech*,speech,image,speech*,-,-,-,-,-,-,-,-", "requests find the right kind of AI", got)
	eval("send('Draw a cat on a boat')")
	check(until("spec?.kind === 'image' && $('#form textarea').value === 'Draw a cat on a boat'"), "asking for a picture opens its form", peek("spec?.id + toast.innerText"))
	until("/^Cost: (?!working)/.test($('#est').textContent)")
	pic("one-box")
	eval("closeForm(); clearChat(); send('Make a picture of this page')")
	check(until("$('#form textarea')?.value.includes('harbour')") || peek("!!$('#form .page .btn.pri')") == "true", "and of the page", peek("$('#form .page')?.innerText"))
	pic("one-box-page")
	eval("closeForm()")

	// The list of AIs.
	eval("openPicker('')")
	until("models && $('.four')")
	wait(200)
	pic("four")
	got = peek("[...document.querySelectorAll('.four .m')].map(b => b.firstChild.textContent).join() + ' ' + [...document.querySelectorAll('#ktabs button')].map(b => b.textContent).join()")
	check(got == "Automatic,Fast,Smartest,Private on this Mac Text,Images,Video,Speech,Music,Transcription,Advanced…", "four AIs come first", got)
	eval("$('.four + .btn').click()")
	wait(150)
	eval("$('.barred')?.scrollIntoView()")
	wait(100)
	pic("blocked")
	got = peek("[document.querySelectorAll('.mk').length > 3, !!$('.barred .no'), !!$('#mlist > .mk .no'), $('.barred .btn').textContent]")
	check(got == "true,true,false,Change this setting", "all of them are one click away, blocked ones apart", got)
	eval("$('.barred .btn').click()")
	check(until("$('.row.here')?.textContent.startsWith('Zero data retention only')"), "with the way to change that")
	eval("closePanels()")

	// Costs and rating.
	eval("window.keep = [ledger, money, task]; ledger = [{ id: 1, bytes: 900, cost: .002, sites: [] }]; money = null; task = .002; drawSent()")
	quiet := peek("$('#sent').textContent")
	eval("$('#sent').dispatchEvent(new MouseEvent('mouseenter'))")
	full := peek("$('#sent').textContent")
	eval("$('#sent').dispatchEvent(new MouseEvent('mouseleave')); task = .9; drawSent()")
	near := peek("$('#sent').textContent + $('#sent').className")
	eval("[ledger, money, task] = keep; drawSent()")
	check(quiet == "What was sent, and what it cost" && strings.HasPrefix(full, "Task $0.0020") && strings.HasPrefix(near, "Task $0.90") && strings.HasSuffix(near, "near"), "costs show when they matter", quiet, full, near)
	eval("clearChat(); kc.agent({ type: 'finished', id: 1, kind: 'quiet' })")
	check(peek("!!$('.rate')") == "false", "not every task asks whether it worked")

	// Undo what the assistant did.
	open("/form")
	check(until("cur().page === 'form'"), "a form is recognized", peek("JSON.stringify(cur())"))
	for len(r.done) > 0 {
		<-r.done
	}
	form := r.front().ID
	value := func() string {
		s, _ := b.Script(context.Background(), form, "return [...document.querySelectorAll('input, select')].map(e => e.value).join()")
		return s
	}
	page := ""
	r.say(
		func(string) (string, string, map[string]any) { return "", "read_page", nil },
		func(s string) (string, string, map[string]any) {
			page = s
			return "", "type_text", map[string]any{"ref": ref(s, `textbox "Name"`), "text": "Example"}
		},
		func(string) (string, string, map[string]any) {
			return "", "select_option", map[string]any{"ref": ref(page, `"Area"`), "option": "Hawalli"}
		},
		func(string) (string, string, map[string]any) { return "Done.", "", nil })
	ui("send", "text", "Fill in the form for Example in Hawalli")
	select {
	case <-r.done:
	case <-time.After(20 * time.Second):
		check(false, "the assistant finishes")
	}
	wait(300)
	got = value()
	check(strings.Contains(got, "Example,,,Hawalli"), "the assistant fills in a form", got, peek("log.innerText"))
	pic("undo")
	check(peek("document.querySelectorAll('.undo').length + ' ' + !!$('.backall')") == "2 true", "its steps can be taken back", peek("log.innerText"))
	eval("$('.backall').click()")
	check(until("document.querySelectorAll('.st.undone').length === 2"), "all at once", peek("log.innerText"))
	got = value()
	check(strings.Contains(got, "Old name,,,Salmiya"), "and the form is as it was", got)
	pic("undone")

	// Tabs.
	ui("new")
	open("/shop")
	shop := r.front().ID
	eval("tabMenu(cur(), { clientX: 300, clientY: 700 })")
	wait(150)
	pic("tab-menu")
	got = peek("[...document.querySelectorAll('#pop button')].map(b => b.children[1].textContent).join()")
	check(strings.HasPrefix(got, "Reload,Duplicate,Pin,") && strings.HasSuffix(got, "Reopen closed tab,Close other tabs,Close"), "the tab menu has what people look for", got)
	eval("closeMenu()")
	ui("dup", "tab", shop)
	check(until("cur().title === 'Brass coffee pot' && active !== "+strconv.Itoa(shop)), "a tab is duplicated")
	ui("pin", "tab", shop)
	check(until("tabs[0].id === "+strconv.Itoa(shop)+" && tabs[0].pin && $('#tabs .tab').offsetWidth < 45"), "a pinned tab goes first and is small", peek("tabs.map(t => t.id)"))
	eval("$('#tabs [data-id=\"" + strconv.Itoa(form) + "\"]').dispatchEvent(new MouseEvent('mouseover', { bubbles: true }))")
	check(until("bubFor === 'peek' && $('#bub .shot')?.style.backgroundImage.length > 500"), "pointing at a tab shows it", peek("bubFor + $('#bub').innerHTML.slice(0, 200)"))
	wait(150)
	pic("peek")
	eval("$('#tabs').dispatchEvent(new MouseEvent('mouseleave'))")
	check(until("bubFor === ''"), "until the pointer leaves")
	here := r.front().ID
	b.Open(srv.URL+"/read", false)
	wait(600)
	b.Activate(here)
	wait(200)
	ui("closeOthers", "tab", here)
	check(until("$('#toast').textContent.startsWith('Closed ')") && until("tabs.length === 3"), "other tabs close, but not pinned ones or where something was typed", peek("tabs.map(t => t.title)"))
	eval("$('#toast button').click()")
	check(until("tabs.length === 4 && tabs.at(-1).url.endsWith('/read')"), "and come back", peek("tabs.length"))
	for _, t := range b.Tabs() { // the first tab has a new number now
		if t.ID != here && t.ID != shop {
			first = t.ID
			old[t.ID] = true
			break
		}
	}

	// Few tools at first, and the rest as they are used.
	eval("save({ simple: true, tools: Object.fromEntries(TOOLS.filter(Boolean).map(t => [t[0], 0])) })")
	bar := "[...$('#tools').querySelectorAll('.ib:not([hidden]) span')].map(s => s.textContent).join()"
	check(until(bar+" === 'Find,Save,Translate,Summarize,Notes,Telegram,Downloads,Ledger,More,Update'"), "a new bar has eight tools", peek(bar))
	eval("$('#moreb').click()")
	wait(150)
	pic("more")
	got = peek("[...document.querySelectorAll('#pop button span')].map(s => s.textContent).join()")
	check(strings.Contains(got, "New terminal") && strings.Contains(got, "Zoom in") && strings.Contains(got, "Choose the tools") && !strings.Contains(got, "Downloads"), "the others are under More", got)
	eval("closeMenu(); show('loads')")
	wait(300)
	check(peek("torRow.hidden") == "true", "the field for torrents waits until needed")
	eval("[...document.querySelectorAll('#loads header .btn')].find(b => b.textContent === 'Add torrent').click()")
	check(peek("!torRow.hidden && $('#loads').textContent.includes('Open a torrent file')") == "true", "and the Downloads page opens it")
	eval("torRow.hidden = true")
	eval("post('close', { tab: active }); kc.used('term'); kc.used('print')")
	check(until(bar+".includes('Terminal')") && peek(bar+".includes('Print')") == "false", "the terminal joins with its first use", peek(bar))
	eval("save({ simple: false })")
	check(until(bar+".includes('Larger,Save,Float')"), "someone who wants all tools has them", peek(bar))

	// Settings.
	eval("setMore = false; show('settings')")
	wait(200)
	pic("settings")
	got = peek("[$('.setadv').hidden, $('#settings > div').querySelectorAll('.row:not([hidden])').length, $('.setadv').querySelectorAll('.row').length]")
	check(strings.HasPrefix(got, "true,"), "settings start with the everyday ones", got)
	eval("setFind.value = 'sponsor'; setFind.oninput()")
	got = peek("[...document.querySelectorAll('#settings .row')].filter(r => r.offsetParent).map(r => r.firstChild.firstChild.textContent).join()")
	check(got == "Skip sponsors in YouTube videos", "search finds a setting", got)
	eval("setFind.value = 'block list'; setFind.oninput()")
	wait(100)
	pic("settings-search")
	check(peek("[...document.querySelectorAll('#settings .row')].some(r => r.offsetParent && r.textContent.startsWith('Your own block list'))") == "true", "also an advanced one")
	eval("setFind.value = 'zzzz'; setFind.oninput()")
	check(peek("!$('.setnone').hidden") == "true", "and says when there is none")
	eval("setFind.value = ''; setFind.oninput(); $('.setmore').click()")
	check(peek("!$('.setadv').hidden && !!$('.setadv h2')") == "true", "advanced ones open below")
	eval("$('.setmore').click(); closePanels(); setting('Use AIs on this Mac')")
	check(until("$('.row.here')?.offsetParent"), "a link to a setting opens it")
	eval("drawSettings()")
	check(peek("!!$('.row.here')?.offsetParent") == "true", "and it stays marked")
	eval("setMore = false; closePanels()")

	// Icons.
	ui("new")
	none := iconAsks.Load()
	ic := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
	ui("go", "text", ic+"/file")
	wait(1500)
	check(peek("!!pics[host(cur().url)]") == "false" && iconAsks.Load() == none, "no icon file is asked for", iconAsks.Load())
	eval("save({ siteIcons: 'ask' })")
	wait(150)
	ui("nav", "text", "reload")
	ui("go", "text", ic+"/file?2")
	check(until("pics[host(cur().url)]?.startsWith('data:image/png')") && iconAsks.Load() > none, "unless the user lets it ask", iconAsks.Load())
	check(until("getComputedStyle($('#tabs .tab.on .fav.pic')).backgroundImage.startsWith('url')"), "and the tab shows it", peek("$('#tabs').innerHTML.slice(0, 600)"))
	eval("save({ siteIcons: 'off' })")
	check(until("Object.keys(pics).length === 0"), "turning icons off forgets them")
	eval("save({ siteIcons: 'seen' })")
	wait(150)
	asked := iconAsks.Load()
	ui("go", "text", ic+"/logo")
	check(until("pics[host(cur().url)]?.length > 100") && iconAsks.Load() == asked, "the logo on the page becomes its icon", peek("Object.keys(pics)"))
	wait(200)
	pic("icon")
	eval("save({ tools: Object.fromEntries(TOOLS.filter(Boolean).map(t => [t[0], 0])) })")

	// Tips.
	b.Activate(here)
	until(fmt.Sprintf("active === %d && !cur().loading", here))
	eval("closePanels(); document.activeElement?.blur(); clearChat(); save({ tips: true, toured: false })")
	until("S.tips && !S.toured")
	wait(200)
	eval("Object.defineProperty(document, 'hidden', { value: false, configurable: true }); hintedAt = 0; hint()") // another window may cover this one
	check(until("bubFor === 'hint' && $('.point')"), "a tip explains a feature when it first helps", peek("JSON.stringify([S.seen, busy, panel, bubFor, document.hidden, cur()])"))
	pic("tip")
	one := peek("$('#bub b').textContent")
	eval("$('#bub .btn').click(); hintedAt = 0; hint()")
	two := peek("bubFor ? $('#bub b').textContent : ''")
	check(one != two && peek("Object.values(S.seen).filter(Boolean).length") != "0", "each one once", one, two)
	eval("hush(); save({ tips: false, toured: true })")
	wait(100)
	r.st.Update(func(s *settings.Settings) { s.NoTranslate, s.Seen, s.Tools = nil, nil, nil })
}
