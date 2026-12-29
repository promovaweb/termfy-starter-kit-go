// Tests for the init tool. The full-copy test rewrites a temporary copy of
// this repository and checks that the renamed project still builds and
// passes its tests. It never touches the real repository.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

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

func copyProject(t *testing.T, src string) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, _ := filepath.Rel(src, path)
		if rel == ".git" || rel == "dist" || strings.HasPrefix(rel, ".git/") || strings.HasPrefix(rel, "dist/") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		target := filepath.Join(dst, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if entry.Type()&os.ModeSymlink != 0 {
			link, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestInitRenamesAndStillBuilds runs init on a full temporary copy and then
// builds and tests the renamed project.
func TestInitRenamesAndStillBuilds(t *testing.T) {
	if os.Getenv("TERMFY_INIT_COPY_TEST") == "1" {
		t.Skip("nested copy test")
	}
	root := repoRoot(t)
	dir := copyProject(t, root)

	changed, err := RunInit(dir, Options{Name: "notes", Title: "Notes", Module: "example.com/notes"})
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) == 0 {
		t.Fatal("no files changed")
	}

	manifest := read(t, filepath.Join(dir, "termfy.toml"))
	for _, want := range []string{`bin = "notes"`, `title = "Notes"`, `version = "0.1.0"`, `starter_kit = "` + app.GetManifest().Version + `"`, "https://promovaweb.com/discord"} {
		if !strings.Contains(manifest, want) {
			t.Fatalf("termfy.toml missing %q:\n%s", want, manifest)
		}
	}
	if got := read(t, filepath.Join(dir, "go.mod")); !strings.Contains(got, "module example.com/notes") {
		t.Fatalf("go.mod not renamed:\n%s", got)
	}
	readme := read(t, filepath.Join(dir, "README.md"))
	if first, _, _ := strings.Cut(readme, "\n"); first != "# Notes" {
		t.Fatalf("README first line = %q", first)
	}
	if strings.Contains(readme, "template-only:start") || strings.Contains(readme, "brand/sponsors/") {
		t.Fatal("README still carries the sponsor block")
	}
	if strings.Contains(readme, "`termfy`") || strings.Contains(readme, "termfy-linux-x64") {
		t.Fatal("README still carries template binary examples")
	}
	if got := read(t, filepath.Join(dir, ".goreleaser.yaml")); !strings.Contains(got, "project_name: notes") || !strings.Contains(got, "id: notes") {
		t.Fatalf(".goreleaser.yaml not renamed:\n%s", got)
	}
	if got := read(t, filepath.Join(dir, "Makefile")); !strings.Contains(got, "BIN ?= notes") || !strings.Contains(got, "-tags termfytemplate") {
		t.Fatalf("Makefile not renamed or mangled build tag:\n%s", got)
	}
	if strings.Contains(readme, "notes.toml") {
		t.Fatal("README must keep termfy.toml, not notes.toml")
	}
	if _, err := os.Stat(filepath.Join(dir, "brand", "sponsors")); !os.IsNotExist(err) {
		t.Fatalf("brand/sponsors should be removed, stat err=%v", err)
	}
	changelog := read(t, filepath.Join(dir, "CHANGELOG.md"))
	if !strings.Contains(changelog, "## [0.1.0]") {
		t.Fatalf("CHANGELOG not restarted:\n%s", changelog)
	}
	agents := read(t, filepath.Join(dir, "AGENTS.md"))
	if !strings.Contains(agents, "binário `notes`") || !strings.Contains(agents, "promovaweb/termfy") || strings.Contains(agents, "notestemplate") || strings.Contains(agents, "notes.toml") {
		t.Fatalf("AGENTS identity/framework wrong:\n%.500s", agents)
	}

	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	env := append(os.Environ(), "TERMFY_INIT_COPY_TEST=1", "TMPDIR="+os.Getenv("TMPDIR"))
	if os.Getenv("TMPDIR") == "" {
		env = append(env, "TMPDIR="+t.TempDir())
	}
	for _, args := range [][]string{{"build", "./..."}, {"test", "./..."}, {"test", "-tags", "termfytemplate", "./template/..."}} {
		cmd := exec.Command(goBin, args...)
		cmd.Dir = dir
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go %v after init: %v\n%s", args, err, out)
		}
	}
}

// TestInitNoLinksWritesEmptyList checks --no-links on a minimal fixture.
func TestInitNoLinksWritesEmptyList(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "termfy.toml"), []byte("stack = \"go\"\nbin = \"termfy\"\ntitle = \"Termfy\"\nversion = \"0.1.0\"\ndescription = \"x\"\nauthor = \"Promovaweb\"\nsite = \"https://promovaweb.com\"\nrepository = \"https://github.com/promovaweb/termfy-starter-kit-go\"\nlicense = \"MIT\"\n\n[[links]]\nlabel = \"Promovaweb\"\nurl = \"https://promovaweb.com\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module github.com/promovaweb/termfy-starter-kit-go\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := RunInit(dir, Options{Name: "notes", NoLinks: true}); err != nil {
		t.Fatal(err)
	}
	manifest := read(t, filepath.Join(dir, "termfy.toml"))
	if strings.Contains(manifest, "[[links]]") {
		t.Fatalf("--no-links should write an empty list:\n%s", manifest)
	}
	if !strings.Contains(manifest, `bin = "notes"`) {
		t.Fatalf("bin not renamed:\n%s", manifest)
	}
}

// TestParseOptionsRejectsBadName checks argument validation.
func TestParseOptionsRejectsBadName(t *testing.T) {
	if _, err := parseOptions([]string{"--name", "Notes"}); err == nil {
		t.Fatal("expected error for upper-case name")
	}
	if _, err := parseOptions([]string{}); err == nil {
		t.Fatal("expected error for missing name")
	}
}

func TestReadmeOfDerivedProjectDropsTemplateText(t *testing.T) {
	text := renameIdentity("see https://promovaweb.com/docs/termfy/ and run termfy", "termfy", "Termfy", "shop", "Shop", true)
	if text != "see https://promovaweb.com/docs/termfy/ and run shop" {
		t.Fatalf("framework link must keep its address, got %q", text)
	}
}
