// Package web holds the page and static files, embedded into the binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed index.html
var IndexHTML string

//go:embed public
var public embed.FS

// Public contains the static files served from the root, like favicons
var Public, _ = fs.Sub(public, "public")
