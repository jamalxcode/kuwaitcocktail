package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/browser"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

type rig struct {
	app   *browser.App
	host  platform.Host
	st    *settings.Store
	ui    func(string, ...any)
	peek  func(string) string
	say   func(...turn)
	sent  func() string
	done  chan bool
	front func() agent.Tab
	shop  string
	out   string
}

// newChecks covers windows, groups, folders, downloads, chats, comparing, selections, the
// assistant's own pictures, costs and the tour.
func newChecks(r *rig) {
	host, peek, ui, wait := r.host, r.peek, r.ui, func(ms int) { time.Sleep(time.Duration(ms) * time.Millisecond) }
	pic := func(name string) { shot(host, 0, r.out+"/new-"+name+".jpg") }
	eval := host.EvalUI
	until := func(js string) string { // waits for something to be true
		for range 40 {
			if peek("!!("+js+")") == "true" {
				return "true"
			}
			wait(200)
		}
		return "false"
	}
	idle := func() {
		select {
		case <-r.done:
		case <-time.After(20 * time.Second):
			check(false, "the assistant finishes")
		}
		wait(300)
	}
	for len(r.done) > 0 {
		<-r.done
	}
	defer eval("save({ saveChats: false, model: 'auto' }); closePanels()")

	first, old := r.front().ID, map[int]bool{}
	for _, t := range r.app.Agent.Browser.Tabs() {
		old[t.ID] = true
	}
	defer func() {
		for _, t := range r.app.Agent.Browser.Tabs() {
			if !old[t.ID] {
				ui("close", "tab", t.ID)
			}
		}
		r.app.Agent.Browser.Activate(first)
		wait(300)
	}()

	// Tour.
	ui("new")
	eval("show('tour')")
	wait(200)
	pic("tour")
	eval("for (let i = 0; i < 5; i++) [...document.querySelectorAll('#tour button')].at(-1).click()")
	wait(200)
	pic("tour-last")
	got := peek("$('#tour .dots').textContent + [...document.querySelectorAll('#tour button')].at(-1).textContent")
	check(got == "6 of 6Start browsing", "the tour runs to its end", got)
	eval("[...document.querySelectorAll('#tour button')].at(-1).click()")
	check(peek("panel + S.toured + !!document.querySelector('.point')") == "truefalse", "and closes")

	// Cost before pressing the button.
	eval("switchAI({ id: 'google/veo-3.1-fast', name: 'Veo 3.1 Fast', kind: 'video' })")
	until("spec?.kind === 'video'")
	check(until("/^Cost: (?!working)/.test($('#est').textContent)") == "true", "a form shows its cost first", peek("$('#est')?.textContent"))
	eval("(s => { if (s) { s.value = '8'; s.dispatchEvent(new Event('change', { bubbles: true })); } })([...document.querySelectorAll('#form select')].find(s => [...s.options].some(o => o.value === '8')))")
	wait(700)
	fmt.Println("     video of 8 s:", peek("$('#est').textContent"))
	pic("cost")
	eval("closeForm()")

	// Bookmarks: import a file, folders, order.
	r.app.Book.Clear()
	html := `<!DOCTYPE NETSCAPE-Bookmark-file-1><H1>Bookmarks</H1><DL><p><DT><A HREF="https://www.kuna.net.kw/">KUNA</A><DT><A HREF="https://news.ycombinator.com/">Hacker News</A><DT><H3>Recipes</H3><DL><p><DT><A HREF="https://food.example/machboos">Machboos</A><DT><A HREF="https://food.example/luqaimat">Luqaimat</A></DL><p></DL>`
	ui("import", "value", "data:text/html;base64,"+base64.StdEncoding.EncodeToString([]byte(html)))
	wait(500)
	got = peek("[...$('#marks').querySelectorAll('.b')].map(b => b.textContent).join('|')")
	check(got == "Recipes|KKUNA|NHacker News", "bookmarks are imported with their folders", got)
	eval(`(() => { const b = $('#marks [data-mark*="ycombinator"]'), k = $('#marks [data-mark*="kuna"]'), c = e => { const r = e.getBoundingClientRect(); return { clientX: r.x + r.width / 2, clientY: r.y + r.height / 2, bubbles: true, button: 0 }; };
		b.dispatchEvent(new PointerEvent('pointerdown', c(b))); dispatchEvent(new PointerEvent('pointermove', c(k))); dispatchEvent(new PointerEvent('pointerup', c(k))); })()`)
	wait(400)
	got = peek("[...$('#marks').querySelectorAll('.b')].map(b => b.textContent).join('|')")
	check(got == "Recipes|NHacker News|KKUNA", "a bookmark is dragged before another", got)
	eval(`(() => { const b = $('#marks [data-mark*="kuna"]'), k = $('#marks [data-folder]'), c = e => { const r = e.getBoundingClientRect(); return { clientX: r.x + r.width / 2, clientY: r.y + r.height / 2, bubbles: true, button: 0 }; };
		b.dispatchEvent(new PointerEvent('pointerdown', c(b))); dispatchEvent(new PointerEvent('pointermove', c(k))); dispatchEvent(new PointerEvent('pointerup', c(k))); })()`)
	wait(400)
	pic("home")
	eval("$('#marks [data-folder]').click()")
	wait(300)
	pic("folder")
	got = peek("[...document.querySelectorAll('#pop button')].map(b => b.textContent).join('|')")
	check(got == "MMachboos|LLuqaimat|KKUNA" || got == "FMachboos|FLuqaimat|KKUNA", "a bookmark is dropped on a folder", got)
	eval("closeMenu()")
	check(strings.Contains(string(r.app.Book.Export()), "<H3>Recipes</H3>"), "and exported with it")

	// Groups of tabs.
	for range 2 {
		ui("new")
	}
	ui("go", "text", r.shop)
	wait(900)
	at := r.front().ID
	ui("group", "tab", at, "text", "Juice")
	ui("new")
	ui("group", "tab", r.front().ID, "text", "Juice")
	wait(200)
	got = peek("[document.querySelectorAll('.grp').length, document.querySelectorAll('.tab.ing').length, tabs.length - document.querySelectorAll('.tab').length]")
	check(got == "1,2,0", "a group has a label", got)
	pic("groups")
	eval("document.querySelector('.grp').click()")
	got = peek("tabs.length - document.querySelectorAll('.tab').length")
	check(got == "1", "a folded group hides its tabs, except the one in use", got)
	eval("document.querySelector('.grp').click(); document.querySelector('.tab.ing').dispatchEvent(new MouseEvent('contextmenu', { clientX: 200, clientY: innerHeight - 20, bubbles: true, cancelable: true }))")
	wait(250)
	pic("tab-menu")
	check(peek("$('#pop').textContent.includes('Move to a new window')") == "true", "a tab has a menu")
	eval("closeMenu()")

	// Windows.
	n := len(r.app.Agent.Browser.Tabs())
	here := peek("tabs.length")
	ui("detach", "tab", at)
	wait(1800)
	host.EvalIn(2, "save({ search: 'two ' + tabs.length + ' ' + tabs[0]?.title + ' ' + !$('#home').checkVisibility() })")
	wait(300)
	check(r.st.Get().Search == "two 1 Juice Shop true", "a tab moves to its own window", r.st.Get().Search)
	shot(host, -2, r.out+"/new-window.jpg")
	host.EvalIn(1, "save({ search: String(tabs.length) })")
	wait(250)
	check(r.st.Get().Search != here && len(r.app.Agent.Browser.Tabs()) == n, "and leaves the first one", r.st.Get().Search, here)
	host.CloseWindow(2)
	wait(500)
	check(len(r.app.Agent.Browser.Tabs()) == n-1, "closing a window closes its tabs")

	// Downloads, as the native layer reports them.
	eval(`kc.download({ id: 901, name: 'Report.pdf', from: 'a.example', state: 'going', got: 3e6, size: 9e6, error: '' }); kc.download({ id: 902, name: 'صورة.png', from: 'b.example', state: 'done', got: 2e5, size: 2e5, error: '' }); kc.menu('downloads')`)
	wait(200)
	pic("downloads")
	got = peek("[...document.querySelectorAll('#loads .ld')].map(e => e.innerText.replace(/\\s+/g, ' ')).join('|') + $('#loadb i:not(.ring)')?.textContent")
	check(got == "PNG صورة.png b.example · ✓ Done · 200 KB Show in Finder|PDF Report.pdf a.example · 33% · 3.0 MB of 9.0 MB Cancel1", "downloads are listed with progress", got)
	eval(`for (const got of [4e6, 5e6]) kc.download({ id: 901, name: 'Report.pdf', from: 'a.example', state: 'going', got, size: 9e6, error: '' })`)
	got = peek("[$('#loadb').querySelectorAll('i:not(.ring)').length, $('#loadb').querySelectorAll('.ring').length, $('#loadb span').textContent].join()")
	check(got == "1,1,Downloads", "their button has one number, one ring and its name", got)
	eval("loads.clear(); loadRows.clear(); $('#loadb i').remove(); post('close', { tab: active })")
	wait(300)

	// Compare, then carry on with one.
	eval("clearChat(); cmp = ['anthropic/claude-sonnet-5.6', 'openai/gpt-6.2-sol']; drawCmp()")
	wait(150)
	pic("compare-ask")
	eval("send('Which juice is best in summer?')")
	check(until("document.querySelectorAll('.cmp .btn').length === 2") == "true", "two AIs answer side by side", peek("log.innerText"))
	pic("compare")
	eval("document.querySelector('.cmp .btn').click()")
	wait(200)
	got = peek("S.model + ' ' + $('#cmp').hidden")
	check(got == "anthropic/claude-sonnet-5.6 true", "the chosen one carries on", got)

	// Chats are kept when asked for; selected text goes with a question.
	eval("save({ saveChats: true })")
	ui("reset")
	wait(200)
	ui("new")
	ui("go", "text", r.shop)
	wait(1000)
	tab := r.front().ID
	r.say(func(string) (string, string, map[string]any) { return "It warns you about **instructions**.", "", nil })
	r.app.Agent.Browser.Script(context.Background(), tab, "getSelection().selectAllChildren(document.querySelectorAll('p')[0]); return 1")
	ui("selection", "text", "explain")
	idle()
	check(strings.Contains(r.sent(), "Explain the attached") && strings.Contains(r.sent(), "buy everything"), "selected text is explained", clipTo(r.sent(), 600))
	pic("selection")
	check(peek("!!document.querySelector('.after select')") == "true", "an answer can be sent on")
	eval("$('#chatsb').click()")
	wait(300)
	pic("chats")
	got = peek("past.length + past[0]?.title")
	check(strings.HasPrefix(got, "1Explain the attached"), "the chat is kept", got)
	ui("reset")
	wait(200)
	gone := peek("log.textContent.includes('It warns you')")
	eval("document.querySelector('.pc button').click()")
	wait(400)
	check(gone == "false" && peek("log.textContent.includes('It warns you')") == "true", "and opened again", gone)

	// The assistant makes a picture, and it goes on to another AI.
	eval("save({ zdr: false })")
	ui("reset")
	r.say(func(string) (string, string, map[string]any) {
		return "", "make_media", map[string]any{"kind": "image", "text": "A dhow at sunset", "model": "krea/krea-2-large"}
	}, func(string) (string, string, map[string]any) { return "Here it is.", "", nil })
	ui("send", "text", "Draw me a dhow")
	idle()
	check(peek("document.querySelectorAll('.made img').length") == "1", "the assistant makes a picture in the chat", peek("log.innerText"))
	pic("media")
	eval("(s => { s.value = ''; s.onchange(); })(document.querySelector('.made select'))")
	wait(300)
	pic("quote")
	check(peek("!$('#quote').hidden && !!$('#quote img')") == "true", "a result goes with the next message")
	eval("post('quote', { value: null })")
	wait(150)
	eval("save({ zdr: true })")

	// The microphone bar says where sound goes before it does. The real microphone is not
	// used here, because macOS would ask the person at this Mac.
	eval("kc.mic({ state: 'on', model: 'ElevenLabs: Scribe v3' })")
	wait(150)
	pic("mic")
	check(peek("$('#micbar').textContent.includes('Scribe v3 through OpenRouter')") == "true", "recording says where it goes")
	eval("kc.mic({ state: 'text', text: 'hello there' })")
	check(peek("ta.value + $('#micbar').hidden") == "hello theretrue", "what was said is written down")
	eval("ta.value = ''; ta.oninput()")

	// Settings with everything in them.
	eval("show('settings'); setMore = true; sift()")
	wait(200)
	for i, h := range []string{"AIs on this Mac", "Chats and voice", "Browsing privacy", "Move to another Mac"} {
		b, _ := json.Marshal(h)
		eval("[...document.querySelectorAll('#settings h2')].find(h => h.textContent === " + string(b) + ").scrollIntoView()")
		wait(200)
		pic(fmt.Sprint("settings-", i))
	}
	eval("closePanels()")
	r.app.Book.Clear()
}

func clipTo(s string, n int) string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}
