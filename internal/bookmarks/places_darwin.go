package bookmarks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Where the browsers on a Mac keep bookmarks. Nothing else of theirs is read.
var browsers = []struct{ id, name, glob string }{
	{"safari", "Safari", "Library/Safari/Bookmarks.plist"},
	{"chrome", "Chrome", "Library/Application Support/Google/Chrome/*/Bookmarks"},
	{"opera", "Opera", "Library/Application Support/com.operasoftware.Opera/Bookmarks"},
	{"opera", "Opera", "Library/Application Support/com.operasoftware.Opera/*/Bookmarks"},
	{"operagx", "Opera GX", "Library/Application Support/com.operasoftware.OperaGX/Bookmarks"},
	{"operagx", "Opera GX", "Library/Application Support/com.operasoftware.OperaGX/*/Bookmarks"},
	{"firefox", "Firefox", "Library/Application Support/Firefox/Profiles/*/places.sqlite"},
	{"edge", "Edge", "Library/Application Support/Microsoft Edge/*/Bookmarks"},
	{"brave", "Brave", "Library/Application Support/BraveSoftware/Brave-Browser/*/Bookmarks"},
	{"vivaldi", "Vivaldi", "Library/Application Support/Vivaldi/*/Bookmarks"},
	{"arc", "Arc", "Library/Application Support/Arc/User Data/*/Bookmarks"},
	{"chromium", "Chromium", "Library/Application Support/Chromium/*/Bookmarks"},
}

type Browser struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	files []string
}

// Browsers lists those that have bookmarks in this home folder, without opening them.
func Browsers(home string) (out []Browser) {
	for _, b := range browsers {
		l, _ := filepath.Glob(filepath.Join(home, b.glob))
		if b.id == "safari" { // macOS hides the folder's contents until the user allows it
			if _, err := os.Stat(filepath.Join(home, "Library/Safari")); err == nil {
				l = []string{filepath.Join(home, b.glob)}
			}
		}
		if len(l) == 0 {
			continue
		}
		if n := len(out); n > 0 && out[n-1].ID == b.id {
			out[n-1].files = append(out[n-1].files, l...)
		} else {
			out = append(out, Browser{b.id, b.name, l})
		}
	}
	return
}

// Read returns the bookmarks of every profile.
func (b Browser) Read() (out []Link, err error) {
	for _, f := range b.files {
		var l []Link
		var e error
		if b.ID == "firefox" {
			l, e = firefox(f)
		} else {
			var raw []byte
			if raw, e = os.ReadFile(f); e == nil {
				l, e = Parse(raw)
			}
		}
		if errors.Is(e, fs.ErrPermission) {
			e = fmt.Errorf("macOS does not let other apps read %s’s bookmarks. In %s choose File, Export, then import that file here", b.Name, b.Name)
		} else if errors.Is(e, fs.ErrNotExist) {
			e = nil
		}
		if e != nil && err == nil {
			err = e
		}
		out = append(out, l...)
	}
	if len(out) > 0 {
		err = nil
	}
	return
}

// firefox reads its database with the sqlite3 program that comes with macOS. It is opened
// read-only and as it is on disk, so that a running Firefox is not disturbed.
func firefox(path string) ([]Link, error) {
	u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&immutable=1"}
	cmd := exec.Command("/usr/bin/sqlite3", "-readonly", "-json", u.String(),
		`SELECT b.title AS title, p.url AS url, CASE WHEN f.guid LIKE '%\_\_\_\_\_' ESCAPE '\' THEN '' ELSE f.title END AS folder
		FROM moz_bookmarks b JOIN moz_places p ON b.fk = p.id JOIN moz_bookmarks f ON b.parent = f.id
		WHERE b.type = 1 AND b.title IS NOT NULL AND p.url LIKE 'http%' ORDER BY f.position, b.position`)
	out, err := cmd.Output()
	if err != nil {
		return nil, errors.New("Firefox’s bookmarks could not be read")
	}
	var l []Link
	if len(bytes.TrimSpace(out)) > 0 {
		err = json.Unmarshal(out, &l)
	}
	return l, err
}

// plain turns a binary property list, such as Safari's, into XML.
func plain(raw []byte) ([]byte, error) {
	if !bytes.HasPrefix(raw, []byte("bplist")) {
		return raw, nil
	}
	cmd := exec.Command("/usr/bin/plutil", "-convert", "xml1", "-o", "-", "-")
	cmd.Stdin = bytes.NewReader(raw)
	out, err := cmd.Output()
	if err != nil {
		return nil, errors.New("This bookmarks file could not be read: " + strings.TrimSpace(string(out)))
	}
	return out, nil
}
