// Package ui is the browser's own interface: one self-contained HTML page that
// loads nothing from the network.
package ui

import (
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/json"
	"strings"
)

//go:embed index.html
var shell string

//go:embed style.css
var style string

//go:embed js/*.js
var scripts embed.FS

// parts are the files in js, in the order they run. They share one script, so each can use
// what the ones before it define, and a name can be used only once.
var parts = []string{"base", "tools", "menus", "tabs", "start", "media", "palette", "page", "bookmarks", "panels", "downloads", "tips", "terminals", "models", "forms", "chat", "messages"}

// html is the whole page. It is put together once; nothing is loaded while it runs.
var html = func() string {
	var js strings.Builder
	for _, p := range parts {
		b, err := scripts.ReadFile("js/" + p + ".js")
		if err != nil {
			panic(err)
		}
		js.Write(b)
	}
	return strings.Replace(strings.Replace(shell, "{{STYLE}}\n", style, 1), "{{SCRIPT}}\n", js.String(), 1)
}()

//go:embed icons/*.png
var icons embed.FS

//go:embed icon.png
var icon []byte

//go:embed xterm/xterm.js
var xterm string

//go:embed xterm/addon-fit.js
var xtermFit string

//go:embed xterm/xterm.css
var xtermCSS string

// Terminal returns the terminal emulator (xterm.js, MIT licence), loaded into the
// page when the first terminal opens.
func Terminal() string {
	css, _ := json.Marshal(xtermCSS)
	return "(function(){" + xterm + "\n" + xtermFit + "\n}).call(window);document.head.append(el('style',{}," + string(css) + "));kc.termReady();0"
}

// HTML returns the page with a fresh script nonce, so that injected markup could
// not run even if it got in.
func HTML() string {
	l, _ := icons.ReadDir("icons")
	pics := map[string]string{} // rendered by assets/icons/render.swift
	for _, f := range l {
		b, _ := icons.ReadFile("icons/" + f.Name())
		pics[strings.TrimSuffix(f.Name(), ".png")] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(b)
	}
	j, _ := json.Marshal(pics)
	return strings.NewReplacer("{{PICS}}", string(j), "{{ICON}}", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(icon), "{{NONCE}}", rand.Text()).Replace(html)
}
