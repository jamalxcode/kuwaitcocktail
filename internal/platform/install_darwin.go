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

// running is the app this process belongs to, if it can be replaced.
func running() (string, error) {
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return "", err
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Ext(app) != ".app" {
		return "", errors.New("this copy does not run from an app")
	}
	if strings.Contains(app, "/AppTranslocation/") || strings.HasPrefix(app, "/Volumes/") {
		return "", errors.New("move Kuwait Cocktail to Applications first, then open it from there")
	}
	return app, nil
}

func (cocoa) Install(image, version, keep string) error {
	app, err := running()
	if err != nil {
		return err
	}
	old, err := swapApp(app, image, version)
	if err != nil {
		return err
	}
	return restart(app, old, keep)
}

// restart waits until this process has ended, starts the new app, and puts the old one
// away. Its folder has no .app ending there, so that the system does not take it for an
// app the user installed.
func restart(app, old, keep string) error {
	c := exec.Command("/bin/sh", "-c", `i=0; while kill -0 "$1" 2>/dev/null && [ $i -lt 300 ]; do sleep 0.1; i=$((i+1)); done; "$4" "$2"; rm -rf "$5"; mv "$3/old.app" "$5"; rm -rf "$3"`,
		"update", strconv.Itoa(os.Getpid()), app, old, launcher, keep)
	c.Dir = "/"
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return c.Start()
}

func (cocoa) Kept(keep string) string { return plist(keep, "CFBundleShortVersionString") }

func (cocoa) Revert(keep string) error {
	app, err := running()
	if err != nil {
		return err
	}
	old, err := swapBack(app, keep)
	if err != nil {
		return err
	}
	return restart(app, old, keep)
}

// swapBack puts the kept app in place of the current one, like swapApp.
func swapBack(app, keep string) (old string, err error) {
	dir, err := os.MkdirTemp(filepath.Dir(app), ".Kuwait Cocktail update ")
	if err != nil {
		return "", errors.New("this account may not change the folder the app is in")
	}
	defer func() {
		if err != nil {
			os.RemoveAll(dir)
		}
	}()
	next := filepath.Join(dir, "new.app")
	if err = run("/usr/bin/ditto", keep, next); err != nil {
		return "", errors.New("the earlier version is no longer there")
	}
	if err = trade(app, dir, plist(keep, "CFBundleShortVersionString")); err != nil {
		return "", err
	}
	return dir, nil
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
	if err = trade(app, dir, version); err != nil {
		return "", err
	}
	return dir, nil
}

// trade checks new.app in dir and swaps it with the app, which becomes old.app there.
func trade(app, dir, version string) error {
	next, prev := filepath.Join(dir, "new.app"), filepath.Join(dir, "old.app")
	if err := run("/usr/bin/codesign", "--verify", "--strict", "--deep", next); err != nil {
		return err
	}
	for key, want := range map[string]string{"CFBundleShortVersionString": version, "CFBundleIdentifier": plist(app, "CFBundleIdentifier")} {
		if got := plist(next, key); got == "" || got != want {
			return errors.New("it holds something else than expected")
		}
	}
	if err := os.Rename(app, prev); err != nil {
		return err
	}
	if err := os.Rename(next, app); err != nil {
		return errors.Join(err, os.Rename(prev, app))
	}
	return nil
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
