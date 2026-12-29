// Embedded build of the web app.
//
// The React app lives in web/ at the repository root and is built with Bun
// during development (`make web`). The build writes internal/web/dist/,
// which is versioned and embedded here with go:embed, so a project created
// from this template compiles and serves the panel with `go build` alone:
// no Node and no Bun are needed at build time.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var distFS embed.FS

// FS returns the embedded web build rooted at dist/: index.html at the top
// and hashed files under assets/. It carries no binary identity: the title,
// links, version and name come from /api/v1/about at runtime, so renaming
// the project with tools/init never requires a web rebuild.
func FS() fs.FS {
	sub, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err)
	}
	return sub
}

// IndexHTML returns the embedded index.html, including the stamped
// web-source-hash meta tag written by the build.
func IndexHTML() ([]byte, error) {
	return fs.ReadFile(distFS, "dist/index.html")
}
