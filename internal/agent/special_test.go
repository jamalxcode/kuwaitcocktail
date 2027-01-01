package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
	"github.com/jamalxcode/kuwaitcocktail/internal/settings"
)

const specialLists = `{"data":[
 {"id":"a/pic","name":"A: Pic","input_modalities":[{"type":"text"},{"type":"image","supported_inputs":{"references":{"min":0,"max":2}}}],"output_modalities":[{"type":"image","supported_parameters":{"aspect_ratio":{"type":"enum","values":["1:1","16:9","auto"]},"n":{"type":"integer","min":1,"max":4},"seed":{"type":"integer"}}}]},
 {"id":"a/cut","name":"A: Cut","input_modalities":[{"type":"image","supported_inputs":{"references":{"min":1,"max":1}}}],"output_modalities":[{"type":"image"}]},
 {"id":"a/film","name":"A: Film","input_modalities":[{"type":"text"},{"type":"image","supported_inputs":{"role":{"values":["first_frame","last_frame"]}}},{"type":"video"}],"required_input_modalities":["text"],"supported_frame_images":["first_frame","last_frame"],"supported_durations":[-1,5,10],"generate_audio":true,"seed":null,"pricing_skus":{"duration_seconds_480p":"0.07","cents_per_second_output":"28","video_tokens":"9"}},
 {"id":"a/say","name":"A: Say","input_modalities":[{"type":"text","max_characters":20}],"output_modalities":[{"type":"speech","languages":["ar","en"],"supported_parameters":{"voice":{"type":"enum","values":["noor","sam"]},"response_format":{"values":["pcm"]},"speed":{"min":0.5,"max":2}}}]},
 {"id":"a/sing","name":"A: Sing","description":"Makes songs.","architecture":{"input_modalities":["text","image"],"output_modalities":["text","audio"]},"supported_parameters":["seed"],"pricing":{"request":"0.1"}},
 {"id":"a/hear","name":"A: Hear","input_modalities":[{"type":"audio"}],"output_modalities":[{"type":"transcription","supported_parameters":{"diarize":{"type":"boolean"},"response_format":{"values":["json","verbose_json"]},"keyterms":{"type":"array"}}}]},
 {"id":"a/judge","name":"A: Judge","architecture":{"input_modalities":["text","image"]}},
 {"id":"a/vec","name":"A: Vec","input_modalities":[{"type":"text"}]},
 {"id":"a/rank","name":"A: Rank","input_modalities":[{"type":"text"}]},
 {"id":"a/pic:batch","name":"A: Pic (batch)"}]}`

// special runs one request against a pretend OpenRouter and returns what was sent.
func special(t *testing.T, kind, id, form string, allow bool, s settings.Settings) (Output, map[string]any, *privacy.Ledger, error) {
	t.Helper()
	sent := map[string]any{}
	polls := 0
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		say := func(x string) { io.WriteString(w, x) }
		if r.Method == "POST" {
			json.NewDecoder(r.Body).Decode(&sent)
			sent["path"] = r.URL.Path
		}
		switch p := r.URL.Path; {
		case p == "/endpoints/zdr":
			say(`{"data":[{"model_id":"a/pic"},{"model_id":"a/say"},{"model_id":"a/hear"},{"model_id":"a/judge"},{"model_id":"a/vec"},{"model_id":"a/rank"}]}`)
		case r.Method == "GET" && strings.HasSuffix(p, "models"):
			say(specialLists)
		case p == "/images":
			say(`{"data":[{"b64_json":"iVBORw0KGgoAAAAN","media_type":"image/png"}],"usage":{"cost":0.04}}`)
		case p == "/videos":
			w.WriteHeader(202)
			say(`{"id":"j1","status":"pending","polling_url":"` + srv.URL + `/videos/j1"}`)
		case p == "/videos/j1":
			if polls++; polls == 1 {
				w.WriteHeader(502)
			} else if polls == 2 {
				say(`{"id":"j1","status":"in_progress","progress":40}`)
			} else {
				say(`{"id":"j1","status":"completed","unsigned_urls":["` + srv.URL + `/videos/j1/content?index=0"],"usage":{"cost":0.5}}`)
			}
		case p == "/videos/j1/content":
			w.Header().Set("Content-Type", "video/mp4")
			say("MOVIE")
		case p == "/audio/speech":
			w.Header().Set("Content-Type", "audio/pcm;rate=16000")
			w.Header().Set("X-Generation-Id", "gen-1")
			say("abcd")
		case p == "/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			say(": wait\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"[Verse] La\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"audio\":{\"data\":\"SUQzBA==\"}}}]}\n\ndata: {\"choices\":[{\"delta\":{\"audio\":{\"data\":\"AAAAAA==\"}}}],\"usage\":{\"cost\":0.1}}\n\ndata: [DONE]\n\n")
		case p == "/generation":
			say(`{"data":{"total_cost":0.002}}`)
		case p == "/audio/transcriptions":
			say(`{"text":"hi there yes","words":[{"word":"hi","start":1,"speaker":0},{"word":"there","start":2,"speaker":0},{"word":"yes","start":65,"speaker":1}],"usage":{"cost":0.001}}`)
		case p == "/decisions":
			switch sent["questions"].(map[string]any)["answer"].(map[string]any)["type"] {
			case "noul":
				say(`{"answers":{"answer":{"type":"noul","noul":0.9}}}`)
			case "choice":
				say(`{"answers":{"answer":{"type":"choice","choice":"Juice","probabilities":{"Tea":0.2,"Juice":0.8}}}}`)
			default:
				say(`{"answers":{"answer":{"type":"refusal"}}}`)
			}
		case p == "/embeddings":
			say(`{"data":[{"index":1,"embedding":[0,1]},{"index":0,"embedding":[1,0]},{"index":2,"embedding":[1,0]}]}`)
		case p == "/rerank":
			say(`{"results":[{"index":1,"relevance_score":0.91},{"index":0,"relevance_score":0.1}],"usage":{"cost":0.001}}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	PollEvery = time.Millisecond
	l := &privacy.Ledger{}
	c := &Client{API: srv.URL, HasKey: func() bool { return true }, Key: func() (string, error) { return "sk-secret", nil }, Ledger: l}
	var v map[string]json.RawMessage
	if err := json.Unmarshal([]byte(form), &v); err != nil {
		t.Fatal(err)
	}
	out, err := c.Make(context.Background(), s, kind, id, v, Consent{Keep: allow}, func(string) {})
	return out, sent, l, err
}

func TestSpecials(t *testing.T) {
	s := settings.Defaults()
	pic := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("PICTUREDATA"))
	rec := "data:audio/x-m4a;base64,UkVDT1JE"
	for _, x := range []struct {
		name, kind, id, form string
		allow                bool
		sent                 []string // in the request
		out                  string   // in the output, or the error
	}{
		{"picture", "image", "a/pic", `{"prompt":"a falcon","aspect_ratio":"16:9","n":"2","pictures":[{"name":"p.png","data":"` + pic + `"}]}`, false,
			[]string{`"path":"/images"`, `"n":2`, `"aspect_ratio":"16:9"`, `"zdr":true`, `"data_collection":"deny"`, `"input_references":[{"image_url":{"url":"data:image/png`}, `"mime":"image/png"`},
		{"empty field", "image", "a/pic", `{"prompt":" "}`, false, nil, "Describe the picture: fill this in"},
		{"value not offered", "image", "a/pic", `{"prompt":"x","aspect_ratio":"9:1"}`, false, nil, "Shape: choose one"},
		{"number out of range", "image", "a/pic", `{"prompt":"x","n":"9"}`, false, nil, "How many: a number from 1 to 4"},
		{"wrong file", "image", "a/pic", `{"prompt":"x","pictures":[{"name":"r","data":"` + rec + `"}]}`, false, nil, "not the right kind"},
		{"may retain", "image", "a/cut", `{"pictures":[{"name":"p","data":"` + pic + `"}]}`, false, nil, "may keep what you send"},
		{"allowed once", "image", "a/cut", `{"pictures":[{"name":"p","data":"` + pic + `"}]}`, true, []string{`"data_collection":"deny"`, `!zdr`, `!prompt`}, `"cost":0.04`},
		{"video", "video", "a/film", `{"prompt":"waves","duration":"5","generate_audio":false,"first":[{"name":"p","data":"` + pic + `"}]}`, true,
			[]string{`"duration":5`, `"generate_audio":false`, `"frame_type":"first_frame"`, `!zdr`}, `"cost":0.5`},
		{"video from http", "video", "a/film", `{"prompt":"x","video":"http://x.com/a.mp4"}`, true, nil, "starts with https"},
		{"speech", "speech", "a/say", `{"input":"مرحبا","voice":"noor","speed":"1,5"}`, false, []string{`"response_format":"pcm"`, `"speed":1.5`, `"voice":"noor"`}, `.mp3","mime":"audio/mpeg","data":"//`},
		{"song", "music", "a/sing", `{"prompt":"the sea","instrumental":true,"seed":"7"}`, true, []string{`"path":"/chat/completions"`, `"modalities":["audio","text"]`, `"stream":true`, `without vocals`, `"seed":7`}, `.mp3","mime":"audio/mpeg","data":"SUQzBAAAAAA="}],"text":"[Verse] La","rows":null,"cost":0.1`},
		{"not a song model", "music", "a/hear", `{}`, true, nil, "no longer offers"},
		{"in parts", "speech", "a/say", `{"input":"` + strings.Repeat("One two. ", 5) + `"}`, false, []string{`"input":"One two."`}, `"cost":0.006`},
		{"too long", "speech", "a/say", `{"input":"` + strings.Repeat("م", 801) + `"}`, false, nil, "801 characters, and this model takes 800"},
		{"transcript", "transcription", "a/hear", `{"file":[{"name":"n.m4a","data":"` + rec + `"}],"diarize":true,"keyterms":"Diwaniya\n\n Mubarakiya "}`, false,
			[]string{`"format":"m4a"`, `"data":"UkVDT1JE"`, `"verbose_json"`, `["Diwaniya","Mubarakiya"]`}, `0:01  Speaker 1: hi there\n1:05  Speaker 2: yes`},
		{"yes or no", "decisions", "a/judge", `{"type":"noul","instructions":"Spam?","state":"win money","options":"ignored"}`, false, []string{`"state":"win money"`, `!criteria`}, `"text":"Yes","rows":[{"label":"Yes","value":"90%"`},
		{"choice", "decisions", "a/judge", `{"type":"choice","instructions":"Which?","state":"hot","options":"Tea: a hot drink\nJuice"}`, false, []string{`{"Juice":"Juice","Tea":"a hot drink"}`}, `"text":"Juice","rows":[{"label":"Juice"`},
		{"one option", "decisions", "a/judge", `{"type":"choice","instructions":"Which?","state":"hot","options":"Tea"}`, false, nil, "at least two"},
		{"refused", "decisions", "a/judge", `{"type":"score","instructions":"How?","state":"hot","levels":"low\nhigh"}`, false, []string{`"criteria":["low","high"]`}, "did not answer"},
		{"meaning", "embeddings", "a/vec", `{"input":"a\nb\nc"}`, false, []string{`"input":["a","b","c"]`}, `"rows":[{"label":"a  ↔  c","value":"100%"`},
		{"rank", "rerank", "a/rank", `{"query":"q","documents":"one\ntwo"}`, false, []string{`"documents":["one","two"]`}, `"rows":[{"label":"two","value":"0.91"`},
		{"unknown model", "image", "a/gone", `{}`, false, nil, "no longer offers"},
	} {
		t.Run(x.name, func(t *testing.T) {
			out, sent, l, err := special(t, x.kind, x.id, x.form, x.allow, s)
			j, _ := json.Marshal(out)
			got := string(j)
			if err != nil {
				got = err.Error()
			}
			if !strings.Contains(got, x.out) {
				t.Errorf("got %s", got)
			}
			if x.sent == nil && len(sent) > 0 {
				t.Errorf("sent something: %v", sent)
			}
			j, _ = json.Marshal(sent)
			for _, w := range x.sent {
				if no, ok := strings.CutPrefix(w, "!"); ok == strings.Contains(string(j), strings.TrimPrefix(w, "!")) {
					t.Errorf("request, %s %s: %s", w, no, j)
				}
			}
			for _, e := range l.List() {
				if b := l.Body(e.ID); strings.Contains(b, "sk-secret") || strings.Contains(b, "UkVDT1JE") || !e.Answered {
					t.Errorf("ledger: %+v %s", e, b)
				}
			}
		})
	}
}

// The key must never follow an address that is not OpenRouter's.
func TestKeyStaysWithOpenRouter(t *testing.T) {
	c := &Client{API: DefaultAPI}
	for a, want := range map[string]bool{
		"https://openrouter.ai/api/v1/videos/1": true, "https://eu.openrouter.ai/api/v1/videos/1": true,
		"http://openrouter.ai/x": false, "https://openrouter.ai.evil.com/x": false, "https://evilopenrouter.ai/x": false,
		"https://a@openrouter.ai/x": false, "https://evil.com/openrouter.ai": false, "": false,
	} {
		if c.ours(a) != want {
			t.Errorf("%q: %v", a, !want)
		}
	}
}

func TestPerSecond(t *testing.T) {
	for want, p := range map[string]map[string]string{
		"$0.07 to $0.28 per second": {"duration_seconds_480p": "0.07", "cents_per_second_output": "28", "input_video_seconds": "9"},
		"$0.13 per second":          {"duration_seconds": "0.13"},
		"":                          {"video_tokens": "0.00001"},
	} {
		if got := perSecond(p); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

// With KC_MODELS set to a folder of saved lists: every real model gets a usable form.
func TestRealSpecials(t *testing.T) {
	d := os.Getenv("KC_MODELS")
	if d == "" {
		t.Skip("no saved lists")
	}
	for kind, k := range kinds {
		f := strings.ReplaceAll(strings.TrimPrefix(k.list, "/"), "/", "_") + ".json"
		b, err := os.ReadFile(d + "/" + f)
		if err != nil {
			t.Log(err)
			continue
		}
		var raw struct{ Data []listed }
		if err := json.Unmarshal(b, &raw); err != nil {
			t.Error(kind, err)
		}
		for _, m := range raw.Data {
			need := 0
			for _, x := range m.fields(kind) {
				if x.Need {
					need++
				}
				if x.Type == "choice" && len(x.Values) == 0 || x.Type == "files" && x.Max < 1 {
					t.Errorf("%s: %+v", m.ID, x)
				}
			}
			if need == 0 && kind != "video" && kind != "embeddings" {
				t.Errorf("%s needs nothing", m.ID)
			}
		}
		t.Log(kind, len(raw.Data))
	}
}
