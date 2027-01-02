package torrent

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	rain "github.com/cenkalti/rain/v2/torrent"
)

func str(s string) string { return fmt.Sprint(len(s), ":", s) }

// make a torrent of two files
func sample() (file []byte, hash string, data [2][]byte) {
	data[0], data[1] = make([]byte, 300000), make([]byte, 77777)
	rand.Read(data[0])
	rand.Read(data[1])
	all, sums := append(append([]byte{}, data[0]...), data[1]...), ""
	const piece = 32768
	for i := 0; i < len(all); i += piece {
		h := sha1.Sum(all[i:min(len(all), i+piece)])
		sums += string(h[:])
	}
	info := "d5:filesl" + "d6:lengthi300000e4:pathl" + str("a.bin") + "ee" + "d6:lengthi77777e4:pathl" + str("sub") + str("b.bin") + "eee" +
		"4:name" + str("Two files") + "12:piece lengthi32768e6:pieces" + str(sums) + "e"
	return []byte("d4:info" + info + "e"), fmt.Sprintf("%x", sha1.Sum([]byte(info))), data
}

func TestDownload(t *testing.T) {
	file, hash, data := sample()
	in, err := File(file)
	if err != nil || in.Name != "Two files" || in.Size != 377777 || len(in.Files) != 2 || in.Files[1] != "b.bin" {
		t.Fatal(in, err)
	}
	dir := t.TempDir() // someone who has it all
	p := filepath.Join(dir, "s", "Two files", "sub")
	os.MkdirAll(p, 0o755)
	os.WriteFile(filepath.Join(p, "../a.bin"), data[0], 0o644)
	os.WriteFile(filepath.Join(p, "b.bin"), data[1], 0o644)
	c := config()
	c.Database, c.DataDir, c.RPCEnabled, c.DHTEnabled, c.Host, c.MaxOpenFiles = filepath.Join(dir, "db"), dir, false, false, "127.0.0.1", 0
	s, err := rain.NewSession(c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	seed, err := s.AddTorrent(bytes.NewReader(file), &rain.AddTorrentOptions{ID: "s"})
	if err != nil {
		t.Fatal(err)
	}
	for range 100 {
		if seed.Stats().Status == rain.Seeding {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	peer := []string{fmt.Sprint("127.0.0.1:", seed.Port())}
	for _, j := range []*Job{{File: file}, {Magnet: "magnet:?xt=urn:btih:" + hash + "&dn=Two+files"}} {
		j.Dir, j.private, j.peers = t.TempDir(), true, peer
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		for again := range 2 { // the second time it is all there
			at, err := j.Run(ctx, func(State) {})
			if err != nil {
				t.Fatal(again, err, seed.Stats().Status)
			}
			a, _ := os.ReadFile(filepath.Join(at, "a.bin"))
			b, _ := os.ReadFile(filepath.Join(at, "sub/b.bin"))
			if !bytes.Equal(a, data[0]) || !bytes.Equal(b, data[1]) {
				t.Error("contents differ", at)
			}
		}
		cancel()
	}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	j := &Job{File: file, Dir: t.TempDir(), private: true}
	if _, err := j.Run(ctx, func(State) {}); err == nil {
		t.Error("nobody had it")
	}
	j.peers = peer // after a pause it goes on in the same place
	ctx, cancel = context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if at, err := j.Run(ctx, func(State) {}); err != nil {
		t.Error(err)
	} else if a, _ := os.ReadFile(filepath.Join(at, "a.bin")); !bytes.Equal(a, data[0]) {
		t.Error("contents differ after a pause")
	}
}

func TestReading(t *testing.T) {
	h := "0123456789abcdef0123456789abcdef01234567"
	if i, err := Magnet("magnet:?xt=urn:btih:" + h + "&dn=A+b"); err != nil || i.Name != "A b" {
		t.Error(i, err)
	}
	if i, err := Magnet("MAGNET:?xt=urn:btih:" + h); err != nil || i.Name != "Torrent 01234567" {
		t.Error(i, err)
	}
	for _, s := range []string{"magnet:?dn=x", "https://x.com", "magnet:?xt=urn:btih:zz", ""} {
		if _, err := Magnet(s); err == nil {
			t.Error(s)
		}
	}
	for _, s := range []string{"", "<html>", "de", "d4:infod4:name1:aee", "d4:info", "i5e", "99999999999:x", "d4:infod5:filesld6:lengthi1eee4:name1:aee"} {
		if _, err := File([]byte(s)); err == nil {
			t.Error(s)
		}
	}
	File(bytes.Repeat([]byte("l"), 1<<20))
}
