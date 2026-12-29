// End-to-end tests of `server user|token|oauth` in a subprocess.
package commands_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

func TestServerCommandsEndToEnd(t *testing.T) {
	binPath := buildTestBinary(t)
	homeDir := t.TempDir()

	t.Run("user set via stdin, list, change and remove", func(t *testing.T) {
		set := runBin(t, binPath, homeDir, []string{"server", "user", "set", "alice", "--stdin"}, "SenhaForte123\n")
		if set.code != 0 || strings.TrimSpace(set.stdout) != "✓ user created: alice" {
			t.Fatalf("set = code %d stdout %q stderr %q", set.code, set.stdout, set.stderr)
		}
		list := runBin(t, binPath, homeDir, []string{"server", "user", "list", "--json"}, "")
		var listEnv struct {
			Data struct {
				Users []struct {
					Username string `json:"username"`
				} `json:"users"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(list.stdout), &listEnv); err != nil || len(listEnv.Data.Users) != 1 {
			t.Fatalf("list = %s err = %v", list.stdout, err)
		}
		text := runBin(t, binPath, homeDir, []string{"server", "user", "list"}, "")
		if !strings.Contains(text.stdout, "alice") || !strings.Contains(text.stdout, "last login never") {
			t.Fatalf("list text = %q", text.stdout)
		}
		changed := runBin(t, binPath, homeDir, []string{"server", "user", "set", "alice", "--stdin"}, "NovaSenha7890\n")
		if changed.code != 0 || !strings.Contains(changed.stdout, "password changed for alice") {
			t.Fatalf("change = code %d stdout %q", changed.code, changed.stdout)
		}
		removed := runBin(t, binPath, homeDir, []string{"server", "user", "remove", "alice"}, "")
		if removed.code != 0 || !strings.Contains(removed.stdout, "user removed: alice") {
			t.Fatalf("remove = code %d stdout %q", removed.code, removed.stdout)
		}
		missing := runBin(t, binPath, homeDir, []string{"server", "user", "remove", "alice"}, "")
		if missing.code != int(app.ExitNotFound) {
			t.Fatalf("remove missing code = %d", missing.code)
		}
	})

	t.Run("user set --generate shows the password once in text and json", func(t *testing.T) {
		gen := runBin(t, binPath, homeDir, []string{"server", "user", "set", "bob", "--generate"}, "")
		if gen.code != 0 || !strings.Contains(gen.stdout, "user created: bob") || !strings.Contains(gen.stdout, "only time the password is shown") {
			t.Fatalf("generate = code %d stdout %q", gen.code, gen.stdout)
		}
		genJSON := runBin(t, binPath, homeDir, []string{"server", "user", "set", "carol", "--generate", "--json"}, "")
		var env struct {
			Data struct {
				Username string `json:"username"`
				Password string `json:"password"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(genJSON.stdout), &env); err != nil || env.Data.Password == "" || len(env.Data.Password) != 24 {
			t.Fatalf("generate json = %s err = %v", genJSON.stdout, err)
		}
		listed := runBin(t, binPath, homeDir, []string{"server", "user", "list", "--json"}, "")
		if strings.Contains(listed.stdout, env.Data.Password) {
			t.Fatal("user list leaked the generated password")
		}
		bad := runBin(t, binPath, homeDir, []string{"server", "user", "set", "X", "--stdin"}, "SenhaForte123\n")
		if bad.code != int(app.ExitUsage) {
			t.Fatalf("bad username code = %d", bad.code)
		}
		both := runBin(t, binPath, homeDir, []string{"server", "user", "set", "dave", "--generate", "--stdin"}, "")
		if both.code != int(app.ExitUsage) {
			t.Fatalf("generate+stdin code = %d", both.code)
		}
	})

	t.Run("token create list rotate revoke", func(t *testing.T) {
		created := runBin(t, binPath, homeDir, []string{"server", "token", "create", "n8n", "--json"}, "")
		var createdEnv struct {
			Data struct {
				Token string `json:"token"`
				Info  struct {
					ID string `json:"id"`
				} `json:"info"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(created.stdout), &createdEnv); err != nil || createdEnv.Data.Token == "" {
			t.Fatalf("create = %s err = %v", created.stdout, err)
		}
		oldID := createdEnv.Data.Info.ID
		plain := createdEnv.Data.Token
		listed := runBin(t, binPath, homeDir, []string{"server", "token", "list"}, "")
		if strings.Contains(listed.stdout, plain) || !strings.Contains(listed.stdout, oldID) {
			t.Fatalf("list text = %q", listed.stdout)
		}
		rotated := runBin(t, binPath, homeDir, []string{"server", "token", "rotate", oldID, "--json"}, "")
		var rotatedEnv struct {
			Data struct {
				Token    string `json:"token"`
				Replaced string `json:"replaced"`
				Info     struct {
					ID string `json:"id"`
				} `json:"info"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(rotated.stdout), &rotatedEnv); err != nil || rotatedEnv.Data.Replaced != oldID {
			t.Fatalf("rotate = %s err = %v", rotated.stdout, err)
		}
		revoked := runBin(t, binPath, homeDir, []string{"server", "token", "revoke", rotatedEnv.Data.Info.ID}, "")
		if revoked.code != 0 || !strings.Contains(revoked.stdout, "token revoked:") {
			t.Fatalf("revoke = code %d stdout %q", revoked.code, revoked.stdout)
		}
		missing := runBin(t, binPath, homeDir, []string{"server", "token", "revoke", oldID}, "")
		if missing.code != int(app.ExitNotFound) {
			t.Fatalf("revoke missing code = %d", missing.code)
		}
		badScope := runBin(t, binPath, homeDir, []string{"server", "token", "create", "x", "--scope", "bogus"}, "")
		if badScope.code != int(app.ExitUsage) {
			t.Fatalf("bad scope code = %d", badScope.code)
		}
	})

	t.Run("oauth list and reset-auth", func(t *testing.T) {
		empty := runBin(t, binPath, homeDir, []string{"server", "oauth", "list"}, "")
		if empty.code != 0 || !strings.Contains(empty.stdout, "no OAuth clients") {
			t.Fatalf("oauth list = code %d stdout %q", empty.code, empty.stdout)
		}
		missing := runBin(t, binPath, homeDir, []string{"server", "oauth", "revoke", "client_nope"}, "")
		if missing.code != int(app.ExitNotFound) {
			t.Fatalf("oauth revoke missing code = %d", missing.code)
		}
		reset := runBin(t, binPath, homeDir, []string{"server", "reset-auth", "--yes", "--json"}, "")
		if reset.code != 0 || !strings.Contains(reset.stdout, `"reset": true`) {
			t.Fatalf("reset = code %d stdout %q", reset.code, reset.stdout)
		}
		users := runBin(t, binPath, homeDir, []string{"server", "user", "list"}, "")
		if !strings.Contains(users.stdout, "no users yet") {
			t.Fatalf("after reset users = %q", users.stdout)
		}
	})
}
