package browser

// note is a short message over the page. look is what it means (good, need, bad, wait or
// nothing) and, after a space, a picture if the usual one does not fit.
type note struct {
	Text  string           `json:"text"`
	Look  string           `json:"look,omitempty"`
	Label string           `json:"label,omitempty"` // of a button that puts it right
	Do    []map[string]any `json:"do,omitempty"`    // what the button asks for
	Count int              `json:"count,omitempty"` // a total that just went up
}

func tip(look, text string) note { return note{Text: text, Look: look} }

// with adds the button. Each step is a command as the interface sends it.
func (n note) with(label string, do ...map[string]any) note {
	n.Label, n.Do = label, do
	return n
}

// working shows a job in the background until end is called: on the button of its tool, on
// its tab, and with say in a message that stays. ok is whether it worked.
func (a *App) working(win int, key, tool string, tab int, say string) (end func(ok bool)) {
	a.toWin(win, "work", map[string]any{"key": key, "tool": tool, "tab": tab, "say": say, "sign": true})
	return func(ok bool) {
		a.toWin(win, "work", map[string]any{"key": key, "end": map[bool]string{true: "ok", false: "bad"}[ok]})
	}
}
