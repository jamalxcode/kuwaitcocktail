package browser

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jamalxcode/kuwaitcocktail/internal/bookmarks"
)

// A backup is for moving to another Mac. What this Mac keeps is locked to its Secure
// Enclave, so a backup is encrypted with a password instead. It holds bookmarks,
// settings, saved computers, notes and the start page, never the API key, sign-ins, tabs or chats.

type backupFile struct {
	App    string `json:"app"`
	V      int    `json:"v"`
	KDF    string `json:"kdf"`
	Rounds int    `json:"rounds"`
	Salt   []byte `json:"salt"`
	Nonce  []byte `json:"nonce"`
	Data   []byte `json:"data"`
}

type backupData struct {
	Made      time.Time            `json:"made"`
	Settings  json.RawMessage      `json:"settings"`
	Bookmarks string               `json:"bookmarks"`
	Computers []computer           `json:"computers"`
	Start     string               `json:"start,omitempty"`
	Notes     map[string]*memoSite `json:"notes,omitempty"`
}

const (
	backupApp    = "Kuwait Cocktail backup"
	backupRounds = 1_000_000
	minPassword  = 10
)

func sealer(password string, salt []byte, rounds int) (cipher.AEAD, error) {
	k, err := pbkdf2.Key(sha256.New, password, salt, rounds, 32)
	if err != nil {
		return nil, err
	}
	b, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

func (a *App) backup(password string) ([]byte, error) {
	if len([]rune(password)) < minPassword {
		return nil, fmt.Errorf("Use a password of at least %d characters", minPassword)
	}
	s := a.Store.Get()
	s.LastCheck, s.Latest = 0, ""
	d := backupData{Made: time.Now(), Bookmarks: a.Book.Save(), Start: a.habits.Save()}
	d.Settings, _ = json.Marshal(s)
	a.mu.Lock()
	d.Computers, d.Notes = append(d.Computers, a.computers...), a.memos
	plain, err := json.Marshal(d)
	a.mu.Unlock()
	if err != nil {
		return nil, err
	}
	f := backupFile{App: backupApp, V: 1, KDF: "pbkdf2-sha256", Rounds: backupRounds, Salt: make([]byte, 16), Nonce: make([]byte, 12)}
	rand.Read(f.Salt)
	rand.Read(f.Nonce)
	g, err := sealer(password, f.Salt, f.Rounds)
	if err != nil {
		return nil, err
	}
	f.Data = g.Seal(nil, f.Nonce, plain, []byte(backupApp))
	return json.Marshal(f)
}

// restore adds the bookmarks and computers of a backup to those here, and replaces the
// settings.
func (a *App) restore(password string, file []byte) (added int, err error) {
	var f backupFile
	if json.Unmarshal(file, &f) != nil || f.App != backupApp {
		return 0, errors.New("This is not a Kuwait Cocktail backup")
	}
	if f.V != 1 || f.KDF != "pbkdf2-sha256" || f.Rounds < 1 || f.Rounds > 20_000_000 || len(f.Nonce) != 12 {
		return 0, errors.New("This backup was made by a newer version. Update the browser first")
	}
	g, err := sealer(password, f.Salt, f.Rounds)
	if err != nil {
		return 0, err
	}
	plain, err := g.Open(nil, f.Nonce, f.Data, []byte(backupApp))
	if err != nil {
		return 0, errors.New("The password is wrong, or the file is damaged")
	}
	var d backupData
	if err := json.Unmarshal(plain, &d); err != nil {
		return 0, err
	}
	// Everything that can go wrong comes first, so that a failure changes nothing.
	if _, err := bookmarks.Load(d.Bookmarks); err != nil {
		return 0, errors.New("The bookmarks in this backup can’t be read. Nothing was changed")
	}
	was := a.Store.Get()
	s, err := a.Store.Get().Restored(d.Settings)
	if err != nil {
		return 0, errors.New("The settings in this backup can’t be read. Nothing was changed")
	}
	s.LastCheck, s.Latest, s.Toured = was.LastCheck, was.Latest, true
	if err := a.Store.Replace(s); err != nil {
		return 0, fmt.Errorf("Nothing was restored, because the settings could not be saved: %w", err)
	}
	a.settingsChanged(was)
	if added, err = a.Book.Merge(d.Bookmarks); err != nil {
		return 0, err
	}
	a.habits.Merge(d.Start)
	a.saveStart()
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, c := range d.Computers {
		have := false
		for _, o := range a.computers {
			have = have || o.Addr == c.Addr
		}
		if _, _, bad := sshArgs(c.Addr); !have && bad == nil {
			a.computers = append(a.computers, c)
		}
	}
	a.saveComputers()
	a.mergeMemos(d.Notes)
	return added, err
}

// backupCommand handles backups, which take a second to encrypt. It must not hold mu.
func (a *App) backupCommand(cmd, password string, value json.RawMessage) bool {
	switch cmd {
	case "backup":
		go func() {
			b, err := a.backup(password)
			if err != nil {
				a.toUI("notice", tip("bad", err.Error()))
				return
			}
			a.Host.Save("Kuwait Cocktail "+time.Now().Format("2006-01-02")+".kcbackup", b)
		}()
	case "restore":
		go func() {
			defer a.working(int(a.inUse.Load()), "restore", "", 0, "Opening the backup…")(true)
			n, err := a.restore(password, []byte(text(value)))
			if err != nil {
				a.toUI("notice", tip("bad", err.Error()))
				return
			}
			a.sendBook()
			a.sendStart()
			a.mu.Lock()
			a.show()
			a.mu.Unlock()
			a.toUI("notice", tip("good", fmt.Sprintf("Restored your settings, start page and %d new bookmarks", n)))
		}()
	case "importList":
		home, _ := os.UserHomeDir()
		a.toUI("browsers", append([]bookmarks.Browser{}, bookmarks.Browsers(home)...))
	case "import": // from a browser, or the file in value
		go func() {
			var l []bookmarks.Link
			var err error
			from := "the file"
			if password != "" {
				home, _ := os.UserHomeDir()
				for _, b := range bookmarks.Browsers(home) {
					if b.ID == password {
						from = b.Name
						l, err = b.Read()
					}
				}
			} else {
				_, data, _ := strings.Cut(text(value), ",")
				var raw []byte
				if raw, err = base64.StdEncoding.DecodeString(data); err == nil {
					l, err = bookmarks.Parse(raw)
				}
			}
			if err != nil {
				a.toUI("imported", err.Error())
				return
			}
			n := a.Book.Import(l)
			a.toUI("imported", fmt.Sprintf("Added %d of the %d bookmarks in %s. The rest were here already or are not websites.", n, len(l), from))
		}()
	case "export":
		a.Host.Save("Kuwait Cocktail bookmarks.html", a.Book.Export())
	default:
		return false
	}
	return true
}
