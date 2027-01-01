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

	"github.com/jamalxcode/kuwaitcocktail/internal/agent"
	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
)

const specialZDR = `{"model_id":"krea/krea-2-large"},{"model_id":"resembleai/chatterbox-turbo"},{"model_id":"elevenlabs/scribe-v3"},{"model_id":"google/gemini-decision-2"},{"model_id":"cohere/embed-5-fast"},{"model_id":"cohere/rerank-5-pro"}`

var specialLists = map[string]string{
	"/images/models":               `{"id":"krea/krea-2-large","name":"Krea: Krea 2 Large","input_modalities":[{"type":"text"},{"type":"image","supported_inputs":{"references":{"min":0,"max":4}}}],"output_modalities":[{"type":"image","supported_parameters":{"aspect_ratio":{"values":["1:1","16:9"]},"seed":{}}}]}`,
	"/videos/models":               `{"id":"google/veo-3.1-fast","name":"Google: Veo 3.1 Fast","input_modalities":[{"type":"text"}],"required_input_modalities":["text"],"supported_durations":[4,6,8],"generate_audio":true}`,
	"/audio/speech/models":         `{"id":"resembleai/chatterbox-turbo","name":"Resemble AI: Chatterbox Turbo","input_modalities":[{"type":"text"}],"output_modalities":[{"type":"speech","supported_parameters":{"voice":{"values":["default"]},"response_format":{"values":["wav"]}}}]}`,
	"/audio/transcriptions/models": `{"id":"elevenlabs/scribe-v3","name":"ElevenLabs: Scribe v3","input_modalities":[{"type":"audio"}],"output_modalities":[{"type":"transcription","supported_parameters":{"response_format":{"values":["json","verbose_json"]}}}]}`,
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
		return say("application/json", `{"data":[`+l+`]}`)
	}
	if r.Method == "POST" {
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
	check(got == "Text,Images,Video,Speech,Transcription,Decision,Embeddings,Rerank", "a tab for each kind of AI", got)

	// open chooses a tab and a model, as a person does.
	open := func(kind, tab, id string) {
		host.EvalUI(`openPicker(''); [...document.querySelectorAll('#ktabs button')].find(b => b.textContent === '` + tab + `').click()`)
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
	check(strings.HasPrefix(got, "auto true *Krea 2 Large Images|>Auto|Scribe"), "and a chat model goes back to the chat", got)

	host.EvalUI("$('#again').click()")
	got = peek("[$('#form').hidden, $('#comp').hidden, $('#picker').hidden, $('#ktabs [aria-selected=true]').textContent, document.querySelectorAll('.made').length]")
	check(got == "true,false,false,Text,7", "the home button goes back to choosing, and keeps the results", got)
	shot(host, 0, out+"/again.jpg")
	host.EvalUI("$('#picker [data-x]').click(); clearChat()")
	check(peek("made.size + blobs.size") == "0", "clearing the chat drops the results")
}
