// Package ui is the browser's own interface: one self-contained HTML page that
// loads nothing from the network.
package ui

import (
	_ "embed"
	"encoding/base64"
	"strings"
)

//go:embed index.html
var html string

//go:embed icon.png
var icon []byte

func HTML() string {
	return strings.ReplaceAll(html, "{{ICON}}", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(icon))
}
