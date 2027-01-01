// Package torrent downloads what a magnet link or .torrent file describes. The protocol
// is github.com/cenkalti/rain (MIT); this package keeps it quiet and contained: no remote
// control, no open port on the network, nothing shared once the download is done.
package torrent

import (
	"bytes"
	"context"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	rlog "github.com/cenkalti/log"
	rain "github.com/cenkalti/rain/v2/torrent"
)

// Info is what is known before the download begins. A magnet link has no sizes.
type Info struct {
	Name  string   `json:"name"`
	Size  int64    `json:"size"`
	Files []string `json:"files"`
}

// State tells how far it is.
type State struct {
	Name      string
	Got, Size int64
	Peers     int
	Speed     int
	Note      string
}

type quiet struct{}

func (quiet) SetFormatter(rlog.Formatter) {}
func (quiet) SetLevel(rlog.Level)         {}
func (quiet) Handle(*rlog.Record)         {}
func (quiet) Close() error                { return nil }

// Magnet reads a magnet link.
func Magnet(link string) (Info, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || !strings.EqualFold(u.Scheme, "magnet") || len(link) > 16<<10 {
		return Info{}, errors.New("This is not a magnet link")
	}
	q := u.Query()
	for _, x := range q["xt"] {
		h, ok := strings.CutPrefix(x, "urn:btih:")
		if !ok {
			continue
		}
		_, e1 := hex.DecodeString(h)
		_, e2 := base32.StdEncoding.DecodeString(strings.ToUpper(h))
		if len(h) == 40 && e1 == nil || len(h) == 32 && e2 == nil {
			n := strings.TrimSpace(q.Get("dn"))
			if n == "" {
				n = "Torrent " + h[:8]
			}
			return Info{Name: n}, nil
		}
	}
	return Info{}, errors.New("This magnet link is not complete, or of a newer kind that can’t be used yet")
}

// File reads a .torrent file.
func File(b []byte) (Info, error) {
	bad := errors.New("This is not a torrent file")
	v, rest, ok := decode(b, 0)
	top, isMap := v.(map[string]any)
	if !ok || !isMap || len(bytes.TrimSpace(rest)) > 0 {
		return Info{}, bad
	}
	in, _ := top["info"].(map[string]any)
	name, _ := in["name"].(string)
	if name == "" {
		return Info{}, bad
	}
	o := Info{Name: name}
	if n, ok := in["length"].(int64); ok {
		o.Size, o.Files = n, []string{name}
		return o, nil
	}
	l, _ := in["files"].([]any)
	for _, f := range l {
		m, _ := f.(map[string]any)
		n, _ := m["length"].(int64)
		p, _ := m["path"].([]any)
		if len(p) == 0 || n < 0 {
			return Info{}, bad
		}
		last, _ := p[len(p)-1].(string)
		o.Size += n
		o.Files = append(o.Files, last)
	}
	if len(o.Files) == 0 {
		return Info{}, bad
	}
	return o, nil
}

// decode reads one bencoded value.
func decode(b []byte, deep int) (any, []byte, bool) {
	if len(b) == 0 || deep > 20 {
		return nil, nil, false
	}
	switch c := b[0]; {
	case c == 'i':
		i := bytes.IndexByte(b, 'e')
		if i < 0 {
			return nil, nil, false
		}
		n, err := strconv.ParseInt(string(b[1:i]), 10, 64)
		return n, b[i+1:], err == nil
	case c == 'l' || c == 'd':
		b = b[1:]
		var l []any
		for len(b) > 0 && b[0] != 'e' {
			v, r, ok := decode(b, deep+1)
			if !ok {
				return nil, nil, false
			}
			l, b = append(l, v), r
		}
		if len(b) == 0 {
			return nil, nil, false
		}
		if c == 'l' {
			return l, b[1:], true
		}
		m := map[string]any{}
		for i := 0; i+1 < len(l); i += 2 {
			k, ok := l[i].(string)
			if !ok {
				return nil, nil, false
			}
			m[k] = l[i+1]
		}
		return m, b[1:], len(l)%2 == 0
	case c >= '0' && c <= '9':
		i := bytes.IndexByte(b, ':')
		if i < 0 || i > 10 {
			return nil, nil, false
		}
		n, err := strconv.Atoi(string(b[:i]))
		if err != nil || n > len(b)-i-1 {
			return nil, nil, false
		}
		return string(b[i+1 : i+1+n]), b[i+1+n:], true
	}
	return nil, nil, false
}

const id = "files"

// Job is one download. Dir holds the pieces until all are there; starting again with the
// same one continues where it stopped.
type Job struct {
	Magnet string
	File   []byte
	Dir    string

	private bool     // for tests: no DHT
	peers   []string // for tests
}

var silenced sync.Once

func config() rain.Config {
	c := rain.DefaultConfig
	silenced.Do(func() { c.CustomLogHandler = quiet{} }) // it is the same for all
	return c
}

// Run downloads until everything is there and returns where it is.
func (j *Job) Run(ctx context.Context, tell func(State)) (string, error) {
	c := config()
	c.Database, c.DataDir = filepath.Join(j.Dir, "state.db"), j.Dir
	c.RPCEnabled, c.Host, c.MaxOpenFiles = false, "127.0.0.1", 0
	c.DHTEnabled, c.DHTPort = !j.private, freePort()
	c.WriteCacheSize, c.ReadCacheSize = 128<<20, 32<<20
	c.HealthCheckTimeout = 24 * time.Hour // it ends the program when exceeded, as after sleep
	s, err := rain.NewSession(c)
	if err != nil {
		return "", err
	}
	defer s.Close()
	t := s.GetTorrent(id) // from last time
	if t == nil {
		o := &rain.AddTorrentOptions{ID: id, StopAfterDownload: true}
		if j.Magnet != "" {
			t, err = s.AddURI(j.Magnet, o)
		} else {
			t, err = s.AddTorrent(bytes.NewReader(j.File), o)
		}
		if err != nil {
			return "", err
		}
	} else if err := t.Start(); err != nil {
		return "", err
	}
	for _, p := range j.peers {
		t.AddPeer(p)
	}
	stop, tick := t.NotifyStop(), time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		st := t.Stats()
		now := State{Name: st.Name, Got: st.Bytes.Completed, Size: st.Bytes.Total, Peers: st.Peers.Total, Speed: st.Speed.Download}
		switch st.Status {
		case rain.DownloadingMetadata:
			now.Note = "Looking for someone who has it"
		case rain.Verifying, rain.Allocating:
			now.Note = "Checking what is here already"
		}
		tell(now)
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-t.NotifyComplete():
			return j.found()
		case err := <-stop:
			if err == nil {
				if st := t.Stats(); st.Pieces.Total > 0 && st.Pieces.Missing == 0 {
					return j.found()
				}
				err = errors.New("The download stopped")
			}
			return "", err
		case <-tick.C:
		}
	}
}

func (j *Job) found() (string, error) {
	l, err := os.ReadDir(filepath.Join(j.Dir, id))
	if err != nil {
		return "", err
	}
	if len(l) != 1 {
		return filepath.Join(j.Dir, id), nil
	}
	return filepath.Join(j.Dir, id, l[0].Name()), nil
}

func freePort() uint16 {
	c, err := net.ListenPacket("udp", ":0")
	if err != nil {
		return rain.DefaultConfig.DHTPort
	}
	defer c.Close()
	return uint16(c.LocalAddr().(*net.UDPAddr).Port)
}
