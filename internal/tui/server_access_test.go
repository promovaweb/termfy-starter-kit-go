// Tests for the Server and Access tabs of the TUI.
//
// Exercises every action against a real temporary vault (TERMFY_HOME) and
// checks the vault after each operation: users, passwords (generated and
// typed), API tokens (all validity choices, rotate, revoke), OAuth
// connections (disconnect), last-user warnings, cancelled dialogs, error
// handling, secret dialog isolation, async non-blocking progress, ANSI-only
// colors, Tab/Shift+Tab navigation and all four reference sizes.
package tui_test

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/server"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui/screens"
)

// vaultBytes returns the raw bytes of credentials.json to prove a cancelled
// dialog wrote nothing.
func vaultBytes(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(config.CredentialsPath())
	if err != nil {
		if os.IsNotExist(err) {
			return ""
		}
		t.Fatal(err)
	}
	return string(b)
}

// registerTestOAuthClient registers an OAuth client via the real DCR endpoint.
func registerTestOAuthClient(t *testing.T, name string) {
	t.Helper()
	routes := auth.OAuthRoutes(auth.OAuthContext{
		PublicURLFunc: func() string { return "https://mcp.example.com" },
		SessionUser:   func(*http.Request) (string, bool) { return "", false },
		ClientAddress: func(*http.Request) string { return "127.0.0.1" },
	})
	body, _ := json.Marshal(map[string]any{
		"client_name":   name,
		"redirect_uris": []string{"https://claude.ai/api/mcp/auth_callback"},
	})
	req := httptest.NewRequest(http.MethodPost, "https://mcp.example.com/oauth/register", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	if !routes(rec, req) || rec.Code != http.StatusCreated {
		t.Fatalf("DCR failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestServerTabAndActions(t *testing.T) {
	setupHome(t)

	// Tab order: access immediately follows server, and Server omits t/x/o.
	s := screens.NewServer()
	keys := map[string]bool{}
	for _, a := range s.Actions() {
		for _, k := range a.Keys {
			keys[k] = true
		}
	}
	for _, forbidden := range []string{"t", "x", "o"} {
		if keys[forbidden] {
			t.Fatalf("Server tab must not declare key %q", forbidden)
		}
	}
	if !keys["a"] || !keys["u"] || !keys["r"] || !keys["c"] {
		t.Fatalf("Server tab missing expected keys: %v", keys)
	}
	serverIdx, accessIdx := -1, -1
	for i, id := range screens.IDs {
		if id == "server" {
			serverIdx = i
		}
		if id == "access" {
			accessIdx = i
		}
	}
	if serverIdx < 0 || accessIdx != serverIdx+1 {
		t.Fatalf("access must immediately follow server in screens.IDs: %v", screens.IDs)
	}

	hs := newHarness(t, 120, 32, harnessOptions{tab: "server"})
	hs.checkGeometry(120, 32)
	hs.mustContain("stopped", "manage access", "CHATGPT AND CLAUDE.AI")
	hs.mustNotContain("new token")

	// Copy MCP URL.
	hs.key("c")
	if len(hs.clipboard) != 1 || !strings.HasSuffix(hs.clipboard[0], "/mcp") {
		t.Fatalf("c must copy MCP URL, got %v", hs.clipboard)
	}

	// Edit public URL: rejects invalid URL, saves valid HTTPS URL, clears on empty.
	hs.key("u")
	hs.mustContain("Public URL")
	hs.typeText("not-a-url")
	hs.key("enter")
	if !hs.m.ModalOpen() {
		t.Fatal("invalid public URL must keep the dialog open")
	}
	hs.key("ctrl+u")
	hs.typeText("https://mcp.example.com")
	hs.key("enter")
	hs.mustContain("Public URL saved", "https://mcp.example.com/mcp")
	if v, _ := readSetting(t, "server.public_url"); v != "https://mcp.example.com" {
		t.Fatalf("server.public_url not saved: %v", v)
	}

	// Clear public URL.
	hs.key("u", "ctrl+u", "enter")
	hs.mustContain("Public URL cleared")
	if v, _ := readSetting(t, "server.public_url"); v != "" {
		t.Fatalf("server.public_url not cleared: %v", v)
	}

	// Re-probe announces stopped.
	hs.key("r")
	hs.mustContain("Server is stopped")

	// Live server on port 0: probe reports running.
	running, err := server.Start(server.Options{
		Host:       "127.0.0.1",
		HasHost:    true,
		Port:       0,
		HasPort:    true,
		DisableWeb: true,
		DisableLog: true,
	})
	if err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer func() { _ = running.Stop(context.Background()) }()

	settings, err := config.ReadSettings()
	if err != nil {
		t.Fatal(err)
	}
	config.SetPath(settings, "server.port", running.Ctx.Port())
	if _, err := config.WriteSettings(settings); err != nil {
		t.Fatal(err)
	}
	hs.key("r")
	hs.mustContain("Server is running", "running")

	// Pressing a opens the Access tab.
	hs.key("a")
	hs.mustContain("Users", "API tokens", "Connections")
}

func TestServerAsyncProbeDoesNotBlockKeyboard(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 120, 32, harnessOptions{tab: "server"})
	hs.hold = true
	hs.key("r")
	hs.mustContain("checking")
	// Keyboard stays responsive while /healthz is in flight.
	hs.key("1")
	hs.mustContain("Environment")
	hs.release()
}

func TestAccessUserCreateGeneratedAndTyped(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 120, 32, harnessOptions{tab: "access"})
	hs.mustContain("No users yet")

	// 1. Create user with generated password (shown only in secret dialog).
	hs.key("a")
	hs.mustContain("New user")
	hs.typeText("alice")
	hs.key("enter")
	hs.mustContain("Password for alice", "Generate a strong password", "Type a password")
	hs.key("enter") // choose "Generate a strong password"

	// Secret dialog is open with value hidden behind bullets.
	hs.mustContain("Password for alice", "It is not shown again", "••••")
	hs.key("c")
	if len(hs.clipboard) != 1 {
		t.Fatalf("expected generated password in clipboard, got %v", hs.clipboard)
	}
	password := hs.clipboard[0]
	if len(password) != auth.GeneratedPasswordLength {
		t.Fatalf("generated password length=%d, want %d", len(password), auth.GeneratedPasswordLength)
	}
	hs.mustNotContain(password)
	hs.key("v")
	hs.mustContain(password, "Hide")
	hs.key("esc")
	hs.mustNotContain(password)
	hs.mustContain("alice")

	users, err := auth.ListUsers()
	if err != nil || len(users) != 1 || users[0].Username != "alice" {
		t.Fatalf("unexpected users in vault: %v %v", users, err)
	}
	if ok, err := auth.VerifyLogin("alice", password); err != nil || !ok {
		t.Fatalf("generated password does not verify: ok=%v err=%v", ok, err)
	}

	// 2. Create user with typed password: rejects mismatch without touching vault.
	before := vaultBytes(t)
	hs.key("a")
	hs.typeText("bob")
	hs.key("enter")
	hs.key("down", "enter") // "Type a password"
	hs.typeText("short")
	hs.key("enter")
	if !hs.m.ModalOpen() {
		t.Fatal("short password must keep dialog open")
	}
	hs.key("ctrl+u")
	hs.typeText("first-password-123")
	hs.mustNotContain("first-password-123")
	hs.key("enter")
	hs.typeText("other-password-456")
	hs.key("enter")
	hs.mustContain("The passwords do not match.")
	hs.key("esc")
	if vaultBytes(t) != before {
		t.Fatal("cancelled mismatch must not change the vault")
	}

	// 3. Matching typed password creates bob without opening secret dialog.
	hs.key("a")
	hs.typeText("bob")
	hs.key("enter")
	hs.key("down", "enter")
	hs.typeText("typed-password-123")
	hs.key("enter")
	hs.typeText("typed-password-123")
	hs.key("enter")
	if hs.m.ModalOpen() {
		t.Fatal("typed password must not open the secret dialog")
	}
	hs.mustNotContain("typed-password-123")
	if ok, err := auth.VerifyLogin("bob", "typed-password-123"); err != nil || !ok {
		t.Fatalf("typed password does not verify: ok=%v err=%v", ok, err)
	}
}

func TestAccessChangePasswordAndRemoveLastUser(t *testing.T) {
	setupHome(t)
	if _, err := auth.CreateUser("alice", "initial-password-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateUser("bob", "initial-password-2"); err != nil {
		t.Fatal(err)
	}
	hs := newHarness(t, 120, 32, harnessOptions{tab: "access"})

	// Change password of alice with generated password.
	hs.key("p", "enter")
	hs.mustContain("Password for alice", "It is not shown again")
	hs.key("c")
	generated := hs.clipboard[len(hs.clipboard)-1]
	hs.key("esc")
	if ok, _ := auth.VerifyLogin("alice", generated); !ok {
		t.Fatal("generated password change did not persist")
	}
	if ok, _ := auth.VerifyLogin("alice", "initial-password-1"); ok {
		t.Fatal("old password must stop working")
	}

	// Change password of alice with typed password.
	hs.key("p", "down", "enter")
	hs.typeText("second-password-22")
	hs.key("enter")
	hs.typeText("second-password-22")
	hs.key("enter")
	if ok, _ := auth.VerifyLogin("alice", "second-password-22"); !ok {
		t.Fatal("typed password change did not persist")
	}

	// Remove first user (not last): normal confirmation.
	hs.key("d")
	hs.mustContain("Remove user")
	hs.mustNotContain("setup code")
	hs.key("y")
	users, _ := auth.ListUsers()
	if len(users) != 1 {
		t.Fatalf("expected 1 remaining user, got %d", len(users))
	}

	// Remove last user: special warning mentioning setup code.
	hs.key("d")
	hs.mustContain("Remove the last user", "setup code")
	hs.key("y")
	hs.mustContain("first access")
	users, _ = auth.ListUsers()
	if len(users) != 0 {
		t.Fatalf("expected 0 remaining users, got %d", len(users))
	}
}

func TestAccessLastUserWarningFollowsVaultWhileDialogOpen(t *testing.T) {
	setupHome(t)
	if _, err := auth.CreateUser("bob", "initial-password-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateUser("carol", "initial-password-2"); err != nil {
		t.Fatal(err)
	}
	hs := newHarness(t, 120, 32, harnessOptions{tab: "access"})

	// Open remove dialog for bob while carol still exists.
	hs.key("d")
	hs.mustContain("Remove user")
	// Another process removes carol while the dialog is open.
	if _, err := auth.RemoveUser("carol"); err != nil {
		t.Fatal(err)
	}
	// Confirming now triggers the second "Remove the last user" warning.
	hs.key("y")
	hs.mustContain("Remove the last user", "setup code")
	// Declining keeps bob.
	hs.key("n")
	users, _ := auth.ListUsers()
	if len(users) != 1 || users[0].Username != "bob" {
		t.Fatalf("declining last-user warning must keep bob, got %v", users)
	}
}

func TestAccessConfirmedActionAppliesToDialogTarget(t *testing.T) {
	setupHome(t)
	if _, err := auth.CreateUser("alice", "initial-password-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateUser("bob", "initial-password-2"); err != nil {
		t.Fatal(err)
	}
	hs := newHarness(t, 120, 32, harnessOptions{tab: "access"})
	hs.key("d")
	hs.mustContain(`"alice"`)
	// Another process adds aaron while the dialog is open.
	if _, err := auth.CreateUser("aaron", "initial-password-3"); err != nil {
		t.Fatal(err)
	}
	hs.key("y")
	users, _ := auth.ListUsers()
	names := []string{}
	for _, u := range users {
		names = append(names, u.Username)
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "aaron,bob" {
		t.Fatalf("expected aaron,bob remaining, got %v", names)
	}
}

func TestAccessTokensValidityRotateAndRevoke(t *testing.T) {
	for i, choice := range screens.TokenValidity {
		t.Run(choice.Label, func(t *testing.T) {
			setupHome(t)
			hs := newHarness(t, 120, 32, harnessOptions{tab: "access"})
			hs.key("t", "a")
			hs.mustContain("New API token")
			hs.typeText("n8n")
			hs.key("enter")
			hs.mustContain("Permissions")
			hs.key("down", "enter") // read only
			hs.mustContain("Validity")
			for step := 0; step < i; step++ {
				hs.key("down")
			}
			hs.key("enter")

			hs.mustContain("Token n8n", "••••", "It is not shown again")
			hs.key("c")
			tokenVal := hs.clipboard[len(hs.clipboard)-1]
			hs.mustNotContain(tokenVal)
			hs.key("esc")
			hs.mustNotContain(tokenVal)

			tokens, err := auth.ListApiTokens()
			if err != nil || len(tokens) != 1 {
				t.Fatalf("expected 1 token, got %v %v", tokens, err)
			}
			tk := tokens[0]
			if tk.Name != "n8n" || len(tk.Scopes) != 1 || tk.Scopes[0] != auth.ScopeRead {
				t.Fatalf("unexpected token: %+v", tk)
			}
			if !strings.HasPrefix(tokenVal, tk.Prefix) {
				t.Fatalf("token value %q does not match prefix %q", tokenVal, tk.Prefix)
			}
			if choice.Days == 0 {
				if tk.ExpiresAt != nil {
					t.Fatalf("expected nil ExpiresAt, got %q", *tk.ExpiresAt)
				}
			} else {
				if tk.ExpiresAt == nil {
					t.Fatal("expected non-nil ExpiresAt")
				}
				days := int(math.Round(time.Until(auth.ParseISO(*tk.ExpiresAt)).Hours() / 24))
				if days != choice.Days {
					t.Fatalf("expires in %d days, want %d", days, choice.Days)
				}
			}
		})
	}

	// Rotate and revoke.
	t.Run("rotate-and-revoke", func(t *testing.T) {
		setupHome(t)
		created, err := auth.CreateApiToken("ci", []auth.Scope{auth.ScopeRead, auth.ScopeWrite}, "")
		if err != nil {
			t.Fatal(err)
		}
		hs := newHarness(t, 120, 32, harnessOptions{tab: "access"})
		hs.key("o")
		hs.mustContain("Rotate token")
		hs.key("y")
		hs.mustContain("Token ci", "••••")
		hs.key("c")
		rotatedVal := hs.clipboard[len(hs.clipboard)-1]
		if rotatedVal == created.Token {
			t.Fatal("rotated token must have a new value")
		}
		hs.key("esc")
		tokens, _ := auth.ListApiTokens()
		if len(tokens) != 1 || tokens[0].ID == created.Info.ID {
			t.Fatalf("expected rotated token with new ID, got %+v", tokens)
		}

		hs.key("t", "d")
		hs.mustContain("Revoke token")
		hs.key("y")
		tokens, _ = auth.ListApiTokens()
		if len(tokens) != 0 {
			t.Fatalf("expected 0 tokens after revoke, got %d", len(tokens))
		}
	})
}

func TestAccessDisconnectOAuthClient(t *testing.T) {
	setupHome(t)
	registerTestOAuthClient(t, "claude.ai")
	hs := newHarness(t, 120, 32, harnessOptions{tab: "access"})
	hs.mustContain("claude.ai")
	hs.key("c", "d")
	hs.mustContain("Disconnect", "y Disconnect")
	hs.key("y")
	clients, err := auth.ListOAuthClients()
	if err != nil || len(clients) != 0 {
		t.Fatalf("expected 0 OAuth clients after disconnect, got %v %v", clients, err)
	}
}

func TestAccessCancelLeavesVaultUntouched(t *testing.T) {
	setupHome(t)
	if _, err := auth.CreateUser("alice", "initial-password-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateApiToken("ci", []auth.Scope{auth.ScopeRead}, ""); err != nil {
		t.Fatal(err)
	}
	registerTestOAuthClient(t, "ChatGPT")
	hs := newHarness(t, 120, 32, harnessOptions{tab: "access"})
	before := vaultBytes(t)

	hs.key("u", "a", "esc")
	hs.key("u", "p", "esc")
	hs.key("u", "d", "esc")
	hs.key("t", "a", "esc")
	hs.key("t", "o", "esc")
	hs.key("t", "d", "n")
	hs.key("c", "d", "esc")

	if vaultBytes(t) != before {
		t.Fatal("cancelling dialogs must leave the vault untouched")
	}
}

func TestAccessCorruptedVaultWriteShowsErrorToast(t *testing.T) {
	setupHome(t)
	if _, err := auth.CreateUser("alice", "initial-password-1"); err != nil {
		t.Fatal(err)
	}
	hs := newHarness(t, 120, 32, harnessOptions{tab: "access"})
	if err := os.WriteFile(config.CredentialsPath(), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	hs.key("t", "a")
	hs.typeText("n8n")
	hs.key("enter", "enter", "enter")
	if hs.m.ModalOpen() {
		t.Fatal("failed vault write must not open the secret dialog")
	}
	hs.mustContain("Creating the token failed")
}

func TestAccessAsyncWorkShowsProgressWithoutBlockingKeyboard(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 120, 32, harnessOptions{tab: "access"})
	hs.key("a")
	hs.typeText("alice")
	hs.key("enter")
	hs.hold = true
	hs.key("enter") // kicks off async CreateUser (argon2id)
	hs.mustContain(`Creating user "alice"`)
	// Keyboard stays responsive while argon2id runs.
	hs.key("?")
	hs.mustContain("Keys")
	hs.key("esc")
	hs.release()
	hs.mustContain("Password for alice", "It is not shown again")
	hs.key("esc")
}

func TestAccessTabNavigationAndSizes(t *testing.T) {
	setupHome(t)
	if _, err := auth.CreateUser("alice", "initial-password-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CreateApiToken("ci", []auth.Scope{auth.ScopeRead}, ""); err != nil {
		t.Fatal(err)
	}
	registerTestOAuthClient(t, "ChatGPT")

	// Strips layout: Tab walks all panels and focusing a tokens button makes `d` revoke.
	hs := newHarness(t, 120, 32, harnessOptions{tab: "access"})
	ring := hs.m.FocusRing()
	for _, want := range []string{"access.users.table", "access.users.password", "access.clients.disconnect", "access.tokens.rotate", "access.tokens.revoke"} {
		found := false
		for _, id := range ring {
			if id == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("focus ring missing %q: %v", want, ring)
		}
	}
	for hs.m.FocusID() != "access.tokens.revoke" {
		hs.key("tab")
	}
	hs.key("d")
	hs.mustContain("Revoke token")
	hs.key("esc")

	// Compact/short layouts: panel chips switch on Enter, and Tab walks each panel's controls.
	for _, sz := range [][2]int{{60, 16}, {80, 24}} {
		hs := newHarness(t, sz[0], sz[1], harnessOptions{tab: "access"})
		hs.checkGeometry(sz[0], sz[1])
		for _, chip := range []struct {
			id      string
			control string
		}{
			{"access.chip.users", "access.users.password"},
			{"access.chip.tokens", "access.tokens.rotate"},
			{"access.chip.clients", "access.clients.disconnect"},
		} {
			for i := 0; i < 40 && hs.m.FocusID() != chip.id; i++ {
				hs.key("tab")
			}
			if hs.m.FocusID() != chip.id {
				t.Fatalf("%dx%d: could not Tab to %s", sz[0], sz[1], chip.id)
			}
			hs.key("enter")
			found := false
			for _, id := range hs.m.FocusRing() {
				if id == chip.control {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("%dx%d: after Enter on %s, focus ring missing %s: %v", sz[0], sz[1], chip.id, chip.control, hs.m.FocusRing())
			}
		}
	}

	// All 4 reference sizes for both Server and Access use only 16 ANSI slots / defaults.
	for _, tab := range []string{"server", "access"} {
		for _, sz := range sizes {
			t.Run(tab+"-"+strconv.Itoa(sz[0])+"x"+strconv.Itoa(sz[1]), func(t *testing.T) {
				hs := newHarness(t, sz[0], sz[1], harnessOptions{tab: tab})
				hs.checkGeometry(sz[0], sz[1])
				out := hs.canvas.Render()
				if regexp.MustCompile(`\x1b\[[0-9;]*(38|48);(2|5);`).MatchString(out) {
					t.Fatal("frames must use only the 16 ANSI slots and the defaults")
				}
				for y := 0; y < sz[1]; y++ {
					for x := 0; x < sz[0]; x++ {
						cell := hs.canvas.CellAt(x, y)
						if cell.Style.FG < tui.DefaultColor || cell.Style.FG > 15 || cell.Style.BG < tui.DefaultColor || cell.Style.BG > 15 {
							t.Fatalf("cell %d,%d uses a color outside the 16 ANSI slots", x, y)
						}
					}
				}
			})
		}
	}
}

// TestAccessNewTokenSurvivesLeavingTheTab leaves the tab while the token is
// being written: the value must still be shown once and the tab must stay usable.
func TestAccessNewTokenSurvivesLeavingTheTab(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 120, 32, harnessOptions{tab: "access"})
	hs.key("t", "a")
	hs.typeText("ci")
	hs.key("enter", "enter")
	hs.hold = true
	hs.key("enter")
	hs.key("1")
	hs.release()
	tokens, err := auth.ListApiTokens()
	if err != nil || len(tokens) != 1 {
		t.Fatalf("tokens = %v, %v", tokens, err)
	}
	if !hs.m.ModalOpen() {
		t.Fatalf("the new token was never shown:\n%s", hs.text())
	}
	hs.mustContain("Token ci")
	hs.key("esc", tabKey(t, "access"))
	hs.mustNotContain("Creating token")
	hs.mustContain("ci")
}
