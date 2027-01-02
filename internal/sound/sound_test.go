package sound

import (
	"encoding/binary"
	"testing"
)

func TestSounds(t *testing.T) {
	for name := range makers {
		b := Get(name)
		if string(b[:4]) != "RIFF" || int(binary.LittleEndian.Uint32(b[4:])) != len(b)-8 || int(binary.LittleEndian.Uint32(b[40:])) != len(b)-44 {
			t.Fatal(name, "is not a proper WAV file")
		}
		top, l := 0, b[44:]
		for i := 0; i < len(l); i += 2 {
			v := int(int16(binary.LittleEndian.Uint16(l[i:])))
			top = max(top, v, -v)
		}
		first, last := int16(binary.LittleEndian.Uint16(l)), int16(binary.LittleEndian.Uint16(l[len(l)-2:]))
		if top < 1500 || top > 11000 || len(l) > 2*rate || first != 0 || last != 0 {
			t.Error(name, "should be soft, short and without a knock:", top, len(l), first, last)
		}
	}
	if Get("nothing") != nil {
		t.Error("a sound nobody made")
	}
}
