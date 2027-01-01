package media

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"os"
)

// Remuxer rewrites an MPEG transport stream with H.264 and AAC, the usual form of HLS, as
// an MP4 file, without touching picture or sound.
type Remuxer struct {
	f    *os.File
	w    *bufio.Writer
	at   int64 // next byte in the file
	pmt  int
	pids map[int]*track
	all  []*track

	shift  int64 // added to the stream's clock, 90 kHz
	reset  bool  // the clock starts over
	begun  bool
	newest int64 // end of what was written
}

type sample struct {
	at, dts, pts int64 // at 90 kHz
	n            int
	key          bool
}

type track struct {
	video    bool
	buf      []byte // the PES packet being collected
	samples  []sample
	sps, pps []byte
	w, h     int
	asc      []byte // AAC configuration
	rate     int
	channels int
	rest     []byte // part of a sound frame
	last     int64  // unwrapped clock
	next     int64  // when the next sound frame is due
}

const clock = 90000

func NewRemuxer(path string) (*Remuxer, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	r := &Remuxer{f: f, w: bufio.NewWriterSize(f, 1<<20), pids: map[int]*track{}, pmt: -1}
	head := append(atom("ftyp", []byte("isom\x00\x00\x02\x00isomiso2avc1mp41")), 0, 0, 0, 1)
	head = append(head, "mdat\x00\x00\x00\x00\x00\x00\x00\x00"...) // its size is filled in at the end
	_, err = r.w.Write(head)
	r.at = int64(len(head))
	return r, err
}

// Write takes one segment.
func (r *Remuxer) Write(b []byte, restarts bool) error {
	r.reset = r.reset || restarts
	for len(b) >= 188 {
		if b[0] != 0x47 {
			i := bytes.IndexByte(b, 0x47)
			if i < 0 {
				break
			}
			b = b[i:]
			continue
		}
		if err := r.packet(b[:188]); err != nil {
			return err
		}
		b = b[188:]
	}
	for _, t := range r.all {
		if err := r.flush(t); err != nil {
			return err
		}
	}
	return nil
}

func (r *Remuxer) packet(p []byte) error {
	start, pid := p[1]&0x40 != 0, int(p[1]&31)<<8|int(p[2])
	if p[3]&0xc0 != 0 {
		return ErrProtected
	}
	body := p[4:]
	if p[3]&0x20 != 0 {
		n := int(body[0]) + 1
		if n > len(body) {
			return nil
		}
		body = body[n:]
	}
	if p[3]&0x10 == 0 || len(body) == 0 {
		return nil
	}
	table := func() []byte {
		if !start || int(body[0])+4 > len(body) {
			return nil
		}
		s := body[int(body[0])+1:]
		n := 3 + (int(s[1]&15)<<8 | int(s[2])) - 4 // without the checksum
		if n > len(s) || n < 8 {
			return nil
		}
		return s[:n]
	}
	switch {
	case pid == 0:
		for s := table(); len(s) >= 12; s = append(s[:8:8], s[12:]...) {
			if s[8] != 0 || s[9] != 0 {
				r.pmt = int(s[10]&31)<<8 | int(s[11])
				break
			}
		}
	case pid == r.pmt:
		s := table()
		if len(s) < 12 {
			return nil
		}
		i := 12 + (int(s[10]&15)<<8 | int(s[11]))
		for ; i+5 <= len(s); i += 5 + (int(s[i+3]&15)<<8 | int(s[i+4])) {
			id := int(s[i+1]&31)<<8 | int(s[i+2])
			if r.pids[id] != nil {
				continue
			}
			var t *track
			switch s[i] {
			case 0x1b:
				t = &track{video: true}
			case 0x0f:
				t = &track{}
			case 0x24, 0x03, 0x04, 0x11, 0x81, 0x87, 0x42, 0x01, 0x02:
				return errors.New("This stream uses a format that can’t be saved yet")
			default:
				continue // captions and the like
			}
			for _, o := range r.all {
				if o.video == t.video { // the same track under a new number, or a second language
					t = o
				}
			}
			if r.pids[id] = t; t.samples == nil && t.buf == nil {
				r.add(t)
			}
		}
	case r.pids[pid] != nil:
		t := r.pids[pid]
		if start {
			if err := r.flush(t); err != nil {
				return err
			}
			t.buf = append(t.buf[:0], body...)
		} else if len(t.buf) > 0 {
			t.buf = append(t.buf, body...)
		}
	}
	return nil
}

func (r *Remuxer) add(t *track) {
	for _, o := range r.all {
		if o == t {
			return
		}
	}
	r.all = append(r.all, t)
}

func stamp(b []byte) int64 {
	return int64(b[0]>>1&7)<<30 | int64(b[1])<<22 | int64(b[2]>>1)<<15 | int64(b[3])<<7 | int64(b[4]>>1)
}

// flush writes the collected packet.
func (r *Remuxer) flush(t *track) error {
	b := t.buf
	t.buf = t.buf[:0]
	if len(b) < 14 || b[0] != 0 || b[1] != 0 || b[2] != 1 || b[7]&0x80 == 0 || 9+int(b[8]) > len(b) {
		return nil
	}
	pts := stamp(b[9:])
	dts := pts
	if b[7]&0x40 != 0 && b[8] >= 10 {
		dts = stamp(b[14:])
	}
	lag := (pts - dts) & (1<<33 - 1) // both wrap around after 26 hours
	if lag > 1<<32 {
		lag = 0
	}
	if r.reset || !r.begun {
		r.shift, r.reset, r.begun = r.newest-dts, false, true
		for _, o := range r.all {
			o.last = 0
		}
	}
	for t.last-dts > 1<<32 {
		dts += 1 << 33
	}
	t.last = dts
	dts += r.shift
	b = b[9+int(b[8]):]
	if t.video {
		return r.picture(t, b, dts, dts+lag)
	}
	return r.sound(t, b, dts)
}

func (r *Remuxer) picture(t *track, b []byte, dts, pts int64) error {
	var out []byte
	key := false
	for _, n := range nals(b) {
		switch n[0] & 31 {
		case 7:
			if t.sps == nil {
				t.sps = bytes.Clone(n)
				t.w, t.h = size(n)
			}
		case 8:
			if t.pps == nil {
				t.pps = bytes.Clone(n)
			}
		case 9, 12:
			continue
		case 5:
			key = true
		}
		out = binary.BigEndian.AppendUint32(out, uint32(len(n)))
		out = append(out, n...)
	}
	if len(out) == 0 || t.sps == nil || len(t.samples) == 0 && !key {
		return nil // starts at the first whole picture
	}
	if n := len(t.samples); n > 0 && dts <= t.samples[n-1].dts {
		dts = t.samples[n-1].dts + 1
	}
	return r.put(t, out, sample{dts: dts, pts: max(pts, dts), key: key})
}

func (r *Remuxer) put(t *track, b []byte, s sample) error {
	s.at, s.n = r.at, len(b)
	t.samples = append(t.samples, s)
	r.at += int64(len(b))
	r.newest = max(r.newest, s.dts+clock/30)
	_, err := r.w.Write(b)
	return err
}

var rates = []int{96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350}

func (r *Remuxer) sound(t *track, b []byte, dts int64) error {
	if len(t.rest) == 0 && (len(t.samples) == 0 || dts > t.next+clock/20 || dts < t.next-clock/20 && dts > t.samples[len(t.samples)-1].dts) {
		t.next = max(dts, 0)
	}
	b = append(t.rest, b...)
	for len(b) >= 7 {
		if b[0] != 0xff || b[1]&0xf6 != 0xf0 {
			b = b[1:]
			continue
		}
		n, head := int(b[3]&3)<<11|int(b[4])<<3|int(b[5]>>5), 7
		if b[1]&1 == 0 {
			head = 9
		}
		if n < head {
			b = b[1:]
			continue
		}
		if n > len(b) {
			break
		}
		if t.asc == nil {
			kind, f, ch := int(b[2]>>6)+1, int(b[2]>>2&15), int(b[2]&1)<<2|int(b[3]>>6)
			if f >= len(rates) {
				return errors.New("The sound of this stream can’t be read")
			}
			t.rate, t.channels = rates[f], ch
			t.asc = []byte{byte(kind<<3 | f>>1), byte(f<<7 | ch<<3)}
		}
		if err := r.put(t, b[head:n], sample{dts: t.next, pts: t.next, key: true}); err != nil {
			return err
		}
		t.next += int64(1024 * clock / t.rate)
		b = b[n:]
	}
	t.rest = bytes.Clone(b)
	return nil
}

// nals splits pictures at their start codes.
func nals(b []byte) (out [][]byte) {
	from := -1
	for i := 0; i+2 < len(b); i++ {
		if b[i] != 0 || b[i+1] != 0 || b[i+2] != 1 {
			continue
		}
		if from >= 0 {
			if n := bytes.TrimRight(b[from:i], "\x00"); len(n) > 0 {
				out = append(out, n)
			}
		}
		from = i + 3
		i += 2
	}
	if from >= 0 && from < len(b) {
		if n := bytes.TrimRight(b[from:], "\x00"); len(n) > 0 {
			out = append(out, n)
		}
	}
	return
}

// size reads the picture size from an H.264 sequence header.
func size(sps []byte) (w, h int) {
	defer func() {
		if recover() != nil { // cut short
			w, h = 1920, 1080
		}
	}()
	b := bytes.ReplaceAll(sps, []byte{0, 0, 3}, []byte{0, 0})
	at := 8 * 4
	bit := func() int { v := int(b[at/8]>>(7-at%8)) & 1; at++; return v }
	bits := func(n int) (v int) {
		for range n {
			v = v<<1 | bit()
		}
		return
	}
	ue := func() int {
		n := 0
		for bit() == 0 {
			n++
		}
		return 1<<n - 1 + bits(n)
	}
	se := func() int {
		v := ue()
		if v&1 == 1 {
			return (v + 1) / 2
		}
		return -v / 2
	}
	ue()
	chroma := 1
	switch b[1] {
	case 100, 110, 122, 244, 44, 83, 86, 118, 128:
		if chroma = ue(); chroma == 3 {
			bit()
		}
		ue()
		ue()
		bit()
		if bit() == 1 {
			for i := range map[bool]int{true: 12, false: 8}[chroma == 3] {
				if bit() == 0 {
					continue
				}
				last, next := 8, 8
				for range map[bool]int{true: 16, false: 64}[i < 6] {
					if next != 0 {
						next = (last + se() + 256) % 256
					}
					if next != 0 {
						last = next
					}
				}
			}
		}
	}
	ue()
	switch ue() {
	case 0:
		ue()
	case 1:
		bit()
		se()
		se()
		for range ue() {
			se()
		}
	}
	ue()
	bit()
	mbw, mbh, frame := ue()+1, ue()+1, bit()
	if frame == 0 {
		bit()
	}
	bit()
	w, h = mbw*16, mbh*16*(2-frame)
	if bit() == 1 {
		x, y := 2, 2*(2-frame)
		if chroma == 0 || chroma == 3 {
			x = 1
		}
		if chroma != 1 {
			y = 2 - frame
		}
		l, r, t, bo := ue(), ue(), ue(), ue()
		w, h = w-x*(l+r), h-y*(t+bo)
	}
	return
}

func atom(kind string, body ...[]byte) []byte {
	n := 8
	for _, b := range body {
		n += len(b)
	}
	out := append(binary.BigEndian.AppendUint32(make([]byte, 0, n), uint32(n)), kind...)
	for _, b := range body {
		out = append(out, b...)
	}
	return out
}

func u32(v ...int64) []byte {
	var b []byte
	for _, x := range v {
		b = binary.BigEndian.AppendUint32(b, uint32(x))
	}
	return b
}
func u16(v ...int) []byte {
	var b []byte
	for _, x := range v {
		b = binary.BigEndian.AppendUint16(b, uint16(x))
	}
	return b
}

var matrix = u32(0x10000, 0, 0, 0, 0x10000, 0, 0, 0, 0x40000000)

// Close writes the index.
func (r *Remuxer) Close() error {
	defer r.f.Close()
	for _, t := range r.all {
		if err := r.flush(t); err != nil {
			return err
		}
	}
	var traks []byte
	long, id := int64(0), int64(0)
	first := int64(-1)
	for _, t := range r.all {
		if len(t.samples) > 0 && (first < 0 || t.samples[0].pts < first) {
			first = t.samples[0].pts
		}
	}
	for _, t := range r.all {
		if len(t.samples) == 0 || t.video && t.pps == nil {
			continue
		}
		id++
		b, d := t.trak(id, first)
		traks = append(traks, b...)
		long = max(long, d)
	}
	if id == 0 {
		return errors.New("The stream holds no picture or sound that can be saved")
	}
	mvhd := atom("mvhd", u32(0, 0, 0, clock, long, 0x10000), u16(0x100, 0), u32(0, 0), matrix, make([]byte, 24), u32(id+1))
	if _, err := r.w.Write(atom("moov", mvhd, traks)); err != nil {
		return err
	}
	if err := r.w.Flush(); err != nil {
		return err
	}
	const ftyp = 8 + 24
	_, err := r.f.WriteAt(binary.BigEndian.AppendUint64(nil, uint64(r.at-ftyp)), ftyp+8)
	return err
}

func (t *track) trak(id, first int64) ([]byte, int64) {
	l := t.samples
	n := len(l)
	dur := func(i int) int64 {
		if i+1 < n {
			return l[i+1].dts - l[i].dts
		} else if n > 1 {
			return l[n-1].dts - l[n-2].dts
		}
		return clock / 30
	}
	run := func(f func(i int) int64) []byte { // equal values in a row are counted
		var b []byte
		k := int64(0)
		for i, c := 0, int64(0); i < n; i++ {
			c++
			if i+1 == n || f(i+1) != f(i) {
				b = append(b, u32(c, f(i))...)
				k++
				c = 0
			}
		}
		return append(u32(0, k), b...)
	}
	total := l[n-1].dts + dur(n-1) - l[0].dts
	sizes, offs, keys := u32(0, 0, int64(n)), u32(0, int64(n)), []byte{}
	nk := int64(0)
	for i, s := range l {
		sizes = append(sizes, u32(int64(s.n))...)
		offs = binary.BigEndian.AppendUint64(offs, uint64(s.at))
		if s.key {
			keys = append(keys, u32(int64(i+1))...)
			nk++
		}
	}
	var entry, media, extra []byte
	kind, vol := "soun", 0x100
	if t.video {
		kind, vol = "vide", 0
		avcc := append([]byte{1, t.sps[1], t.sps[2], t.sps[3], 0xff, 0xe1}, u16(len(t.sps))...)
		avcc = append(append(append(avcc, t.sps...), 1), u16(len(t.pps))...)
		entry = atom("avc1", u32(0), u16(0, 1), make([]byte, 16), u16(t.w, t.h), u32(0x480000, 0x480000, 0), u16(1), make([]byte, 32), u16(24, 0xffff), atom("avcC", append(avcc, t.pps...)))
		media = atom("vmhd", u32(1, 0, 0))
		extra = append(atom("ctts", run(func(i int) int64 { return l[i].pts - l[i].dts })), atom("stss", u32(0, nk), keys)...)
	} else {
		dec := append([]byte{4, byte(13 + 2 + len(t.asc)), 0x40, 0x15, 0, 0, 0}, u32(0, 0)...)
		dec = append(append(dec, 5, byte(len(t.asc))), t.asc...)
		es := append([]byte{3, byte(3 + len(dec) + 3), 0, byte(id), 0}, dec...)
		es = append(es, 6, 1, 2)
		entry = atom("mp4a", u32(0), u16(0, 1), u32(0, 0), u16(max(1, t.channels), 16), u32(0), u32(int64(t.rate)<<16), atom("esds", u32(0), es))
		media = atom("smhd", u32(0, 0))
	}
	stbl := atom("stbl", atom("stsd", u32(0, 1), entry), atom("stts", run(dur)), extra, atom("stsc", u32(0, 1, 1, 1, 1)), atom("stsz", sizes), atom("co64", offs))
	minf := atom("minf", media, atom("dinf", atom("dref", u32(0, 1), atom("url ", u32(1)))), stbl)
	mdia := atom("mdia", atom("mdhd", u32(0, 0, 0, clock, total), u16(0x55c4, 0)), atom("hdlr", u32(0, 0), []byte(kind), make([]byte, 12), []byte("\x00")), minf)
	edits := u32(0, 1)
	if gap := l[0].pts - first; gap > 0 { // it starts later than the other track
		edits = append(u32(0, 2, gap), u32(0xffffffff, 0x10000)...)
		total += gap
	}
	edits = append(edits, u32(l[n-1].dts+dur(n-1)-l[0].dts, l[0].pts-l[0].dts, 0x10000)...)
	tkhd := atom("tkhd", u32(3, 0, 0, id, 0, total, 0, 0), u16(0, 0, vol, 0), matrix, u32(int64(t.w)<<16, int64(t.h)<<16))
	return atom("trak", tkhd, atom("edts", atom("elst", edits)), mdia), total
}
