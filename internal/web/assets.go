//go:build dyad_web

package web

import (
	"embed"
	"io/fs"
)

//go:embed all:ui/dist/client
var embedded embed.FS

// StaticAssets returns the built Solid client assets.
func StaticAssets() fs.FS {
	assets, err := fs.Sub(embedded, "ui/dist/client")
	if err != nil {
		panic(err)
	}
	return assets
}
