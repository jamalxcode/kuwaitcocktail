package media

import (
	"context"
	"encoding/json"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func local(ctx context.Context, u string, from, n int64) (io.ReadCloser, error) {
	f, err := os.Open("testdata/" + filepath.Base(u))
	if err != nil {
		return nil, err
	}
	if n > 0 {
		return io.NopCloser(io.NewSectionReader(f, from, n)), nil
	}
	return f, nil
}

// probe asks ffmpeg, where it is installed, whether a file is sound.
func probe(t *testing.T, path string) (secs float64, kinds string, frames int) {
	t.Helper()
	bin, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe is not installed")
	}
	out, err := exec.Command(bin, "-v", "error", "-count_frames", "-show_entries", "format=duration:stream=codec_type,nb_read_frames,width,height", "-of", "json", path).CombinedOutput()
	var v struct {
		Format  struct{ Duration string }
		Streams []struct {
			Type   string `json:"codec_type"`
			Frames string `json:"nb_read_frames"`
			Width  int
		}
	}
	if err != nil || json.Unmarshal(out, &v) != nil {
		t.Fatal(path, err, string(out))
	}
	json.Unmarshal([]byte(v.Format.Duration), &secs)
	for _, s := range v.Streams {
		kinds += s.Type + " "
		if s.Type == "video" {
			json.Unmarshal([]byte(s.Frames), &frames)
			if s.Width != 320 && s.Width != 160 {
				t.Error("width", s.Width)
			}
		}
	}
	return
}

func TestStreams(t *testing.T) {
	for list, want := range map[string]int{"ts.m3u8": 150, "f.m3u8": 150} {
		last := 0.0
		p, err := HLS(context.Background(), local, "https://x.com/v/"+list, t.TempDir(), false, func(n int64, d float64) { last = d })
		if err != nil || len(p) != 1 || last != 1 {
			t.Fatal(list, p, err, last)
		}
		if s, k, n := probe(t, p[0].Path); math.Abs(s-6) > .15 || n != want || !strings.Contains(k, "audio") {
			t.Error(list, s, k, n)
		}
	}
}

func TestClockStartsOver(t *testing.T) { // as around an advertisement
	r, _ := NewRemuxer(filepath.Join(t.TempDir(), "x.mp4"))
	for i, n := range []string{"ts0.ts", "ts1.ts", "ts0.ts", "ts1.ts"} {
		b, _ := os.ReadFile("testdata/" + n)
		if err := r.Write(b, i == 2); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if s, _, n := probe(t, r.f.Name()); math.Abs(s-8) > .3 || n != 200 {
		t.Error(s, n)
	}
}

func TestPlaylists(t *testing.T) {
	v, a, _, err := parse("#EXTM3U\n#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"s\",DEFAULT=YES,URI=\"a/en.m3u8\"\n#EXT-X-STREAM-INF:BANDWIDTH=9,RESOLUTION=640x360,AUDIO=\"s\"\nlow.m3u8\n#EXT-X-STREAM-INF:BANDWIDTH=8,RESOLUTION=1280x720,CODECS=\"a,b\",AUDIO=\"s\"\n/hi.m3u8\n", "https://x.com/v/m.m3u8")
	if err != nil || len(v) != 2 || v[1].hi != 720 || v[1].url != "https://x.com/hi.m3u8" || a["s"] != "https://x.com/v/a/en.m3u8" {
		t.Error(v, a, err)
	}
	_, _, s, err := parse("#EXTM3U\n#EXT-X-MAP:URI=\"i.mp4\",BYTERANGE=\"10@5\"\n#EXTINF:2,\n#EXT-X-BYTERANGE:100@20\nall.mp4\n#EXT-X-BYTERANGE:50\n#EXTINF:2,\nall.mp4\n#EXT-X-ENDLIST", "https://x.com/v/m.m3u8")
	if err != nil || len(s) != 2 || s[1].from != 120 || s[1].n != 50 || s[0].initFrom != 5 {
		t.Error(s, err)
	}
	if _, _, _, err := parse("#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,URI=\"k\"\n#EXTINF:2,\na.ts\n#EXT-X-ENDLIST", "https://x.com/"); err != ErrProtected {
		t.Error(err)
	}
	if _, _, _, err := parse("#EXTM3U\n#EXTINF:2,\na.ts\n", "https://x.com/"); err != ErrLive {
		t.Error(err)
	}
	if _, _, _, err := parse("<html>", "https://x.com/"); err == nil {
		t.Error("a web page")
	}
}

func TestPlayedParts(t *testing.T) { // low quality first, out of order and some of it twice
	dir := t.TempDir()
	cutUp := func(name string) (head []byte, parts [][]byte) {
		b, _ := os.ReadFile("testdata/" + name)
		f, _ := os.Open("testdata/" + name)
		l, _ := boxes(f, int64(len(b)))
		for _, x := range l {
			raw := b[x.at : x.at+x.n]
			switch x.kind {
			case "ftyp", "moov":
				head = append(head, raw...)
			case "moof":
				parts = append(parts, append([]byte{}, raw...))
			case "mdat":
				parts[len(parts)-1] = append(parts[len(parts)-1], raw...)
			}
		}
		return
	}
	lh, lp := cutUp("low.mp4")
	hh, hp := cutUp("v.mp4")
	var all []byte
	for _, b := range [][]byte{lh, lp[0], lp[1], hh, hp[2], hp[1]} {
		all = append(all, b...)
	}
	in := filepath.Join(dir, "in")
	os.WriteFile(in, append(all, 0, 0, 9, 9, 'm', 'd'), 0o600) // cut off
	p, err := Pieces(in, dir, 0)
	if err != nil || len(p) != 2 || p[0].At != 0 || math.Abs(p[1].At-2) > .1 {
		t.Fatal(p, err)
	}
	if s, _, n := probe(t, p[0].Path); n != 50 || s > 2.2 {
		t.Error(s, n)
	}
	if s, _, n := probe(t, p[1].Path); n != 100 || math.Abs(s-4) > .2 {
		t.Error(s, n)
	}
	os.WriteFile(in, []byte("nothing of use here"), 0o600)
	if _, err := Pieces(in, dir, 0); err == nil {
		t.Error("rubbish")
	}
}

// A header that tells a length although its content follows would double it.
func TestHeaderLosesItsLength(t *testing.T) {
	b, _ := os.ReadFile("testdata/fi.mp4")
	n := 0
	for kind, at := range map[string]int{"mvhd": 16, "tkhd": 20, "mdhd": 16} {
		for i := range b {
			if strings.HasPrefix(string(b[i:]), kind) {
				b[i+4+at+2] = 7
				n++
			}
		}
	}
	undate(b)
	for kind, at := range map[string]int{"mvhd": 16, "tkhd": 20, "mdhd": 16} {
		for i := range b {
			if strings.HasPrefix(string(b[i:]), kind) && string(b[i+4+at:i+8+at]) != "\x00\x00\x00\x00" {
				t.Error(kind, b[i+4+at:i+8+at])
			}
		}
	}
	if n < 3 {
		t.Error("found", n)
	}
}

func TestLength(t *testing.T) {
	if s, err := Length(context.Background(), local, "https://x.com/v/f.m3u8"); err != nil || math.Abs(s-6) > .2 {
		t.Error(s, err)
	}
}

// Fragments numbered with gaps, as where a page counts picture and sound together, are all
// kept: macOS would stop at the first gap.
func TestNumbersInARow(t *testing.T) {
	b, _ := os.ReadFile("testdata/v.mp4")
	n := 0
	for i := range b[:len(b)-12] {
		if string(b[i:i+4]) == "mfhd" {
			n += 2
			b[i+11] = byte(n)
		}
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "in")
	os.WriteFile(in, b, 0o600)
	p, err := Pieces(in, dir, 0)
	if err != nil || len(p) != 1 || n < 4 {
		t.Fatal(p, err, n)
	}
	out, _ := os.ReadFile(p[0].Path)
	want := byte(0)
	for i := range out[:len(out)-12] {
		if string(out[i:i+4]) == "mfhd" {
			if want++; out[i+11] != want {
				t.Error(out[i+11], want)
			}
		}
	}
	if int(want) != n/2 {
		t.Error(want, n)
	}
}
