// Tests for the init tool. The full-copy test rewrites a temporary copy of
// this repository and checks that the renamed project still builds and
// passes its tests. It never touches the real repository.
package main

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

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
		if rel == ".git" || rel == "dist" || strings.HasPrefix(rel, ".git/") || strings.HasPrefix(rel, "dist/") || strings.Contains(rel, "node_modules") {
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
	source := app.GetManifest()
	if source.StarterKit != "" {
		t.Skip("this project was already created from the kit")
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
	wants := []string{`bin = "notes"`, `title = "Notes"`, `version = "0.1.0"`, `starter_kit = "` + source.Version + `"`}
	for _, link := range source.Links {
		wants = append(wants, link.URL)
	}
	for _, want := range wants {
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
	webPkg := read(t, filepath.Join(dir, "web", "package.json"))
	if !strings.Contains(webPkg, `"name": "notes-web"`) {
		t.Fatalf("web/package.json not renamed:\n%s", webPkg)
	}
	// The embedded panel carries no binary identity: dist/ stays untouched
	// and the renamed binary shows its own name from /api/v1/about.
	agents := read(t, filepath.Join(dir, "AGENTS.md"))
	if !strings.Contains(agents, "binário `notes`") || !strings.Contains(agents, "promovaweb/termfy") || strings.Contains(agents, "notestemplate") || strings.Contains(agents, "notes.toml") || strings.Contains(agents, "notes-web") {
		t.Fatalf("AGENTS identity/framework wrong:\n%.500s", agents)
	}

	// The binary's own skill follows the binary name.
	appSkill := read(t, filepath.Join(dir, "skills", "notes-app", "SKILL.md"))
	if !strings.Contains(appSkill, "name: notes-app") || !strings.Contains(appSkill, "notes --opencli") {
		t.Fatalf("app skill not renamed:\n%.400s", appSkill)
	}
	if _, err := os.Stat(filepath.Join(dir, "skills", "termfy-app")); !os.IsNotExist(err) {
		t.Fatalf("skills/termfy-app should be renamed, stat err=%v", err)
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

// TestInitDerivedProjectServesPanelWithItsName builds the renamed project
// and checks that `serve` answers the embedded panel and an /api/v1/about
// with the new identity, with no web rebuild after init.
func TestInitDerivedProjectServesPanelWithItsName(t *testing.T) {
	if os.Getenv("TERMFY_INIT_COPY_TEST") == "1" {
		t.Skip("nested copy test")
	}
	root := repoRoot(t)
	dir := copyProject(t, root)
	if _, err := RunInit(dir, Options{Name: "notes", Title: "Notes", Module: "example.com/notes"}); err != nil {
		t.Fatal(err)
	}

	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	bin := filepath.Join(dir, "notes-bin")
	build := exec.Command(goBin, "build", "-o", bin, ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "TERMFY_INIT_COPY_TEST=1", "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build renamed project: %v\n%s", err, out)
	}

	home := t.TempDir()
	serve := exec.Command(bin, "serve", "--host", "127.0.0.1", "--port", "0")
	serve.Dir = dir
	serve.Env = append(os.Environ(), "NOTES_HOME="+home, "NOTES_MASTER_KEY=", "TERMFY_HOME="+home)
	stderr, err := serve.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := serve.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = serve.Process.Signal(os.Interrupt)
		_ = serve.Wait()
	}()

	// The serve banner carries the picked port: "serving on http://127.0.0.1:<port>".
	buf := make([]byte, 4096)
	line := ""
	for !strings.Contains(line, "serving on") {
		n, err := stderr.Read(buf)
		if n > 0 {
			line += string(buf[:n])
		}
		if err != nil {
			t.Fatalf("serve exited before the banner: %v\n%s", err, line)
		}
	}
	match := regexp.MustCompile(`serving on (http://127\.0\.0\.1:\d+)`).FindStringSubmatch(line)
	if match == nil {
		t.Fatalf("no serving address in banner:\n%s", line)
	}
	base := match[1]

	client := &http.Client{Timeout: 5 * time.Second}
	get := func(path string) (int, string) {
		resp, err := client.Get(base + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}

	status, about := get("/api/v1/about")
	if status != 200 || !strings.Contains(about, `"title":"Notes"`) || !strings.Contains(about, `"bin":"notes"`) {
		t.Fatalf("about of renamed project: status=%d body=%s", status, about)
	}
	status, index := get("/")
	if status != 200 || !strings.Contains(index, `id="root"`) {
		t.Fatalf("panel index of renamed project: status=%d", status)
	}
	status, _ = get("/tokens")
	if status != 200 {
		t.Fatalf("panel client route of renamed project: status=%d", status)
	}
}
