package media

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
)

// Fragmented MP4, which players are fed in parts: a header (moov) and then fragments
// (moof and mdat), each with its time.

type mbox struct {
	kind   string
	at, n  int64 // in the file, header included
	head   int64
	inside []byte // for the small ones that matter
}

// boxes lists what a file holds. A cut-off last box is left out.
func boxes(f io.ReaderAt, size int64) (out []mbox, err error) {
	for at := int64(0); at+8 <= size; {
		var h [16]byte
		n, _ := f.ReadAt(h[:], at)
		if n < 8 {
			break
		}
		b := mbox{kind: string(h[4:8]), at: at, n: be32(h[:4]), head: 8}
		if b.n == 1 && n == 16 {
			b.n, b.head = int64(binary.BigEndian.Uint64(h[8:])), 16
		} else if b.n == 0 {
			b.n = size - at
		}
		if b.n < b.head || at+b.n > size {
			break
		}
		if (b.kind == "moov" || b.kind == "moof") && b.n < 64<<20 {
			b.inside = make([]byte, b.n-b.head)
			if _, err := f.ReadAt(b.inside, at+b.head); err != nil {
				return nil, err
			}
		}
		out = append(out, b)
		at += b.n
	}
	return
}

// walk calls f for each box of a kind, at any depth within the usual containers.
func walk(b []byte, kind string, f func(body []byte)) {
	for len(b) >= 8 {
		n := be32(b)
		if n < 8 || n > int64(len(b)) {
			return
		}
		switch k := string(b[4:8]); {
		case k == kind:
			f(b[8:n])
		case k == "trak" || k == "mdia" || k == "traf" || k == "mvex" || k == "minf" || k == "stbl":
			walk(b[8:n], kind, f)
		}
		b = b[n:]
	}
}

// undated takes the length out of a header whose content only follows in fragments. macOS
// would add the two up and show a video as twice as long.
func undated(moov []byte) {
	split, filled := false, false
	walk(moov, "trex", func([]byte) { split = true })
	walk(moov, "stts", func(b []byte) { filled = filled || len(b) >= 8 && be32(b[4:]) > 0 })
	if !split || filled {
		return
	}
	for kind, at := range map[string]int{"mvhd": 16, "tkhd": 20, "mdhd": 16} {
		walk(moov, kind, func(b []byte) {
			at, n := at, 4
			if len(b) > 0 && b[0] == 1 { // wider times
				at, n = at+8, 8
			}
			if len(b) >= at+n {
				clear(b[at : at+n])
			}
		})
	}
}

// undate does the same for a header on its own.
func undate(h []byte) {
	for len(h) >= 8 {
		n := be32(h)
		if n < 8 || n > int64(len(h)) {
			return
		}
		if string(h[4:8]) == "moov" {
			undated(h[8:n])
		}
		h = h[n:]
	}
}

// scales maps track numbers to their clock.
func scales(moov []byte) map[int64]float64 {
	m := map[int64]float64{}
	walk(moov, "trak", func(t []byte) {
		id, scale := int64(0), 0.0
		walk(t, "tkhd", func(b []byte) {
			if at := map[bool]int{true: 20, false: 12}[len(b) > 0 && b[0] == 1]; len(b) >= at+4 {
				id = be32(b[at:])
			}
		})
		walk(t, "mdhd", func(b []byte) {
			if at := map[bool]int{true: 20, false: 12}[len(b) > 0 && b[0] == 1]; len(b) >= at+4 {
				scale = float64(be32(b[at:]))
			}
		})
		m[id] = scale
	})
	return m
}

// times calls f with the track and time of each part of a fragment; what it returns is
// put back.
func times(moof []byte, f func(track int64, t uint64) uint64) {
	walk(moof, "traf", func(b []byte) {
		id := int64(0)
		walk(b, "tfhd", func(b []byte) {
			if len(b) >= 8 {
				id = be32(b[4:])
			}
		})
		walk(b, "tfdt", func(b []byte) {
			if len(b) >= 12 && b[0] == 1 {
				binary.BigEndian.PutUint64(b[4:], f(id, binary.BigEndian.Uint64(b[4:])))
			} else if len(b) >= 8 && b[0] == 0 {
				binary.BigEndian.PutUint32(b[4:], uint32(f(id, uint64(be32(b[4:])))))
			}
		})
	})
}

// numbered gives fragments numbers in a row. A page may number those of picture and sound
// together; macOS takes a missing number for a missing part and stops there.
func numbered(moof []byte, n int) {
	walk(moof, "mfhd", func(b []byte) {
		if len(b) >= 8 {
			binary.BigEndian.PutUint32(b[4:], uint32(n))
		}
	})
}

// Seconds returns how long each track of a finished file is.
func Seconds(path string) (out []float64) {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil
	}
	l, _ := boxes(f, st.Size())
	for _, b := range l {
		if b.kind != "moov" {
			continue
		}
		walk(b.inside, "mdhd", func(b []byte) {
			if len(b) >= 32 && b[0] == 1 {
				out = append(out, float64(binary.BigEndian.Uint64(b[24:]))/max(1, float64(be32(b[20:]))))
			} else if len(b) >= 20 && b[0] == 0 {
				out = append(out, float64(be32(b[16:]))/max(1, float64(be32(b[12:]))))
			}
		})
	}
	return
}

func startOf(moof []byte, sc map[int64]float64) float64 {
	at := -1.0
	times(moof, func(id int64, t uint64) uint64 {
		if s := sc[id]; s > 0 {
			if x := float64(t) / s; at < 0 || x < at {
				at = x
			}
		}
		return t
	})
	return max(at, 0)
}

func shift(moof []byte, sc map[int64]float64, by float64) {
	times(moof, func(id int64, t uint64) uint64 {
		if d := uint64(by*sc[id] + 0.5); d < t {
			return t - d
		}
		return 0
	})
}

// restart moves the clock of a file so that it begins at zero.
func restart(path string) error {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	l, err := boxes(f, st.Size())
	if err != nil {
		return err
	}
	var sc map[int64]float64
	first := -1.0
	for _, b := range l {
		switch b.kind {
		case "moov":
			sc = scales(b.inside)
		case "moof":
			if first < 0 {
				first = startOf(b.inside, sc)
			}
			if first == 0 {
				return nil
			}
			shift(b.inside, sc, first)
			if _, err := f.WriteAt(b.inside, b.at+b.head); err != nil {
				return err
			}
		}
	}
	return nil
}

// Pieces sorts out what a page fed to its player: parts may come in any order, twice, and
// in changing quality. Of two for the same moment the later one wins.
func Pieces(path, dir string, track int) ([]Piece, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	l, err := boxes(f, st.Size())
	if err != nil {
		return nil, err
	}
	type part struct {
		head  int // which header
		t     float64
		moof  []byte
		datas []mbox
	}
	var heads [][]mbox
	var clocks []map[int64]float64
	var parts []part
	var ftyp *mbox
	for i, b := range l {
		switch b.kind {
		case "ftyp":
			ftyp = &l[i]
		case "moov":
			h := []mbox{b}
			if ftyp != nil {
				h = []mbox{*ftyp, b}
			}
			heads, clocks = append(heads, h), append(clocks, scales(b.inside))
		case "moof":
			if n := len(heads) - 1; n >= 0 {
				parts = append(parts, part{n, startOf(b.inside, clocks[n]), b.inside, nil})
			}
		case "mdat":
			if n := len(parts) - 1; n >= 0 {
				parts[n].datas = append(parts[n].datas, b)
			}
		}
	}
	parts = slices.DeleteFunc(parts, func(p part) bool { return len(p.datas) == 0 })
	if len(parts) == 0 {
		return nil, errors.New("Nothing that can be saved was played")
	}
	slices.SortStableFunc(parts, func(a, b part) int {
		if a.t < b.t-0.02 {
			return -1
		} else if a.t > b.t+0.02 {
			return 1
		}
		return 0
	})
	var keep []part
	for _, p := range parts {
		if n := len(keep); n > 0 && p.t-keep[n-1].t < 0.02 {
			keep[n-1] = p
		} else {
			keep = append(keep, p)
		}
	}
	var out []Piece
	var w *os.File
	defer func() {
		if w != nil {
			w.Close()
		}
	}()
	copyBox := func(b mbox) error {
		_, err := io.Copy(w, io.NewSectionReader(f, b.at, b.n))
		return err
	}
	same := func(a, b int) bool { // a header sent again for the same quality
		x, y := heads[a][len(heads[a])-1].inside, heads[b][len(heads[b])-1].inside
		return a == b || slices.Equal(x, y)
	}
	last, count := -1, 0
	for _, p := range keep {
		if last < 0 || !same(p.head, last) {
			if w != nil {
				w.Close()
			}
			name := filepath.Join(dir, fmt.Sprintf("p%d-%d.mp4", track, len(out)))
			if w, err = os.Create(name); err != nil {
				return nil, err
			}
			out = append(out, Piece{Path: name, At: p.t, Track: track})
			for _, b := range heads[p.head] {
				at, _ := w.Seek(0, io.SeekCurrent)
				if err := copyBox(b); err != nil {
					return nil, err
				}
				if b.kind == "moov" {
					undated(b.inside)
					if _, err := w.WriteAt(b.inside, at+b.head); err != nil {
						return nil, err
					}
				}
			}
		}
		last = p.head
		shift(p.moof, clocks[p.head], out[len(out)-1].At)
		count++
		numbered(p.moof, count)
		var h [8]byte
		binary.BigEndian.PutUint32(h[:], uint32(len(p.moof)+8))
		copy(h[4:], "moof")
		w.Write(h[:])
		if _, err := w.Write(p.moof); err != nil {
			return nil, err
		}
		for _, b := range p.datas {
			if err := copyBox(b); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}
