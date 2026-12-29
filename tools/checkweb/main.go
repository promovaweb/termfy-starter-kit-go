// Reports a stale embedded web build without needing Bun.
//
// Recomputes the SHA-256 of the sources in web/ (the same algorithm the
// build stamps into internal/web/dist/index.html) and compares it with the
// stamp. Exits 1 when dist/ is missing or stale; `make web` rebuilds it.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/promovaweb/termfy-starter-kit-go/internal/web"
)

func main() {
	root, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "✗ "+err.Error())
		os.Exit(1)
	}
	webDir := filepath.Join(root, "web")
	if _, err := os.Stat(webDir); err != nil {
		fmt.Fprintln(os.Stderr, "✗ web/ not found; run from the repository root")
		os.Exit(1)
	}
	stamped, current, err := web.Check(webDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "✗ "+err.Error())
		os.Exit(1)
	}
	fmt.Printf("✓ web dist is current (source hash %s)\n", stamped[:12])
	_ = current
}
