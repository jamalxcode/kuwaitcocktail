package agent

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

// Specialized models do one thing other than chat. OpenRouter says what each one
// accepts; that becomes a form, and the filled form becomes the request.

// Kinds are the things specialized models do, with where OpenRouter lists them.
var kinds = map[string]struct{ list, purpose string }{
	"image":         {"/images/models", "Make a picture"},
	"video":         {"/videos/models", "Make a video"},
	"speech":        {"/audio/speech/models", "Read text aloud"},
	"music":         {"/models?output_modalities=audio", "Make a song"},
	"transcription": {"/audio/transcriptions/models", "Turn a recording into text"},
	"decisions":     {"/models?output_modalities=decisions", "Decide"},
	"embeddings":    {"/embeddings/models", "Compare meaning"},
	"rerank":        {"/rerank/models", "Rank texts"},
}

type Special struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Kind   string  `json:"kind"`
	About  string  `json:"about"`
	ZDR    bool    `json:"zdr"`
	Price  string  `json:"price"` // "" when OpenRouter's figures do not say it plainly
	Fields []Field `json:"fields"`

	sounds []string       // the formats a speech model gives
	part   int            // letters a speech model reads in one request
	prices map[string]any // as OpenRouter lists them
}

// Field is one thing to fill in.
type Field struct {
	Name   string   `json:"name"`
	Label  string   `json:"label"`
	Type   string   `json:"type"` // text, line, lines, link, choice, number, toggle or files
	Values []Option `json:"values,omitempty"`
	Min    float64  `json:"min,omitempty"`
	Max    float64  `json:"max,omitempty"` // of a number, or how many files
	Whole  bool     `json:"whole,omitempty"`
	Need   bool     `json:"need,omitempty"`
	Hint   string   `json:"hint,omitempty"`
	Accept string   `json:"accept,omitempty"`
	Start  string   `json:"start,omitempty"`
	More   bool     `json:"more,omitempty"` // shown under More options
	When   string   `json:"when,omitempty"` // only for this answer to the "type" field
}

type Option struct {
	Value string `json:"v"`
	Text  string `json:"t"`
}

// Input is a file the user chose.
type Input struct {
	Name string `json:"name"`
	Data string `json:"data"` // data URL
}

// Output is what a model made: files, text, rows of results, or several of these.
type Output struct {
	Files []File  `json:"files"`
	Text  string  `json:"text"`
	Rows  []Row   `json:"rows"`
	Cost  float64 `json:"cost"`
}

type File struct {
	Name string `json:"name"`
	Mime string `json:"mime"`
	Data []byte `json:"data"`
}

type Row struct {
	Label string  `json:"label"`
	Value string  `json:"value"`
	Share float64 `json:"share"` // 0 to 1, for the bar
}

type limits struct {
	Min *float64 `json:"min"`
	Max *float64 `json:"max"`
}

type offer struct {
	Type   string `json:"type"`
	Values []any  `json:"values"`
	limits
}

type listed struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	About string `json:"description"`
	Arch  struct {
		In []string `json:"input_modalities"`
	} `json:"architecture"`
	In []struct {
		Type     string `json:"type"`
		Turns    string `json:"turns"`
		Chars    int    `json:"max_characters"`
		Supports struct {
			Count *limits `json:"references"`
			Role  *offer  `json:"role"`
		} `json:"supported_inputs"`
	} `json:"input_modalities"`
	Out []struct {
		Type      string           `json:"type"`
		Params    map[string]offer `json:"supported_parameters"`
		Languages []string         `json:"languages"`
	} `json:"output_modalities"`

	// Video models only.
	Resolutions []string          `json:"supported_resolutions"`
	Qualities   []string          `json:"supported_qualities"`
	Ratios      []string          `json:"supported_aspect_ratios"`
	Durations   []int             `json:"supported_durations"`
	Frames      []string          `json:"supported_frame_images"`
	Tasks       []string          `json:"supported_tasks"`
	Required    []string          `json:"required_input_modalities"`
	Sound       bool              `json:"generate_audio"`
	Seed        bool              `json:"seed"`
	Creativity  []int             `json:"creativity"`
	Upscale     *limits           `json:"upscale_factor"`
	Params      any               `json:"supported_parameters"` // a list, or an object for pictures
	Prices      map[string]string `json:"pricing_skus"`
	Rates       map[string]any    `json:"pricing"`
}

// Specials lists the models of one kind, fetched at most once per session.
func (c *Client) Specials(ctx context.Context, kind string) ([]Special, error) {
	k, ok := kinds[kind]
	if !ok {
		return nil, errors.New("unknown kind of model")
	}
	c.spMu.Lock()
	defer c.spMu.Unlock()
	if l := c.specials[kind]; l != nil {
		return l, nil
	}
	z, err := c.retention(ctx)
	if err != nil {
		return nil, err
	}
	var raw struct {
		Data []listed `json:"data"`
	}
	if err := c.get(ctx, k.list, "Load model list", "", &raw); err != nil {
		return nil, err
	}
	out := []Special{}
	for _, m := range raw.Data {
		if strings.HasSuffix(m.ID, ":batch") {
			continue
		}
		text, _ := about(m.About)
		x := Special{ID: m.ID, Name: m.Name, Kind: kind, About: text, ZDR: z[m.ID], Price: perSecond(m.Prices), Fields: m.fields(kind), prices: m.Rates}
		if kind == "video" {
			x.prices = map[string]any{}
			for k, v := range m.Prices {
				x.prices[k] = v
			}
		}
		if kind == "speech" {
			x.sounds, x.part = m.sounds()
		}
		if kind == "music" {
			if !sings.MatchString(m.ID + " " + m.Name + " " + m.About) {
				continue // it talks
			}
			x.Price = each(m.Rates["request"], "song")
		}
		out = append(out, x)
	}
	slices.SortFunc(out, func(a, b Special) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	if c.specials == nil {
		c.specials = map[string][]Special{}
	}
	c.specials[kind] = out
	return out, nil
}

// sings tells music models from those that only answer aloud; OpenRouter lists them together.
var sings = regexp.MustCompile(`(?i)\b(music|songs?|lyria)\b`)

// perSecond reads the price of a second of finished video. Some models are priced in
// other ways; then nothing is said rather than something wrong.
func perSecond(p map[string]string) string {
	lo, hi := math.Inf(1), 0.0
	for k, v := range p {
		n, err := strconv.ParseFloat(v, 64)
		switch {
		case err != nil || n <= 0:
			continue
		case strings.HasPrefix(k, "duration_seconds"), strings.HasPrefix(k, "video_output_seconds"):
		case strings.HasPrefix(k, "cents_per_video_output_second"), strings.HasPrefix(k, "cents_per_second_output"):
			n /= 100
		default:
			continue
		}
		lo, hi = min(lo, n), max(hi, n)
	}
	f := func(n float64) string {
		if s := strconv.FormatFloat(math.Round(n*1000)/1000, 'f', -1, 64); len(s) > 4 {
			return "$" + s
		}
		return fmt.Sprintf("$%.2f", n)
	}
	switch {
	case hi == 0:
		return ""
	case f(lo) == f(hi):
		return f(lo) + " per second"
	}
	return f(lo) + " to " + f(hi) + " per second"
}

func options(first string, vals []string) (out []Option) {
	if first != "" {
		out = append(out, Option{"", first})
	}
	for _, v := range vals {
		if v != "" && !(first != "" && v == "auto") {
			out = append(out, Option{v, v})
		}
	}
	return
}

func (p offer) strings() (out []string) {
	for _, v := range p.Values {
		out = append(out, fmt.Sprint(v))
	}
	return
}

func (n limits) or(lo, hi float64) (float64, float64) {
	if n.Min != nil {
		lo = *n.Min
	}
	if n.Max != nil {
		hi = *n.Max
	}
	return lo, hi
}

const auto = "Model’s choice"

func (m listed) fields(kind string) (f []Field) {
	var ps map[string]offer
	var langs []string
	for _, o := range m.Out {
		if o.Type == kind {
			ps, langs = o.Params, o.Languages
		}
	}
	takes, count, free, chars := map[string]bool{}, map[string]limits{}, true, 0
	for _, t := range m.Arch.In {
		takes[t] = true
	}
	for _, i := range m.In {
		takes[i.Type] = true
		if i.Supports.Count != nil {
			count[i.Type] = *i.Supports.Count
		}
		if i.Type == "image" && i.Supports.Role != nil {
			free = slices.Contains(i.Supports.Role.strings(), "reference")
		}
		if i.Type == "text" {
			chars = i.Chars
		}
	}
	add := func(x Field) { f = append(f, x) }
	pick := func(name, label string, vals []string, more bool) {
		if o := options(auto, vals); len(o) > 2 {
			add(Field{Name: name, Label: label, Type: "choice", Values: o, More: more})
		}
	}
	files := func(name, label, accept string, lo, hi float64, more bool) {
		add(Field{Name: name, Label: label, Type: "files", Accept: accept, Min: lo, Max: hi, Need: lo > 0, More: more})
	}
	seed := Field{Name: "seed", Label: "Seed", Type: "number", Whole: true, Max: 2147483647, More: true, Hint: "The same number gives a similar result again"}

	switch kind {
	case "image":
		if takes["text"] || len(takes) == 0 {
			add(Field{Name: "prompt", Label: "Describe the picture", Type: "text", Need: true})
		}
		if takes["image"] {
			lo, hi := count["image"].or(0, 1)
			if !takes["text"] {
				lo = max(lo, 1)
			}
			if hi > 0 {
				files("pictures", "Pictures to edit or follow", "image/*", lo, hi, false)
			}
		}
		pick("aspect_ratio", "Shape", ps["aspect_ratio"].strings(), false)
		pick("resolution", "Size", ps["resolution"].strings(), false)
		pick("quality", "Quality", ps["quality"].strings(), false)
		if lo, hi := ps["n"].or(1, 1); hi > 1 {
			add(Field{Name: "n", Label: "How many", Type: "number", Whole: true, Min: lo, Max: hi, Start: "1"})
		}
		pick("background", "Background", ps["background"].strings(), true)
		pick("output_format", "File type", ps["output_format"].strings(), true)
		if _, ok := ps["seed"]; ok {
			add(seed)
		}

	case "video":
		need := func(t string) bool { return slices.Contains(m.Required, t) }
		if takes["text"] {
			add(Field{Name: "prompt", Label: "Describe the video", Type: "text", Need: need("text")})
		}
		one := func(t string) float64 {
			if need(t) {
				return 1
			}
			return 0
		}
		left := one("image")
		if slices.Contains(m.Frames, "first_frame") {
			files("first", "First picture", "image/*", left, 1, false)
			left = 0
		}
		if slices.Contains(m.Frames, "last_frame") {
			files("last", "Last picture", "image/*", 0, 1, false)
		}
		if takes["image"] && (free || takes["video"] || takes["audio"]) {
			_, hi := count["image"].or(0, 4)
			files("pictures", "Pictures to follow", "image/*", left, hi, len(m.Frames) > 0)
		}
		for _, t := range []struct {
			name, label string
			file        bool
		}{
			// The rest only take files from a public address (OpenRouter's docs, Reference URLs).
			{"video", "Video to start from", strings.HasPrefix(m.ID, "google/gemini-omni")},
			{"audio", "Sound to follow", strings.HasPrefix(m.ID, "heygen/") && !strings.HasSuffix(m.ID, "avatar-iv")},
		} {
			if !takes[t.name] {
				continue
			}
			if t.file {
				files(t.name, t.label, t.name+"/*", one(t.name), 1, !need(t.name))
			} else {
				add(Field{Name: t.name, Label: t.label, Type: "link", Need: need(t.name), More: !need(t.name), Hint: "This model only takes a public https address, not a file"})
			}
		}
		secs := []Option{{"", auto}}
		for _, d := range m.Durations {
			if d > 0 {
				secs = append(secs, Option{strconv.Itoa(d), strconv.Itoa(d) + " s"})
			}
		}
		if len(secs) > 2 {
			add(Field{Name: "duration", Label: "Length", Type: "choice", Values: secs})
		}
		pick("aspect_ratio", "Shape", m.Ratios, false)
		pick("resolution", "Size", m.Resolutions, false)
		pick("quality", "Quality", m.Qualities, false)
		if m.Sound {
			add(Field{Name: "generate_audio", Label: "With sound", Type: "toggle", Start: "true"})
		}
		pick("task", "Do what", m.Tasks, true)
		if m.Upscale != nil {
			lo, hi := m.Upscale.or(1, 4)
			add(Field{Name: "upscale_factor", Label: "Times larger", Type: "number", Min: lo, Max: hi})
		}
		if len(m.Creativity) > 1 {
			var v []string
			for _, n := range m.Creativity {
				v = append(v, strconv.Itoa(n))
			}
			pick("creativity", "Creativity", v, true)
		}
		if m.Seed {
			add(seed)
		}

	case "speech":
		t := Field{Name: "input", Label: "Text to read", Type: "text", Need: true, Max: float64(cmp.Or(chars, usualPart) * maxParts)} // read in parts
		if n := len(langs); n > 0 && n <= 12 {
			t.Hint = "Speaks " + strings.Join(langs, ", ")
		} else if n > 0 {
			t.Hint = fmt.Sprintf("Speaks %d languages", n)
			if slices.ContainsFunc(langs, func(l string) bool { return l == "ar" || strings.HasPrefix(l, "ar-") }) {
				t.Hint += ", with Arabic"
			}
		}
		add(t)
		if v, ok := ps["voice"]; ok && len(v.Values) > 0 {
			o := options("", v.strings())
			add(Field{Name: "voice", Label: "Voice", Type: "choice", Values: o, Start: o[0].Value})
		} else if ok {
			add(Field{Name: "voice", Label: "Voice", Type: "line", Hint: "A voice name from the maker. Some models need one"})
		}
		if _, ok := ps["instructions"]; ok {
			add(Field{Name: "instructions", Label: "How to say it", Type: "line", Hint: "For example: slow and warm"})
		}
		if v, ok := ps["speed"]; ok {
			lo, hi := v.or(0.5, 2)
			add(Field{Name: "speed", Label: "Speed", Type: "number", Min: lo, Max: hi, More: true, Hint: "1 is normal"})
		}
		if takes["audio"] {
			_, hi := count["audio"].or(1, 1)
			files("sample", "Recording of a voice to copy", "audio/*", 0, hi, true)
		}
		l := []string{"mp3"}
		for _, s := range ps["response_format"].strings() {
			if s != "pcm" && s != "mp3" {
				l = append(l, s)
			}
		}
		if len(l) > 1 {
			o := options("", l)
			add(Field{Name: "response_format", Label: "File type", Type: "choice", Values: o, Start: "mp3", More: true})
		}

	case "music":
		add(Field{Name: "prompt", Label: "Describe the song", Type: "text", Need: true, Hint: "The style, the mood, how long, and the words if you have them"})
		add(Field{Name: "instrumental", Label: "Without singing", Type: "toggle"})
		if takes["image"] {
			files("pictures", "Pictures to follow", "image/*", 0, 4, true)
		}
		if takes["audio"] {
			files("audio", "Sound to follow", "audio/*", 0, 1, true)
		}
		if l, _ := m.Params.([]any); slices.Contains(l, any("seed")) {
			add(seed)
		}

	case "transcription":
		files("file", "Recording", "audio/*", 1, 1, false)
		add(Field{Name: "language", Label: "Language", Type: "line", Hint: "Two letters such as ar or en. Leave empty to detect it"})
		if _, ok := ps["diarize"]; ok {
			add(Field{Name: "diarize", Label: "Say who is speaking", Type: "toggle"})
		}
		if slices.Contains(ps["response_format"].strings(), "verbose_json") {
			add(Field{Name: "times", Label: "Show times", Type: "toggle"})
		}
		if _, ok := ps["keyterms"]; ok {
			add(Field{Name: "keyterms", Label: "Names and special words", Type: "lines", More: true, Hint: "One on each line"})
		}

	case "decisions":
		add(Field{Name: "instructions", Label: "Question", Type: "line", Need: true, Hint: "For example: is this message spam?"})
		add(Field{Name: "type", Label: "Kind of answer", Type: "choice", Start: "noul", Values: []Option{{"noul", "Yes or no"}, {"choice", "One of my options"}, {"score", "A place on a scale"}}})
		add(Field{Name: "options", Label: "Options", Type: "lines", Need: true, When: "choice", Hint: "One on each line. To explain one, write: name: meaning"})
		add(Field{Name: "levels", Label: "Scale", Type: "lines", Need: true, When: "score", Hint: "One level on each line, lowest first"})
		add(Field{Name: "state", Label: "What to judge", Type: "text", Need: !takes["image"]})
		if takes["image"] {
			files("pictures", "Pictures to judge", "image/*", 0, 4, false)
		}

	case "embeddings":
		add(Field{Name: "input", Label: "Texts to compare", Type: "lines", Need: !takes["image"], Hint: "One on each line"})
		if takes["image"] {
			files("pictures", "Pictures to compare", "image/*", 0, 8, false)
		}

	case "rerank":
		add(Field{Name: "query", Label: "Question or search", Type: "line", Need: true})
		add(Field{Name: "documents", Label: "Texts to rank", Type: "lines", Need: true, Hint: "One on each line"})
		add(Field{Name: "top_n", Label: "Keep the best", Type: "number", Whole: true, Min: 1, Max: 1000, More: true})
	}
	return
}

// form is a filled-in form. Values that do not fit their field were refused.
type form struct {
	vals  map[string]any
	files map[string][]Input
}

func (f form) text(n string) string { s, _ := f.vals[n].(string); return s }
func (f form) on(n string) bool     { b, _ := f.vals[n].(bool); return b }
func (f form) lines(n string) (out []string) {
	for _, l := range strings.Split(f.text(n), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return
}

const maxInput = 25 << 20 // bytes in one file

func (m Special) read(raw map[string]json.RawMessage) (f form, err error) {
	f = form{map[string]any{}, map[string][]Input{}}
	kind := ""
	json.Unmarshal(raw["type"], &kind)
	for _, x := range m.Fields {
		if x.When != "" && x.When != kind {
			continue
		}
		bad := func(s string) error { return fmt.Errorf("%s: %s", x.Label, s) }
		switch r := raw[x.Name]; x.Type {
		case "toggle":
			b := false
			json.Unmarshal(r, &b)
			f.vals[x.Name] = b
			continue
		case "files":
			var l []Input
			json.Unmarshal(r, &l)
			if x.Need && len(l) < int(max(1, x.Min)) {
				return f, bad("choose a file")
			}
			if len(l) > int(x.Max) {
				return f, bad(fmt.Sprintf("at most %d", int(x.Max)))
			}
			want := strings.TrimSuffix(x.Accept, "*")
			for _, i := range l {
				if !strings.HasPrefix(i.Data, "data:"+want) || !strings.Contains(i.Data, ";base64,") {
					return f, bad(i.Name + " is not the right kind of file")
				}
				if len(i.Data) > maxInput*4/3+200 {
					return f, bad(i.Name + " is larger than 25 MB")
				}
			}
			if len(l) > 0 {
				f.files[x.Name] = l
			}
			continue
		default:
			s := ""
			json.Unmarshal(r, &s)
			if strings.TrimSpace(s) == "" {
				if x.Need {
					return f, bad("fill this in")
				}
				continue
			}
			switch x.Type {
			case "number":
				n, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", "."), 64)
				if err != nil || math.IsNaN(n) || n < x.Min || (x.Max > 0 && n > x.Max) || (x.Whole && n != math.Trunc(n)) {
					return f, bad("a number from " + strconv.FormatFloat(x.Min, 'f', -1, 64) + " to " + strconv.FormatFloat(x.Max, 'f', -1, 64))
				}
				f.vals[x.Name] = n
				continue
			case "choice":
				if !slices.ContainsFunc(x.Values, func(o Option) bool { return o.Value == s }) {
					return f, bad("choose one from the list")
				}
			case "link":
				s = strings.TrimSpace(s)
				if u, err := url.Parse(s); err != nil || u.Scheme != "https" || u.Host == "" {
					return f, bad("an address that starts with https://")
				}
			case "line":
				s = strings.TrimSpace(s)
			case "text":
				if n := len([]rune(s)); x.Max > 0 && n > int(x.Max) {
					return f, bad(fmt.Sprintf("%d characters, and this model takes %d", n, int(x.Max)))
				}
			}
			f.vals[x.Name] = s
		}
	}
	return f, nil
}

func pictureParts(l []Input) (out []any) {
	for _, i := range l {
		out = append(out, map[string]any{"type": "image_url", "image_url": map[string]any{"url": i.Data}})
	}
	return
}

var audioExt = map[string]string{"mpeg": "mp3", "mp3": "mp3", "wav": "wav", "x-wav": "wav", "wave": "wav", "vnd.wave": "wav", "mp4": "m4a", "x-m4a": "m4a", "m4a": "m4a", "aac": "aac", "x-aac": "aac", "ogg": "ogg", "flac": "flac", "x-flac": "flac", "webm": "webm", "opus": "ogg", "aiff": "aiff", "x-aiff": "aiff"}

// sound splits a data URL into its base64 data and the name of its format.
func (i Input) sound() (data, format string) {
	head, data, _ := strings.Cut(i.Data, ";base64,")
	_, sub, _ := strings.Cut(strings.SplitN(head, ";", 2)[0], "/")
	if format = audioExt[strings.ToLower(sub)]; format == "" {
		format = strings.TrimPrefix(strings.ToLower(filepath.Ext(i.Name)), ".")
	}
	return
}

// request turns a filled form into OpenRouter's path and body.
func (m Special) request(f form) (path string, b map[string]any, err error) {
	b = map[string]any{"model": m.ID}
	put := func(names ...string) {
		for _, n := range names {
			if v, ok := f.vals[n]; ok {
				b[n] = v
			}
		}
	}
	switch m.Kind {
	case "image":
		path = "/images"
		put("prompt", "aspect_ratio", "resolution", "quality", "n", "background", "output_format", "seed")
		if p := pictureParts(f.files["pictures"]); p != nil {
			b["input_references"] = p
		}
	case "video":
		path = "/videos"
		put("prompt", "aspect_ratio", "resolution", "quality", "generate_audio", "task", "upscale_factor", "seed")
		for _, n := range []string{"duration", "creativity"} {
			if s := f.text(n); s != "" {
				b[n], _ = strconv.Atoi(s)
			}
		}
		var frames []any
		for _, n := range []string{"first", "last"} {
			for _, p := range pictureParts(f.files[n]) {
				p.(map[string]any)["frame_type"] = n + "_frame"
				frames = append(frames, p)
			}
		}
		if frames != nil {
			b["frame_images"] = frames
		}
		refs := pictureParts(f.files["pictures"])
		for _, n := range []string{"video", "audio"} {
			u := f.text(n)
			if l := f.files[n]; len(l) > 0 {
				u = l[0].Data
			}
			if u != "" {
				refs = append(refs, map[string]any{"type": n + "_url", n + "_url": map[string]any{"url": u}})
			}
		}
		if refs != nil {
			b["input_references"] = refs
		}
		if b["prompt"] == nil && frames == nil && refs == nil {
			return "", nil, errors.New("Describe the video, or add a picture.")
		}
	case "speech":
		path = "/audio/speech"
		put("voice", "instructions", "speed")
		l := spoken(f.text("input"), m.part)
		if len(l) > maxParts {
			return "", nil, fmt.Errorf("Text to read: too long for this model. It would take %d requests, and %d is the most.", len(l), maxParts)
		}
		b["input"] = l[0]
		b["response_format"] = m.ask(m.wanted(f))
		var refs []any
		for _, i := range f.files["sample"] {
			d, form := i.sound()
			refs = append(refs, map[string]any{"type": "input_audio", "input_audio": map[string]any{"data": d, "format": form}})
		}
		if refs != nil {
			b["input_references"] = refs
			delete(b, "voice") // the recording is the voice
		}
	case "music":
		path = "/chat/completions"
		put("seed")
		t := f.text("prompt")
		if f.on("instrumental") {
			t += "\n\nInstrumental only, without vocals."
		}
		var say any = t
		refs := pictureParts(f.files["pictures"])
		for _, i := range f.files["audio"] {
			d, form := i.sound()
			refs = append(refs, map[string]any{"type": "input_audio", "input_audio": map[string]any{"data": d, "format": form}})
		}
		if refs != nil {
			say = append([]any{map[string]any{"type": "text", "text": t}}, refs...)
		}
		b["messages"] = []any{map[string]any{"role": "user", "content": say}}
		b["modalities"], b["stream"], b["usage"] = []string{"audio", "text"}, true, map[string]any{"include": true}
	case "transcription":
		path = "/audio/transcriptions"
		put("language")
		d, form := f.files["file"][0].sound()
		b["input_audio"] = map[string]any{"data": d, "format": form}
		if f.on("diarize") {
			b["diarize"] = true
		}
		if f.on("times") || f.on("diarize") {
			b["response_format"] = "verbose_json"
		}
		if f.on("times") && !f.on("diarize") {
			b["timestamp_granularities"] = []string{"segment"}
		}
		if l := f.lines("keyterms"); l != nil {
			b["keyterms"] = l
		}
	case "decisions":
		path = "/decisions"
		q := map[string]any{"type": f.text("type"), "instructions": f.text("instructions")}
		switch f.text("type") {
		case "choice":
			o := map[string]string{}
			for _, l := range f.lines("options") {
				k, v, ok := strings.Cut(l, ": ")
				if !ok {
					v = l
				}
				o[k] = v
			}
			if len(o) < 2 {
				return "", nil, errors.New("Options: write at least two, one on each line")
			}
			q["criteria"] = o
		case "score":
			l := f.lines("levels")
			if len(l) < 2 {
				return "", nil, errors.New("Scale: write at least two levels, one on each line")
			}
			q["criteria"] = l
		}
		b["questions"] = map[string]any{"answer": q}
		b["state"] = f.text("state")
		if p := pictureParts(f.files["pictures"]); p != nil {
			if s := f.text("state"); s != "" {
				p = append([]any{s}, p...)
			}
			b["state"] = p
		} else if f.text("state") == "" {
			return "", nil, errors.New("What to judge: write something, or add a picture")
		}
	case "embeddings":
		path = "/embeddings"
		l := f.lines("input")
		b["input"] = l
		if p := pictureParts(f.files["pictures"]); p != nil {
			var in []any
			for _, s := range l {
				in = append(in, map[string]any{"content": []any{map[string]any{"type": "text", "text": s}}})
			}
			for _, x := range p {
				in = append(in, map[string]any{"content": []any{x}})
			}
			b["input"] = in
		} else if len(l) == 0 {
			return "", nil, errors.New("Texts to compare: write at least one")
		}
		b["encoding_format"] = "float"
	case "rerank":
		path = "/rerank"
		put("query", "top_n")
		b["documents"] = f.lines("documents")
	}
	return
}

// sounds is what a speech model can give and how much it reads at once.
func (m listed) sounds() (l []string, part int) {
	part = usualPart
	for _, i := range m.In {
		if i.Type == "text" && i.Chars > 0 {
			part = i.Chars
		}
	}
	for _, o := range m.Out {
		if l = o.Params["response_format"].strings(); len(l) > 0 {
			return
		}
	}
	return []string{"pcm"}, part // OpenRouter's default
}

// wanted is the kind of file the user gets. Some kinds cannot be joined from parts.
func (m Special) wanted(f form) string {
	w := cmp.Or(f.text("response_format"), "mp3")
	if w != "wav" && len(spoken(f.text("input"), m.part)) > 1 {
		return "mp3"
	}
	return w
}

// ask is the format to request for the one wanted. MP3 can be made here from plain sound.
func (m Special) ask(want string) string {
	for _, f := range []string{cmp.Or(want, "mp3"), "wav", "pcm"} {
		if slices.Contains(m.sounds, f) {
			return f
		}
	}
	return m.sounds[0]
}

// Consent is what the user allowed for one request.
type Consent struct {
	Keep bool `json:"allow"` // a model that may keep what it is sent
	Over bool `json:"over"`  // going over the monthly limit
}

// Make runs a specialized model on a filled form.
func (c *Client) Make(ctx context.Context, s settings.Settings, kind, id string, vals map[string]json.RawMessage, ok Consent, step func(string)) (out Output, err error) {
	if !c.HasKey() {
		return out, errNoKey
	}
	m, err := c.special(ctx, kind, id)
	if err != nil {
		return out, err
	}
	if s.ZDR && !m.ZDR && !ok.Keep {
		return out, errors.New("This model may keep what you send. Allow it for this request first.")
	}
	f, err := m.read(vals)
	if err != nil {
		return out, err
	}
	path, body, err := m.request(f)
	if err != nil {
		return out, err
	}
	if !ok.Over {
		if err := c.Gate(ctx, c.Estimate(ctx, kind, id, vals).High); err != nil {
			return out, err
		}
	}
	defer func() { c.paid(id, out.Cost) }()
	p := provider(s)
	if !m.ZDR {
		delete(p, "zdr")
	}
	if len(p) > 0 {
		body["provider"] = p
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	b, err := json.Marshal(body)
	if err != nil {
		return out, err
	}
	// The ledger names the files that went out instead of holding them again.
	shown := string(b)
	for _, l := range f.files {
		for _, i := range l {
			_, d, _ := strings.Cut(i.Data, ";base64,")
			if d != "" {
				shown = strings.ReplaceAll(shown, d, fmt.Sprintf("[%s, %d KB]", strings.NewReplacer(`"`, "", `\`, "").Replace(i.Name), len(d)*3/4/1000))
			}
		}
	}
	r, err := c.call(ctx, "POST", c.API+path, privacy.Entry{Purpose: kinds[kind].purpose, Model: m.ID, Bytes: len(b), Body: shown}, b)
	if err != nil {
		return out, err
	}
	name := kind + "-" + time.Now().Format("2006-01-02-150405")
	out.Cost = r.cost
	switch kind {
	case "image":
		err = out.images(r.body, name)
	case "video":
		err = c.video(ctx, &out, m, r.body, name, step)
	case "speech":
		err = c.speech(ctx, &out, m, f, body, r, name, step)
	case "music":
		if err = out.song(r.body, name); err != nil {
			c.Ledger.Finish(r.id, err.Error(), 0, out.Cost)
		} else {
			c.Ledger.Finish(r.id, "ok", 0, out.Cost)
		}
	case "transcription":
		err = out.transcript(r.body)
	case "decisions":
		err = out.decision(r.body)
	case "embeddings":
		var labels []string
		labels = append(labels, f.lines("input")...)
		for _, i := range f.files["pictures"] {
			labels = append(labels, i.Name)
		}
		err = out.meanings(r.body, labels, name)
	case "rerank":
		err = out.ranks(r.body, f.lines("documents"))
	}
	return
}

type reply struct {
	body []byte
	head http.Header
	cost float64
	id   int // in the ledger
}

const maxReply = 300 << 20

// call sends one request with the key, lists it in the ledger, and reads the reply.
// It never tries again by itself: making something twice costs twice.
func (c *Client) call(ctx context.Context, method, addr string, e privacy.Entry, body []byte) (r reply, err error) {
	if !c.ours(addr) {
		return r, errors.New("OpenRouter pointed to an address that is not its own, so nothing was sent there")
	}
	key, err := c.Key()
	if err != nil {
		return r, err
	}
	if key == "" {
		return r, errNoKey
	}
	if e.Purpose != "" {
		u, _ := url.Parse(addr)
		e.Host = u.Host
		r.id = c.Ledger.Begin(e)
		defer func() {
			status := "ok"
			if ctx.Err() != nil {
				status = "stopped"
			} else if err != nil {
				status = err.Error()
			}
			c.Ledger.Finish(r.id, status, 0, r.cost)
		}()
	}
	req, err := http.NewRequestWithContext(ctx, method, addr, bytes.NewReader(body))
	if err != nil {
		return r, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("User-Agent", "KuwaitCocktail")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.client().Do(req)
	if err != nil {
		return r, err
	}
	defer resp.Body.Close()
	r.head = resp.Header
	if r.body, err = io.ReadAll(io.LimitReader(resp.Body, maxReply+1)); err != nil {
		return r, err
	}
	if len(r.body) > maxReply {
		return r, errors.New("the result is larger than 300 MB")
	}
	if resp.StatusCode/100 != 2 {
		return r, apiError(resp.StatusCode, r.body)
	}
	if t, _, _ := mime.ParseMediaType(r.head.Get("Content-Type")); t == "application/json" {
		var u struct {
			Usage struct {
				Cost float64 `json:"cost"`
			} `json:"usage"`
		}
		json.Unmarshal(r.body, &u)
		r.cost = u.Usage.Cost
	}
	return r, nil
}

// ours reports whether the key may be sent to an address. Video jobs answer with
// addresses on OpenRouter's regional hosts.
func (c *Client) ours(addr string) bool {
	u, err := url.Parse(addr)
	a, _ := url.Parse(c.API)
	if err != nil || u.User != nil {
		return false
	}
	return u.Scheme == a.Scheme && u.Host == a.Host ||
		u.Scheme == "https" && a.Host == "openrouter.ai" && strings.HasSuffix(u.Host, ".openrouter.ai")
}

var mimeExt = map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/webp": "webp", "image/gif": "gif", "image/svg+xml": "svg"}

func (o *Output) images(b []byte, name string) error {
	var r struct {
		Data []struct {
			B64  []byte `json:"b64_json"`
			Mime string `json:"media_type"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	for i, d := range r.Data {
		if len(d.B64) == 0 {
			continue
		}
		t := d.Mime
		if mimeExt[t] == "" {
			if t = http.DetectContentType(d.B64); mimeExt[t] == "" && bytes.Contains(d.B64[:min(len(d.B64), 1000)], []byte("<svg")) {
				t = "image/svg+xml"
			}
		}
		if mimeExt[t] == "" {
			return errors.New("the model returned a picture this browser cannot show")
		}
		o.Files = append(o.Files, File{fmt.Sprintf("%s-%d.%s", name, i+1, mimeExt[t]), t, d.B64})
	}
	if len(o.Files) == 0 {
		return errors.New("The model returned no picture. Try describing it differently.")
	}
	return nil
}

// PollEvery is how often an unfinished video is asked about.
var PollEvery = 10 * time.Second

func (c *Client) video(ctx context.Context, o *Output, m Special, b []byte, name string, step func(string)) (err error) {
	type job struct {
		ID       string   `json:"id"`
		Poll     string   `json:"polling_url"`
		Status   string   `json:"status"`
		Error    string   `json:"error"`
		Progress float64  `json:"progress"`
		Files    []string `json:"unsigned_urls"`
		Usage    struct {
			Cost float64 `json:"cost"`
		} `json:"usage"`
	}
	var j job
	if err = json.Unmarshal(b, &j); err != nil {
		return err
	}
	poll := j.Poll
	if poll == "" {
		poll = c.API + "/videos/" + url.PathEscape(j.ID)
	}
	u, _ := url.Parse(poll)
	host := ""
	if u != nil {
		host = u.Host
	}
	// One line in the ledger for all the asking, or it would push out everything else.
	id := c.Ledger.Begin(privacy.Entry{Host: host, Purpose: "Wait for the video", Model: m.ID,
		Body: fmt.Sprintf("GET %s\nAsked again every %d seconds until the video is ready, then downloaded.\n(no content was sent)", poll, int(PollEvery.Seconds()))})
	defer func() {
		status := "ok"
		if ctx.Err() != nil {
			status = "stopped"
		} else if err != nil {
			status = err.Error()
		}
		c.Ledger.Finish(id, status, 0, o.Cost)
	}()
	for fails := 0; ; {
		switch j.Status {
		case "completed":
			if j.Usage.Cost > 0 {
				o.Cost = j.Usage.Cost
			}
			if len(j.Files) == 0 {
				j.Files = []string{strings.TrimRight(poll, "/") + "/content"}
			}
			step("Downloading")
			for i, f := range j.Files {
				r, err := c.call(ctx, "GET", f, privacy.Entry{}, nil)
				if err != nil {
					return err
				}
				t, _, _ := mime.ParseMediaType(r.head.Get("Content-Type"))
				ext := "mp4"
				if t == "video/webm" || t == "video/quicktime" {
					ext = map[string]string{"video/webm": "webm", "video/quicktime": "mov"}[t]
				} else {
					t = "video/mp4"
				}
				o.Files = append(o.Files, File{fmt.Sprintf("%s-%d.%s", name, i+1, ext), t, r.body})
			}
			return nil
		case "failed", "cancelled", "expired":
			if j.Error == "" {
				j.Error = "the video job ended as " + j.Status
			}
			return errors.New(j.Error)
		}
		if j.Progress > 0 {
			step(fmt.Sprintf("%.0f%%", j.Progress))
		}
		select {
		case <-time.After(PollEvery):
		case <-ctx.Done():
			return ctx.Err()
		}
		r, err := c.call(ctx, "GET", poll, privacy.Entry{}, nil)
		if err != nil { // the job goes on, so a lost connection is worth waiting out
			var ae *APIError
			if fails++; fails > 5 || ctx.Err() != nil || errors.As(err, &ae) && ae.Code < 500 && ae.Code != 429 || !c.ours(poll) {
				return err
			}
			continue
		}
		fails = 0
		next := job{}
		if err := json.Unmarshal(r.body, &next); err != nil {
			return err
		}
		j = next
	}
}

// speech turns the answers of a speech model into one recording. r answers the first part
// of the text; the other parts are asked for here.
func (c *Client) speech(ctx context.Context, o *Output, m Special, f form, body map[string]any, r reply, name string, step func(string)) error {
	format, want := body["response_format"].(string), m.wanted(f)
	parts := spoken(f.text("input"), m.part)
	var files [][]byte
	var voice []int16
	var asked []reply
	rate, done := 0, 0
	take := func(r reply) error {
		asked = append(asked, r)
		t, p, _ := mime.ParseMediaType(r.head.Get("Content-Type"))
		if len(r.body) == 0 || t == "application/json" {
			return errors.New("the model returned no sound")
		}
		var s []int16
		var err error
		switch hz := 0; format {
		case "pcm":
			if hz, _ = strconv.Atoi(p["rate"]); hz <= 0 {
				hz = voiceRate
			}
			s, rate = samples(r.body, 1), hz
		case "wav":
			if want == "wav" && len(parts) == 1 {
				files, done = append(files, r.body), 1 // as it came
				return nil
			}
			if s, hz, err = plainSound(r.body); err != nil {
				return err
			}
			rate = hz
		default:
			files = append(files, r.body)
		}
		voice, done = append(voice, s...), done+1
		return nil
	}
	err := take(r)
	for i := 1; i < len(parts) && err == nil; i++ {
		step(fmt.Sprintf("part %d of %d", i+1, len(parts)))
		body["input"] = parts[i]
		b, _ := json.Marshal(body)
		if r, err = c.call(ctx, "POST", c.API+"/audio/speech", privacy.Entry{Purpose: fmt.Sprintf("%s, part %d of %d", kinds["speech"].purpose, i+1, len(parts)), Model: m.ID, Bytes: len(b), Body: string(b)}, b); err == nil {
			err = take(r)
		}
	}
	c.heard(ctx, o, asked)
	if len(files) == 0 && len(voice) == 0 {
		return cmp.Or(err, errors.New("the model returned no sound"))
	}
	if err != nil { // what was made is paid for, so it is kept
		o.Text = fmt.Sprintf("Only %d of %d parts were read. %s", done, len(parts), err)
	}
	var data []byte
	ext := format
	switch {
	case len(voice) > 0 && want == "mp3":
		if data, err = toMP3(voice, rate); err != nil {
			return err
		}
		ext = "mp3"
	case len(voice) > 0:
		var b bytes.Buffer
		binary.Write(&b, binary.LittleEndian, voice)
		data, ext = Wav(b.Bytes(), rate), "wav"
	case ext == "mp3":
		data = oneMP3(files)
	default:
		data = bytes.Join(files, nil)
	}
	typ := map[string]string{"mp3": "audio/mpeg", "wav": "audio/wav", "flac": "audio/flac", "opus": "audio/ogg"}[ext]
	o.Files = []File{{name + "." + ext, cmp.Or(typ, "audio/mpeg"), data}}
	return nil
}

// heard asks what recordings cost: the replies are only sound and do not say.
func (c *Client) heard(ctx context.Context, o *Output, l []reply) {
	l = slices.DeleteFunc(l, func(r reply) bool { return r.head.Get("X-Generation-Id") == "" })
	if len(l) == 0 {
		return
	}
	select {
	case <-time.After(1500 * time.Millisecond):
	case <-ctx.Done():
		return
	}
	for _, r := range l {
		g := r.head.Get("X-Generation-Id")
		x, err := c.call(ctx, "GET", c.API+"/generation?id="+url.QueryEscape(g), privacy.Entry{Purpose: "Check what it cost", Body: "GET /generation?id=" + g + "\n(no content was sent)"}, nil)
		var u struct {
			Data struct {
				Cost float64 `json:"total_cost"`
			} `json:"data"`
		}
		if err == nil && json.Unmarshal(x.body, &u) == nil {
			o.Cost += u.Data.Cost
			c.Ledger.Finish(r.id, "ok", 0, u.Data.Cost)
		}
	}
}

// Wav puts a header on plain 16-bit mono sound so that it can be played.
func Wav(pcm []byte, rate int) []byte {
	var b bytes.Buffer
	n := uint32(len(pcm))
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, n+36)
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, []uint32{16, 1 | 1<<16, uint32(rate), uint32(rate * 2), 2 | 16<<16})
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, n)
	b.Write(pcm)
	return b.Bytes()
}

func (o *Output) transcript(b []byte) error {
	type part struct {
		Text    string  `json:"text"`
		Word    string  `json:"word"`
		Start   float64 `json:"start"`
		Speaker *int    `json:"speaker"`
		Label   string  `json:"speaker_label"`
	}
	var r struct {
		Text     string `json:"text"`
		Segments []part `json:"segments"`
		Words    []part `json:"words"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	who := func(p part) string {
		if p.Label != "" {
			return p.Label
		}
		if p.Speaker != nil {
			return fmt.Sprintf("Speaker %d", *p.Speaker+1)
		}
		return ""
	}
	var lines []string
	l := r.Segments
	if len(r.Words) > 0 && who(r.Words[0]) != "" { // one line for each turn
		l = nil
		for _, w := range r.Words {
			t := cmp.Or(w.Word, w.Text)
			if n := len(l) - 1; n >= 0 && who(l[n]) == who(w) {
				l[n].Text += " " + strings.TrimSpace(t)
			} else {
				w.Text = strings.TrimSpace(t)
				l = append(l, w)
			}
		}
	}
	for _, p := range l {
		s := strings.TrimSpace(p.Text)
		if w := who(p); w != "" {
			s = w + ": " + s
		}
		lines = append(lines, fmt.Sprintf("%d:%02d  %s", int(p.Start)/60, int(p.Start)%60, s))
	}
	o.Text = r.Text
	if len(lines) > 0 {
		o.Text = strings.Join(lines, "\n")
	}
	if strings.TrimSpace(o.Text) == "" {
		o.Text = Silence
	}
	return nil
}

// Silence is the text of a recording without words.
const Silence = "No speech was heard."

func percent(f float64) string { return strconv.Itoa(int(math.Round(f*100))) + "%" }

func (o *Output) decision(b []byte) error {
	var r struct {
		Answers map[string]struct {
			Type    string             `json:"type"`
			Noul    *float64           `json:"noul"`
			Choice  string             `json:"choice"`
			Score   *float64           `json:"score"`
			Probs   map[string]float64 `json:"probabilities"`
			Legend  map[string]string  `json:"legend"`
			Refusal string             `json:"refusal"`
			Message string             `json:"message"`
		} `json:"answers"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	a := r.Answers["answer"]
	switch {
	case a.Noul != nil:
		y := *a.Noul
		o.Text = "No"
		if y >= 0.5 {
			o.Text = "Yes"
		}
		o.Rows = []Row{{"Yes", percent(y), y}, {"No", percent(1 - y), 1 - y}}
	case a.Choice != "":
		o.Text = a.Choice
		for k, v := range a.Probs {
			o.Rows = append(o.Rows, Row{k, percent(v), v})
		}
		slices.SortFunc(o.Rows, func(a, b Row) int {
			return cmp.Or(cmp.Compare(b.Share, a.Share), cmp.Compare(a.Label, b.Label))
		})
	case a.Score != nil:
		o.Text = fmt.Sprintf("%.1f on a scale from 1 to %d", *a.Score+1, max(len(a.Probs), len(a.Legend)))
		for i := range max(len(a.Probs), len(a.Legend)) {
			k := strconv.Itoa(i)
			label := strconv.Itoa(i + 1)
			if t := a.Legend[k]; t != "" {
				label += ". " + t
			}
			o.Rows = append(o.Rows, Row{label, percent(a.Probs[k]), a.Probs[k]})
		}
	default:
		return errors.New(cmp.Or(a.Refusal, a.Message, "The model did not answer this question."))
	}
	return nil
}

func (o *Output) meanings(b []byte, labels []string, name string) error {
	var r struct {
		Data []struct {
			Vec   []float64 `json:"embedding"`
			Index int       `json:"index"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	vec := make([][]float64, len(labels))
	for _, d := range r.Data {
		if d.Index < 0 || d.Index >= len(vec) {
			return errors.New("the model answered about something that was not asked")
		}
		vec[d.Index] = d.Vec
	}
	type item struct {
		Text string    `json:"text"`
		Vec  []float64 `json:"embedding"`
	}
	var all []item
	for i, v := range vec {
		if len(v) == 0 {
			return errors.New("the model left out some of the texts")
		}
		all = append(all, item{labels[i], v})
		for k := range i {
			s := cosine(vec[k], v)
			o.Rows = append(o.Rows, Row{clip(labels[k], 90) + "  ↔  " + clip(labels[i], 90), percent(s), max(0, s)})
		}
	}
	slices.SortStableFunc(o.Rows, func(a, b Row) int { return cmp.Compare(b.Share, a.Share) })
	o.Text = fmt.Sprintf("%d numbers stand for the meaning of each.", len(vec[0]))
	if n := len(o.Rows); n > 60 {
		o.Rows = o.Rows[:60]
		o.Text += fmt.Sprintf(" The 60 closest of %d pairs:", n)
	} else if n > 0 {
		o.Text += " How close they are:"
	}
	j, err := json.Marshal(all)
	o.Files = []File{{name + ".json", "application/json", j}}
	return err
}

func cosine(a, b []float64) float64 {
	var d, x, y float64
	for i := range min(len(a), len(b)) {
		d, x, y = d+a[i]*b[i], x+a[i]*a[i], y+b[i]*b[i]
	}
	if x == 0 || y == 0 {
		return 0
	}
	return d / math.Sqrt(x*y)
}

func (o *Output) ranks(b []byte, docs []string) error {
	var r struct {
		Results []struct {
			Index int     `json:"index"`
			Score float64 `json:"relevance_score"`
		} `json:"results"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return err
	}
	for _, x := range r.Results {
		if x.Index < 0 || x.Index >= len(docs) {
			return errors.New("the model ranked something that was not sent")
		}
		o.Rows = append(o.Rows, Row{docs[x.Index], strconv.FormatFloat(x.Score, 'f', 2, 64), min(1, max(0, x.Score))})
	}
	if len(o.Rows) == 0 {
		return errors.New("the model ranked nothing")
	}
	return nil
}
