package bookmarks

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// Link is a bookmark from another browser. Folder is the one it is directly in.
type Link struct {
	URL    string `json:"url"`
	Title  string `json:"title"`
	Folder string `json:"folder"`
	Later  bool   `json:"-"` // from a reading list
}

// Parse reads a file of bookmarks: what Chrome and its relatives keep, Safari's property
// list, or the HTML file that every browser can export.
func Parse(raw []byte) ([]Link, error) {
	raw, err := plain(raw)
	if err != nil {
		return nil, err
	}
	t := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")))
	switch {
	case bytes.HasPrefix(t, []byte("{")):
		return chromium(t)
	case bytes.Contains(t[:min(len(t), 400)], []byte("<plist")):
		return safari(t)
	case bytes.Contains(bytes.ToUpper(t[:min(len(t), 4000)]), []byte("<DL")), bytes.Contains(bytes.ToUpper(t[:min(len(t), 400)]), []byte("NETSCAPE-BOOKMARK")):
		return netscape(string(t)), nil
	}
	return nil, errors.New("This is not a bookmarks file")
}

func chromium(raw []byte) (out []Link, err error) {
	type node struct {
		Type     string `json:"type"`
		Name     string `json:"name"`
		URL      string `json:"url"`
		Children []node `json:"children"`
	}
	var f struct {
		Roots map[string]json.RawMessage `json:"roots"`
	}
	if json.Unmarshal(raw, &f) != nil || f.Roots == nil {
		return nil, errors.New("This is not a bookmarks file")
	}
	var walk func(n node, folder string)
	walk = func(n node, folder string) {
		if n.Type == "url" {
			out = append(out, Link{URL: n.URL, Title: n.Name, Folder: folder})
		}
		for _, c := range n.Children {
			if c.Type == "folder" {
				walk(c, c.Name)
			} else {
				walk(c, folder)
			}
		}
	}
	var names []string
	for k := range f.Roots {
		if k != "trash" && k != "bookmark_bar" {
			names = append(names, k)
		}
	}
	slices.Sort(names)
	for _, k := range append([]string{"bookmark_bar"}, names...) {
		var n node
		if json.Unmarshal(f.Roots[k], &n) != nil {
			continue
		}
		if k == "custom_root" { // Opera keeps speed dial and its own folders here
			var sub map[string]node
			json.Unmarshal(f.Roots[k], &sub)
			for name, s := range sub {
				if name != "trash" {
					walk(s, "")
				}
			}
		}
		walk(n, "")
	}
	return
}

// dict is as much of a property list as bookmarks need.
type dict struct {
	text map[string]string
	kids map[string][]dict
	sub  map[string]dict
}

func safari(raw []byte) (out []Link, err error) {
	d := xml.NewDecoder(bytes.NewReader(raw))
	d.Strict = false
	var readDict func() (dict, error)
	readDict = func() (dict, error) {
		r := dict{map[string]string{}, map[string][]dict{}, map[string]dict{}}
		key := ""
		for {
			t, err := d.Token()
			if err != nil {
				return r, err
			}
			switch t := t.(type) {
			case xml.EndElement:
				return r, nil
			case xml.StartElement:
				switch t.Name.Local {
				case "key", "string":
					var s string
					if err := d.DecodeElement(&s, &t); err != nil {
						return r, err
					}
					if t.Name.Local == "key" {
						key = s
					} else {
						r.text[key] = s
					}
				case "dict":
					v, err := readDict()
					if err != nil {
						return r, err
					}
					r.sub[key] = v
				case "array":
					for end := false; !end; {
						t, err := d.Token()
						if err != nil {
							return r, err
						}
						switch t := t.(type) {
						case xml.EndElement:
							end = true
						case xml.StartElement:
							if t.Name.Local != "dict" {
								d.Skip()
								continue
							}
							v, err := readDict()
							if err != nil {
								return r, err
							}
							r.kids[key] = append(r.kids[key], v)
						}
					}
				default:
					d.Skip()
				}
			}
		}
	}
	var root dict
	for {
		t, err := d.Token()
		if err != nil {
			return nil, errors.New("This is not a bookmarks file")
		}
		if s, ok := t.(xml.StartElement); ok && s.Name.Local == "dict" {
			if root, err = readDict(); err != nil {
				return nil, errors.New("This bookmarks file is damaged")
			}
			break
		}
	}
	var walk func(n dict, folder string, later bool)
	walk = func(n dict, folder string, later bool) {
		for _, c := range n.kids["Children"] {
			name := c.text["Title"]
			switch {
			case c.text["URLString"] != "":
				out = append(out, Link{c.text["URLString"], c.sub["URIDictionary"].text["title"], folder, later})
			case name == "com.apple.ReadingList":
				walk(c, "", true)
			case name == "BookmarksBar" || name == "BookmarksMenu":
				walk(c, "", later)
			default:
				walk(c, name, later)
			}
		}
	}
	walk(root, "", false)
	return
}

var (
	tags = regexp.MustCompile(`(?is)<h3([^>]*)>(.*?)</h3>|<a\s([^>]*)>(.*?)</a>|<dl[^>]*>|</dl>`)
	href = regexp.MustCompile(`(?i)\bhref\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)
	tag  = regexp.MustCompile(`<[^>]*>`)
	bars = regexp.MustCompile(`(?i)personal_toolbar_folder|unfiled_bookmarks_folder`)
	tops = []string{"bookmarks", "bookmarks bar", "bookmarks menu", "other bookmarks", "favorites", "favourites", "favorites bar", "mobile bookmarks", "bookmarks toolbar"}
)

func netscape(s string) (out []Link) {
	clean := func(s string) string { return strings.TrimSpace(html.UnescapeString(tag.ReplaceAllString(s, ""))) }
	next, later := "", false
	stack := []string{}
	for _, m := range tags.FindAllStringSubmatch(s, -1) {
		low := strings.ToLower(m[0])
		switch {
		case strings.HasPrefix(low, "<h3"):
			next = clean(m[2])
			later = strings.EqualFold(next, "Reading List")
			if bars.MatchString(m[1]) || len(stack) <= 1 && slices.Contains(tops, strings.ToLower(next)) || later {
				next = ""
			}
		case strings.HasPrefix(low, "<dl"):
			stack = append(stack, next)
			next = ""
		case strings.HasPrefix(low, "</dl"):
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			later = false
		default:
			if h := href.FindStringSubmatch(m[3]); h != nil {
				l := Link{URL: html.UnescapeString(strings.Trim(h[1], `"'`)), Title: clean(m[4]), Later: later}
				if len(stack) > 0 {
					l.Folder = stack[len(stack)-1]
				}
				out = append(out, l)
			}
		}
	}
	return
}

func folderName(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40])
	}
	return s
}

// have lists what is saved, by key. Call with mu held.
func (b *Book) have() map[string]bool {
	m := make(map[string]bool, len(b.d.Items))
	for _, it := range b.d.Items {
		m[Key(it.URL)] = true
	}
	return m
}

// Import adds links that are not saved yet, in their folders and order.
func (b *Book) Import(l []Link) (added int) {
	b.change(func() bool {
		have, now, place := b.have(), b.Now(), map[string]int{}
		for _, it := range b.d.Items {
			place[it.Folder] = max(place[it.Folder], it.Order)
		}
		for _, x := range l {
			k := Key(x.URL)
			if !web(x.URL) || have[k] {
				continue
			}
			have[k] = true
			site, at := privacy.Site(x.URL), now.Add(-time.Duration(added)*time.Millisecond)
			it := Item{URL: x.URL, Title: strings.TrimSpace(x.Title), Site: site, Kind: Forever, Created: at, Last: at, Folder: folderName(x.Folder)}
			if it.Title == "" {
				it.Title = site
			}
			if x.Later {
				it.Kind, it.Folder = Later, ""
			}
			if it.Folder != "" {
				place[it.Folder]++
				it.Order = place[it.Folder]
			}
			b.d.Items = append(b.d.Items, it)
			added++
		}
		return added > 0
	})
	return
}

// Export writes everything saved as the HTML file that every browser can import.
func (b *Book) Export() []byte {
	items, _ := b.List()
	var o bytes.Buffer
	o.WriteString("<!DOCTYPE NETSCAPE-Bookmark-file-1>\n<META HTTP-EQUIV=\"Content-Type\" CONTENT=\"text/html; charset=UTF-8\">\n<TITLE>Bookmarks</TITLE>\n<H1>Bookmarks</H1>\n<DL><p>\n")
	put := func(in string, ok func(Item) bool) {
		for _, it := range items {
			if ok(it) {
				fmt.Fprintf(&o, "%s<DT><A HREF=\"%s\" ADD_DATE=\"%d\">%s</A>\n", in, html.EscapeString(it.URL), it.Created.Unix(), html.EscapeString(it.Title))
			}
		}
	}
	group := func(name string, ok func(Item) bool) {
		if slices.ContainsFunc(items, ok) {
			fmt.Fprintf(&o, "    <DT><H3>%s</H3>\n    <DL><p>\n", html.EscapeString(name))
			put("        ", ok)
			o.WriteString("    </DL><p>\n")
		}
	}
	var folders []string
	for _, it := range items {
		if it.Kind != Later && it.Folder != "" && !slices.Contains(folders, it.Folder) {
			folders = append(folders, it.Folder)
		}
	}
	slices.Sort(folders)
	for _, f := range folders {
		group(f, func(it Item) bool { return it.Kind != Later && it.Folder == f })
	}
	put("    ", func(it Item) bool { return it.Kind != Later && it.Folder == "" })
	group("Reading List", func(it Item) bool { return it.Kind == Later })
	o.WriteString("</DL><p>\n")
	return o.Bytes()
}
