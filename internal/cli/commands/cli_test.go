// End-to-end CLI tests executing the compiled binary in a subprocess with an
// isolated temporary data directory.
package commands_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli/commands"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

func buildTestBinary(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("unable to locate module root")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	binPath := filepath.Join(t.TempDir(), "termfy")
	cmd := exec.Command("go", "build", "-o", binPath, ".")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}
	return binPath
}

type runResult struct {
	code   int
	stdout string
	stderr string
}

func runBin(t *testing.T, binPath, homeDir string, args []string, stdin string) runResult {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	env := make([]string, 0, len(os.Environ())+3)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, config.HomeVariable()+"=") || strings.HasPrefix(kv, config.MasterKeyVariable()+"=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, config.HomeVariable()+"="+homeDir, "NO_COLOR=1")
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err := cmd.Run()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("failed to run binary: %v", err)
		}
	}
	return runResult{code: code, stdout: outBuf.String(), stderr: errBuf.String()}
}

func TestSkeletonRegistersOnlyExpectedCommands(t *testing.T) {
	m := app.GetManifest()
	if m.Bin != "termfy" {
		return
	}
	root := commands.Root()
	names := make([]string, len(root.Subcommands))
	for i, c := range root.Subcommands {
		names[i] = c.Name
	}
	sort.Strings(names)
	want := []string{"about", "completion", "config", "credentials", "doctor", "mcp", "serve", "server", "skill", "tui"}
	if !slices.Equal(names, want) {
		t.Fatalf("registered commands = %v, want %v", names, want)
	}
}

func TestCLIEndToEnd(t *testing.T) {
	binPath := buildTestBinary(t)
	homeDir := t.TempDir()
	m := app.GetManifest()

	t.Run("version", func(t *testing.T) {
		r := runBin(t, binPath, homeDir, []string{"--version"}, "")
		if r.code != 0 || strings.TrimSpace(r.stdout) != m.Bin+" "+m.Version {
			t.Fatalf("got code=%d stdout=%q", r.code, r.stdout)
		}
	})

	t.Run("help lists commands and exit codes", func(t *testing.T) {
		r := runBin(t, binPath, homeDir, []string{"--help"}, "")
		if r.code != 0 {
			t.Fatalf("code=%d stderr=%q", r.code, r.stderr)
		}
		for _, word := range []string{"about", "config", "credentials", "mcp", "skill", "tui", "NO_TTY"} {
			if !strings.Contains(r.stdout, word) {
				t.Fatalf("help missing %q", word)
			}
		}
	})

	t.Run("no args and no TTY prints help and exits with 2", func(t *testing.T) {
		r := runBin(t, binPath, homeDir, nil, "")
		if r.code != 2 || !strings.Contains(r.stdout, "Usage") {
			t.Fatalf("got code=%d stdout=%q", r.code, r.stdout)
		}
	})

	t.Run("about --json returns envelope", func(t *testing.T) {
		r := runBin(t, binPath, homeDir, []string{"about", "--json"}, "")
		if r.code != 0 {
			t.Fatalf("code=%d stderr=%q", r.code, r.stderr)
		}
		var env struct {
			OK      bool   `json:"ok"`
			Command string `json:"command"`
			Data    struct {
				Version string `json:"version"`
				Runtime string `json:"runtime"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(r.stdout), &env); err != nil {
			t.Fatalf("invalid json: %v", err)
		}
		if !env.OK || env.Command != m.Bin+" about" || env.Data.Version != m.Version || !strings.HasPrefix(env.Data.Runtime, "Go ") {
			t.Fatalf("unexpected about envelope: %+v", env)
		}
	})

	t.Run("config set/get and config error as JSON", func(t *testing.T) {
		if r := runBin(t, binPath, homeDir, []string{"config", "set", "tui.theme", "day"}, ""); r.code != 3 {
			t.Fatalf("expected code 3, got %d", r.code)
		}
		if r := runBin(t, binPath, homeDir, []string{"config", "set", "tui.theme", "terminal"}, ""); r.code != 0 {
			t.Fatalf("expected code 0, got %d", r.code)
		}
		get := runBin(t, binPath, homeDir, []string{"config", "get", "tui.theme"}, "")
		if strings.TrimSpace(get.stdout) != "terminal" {
			t.Fatalf("expected terminal, got %q", get.stdout)
		}
		errJSON := runBin(t, binPath, homeDir, []string{"config", "get", "does.not.exist", "--json"}, "")
		if errJSON.code != 3 {
			t.Fatalf("expected code 3, got %d", errJSON.code)
		}
		var parsed struct {
			OK    bool `json:"ok"`
			Error struct {
				Name string `json:"name"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(errJSON.stdout), &parsed); err != nil || parsed.OK || parsed.Error.Name != "CONFIG" {
			t.Fatalf("unexpected error JSON: %s", errJSON.stdout)
		}
	})

	t.Run("credentials set via stdin, list, masked get and reveal", func(t *testing.T) {
		set := runBin(t, binPath, homeDir, []string{"credentials", "set", "github.token", "--stdin"}, "ghp_abcdefghijklmnop\n")
		if set.code != 0 {
			t.Fatalf("credentials set failed: code=%d stderr=%q", set.code, set.stderr)
		}
		list := runBin(t, binPath, homeDir, []string{"credentials", "list", "--json"}, "")
		var listEnv struct {
			Data struct {
				Names []string `json:"names"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(list.stdout), &listEnv); err != nil || !slices.Equal(listEnv.Data.Names, []string{"github.token"}) {
			t.Fatalf("unexpected credentials list: %s", list.stdout)
		}
		get := runBin(t, binPath, homeDir, []string{"credentials", "get", "github.token"}, "")
		if strings.Contains(get.stdout, "abcdefghijklmnop") {
			t.Fatalf("masked get leaked secret: %q", get.stdout)
		}
		reveal := runBin(t, binPath, homeDir, []string{"credentials", "get", "github.token", "--reveal"}, "")
		if strings.TrimSpace(reveal.stdout) != "ghp_abcdefghijklmnop" {
			t.Fatalf("reveal got %q", reveal.stdout)
		}
		missing := runBin(t, binPath, homeDir, []string{"credentials", "get", "x.y"}, "")
		if missing.code != 4 {
			t.Fatalf("expected code 4 for missing credential, got %d", missing.code)
		}
	})

	t.Run("unknown option exits with 2", func(t *testing.T) {
		r := runBin(t, binPath, homeDir, []string{"about", "--nothing"}, "")
		if r.code != 2 || !strings.Contains(r.stderr, "Unknown option") {
			t.Fatalf("got code=%d stderr=%q", r.code, r.stderr)
		}
	})

	t.Run("tui without TTY exits with 8 and mcp exits cleanly on stdin EOF", func(t *testing.T) {
		if r := runBin(t, binPath, homeDir, []string{"tui"}, ""); r.code != 8 {
			t.Fatalf("tui expected code 8, got %d", r.code)
		}
		// With stdin at EOF the MCP server shuts down with exit code 0.
		if r := runBin(t, binPath, homeDir, []string{"mcp"}, ""); r.code != 0 {
			t.Fatalf("mcp on stdin EOF expected code 0, got %d (stderr %q)", r.code, r.stderr)
		}
		if r := runBin(t, binPath, homeDir, []string{"mcp", "--list"}, ""); r.code != 0 || !strings.Contains(r.stdout, "credentials_status") {
			t.Fatalf("mcp --list got code=%d stdout=%q", r.code, r.stdout)
		}
	})

	t.Run("skill prints embedded docs and reference", func(t *testing.T) {
		r := runBin(t, binPath, homeDir, []string{"--skill"}, "")
		if r.code != 0 || !strings.Contains(r.stdout, "# CLI") || !strings.Contains(r.stdout, "`"+m.Bin+" credentials set`") {
			t.Fatalf("unexpected --skill output: code=%d", r.code)
		}
		topic := runBin(t, binPath, homeDir, []string{"--skill", "exit-codes", "--json"}, "")
		var parsed struct {
			Data struct {
				Topic string `json:"topic"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(topic.stdout), &parsed); err != nil || parsed.Data.Topic != "exit-codes" {
			t.Fatalf("unexpected --skill topic JSON: %s", topic.stdout)
		}
	})

	t.Run("opencli returns valid document", func(t *testing.T) {
		r := runBin(t, binPath, homeDir, []string{"--opencli"}, "")
		if r.code != 0 {
			t.Fatalf("code=%d stderr=%q", r.code, r.stderr)
		}
		var doc struct {
			OpenCLI string `json:"opencli"`
			Command struct {
				Name      string `json:"name"`
				Commands  []struct{ Name string }
				ExitCodes []struct{ Code int }
			} `json:"command"`
		}
		if err := json.Unmarshal([]byte(r.stdout), &doc); err != nil {
			t.Fatalf("invalid opencli json: %v", err)
		}
		if doc.OpenCLI != "0.1" || doc.Command.Name != m.Bin || len(doc.Command.Commands) != len(commands.Root().Subcommands) {
			t.Fatalf("unexpected opencli doc: %+v", doc)
		}
	})

	t.Run("mcp stdio does not emit CLI JSON envelope when output.format is json", func(t *testing.T) {
		mcpHome := t.TempDir()
		if err := os.Chmod(mcpHome, 0o700); err != nil {
			t.Fatalf("chmod: %v", err)
		}
		setRes := runBin(t, binPath, mcpHome, []string{"config", "set", "output.format", "json"}, "")
		if setRes.code != 0 {
			t.Fatalf("config set failed: %+v", setRes)
		}
		mcpRes := runBin(t, binPath, mcpHome, []string{"mcp"}, "")
		if mcpRes.code != 0 {
			t.Fatalf("mcp exit code=%d stderr=%q", mcpRes.code, mcpRes.stderr)
		}
		if strings.TrimSpace(mcpRes.stdout) != "" {
			t.Fatalf("mcp stdout must not contain CLI JSON envelope, got: %q", mcpRes.stdout)
		}
	})

	t.Run("double dash prevents --json from enabling JSON mode on parse error", func(t *testing.T) {
		r := runBin(t, binPath, homeDir, []string{"config", "set", "--", "--json"}, "")
		if r.code != int(app.ExitUsage) {
			t.Fatalf("code=%d want %d", r.code, app.ExitUsage)
		}
		if strings.TrimSpace(r.stdout) != "" {
			t.Fatalf("expected text error on stderr, not stdout: %q", r.stdout)
		}
		if !strings.Contains(r.stderr, "error") {
			t.Fatalf("expected error on stderr, got: %q", r.stderr)
		}
	})
}
