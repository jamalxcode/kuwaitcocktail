package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fakeApp(t *testing.T, app, version string) {
	t.Helper()
	os.MkdirAll(app+"/Contents/MacOS", 0o755)
	os.WriteFile(app+"/Contents/Info.plist", []byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>test.kc</string><key>CFBundleExecutable</key><string>x</string><key>CFBundleShortVersionString</key><string>`+version+`</string></dict></plist>`), 0o644)
	os.WriteFile(app+"/Contents/MacOS/x", []byte("#!/bin/sh\n"), 0o755)
	if b, err := exec.Command("codesign", "--force", "--sign", "-", app).CombinedOutput(); err != nil {
		t.Fatal(string(b))
	}
}

func TestSwapApp(t *testing.T) {
	dir, src := t.TempDir(), t.TempDir()
	app, image := filepath.Join(dir, "Kuwait Cocktail.app"), filepath.Join(t.TempDir(), "u.dmg")
	fakeApp(t, app, "1.0.0")
	fakeApp(t, filepath.Join(src, "Kuwait Cocktail.app"), "1.1.0")
	if b, err := exec.Command("hdiutil", "create", "-quiet", "-srcfolder", src, "-format", "UDZO", image).CombinedOutput(); err != nil {
		t.Fatal(string(b))
	}
	left := func() int { l, _ := os.ReadDir(dir); return len(l) }
	if _, err := swapApp(app, image, "1.2.0"); err == nil || !strings.Contains(err.Error(), "something else") || plist(app, "CFBundleShortVersionString") != "1.0.0" || left() != 1 {
		t.Fatal("a wrong version must change nothing", err, left())
	}
	old, err := swapApp(app, image, "1.1.0")
	if err != nil || plist(app, "CFBundleShortVersionString") != "1.1.0" || plist(old+"/old.app", "CFBundleShortVersionString") != "1.0.0" {
		t.Fatal(err, old)
	}
	// And back: the kept one has no .app ending.
	keep := filepath.Join(t.TempDir(), "earlier version")
	if err := os.Rename(old+"/old.app", keep); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(old)
	if (cocoa{}).Kept(keep) != "1.0.0" {
		t.Fatal("kept", (cocoa{}).Kept(keep))
	}
	if old, err = swapBack(app, keep); err != nil || plist(app, "CFBundleShortVersionString") != "1.0.0" || plist(old+"/old.app", "CFBundleShortVersionString") != "1.1.0" {
		t.Fatal(err, old)
	}
	os.RemoveAll(old)
	os.WriteFile(keep+"/Contents/MacOS/x", []byte("changed"), 0o755)
	if _, err = swapBack(app, keep); err == nil || plist(app, "CFBundleShortVersionString") != "1.0.0" || left() != 1 {
		t.Fatal("a changed copy must not come back", err)
	}
}
