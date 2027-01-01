package agent

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
)

// Personal details in page content are replaced by placeholders such as [email-1]
// before anything is sent. The model can use a placeholder like the value itself:
// the browser puts the real one back when it types or opens something, and when
// the answer is shown. What the user wrote in the chat is left alone.
type secrets struct {
	value  map[string]string          // placeholder → value
	name   map[string]string          // value → placeholder
	origin map[string]map[string]bool // placeholder → sites it was seen on
	shown  map[string]bool            // placeholders the user let the AI see
	count  map[string]int
}

type span struct {
	from, to int
	kind     string
}

var (
	emailRe    = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`)
	ibanRe     = regexp.MustCompile(`\b[A-Z]{2}\d{2}(?: ?[A-Z0-9]{2,4}){3,8}\b`)
	documentRe = regexp.MustCompile(`(?i)\b(?:passport|civil id|national id|id card|id number|iqama|social security|ssn)\b[^\n\d]{0,24}?\b([A-Z]{0,2}\d{6,14})\b`)
	digitsRe   = regexp.MustCompile(`\+?\(?\d[\d ().-]{5,26}\d`)
	ssnRe      = regexp.MustCompile(`^\d{3}-\d{2}-\d{4}$`)
	kuwaitRe   = regexp.MustCompile(`^(?:[569]\d{3}|2[2-5]\d{2})[ -]?\d{4}$`)
	usPhoneRe  = regexp.MustCompile(`^\(?\d{3}\)?[ .-]{1,2}\d{3}[ .-]\d{4}$`)
	holderRe   = regexp.MustCompile(`(?i)(?:\[|%5B)((?:email|phone|id|card|account)-\d+)(?:\]|%5D)`)
)

// personal finds emails, phone numbers, ID numbers, cards and bank accounts.
func personal(s string) (out []span) {
	// Match on one byte per character, with Arabic digits read as Latin ones.
	asc, at := make([]byte, 0, len(s)), make([]int, 0, len(s)+1)
	for i, r := range s {
		switch {
		case r >= '٠' && r <= '٩':
			r = r - '٠' + '0'
		case r >= '۰' && r <= '۹':
			r = r - '۰' + '0'
		case r == '\u00a0' || r == '\u202f':
			r = ' '
		case r == '\u2010' || r == '\u2011':
			r = '-'
		case r > 126:
			r = 1
		}
		asc, at = append(asc, byte(r)), append(at, i)
	}
	at = append(at, len(s))
	taken := func(f, t int) bool {
		return slices.ContainsFunc(out, func(x span) bool { return at[f] < x.to && x.from < at[t] })
	}
	add := func(f, t int, kind string) {
		if !taken(f, t) {
			out = append(out, span{at[f], at[t], kind})
		}
	}
	for _, m := range emailRe.FindAllIndex(asc, -1) {
		add(m[0], m[1], "email")
	}
	for _, m := range ibanRe.FindAllIndex(asc, -1) {
		for end := m[1]; end-m[0] >= 15; end-- { // a following word may have been swept in
			if validIBAN(string(asc[m[0]:end])) {
				add(m[0], end, "account")
				break
			}
		}
	}
	for _, m := range documentRe.FindAllSubmatchIndex(asc, -1) {
		add(m[2], m[3], "id")
	}
	for _, m := range digitsRe.FindAllIndex(asc, -1) {
		if m[0] > 0 && strings.IndexByte("/=&_.%#-,$@", asc[m[0]-1]) >= 0 || m[0] > 0 && alnum(asc[m[0]-1]) || m[1] < len(asc) && (alnum(asc[m[1]]) || asc[m[1]] == '_') {
			continue // part of an address, a code or a price
		}
		// Neighbouring numbers run together, so try every group of words, longest first.
		var words [][2]int
		for i := m[0]; i < m[1]; {
			j := i
			for j < m[1] && asc[j] != ' ' {
				j++
			}
			if j > i {
				words = append(words, [2]int{i, j})
			}
			i = j + 1
		}
		for i := 0; i < len(words); i++ {
			for j := len(words) - 1; j >= i; j-- {
				if k := number(string(asc[words[i][0]:words[j][1]])); k != "" {
					add(words[i][0], words[j][1], k)
					i = j
					break
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b span) int { return a.from - b.from })
	return
}

func alnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func digits(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

func number(s string) string {
	d := digits(s)
	n := len(d)
	switch {
	case s[0] == '+' && n >= 8 && n <= 15, strings.HasPrefix(s, "00") && n >= 11 && n <= 17:
		return "phone"
	case n >= 13 && n <= 19 && luhn(d):
		return "card"
	case n == 12 && civilID(d), n == 15 && strings.HasPrefix(d, "784"), ssnRe.MatchString(s):
		return "id"
	case kuwaitRe.MatchString(s), usPhoneRe.MatchString(s):
		return "phone"
	}
	return ""
}

func luhn(d string) bool {
	sum := 0
	for i := range len(d) {
		x := int(d[len(d)-1-i] - '0')
		if i%2 == 1 {
			if x *= 2; x > 9 {
				x -= 9
			}
		}
		sum += x
	}
	return sum%10 == 0 && strings.Trim(d, "0") != ""
}

// civilID checks a Kuwaiti civil ID: century, birth date and check digit.
func civilID(d string) bool {
	if d[0] != '2' && d[0] != '3' || d[3:5] < "01" || d[3:5] > "12" || d[5:7] < "01" || d[5:7] > "31" {
		return false
	}
	sum := 0
	for i, w := range []int{2, 1, 6, 3, 7, 9, 10, 5, 8, 4, 2} {
		sum += w * int(d[i]-'0')
	}
	return 11-sum%11 == int(d[11]-'0')
}

func validIBAN(s string) bool {
	s = strings.ReplaceAll(s, " ", "")
	if len(s) < 15 || len(s) > 34 {
		return false
	}
	var b strings.Builder
	for _, c := range s[4:] + s[:4] {
		if c >= 'A' {
			fmt.Fprint(&b, c-'A'+10)
		} else {
			b.WriteRune(c)
		}
	}
	n, ok := new(big.Int).SetString(b.String(), 10)
	return ok && new(big.Int).Mod(n, big.NewInt(97)).Int64() == 1
}

// hide replaces personal details in content from the given sites.
func (a *Agent) hide(text string, sites []string) string {
	if !a.Settings().HidePersonal {
		return text
	}
	var out strings.Builder
	done := 0
	for _, p := range personal(text) {
		v := text[p.from:p.to]
		if a.said(v) {
			continue // the user gave it to the AI
		}
		a.mu.Lock()
		h := &a.hidden
		if h.value == nil {
			*h = secrets{map[string]string{}, map[string]string{}, map[string]map[string]bool{}, map[string]bool{}, map[string]int{}}
		}
		n := h.name[v]
		fresh := n == ""
		if fresh {
			h.count[p.kind]++
			n = fmt.Sprintf("%s-%d", p.kind, h.count[p.kind])
			h.name[v], h.value[n], h.origin[n] = n, v, map[string]bool{}
		}
		for _, s := range sites {
			h.origin[n][strings.TrimSuffix(s, signedOut)] = true
		}
		shown := h.shown[n]
		a.mu.Unlock()
		if fresh {
			a.emit(Event{Type: "hidden", Text: "[" + n + "]", Detail: v})
		}
		if shown {
			continue
		}
		out.WriteString(text[done:p.from] + "[" + n + "]")
		done = p.to
	}
	return out.String() + text[done:]
}

// unhide puts real values back into what the model wrote, for use on this Mac.
func (a *Agent) unhide(args map[string]any) map[string]any {
	a.used = nil
	out := map[string]any{}
	for k, v := range args {
		if s, ok := v.(string); ok {
			v = holderRe.ReplaceAllStringFunc(s, func(m string) string {
				n := strings.ToLower(holderRe.FindStringSubmatch(m)[1])
				a.mu.Lock()
				defer a.mu.Unlock()
				x, ok := a.hidden.value[n]
				if !ok {
					return m
				}
				if !slices.Contains(a.used, n) {
					a.used = append(a.used, n)
				}
				if k == "url" {
					return queryEscape(x)
				}
				return x
			})
		}
		out[k] = v
	}
	return out
}

// leak says whether the current action gives a site details it did not show itself.
func (a *Agent) leak(site string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.ContainsFunc(a.used, func(n string) bool { return !a.hidden.origin[n][site] })
}

// reveal lets the user decide whether the AI may see hidden details.
func (a *Agent) reveal(ctx context.Context, names []string, why string) (output, error) {
	var vals, lines, sites []string
	a.mu.Lock()
	for _, n := range names {
		n = strings.Trim(strings.ToLower(n), "[] ")
		if v := a.hidden.value[n]; v != "" && len(vals) < 20 {
			vals, lines, names = append(vals, v), append(lines, "["+n+"] is "+v), append(names, n)
			for s := range a.hidden.origin[n] {
				sites = append(sites, s)
			}
		}
	}
	a.mu.Unlock()
	if len(vals) == 0 {
		return output{}, fmt.Errorf("no such placeholder; use names like email-1")
	}
	if err := a.approve(ctx, "Let the AI see "+strings.Join(vals, ", ")+"?", verdict{why: "These were hidden. Showing them sends them through OpenRouter to " + vendor(a.model()) + ". " + clip(why, 200), always: true, nav: true}, ""); err != nil {
		return output{}, err
	}
	a.mu.Lock()
	for _, n := range names {
		if a.hidden.shown != nil {
			a.hidden.shown[n] = true
		}
	}
	a.mu.Unlock()
	return output{text: strings.Join(lines, "\n"), sites: sites}, nil
}
