package browser

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"github.com/jamalxcode/kuwaitcocktail/internal/platform"
)

func samplePic(size int) string {
	m := image.NewRGBA(image.Rect(0, 0, size, size))
	m.Set(1, 1, color.RGBA{200, 0, 0, 255})
	var b bytes.Buffer
	png.Encode(&b, m)
	return iconHead + base64.StdEncoding.EncodeToString(b.Bytes())
}

func TestCleanIcon(t *testing.T) {
	if s := cleanIcon(samplePic(48)); !strings.HasPrefix(s, iconHead) {
		t.Error("a good icon was refused")
	}
	for _, s := range []string{"", "data:image/svg+xml;base64,PHN2Zz4=", iconHead + "!", iconHead + "aGVsbG8=", samplePic(65), iconHead + strings.Repeat("A", 70<<10)} {
		if cleanIcon(s) != "" {
			t.Errorf("accepted %.60q", s)
		}
	}
}

func TestOnlyIconsOfKeptSitesAreWritten(t *testing.T) {
	sec := box{}
	a, _ := bookApp(t, sec)
	a.mu.Lock()
	a.icons.by["kept.com"], a.icons.by["seen.com"] = samplePic(8), samplePic(8)
	a.mu.Unlock()
	a.Book.Keep("https://www.kept.com/page", "Kept", "forever")
	until(t, "written", func() bool { return strings.Contains(sec.peek(iconsName), "kept.com") })
	if strings.Contains(sec.peek(iconsName), "seen.com") {
		t.Error("a site that was only visited was written down")
	}
	a.Erase()
	until(t, "erased", func() bool { return sec.peek(iconsName) == "" })
}

func TestDatabasesAreKeptOnlyWhileSignedIn(t *testing.T) {
	sec := box{}
	a, _ := bookApp(t, sec)
	a.mu.Lock()
	a.stays["a.com"] = []platform.Cookie{}
	a.rooms.dbs["https://a.com"], a.rooms.dbs["https://b.com"] = `[{"name":"auth"}]`, `[{"name":"auth"}]`
	a.mu.Unlock()
	a.saveRooms()
	until(t, "written", func() bool { return strings.Contains(sec.peek(basesName), "a.com") })
	if strings.Contains(sec.peek(basesName), "b.com") {
		t.Error("kept without being asked")
	}
	b := New(&host{}, a.Store, sec, "")
	if b.rooms.dbs["https://a.com"] == "" {
		t.Error("not read back")
	}
	a.mu.Lock()
	a.forget("a.com")
	a.mu.Unlock()
	until(t, "forgotten", func() bool { return sec.peek(basesName) == "" })
}
