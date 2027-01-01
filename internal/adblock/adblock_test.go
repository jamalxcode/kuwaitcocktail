package adblock

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type rule struct {
	Trigger struct {
		URL    string   `json:"url-filter"`
		Types  []string `json:"resource-type"`
		Load   []string `json:"load-type"`
		If     []string `json:"if-domain"`
		Unless []string `json:"unless-domain"`
		Frame  []string `json:"load-context"`
	}
	Action struct{ Type, Selector string }
}

func rules(t *testing.T, s string) (r []rule) {
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		t.Fatal(err)
	}
	return
}

func TestBlock(t *testing.T) {
	r := rules(t, Block(`! comment
||ads.example^
/banner/*/ad.$image,~third-party,domain=a.com|b.com
-sponsor.$~script,third-party
@@||ads.example/ok.js$script,domain=c.com
@@||free.example^$document
@@||quiet.example^$generichide
||x.example^$popup
||x.example/a$domain=a.com|~b.a.com
/ad[0-9]+/
a
`))
	got := ""
	for _, x := range r {
		got += fmt.Sprintf("%s%v%v%v%v%s\n", x.Trigger.URL, x.Trigger.Types, x.Trigger.Load, x.Trigger.If, x.Trigger.Frame, x.Action.Type)
	}
	want := `^https?://([^/:]+\.)?ads\.example[/:?][][third-party][][]block
/banner/.*/ad\.[image][first-party][*a.com *b.com][]block
-sponsor\.[fetch font image media other ping style-sheet websocket][third-party][][]block
-sponsor\.[document][third-party][][child-frame]block
^https?://([^/:]+\.)?ads\.example/ok\.js[script][][*c.com][]ignore-previous-rules
.*[][][*free.example][]ignore-previous-rules
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestHide(t *testing.T) {
	r := rules(t, Hide(`##.ad
###box
~shop.com##.promo
a.com,b.com##.top
a.com#@#.top
c.com#@#.ad
@@||quiet.example^$generichide
@@||none.example^$elemhide
d.com##div:has(> p:has(.x))
d.com##p:-abp-contains(ad)
e.com##div:has(.ad)
`))
	got := ""
	for _, x := range r {
		got += fmt.Sprintf("%s%v%v%s\n", x.Action.Selector, x.Trigger.If, x.Trigger.Unless, x.Action.Type)
	}
	want := `.ad[][*c.com]css-display-none
.promo[][*shop.com]css-display-none
#box[][]css-display-none
[*quiet.example][]ignore-previous-rules
.top[*b.com][]css-display-none
div:has(.ad)[*e.com][]css-display-none
[*none.example][]ignore-previous-rules
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// The real list: WebKit's limits, and that ordinary addresses pass.
func TestList(t *testing.T) {
	block, hide := rules(t, Block(List)), rules(t, Hide(List))
	if len(block) < 50000 || len(block) > 150000 || len(hide) < 5000 || len(hide) > 150000 {
		t.Fatal(len(block), len(hide))
	}
	for _, x := range append(block, hide...) {
		if strings.ContainsFunc(x.Trigger.URL, func(r rune) bool { return r > 126 }) || slices.Contains(x.Trigger.Types, "document") && len(x.Trigger.Frame) == 0 {
			t.Fatal(x)
		}
	}
	if b, h := rules(t, Block(Cookies)), rules(t, Hide(Cookies)); len(b) < 800 || len(h) < 3000 || !strings.Contains(Hide(Cookies), "#onetrust-banner-sdk") {
		t.Error("cookie banners", len(b), len(h))
	} else {
		block = append(block, b...)
	}
	if !strings.Contains(List, "||ad.doubleclick.net^") {
		t.Error("the largest of them is missing")
	}
	var any []*regexp.Regexp // rules for every site and kind
	for _, x := range block {
		if x.Action.Type == "block" && len(x.Trigger.If) == 0 && !strings.HasPrefix(x.Trigger.URL, anyHost) {
			any = append(any, regexp.MustCompile("(?i)"+x.Trigger.URL))
		}
	}
	for _, u := range []string{"https://github.com/golang/go/issues", "https://www.bbc.com/news/world", "https://cdn.jsdelivr.net/npm/vue/dist/vue.js",
		"https://example.com/images/header.png", "https://example.com/download/file.zip", "https://example.com/readme.html", "https://shop.example.com/cart/add?id=1"} {
		for _, r := range any {
			if r.MatchString(u) {
				t.Error("blocked:", u, r)
			}
		}
	}
}
