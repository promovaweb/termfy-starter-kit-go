// Contract tests verifying JSON envelope parity with the Bun reference
// fixtures and cross-kit AES-256-GCM vault compatibility.
package contract_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli/commands"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

func readFixture(t *testing.T, rel string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", rel))
	if err != nil {
		t.Fatalf("read fixture %s: %v", rel, err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatalf("parse fixture %s: %v", rel, err)
	}
	return obj
}

func mapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func runJSON(t *testing.T, argv []string, stdin string) (app.ExitCode, map[string]any) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	var stdinFile *os.File
	if stdin != "" {
		f, err := os.CreateTemp(t.TempDir(), "stdin-*")
		if err != nil {
			t.Fatalf("create temp stdin: %v", err)
		}
		_, _ = f.WriteString(stdin)
		_, _ = f.Seek(0, 0)
		t.Cleanup(func() { _ = f.Close() })
		stdinFile = f
	}
	code := commands.RunWithIO(argv, cli.IO{
		Stdin:  stdinFile,
		Stdout: &stdout,
		Stderr: &stderr,
	})
	var obj map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &obj); err != nil {
		t.Fatalf("argv=%v invalid json (%v): stdout=%q stderr=%q", argv, err, stdout.String(), stderr.String())
	}
	return code, obj
}

func assertEnvelopeShape(t *testing.T, name string, got, ref map[string]any) {
	t.Helper()
	if got["ok"] != ref["ok"] {
		t.Fatalf("%s: ok=%v, want %v", name, got["ok"], ref["ok"])
	}
	wantCmd := ref["command"]
	if refCmd, ok := ref["command"].(string); ok {
		wantCmd = strings.Replace(refCmd, "termfy", app.GetManifest().Bin, 1)
	}
	if got["command"] != wantCmd {
		t.Fatalf("%s: command=%v, want %v", name, got["command"], wantCmd)
	}
	if got["ok"] == true {
		gotData, ok1 := got["data"].(map[string]any)
		refData, ok2 := ref["data"].(map[string]any)
		if !ok1 || !ok2 {
			t.Fatalf("%s: expected object data in both got and ref", name)
		}
		if !slices.Equal(mapKeys(gotData), mapKeys(refData)) {
			t.Fatalf("%s: data keys=%v, want %v", name, mapKeys(gotData), mapKeys(refData))
		}
	} else {
		gotErr, ok1 := got["error"].(map[string]any)
		refErr, ok2 := ref["error"].(map[string]any)
		if !ok1 || !ok2 {
			t.Fatalf("%s: expected object error in both got and ref", name)
		}
		if gotErr["code"] != refErr["code"] || gotErr["name"] != refErr["name"] {
			t.Fatalf("%s: error=%v, want code=%v name=%v", name, gotErr, refErr["code"], refErr["name"])
		}
		if !slices.Equal(mapKeys(gotErr), mapKeys(refErr)) {
			t.Fatalf("%s: error keys=%v, want %v", name, mapKeys(gotErr), mapKeys(refErr))
		}
	}
}

func TestJSONContractMatchesBunFixtures(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatalf("chmod dir: %v", err)
	}
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")
	t.Setenv("NO_COLOR", "1")

	cases := []struct {
		name     string
		argv     []string
		stdin    string
		fixture  string
		wantCode app.ExitCode
	}{
		{"version", []string{"--version", "--json"}, "", "bun-json/version.json", app.ExitSuccess},
		{"about", []string{"about", "--json"}, "", "bun-json/about.json", app.ExitSuccess},
		{"config-list", []string{"config", "list", "--json"}, "", "bun-json/config-list.json", app.ExitSuccess},
		{"config-get", []string{"config", "get", "output.format", "--json"}, "", "bun-json/config-get.json", app.ExitSuccess},
		{"config-get-error", []string{"config", "get", "does.not.exist", "--json"}, "", "bun-json/config-get-error.json", app.ExitConfig},
		{"config-set", []string{"config", "set", "output.colors", "false", "--json"}, "", "bun-json/config-set.json", app.ExitSuccess},
		{"config-unset", []string{"config", "unset", "output.colors", "--json"}, "", "bun-json/config-unset.json", app.ExitSuccess},
		{"config-path", []string{"config", "path", "--json"}, "", "bun-json/config-path.json", app.ExitSuccess},
		{"config-schema", []string{"config", "schema", "--json"}, "", "bun-json/config-schema.json", app.ExitSuccess},
		{"credentials-status-empty", []string{"credentials", "status", "--json"}, "", "bun-json/credentials-status-empty.json", app.ExitSuccess},
		{"credentials-set", []string{"credentials", "set", "openai.api_key", "--stdin", "--json"}, "secret-value-123456\n", "bun-json/credentials-set.json", app.ExitSuccess},
		{"credentials-list", []string{"credentials", "list", "--json"}, "", "bun-json/credentials-list.json", app.ExitSuccess},
		{"credentials-get-masked", []string{"credentials", "get", "openai.api_key", "--json"}, "", "bun-json/credentials-get-masked.json", app.ExitSuccess},
		{"credentials-get-reveal", []string{"credentials", "get", "openai.api_key", "--reveal", "--json"}, "", "bun-json/credentials-get-reveal.json", app.ExitSuccess},
		{"credentials-get-missing", []string{"credentials", "get", "missing.key", "--json"}, "", "bun-json/credentials-get-missing.json", app.ExitCredentials},
		{"credentials-remove", []string{"credentials", "remove", "openai.api_key", "--json"}, "", "bun-json/credentials-remove.json", app.ExitSuccess},
		{"credentials-clear", []string{"credentials", "clear", "--yes", "--json"}, "", "bun-json/credentials-clear.json", app.ExitSuccess},
		{"doctor", []string{"doctor", "--json"}, "", "bun-json/doctor.json", app.ExitSuccess},
		{"skill-reference", []string{"skill", "reference", "--json"}, "", "bun-json/skill-reference.json", app.ExitSuccess},
		{"skill-exit-codes", []string{"--skill", "exit-codes", "--json"}, "", "bun-json/skill-exit-codes.json", app.ExitSuccess},
		{"completion-bash", []string{"completion", "bash", "--json"}, "", "bun-json/completion-bash.json", app.ExitSuccess},
		{"usage-error", []string{"about", "--nothing", "--json"}, "", "bun-json/usage-error.json", app.ExitUsage},
		{"tui-no-tty", []string{"tui", "--json"}, "", "bun-json/tui-no-tty.json", app.ExitNoTTY},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, got := runJSON(t, tc.argv, tc.stdin)
			if code != tc.wantCode {
				t.Fatalf("exit code=%d, want %d (got=%v)", code, tc.wantCode, got)
			}
			ref := readFixture(t, tc.fixture)
			assertEnvelopeShape(t, tc.name, got, ref)
		})
	}
}

func TestCrossVaultReadsBunVaultFixture(t *testing.T) {
	vaultDir := t.TempDir()
	for _, name := range []string{"credentials.json", "master.key"} {
		data, err := os.ReadFile(filepath.Join("testdata", "bun-vault", name))
		if err != nil {
			t.Fatalf("read bun-vault/%s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(vaultDir, name), data, 0o600); err != nil {
			t.Fatalf("write temp %s: %v", name, err)
		}
	}

	rawExpected, err := os.ReadFile(filepath.Join("testdata", "bun-vault", "expected.json"))
	if err != nil {
		t.Fatalf("read expected.json: %v", err)
	}
	var expected map[string]string
	if err := json.Unmarshal(rawExpected, &expected); err != nil {
		t.Fatalf("parse expected.json: %v", err)
	}

	t.Setenv(config.HomeVariable(), vaultDir)
	t.Setenv(config.MasterKeyVariable(), "")

	vault, err := config.ReadVault()
	if err != nil {
		t.Fatalf("ReadVault failed on Bun vault fixture: %v", err)
	}
	if len(vault) != len(expected) {
		t.Fatalf("vault len=%d, want %d", len(vault), len(expected))
	}
	for k, want := range expected {
		if got := vault[k]; got != want {
			t.Fatalf("vault[%q] = %q, want %q", k, got, want)
		}
	}
}

func TestGoWrittenVaultEnvelopeAndDeterministicPayload(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatalf("chmod dir: %v", err)
	}
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")

	if err := config.SetCredential("zeta.key", "val-z"); err != nil {
		t.Fatalf("SetCredential zeta: %v", err)
	}
	if err := config.SetCredential("alpha.key", "val-a-acentuação-✓"); err != nil {
		t.Fatalf("SetCredential alpha: %v", err)
	}

	raw, err := os.ReadFile(config.CredentialsPath())
	if err != nil {
		t.Fatalf("read credentials.json: %v", err)
	}
	// Verify envelope field order matches Bun: version, algorithm, iv, tag, data.
	text := string(raw)
	order := []string{`"version"`, `"algorithm"`, `"iv"`, `"tag"`, `"data"`}
	lastIdx := -1
	for _, field := range order {
		idx := strings.Index(text, field)
		if idx <= lastIdx {
			t.Fatalf("envelope field %s out of order in:\n%s", field, text)
		}
		lastIdx = idx
	}

	// Decrypt directly and confirm deterministic sorted JSON payload without HTML escaping.
	var env config.EncryptedEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	key, err := config.GetMasterKey(false, false)
	if err != nil {
		t.Fatalf("GetMasterKey: %v", err)
	}
	plain, err := config.Decrypt(env, key)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	wantPlain := `{"alpha.key":"val-a-acentuação-✓","zeta.key":"val-z"}`
	if plain != wantPlain {
		t.Fatalf("decrypted payload = %q, want %q", plain, wantPlain)
	}
}
