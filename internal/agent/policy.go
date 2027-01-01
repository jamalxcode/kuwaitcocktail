package agent

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

// Element is what page.js reports about a control. The browser, not the model,
// uses it to decide whether an action needs the user's approval, so text on a
// malicious page cannot talk its way past the check.
type Element struct {
	Role       string `json:"role"`
	Name       string `json:"name"`
	Tag        string `json:"tag"`
	Type       string `json:"type"`
	Href       string `json:"href"`
	Secret     bool   `json:"secret"`
	Submits    bool   `json:"submits"`
	Disabled   bool   `json:"disabled"`
	Method     string `json:"method"`
	Form       string `json:"form"`
	FormSecret bool   `json:"formSecret"`
	Search     bool   `json:"search"`
}

var consequential = regexp.MustCompile(`(?i)\b(buy|purchase|pay|order now|place (your )?order|complete order|check ?out|donate|subscribe|unsubscribe|send|submit|post|publish|share|reply|comment|tweet|delete|remove|erase|discard|deactivate|transfer|withdraw|deposit|trade|sell|bid|confirm|accept|agree|i agree|authori[sz]e|allow|grant|approve|sign ?up|register|create (an )?account|book( now)?|reserve|apply|invite|merge|deploy|install|cancel (order|subscription|booking|plan|membership))\b` +
	`|شراء|اشتر|ادفع|دفع|إرسال|ارسال|أرسل|نشر|حذف|إزالة|تأكيد|موافق|أوافق|تحويل|اشتراك|تسجيل|احجز|حجز|طلب`)

func wordy(s string) bool { return consequential.MatchString(s) }

// judgeClick returns why a click needs approval, or "".
func judgeClick(e Element) string {
	n := len(strings.Fields(e.Name))
	link := e.Href != "" && !strings.HasPrefix(e.Href, "javascript:")
	switch {
	case link && (strings.HasPrefix(e.Href, "http")) && n > 4:
		return "" // a headline that happens to contain "buy" is just a link
	case wordy(e.Name) && n <= 15:
		return "this looks like it commits to something"
	case e.Submits && e.FormSecret:
		return "this submits a form with a password or payment details"
	case e.Submits && strings.EqualFold(e.Method, "post") && !e.Search:
		return "this submits a form"
	case e.Name == "" && e.Submits && !e.Search:
		return "this submits a form"
	}
	return ""
}

func judgeKey(key string, mods []string, f *Element) string {
	k := strings.ToLower(key)
	if len(mods) > 0 && !(len(mods) == 1 && mods[0] == "shift") && k != "enter" {
		return "" // shortcuts such as cmd+a
	}
	if k != "enter" && k != "space" || f == nil {
		return ""
	}
	if f.Role == "button" || f.Role == "link" {
		return judgeClick(*f)
	}
	if k == "space" || f.Search {
		return ""
	}
	if f.FormSecret || f.Secret {
		return "this submits a form with a password or payment details"
	}
	if strings.EqualFold(f.Method, "post") || wordy(f.Form) {
		return "this submits a form"
	}
	if f.Role == "textbox" && (f.Tag != "INPUT") {
		return "Enter may send what was typed"
	}
	return ""
}

// judgeURL guards the two ways an address can do harm: reaching devices on the
// user's network, and smuggling page content out in a query string.
func judgeURL(raw string, known func(site string) bool) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("only http and https addresses can be opened")
	}
	if u.User != nil {
		return "", fmt.Errorf("addresses with embedded credentials are not allowed")
	}
	if privacy.Local(raw) {
		return "this address is on your own computer or network", nil
	}
	if len(u.RawQuery)+len(u.Path)+len(u.Fragment) > 180 && !known(privacy.Site(raw)) {
		return "this address carries a lot of data to a site you have not visited", nil
	}
	return "", nil
}

// needs folds a reason into the user's approval mode.
func needs(mode, reason string) (string, bool) {
	switch mode {
	case settings.ApproveNone:
		return "", false
	case settings.ApproveAll:
		if reason == "" {
			reason = "you asked to approve every action"
		}
		return reason, true
	}
	return reason, reason != ""
}
