package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

// The assistant can use the image, speech and video models itself. It costs money and may
// reach another company, so the user says yes to each one.

// favored come first when the user has not used any model of a kind.
var favored = map[string][]string{
	"image":         {"google/gemini-3.1-flash-image", "google/", "openai/"},
	"speech":        {"google/gemini-3.8-flash-tts", "google/", "elevenlabs/"},
	"music":         {"google/lyria-4", "google/"},
	"video":         {"google/veo-3.1-lite", "google/veo-3.1-fast"},
	"transcription": {"openai/whisper-large-v3-turbo", "openai/whisper", "openai/"},
}

// Choose finds the model for a kind of work: the one asked for, one the user pinned or
// used lately, or a sensible one. Models that keep nothing come first.
func (c *Client) Choose(ctx context.Context, s settings.Settings, kind, want string) (m Special, err error) {
	l, err := c.Specials(ctx, kind)
	if err != nil {
		return m, err
	}
	find := func(ok func(Special) bool) bool {
		i := slices.IndexFunc(l, ok)
		if i >= 0 {
			m = l[i]
		}
		return i >= 0
	}
	if want != "" && find(func(x Special) bool { return x.ID == want }) {
		return m, nil
	}
	for _, a := range s.AIs {
		if a.Kind == kind && find(func(x Special) bool { return x.ID == a.ID }) {
			return m, nil
		}
	}
	for _, safe := range []bool{true, false} {
		for _, p := range append(slices.Clone(favored[kind]), "") {
			if find(func(x Special) bool { return strings.HasPrefix(x.ID, p) && (x.ZDR || !safe) && x.plain() }) {
				return m, nil
			}
		}
	}
	return m, errors.New("OpenRouter offers no model for this now")
}

// plain: words alone are enough to use it, or a recording for a transcription.
func (m Special) plain() bool {
	for _, f := range m.Fields {
		if f.Need && f.When == "" && f.Type != "text" && m.Kind != "transcription" {
			return false
		}
	}
	return true
}

func (c *Client) special(ctx context.Context, kind, id string) (Special, error) {
	l, err := c.Specials(ctx, kind)
	if err != nil {
		return Special{}, err
	}
	i := slices.IndexFunc(l, func(m Special) bool { return m.ID == id })
	if i < 0 {
		return Special{}, errors.New("OpenRouter no longer offers this model.")
	}
	return l[i], nil
}

// fill puts the assistant's wishes in the form, leaving out what the model does not offer.
func (m Special) fill(text string, more map[string]string) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	put := func(k string, v any) { out[k], _ = json.Marshal(v) }
	for _, f := range m.Fields {
		switch {
		case f.Type == "text" && f.Need, f.Name == "prompt", f.Name == "input":
			put(f.Name, text)
		case f.Type == "toggle":
			put(f.Name, f.Start == "true")
		case more[f.Name] != "" && f.Type == "choice":
			if slices.ContainsFunc(f.Values, func(o Option) bool { return o.Value == more[f.Name] }) {
				put(f.Name, more[f.Name])
			}
		case more[f.Name] != "":
			put(f.Name, more[f.Name])
		case f.Name == "duration": // the shortest, unless asked
			for _, o := range f.Values {
				if o.Value != "" {
					put(f.Name, o.Value)
					break
				}
			}
		case f.Start != "":
			put(f.Name, f.Start)
		}
	}
	return out
}

func (a *Agent) media(ctx context.Context, args map[string]any) (output, error) {
	kind, text := str(args, "kind"), strings.TrimSpace(str(args, "text"))
	verb := map[string]string{"image": "Make a picture", "speech": "Read this aloud", "video": "Make a video", "music": "Make a song"}[kind]
	if verb == "" {
		return output{}, errors.New("kind must be image, speech, music or video")
	}
	if text == "" {
		return output{}, errors.New("text is empty")
	}
	s := a.Settings()
	m, err := a.Client.Choose(ctx, s, kind, str(args, "model"))
	if err != nil {
		return output{}, err
	}
	vals := m.fill(text, map[string]string{"aspect_ratio": str(args, "shape"), "duration": str(args, "seconds"), "voice": str(args, "voice"), "instructions": str(args, "style")})
	cost := a.Client.Estimate(ctx, kind, m.ID, vals)
	a.mu.Lock()
	sites := sitesOf(a.msgs)
	a.mu.Unlock()
	detail := []string{clip(text, 600), "", "Cost: " + cost.String()}
	if s.ZDR && !m.ZDR {
		detail = append(detail, "Its providers may keep this text. Your zero data retention setting normally blocks that.")
	}
	if len(sites) > 0 && !a.may(m.ID, sites) {
		detail = append(detail, "The text comes from a chat that also holds content from "+strings.Join(sites, ", ")+".")
	}
	over := error(nil)
	if over = a.Client.Gate(ctx, cost.High); over != nil {
		if !errors.As(over, new(OverLimit)) {
			return output{}, over
		}
		detail = append(detail, over.Error())
	}
	v, err := a.ask(ctx, Event{Kind: "make", Text: verb + " with " + cut(m.Name) + "?", Detail: strings.Join(detail, "\n"), Options: []string{"Yes", "No"}})
	if err != nil {
		return output{}, err
	}
	if v != "Yes" {
		return output{}, fmt.Errorf("%w to make this", errDeclined)
	}
	id := a.id()
	out, err := a.Client.Make(ctx, s, kind, m.ID, vals, Consent{Keep: true, Over: over != nil}, func(string) {})
	a.spend(out.Cost)
	if err != nil {
		return output{}, err
	}
	a.emit(Event{Type: "made", ID: id, Kind: kind, Text: m.Name, Detail: m.ID, Cost: out.Cost, Out: &out})
	return output{text: "Done. The user sees the result in this chat, where they can save it. You cannot see or hear it yourself."}, nil
}

// cut drops the maker from a model's name.
func cut(name string) string {
	_, s, ok := strings.Cut(name, ": ")
	return cmp.Or(map[bool]string{true: s}[ok], name)
}
