package webui

import (
	"embed"
	"io/fs"
)

// Dist is the embedded production UI (includes the top-level "dist/" prefix).
//
//go:embed all:dist
var Dist embed.FS

// FS returns the UI filesystem rooted at dist/ (index.html at root).
func FS() (fs.FS, error) {
	return fs.Sub(Dist, "dist")
}
