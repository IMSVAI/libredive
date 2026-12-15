package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var assets embed.FS

var Files = func() fs.FS {
	files, err := fs.Sub(assets, "dist")
	if err != nil {
		panic(err)
	}
	return files
}()
