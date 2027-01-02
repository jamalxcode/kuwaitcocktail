// Package media turns what websites stream into files: it follows HLS playlists, puts
// the pieces together and rewrites transport streams as MP4. It never breaks protection;
// encrypted streams are refused.
package media

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	ErrProtected = errors.New("The site protects this, so it can’t be saved")
	ErrLive      = errors.New("This is a live broadcast. It can be saved once it has ended")
)

// Piece is part of a track on disk. At is where it starts in seconds; below zero it
// follows the one before it in the same Track.
type Piece struct {
	Path  string  `json:"path"`
	At    float64 `json:"at"`
	Track int     `json:"track"`
}

// Get fetches an address; length 0 means all of it.
type Get func(ctx context.Context, url string, from, length int64) (io.ReadCloser, error)

type segment struct {
	url       string
	from, n   int64
	init      string // address and range of its header, "" for none
	initURL   string
	initFrom  int64
	initN     int64
	breakHere bool // the clock starts over
	secs      float64
}

type variant struct {
	url, audio    string
	bandwidth, hi int
}

var attr = regexp.MustCompile(`([A-Z0-9-]+)=("[^"]*"|[^,]*)`)

func attrs(s string) map[string]string {
	m := map[string]string{}
	for _, a := range attr.FindAllStringSubmatch(s, -1) {
		m[a[1]] = strings.Trim(a[2], `"`)
	}
	return m
}

func byteRange(s string, last int64) (from, n int64) {
	a, b, ok := strings.Cut(s, "@")
	n, _ = strconv.ParseInt(a, 10, 64)
	if from = last; ok {
		from, _ = strconv.ParseInt(b, 10, 64)
	}
	return
}

// parse reads a playlist: either the choices it offers or its segments.
func parse(text, base string) (vars []variant, audio map[string]string, segs []segment, err error) {
	if !strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(text, "\ufeff")), "#EXTM3U") {
		return nil, nil, nil, errors.New("The site did not send a playlist")
	}
	b, err := url.Parse(base)
	if err != nil {
		return nil, nil, nil, err
	}
	abs := func(s string) string {
		if u, err := b.Parse(s); err == nil {
			return u.String()
		}
		return s
	}
	audio = map[string]string{}
	var cur segment
	var next *variant
	var last int64
	ended := false
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		tag, val, _ := strings.Cut(l, ":")
		switch tag {
		case "#EXT-X-STREAM-INF":
			a := attrs(val)
			bw, _ := strconv.Atoi(a["BANDWIDTH"])
			_, h, _ := strings.Cut(a["RESOLUTION"], "x")
			hi, _ := strconv.Atoi(h)
			next = &variant{audio: a["AUDIO"], bandwidth: bw, hi: hi}
		case "#EXT-X-MEDIA":
			if a := attrs(val); a["TYPE"] == "AUDIO" && a["URI"] != "" && (audio[a["GROUP-ID"]] == "" || a["DEFAULT"] == "YES") {
				audio[a["GROUP-ID"]] = abs(a["URI"])
			}
		case "#EXT-X-KEY", "#EXT-X-SESSION-KEY":
			if m := attrs(val)["METHOD"]; m != "NONE" {
				return nil, nil, nil, ErrProtected
			}
		case "#EXT-X-MAP":
			a := attrs(val)
			cur.initURL, cur.initFrom, cur.initN = abs(a["URI"]), 0, 0
			if r := a["BYTERANGE"]; r != "" {
				cur.initFrom, cur.initN = byteRange(r, 0)
			}
			cur.init = fmt.Sprint(cur.initURL, "#", cur.initFrom, "+", cur.initN)
		case "#EXT-X-BYTERANGE":
			cur.from, cur.n = byteRange(val, last)
		case "#EXTINF":
			s, _, _ := strings.Cut(val, ",")
			cur.secs, _ = strconv.ParseFloat(strings.TrimSpace(s), 64)
		case "#EXT-X-DISCONTINUITY":
			cur.breakHere = len(segs) > 0
		case "#EXT-X-ENDLIST":
			ended = true
		default:
			if l == "" || strings.HasPrefix(l, "#") {
				continue
			}
			if next != nil {
				next.url = abs(l)
				vars = append(vars, *next)
				next = nil
				continue
			}
			cur.url = abs(l)
			segs = append(segs, cur)
			last = cur.from + cur.n
			cur.from, cur.n, cur.breakHere, cur.secs = 0, 0, false, 0
		}
	}
	if len(vars) == 0 && len(segs) == 0 {
		return nil, nil, nil, errors.New("The playlist is empty")
	}
	if len(vars) == 0 && !ended {
		return nil, nil, nil, ErrLive
	}
	return
}

const maxList = 16 << 20

func playlist(ctx context.Context, get Get, u string) ([]variant, map[string]string, []segment, error) {
	r, err := get(ctx, u, 0, 0)
	if err != nil {
		return nil, nil, nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, maxList))
	if err != nil {
		return nil, nil, nil, err
	}
	return parse(string(b), u)
}

// Length returns how many seconds a stream takes, to tell which of several a player shows.
func Length(ctx context.Context, get Get, u string) (secs float64, err error) {
	vars, _, segs, err := playlist(ctx, get, u)
	if err == nil && len(vars) > 0 {
		_, _, segs, err = playlist(ctx, get, vars[0].url)
	}
	for _, s := range segs {
		secs += s.secs
	}
	return secs, err
}

// HLS saves a stream in dir, in the best quality offered, or only its sound if the site
// offers that separately. progress gets the bytes so far and the share done.
func HLS(ctx context.Context, get Get, u, dir string, sound bool, progress func(got int64, done float64)) ([]Piece, error) {
	vars, audio, segs, err := playlist(ctx, get, u)
	if err != nil {
		return nil, err
	}
	type job struct {
		segs  []segment
		track int
	}
	var jobs []job
	if len(vars) > 0 {
		best := vars[0]
		for _, v := range vars[1:] {
			if v.hi > best.hi || v.hi == best.hi && v.bandwidth > best.bandwidth {
				best = v
			}
		}
		list := []string{best.url}
		if a := audio[best.audio]; a != "" {
			list = append(list, a)
			if sound {
				list = []string{a}
			}
		}
		for i, l := range list {
			_, _, s, err := playlist(ctx, get, l)
			if err != nil {
				return nil, err
			}
			if len(s) == 0 {
				return nil, errors.New("The playlist is empty")
			}
			jobs = append(jobs, job{s, i})
		}
	} else {
		jobs = []job{{segs, 0}}
	}
	total, done, got := 0, 0, int64(0)
	for _, j := range jobs {
		total += len(j.segs)
	}
	var out []Piece
	for _, j := range jobs {
		p, err := join(ctx, get, j.segs, filepath.Join(dir, fmt.Sprint("t", j.track)), func(n int64) {
			done++
			got += n
			progress(got, float64(done)/float64(total))
		})
		if err != nil {
			return nil, err
		}
		for i := range p {
			p[i].Track = j.track
		}
		out = append(out, p...)
	}
	return out, nil
}

const ahead = 4 // segments fetched at once

// join fetches segments in order, a few at a time, and writes them as playable files.
func join(ctx context.Context, get Get, segs []segment, base string, step func(int64)) (out []Piece, err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	type got struct {
		data []byte
		err  error
	}
	fetch := func(u string, from, n int64) ([]byte, error) {
		for try := 0; ; try++ {
			r, err := get(ctx, u, from, n)
			var b []byte
			if err == nil {
				b, err = io.ReadAll(io.LimitReader(r, 512<<20))
				r.Close()
			}
			if err == nil || try == 2 || ctx.Err() != nil {
				return b, err
			}
		}
	}
	queue := make(chan chan got, ahead-1)
	go func() {
		defer close(queue)
		for _, s := range segs {
			c := make(chan got, 1)
			select {
			case queue <- c:
			case <-ctx.Done():
				return
			}
			go func() { b, err := fetch(s.url, s.from, s.n); c <- got{b, err} }()
		}
	}()
	var f *os.File    // pieces that only need joining
	var ts *Remuxer   // transport streams need a new container
	var header string // of the piece being written
	defer func() {
		if f != nil {
			f.Close()
		}
		if ts != nil {
			ts.f.Close()
		}
	}()
	open := func(ext string) error {
		if f != nil {
			f.Close()
		}
		p := fmt.Sprint(base, "-", len(out), ext)
		out = append(out, Piece{Path: p, At: -1})
		f, err = os.Create(p)
		return err
	}
	for i := 0; i < len(segs); i++ {
		c, ok := <-queue
		if !ok {
			return nil, ctx.Err()
		}
		g := <-c
		if g.err != nil {
			return nil, g.err
		}
		s, b := segs[i], g.data
		switch kindOf(b) {
		case "ts":
			if ts == nil {
				p := base + ".mp4"
				if ts, err = NewRemuxer(p); err != nil {
					return nil, err
				}
				out = append(out, Piece{Path: p, At: -1})
			}
			if err := ts.Write(b, s.breakHere); err != nil {
				return nil, err
			}
		case "mp4":
			if f == nil || s.breakHere || s.init != header {
				if err := open(".mp4"); err != nil {
					return nil, err
				}
				header = s.init
				if s.initURL != "" {
					h, err := fetch(s.initURL, s.initFrom, s.initN)
					if err != nil {
						return nil, err
					}
					undate(h)
					if _, err := f.Write(h); err != nil {
						return nil, err
					}
				}
			}
			if _, err := f.Write(b); err != nil {
				return nil, err
			}
		case "aac", "mp3":
			if f == nil {
				if err := open("." + kindOf(b)); err != nil {
					return nil, err
				}
			}
			if _, err := f.Write(afterID3(b)); err != nil {
				return nil, err
			}
		default:
			return nil, errors.New("The stream is in a form this browser can’t save")
		}
		step(int64(len(b)))
	}
	if ts != nil {
		err = ts.Close()
	}
	if err != nil {
		return nil, err
	}
	for i := range out { // fragments keep the clock of the broadcast; a file starts at zero
		if strings.HasSuffix(out[i].Path, ".mp4") && ts == nil {
			if err := restart(out[i].Path); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

func afterID3(b []byte) []byte {
	for len(b) > 10 && string(b[:3]) == "ID3" {
		n := 10 + int(b[6]&127)<<21 + int(b[7]&127)<<14 + int(b[8]&127)<<7 + int(b[9]&127)
		if n > len(b) {
			break
		}
		b = b[n:]
	}
	return b
}

func kindOf(b []byte) string {
	if len(b) > 188 && b[0] == 0x47 && b[188] == 0x47 {
		return "ts"
	}
	if len(b) > 8 {
		switch string(b[4:8]) {
		case "ftyp", "styp", "moof", "sidx", "moov", "emsg", "prft", "free":
			return "mp4"
		}
	}
	if a := afterID3(b); len(a) > 2 && a[0] == 0xff {
		if a[1]&0xf6 == 0xf0 {
			return "aac"
		}
		if a[1]&0xe0 == 0xe0 {
			return "mp3"
		}
	}
	return ""
}

func be32(b []byte) int64 { return int64(binary.BigEndian.Uint32(b)) }
