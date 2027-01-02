package browser

// note is a short message over the page. look is what it means (good, need, bad, wait or
// nothing) and, after a space, a picture if the usual one does not fit.
type note struct {
	Text  string           `json:"text"`
	Look  string           `json:"look,omitempty"`
	Label string           `json:"label,omitempty"` // of a button that puts it right
	Do    []map[string]any `json:"do,omitempty"`    // what the button asks for
}

func tip(look, text string) note { return note{Text: text, Look: look} }

// with adds the button. Each step is a command as the interface sends it.
func (n note) with(label string, do ...map[string]any) note {
	n.Label, n.Do = label, do
	return n
}
