// Embedded manifest and documentation assets bundled into the compiled binary.
//
// Because main.go and embed.go share the module root so that `go build .`
// compiles the binary directly, both files belong to package main and init()
// registers the embedded bytes with internal/app and internal/skill.
package main

import (
	"embed"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/skill"
)

//go:embed termfy.toml
var embeddedManifest []byte

//go:embed docs/*.md
var embeddedDocs embed.FS

func init() {
	app.SetEmbeddedManifest(embeddedManifest)
	skill.SetEmbeddedDocs(embeddedDocs)
}
