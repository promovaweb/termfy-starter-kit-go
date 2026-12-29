// Tests for the embedded web build: completeness, the stamped source hash
// and the absence of a baked binary identity.
package web_test

import (
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/promovaweb/termfy-starter-kit-go/internal/web"
)

func webRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "web"))
}

func TestEmbeddedDistIsComplete(t *testing.T) {
	if !web.HasDist() {
		t.Fatal("embedded dist has no usable index.html; run make web")
	}
	fsys := web.FS()
	for _, name := range []string{"index.html"} {
		if _, err := fs.Stat(fsys, name); err != nil {
			t.Fatalf("embedded %s: %v", name, err)
		}
	}
	var assets int
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasSuffix(p, ".map") {
			t.Fatalf("source map embedded: %s", p)
		}
		if strings.HasPrefix(p, "assets/") && !d.IsDir() {
			assets++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if assets == 0 {
		t.Fatal("embedded dist has no assets")
	}
}

func TestStampedHashMatchesSources(t *testing.T) {
	stamped, current, err := web.Check(webRoot(t))
	if err != nil {
		t.Fatalf("web dist check: %v (stamped=%q current=%q)", err, stamped, current)
	}
}

func TestEmbeddedIndexHasNoBakedIdentity(t *testing.T) {
	index, err := web.IndexHTML()
	if err != nil {
		t.Fatal(err)
	}
	html := string(index)
	if strings.Contains(html, "<title>Termfy</title>") {
		t.Fatal("index.html bakes the template title; the title must come from /api/v1/about")
	}
	if !strings.Contains(html, `name="web-source-hash"`) {
		t.Fatal("index.html has no source hash stamp")
	}
	if !strings.Contains(html, "/assets/") {
		t.Fatal("index.html does not reference hashed assets")
	}
}
