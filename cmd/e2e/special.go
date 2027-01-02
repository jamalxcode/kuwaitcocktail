package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/braheezy/shine-mp3/pkg/mp3"
	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
)

const specialZDR = `{"model_id":"krea/krea-2-large"},{"model_id":"resembleai/chatterbox-turbo"},{"model_id":"google/lyria-4"},{"model_id":"elevenlabs/scribe-v3"},{"model_id":"google/gemini-decision-2"},{"model_id":"cohere/embed-5-fast"},{"model_id":"cohere/rerank-5-pro"}`

var specialLists = map[string]string{
	"/images/models":               `{"id":"krea/krea-2-large","name":"Krea: Krea 2 Large","input_modalities":[{"type":"text"},{"type":"image","supported_inputs":{"references":{"min":0,"max":4}}}],"output_modalities":[{"type":"image","supported_parameters":{"aspect_ratio":{"values":["1:1","16:9"]},"seed":{}}}]}`,
	"/videos/models":               `{"id":"google/veo-3.1-fast","name":"Google: Veo 3.1 Fast","input_modalities":[{"type":"text"}],"required_input_modalities":["text"],"supported_durations":[4,6,8],"generate_audio":true}`,
	"/audio/speech/models":         `{"id":"resembleai/chatterbox-turbo","name":"Resemble AI: Chatterbox Turbo","input_modalities":[{"type":"text"}],"output_modalities":[{"type":"speech","supported_parameters":{"voice":{"values":["default"]},"response_format":{"values":["wav"]}}}]}`,
	"/audio/transcriptions/models": `{"id":"elevenlabs/scribe-v3","name":"ElevenLabs: Scribe v3","input_modalities":[{"type":"audio"}],"output_modalities":[{"type":"transcription","supported_parameters":{"response_format":{"values":["json","verbose_json"]}}}]}`,
	"/models?audio":                `{"id":"google/lyria-4","name":"Google: Lyria 4","description":"A music model.","architecture":{"input_modalities":["text"],"output_modalities":["text","audio"]},"pricing":{"request":"0.1"}},{"id":"openai/gpt-audio","name":"OpenAI: GPT Audio","architecture":{"output_modalities":["text","audio"]}}`,
	"/models":                      `{"id":"google/gemini-decision-2","name":"Google: Gemini Decision 2","architecture":{"input_modalities":["text"]}}`,
	"/embeddings/models":           `{"id":"cohere/embed-5-fast","name":"Cohere: Embed 5 Fast"}`,
	"/rerank/models":               `{"id":"cohere/rerank-5-pro","name":"Cohere: Rerank 5 Pro"}`,
}

var (
	specialMu   sync.Mutex
	specialSent = map[string]string{}
)

// specialAPI plays the parts of OpenRouter that specialized models use.
func specialAPI(w http.ResponseWriter, r *http.Request) bool {
	say := func(t, s string) bool { w.Header().Set("Content-Type", t); io.WriteString(w, s); return true }
	p := r.URL.Path
	if l, ok := specialLists[p]; ok && r.Method == "GET" && (p != "/models" || r.URL.RawQuery != "") {
		if d := os.Getenv("KC_MODELS"); d != "" {
			name := strings.ReplaceAll(strings.TrimPrefix(p, "/"), "/", "_")
			if r.URL.RawQuery != "" {
				name += "?" + r.URL.RawQuery
			}
			b, _ := os.ReadFile(filepath.Join(d, name+".json"))
			return say("application/json", string(b))
		}
		if strings.HasSuffix(r.URL.RawQuery, "=audio") {
			l = specialLists["/models?audio"]
		}
		return say("application/json", `{"data":[`+l+`]}`)
	}
	if r.Method == "POST" {
		if p == "/chat/completions" { // a song; everything else is for the chat
			b, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(b))
			if !bytes.Contains(b, []byte(`"modalities"`)) {
				return false
			}
			specialMu.Lock()
			specialSent["song"] = string(b)
			specialMu.Unlock()
			var mp bytes.Buffer
			tune := make([]int16, 48000)
			for i := range tune {
				tune[i] = int16(3000 * math.Sin(float64(i)/10))
			}
			mp3.NewEncoder(24000, 1).Write(&mp, tune)
			j, _ := json.Marshal(mp.Bytes())
			return say("text/event-stream", `data: {"choices":[{"delta":{"content":"[Chorus] Sail on"}}]}`+"\n\n"+`data: {"choices":[{"delta":{"audio":{"data":`+string(j)+`}}}],"usage":{"cost":0.1}}`+"\n\ndata: [DONE]\n\n")
		}
		switch p {
		case "/images", "/videos", "/audio/speech", "/audio/transcriptions", "/decisions", "/embeddings", "/rerank":
			b, _ := io.ReadAll(r.Body)
			specialMu.Lock()
			specialSent[p] = string(b)
			specialMu.Unlock()
		}
	}
	switch p {
	case "/images":
		m := image.NewRGBA(image.Rect(0, 0, 480, 300))
		for y := range 300 {
			for x := range 480 {
				m.Set(x, y, color.RGBA{uint8(255 - y/2), uint8(120 + x/8), uint8(y / 2), 255})
			}
		}
		var b bytes.Buffer
		png.Encode(&b, m)
		j, _ := json.Marshal(map[string]any{"data": []any{map[string]any{"b64_json": b.Bytes(), "media_type": "image/png"}}, "usage": map[string]any{"cost": 0.04}})
		return say("application/json", string(j))
	case "/videos":
		return say("application/json", `{"id":"v1","status":"pending"}`)
	case "/videos/v1":
		return say("application/json", `{"id":"v1","status":"completed","usage":{"cost":0.6}}`)
	case "/videos/v1/content":
		b, _ := os.ReadFile(os.Getenv("KC_VIDEO"))
		return say("video/mp4", string(b))
	case "/audio/speech":
		var b bytes.Buffer
		const n = 24000
		b.WriteString("RIFF")
		binary.Write(&b, binary.LittleEndian, uint32(n*2+36))
		b.WriteString("WAVEfmt ")
		binary.Write(&b, binary.LittleEndian, []uint32{16, 1 | 1<<16, 24000, 48000, 2 | 16<<16})
		b.WriteString("data")
		binary.Write(&b, binary.LittleEndian, uint32(n*2))
		for i := range n {
			binary.Write(&b, binary.LittleEndian, int16(3000*math.Sin(float64(i)/12)))
		}
		return say("audio/wav", b.String())
	case "/audio/transcriptions":
		return say("application/json", `{"text":"Salam.","segments":[{"start":0,"text":"Salam, how are you?"},{"start":4.2,"text":"<b>Fine</b>, thank you."}],"usage":{"cost":0.001}}`)
	case "/decisions":
		return say("application/json", `{"answers":{"answer":{"type":"choice","choice":"Complaint","probabilities":{"Complaint":0.86,"Question":0.11,"Praise":0.03}}},"usage":{"cost":0.0002}}`)
	case "/embeddings":
		return say("application/json", `{"data":[{"index":0,"embedding":[1,0.2]},{"index":1,"embedding":[1,0.3]},{"index":2,"embedding":[0.1,1]}]}`)
	case "/rerank":
		return say("application/json", `{"results":[{"index":1,"relevance_score":0.94},{"index":0,"relevance_score":0.12}],"usage":{"cost":0.002}}`)
	}
	return false
}

func sentTo(path string) string {
	specialMu.Lock()
	defer specialMu.Unlock()
	return specialSent[path]
}

// specialChecks uses one model of each kind through its tab, form and result.
func specialChecks(host platform.Host, peek func(string) string, out string) {
	agent.PollEvery = 300 * time.Millisecond
	host.EvalUI("clearChat(); openPicker('')")
	time.Sleep(700 * time.Millisecond)
	shot(host, 0, out+"/kinds.jpg")
	got := peek("[...document.querySelectorAll('#ktabs button')].map(b => b.textContent).join(',')")
	check(got == "Text,Images,Video,Speech,Music,Transcription,Advanced…", "a tab for each kind of AI", got)

	// open chooses a tab and a model, as a person does.
	open := func(kind, tab, id string) {
		host.EvalUI(`openPicker(''); moreKinds = true; drawModels(); [...document.querySelectorAll('#ktabs button')].find(b => b.textContent === '` + tab + `').click()`)
		for range 30 {
			time.Sleep(100 * time.Millisecond)
			if peek("!!document.querySelector('#mlist [data-id=\""+id+"\"]')") == "true" {
				break
			}
		}
		shot(host, 0, out+"/kind-"+kind+".jpg")
		host.EvalUI(`document.querySelector('#mlist [data-id="` + id + `"]').click();
			window.fill = (label, v) => { const b = [...document.querySelectorAll('#form label, #form .fl')].find(l => l.textContent.startsWith(label)), i = b.querySelector('textarea, select, input:not([type=file])'); if (i.type === 'checkbox') i.checked = v; else i.value = v; i.dispatchEvent(new Event('change')); };
			window.file = (name, type, data) => { const t = new DataTransfer(), i = document.querySelector('#form input[type=file]'); t.items.add(new File([b64(data)], name, { type })); i.files = t.files; i.dispatchEvent(new Event('change')); }; 0`)
		time.Sleep(200 * time.Millisecond)
	}
	// run presses the form's button and waits for its result.
	run := func(kind string) string {
		time.Sleep(150 * time.Millisecond)
		shot(host, 0, out+"/form-"+kind+".jpg")
		host.EvalUI("$('#form').requestSubmit()")
		for range 50 {
			time.Sleep(100 * time.Millisecond)
			if peek("!log.lastElementChild.querySelector('.run')") == "true" {
				break
			}
		}
		time.Sleep(300 * time.Millisecond)
		shot(host, 0, out+"/made-"+kind+".jpg")
		return peek("log.lastElementChild.innerText.replace(/\\s+/g, ' ')")
	}

	open("image", "Images", "krea/krea-2-large")
	host.EvalUI("$('#form').requestSubmit()")
	got = peek("$('#form .bad').textContent + '|' + $('#comp').hidden")
	check(got == "Describe the picture: fill this in|true" && sentTo("/images") == "", "an empty form sends nothing", got)
	host.EvalUI("fill('Describe', 'A falcon over Kuwait Towers at sunset'); fill('Shape', '16:9')")
	got = run("image")
	pic := peek("(i => i.naturalWidth + 'x' + i.naturalHeight)(log.lastElementChild.querySelector('img'))")
	check(peek("$('#form').classList.contains('fold')") == "true", "the form makes room for the result")
	check(pic == "480x300" && strings.Contains(got, "$0.04") && strings.Contains(sentTo("/images"), `"aspect_ratio":"16:9"`), "a picture is made and shown in the panel", pic, got, sentTo("/images"))
	host.EvalUI("[...log.lastElementChild.querySelectorAll('button')].find(b => b.textContent === 'Edit').click()")
	got = peek("document.querySelectorAll('#form .files img').length")
	check(got == "1", "a result can be edited further", got)

	open("video", "Video", "google/veo-3.1-fast")
	host.EvalUI("fill('Describe', 'Slow waves at Shuwaikh beach'); $('#form').requestSubmit()")
	got = peek("$('#form .bad').textContent")
	check(strings.HasPrefix(got, "Allow it for this request first") && sentTo("/videos") == "", "a model that may keep data asks each time", got)
	host.EvalUI("$('#form .warn input').checked = true")
	got = run("video")
	check(strings.Contains(got, "$0.60") && !strings.Contains(sentTo("/videos"), `"zdr"`) && strings.Contains(sentTo("/videos"), `"deny"`), "a video is waited for and shown", got, sentTo("/videos"))
	check(peek("$('#form .warn input').checked") == "false", "permission is for one request")
	if os.Getenv("KC_VIDEO") != "" {
		got = peek("(v => v.readyState > 0 ? v.duration.toFixed() + ' ' + v.videoWidth : v.error?.message)(log.lastElementChild.querySelector('video'))")
		check(got == "3 640", "the video plays", got)
	}

	open("speech", "Speech", "resembleai/chatterbox-turbo")
	host.EvalUI("fill('Text to read', 'Good morning from Kuwait')")
	got = run("speech")
	play := peek("(a => a.readyState > 0 ? a.duration.toFixed(1) : a.error?.message)(log.lastElementChild.querySelector('audio'))")
	check(play == "1.0", "spoken text plays in the panel", play, got)

	open("transcription", "Transcription", "elevenlabs/scribe-v3")
	host.EvalUI(fmt.Sprintf("file('note.mp3', 'audio/mpeg', '%s'); fill('Show times', true)", base64.StdEncoding.EncodeToString([]byte("SOUND"))))
	got = run("transcription")
	check(strings.Contains(got, "0:04 <b>Fine</b>, thank you.") && strings.Contains(sentTo("/audio/transcriptions"), `"data":"U09VTkQ=","format":"mp3"`), "a recording becomes text", got, sentTo("/audio/transcriptions"))

	open("decisions", "Decision", "google/gemini-decision-2")
	before := peek("[...document.querySelectorAll('#form label')].filter(l => !l.hidden).length")
	host.EvalUI("fill('Question', 'What kind of message is this?'); fill('Kind of answer', 'choice'); fill('Options', 'Complaint\\nQuestion\\nPraise'); fill('What to judge', 'The juice arrived warm again.')")
	after := peek("[...document.querySelectorAll('#form label')].filter(l => !l.hidden).length")
	got = run("decisions")
	check(before != after && strings.Contains(got, "Complaint Complaint 86% Question 11% Praise 3%"), "a decision shows its odds", before, after, got)

	open("embeddings", "Embeddings", "cohere/embed-5-fast")
	host.EvalUI("fill('Texts to compare', 'cheap flights\\nlow-cost airfare\\nfresh fish')")
	got = run("embeddings")
	check(strings.Contains(got, "cheap flights ↔ low-cost airfare 100%") || strings.Contains(got, "cheap flights ↔ low-cost airfare 99%"), "closeness in meaning is shown", got)

	open("rerank", "Rerank", "cohere/rerank-5-pro")
	host.EvalUI("fill('Question', 'Where can I eat fish?'); fill('Texts to rank', 'The museum opens at nine\\nThe market has fresh zubaidi')")
	got = run("rerank")
	check(strings.Contains(got, "The market has fresh zubaidi 0.94 The museum opens at nine 0.12"), "texts are put in order", got)

	// The AIs just used are at the top of the panel, one click away.
	bar := "[...document.querySelectorAll('.aic')].map(c => (c.matches('.pinned') ? '*' : '') + (c.matches('.on') ? '>' : '') + c.textContent).join('|')"
	got = peek(bar)
	check(strings.HasPrefix(got, ">Rerank 5 Pro Rerank|Embed 5 Fast Embeddings|Gemini Decision 2 Decision|Scribe v3 Transcription"), "the AI bar shows the most recent first", got)
	chip := func(name, part string) {
		host.EvalUI("[...document.querySelectorAll('.aic')].find(c => c.textContent.includes('" + name + "')).querySelector('" + part + "').click()")
		time.Sleep(300 * time.Millisecond)
	}
	chip("Krea 2 Large", ".pin")
	chip("Scribe v3", "button")
	got = peek(bar)
	check(strings.HasPrefix(got, "*Krea 2 Large Images|>Scribe v3 Transcription|Rerank 5 Pro Rerank"), "a pinned AI stays first", got)
	shot(host, 0, out+"/ais.jpg")
	host.EvalUI("delete specials.image") // as after a restart: the list loads first
	chip("Krea 2 Large", "button")
	time.Sleep(1200 * time.Millisecond)
	got = peek("spec?.id + ' ' + $('#form').hidden")
	check(got == "krea/krea-2-large false", "a click in the AI bar opens its form", got)
	host.EvalUI("switchAI(chatAI('auto'))")
	time.Sleep(300 * time.Millisecond)
	got = peek("S.model + ' ' + $('#form').hidden + ' ' + " + bar)
	check(strings.HasPrefix(got, "auto true *Krea 2 Large Images|>Automatic|Scribe"), "and a chat model goes back to the chat", got)

	host.EvalUI("$('#again').click()")
	got = peek("[$('#form').hidden, $('#comp').hidden, $('#picker').hidden, $('#ktabs [aria-selected=true]').textContent, document.querySelectorAll('.made').length]")
	check(got == "true,false,false,Text,7", "the home button goes back to choosing, and keeps the results", got)
	shot(host, 0, out+"/again.jpg")
	host.EvalUI("$('#picker [data-x]').click(); clearChat()")
	check(peek("made.size + blobs.size") == "0", "clearing the chat drops the results")
}

const story = `<!doctype html><title>The last dhow builder</title><nav><a href=/a>Home</a> <a href=/b>Sport</a> <a href=/c>Weather</a></nav>
<main><article><h1>The last dhow builder</h1><p>Every morning he opens the yard in Doha village before the sun is up. He learned the work from his father, who learned it from his own.</p>
<p>A large boat takes a year. The planks are teak, and no drawing is used. Write to yard@example.com to visit.</p><textarea>my private note</textarea><button>Subscribe now</button>
<p>He hopes that a school will open beside the yard, so that the craft stays alive.</p></article><aside>Advertisement: buy a car</aside></main><footer>All rights</footer>`

// pageChecks turns the page on screen into a picture, a recording and a song.
func pageChecks(host platform.Host, peek func(string) string, out string) {
	press := func(text string) {
		host.EvalUI("[...document.querySelectorAll('#form .page button')].find(b => b.textContent.startsWith('" + text + "')).click()")
		for range 50 {
			time.Sleep(100 * time.Millisecond)
			if peek("!pageAsk") == "true" {
				return
			}
		}
	}
	open := func(kind string) {
		host.EvalUI("post('specials', { text: '" + kind + "' })")
		for range 30 {
			time.Sleep(100 * time.Millisecond)
			if peek("!!specials."+kind) == "true" {
				break
			}
		}
		id := map[string]string{"image": "krea/krea-2-large", "speech": "resembleai/chatterbox-turbo", "music": "google/lyria-4"}[kind]
		host.EvalUI("openForm(specials." + kind + ".find(m => m.id === '" + id + "'))")
		time.Sleep(300 * time.Millisecond)
	}
	run := func() {
		host.EvalUI("{ const w = $('#form .warn input'); if (w) w.checked = true; }") // the real Lyria may keep what it is sent
		host.EvalUI("$('#form').requestSubmit()")
		for range 50 {
			time.Sleep(100 * time.Millisecond)
			if peek("!log.lastElementChild.querySelector('.run')") == "true" {
				break
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	for range 40 { // the task before may still be saying that it is done
		if peek("busy || asking") == "false" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	host.EvalUI("window.was = S.model; save({ model: 'elorian/glimpse' }); kc.agent({ type: 'user', text: 'Hello' }); kc.agent({ type: 'state', busy: true }); heard = Date.now() - 4000")
	time.Sleep(700 * time.Millisecond)
	wait := peek("$('#wait').hidden + $('#wait').innerText")
	for i := 0; i < 20 && !strings.HasPrefix(wait, "false"); i++ { // drawn once a second
		time.Sleep(100 * time.Millisecond)
		wait = peek("$('#wait').hidden + $('#wait').innerText + ' busy ' + busy + ' asking ' + !!asking + ' running ' + !!log.querySelector('.steps .run')")
	}
	shot(host, 0, out+"/thinking.jpg")
	host.EvalUI("kc.agent({ type: 'error', text: 'Gone.', detail: 'deepseek/r1' }); kc.agent({ type: 'state' })")
	time.Sleep(700 * time.Millisecond)
	after := peek("$('#wait').hidden + log.lastElementChild.innerText")
	check(strings.HasPrefix(wait, "falseGlimpse is thinking") && strings.HasPrefix(after, "trueR1: Gone."), "the panel says who is thinking, and who failed", wait, after)
	host.EvalUI("save({ model: was }); clearChat(); drawModel()")
	field := "$('#form > label textarea').value"

	open("speech")
	press("Whole page")
	got := peek(field)
	check(strings.HasPrefix(got, "The last dhow builder\nEvery morning") && strings.Contains(got, "stays alive.") && strings.Contains(got, "(an email address)") &&
		!strings.Contains(got, "private note") && !strings.Contains(got, "Sport") && !strings.Contains(got, "Subscribe") && !strings.Contains(got, "Advert"), "the article goes into the form, without menus or what was typed", got)
	shot(host, 0, out+"/page-speech.jpg")
	host.EvalUI("const th = [...document.querySelectorAll('#form label')].find(l => l.textContent.startsWith('When it is ready')).querySelector('select'); th.value = 'play'; th.dispatchEvent(new Event('change'))")
	run()
	got = peek("(a => [a.readyState > 0, a.duration.toFixed(0), a.played.length > 0].join())(log.lastElementChild.querySelector('audio'))")
	check(got == "true,1,true", "the page is read aloud by itself", got)
	got = peek("atob('').length + [...made.values()].at(-1).m.kind")
	check(strings.Contains(sentTo("/audio/speech"), "dhow builder"), "its text was sent once the button was pressed", got)

	press("Summary")
	got = peek("$('#form .page').innerText.replace(/\\s+/g, ' ')")
	check(strings.Contains(got, "Share 127.0.0.1 with the AI?") && strings.Contains(got, "anthropic"), "a summary asks before the page is sent", got)
	shot(host, 0, out+"/page-ask.jpg")
	press("Share")
	got = peek(field)
	check(got == "A short summary for the ear.", "and then fills the form", got)

	open("image")
	press("Whole page")
	got = peek(field)
	check(strings.HasPrefix(got, "Make one clear, attractive picture") && strings.Contains(got, "planks are teak"), "the page becomes a picture", got)
	shot(host, 0, out+"/page-image.jpg")

	open("music")
	press("Summary")
	press("Share")
	shot(host, 0, out+"/page-music.jpg")
	run()
	got = peek("(a => a.readyState > 0 ? a.duration.toFixed(0) : a.error?.message)(log.lastElementChild.querySelector('audio')) + log.lastElementChild.innerText.replace(/\\s+/g, ' ')")
	check(strings.HasPrefix(got, "2") && strings.Contains(got, "$0.10") && strings.Contains(got, "[Chorus] Sail on") && strings.Contains(sentTo("song"), "A short summary"), "the page becomes a song, with its words", got, sentTo("song"))
	shot(host, 0, out+"/made-music.jpg")
	host.EvalUI("afterMade = ''; closeForm(); clearChat()")
	time.Sleep(200 * time.Millisecond)
}
