// Package page holds the helper that runs inside web pages, in an isolated
// JavaScript world the page cannot see or call.
package page

import _ "embed"

//go:embed page.js
var JS string
