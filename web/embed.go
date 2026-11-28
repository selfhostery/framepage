// Package web embeds the built web UI (web/dist) into the server binary.
// Build the UI first: `npm run build` (root) or `npm --prefix web run build`.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the built UI. It contains only .gitkeep until the UI is built.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // "dist" is embedded at compile time; this cannot fail
	}
	return sub
}
