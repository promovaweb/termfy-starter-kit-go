// Contract tests for release artifact names in .goreleaser.yaml and Makefile.
//
// Ensures the Go starter kit produces the exact same five binary names as the
// Bun starter kit (<bin>-linux-x64, <bin>-linux-arm64, <bin>-darwin-x64,
// <bin>-darwin-arm64, <bin>-windows-x64.exe) and that Makefile does not
// hardcode TMPDIR.
package contract_test

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"text/template"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

// TestReleaseArtifactNamesMatchBunKit verifies that .goreleaser.yaml and
// Makefile produce the five expected release binary names.
func TestReleaseArtifactNamesMatchBunKit(t *testing.T) {
	root := repoRoot(t)
	bin := app.GetManifest().Bin

	goreleaserRaw, err := os.ReadFile(filepath.Join(root, ".goreleaser.yaml"))
	if err != nil {
		t.Fatalf("read .goreleaser.yaml: %v", err)
	}
	goreleaser := string(goreleaserRaw)

	for _, want := range []string{
		"project_name: " + bin,
		"CGO_ENABLED=0",
		"name_template: SHA256SUMS",
		"- binary",
		"goos: windows",
		"goarch: arm64",
	} {
		if !strings.Contains(goreleaser, want) {
			t.Fatalf(".goreleaser.yaml missing %q", want)
		}
	}

	// Extract binary and archive name templates and evaluate them for the 5 targets.
	var templates []string
	for _, line := range strings.Split(goreleaser, "\n") {
		trimmed := strings.TrimSpace(line)
		for _, prefix := range []string{"binary: ", "name_template: "} {
			if strings.HasPrefix(trimmed, prefix) && strings.Contains(trimmed, ".Os") && strings.Contains(trimmed, ".Arch") {
				val := strings.Trim(strings.TrimPrefix(trimmed, prefix), `"`)
				val = strings.ReplaceAll(val, `\"`, `"`)
				templates = append(templates, val)
			}
		}
	}
	if len(templates) != 2 {
		t.Fatalf("expected 2 templates (builds.binary and archives.name_template) in .goreleaser.yaml, got %v", templates)
	}

	targets := []struct {
		os   string
		arch string
		want string
	}{
		{"linux", "amd64", bin + "-linux-x64"},
		{"linux", "arm64", bin + "-linux-arm64"},
		{"darwin", "amd64", bin + "-darwin-x64"},
		{"darwin", "arm64", bin + "-darwin-arm64"},
		{"windows", "amd64", bin + "-windows-x64"},
	}
	for _, tmplStr := range templates {
		tmpl, err := template.New("name").Parse(tmplStr)
		if err != nil {
			t.Fatalf("parse template %q: %v", tmplStr, err)
		}
		for _, tc := range targets {
			var buf bytes.Buffer
			data := map[string]string{
				"ProjectName": bin,
				"Os":          tc.os,
				"Arch":        tc.arch,
			}
			if err := tmpl.Execute(&buf, data); err != nil {
				t.Fatalf("execute template %q for %s/%s: %v", tmplStr, tc.os, tc.arch, err)
			}
			if got := buf.String(); got != tc.want {
				t.Fatalf("template %q for %s/%s = %q, want %q", tmplStr, tc.os, tc.arch, got, tc.want)
			}
		}
	}

	makefileRaw, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	makefile := string(makefileRaw)
	if strings.Contains(makefile, "TMPDIR") {
		t.Fatal("Makefile must not set TMPDIR")
	}
	for _, want := range []string{
		"BIN ?= " + bin,
		"GOOS=linux GOARCH=amd64 go build -o dist/$(BIN)-linux-x64 .",
		"GOOS=linux GOARCH=arm64 go build -o dist/$(BIN)-linux-arm64 .",
		"GOOS=darwin GOARCH=amd64 go build -o dist/$(BIN)-darwin-x64 .",
		"GOOS=darwin GOARCH=arm64 go build -o dist/$(BIN)-darwin-arm64 .",
		"GOOS=windows GOARCH=amd64 go build -o dist/$(BIN)-windows-x64.exe .",
	} {
		if !strings.Contains(makefile, want) {
			t.Fatalf("Makefile missing %q", want)
		}
	}
}

// TestReleaseNotesStayOutsideTheRepository guards against GoReleaser refusing
// a dirty tree, and against losing the notes when the changelog is disabled.
func TestReleaseNotesStayOutsideTheRepository(t *testing.T) {
	root := repoRoot(t)
	workflow, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(workflow), "> release-body.md") || !strings.Contains(string(workflow), "--release-notes ${{ runner.temp }}/release-body.md") {
		t.Fatal("release notes must be written to the runner temporary folder")
	}
	config, err := os.ReadFile(filepath.Join(root, ".goreleaser.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(config), "changelog:") {
		t.Fatal("a disabled changelog makes GoReleaser ignore --release-notes")
	}
}
