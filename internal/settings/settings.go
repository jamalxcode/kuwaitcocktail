// Package settings holds user preferences. Only preferences
// are written here; the API key and bookmarks are encrypted separately (platform.Secrets).
package settings

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// Slots are the kinds of task the router can choose between. The user decides
// which model serves each.
var Slots = []Slot{
	{"quick", "Quick", "Short answers, summaries, translation, simple questions", "anthropic/claude-haiku-5.5"},
	{"browse", "Browsing", "Operating websites: clicking, forms, multi-step tasks across tabs", "anthropic/claude-sonnet-5.6"},
	{"research", "Research & writing", "Comparing many sources, long documents, careful writing", "openai/gpt-6.2-sol"},
	{"reason", "Deep thinking", "Hard reasoning, maths, code, or when another model got stuck", "anthropic/claude-opus-5.5"},
	{"vision", "Vision", "Tasks that depend on how something looks: images, charts, maps, canvas apps", "google/gemini-3.8-flash"},
}

type Slot struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	About   string `json:"about"`
	Default string `json:"default"`
}

const (
	ApproveAll       = "all"       // ask before every action
	ApproveSensitive = "sensitive" // ask before consequential actions
	ApproveNone      = "none"      // full control
)

// Sides are where the bookmark and tools bars can be.
var Sides = []string{"top", "left", "right", "bottom", "off"}

type Favorite struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// AI is one in the bar at the top of the assistant panel: pinned, or used lately.
type AI struct {
	ID   string `json:"id"` // "auto" or a model ID
	Name string `json:"name"`
	Kind string `json:"kind"` // "" for a chat model
	Pin  bool   `json:"pin"`
}

const recentAIs = 8

type Settings struct {
	AIs           []AI              `json:"ais"`   // pinned first, then the most recent
	Model         string            `json:"model"` // "auto" or a model ID
	Router        string            `json:"router"`
	Slots         map[string]string `json:"slots"`
	Approval      string            `json:"approval"`
	AskShare      bool              `json:"askShare"`     // ask before a site's content goes to the AI
	AskPublic     bool              `json:"askPublic"`    // also ask before signed-out pages the AI looks up are sent
	HidePersonal  bool              `json:"hidePersonal"` // replace emails, phone and ID numbers before sending
	ZDR           bool              `json:"zdr"`          // only zero-data-retention endpoints
	DenyTraining  bool              `json:"denyTraining"`
	Search        string            `json:"search"`
	BlockTrackers bool              `json:"blockTrackers"`
	BlockAds      bool              `json:"blockAds"`
	LoadsTab      bool              `json:"loadsTab"`    // downloads open a tab of their own
	LoadsAtOnce   int               `json:"loadsAtOnce"` // the others wait
	HideBanners   bool              `json:"hideBanners"` // cookie banners
	Disguise      bool              `json:"disguise"`    // blur what identifies this computer
	FraudWarnings bool              `json:"fraudWarnings"`
	CookieMinutes int               `json:"cookieMinutes"` // grace after leaving a site
	SidebarWidth  int               `json:"sidebarWidth"`
	TaskLimit     float64           `json:"taskLimit"`   // ask after this many dollars per task; 0 never asks
	MonthLimit    float64           `json:"monthLimit"`  // ask once this much was spent in a month; 0 never asks
	SaveChats     bool              `json:"saveChats"`   // keep chats, encrypted
	LocalAI       bool              `json:"localAI"`     // offer AIs that run on this Mac
	LocalURL      string            `json:"localURL"`    // where they answer
	Voice         string            `json:"voice"`       // transcription model for dictation; "" chooses one
	SiteLang      string            `json:"siteLang"`    // websites come in it; "" is the Mac's first, "none" leaves it to them
	Language      string            `json:"language"`    // to translate into
	Toured        bool              `json:"toured"`      // has seen the tour
	BookmarkBar   string            `json:"bookmarkBar"` // a side in Sides
	ToolsBar      string            `json:"toolsBar"`
	TabBar        string            `json:"tabBar"`      // top or bottom
	TabLayout     string            `json:"tabLayout"`   // one, grid, cols, rows or main
	Lists         map[string]bool   `json:"lists"`       // blocklists in use, by guard.Source
	ListUpdates   bool              `json:"listUpdates"` // refresh them daily
	Mistypes      bool              `json:"mistypes"`    // stop at mistyped and fake addresses
	ShortLinks    bool              `json:"shortLinks"`  // show where short links go first
	HomeShield    bool              `json:"homeShield"`  // keep websites from devices at home
	AutoUpdate    bool              `json:"autoUpdate"`  // look for a new version once a day
	LastCheck     int64             `json:"lastCheck"`   // Unix time
	Latest        string            `json:"latest"`      // newest version seen
	ReopenTabs    bool              `json:"reopenTabs"`
	SleepMinutes  int               `json:"sleepMinutes"`  // close pages nobody looks at; 0 never
	FreeCopy      bool              `json:"freeCopy"`      // copying and right-click work everywhere
	Preload       bool              `json:"preload"`       // fetch a page when its link is pointed at
	SkipSponsors  bool              `json:"skipSponsors"`  // in YouTube videos
	AutoBookmarks bool              `json:"autoBookmarks"` // save a website on its second visit
	LearnUse      bool              `json:"learnUse"`      // put what is used most first on the start page
	News          bool              `json:"news"`          // headlines on the start page
	NewsOff       map[string]bool   `json:"newsOff"`       // topics not wanted
	City          string            `json:"city"`          // for prayer times; empty goes by the time zone
	StartOff      map[string]bool   `json:"startOff"`      // parts of the start page not wanted
	StartStill    map[string]bool   `json:"startStill"`    // what the start page must not do by itself: sites, news, kinds, colour, explore, pics
	Name          string            `json:"name"`          // for the greeting, only if the user writes one
	Weather       bool              `json:"weather"`       // ask Open-Meteo about the city
	Market        bool              `json:"market"`        // ask Yahoo Finance for prices
	Calendar      bool              `json:"calendar"`      // show today's appointments
	KeepRecent    bool              `json:"keepRecent"`    // pages to go on with, also after quitting
	BarLabels     bool              `json:"barLabels"`     // names under the tools
	Tools         map[string]int    `json:"tools"`         // times a tool outside the bar was used; -1 takes one out
	Simple        bool              `json:"simple"`        // few tools at first; others appear once used
	StayIn        string            `json:"stayIn"`        // "" stays signed in everywhere the user signs in, ask, or off
	SiteIcons     string            `json:"siteIcons"`     // off, seen (made from open pages) or ask (the site)
	Tips          bool              `json:"tips"`          // explain a feature when it first helps
	Seen          map[string]bool   `json:"seen"`          // tips already shown
	Bubble        bool              `json:"bubble"`        // offer help with selected text
	Previews      bool              `json:"previews"`      // show a tab when it is pointed at
	Sounds        bool              `json:"sounds"`        // small ones when something is done
	NoTranslate   map[string]bool   `json:"noTranslate"`   // languages never to offer translation from
	Favorites     []Favorite        `json:"favorites"`     // moved to the encrypted bookmarks; read once
}

func Defaults() Settings {
	s := Settings{
		SleepMinutes: 30, SiteIcons: "seen", BarLabels: true, Tips: true, Bubble: true, Previews: true,
		Model: "auto", Router: "anthropic/claude-haiku-5.5", Slots: map[string]string{},
		Approval: ApproveSensitive, AskShare: true, HidePersonal: true, ZDR: true, DenyTraining: true,
		Search: "duckduckgo", BlockTrackers: true, BlockAds: true, HideBanners: true, LoadsTab: true, LoadsAtOnce: 3, Disguise: true, CookieMinutes: 5, SidebarWidth: 400, AutoBookmarks: true, TaskLimit: 1, AutoUpdate: true, LearnUse: true, News: true, NewsOff: map[string]bool{}, StartOff: map[string]bool{}, StartStill: map[string]bool{},
		Lists: map[string]bool{"threats": true, "shops": true, "ads": true}, ListUpdates: true, Mistypes: true, ShortLinks: true, HomeShield: true,
		BookmarkBar: "top", ToolsBar: "left", TabBar: "bottom", TabLayout: "one",
		Favorites: []Favorite{}, AIs: []AI{}, Language: "English", LocalURL: "http://127.0.0.1:11434",
	}
	for _, sl := range Slots {
		s.Slots[sl.ID] = sl.Default
	}
	return s
}

// Store is a concurrency-safe settings file.
type Store struct {
	mu   sync.Mutex
	path string
	s    Settings
}

func Open(dir string) (*Store, error) {
	st := &Store{path: filepath.Join(dir, "settings.json"), s: Defaults()}
	b, err := os.ReadFile(st.path)
	if os.IsNotExist(err) {
		st.s.Simple = true // only for someone new: nobody else loses a button
		return st, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &st.s)
	}
	if err != nil { // keep the damaged file for inspection, start from defaults
		os.Rename(st.path, st.path+".bad")
		st.s = Defaults()
	}
	st.s.fix()
	return st, err
}

func (s *Settings) fix() {
	d := Defaults()
	if s.Slots == nil {
		s.Slots = map[string]string{}
	}
	for k, v := range d.Slots {
		if s.Slots[k] == "" {
			s.Slots[k] = v
		}
	}
	if s.Lists == nil {
		s.Lists = d.Lists
	}
	if s.Model == "" {
		s.Model = "auto"
	}
	if s.Router == "" {
		s.Router = d.Router
	}
	if s.Approval != ApproveAll && s.Approval != ApproveNone {
		s.Approval = ApproveSensitive
	}
	if s.CookieMinutes < 1 || s.CookieMinutes > 60 {
		s.CookieMinutes = d.CookieMinutes
	}
	if s.TaskLimit < 0 {
		s.TaskLimit = d.TaskLimit
	}
	if s.MonthLimit < 0 {
		s.MonthLimit = 0
	}
	if s.StayIn != "ask" && s.StayIn != "off" {
		s.StayIn = ""
	}
	if s.SiteIcons != "off" && s.SiteIcons != "ask" {
		s.SiteIcons = d.SiteIcons
	}
	if s.Language == "" {
		s.Language = d.Language
	}
	if s.LocalURL == "" {
		s.LocalURL = d.LocalURL
	}
	if !slices.Contains(Sides, s.BookmarkBar) {
		s.BookmarkBar = d.BookmarkBar
	}
	if !slices.Contains(Sides, s.ToolsBar) {
		s.ToolsBar = d.ToolsBar
	}
	if s.TabBar != "top" && s.TabBar != "bottom" {
		s.TabBar = d.TabBar
	}
	if !slices.Contains([]string{"one", "grid", "cols", "rows", "main"}, s.TabLayout) {
		s.TabLayout = d.TabLayout
	}
	s.SidebarWidth = min(max(s.SidebarWidth, 320), 720)
	if s.Favorites == nil {
		s.Favorites = []Favorite{}
	}
	pins, recent, seen := []AI{}, []AI{}, map[string]bool{}
	for _, a := range s.AIs {
		if k := a.Kind + " " + a.ID; a.ID == "" || seen[k] {
			continue
		} else {
			seen[k] = true
		}
		if a.Pin {
			pins = append(pins, a)
		} else if len(recent) < recentAIs {
			recent = append(recent, a)
		}
	}
	s.AIs = append(pins, recent...)
}

// Dir is where the browser keeps its files.
func (st *Store) Dir() string { return filepath.Dir(st.path) }

// Get returns a copy that is safe to keep.
func (st *Store) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	s := st.s
	s.Lists = maps.Clone(st.s.Lists)
	s.NewsOff, s.StartOff = maps.Clone(st.s.NewsOff), maps.Clone(st.s.StartOff)
	s.StartStill = maps.Clone(st.s.StartStill)
	s.Tools, s.Seen, s.NoTranslate = maps.Clone(st.s.Tools), maps.Clone(st.s.Seen), maps.Clone(st.s.NoTranslate)
	s.Slots = map[string]string{}
	for k, v := range st.s.Slots {
		s.Slots[k] = v
	}
	s.Favorites = append([]Favorite{}, st.s.Favorites...)
	s.AIs = append([]AI{}, st.s.AIs...)
	return s
}

func (st *Store) Update(f func(*Settings)) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	f(&st.s)
	st.s.fix()
	return st.write(st.s)
}

// Restored is these settings with those of a backup in their place. What the backup does
// not know stays; a list it knows is taken whole, without entries left from before.
func (s Settings) Restored(raw []byte) (Settings, error) {
	var has map[string]json.RawMessage
	if err := json.Unmarshal(raw, &has); err != nil {
		return s, err
	}
	for name, at := range map[string]*map[string]bool{"lists": &s.Lists, "newsOff": &s.NewsOff, "startOff": &s.StartOff, "startStill": &s.StartStill, "seen": &s.Seen, "noTranslate": &s.NoTranslate} {
		if has[name] != nil {
			*at = map[string]bool{}
		}
	}
	if has["tools"] != nil {
		s.Tools = map[string]int{}
	}
	if has["slots"] != nil {
		s.Slots = map[string]string{}
	}
	if has["ais"] != nil {
		s.AIs = nil
	}
	err := json.Unmarshal(raw, &s)
	return s, err
}

// Replace takes other settings, or changes nothing if they can't be saved.
func (st *Store) Replace(s Settings) error {
	s.fix()
	st.mu.Lock()
	defer st.mu.Unlock()
	if err := st.write(s); err != nil {
		return err
	}
	st.s = s
	return nil
}

func (st *Store) write(s Settings) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(st.path), 0o700); err != nil {
		return err
	}
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, st.path)
}
