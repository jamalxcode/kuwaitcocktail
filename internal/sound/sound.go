// Package sound makes the browser's small sounds. They are worked out here, so there are no
// recordings to ship or to read from disk.
package sound

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/rand/v2"
	"sync"
)

const rate = 44100

// Each is a second at most, and much quieter than full volume.
var makers = map[string]func() []float64{
	"close":   func() []float64 { return click(0.07, 620, 300) },                                       // a tab goes: a soft tock, falling
	"pin":     func() []float64 { return join(click(0.03, 900, 900), 0.045, click(0.08, 1250, 1180)) }, // it snaps in
	"done":    func() []float64 { return join(bell(0.45, 659.3), 0.11, bell(0.7, 987.8)) },             // a download is there: two notes up
	"crumple": crumple,                                                                                 // paper
}

var (
	mu   sync.Mutex
	made = map[string][]byte{}
)

// Get returns a sound as a WAV file, or nil if there is none of that name.
func Get(name string) []byte {
	mu.Lock()
	defer mu.Unlock()
	if made[name] == nil && makers[name] != nil {
		made[name] = wav(makers[name]())
	}
	return made[name]
}

// click is a short tone that slides from one pitch to another and dies away at once.
func click(secs, from, to float64) []float64 {
	l, turn := make([]float64, int(secs*rate)), 0.0
	for i := range l {
		t := float64(i) / float64(len(l))
		turn += 2 * math.Pi * (from + (to-from)*t) / rate
		l[i] = 0.22 * math.Sin(turn) * math.Exp(-6*t) * edge(i, len(l))
	}
	return l
}

func bell(secs, pitch float64) []float64 {
	l := make([]float64, int(secs*rate))
	for i := range l {
		t := float64(i) / rate
		l[i] = 0.13 * (math.Sin(2*math.Pi*pitch*t) + 0.25*math.Sin(4*math.Pi*pitch*t)*math.Exp(-9*t)) * math.Exp(-6*t) * edge(i, len(l))
	}
	return l
}

// crumple is many tiny crackles, close together at first.
func crumple() []float64 {
	r, l := rand.New(rand.NewPCG(7, 21)), make([]float64, int(0.5*rate))
	for range 70 {
		at, n, loud := int(math.Pow(r.Float64(), 1.6)*0.42*rate), 60+r.IntN(500), 0.05+0.13*r.Float64()
		last := 0.0
		for i := 0; i < n && at+i < len(l); i++ {
			last += 0.45 * (r.Float64()*2 - 1 - last) // not too sharp
			l[at+i] += loud * last * math.Exp(-5*float64(i)/float64(n))
		}
	}
	for i := range l {
		l[i] = max(-0.3, min(0.3, l[i])) * edge(i, len(l))
	}
	return l
}

// edge takes away the knock of a sound that starts or ends at once.
func edge(i, n int) float64 {
	return min(1, float64(i)/(0.002*rate), float64(n-1-i)/(0.008*rate))
}

// join starts the second sound some seconds after the first.
func join(a []float64, after float64, b []float64) []float64 {
	at := int(after * rate)
	l := make([]float64, max(len(a), at+len(b)))
	copy(l, a)
	for i, v := range b {
		l[at+i] += v
	}
	return l
}

func wav(l []float64) []byte {
	var b bytes.Buffer
	n := uint32(len(l) * 2)
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, 36+n)
	b.WriteString("WAVEfmt ")
	binary.Write(&b, binary.LittleEndian, struct {
		Size         uint32
		Kind, Tracks uint16
		Rate, Bytes  uint32
		Block, Bits  uint16
	}{16, 1, 1, rate, rate * 2, 2, 16})
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, n)
	for _, v := range l {
		binary.Write(&b, binary.LittleEndian, int16(v*32767))
	}
	return b.Bytes()
}
