// Tests for users, sessions, setup code, API tokens and the rate limiter.
package auth_test

import (
	"strings"
	"testing"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

func setupAuthTest(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")
	auth.ResetOAuthMemory()
	auth.ResetSetupCode()
	return dir
}

func mustCreateUser(t *testing.T, username, password string) {
	t.Helper()
	if _, err := auth.CreateUser(username, password); err != nil {
		t.Fatalf("CreateUser(%s): %v", username, err)
	}
}

func TestGeneratedPasswordAndLogin(t *testing.T) {
	setupAuthTest(t)
	pw1, err := auth.GeneratePassword()
	if err != nil {
		t.Fatalf("GeneratePassword: %v", err)
	}
	pw2, err := auth.GeneratePassword()
	if err != nil {
		t.Fatalf("GeneratePassword: %v", err)
	}
	if len(pw1) != 24 || len(pw2) != 24 || pw1 == pw2 {
		t.Fatalf("generated passwords = %q, %q", pw1, pw2)
	}
	if strings.ContainsAny(pw1, "0Oo1Iil") {
		t.Fatalf("generated password has ambiguous chars: %q", pw1)
	}
	mustCreateUser(t, "alice", pw1)
	ok, err := auth.VerifyLogin("alice", pw1)
	if err != nil || !ok {
		t.Fatalf("VerifyLogin correct = %v, %v", ok, err)
	}
	ok, err = auth.VerifyLogin("alice", pw2)
	if err != nil || ok {
		t.Fatalf("VerifyLogin wrong = %v, %v", ok, err)
	}
	ok, err = auth.VerifyLogin("nobody", pw1)
	if err != nil || ok {
		t.Fatalf("VerifyLogin unknown = %v, %v", ok, err)
	}
}

func TestUserValidationAndSessions(t *testing.T) {
	setupAuthTest(t)
	if _, err := auth.CreateUser("A", "SenhaForte123"); err == nil {
		t.Fatal("short username should fail")
	} else if app.AsError(err) == nil || app.AsError(err).Code != app.ExitUsage {
		t.Fatalf("username error code = %v", err)
	}
	if _, err := auth.CreateUser("alice", "curta"); err == nil {
		t.Fatal("short password should fail")
	}
	mustCreateUser(t, "Alice", "SenhaForte123")
	if _, err := auth.CreateUser("alice", "OutraSenha456"); err == nil {
		t.Fatal("duplicate user should fail")
	}
	cookie, err := auth.CreateSession("alice")
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	user, err := auth.ReadSession(cookie)
	if err != nil || user != "alice" {
		t.Fatalf("ReadSession = %q, %v", user, err)
	}
	if user, err := auth.ReadSession(cookie + "x"); err != nil || user != "" {
		t.Fatalf("tampered session = %q, %v", user, err)
	}
	if user, err := auth.ReadSession("lixo"); err != nil || user != "" {
		t.Fatalf("garbage session = %q, %v", user, err)
	}
	// Changing the password ends open sessions.
	if err := auth.SetPassword("alice", "NovaSenha7890"); err != nil {
		t.Fatalf("SetPassword: %v", err)
	}
	if user, err := auth.ReadSession(cookie); err != nil || user != "" {
		t.Fatalf("old session after password change = %q, %v", user, err)
	}
	ok, err := auth.VerifyLogin("alice", "NovaSenha7890")
	if err != nil || !ok {
		t.Fatalf("VerifyLogin new password = %v, %v", ok, err)
	}
	if err := auth.SetPassword("ghost", "NovaSenha7890"); err == nil || app.AsError(err).Code != app.ExitNotFound {
		t.Fatalf("SetPassword ghost = %v", err)
	}
	removed, err := auth.RemoveUser("alice")
	if err != nil || !removed {
		t.Fatalf("RemoveUser = %v, %v", removed, err)
	}
	removed, err = auth.RemoveUser("alice")
	if err != nil || removed {
		t.Fatalf("RemoveUser twice = %v, %v", removed, err)
	}
}

func TestSetupCodeOnce(t *testing.T) {
	setupAuthTest(t)
	code, err := auth.SetupCode()
	if err != nil || len(code) != 10 {
		t.Fatalf("SetupCode = %q, %v", code, err)
	}
	again, err := auth.SetupCode()
	if err != nil || again != code {
		t.Fatalf("SetupCode stable = %q, %v", again, err)
	}
	ok, err := auth.ConsumeSetupCode("codigo-errado")
	if err != nil || ok {
		t.Fatalf("ConsumeSetupCode wrong = %v, %v", ok, err)
	}
	ok, err = auth.ConsumeSetupCode(strings.ToLower(code))
	if err != nil || !ok {
		t.Fatalf("ConsumeSetupCode right = %v, %v", ok, err)
	}
	ok, err = auth.ConsumeSetupCode(code)
	if err != nil || ok {
		t.Fatalf("ConsumeSetupCode twice = %v, %v", ok, err)
	}
	// After a user exists, a fresh code no longer validates.
	auth.ResetSetupCode()
	mustCreateUser(t, "alice", "SenhaForte123")
	fresh, err := auth.SetupCode()
	if err != nil {
		t.Fatalf("SetupCode fresh: %v", err)
	}
	ok, err = auth.ConsumeSetupCode(fresh)
	if err != nil || ok {
		t.Fatalf("ConsumeSetupCode with users = %v, %v", ok, err)
	}
}

func TestApiTokenLifecycle(t *testing.T) {
	setupAuthTest(t)
	created, err := auth.CreateApiToken("ci", []auth.Scope{auth.ScopeRead, auth.ScopeWrite}, "")
	if err != nil {
		t.Fatalf("CreateApiToken: %v", err)
	}
	binPrefix := strings.ToLower(app.GetManifest().Bin) + "_"
	if !strings.HasPrefix(created.Token, binPrefix) || len(created.Token) != len(binPrefix)+32 {
		t.Fatalf("token shape = %q", created.Token)
	}
	if created.Info.Prefix != created.Token[:len(binPrefix)+4] {
		t.Fatalf("prefix = %q", created.Info.Prefix)
	}
	// The vault holds only the hash, never the plain token.
	vault, err := config.ReadVault()
	if err != nil {
		t.Fatalf("ReadVault: %v", err)
	}
	for _, v := range vault {
		if strings.Contains(v, created.Token) {
			t.Fatal("vault contains the plain token")
		}
	}
	header := "Bearer " + created.Token
	principal, err := auth.AuthenticateBearer(&header, "https://example.com/mcp")
	if err != nil || principal == nil || principal.Subject != created.Info.ID {
		t.Fatalf("AuthenticateBearer = %+v, %v", principal, err)
	}
	// Rotation keeps name and scopes, rejects the old value.
	rotated, err := auth.RotateApiToken(created.Info.ID, "", false)
	if err != nil {
		t.Fatalf("RotateApiToken: %v", err)
	}
	if rotated.Replaced != created.Info.ID || rotated.Info.Name != "ci" || rotated.Token == created.Token {
		t.Fatalf("rotated = %+v", rotated)
	}
	oldRes, err := auth.CheckBearer(&header, "https://example.com/mcp")
	if err != nil || oldRes.Principal != nil || oldRes.Reason != auth.ReasonUnknown {
		t.Fatalf("old token check = %+v, %v", oldRes, err)
	}
	// Expiry modes: keep, clear with override, set with override, past fails.
	exp, err := auth.CreateApiToken("temp", []auth.Scope{auth.ScopeRead},
		auth.FormatISO(time.Now().Add(10*24*time.Hour)))
	if err != nil {
		t.Fatalf("CreateApiToken exp: %v", err)
	}
	kept, err := auth.RotateApiToken(exp.Info.ID, "", false)
	if err != nil || kept.Info.ExpiresAt == nil {
		t.Fatalf("kept expiry = %+v, %v", kept, err)
	}
	cleared, err := auth.RotateApiToken(kept.Info.ID, "", true)
	if err != nil || cleared.Info.ExpiresAt != nil {
		t.Fatalf("cleared expiry = %+v, %v", cleared, err)
	}
	future := auth.FormatISO(time.Now().Add(30 * 24 * time.Hour))
	updated, err := auth.RotateApiToken(cleared.Info.ID, future, true)
	if err != nil || updated.Info.ExpiresAt == nil || *updated.Info.ExpiresAt != future {
		t.Fatalf("updated expiry = %+v, %v", updated, err)
	}
	if _, err := auth.RotateApiToken(updated.Info.ID, auth.FormatISO(time.Now().Add(-time.Minute)), true); err == nil {
		t.Fatal("past expiry should fail")
	}
	if _, err := auth.RotateApiToken("tok_doesnotexist", "", false); err == nil || app.AsError(err).Code != app.ExitNotFound {
		t.Fatalf("rotate missing = %v", err)
	}
	// Expired token reports expired; revoked reports unknown.
	stale, err := auth.CreateApiToken("stale", []auth.Scope{auth.ScopeRead},
		auth.FormatISO(time.Now().Add(time.Minute)))
	if err != nil {
		t.Fatalf("CreateApiToken stale: %v", err)
	}
	if err := auth.MutateAuth(func(s *auth.AuthState) (bool, error) {
		for i := range s.Tokens {
			if s.Tokens[i].ID == stale.Info.ID {
				past := auth.FormatISO(time.Now().Add(-time.Second))
				s.Tokens[i].ExpiresAt = &past
			}
		}
		return true, nil
	}); err != nil {
		t.Fatalf("expire token: %v", err)
	}
	staleHeader := "Bearer " + stale.Token
	res, err := auth.CheckBearer(&staleHeader, "https://example.com/mcp")
	if err != nil || res.Reason != auth.ReasonExpired {
		t.Fatalf("expired check = %+v, %v", res, err)
	}
	removed, err := auth.RevokeApiToken(rotated.Info.ID)
	if err != nil || !removed {
		t.Fatalf("RevokeApiToken = %v, %v", removed, err)
	}
}

func TestBearerReasonsAndScopes(t *testing.T) {
	setupAuthTest(t)
	res, err := auth.CheckBearer(nil, "https://example.com/mcp")
	if err != nil || res.Reason != auth.ReasonMissing {
		t.Fatalf("missing = %+v, %v", res, err)
	}
	basic := "Basic dXNlcjpzZWNyZXQ="
	res, err = auth.CheckBearer(&basic, "https://example.com/mcp")
	if err != nil || res.Reason != auth.ReasonMalformed {
		t.Fatalf("malformed = %+v, %v", res, err)
	}
	unknown := "Bearer termfy_AbCdEfGhIjKlMnOpQrStUvWxYz012345"
	res, err = auth.CheckBearer(&unknown, "https://example.com/mcp")
	if err != nil || res.Reason != auth.ReasonUnknown {
		t.Fatalf("unknown = %+v, %v", res, err)
	}
	if auth.HasScope(&auth.Principal{Scopes: []auth.Scope{auth.ScopeRead}}, auth.ScopeWrite) {
		t.Fatal("read should not imply write")
	}
	if !auth.HasScope(&auth.Principal{Scopes: []auth.Scope{auth.ScopeAdmin}}, auth.ScopeRead) {
		t.Fatal("admin should imply read")
	}
	if _, err := auth.NormalizeScopes([]string{"read", "bogus"}); err == nil {
		t.Fatal("unknown scope should fail")
	}
}

func TestRateLimiterWindow(t *testing.T) {
	lim := auth.NewRateLimiter(3, time.Minute)
	now := time.Now()
	for i := 0; i < 3; i++ {
		if wait := lim.Hit("k", now); wait != 0 {
			t.Fatalf("hit %d wait = %d", i, wait)
		}
	}
	if wait := lim.Hit("k", now); wait <= 0 {
		t.Fatalf("over-limit wait = %d", wait)
	}
	lim.Reset("k")
	if wait := lim.Hit("k", now); wait != 0 {
		t.Fatalf("after reset wait = %d", wait)
	}
	if wait := lim.Hit("k", now.Add(2*time.Minute)); wait != 0 {
		t.Fatalf("after window wait = %d", wait)
	}
}

func TestVaultByteFormat(t *testing.T) {
	setupAuthTest(t)
	mustCreateUser(t, "alice", "SenhaForte123")
	vault, err := config.ReadVault()
	if err != nil {
		t.Fatalf("ReadVault: %v", err)
	}
	rawUsers, ok := vault["@auth/users"]
	if !ok {
		t.Fatal("missing @auth/users entry")
	}
	for _, field := range []string{"\"username\"", "\"passwordHash\"", "\"createdAt\"", "\"lastLoginAt\""} {
		if !strings.Contains(rawUsers, field) {
			t.Fatalf("users entry missing %s: %s", field, rawUsers)
		}
	}
	if !strings.Contains(rawUsers, "$argon2id$v=19$m=65536,t=2,p=1$") {
		t.Fatalf("password hash format drifted: %s", rawUsers)
	}
	if strings.Contains(rawUsers, "SenhaForte123") {
		t.Fatal("vault contains the plain password")
	}
	summary, err := auth.AuthSummaryOf()
	if err != nil || !summary.NeedsSetup == false || summary.Users != 1 {
		t.Fatalf("summary = %+v, %v", summary, err)
	}
}
