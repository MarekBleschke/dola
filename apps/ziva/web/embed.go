// Package web embeds the built UI. web/dist holds only a .gitkeep until the
// frontend is built, so a plain go build always compiles.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

// Dist returns the built UI, rooted at web/dist.
func Dist() fs.FS {
	dist, err := fs.Sub(files, "dist")
	if err != nil {
		panic(err)
	}
	return dist
}
