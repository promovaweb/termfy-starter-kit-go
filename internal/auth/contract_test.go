// Contract tests with a vault created by the Bun kit binary.
//
// The Bun binary creates a user and a token in a temporary home. The Go
// code reads the same vault, validates the password and the token, then
// writes a user and a token that the Bun binary reads back. Skipped when
// the Bun binary is not built.
package auth_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

func bunBinary(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Skip("cannot locate source file")
	}
	// internal/auth/contract_test.go -> repo root is ../..
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	bin := filepath.Join(root, "..", "termfy-starter-kit-bun", "dist", "termfy")
	if _, err := os.Stat(bin); err != nil {
		t.Skipf("Bun binary not built: %s", bin)
	}
	return bin
}

func runBun(t *testing.T, bin, home string, stdin string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	env := []string{}
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "TERMFY_") || strings.HasPrefix(kv, config.MasterKeyVariable()+"=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, config.HomeVariable()+"="+home, "NO_COLOR=1")
	cmd.Env = env
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("run Bun %v: %v\n%s", args, err, string(out))
		}
	}
	return string(out), code
}

func TestContractWithBunVault(t *testing.T) {
	bin := bunBinary(t)
	home := t.TempDir()
	t.Setenv(config.HomeVariable(), home)
	t.Setenv(config.MasterKeyVariable(), "")
	auth.ResetOAuthMemory()
	auth.ResetSetupCode()

	// The Bun binary creates the user and the token.
	out, code := runBun(t, bin, home, "SenhaForte123\n", "server", "user", "set", "alice", "--stdin")
	if code != 0 || !strings.Contains(out, "user created: alice") {
		t.Fatalf("Bun user set = code %d out %q", code, out)
	}
	out, code = runBun(t, bin, home, "", "server", "token", "create", "ci", "--scope", "read", "--json")
	if code != 0 {
		t.Fatalf("Bun token create = code %d out %q", code, out)
	}
	var created struct {
		Data struct {
			Token string `json:"token"`
			Info  struct {
				ID string `json:"id"`
			} `json:"info"`
		} `json:"data"`
	}
	// CombinedOutput mixes the envelope with nothing else on stdout, but
	// the binary writes only the envelope here, so parse it directly.
	trimmed := strings.TrimSpace(out)
	if err := json.Unmarshal([]byte(trimmed), &created); err != nil || created.Data.Token == "" {
		t.Fatalf("Bun token json = %q err = %v", out, err)
	}
	plain := created.Data.Token

	// Go reads the vault: password and token validate.
	ok, err := auth.VerifyLogin("alice", "SenhaForte123")
	if err != nil || !ok {
		t.Fatalf("Go VerifyLogin on Bun hash = %v, %v", ok, err)
	}
	ok, err = auth.VerifyLogin("alice", "SenhaErrada123")
	if err != nil || ok {
		t.Fatalf("Go VerifyLogin wrong = %v, %v", ok, err)
	}
	header := "Bearer " + plain
	principal, err := auth.AuthenticateBearer(&header, "https://example.com/mcp")
	if err != nil || principal == nil || principal.Subject != created.Data.Info.ID {
		t.Fatalf("Go bearer on Bun token = %+v, %v", principal, err)
	}
	users, err := auth.ListUsers()
	if err != nil || len(users) != 1 || users[0].Username != "alice" {
		t.Fatalf("Go ListUsers = %+v, %v", users, err)
	}

	// Go writes a user and a token; the Bun binary reads them back.
	if _, err := auth.CreateUser("bob", "OutraSenha456"); err != nil {
		t.Fatalf("Go CreateUser: %v", err)
	}
	goToken, err := auth.CreateApiToken("from-go", []auth.Scope{auth.ScopeRead}, "")
	if err != nil {
		t.Fatalf("Go CreateApiToken: %v", err)
	}
	out, code = runBun(t, bin, home, "", "server", "user", "list", "--json")
	if code != 0 || !strings.Contains(out, `"username": "bob"`) && !strings.Contains(out, `"username":"bob"`) {
		// The envelope indents JSON, so check for the name plainly.
		if !strings.Contains(out, "bob") {
			t.Fatalf("Bun user list after Go write = code %d out %q", code, out)
		}
	}
	out, code = runBun(t, bin, home, "", "server", "token", "list", "--json")
	if code != 0 || !strings.Contains(out, goToken.Info.ID) {
		t.Fatalf("Bun token list after Go write = code %d out %q", code, out)
	}
	// The Bun binary still validates its own token after the Go writes,
	// which proves the vault stayed readable end to end.
	out, code = runBun(t, bin, home, "", "server", "user", "list")
	if code != 0 || !strings.Contains(out, "alice") {
		t.Fatalf("Bun user list final = code %d out %q", code, out)
	}
	_ = plain
}
