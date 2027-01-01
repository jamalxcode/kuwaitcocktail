//go:build darwin

package platform

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// launcher opens an app. It is a variable for testing the whole update.
var launcher = "/usr/bin/open"

func (cocoa) Install(image, version string) error {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return err
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Ext(app) != ".app" {
		return errors.New("this copy does not run from an app")
	}
	if strings.Contains(app, "/AppTranslocation/") || strings.HasPrefix(app, "/Volumes/") {
		return errors.New("move Kuwait Cocktail to Applications first, then open it from there")
	}
	old, err := swapApp(app, image, version)
	if err != nil {
		return err
	}
	// Once this process has ended: start the new app and remove the old one.
	c := exec.Command("/bin/sh", "-c", `i=0; while kill -0 "$1" 2>/dev/null && [ $i -lt 300 ]; do sleep 0.1; i=$((i+1)); done; "$4" "$2"; rm -rf "$3"`,
		"update", strconv.Itoa(os.Getpid()), app, old, launcher)
	c.Dir = "/"
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return c.Start()
}

// swapApp puts the app from the disk image in place of the current one, and returns
// the folder holding the old one. If anything fails the current app stays as it was.
func swapApp(app, image, version string) (old string, err error) {
	dir, err := os.MkdirTemp(filepath.Dir(app), ".Kuwait Cocktail update ") // same disk, so that renaming is instant
	if err != nil {
		return "", errors.New("this account may not change the folder the app is in")
	}
	defer func() {
		if err != nil {
			os.RemoveAll(dir)
		}
	}()
	mnt, err := os.MkdirTemp("", "kc-image")
	if err != nil {
		return "", err
	}
	defer os.Remove(mnt)
	if err = run("/usr/bin/hdiutil", "attach", "-quiet", "-readonly", "-nobrowse", "-noautoopen", "-mountpoint", mnt, image); err != nil {
		return "", err
	}
	next := filepath.Join(dir, "new.app")
	err = run("/usr/bin/ditto", filepath.Join(mnt, "Kuwait Cocktail.app"), next)
	run("/usr/bin/hdiutil", "detach", "-quiet", "-force", mnt)
	if err != nil {
		return "", err
	}
	if err = run("/usr/bin/codesign", "--verify", "--strict", "--deep", next); err != nil {
		return "", err
	}
	for key, want := range map[string]string{"CFBundleShortVersionString": version, "CFBundleIdentifier": plist(app, "CFBundleIdentifier")} {
		if got := plist(next, key); got == "" || got != want {
			return "", errors.New("the download holds something else than expected")
		}
	}
	prev := filepath.Join(dir, "old.app")
	if err = os.Rename(app, prev); err != nil {
		return "", err
	}
	if err = os.Rename(next, app); err != nil {
		return "", errors.Join(err, os.Rename(prev, app))
	}
	return dir, nil
}

func plist(app, key string) string {
	b, _ := exec.Command("/usr/bin/plutil", "-extract", key, "raw", "-o", "-", filepath.Join(app, "Contents/Info.plist")).Output()
	return strings.TrimSpace(string(b))
}

func run(name string, args ...string) error {
	if b, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		return errors.New(filepath.Base(name) + ": " + strings.TrimSpace(string(b)+" "+err.Error()))
	}
	return nil
}
