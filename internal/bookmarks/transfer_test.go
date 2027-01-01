package bookmarks

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const chromeFile = `{"checksum":"x","roots":{"bookmark_bar":{"type":"folder","name":"Bookmarks bar","children":[
 {"type":"url","name":"KUNA","url":"https://www.kuna.net.kw/"},{"type":"folder","name":"Recipes","children":[{"type":"url","name":"Machboos","url":"https://food.example/m"},{"type":"folder","name":"Sweets","children":[{"type":"url","name":"Luqaimat","url":"https://food.example/l"}]}]}]},
 "other":{"type":"folder","name":"Other","children":[{"type":"url","name":"Settings","url":"chrome://settings"}]},"sync_transaction_version":"1"},"version":1}`

const safariFile = `<?xml version="1.0" encoding="UTF-8"?><!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd"><plist version="1.0"><dict>
<key>Children</key><array><dict><key>Title</key><string>History</string><key>WebBookmarkType</key><string>WebBookmarkTypeProxy</string></dict>
<dict><key>Children</key><array><dict><key>URIDictionary</key><dict><key>title</key><string>A &amp; B</string></dict><key>URLString</key><string>https://a.example/</string><key>Sync</key><dict><key>Data</key><data>AAAA</data></dict></dict>
<dict><key>Children</key><array><dict><key>URIDictionary</key><dict><key>title</key><string>قهوة</string></dict><key>URLString</key><string>https://coffee.example/</string></dict></array><key>Title</key><string>Coffee</string></dict></array><key>Title</key><string>BookmarksBar</string></dict>
<dict><key>Children</key><array><dict><key>URIDictionary</key><dict><key>title</key><string>Read me</string></dict><key>URLString</key><string>https://later.example/x</string></dict></array><key>Title</key><string>com.apple.ReadingList</string></dict></array>
<key>WebBookmarkFileVersion</key><integer>1</integer></dict></plist>`

func list(b *Book) string {
	var s []string
	l, _ := b.List()
	for _, it := range l {
		s = append(s, string(it.Kind)+" "+it.Folder+"/"+it.Title)
	}
	return strings.Join(s, "; ")
}

func TestImportFromBrowsers(t *testing.T) {
	home := t.TempDir()
	put := func(path, data string) string {
		p := filepath.Join(home, path)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	put("Library/Application Support/Google/Chrome/Default/Bookmarks", chromeFile)
	put("Library/Application Support/Google/Chrome/Profile 1/Bookmarks", strings.ReplaceAll(chromeFile, "food.example", "work.example"))
	put("Library/Application Support/com.operasoftware.Opera/Bookmarks", chromeFile)
	safari := put("Library/Safari/Bookmarks.plist", safariFile)
	if out, err := exec.Command("/usr/bin/plutil", "-convert", "binary1", safari).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	fox := put("Library/Application Support/Firefox/Profiles/ab c?.default/places.sqlite", "")
	sql := `CREATE TABLE moz_places(id INTEGER, url TEXT); CREATE TABLE moz_bookmarks(id INTEGER, type INTEGER, fk INTEGER, parent INTEGER, position INTEGER, title TEXT, guid TEXT);
		INSERT INTO moz_places VALUES(1,'https://fox.example/'),(2,'https://den.example/'),(3,'place:sort=8');
		INSERT INTO moz_bookmarks VALUES(1,2,NULL,0,0,'toolbar','toolbar_____'),(2,2,NULL,1,0,'Dens','abcdefghijkl'),(3,1,1,1,0,'Fox','aaaaaaaaaaaa'),(4,1,2,2,0,'Den','bbbbbbbbbbbb'),(5,1,3,1,1,'Recent','cccccccccccc');`
	if out, err := exec.Command("/usr/bin/sqlite3", fox, sql).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	want := map[string]string{
		"safari":  "forever /A & B; later /Read me; forever Coffee/قهوة",
		"chrome":  "forever /KUNA; forever Recipes/Machboos; forever Sweets/Luqaimat; forever Recipes/Machboos; forever Sweets/Luqaimat",
		"opera":   "forever /KUNA; forever Recipes/Machboos; forever Sweets/Luqaimat",
		"firefox": "forever /Fox; forever Dens/Den",
	}
	sorted := func(s string) string {
		l := strings.Split(s, "; ")
		for i := range l {
			for j := i + 1; j < len(l); j++ {
				if l[j] < l[i] {
					l[i], l[j] = l[j], l[i]
				}
			}
		}
		return strings.Join(l, "; ")
	}
	found := Browsers(home)
	if len(found) != 4 {
		t.Fatal(found)
	}
	for _, b := range found {
		l, err := b.Read()
		if err != nil {
			t.Fatal(b.Name, err)
		}
		book, _ := setup(t)
		book.Import(l)
		if got := list(book); sorted(got) != sorted(want[b.ID]) {
			t.Error(b.Name, "\n got", got, "\nwant", want[b.ID])
		}
		if n := book.Import(l); n != 0 {
			t.Error("imported twice", n)
		}
	}
	os.Chmod(safari, 0)
	if _, err := found[0].Read(); err == nil || !strings.Contains(err.Error(), "Export") {
		t.Error("a protected file must say what to do", err)
	}
}

func TestExportCanBeImported(t *testing.T) {
	b, _ := setup(t)
	b.Import([]Link{{URL: "https://a.example/?x=1&y=2", Title: `<b>"A"</b>`}, {URL: "https://b.example/", Title: "B", Folder: "News & talk"}, {URL: "https://c.example/", Title: "C", Folder: "News & talk"}, {URL: "https://d.example/", Title: "D", Later: true}})
	file := b.Export()
	if strings.Contains(string(file), "<b>") {
		t.Fatal("titles must be escaped")
	}
	l, err := Parse(file)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := setup(t)
	if n := c.Import(l); n != 4 || list(c) != list(b) {
		t.Error(n, "\n", list(c), "\n", list(b))
	}
	// As Chrome and Firefox write it.
	l, _ = Parse([]byte(`<!DOCTYPE NETSCAPE-Bookmark-file-1><H1>Bookmarks</H1><DL><p><DT><H3 ADD_DATE="1" PERSONAL_TOOLBAR_FOLDER="true">Lesezeichen</H3><DL><p><DT><A HREF="https://x.example/" ICON="data:image/png;base64,AA=">X</A><DT><H3>Sub</H3><DL><p><DT><A HREF="https://y.example/">Y</A></DL><p><DT><A HREF="javascript:alert(1)">Z</A></DL><p></DL>`))
	d, _ := setup(t)
	if n := d.Import(l); n != 2 || list(d) != "forever Sub/Y; forever /X" {
		t.Error(n, list(d))
	}
	for _, s := range []string{"", "hello", `{"a":1}`, "<html><p>hi</html>"} {
		if _, err := Parse([]byte(s)); err == nil {
			t.Error("accepted", s)
		}
	}
}

func TestFoldersAndOrder(t *testing.T) {
	b, _ := setup(t)
	for _, n := range []string{"a", "b", "c"} {
		b.Keep("https://"+n+".example/", n, Forever)
	}
	u := func(n string) string { return "https://" + n + ".example/" }
	b.Arrange([]string{u("c"), u("a"), u("b")}, "")
	if got := list(b); got != "forever /c; forever /a; forever /b" {
		t.Error(got)
	}
	b.Arrange([]string{u("b")}, "  My   stuff ")
	if b.Folder(u("b")) != "My stuff" {
		t.Error(b.Folder(u("b")))
	}
	b.RenameFolder("My stuff", "Work")
	b.Rename(u("b"), "Bee")
	if got := list(b); !strings.Contains(got, "Work/Bee") {
		t.Error(got)
	}
	b.RenameFolder("Work", "")
	if b.Folder(u("b")) != "" {
		t.Error("dissolved")
	}
}
