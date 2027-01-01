package agent

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode"

	"github.com/braheezy/shine-mp3/pkg/mp3"
)

// Recordings become MP3 on this Mac when a model only gives plain sound, and a long
// text that was read in parts becomes one file.

const voiceRate = 24000 // the encoder is at its best with one channel at this rate

// plainSound reads the samples of a WAV file with 16-bit sound, mixed to one channel.
func plainSound(b []byte) (s []int16, rate int, err error) {
	bad := errors.New("the model returned sound this browser cannot read")
	if len(b) < 12 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil, 0, bad
	}
	ch := 0
	for p := 12; p+8 <= len(b); {
		id, n := string(b[p:p+4]), int(binary.LittleEndian.Uint32(b[p+4:]))
		p += 8
		n = min(n, len(b)-p) // streamed files do not know their own length
		switch {
		case id == "fmt " && n >= 16:
			ch, rate = int(binary.LittleEndian.Uint16(b[p+2:])), int(binary.LittleEndian.Uint32(b[p+4:]))
			if binary.LittleEndian.Uint16(b[p+14:]) != 16 {
				return nil, 0, bad
			}
		case id == "data" && ch > 0 && rate > 0:
			return samples(b[p:p+n], ch), rate, nil
		}
		p += n + n%2
	}
	return nil, 0, bad
}

func samples(b []byte, ch int) []int16 {
	s := make([]int16, len(b)/2/ch)
	for i := range s {
		sum := 0
		for c := range ch {
			sum += int(int16(binary.LittleEndian.Uint16(b[(i*ch+c)*2:])))
		}
		s[i] = int16(sum / ch)
	}
	return s
}

// toMP3 encodes one channel of sound.
func toMP3(s []int16, rate int) ([]byte, error) {
	if rate != voiceRate && len(s) > 0 {
		out := make([]int16, int(int64(len(s))*voiceRate/int64(rate)))
		step := float64(rate) / voiceRate
		for i := range out {
			at := float64(i) * step
			if n := int(step); n > 1 { // averaging keeps high tones from folding back
				sum, from := 0, int(at)
				to := min(from+n, len(s))
				for _, v := range s[from:to] {
					sum += int(v)
				}
				out[i] = int16(sum / max(to-from, 1))
				continue
			}
			k, f := int(at), at-float64(int(at))
			out[i] = int16(float64(s[k])*(1-f) + float64(s[min(k+1, len(s)-1)])*f)
		}
		s = out
	}
	var b bytes.Buffer
	err := mp3.NewEncoder(voiceRate, 1).Write(&b, s)
	return b.Bytes(), err
}

// oneMP3 puts recordings after each other. What describes only the first of them, such
// as its length, is left out, or players would stop there.
func oneMP3(parts [][]byte) []byte {
	if len(parts) == 1 {
		return parts[0]
	}
	var out []byte
	for _, b := range parts {
		if len(b) > 10 && string(b[:3]) == "ID3" {
			n := 10 + int(b[6]&127)<<21 + int(b[7]&127)<<14 + int(b[8]&127)<<7 + int(b[9]&127)
			b = b[min(n, len(b)):]
		}
		if n := frameLen(b); n > 0 && n <= len(b) {
			if f := b[:n]; bytes.Contains(f, []byte("Xing")) || bytes.Contains(f, []byte("Info")) || bytes.Contains(f, []byte("VBRI")) {
				b = b[n:]
			}
		}
		out = append(out, b...)
	}
	return out
}

// frameLen is the length of the MP3 frame that b starts with, or 0.
func frameLen(b []byte) int {
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe6 != 0xe2 { // layer III
		return 0
	}
	v1 := b[1]&0x18 == 0x18
	kbit := []int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}[b[2]>>4]
	rate := []int{22050, 24000, 16000, 0}[b[2]>>2&3]
	size := 72
	if v1 {
		kbit = []int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}[b[2]>>4]
		rate, size = rate*2, 144
	} else if b[1]&0x18 == 0 {
		rate /= 2
	}
	if kbit == 0 || rate == 0 {
		return 0
	}
	return size*kbit*1000/rate + int(b[2]>>1&1)
}

const (
	usualPart = 4000 // letters in one request, when OpenRouter does not say what fits
	maxParts  = 40
)

// spoken cuts a text into parts a model can read, at the end of a sentence if it can.
func spoken(text string, size int) (out []string) {
	r := []rune(strings.TrimSpace(text))
	for len(r) > size {
		cut := 0
		for _, ok := range []func(i int) bool{
			func(i int) bool { return r[i] == '\n' },
			func(i int) bool { return strings.ContainsRune(".!?؟。！？…", r[i]) && unicode.IsSpace(r[i+1]) },
			func(i int) bool { return unicode.IsSpace(r[i]) },
		} {
			for i := size - 1; i > size/3 && cut == 0; i-- {
				if ok(i) {
					cut = i + 1
				}
			}
		}
		if cut == 0 {
			cut = size
		}
		if s := strings.TrimSpace(string(r[:cut])); s != "" {
			out = append(out, s)
		}
		r = []rune(strings.TrimSpace(string(r[cut:])))
	}
	if len(r) > 0 {
		out = append(out, string(r))
	}
	return
}

// song reads a streamed answer of a model that makes music: sound in pieces, and often
// the words that are sung.
func (o *Output) song(b []byte, name string) error {
	var sound []byte
	var said, sung strings.Builder
	for line := range strings.Lines(string(b)) {
		d, ok := strings.CutPrefix(strings.TrimSpace(line), "data:")
		if !ok {
			continue
		}
		type msg struct {
			Content string `json:"content"`
			Audio   struct {
				Data string `json:"data"`
				Text string `json:"transcript"`
			} `json:"audio"`
		}
		var x struct {
			Error *struct {
				Code    any    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
			Usage struct {
				Cost float64 `json:"cost"`
			} `json:"usage"`
			Choices []struct {
				Delta msg `json:"delta"`
			} `json:"choices"`
		}
		if json.Unmarshal([]byte(d), &x) != nil {
			continue
		}
		if x.Usage.Cost > 0 {
			o.Cost = x.Usage.Cost
		}
		if x.Error != nil {
			return errors.New(cmp.Or(x.Error.Message, "the model could not make this song"))
		}
		for _, c := range x.Choices {
			said.WriteString(c.Delta.Content)
			sung.WriteString(c.Delta.Audio.Text)
			p, err := base64.StdEncoding.DecodeString(c.Delta.Audio.Data) // each piece stands alone
			if err != nil {
				return errors.New("the sound arrived damaged")
			}
			sound = append(sound, p...)
		}
	}
	o.Text = strings.TrimSpace(cmp.Or(said.String(), sung.String()))
	if len(sound) == 0 {
		if o.Text != "" {
			return errors.New("The model made no song. It said: " + clip(o.Text, 300))
		}
		return errors.New("The model made no song. Try describing it differently.")
	}
	switch {
	case len(sound) > 12 && string(sound[:4]) == "RIFF":
		o.Files = []File{{name + ".wav", "audio/wav", sound}}
	case string(sound[:min(3, len(sound))]) == "ID3" || frameLen(sound) > 0:
		o.Files = []File{{name + ".mp3", "audio/mpeg", sound}}
	case string(sound[:min(4, len(sound))]) == "fLaC":
		o.Files = []File{{name + ".flac", "audio/flac", sound}}
	case string(sound[:min(4, len(sound))]) == "OggS":
		o.Files = []File{{name + ".ogg", "audio/ogg", sound}}
	default:
		return errors.New("the model returned sound this browser cannot play")
	}
	return nil
}

// each is a price such as "$0.10", from OpenRouter's price for one request.
func each(v any, what string) string {
	s, _ := v.(string)
	if n, err := strconv.ParseFloat(s, 64); err == nil && n > 0 {
		return money(n) + " for each " + what
	}
	return ""
}
