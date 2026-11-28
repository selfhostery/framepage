// Package web embeds the built web app (web/dist) into the server binary.
// Build the web app first (`npm run build` in web/); until then dist holds
// only a placeholder and the server answers with a short hint instead.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var dist embed.FS

// Dist returns the built web app.
func Dist() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // "dist" is embedded at compile time; this cannot fail
	}
	return sub
}
