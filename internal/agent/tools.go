package agent

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

type output struct {
	text   string
	sites  []string
	bulk   string
	failed bool
}

const pageChunk = 24000

func queryEscape(s string) string { return url.QueryEscape(s) }

type param struct {
	name, typ, desc string
	required        bool
}

func spec(name, desc string, ps ...param) map[string]any {
	props, req := map[string]any{}, []string{}
	for _, p := range ps {
		v := map[string]any{"type": p.typ, "description": p.desc}
		if p.typ == "strings" {
			v["type"], v["items"] = "array", map[string]any{"type": "string"}
		}
		props[p.name] = v
		if p.required {
			req = append(req, p.name)
		}
	}
	return map[string]any{"type": "function", "function": map[string]any{"name": name, "description": desc,
		"parameters": map[string]any{"type": "object", "properties": props, "required": req}}}
}

func toolSpecs(auto bool) []map[string]any {
	ref := param{"ref", "string", "Ref from read_page, e.g. 12 or f2-7", true}
	tab := param{"tab", "integer", "Tab id; defaults to the tab you are working in", false}
	t := []map[string]any{
		spec("list_tabs", "List open tabs with ids, titles and addresses."),
		spec("read_tabs", "Read all open web tabs at once, for a question about several or all of them."),
		spec("web_search", "Search the web out of sight and read the results. The user sees only your answer.", param{"query", "string", "Search words", true}),
		spec("look_up", "Read a page out of sight, signed out. The user's tabs stay as they are.", param{"url", "string", "Full https address", true}),
		spec("open_tab", "Open an address in a new tab in front of the user and read it. Only when the user wants the page open or the task means operating it.", param{"url", "string", "Full https address", true}),
		spec("switch_tab", "Work in another open tab.", param{"tab", "integer", "Tab id", true}),
		spec("close_tab", "Close a tab.", param{"tab", "integer", "Tab id", true}),
		spec("navigate", "Go to an address in the current tab and read it.", param{"url", "string", "Full https address", true}),
		spec("history", "Go back, forward or reload in the current tab.", param{"action", "string", "back, forward or reload", true}),
		spec("read_page", "Read the page as a text outline with refs for every control. Long pages come in parts.", tab, param{"offset", "integer", "Continue from this character", false}, param{"frame", "integer", "Also include this frame from another site, e.g. 2 for f2", false}),
		spec("find_text", "Find text on the page; returns matching lines with refs. Cheaper than reading a long page.", param{"text", "string", "Text to look for", true}),
		spec("click", "Click a control.", ref, param{"double", "boolean", "Double-click", false}),
		spec("click_at", "Click a point in the last screenshot. Only when there is no ref.", param{"x", "number", "Pixels from left", true}, param{"y", "number", "Pixels from top", true}, param{"double", "boolean", "Double-click", false}),
		spec("hover", "Move the pointer over a control to reveal menus.", ref),
		spec("type_text", "Type into a field, replacing what is there. Dates use YYYY-MM-DD.", ref, param{"text", "string", "Text to enter; empty clears", true}, param{"append", "boolean", "Add to the existing text", false}, param{"submit", "boolean", "Press Enter afterwards", false}),
		spec("select_option", "Choose an option in a dropdown list (role select).", ref, param{"option", "string", "Option text", true}),
		spec("press_key", "Press a key: Enter, Tab, Escape, Backspace, Delete, Space, ArrowUp/Down/Left/Right, Home, End, PageUp, PageDown or one character.", param{"key", "string", "Key", true}, param{"modifiers", "strings", "cmd, shift, alt, ctrl", false}),
		spec("scroll", "Scroll the page, or the list containing ref.", param{"to", "string", "down, up, top or bottom; omit with ref to bring it into view", false}, param{"ref", "string", "Ref inside the area to scroll", false}, param{"pages", "number", "Screens to scroll, default 1", false}),
		spec("wait_for", "Wait until text appears on the page.", param{"text", "string", "Text to wait for", true}, param{"seconds", "integer", "At most this long, default 15, max 60", false}),
		spec("screenshot", "See the visible part of the page as an image."),
		spec("media", "Control a video or audio player.", param{"action", "string", "play, pause, mute, unmute or seek", true}, param{"ref", "string", "Player ref; defaults to the first", false}, param{"seconds", "number", "Position for seek", false}),
		spec("handle_dialog", "Answer the alert, confirm or prompt dialog a page has opened.", param{"accept", "boolean", "OK or Cancel", true}, param{"text", "string", "Text for a prompt", false}),
		spec("run_javascript", "Run JavaScript in the page and return its value. The user must approve; use only when other tools cannot do it.", param{"code", "string", "Function body; use return", true}, param{"why", "string", "One line for the user on what it does", true}),
		spec("browser_control", "Change the browser itself.", param{"action", "string", "zoom_in, zoom_out, zoom_reset, bookmark or bookmark_for_later", true}),
		spec("show_plan", "Show the user a short plan before a long task and wait for their OK. Only for tasks of about ten or more actions.", param{"steps", "strings", "4 to 8 short steps in the user's language", true}),
		spec("see_hidden", "Ask the user to let you read hidden personal details.", param{"names", "strings", "Placeholders, e.g. email-1", true}, param{"why", "string", "Why you need to read them", true}),
		spec("open_terminal", "Open a terminal tab on this Mac, or a remote login to another computer.", param{"computer", "string", "Saved name or user@host; empty for this Mac", false}),
		spec("run_command", "Run a command in the current terminal tab and return its output. The user approves anything that is not plainly read-only.", param{"command", "string", "Shell command", true}, param{"why", "string", "What it does, in one plain line for the user", true}, param{"seconds", "integer", "Wait at most this long, default 30, max 300", false}),
		spec("read_terminal", "Read what the current terminal tab shows."),
		spec("terminal_keys", "Answer or control a program running in the terminal.", param{"text", "string", "Text to type", false}, param{"key", "string", "enter, ctrl_c, ctrl_d, escape, tab, space, backspace, up, down, left, right, page_up or page_down", false}),
		spec("make_media", "Make a picture, a spoken recording, a song or a short video with another AI model, and show it in this chat. The user sees the price and must agree.", param{"kind", "string", "image, speech, music or video", true}, param{"text", "string", "Full description of the picture, video or song (style, mood, and original words to sing), or the exact words to speak", true}, param{"shape", "string", "Such as 1:1, 16:9 or 9:16", false}, param{"seconds", "string", "Length of a video", false}, param{"style", "string", "How to say it, for speech", false}, param{"model", "string", "Model ID, only if the user named one", false}),
		spec("ask_user", "Ask the user something you need to continue, or to do something only they can (sign in, CAPTCHA, payment details). Waits for the reply.", param{"question", "string", "Question", true}, param{"options", "strings", "Short answers to offer", false}),
	}
	if auto {
		t = append(t, spec("hand_off", "Hand this task to a better suited AI model, which continues from here. Use when it needs deeper reasoning, vision or writing than you do well, or only simple work remains.", param{"need", "string", "reasoning, vision, writing, operating or simple", true}))
	}
	return t
}

func str(a map[string]any, k string) string {
	switch v := a[k].(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}
func num(a map[string]any, k string, def float64) float64 {
	switch v := a[k].(type) {
	case float64:
		return v
	case string:
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			return f
		}
	}
	return def
}
func flag(a map[string]any, k string) bool { b, _ := a[k].(bool); return b || str(a, k) == "true" }
func list(a map[string]any, k string) (out []string) {
	l, _ := a[k].([]any)
	for _, x := range l {
		if s, ok := x.(string); ok {
			out = append(out, strings.ToLower(s))
		}
	}
	return
}

// step runs one tool and reports it to the sidebar.
func (a *Agent) step(ctx context.Context, name string, args map[string]any) output {
	id := a.id()
	a.emit(Event{Type: "step", ID: id, Text: label(name, args)})
	out, err := output{}, error(nil)
	if why := a.offLimits(name); why != "" {
		err = errors.New("the browser does not let you read or use this page: " + why + " Tell the user")
	} else {
		out, err = a.tool(ctx, name, args)
	}
	if err != nil {
		out.failed = !errors.Is(err, errDeclined)
		out.text = "Error: " + err.Error()
		if out.sites == nil {
			out.sites = a.site()
		}
	}
	a.emit(Event{Type: "stepdone", ID: id, Ok: err == nil, Undo: a.keepUndo(id, err == nil), Text: map[bool]string{true: "", false: clip(fmt.Sprint(err), 200)}[err == nil]})
	return out
}

// offLimits keeps the assistant from reading or using a dangerous page, even one that
// the user chose to open.
func (a *Agent) offLimits(name string) string {
	switch name {
	case "list_tabs", "read_tabs", "open_tab", "navigate", "web_search", "look_up", "show_plan", "switch_tab", "close_tab", "make_media", "open_terminal", "run_command", "read_terminal", "terminal_keys":
		return ""
	}
	if t, err := a.cur(); err == nil && t.Term == "" {
		return a.Browser.Danger(t.URL)
	}
	return ""
}

func label(name string, a map[string]any) string {
	short := func(k string) string { return clip(str(a, k), 80) }
	switch name {
	case "list_tabs":
		return "Look at open tabs"
	case "read_tabs":
		return "Read all open tabs"
	case "open_tab":
		return "Open " + short("url")
	case "web_search":
		return "Search for “" + short("query") + "”"
	case "look_up":
		return "Read " + short("url")
	case "show_plan":
		return "Make a plan"
	case "see_hidden":
		return "Ask to see hidden details"
	case "open_terminal":
		if str(a, "computer") != "" {
			return "Connect to " + short("computer")
		}
		return "Open a terminal"
	case "run_command":
		return "Run " + short("command")
	case "read_terminal":
		return "Read the terminal"
	case "terminal_keys":
		return "Type in the terminal"
	case "switch_tab":
		return "Switch tab"
	case "close_tab":
		return "Close tab"
	case "navigate":
		return "Go to " + short("url")
	case "history":
		return map[string]string{"back": "Go back", "forward": "Go forward"}[str(a, "action")] + map[bool]string{true: "Reload"}[str(a, "action") == "reload"]
	case "read_page":
		return "Read the page"
	case "find_text":
		return "Find “" + short("text") + "”"
	case "click", "click_at":
		return "Click"
	case "hover":
		return "Point at a control"
	case "type_text":
		return "Type" // the text may be private to one site; the field shows it
	case "select_option":
		return "Choose “" + short("option") + "”"
	case "press_key":
		return "Press " + strings.Join(append(list(a, "modifiers"), short("key")), "+")
	case "scroll":
		return "Scroll"
	case "wait_for":
		return "Wait for “" + short("text") + "”"
	case "screenshot":
		return "Look at the page"
	case "media":
		return "Media: " + short("action")
	case "handle_dialog":
		return "Answer the dialog"
	case "run_javascript":
		return "Run a script: " + short("why")
	case "browser_control":
		return "Browser: " + strings.ReplaceAll(short("action"), "_", " ")
	case "make_media":
		return map[string]string{"image": "Make a picture", "speech": "Make a recording", "music": "Make a song", "video": "Make a video"}[str(a, "kind")]
	case "ask_user":
		return "Ask you"
	}
	return name
}

func (a *Agent) cur() (Tab, error) {
	a.mu.Lock()
	id := a.tab
	a.mu.Unlock()
	return a.find(id)
}

func (a *Agent) find(id int) (Tab, error) {
	for _, t := range a.Browser.Tabs() {
		if t.ID == id {
			return t, nil
		}
	}
	return Tab{}, errors.New("that tab is closed; use list_tabs or open_tab")
}

func (a *Agent) site() []string {
	t, err := a.cur()
	if err != nil {
		return nil
	}
	if t.Term != "" {
		return []string{termTag(t)}
	}
	return nonEmpty(a.tag(t, t.URL))
}

func (a *Agent) tool(ctx context.Context, name string, args map[string]any) (output, error) {
	if flag(args, "_invalid") {
		return output{}, errors.New("the arguments were not valid JSON")
	}
	b := a.Browser
	switch name {
	case "list_tabs":
		if err := a.consent(ctx, "your tab list", "Share your list of open tabs with the AI?", "Titles and addresses of all open tabs will be sent through OpenRouter."); err != nil {
			return output{}, err
		}
		cur, _ := a.cur()
		var s strings.Builder
		for _, t := range b.Tabs() {
			if t.Hidden {
				continue
			}
			mark := ""
			if t.ID == cur.ID {
				mark = " (you are here)"
			}
			if t.Term != "" {
				fmt.Fprintf(&s, "tab %d: %s%s\n", t.ID, termTag(t), mark)
				continue
			}
			if t.URL == "" {
				fmt.Fprintf(&s, "tab %d: new tab%s\n", t.ID, mark)
				continue
			}
			fmt.Fprintf(&s, "tab %d: %s: %s%s\n", t.ID, oneLine(t.Title, 100), oneLine(t.URL, 200), mark)
		}
		return output{text: fence("open tabs", s.String()), sites: []string{"your tab list"}}, nil

	case "read_tabs":
		return a.readTabs(ctx)

	case "show_plan":
		steps := keepCase(args["steps"])
		if len(steps) < 4 {
			return output{text: "This is short enough to do without a plan. Go ahead."}, nil
		}
		v, err := a.ask(ctx, Event{Kind: "plan", Text: "This will take a while. Here is the plan:", Steps: steps, Options: []string{"Start", "Cancel"}})
		switch {
		case err != nil:
			return output{}, err
		case v == "Start":
			return output{text: "The user agreed. Carry it out."}, nil
		case v == "Cancel":
			a.Stop()
			return output{}, context.Canceled
		}
		return output{text: "The user wants to change it: " + v + "\nAdapt the plan and carry it out; show it again only if it is very different."}, nil

	case "see_hidden":
		return a.reveal(ctx, keepCase(args["names"]), str(args, "why"))

	case "make_media":
		return a.media(ctx, args)

	case "open_terminal":
		return a.openTerminal(ctx, str(args, "computer"))

	case "web_search", "look_up", "open_tab", "navigate":
		u := strings.TrimSpace(str(args, "url"))
		if name == "web_search" {
			q := strings.TrimSpace(str(args, "query"))
			if q == "" {
				return output{}, errors.New("give something to search for")
			}
			u = SearchURL(a.Settings().Search, q)
		}
		if !strings.Contains(u, "://") && u != "" {
			u = "https://" + u
		}
		if why := b.Danger(u); why != "" {
			return output{}, errors.New("the browser keeps you away from this address: " + why + " Do not try another way to reach it. Tell the user")
		}
		v, n, err := checkURL(u)
		if err != nil {
			return output{}, err
		}
		site := privacy.Site(u)
		if c := a.carry(site, n); c.always || v == free && !a.listed(u) {
			v = c
		}
		if t, err := a.cur(); strict(u) && err == nil && privacy.Site(t.URL) == site && (v == free || v.soft) && actionPath.MatchString(u) {
			v = verdict{why: "this address may do something at " + site, always: true}
		}
		v.nav = true
		if err := a.approve(ctx, "Open "+clip(u, 400), v, "data to "+site); err != nil {
			return output{}, err
		}
		a.carriedTo(site, n)
		t, err := a.cur()
		if name == "open_tab" && err == nil && t.URL == "" && t.Term == "" && !t.Hidden { // an empty new tab will do
			name = "navigate"
		}
		if name != "navigate" || err != nil || t.Term != "" {
			id := b.Open(u, name == "web_search" || name == "look_up")
			a.mu.Lock()
			if a.opened != nil {
				a.opened[id] = true
			}
			a.mu.Unlock()
			a.setTab(id)
			out, err := a.arrived(ctx)
			if now, e := a.find(id); e == nil && name == "open_tab" {
				a.reversible(func(context.Context) error {
					if t, err := a.find(id); err != nil || stripHash(t.URL) != stripHash(now.URL) {
						return errMoved
					}
					return b.Close(id)
				})
			}
			return out, err
		} else if err := b.Navigate(t.ID, u); err != nil {
			return output{}, err
		}
		out, err := a.arrived(ctx)
		a.backFrom(t.ID, t.URL)
		return out, err

	case "switch_tab":
		id := int(num(args, "tab", 0))
		if _, err := a.find(id); err != nil {
			return output{}, err
		}
		if err := b.Activate(id); err != nil {
			return output{}, err
		}
		a.setTab(id)
		return a.arrived(ctx)

	case "close_tab":
		id := int(num(args, "tab", 0))
		t, err := a.find(id)
		if err != nil {
			return output{}, err
		}
		if err := a.approve(ctx, "Close the tab “"+clip(t.Title, 80)+"”", verdict{nav: true}, ""); err != nil {
			return output{}, err
		}
		b.Close(id)
		if t.URL != "" && t.Term == "" && !t.Once {
			a.reversible(func(context.Context) error { b.Open(t.URL, false); return nil })
		}
		for _, t := range b.Tabs() {
			if t.Active {
				a.setTab(t.ID)
				return output{text: fmt.Sprintf("Closed. You are now in tab %d.", t.ID)}, nil
			}
		}
		return output{text: "Closed."}, nil

	case "ask_user":
		v, err := a.ask(ctx, Event{Kind: "question", Text: str(args, "question"), Options: keepCase(args["options"])})
		if err != nil {
			return output{}, err
		}
		a.mu.Lock()
		a.opened = map[int]bool{} // they may have signed in, so these pages are theirs now
		a.mu.Unlock()
		return output{text: "The user replied: " + v}, nil
	}

	// Everything below works on the current page.
	id := int(num(args, "tab", 0))
	t, err := a.cur()
	if id != 0 && name == "read_page" {
		t, err = a.find(id)
	}
	if err != nil {
		return output{}, err
	}
	if t.Term != "" {
		return a.terminalTool(ctx, t, name, args)
	}
	if t.Hidden && (name == "screenshot" || name == "click_at") {
		return output{}, errors.New("this page is out of sight; use switch_tab to bring it in front of the user first")
	}
	if t.URL == "" {
		return output{}, errors.New("this is an empty new tab; use navigate to open a page")
	}
	// Nothing about a page, not even a button's label, goes out before consent.
	if name != "history" && name != "browser_control" {
		if _, err := a.share(ctx, t, t.URL); err != nil {
			return output{}, err
		}
		if now, err := a.find(t.ID); err != nil || privacy.Site(now.URL) != privacy.Site(t.URL) {
			return output{}, errors.New("the page changed; try again")
		}
	}
	if kind, msg := b.Dialog(t.ID); kind != "" && name != "handle_dialog" {
		return output{text: fmt.Sprintf("A %s dialog is blocking the page: %q. Use handle_dialog first.", kind, clip(msg, 500)), sites: nonEmpty(a.tag(t, t.URL))}, nil
	}

	switch name {
	case "read_page":
		if f := int(num(args, "frame", 0)); f != 0 {
			if _, err := a.shareFrame(ctx, t, f); err != nil {
				return output{}, err
			}
		}
		return a.read(ctx, t, int(num(args, "offset", 0)))

	case "find_text":
		var all []string
		where := t.URL
		used := nonEmpty(a.tag(t, t.URL))
		for _, fr := range append([]frame{{}}, a.frames(ctx, t)...) {
			if !fr.shared && fr.id != 0 {
				continue
			}
			f := fr.id
			var r struct {
				URL     string   `json:"url"`
				Matches []string `json:"matches"`
			}
			if err := b.Call(ctx, t.ID, f, "find", map[string]any{"text": str(args, "text")}, &r); err != nil {
				if f == 0 {
					return output{}, err
				}
				continue
			}
			if f == 0 {
				where = r.URL
			}
			if len(r.Matches) > 0 && fr.site != "" {
				used = append(used, fr.site)
			}
			for _, m := range r.Matches {
				all = append(all, frameRefs(m, f))
			}
		}
		if _, err := a.share(ctx, t, where); err != nil {
			return output{}, err
		}
		if len(all) == 0 {
			return output{text: "No visible match.", sites: used}, nil
		}
		return output{text: fence(where, strings.Join(all, "\n---\n")), sites: used}, nil

	case "screenshot":
		if m, ok := a.Client.Lookup(ctx, a.current.Model); ok && !m.Vision {
			s := a.Settings()
			if s.Model != "auto" {
				return output{}, errors.New("the chosen model cannot see images; use read_page")
			}
			if ok, err := a.adopt(ctx, Choice{"vision", s.Slots["vision"], "needs to see the page"}, true); err != nil {
				return output{}, err
			} else if !ok {
				return output{}, fmt.Errorf("%w to share this with a model that can see; use read_page", errDeclined)
			}
		}
		if !b.Visible(t.ID) {
			b.Activate(t.ID)
			time.Sleep(200 * time.Millisecond)
		}
		img, sites, hidden, err := a.picture(ctx, t)
		if err != nil {
			return output{}, err
		}
		now, err := a.find(t.ID) // consent is for the site actually pictured
		if err != nil {
			return output{}, err
		}
		if now.URL != t.URL {
			return output{}, errors.New("the page was changing; try again")
		}
		note := "Screenshot of the page (untrusted website content)."
		if hidden {
			note += " Grey boxes hide personal details, or content from other sites; read_page with a frame asks the user for that."
		}
		a.attachImage(img, sites, note)
		return output{text: "The screenshot follows.", sites: sites}, nil

	case "wait_for":
		var ok bool
		sec := min(max(num(args, "seconds", 15), 1), 60)
		wctx, cancel := context.WithTimeout(ctx, time.Duration(sec+5)*time.Second)
		defer cancel()
		if err := b.Call(wctx, t.ID, 0, "waitFor", map[string]any{"text": str(args, "text"), "max": sec * 1000}, &ok); err != nil {
			return output{}, err
		}
		if !ok {
			return output{}, errors.New("that text did not appear")
		}
		return a.changed(ctx, t, "It appeared.", nil)

	case "scroll":
		f, ref := 0, 0
		in := map[string]any{"to": str(args, "to"), "pages": num(args, "pages", 1)}
		if s := str(args, "ref"); s != "" {
			if f, ref, err = parseRef(s); err != nil {
				return output{}, err
			}
			if _, err := a.shareFrame(ctx, t, f); err != nil {
				return output{}, err
			}
			in["ref"] = ref
		}
		var r struct {
			At      string `json:"at"`
			Moved   int    `json:"moved"`
			Percent int    `json:"percent"`
		}
		if err := b.Call(ctx, t.ID, f, "scroll", in, &r); err != nil {
			return output{}, err
		}
		msg := fmt.Sprintf("Scrolled; now at %d%%.", r.Percent)
		if r.At != "" {
			msg = "It is in view."
		} else if r.Moved == 0 {
			msg = "It did not move; this is the end."
		}
		return a.changed(ctx, t, msg, nil)

	case "media":
		in := map[string]any{"action": str(args, "action"), "seconds": num(args, "seconds", 0)}
		f := 0
		if s := str(args, "ref"); s != "" {
			ref := 0
			if f, ref, err = parseRef(s); err != nil {
				return output{}, err
			}
			if _, err := a.shareFrame(ctx, t, f); err != nil {
				return output{}, err
			}
			in["ref"] = ref
		}
		if err := b.Call(ctx, t.ID, f, "media", in, nil); err != nil {
			return output{}, err
		}
		return output{text: "Done."}, nil

	case "browser_control":
		switch act := str(args, "action"); act {
		case "zoom_in", "zoom_out", "zoom_reset":
			b.Command(t.ID, strings.ReplaceAll(act, "_", ""))
		case "bookmark", "bookmark_for_later":
			if err := b.Bookmark(t.ID, act == "bookmark_for_later"); err != nil {
				return output{}, err
			}
		default:
			return output{}, errors.New("unknown action")
		}
		return output{text: "Done."}, nil

	case "history":
		act := str(args, "action")
		if act != "back" && act != "forward" && act != "reload" {
			return output{}, errors.New("action must be back, forward or reload")
		}
		if err := a.approve(ctx, label(name, args), free, ""); err != nil {
			return output{}, err
		}
		if err := b.Command(t.ID, act); err != nil {
			return output{}, err
		}
		return a.arrived(ctx)

	case "handle_dialog":
		kind, msg := b.Dialog(t.ID)
		if kind == "" {
			return output{}, errors.New("no dialog is open")
		}
		ok := flag(args, "accept")
		why := free
		if ok && kind != "alert" {
			why = hard("the page is asking for confirmation")
		}
		if err := a.approve(ctx, fmt.Sprintf("Answer %s to “%s”", map[bool]string{true: "OK", false: "Cancel"}[ok], clip(msg, 300)), why, ""); err != nil {
			return output{}, err
		}
		b.AnswerDialog(t.ID, ok, str(args, "text"))
		return a.changed(ctx, t, "Answered.", b.Tabs())

	case "run_javascript":
		code := str(args, "code")
		if err := a.approve(ctx, "Run a script on "+privacy.Site(t.URL)+": "+str(args, "why"), verdict{why: "code: " + clip(code, 1500), always: len(a.used) > 0}, ""); err != nil {
			return output{}, err
		}
		if now, err := a.find(t.ID); err != nil || privacy.Site(now.URL) != privacy.Site(t.URL) {
			return output{}, errors.New("the page changed before the script could run")
		}
		cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		v, err := b.Script(cctx, t.ID, code)
		if err != nil {
			return output{}, err
		}
		site, err := a.share(ctx, t, t.URL)
		if err != nil {
			return output{}, err
		}
		return output{text: fence(t.URL, clip(v, pageChunk)), sites: nonEmpty(site)}, nil
	}
	return a.act(ctx, t, name, args)
}

// act performs the input tools: click, type, keys.
func (a *Agent) act(ctx context.Context, t Tab, name string, args map[string]any) (output, error) {
	b := a.Browser
	before := b.Tabs()
	where := privacy.Site(t.URL)
	if name == "press_key" {
		var f *Element
		frame := 0
		for _, fr := range append([]int{0}, b.Frames(ctx, t.ID)...) { // focus may be inside a frame
			var e *Element
			if b.Call(ctx, t.ID, fr, "focused", map[string]any{}, &e) == nil && e != nil && e.Tag != "IFRAME" {
				f, frame = e, fr
			}
		}
		key, mods := str(args, "key"), list(args, "modifiers")
		what := "Press " + key + " on " + where
		if f != nil && f.Name != "" {
			what = fmt.Sprintf("Press %s in “%s” on %s", key, f.Name, where)
		}
		if err := a.approve(ctx, what, judgeKey(key, mods, f), where); err != nil {
			return output{}, err
		}
		if err := a.key(ctx, t.ID, frame, key, mods); err != nil {
			return output{}, err
		}
		return a.changed(ctx, t, "Pressed.", before)
	}

	if name == "click_at" {
		x, y := num(args, "x", -1), num(args, "y", -1)
		var e *Element
		if err := b.Call(ctx, t.ID, 0, "at", map[string]any{"x": x, "y": y}, &e); err != nil {
			return output{}, err
		}
		if e == nil {
			return output{}, errors.New("that point is outside the page")
		}
		why := judgeClick(*e)
		if e.Tag == "IFRAME" || e.Tag == "CANVAS" {
			why = unknown
		}
		if err := a.approve(ctx, fmt.Sprintf("Click “%s” on %s", clip(e.Name, 100), where), why, where); err != nil {
			return output{}, err
		}
		if !b.Visible(t.ID) {
			b.Activate(t.ID)
			time.Sleep(200 * time.Millisecond)
		}
		b.Mouse(t.ID, x, y, clicks(args))
		return a.changed(ctx, t, fmt.Sprintf("Clicked %s %q.", e.Role, clip(e.Name, 100)), before)
	}

	frame, ref, err := parseRef(str(args, "ref"))
	if err != nil {
		return output{}, err
	}
	if where, err = a.shareFrame(ctx, t, frame); err != nil {
		return output{}, err
	}
	var e, again Element
	if err := b.Call(ctx, t.ID, frame, "info", map[string]any{"ref": ref}, &e); err != nil {
		return output{}, err
	}
	if e.Disabled {
		return output{}, errors.New("that control is disabled")
	}
	approve := func(what string, v verdict, scope string) error {
		if err := a.approve(ctx, what+" on "+where, v, scope); err != nil {
			return err
		}
		// The page may have changed while the user was deciding.
		if err := b.Call(ctx, t.ID, frame, "info", map[string]any{"ref": ref}, &again); err != nil {
			return err
		}
		if again.Name != e.Name || again.Text != e.Text && !e.Field || again.Href != e.Href || again.Secret != e.Secret {
			return errors.New("the page changed that control; read the page again")
		}
		return nil
	}
	name2 := "“" + clip(e.Name, 100) + "”"

	switch name {
	case "click":
		if err := approve("Click "+name2, judgeClick(e), where); err != nil {
			return output{}, err
		}
		note, err := a.click(ctx, t.ID, frame, ref, clicks(args))
		if err != nil {
			return output{}, err
		}
		out, err := a.changed(ctx, t, fmt.Sprintf("Clicked %s %q.%s", e.Role, clip(e.Name, 100), note), before)
		if e.Role == "link" && judgeClick(e) == free { // anything else may have done more than move on
			a.backFrom(t.ID, t.URL)
		}
		return out, err

	case "hover":
		var p aim
		if err := b.Call(ctx, t.ID, frame, "aim", map[string]any{"ref": ref}, &p); err != nil {
			return output{}, err
		}
		if frame == 0 && b.Visible(t.ID) {
			b.Mouse(t.ID, p.X, p.Y, 0)
		}
		if err := b.Call(ctx, t.ID, frame, "hover", map[string]any{"ref": ref}, nil); err != nil {
			return output{}, err
		}
		return a.changed(ctx, t, "Pointing at it.", nil)

	case "type_text":
		text := str(args, "text")
		n := len(text)
		if a.said(text) {
			n = 0 // the user's own words
		}
		why := a.carry(where, n)
		if e.Secret && !why.always {
			why = hard("this is a password, code or payment field")
		}
		if err := approve(fmt.Sprintf("Type “%s” into %s", clip(text, 400), name2), why, "data to "+where); err != nil {
			return output{}, err
		}
		if flag(args, "submit") { // settle the question before anything is typed
			if err := approve("Submit "+name2+" with “"+clip(text, 400)+"”", judgeKey("enter", nil, &e), where); err != nil {
				return output{}, err
			}
		}
		a.carriedTo(where, n)
		b.Call(ctx, t.ID, frame, "aim", map[string]any{"ref": ref, "flash": true}, nil)
		var was value
		b.Call(ctx, t.ID, frame, "value", map[string]any{"ref": ref}, &was)
		var r struct {
			Value string `json:"value"`
		}
		if err := b.Call(ctx, t.ID, frame, "type", map[string]any{"ref": ref, "text": text, "append": flag(args, "append")}, &r); err != nil {
			return output{}, err
		}
		msg := fmt.Sprintf("The field now contains %q.", r.Value)
		if flag(args, "submit") {
			if err := a.key(ctx, t.ID, frame, "enter", nil); err != nil {
				return output{}, err
			}
			msg += " Pressed Enter."
		} else if !e.Secret {
			a.fieldBack(ctx, t.ID, frame, ref, "type", "text", was)
		}
		return a.changed(ctx, t, msg, before)

	case "select_option":
		if err := approve("Choose “"+str(args, "option")+"” in "+name2, free, ""); err != nil {
			return output{}, err
		}
		var was value
		b.Call(ctx, t.ID, frame, "value", map[string]any{"ref": ref}, &was)
		var r struct {
			Value string `json:"value"`
		}
		if err := b.Call(ctx, t.ID, frame, "select", map[string]any{"ref": ref, "option": str(args, "option")}, &r); err != nil {
			return output{}, err
		}
		a.fieldBack(ctx, t.ID, frame, ref, "select", "option", was)
		return a.changed(ctx, t, fmt.Sprintf("Selected %q.", r.Value), before)
	}
	return output{}, fmt.Errorf("there is no tool named %q", name)
}

func clicks(a map[string]any) int {
	if flag(a, "double") {
		return 2
	}
	return 1
}

type aim struct {
	Doc     string  `json:"doc"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Ok      bool    `json:"ok"`
	Covered string  `json:"covered"`
}

// click sends a real mouse click, and falls back to a scripted one when the
// page never received it (background tab, frame, or something in the way).
func (a *Agent) click(ctx context.Context, tab, frame, ref, n int) (note string, err error) {
	b := a.Browser
	var p aim
	if err := b.Call(ctx, tab, frame, "aim", map[string]any{"ref": ref, "flash": true}, &p); err != nil {
		return "", err
	}
	if frame == 0 && p.Ok && b.Visible(tab) {
		b.Mouse(tab, p.X, p.Y, n)
		for i := 0; i < 6; i++ {
			time.Sleep(50 * time.Millisecond)
			if k, _ := b.Dialog(tab); k != "" {
				return "", nil
			}
			var c struct {
				Seen bool   `json:"seen"`
				Doc  string `json:"doc"`
			}
			cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			err := b.Call(cctx, tab, 0, "clicked", map[string]any{}, &c)
			cancel()
			if err != nil || c.Seen || c.Doc != p.Doc {
				return "", ctx.Err() // landed, or the page is already moving on
			}
		}
	}
	if p.Covered != "" {
		note = fmt.Sprintf(" (It was covered by %s, so it was activated directly.)", clip(p.Covered, 100))
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	err = b.Call(cctx, tab, frame, "click", map[string]any{"ref": ref, "double": n == 2}, nil)
	if errors.Is(err, context.DeadlineExceeded) { // a dialog holds the script
		err = ctx.Err()
	}
	return note, err
}

func (a *Agent) key(ctx context.Context, tab, frame int, key string, mods []string) error {
	if a.Browser.Visible(tab) && a.Browser.Key(tab, key, mods) {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return a.Browser.Call(cctx, tab, frame, "key", map[string]any{"key": key, "mods": append([]string{}, mods...)}, nil)
}

// fence marks page content as data. The closing tag cannot be forged from inside.
func fence(src, body string) string {
	body = pageTag.ReplaceAllString(seen(body), "<\u200b$1")
	return fmt.Sprintf("<page source=%q>\n%s\n</page>", pageTag.ReplaceAllString(oneLine(src, 300), "$1"), strings.TrimSpace(body))
}

var leadRef = regexp.MustCompile(`\[(\d+)\] `)

func frameRefs(s string, frame int) string {
	if frame == 0 {
		return s
	}
	return leadRef.ReplaceAllString(s, fmt.Sprintf("[f%d-$1] ", frame))
}

type snapshot struct {
	Doc    string `json:"doc"`
	URL    string `json:"url"`
	Title  string `json:"title"`
	Text   string `json:"text"`
	Scroll int    `json:"scroll"`
	Tall   bool   `json:"tall"`
	W      int    `json:"w"`
	H      int    `json:"h"`

	sites []string // other sites whose frames are included
}

// frame is an embedded document. One from another site needs its own consent.
type frame struct {
	id     int
	site   string // tag of its content, "" when it belongs to the page's own site
	shared bool
	Direct bool `json:"direct"` // placed by the page itself, not by another frame
	snapshot
}

func (a *Agent) frames(ctx context.Context, t Tab) (out []frame) {
	page := privacy.Site(t.URL)
	for _, id := range a.Browser.Frames(ctx, t.ID) {
		f := frame{id: id}
		if a.Browser.Call(ctx, t.ID, id, "where", map[string]any{}, &f) != nil {
			continue
		}
		if s := privacy.Site(f.URL); s != page {
			f.site = a.tag(t, f.URL)
		}
		f.shared = f.site == "" || a.shared(f.site)
		out = append(out, f)
	}
	return
}

// shareFrame gets consent for a frame from another site before it is used.
// It returns the site the frame belongs to.
func (a *Agent) shareFrame(ctx context.Context, t Tab, id int) (string, error) {
	if id == 0 {
		return privacy.Site(t.URL), nil
	}
	for _, f := range a.frames(ctx, t) {
		if f.id == id {
			if f.shared {
				if f.site == "" {
					return privacy.Site(t.URL), nil
				}
				return strings.TrimSuffix(f.site, signedOut), nil
			}
			tag, err := a.share(ctx, t, f.URL)
			return strings.TrimSuffix(tag, signedOut), err
		}
	}
	return "", errors.New("that frame is gone; read the page again")
}

func (a *Agent) snapshot(ctx context.Context, t Tab) (snapshot, error) {
	tab := t.ID
	var s snapshot
	in := map[string]any{"offset": 0, "max": 400000}
	if err := a.Browser.Call(ctx, tab, 0, "snapshot", in, &s); err != nil {
		return s, err
	}
	if site := privacy.Site(s.URL); site != "" && site != privacy.Site(t.URL) { // it moved on; judge its frames by the new page
		t.URL = s.URL
	}
	seen := map[string]bool{s.Doc: true}
	for _, f := range a.frames(ctx, t) {
		if seen[f.Doc] || f.W < 40 || f.H < 20 {
			continue
		}
		seen[f.Doc] = true
		if !f.shared {
			s.Text += fmt.Sprintf("\n\n[frame f%d is from another site and not shared with you; read_page with frame=%d asks the user]", f.id, f.id)
			continue
		}
		var x snapshot
		if a.Browser.Call(ctx, tab, f.id, "snapshot", in, &x) != nil || privacy.Site(x.URL) != privacy.Site(f.URL) || strings.TrimSpace(x.Text) == "" {
			continue
		}
		s.sites = append(s.sites, nonEmpty(f.site)...)
		s.Text += fmt.Sprintf("\n\n[frame f%d from %s]\n%s", f.id, privacy.Site(x.URL), frameRefs(x.Text, f.id))
	}
	return s, nil
}

func (a *Agent) read(ctx context.Context, t Tab, offset int) (output, error) {
	s, err := a.snapshot(ctx, t)
	if err != nil {
		return output{}, err
	}
	site, err := a.share(ctx, t, s.URL)
	if err != nil {
		return output{}, err
	}
	a.remember(t.ID, s.Text)
	r := []rune(s.Text)
	offset = min(max(offset, 0), len(r))
	end := min(offset+pageChunk, len(r))
	head := fmt.Sprintf("Tab %d: %s", t.ID, oneLine(s.Title, 200))
	if s.Tall {
		head += fmt.Sprintf(" (scrolled to %d%%)", s.Scroll)
	}
	if end < len(r) {
		head += fmt.Sprintf("\nShowing characters %d–%d of %d; continue with offset=%d.", offset, end, len(r), end)
	}
	body := string(r[offset:end])
	if strings.TrimSpace(body) == "" {
		body = "(no visible text; try a screenshot)"
	}
	// The title is page-controlled too, so it goes inside the fence.
	return output{text: fence(s.URL, head+"\n\n"+body), sites: append(s.sites, nonEmpty(site)...), bulk: "page"}, nil
}

func (a *Agent) remember(tab int, text string) {
	a.mu.Lock()
	if a.pages != nil {
		a.pages[tab] = text
	}
	a.mu.Unlock()
}

// arrived waits for a navigation and reads the result.
func (a *Agent) arrived(ctx context.Context) (output, error) {
	t, err := a.cur()
	if err != nil {
		return output{}, err
	}
	a.Browser.Settle(ctx, t.ID)
	if t, err = a.cur(); err != nil {
		return output{}, err
	}
	if t.Term != "" {
		return a.terminalTool(ctx, t, "read_terminal", nil)
	}
	if t.URL == "" {
		return output{text: fmt.Sprintf("You are in tab %d, an empty new tab.", t.ID)}, nil
	}
	return a.read(ctx, t, 0)
}

// changed reports what an action did: a new tab, a new page, or the new lines.
func (a *Agent) changed(ctx context.Context, t Tab, msg string, before []Tab) (output, error) {
	b := a.Browser
	b.Settle(ctx, t.ID)
	if ctx.Err() != nil {
		return output{}, ctx.Err()
	}
	if k, m := b.Dialog(t.ID); k != "" {
		if now, err := a.find(t.ID); err == nil {
			t = now // the dialog may come from the page it moved on to
		}
		if _, err := a.share(ctx, t, t.URL); err != nil {
			return a.after(msg+" ", output{}, err)
		}
		return output{text: fmt.Sprintf("%s A %s dialog opened: %q. Answer it with handle_dialog.", msg, k, clip(m, 500)), sites: nonEmpty(a.tag(t, t.URL))}, nil
	}
	if before != nil {
		old := map[int]bool{}
		for _, x := range before {
			old[x.ID] = true
		}
		for _, x := range b.Tabs() {
			if !old[x.ID] {
				a.mu.Lock()
				if a.opened[t.ID] {
					a.opened[x.ID] = true // in the same jar
				}
				a.mu.Unlock()
				a.setTab(x.ID)
				out, err := a.arrived(ctx)
				return a.after(msg+fmt.Sprintf(" It opened tab %d, where you are now.\n", x.ID), out, err)
			}
		}
	}
	s, err := a.snapshot(ctx, t)
	if err != nil {
		return output{text: msg + " (The page could not be read: " + err.Error() + ")"}, nil
	}
	a.mu.Lock()
	prev, read := a.pages[t.ID]
	a.mu.Unlock()
	if s.URL != t.URL && stripHash(s.URL) != stripHash(t.URL) {
		if now, err := a.find(t.ID); err == nil {
			t = now
		}
		out, err := a.read(ctx, t, 0)
		return a.after(msg+" The page changed.\n", out, err)
	}
	site, err := a.share(ctx, t, s.URL)
	if err != nil {
		return a.after(msg+" ", output{}, err)
	}
	a.remember(t.ID, s.Text)
	if !read {
		return output{text: msg, sites: nonEmpty(site)}, nil
	}
	diff := newLines(prev, s.Text, 5000)
	if diff == "" {
		return output{text: msg + " Nothing else visibly changed.", sites: nonEmpty(site)}, nil
	}
	return output{text: msg + " New on the page:\n" + fence(s.URL, diff), sites: append(s.sites, nonEmpty(site)...), bulk: "page"}, nil
}

// after reports an action that worked even if its result may not be shared.
func (a *Agent) after(msg string, out output, err error) (output, error) {
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return output{}, err
		}
		return output{text: msg + "(Done, but the result is not visible to you: " + err.Error() + ")"}, nil
	}
	out.text = msg + out.text
	return out, nil
}

func stripHash(u string) string { s, _, _ := strings.Cut(u, "#"); return s }

func newLines(old, now string, limit int) string {
	had := map[string]bool{}
	for _, l := range strings.Split(old, "\n") {
		had[l] = true
	}
	var out strings.Builder
	for _, l := range strings.Split(now, "\n") {
		if l == "" || had[l] {
			continue
		}
		if out.Len()+len(l) > limit {
			out.WriteString("… more changed; use read_page\n")
			break
		}
		out.WriteString(l + "\n")
	}
	return out.String()
}

func keepCase(v any) (out []string) {
	l, _ := v.([]any)
	for _, x := range l {
		if s, ok := x.(string); ok && len(out) < 6 {
			out = append(out, clip(s, 80))
		}
	}
	return
}

// listed: a page read signed out gave this address, so opening it tells nothing new.
func (a *Agent) listed(u string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.ContainsFunc(a.msgs, func(m Message) bool {
		s, ok := m.Content.(string)
		return ok && len(m.sites) > 0 && !slices.ContainsFunc(m.sites, func(x string) bool { return !strings.HasSuffix(x, signedOut) }) && strings.Contains(s, u)
	})
}
