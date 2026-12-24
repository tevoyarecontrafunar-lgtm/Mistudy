//go:build !external_static

package main

import (
	"embed"
	"io/fs"
)

//go:embed all:static
var embeddedStatic embed.FS

func getEmbeddedStatic() (fs.FS, error) {
	return fs.Sub(embeddedStatic, "static")
}
