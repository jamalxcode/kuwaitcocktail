package browser

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Documents are read on this computer. Their words go to the AI only with a question the
// user sends, like anything attached, or after the site they come from was shared.

const maxFile = 40 << 20

type pdf struct{ url, text string } // the last one read from a tab

var plainFiles = strings.Fields(".txt .md .markdown .csv .tsv .json .xml .yaml .yml .toml .ini .log .html .htm .css .js .ts .tsx .jsx .go .py .rb .rs .java .kt .swift .c .h .cpp .m .cs .php .sh .sql .tex .srt .vtt")

// attachFile turns a file the user gave into something to send with a question.
func (a *App) attachFile(name, data string) error {
	name = filepath.Base(name)
	head, b64, ok := strings.Cut(data, ",")
	raw, err := base64.StdEncoding.DecodeString(b64)
	if !ok || err != nil || len(raw) == 0 {
		return errors.New("This file is empty or could not be read")
	}
	if len(raw) > maxFile {
		return errors.New("This file is too large. 40 MB is the most")
	}
	q := &agent.Quote{Name: name, Doc: true}
	ext, pages := strings.ToLower(filepath.Ext(name)), 0
	switch {
	case slices.Contains([]string{".png", ".jpg", ".jpeg", ".webp", ".gif"}, ext):
		if len(raw) > 12<<20 {
			return errors.New("This picture is too large. 12 MB is the most")
		}
		q.Image = "data:" + http.DetectContentType(raw) + ";base64," + b64
		q.Note = "A picture. It is sent with your question."
		a.setQuote(q)
		return nil
	case slices.Contains([]string{".pdf", ".docx", ".doc", ".rtf", ".odt"}, ext):
		defer a.working(int(a.inUse.Load()), "file "+name, "clip", 0, "Reading "+name+" on this Mac…")(true)
		life := a.life.now()
		ctx, cancel := context.WithTimeout(life, 3*time.Minute)
		defer cancel()
		q.Text, pages, err = a.Host.Text(ctx, name, raw)
		if life.Err() != nil { // erased meanwhile
			return nil
		}
		if err != nil {
			return errors.New(name + " could not be read: " + err.Error())
		}
	case slices.Contains(plainFiles, ext) || strings.HasPrefix(head, "data:text/"):
		q.Text = decode(raw)
	default:
		return errors.New("The assistant reads PDF, Word, text, tables and pictures, not " + ext + " files")
	}
	if strings.TrimSpace(q.Text) == "" {
		return errors.New("There are no words in " + name)
	}
	q.Note = a.weigh(q.Text, pages)
	a.setQuote(q)
	return nil
}

// weigh says how long a text is and what reading it once costs.
func (a *App) weigh(text string, pages int) string {
	s := a.Store.Get()
	id := s.Model
	if id == "auto" {
		id = s.Slots["research"]
	}
	n := len([]rune(text))
	l := []string{}
	if pages > 0 {
		l = append(l, fmt.Sprintf("%d page%s", pages, map[bool]string{false: "s"}[pages == 1]))
	}
	l = append(l, fmt.Sprintf("%d words", len(strings.Fields(text))))
	if n > agent.MaxDoc {
		l = append(l, fmt.Sprintf("only the first %d%% fits", agent.MaxDoc*100/n))
		n = agent.MaxDoc
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if m, ok := a.Client.Lookup(ctx, id); ok && !m.Local && m.In > 0 {
		if c := m.In * float64(n) / 3.2 / 1e6; c < .001 {
			l = append(l, "less than $0.001 to read")
		} else {
			l = append(l, fmt.Sprintf("about $%.3f to read", c))
		}
	}
	return strings.Join(l, " · ") + ". Sent with your question, not before."
}

func decode(b []byte) string {
	if len(b) > 1 && (b[0] == 0xff && b[1] == 0xfe || b[0] == 0xfe && b[1] == 0xff) {
		u := make([]uint16, 0, len(b)/2)
		for i := 2; i+1 < len(b); i += 2 {
			if b[0] == 0xff {
				u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
			} else {
				u = append(u, uint16(b[i+1])|uint16(b[i])<<8)
			}
		}
		return string(utf16.Decode(u))
	}
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	if utf8.Valid(b) {
		return string(b)
	}
	r := make([]rune, len(b)) // Latin-1
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// pdfText reads the PDF a tab shows. It fetches it again, as the page itself would.
func (a *App) pdfText(ctx context.Context, id int) (string, string, error) {
	s, err := a.Host.Call(ctx, id, 0, "kind", map[string]any{})
	var k struct{ Type, URL, Agent string }
	if err != nil || json.Unmarshal([]byte(s), &k) != nil || k.Type != "application/pdf" {
		return "", "", nil
	}
	a.mu.Lock()
	t := a.get(id)
	if t == nil || privacy.Site(k.URL) == "" {
		a.mu.Unlock()
		return "", "", nil
	}
	c := found{page: k.URL, agent: k.Agent, box: t.container, tab: id}
	if a.pdf.url == k.URL {
		defer a.mu.Unlock()
		return a.pdf.text, k.URL, nil
	}
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	r, _, _, err := a.request(ctx, c, k.URL, 0, 0)
	if err != nil {
		return "", "", err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, maxFile+1))
	if err != nil || len(b) > maxFile {
		return "", "", errors.New("this PDF is too large to read")
	}
	text, _, err := a.Host.Text(ctx, "page.pdf", b)
	if err != nil {
		return "", "", err
	}
	a.mu.Lock()
	a.pdf = pdf{k.URL, text}
	a.mu.Unlock()
	return text, k.URL, nil
}

// withPDF fills in what page.js cannot read: the words of a PDF.
func (a *App) withPDF(ctx context.Context, id int, s string) string {
	var m map[string]any
	if json.Unmarshal([]byte(s), &m) != nil {
		return s
	}
	if t, _ := m["text"].(string); len(strings.TrimSpace(t)) > 60 {
		return s
	}
	text, _, err := a.pdfText(ctx, id)
	if err != nil {
		text = "(This is a PDF that could not be read: " + err.Error() + ")"
	}
	if text == "" {
		return s
	}
	m["text"], m["total"], m["tall"] = text, len([]rune(text)), false
	b, _ := json.Marshal(m)
	return string(b)
}

// openSource shows the page an answer came from, at the words it used.
func (a *App) openSource(url, words string) {
	a.mu.Lock()
	bare, _, _ := strings.Cut(url, "#")
	var t *tab
	for _, x := range a.mine() {
		if u, _, _ := strings.Cut(x.web, "#"); u == bare && x.Err == "" {
			t = x
			a.winOf(x).active = x.ID
			a.overlay = false
			a.toUI("closePanels", nil)
			a.show()
			break
		}
	}
	if t == nil {
		t = a.open(url, true, a.active)
	}
	id := t.ID
	a.mu.Unlock()
	if strings.TrimSpace(words) == "" {
		return
	}
	got := ""
	for range 24 { // pages fill in as they load
		time.Sleep(500 * time.Millisecond)
		a.mu.Lock()
		t := a.get(id)
		ok := t != nil && t.Err == "" && t.Warn == nil
		here := ok && !t.pending && t.web != ""
		loading := here && t.Loading
		a.mu.Unlock()
		if !ok {
			return
		}
		if !here {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		s, _ := a.Host.Call(ctx, id, 0, "words", map[string]any{"text": words, "part": !loading})
		k, _ := a.Host.Call(ctx, id, 0, "kind", map[string]any{})
		cancel()
		if got = strings.Trim(s, `"`); got == "whole" || got == "part" || strings.Contains(k, "application/pdf") {
			return
		}
	}
	a.toUI("notice", tip("need find", "These words are not on the page now. It may have changed, or the AI may have made them up"))
}

// ---- translating the page

type translating struct {
	stop context.CancelFunc
	tab  int
}

func (a *App) translate(win, id int, to string, ok agent.Consent) {
	tell := func(m map[string]any) { m["tab"], m["to"] = id, to; a.toWin(win, "translate", m) }
	a.mu.Lock()
	t := a.get(id)
	if t == nil || t.Term != "" || privacy.Site(t.web) == "" || t.Err != "" || a.turning != nil {
		busy := a.turning != nil
		a.mu.Unlock()
		tell(map[string]any{"error": map[bool]string{true: "A page is being translated. Stop that first.", false: "Open a web page first."}[busy]})
		return
	}
	url := t.web
	ctx, cancel := context.WithTimeout(a.life.now(), 5*time.Minute)
	a.turning = &translating{cancel, id}
	a.mu.Unlock()
	defer func() {
		cancel()
		a.mu.Lock()
		a.turning = nil
		a.mu.Unlock()
	}()
	if why := (control{a}).Danger(url); why != "" {
		tell(map[string]any{"error": why})
		return
	}
	tell(map[string]any{"say": "reading"})
	var p struct {
		URL  string
		List []agent.Piece
		More bool
	}
	if err := (control{a}).Call(ctx, id, 0, "pieces", map[string]any{}, &p); err != nil {
		tell(map[string]any{"error": "This page could not be read: " + err.Error()})
		return
	}
	if privacy.Site(p.URL) != privacy.Site(url) {
		tell(map[string]any{"error": "The page changed meanwhile. Try again."})
		return
	}
	if len(p.List) == 0 {
		tell(map[string]any{"error": "There is no more text to translate on this page."})
		return
	}
	done := 0
	rtl := to == "Arabic" || to == "Persian" || to == "Hebrew" || to == "Urdu"
	code := map[string]string{"Arabic": "ar", "English": "en", "French": "fr", "Spanish": "es", "German": "de", "Hindi": "hi", "Urdu": "ur", "Turkish": "tr", "Persian": "fa"}[to]
	cost, err := a.Agent.Translate(ctx, p.URL, p.List, to, ok, func(l []agent.Piece) {
		a.Host.Call(ctx, id, 0, "swap", map[string]any{"list": l, "rtl": rtl, "lang": code})
		if done == 0 {
			a.mu.Lock()
			t.Lang = to
			a.push()
			a.mu.Unlock()
		}
		done += len(l)
	}, func(ready, of int) {
		tell(map[string]any{"percent": min(99, done*100/len(p.List)), "ready": ready, "of": of})
	})
	var need agent.NeedsOK
	switch {
	case errors.As(err, &need):
		tell(map[string]any{"ask": need.Title, "detail": need.Detail})
	case errors.Is(err, context.Canceled):
		tell(map[string]any{"done": true, "stopped": true, "cost": cost})
	case err != nil:
		tell(map[string]any{"error": err.Error(), "over": errors.As(err, new(agent.OverLimit))})
	default:
		tell(map[string]any{"done": true, "more": p.More, "cost": cost})
	}
	if cost > 0 {
		a.balance()
	}
}

// docCommand handles documents, sources and translations. It must not hold mu.
func (a *App) docCommand(win int, cmd, text string, value json.RawMessage) bool {
	switch cmd {
	case "file":
		var data string
		json.Unmarshal(value, &data)
		go func() {
			if err := a.attachFile(text, data); err != nil {
				a.toUI("notice", tip("bad", err.Error()))
			}
		}()
	case "source":
		var words string
		json.Unmarshal(value, &words)
		if l := strings.ToLower(text); strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") {
			go a.openSource(text, words)
		}
	case "translate":
		var ok agent.Consent
		json.Unmarshal(value, &ok)
		a.mu.Lock()
		id := a.wins[win].active
		a.mu.Unlock()
		go a.translate(win, id, text, ok)
	case "translateStop":
		a.mu.Lock()
		if a.turning != nil {
			a.turning.stop()
		}
		a.mu.Unlock()
	case "original":
		a.mu.Lock()
		t := a.get(a.wins[win].active)
		if t != nil {
			t.Lang = ""
			a.push()
		}
		a.mu.Unlock()
		if t != nil {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				a.Host.Call(ctx, t.ID, 0, "unswap", map[string]any{})
			}()
		}
	default:
		return false
	}
	return true
}
