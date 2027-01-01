// Package ui is the browser's own interface: one self-contained HTML page that
// loads nothing from the network.
package ui

import (
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"strings"
)

//go:embed index.html
var html string

//go:embed icon.png
var icon []byte

// HTML returns the page with a fresh script nonce, so that injected markup could
// not run even if it got in.
func HTML() string {
	return strings.NewReplacer("{{ICON}}", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(icon), "{{NONCE}}", rand.Text()).Replace(html)
}
