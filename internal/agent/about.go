package agent

import (
	"regexp"
	"strings"
)

var (
	mdLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	uses   = []struct {
		label string
		find  *regexp.Regexp
	}{
		{"coding", regexp.MustCompile(`(?i)\bcod(e|ing)\b|software|programming`)},
		{"agents and browsing", regexp.MustCompile(`(?i)\bagent|tool[- ](calling|use)|computer use|browser use`)},
		{"hard reasoning", regexp.MustCompile(`(?i)(complex|deep|advanced|strong|hard\w*|enhanced)[^.]{0,30}(reason|problem|project|work)|mathemat|\bmath\b|reasoning model`)},
		{"research", regexp.MustCompile(`(?i)research(ing)? (tasks|work|and)|deep research|knowledge work|web search`)},
		{"writing", regexp.MustCompile(`(?i)creativ|writing|role-?play|stor(y|ies|ytelling)|prose`)},
		{"chat", regexp.MustCompile(`(?i)\bchat\b|dialogue|conversation`)},
		{"summaries", regexp.MustCompile(`(?i)summari[sz]`)},
		{"many languages", regexp.MustCompile(`(?i)multilingual|translation|languages`)},
		{"quick and cheap jobs", regexp.MustCompile(`(?i)\bfast|low[- ]latency|lower latency|latency-sensitive|cost[-‑ ]?(efficient|sensitive|effective)|low-cost|high-volume|lightweight|efficient`)},
	}
)

// about turns OpenRouter's description into plain text and names what the model is
// good for, going by the words the description uses.
func about(desc string) (text, good string) {
	text = mdLink.ReplaceAllString(desc, "$1")
	text = strings.NewReplacer("`", "", "**", "").Replace(text)
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > 340 {
		text = strings.TrimSpace(string(r[:340])) + "…"
	}
	var l []string
	for _, u := range uses {
		if len(l) < 4 && u.find.MatchString(text) {
			l = append(l, u.label)
		}
	}
	return text, strings.Join(l, ", ")
}
