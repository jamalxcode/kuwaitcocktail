package agent

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Element is what page.js reports about a control. The browser, not the model,
// uses it to decide whether an action needs the user's approval, so text on a
// malicious page cannot talk its way past the check.
type Element struct {
	Role       string `json:"role"`
	Name       string `json:"name"` // accessible name
	Text       string `json:"text"` // what is actually shown
	Tag        string `json:"tag"`
	Type       string `json:"type"`
	Href       string `json:"href"`
	Opens      bool   `json:"opens"` // expands a menu or section
	Field      bool   `json:"field"` // takes text
	Secret     bool   `json:"secret"`
	Submits    bool   `json:"submits"`
	Disabled   bool   `json:"disabled"`
	Method     string `json:"method"`
	Form       string `json:"form"`
	FormSecret bool   `json:"formSecret"`
	Search     bool   `json:"search"`
}

// verdict says why an action needs approval. Soft ones are "can't tell that this
// is harmless"; the user may allow those for a whole site during a task.
type verdict struct {
	why    string
	soft   bool
	always bool // ask even under full control
	nav    bool // opens or closes a page, so the page on screen does not matter
}

var (
	free    = verdict{}
	unknown = verdict{why: "the browser can’t tell what this does", soft: true}
)

func hard(why string) verdict { return verdict{why: why} }

var consequential = regexp.MustCompile(`(?i)\b(buy|purchase|pay|payment|order now|place (your )?(order|bid)|complete order|check ?out|donate|subscribe|unsubscribe|send|submit|post|publish|share|reply|comment|tweet|delete|remove|erase|discard|deactivate|disable|revoke|reset|transfer|withdraw|deposit|trade|sell|bid|confirm|accept|agree|consent|authori[sz]e|allow|grant|approve|sign ?up|sign ?out|log ?out|register|book|reserve|apply|invite|merge|deploy|install|close (my |your |the )?account|(open|create) (an? |new )?account|cancel (my |your |the )?(order|subscription|booking|reservation|plan|membership|account))\b` +
	`|شراء|اشتر|ادفع|دفع|إرسال|ارسال|أرسل|نشر|حذف|إزالة|تأكيد|موافق|أوافق|تحويل|اشتراك|تسجيل|احجز|حجز|طلب|إلغاء الاشتراك|إغلاق الحساب|قبول`)

// Buttons that only look around. Anything not listed is treated as unknown.
var harmless = regexp.MustCompile(`(?i)^(` +
	`(open |close |toggle |main |site )*(menu|navigation|sidebar|search|filters?|settings menu)|` +
	`(open|close|dismiss|hide|collapse|expand|cancel|done|skip|no thanks|not now|maybe later|ok|got it|×|x)|` +
	`(close|dismiss|hide|collapse|expand) (dialog|window|menu|banner|popup|panel|message|ad|section|all|sidebar|navigation)|` +
	`(show|view|see|read|load|browse|explore|learn|find)( [\p{L}\p{N}’'()&,+-]+){0,6}|` +
	`more|less|more (info|information|details|options|results|items)|details|options|` +
	`(next|previous|prev|back|forward|first|last)( (page|slide|image|photo|month|week|day|year|item|results?|tab))?|go back|page \d+|\d{1,4}|[<>‹›«»←→+−-]|` +
	`search( .{0,30})?|go|filter( by)?( .{0,30})?|sort( by)?( .{0,30})?|clear( (search|filters?|all filters))?|` +
	`play|pause|mute|unmute|full ?screen|(play|pause|mute|unmute) .{1,60}|zoom (in|out)|refresh|reload|copy( (link|text|code))?|print|` +
	`(reject|decline|refuse)( all| optional| non-?essential)*( cookies)?|only necessary|necessary( cookies)? only|` +
	`add to (cart|bag|basket|wish ?list|compare)|increase( quantity)?|decrease( quantity)?|` +
	`all|home|overview|images|videos|maps|news|` +
	`التالي|السابق|رجوع|العودة|إغلاق|بحث|ابحث|القائمة|المزيد|إظهار.{0,30}|عرض.{0,30}|إخفاء.{0,30}|تصفية|فرز|تخطي|رفض( الكل)?|أضف إلى (السلة|العربة)|أضف للسلة|الرئيسية` +
	`)$`)

// A link that talks in the first person or leads with a verb is an action, a
// headline that merely contains "buy" is not.
var (
	actionLink = regexp.MustCompile(`(?i)^(yes|ok|okay|i|please|click|tap)\b|\b(my|your) (account|order|subscription|membership|booking|payment|password|plan|data)\b|حسابي|حسابك`)
	actionPath = regexp.MustCompile(`(?i)[/?&=_-](delete|remove|destroy|log-?out|sign-?out|unsubscribe|deactivate|confirm|approve|accept|checkout|purchase|cancel|revoke|vote|transfer)([/?&=_.-]|$)`)
)

func wordy(s string) bool { return consequential.MatchString(s) }

func judgeClick(e Element) verdict {
	name := strings.Join(strings.Fields(e.Name), " ")
	both := name + " \n " + e.Text // a label must not hide what the button shows
	words := len(strings.Fields(name))
	if e.Role == "link" && strings.HasPrefix(e.Href, "http") {
		u, err := url.Parse(e.Href)
		switch {
		case err != nil:
			return unknown
		case actionPath.MatchString(u.EscapedPath()+"?"+u.RawQuery) && words <= 12:
			return hard("this link looks like it does something, not just opens a page")
		case words <= 4 && wordy(both), actionLink.MatchString(name) && wordy(both):
			return hard("this looks like it commits to something")
		}
		return free
	}
	if e.Submits && e.FormSecret {
		return hard("this submits a form with a password or payment details")
	}
	if wordy(both) && len([]rune(both)) < 400 {
		return hard("this looks like it commits to something")
	}
	if e.Submits && !e.Search && !strings.EqualFold(e.Method, "get") {
		return hard("this submits a form")
	}
	switch {
	case e.Field || e.Opens || e.Submits && e.Search:
		return free
	case !e.Submits && harmlessRole[e.Role]:
		return free
	case harmless.MatchString(name) && (e.Text == "" || e.Text == name || harmless.MatchString(strings.Join(strings.Fields(e.Text), " "))):
		return free
	}
	return unknown
}

// "switch" is absent: switches usually take effect at once.
var harmlessRole = map[string]bool{"textbox": true, "searchbox": true, "combobox": true, "select": true, "checkbox": true,
	"radio": true, "tab": true, "slider": true, "spinbutton": true, "file picker": true, "treeitem": true}

func judgeKey(key string, mods []string, f *Element) verdict {
	k := strings.ToLower(key)
	typing := f != nil && f.Field
	if k != "enter" {
		for _, m := range mods {
			if m != "shift" && !(len(mods) == 1 && (k == "a" || k == "c" || k == "z")) {
				return unknown
			}
		}
	}
	switch k {
	case "tab", "escape", "home", "end", "pageup", "pagedown", "arrowup", "arrowdown", "arrowleft", "arrowright":
		return free
	case "enter", "space":
		if f == nil {
			if k == "space" {
				return free // scrolls
			}
			return unknown
		}
		if !typing {
			return judgeClick(*f)
		}
		if k == "space" || f.Search && !f.FormSecret {
			return free
		}
		if f.FormSecret || f.Secret {
			return hard("this submits a form with a password or payment details")
		}
		if strings.EqualFold(f.Method, "post") || wordy(f.Form) {
			return hard("this submits a form")
		}
		if f.Tag != "INPUT" {
			return hard("Enter may send what was typed")
		}
		return unknown
	}
	if typing {
		return free
	}
	return unknown // single-key shortcuts can archive or delete
}

// checkURL refuses addresses the AI may never open, flags ones on the user's own
// network, and measures how much data an address could carry to its site.
func checkURL(raw string) (v verdict, data int, err error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return free, 0, fmt.Errorf("only http and https addresses can be opened")
	}
	if u.User != nil {
		return free, 0, fmt.Errorf("addresses with embedded credentials are not allowed")
	}
	if privacy.Local(raw) {
		v = hard("this address is on your own computer or network")
	}
	sub := strings.TrimPrefix(strings.TrimSuffix(strings.TrimSuffix(u.Hostname(), privacy.Site(raw)), "."), "www")
	return v, len(sub) + len(u.EscapedPath()) + len(u.RawQuery) + len(u.EscapedFragment()), nil
}

// Limits on what may flow to a site the user did not name once the chat holds
// another site's content. They bound leaks; no limit can rule out a tiny one.
const carryOnce, carryTotal = 120, 400
