package server

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

func TestClientAddressUsesLastForwardedForAndBlocksRateLimitBypass(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")
	auth.ResetOAuthMemory()
	t.Cleanup(auth.ResetOAuthMemory)

	if _, err := auth.CreateUser("alice", "valid-password-123"); err != nil {
		t.Fatal(err)
	}
	if _, err := config.WriteSettings(config.Settings{
		"server": map[string]any{"trust_proxy": true},
	}); err != nil {
		t.Fatal(err)
	}

	ctx, err := NewContext(Options{Host: "127.0.0.1", HasHost: true, Port: 4321, HasPort: true})
	if err != nil {
		t.Fatal(err)
	}

	// Unit check on ClientAddress with comma-joined and repeated X-Forwarded-For.
	r := httptest.NewRequest(http.MethodPost, "/api/v1/session", nil)
	r.RemoteAddr = "127.0.0.1:54321"
	r.Header.Add("X-Forwarded-For", "198.51.100.1, 198.51.100.2")
	r.Header.Add("X-Forwarded-For", "203.0.113.10")
	if got := ClientAddress(r, ctx); got != "203.0.113.10" {
		t.Fatalf("ClientAddress = %q, want %q", got, "203.0.113.10")
	}

	// A proxy in a container network is trusted too.
	r.RemoteAddr = "172.18.0.2:40000"
	if got := ClientAddress(r, ctx); got != "203.0.113.10" {
		t.Fatalf("ClientAddress(private proxy) = %q, want %q", got, "203.0.113.10")
	}

	// A caller with a public address must not be trusted.
	r2 := httptest.NewRequest(http.MethodPost, "/api/v1/session", nil)
	r2.RemoteAddr = "198.51.100.99:54321"
	r2.Header.Set("X-Forwarded-For", "203.0.113.10")
	if got := ClientAddress(r2, ctx); got != "198.51.100.99" {
		t.Fatalf("ClientAddress(non-loopback) = %q, want %q", got, "198.51.100.99")
	}

	// End-to-end: rotating spoofed first XFF entry must still hit 429 on login.
	handler, closeBridge, err := NewHandler(ctx, Options{DisableWeb: true, DisableLog: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = closeBridge() }()

	hit429 := false
	for i := 0; i < 12; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/session", strings.NewReader(`{"username":"alice","password":"wrong-password-1"}`))
		req.RemoteAddr = "127.0.0.1:55555"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", ctx.PublicURL())
		req.Header.Set("X-Forwarded-For", fmt.Sprintf("198.51.100.%d, 203.0.113.42", i+1))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			hit429 = true
			break
		}
	}
	if !hit429 {
		t.Fatal("spoofed X-Forwarded-For prefix bypassed login rate limit")
	}
}

func TestConcurrentSetupCreatesOnlyOneUser(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")
	auth.ResetSetupCode()
	t.Cleanup(auth.ResetSetupCode)

	code, err := auth.SetupCode()
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := NewContext(Options{Host: "127.0.0.1", HasHost: true, Port: 4321, HasPort: true})
	if err != nil {
		t.Fatal(err)
	}
	handler, closeBridge, err := NewHandler(ctx, Options{DisableWeb: true, DisableLog: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = closeBridge() }()

	const workers = 8
	var created atomic.Int32
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		i := i
		go func() {
			defer wg.Done()
			<-start
			body := fmt.Sprintf(`{"setupCode":%q,"username":"user%d","password":"valid-password-123"}`, code, i)
			req := httptest.NewRequest(http.MethodPost, "/api/v1/setup", strings.NewReader(body))
			req.RemoteAddr = fmt.Sprintf("127.0.0.%d:5000", i+1)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Origin", ctx.PublicURL())
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code == http.StatusCreated {
				created.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if created.Load() != 1 {
		t.Fatalf("expected exactly 1 setup to succeed with 201, got %d", created.Load())
	}
	users, err := auth.ListUsers()
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 {
		t.Fatalf("expected 1 user in vault, got %d", len(users))
	}
}

func TestRepeatedAuthorizationAndOriginHeadersRejected(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")

	tok, err := auth.CreateApiToken("ci", []auth.Scope{auth.ScopeRead, auth.ScopeAdmin}, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := NewContext(Options{Host: "127.0.0.1", HasHost: true, Port: 4321, HasPort: true})
	if err != nil {
		t.Fatal(err)
	}
	var logBuf bytes.Buffer
	handler, closeBridge, err := NewHandler(ctx, Options{DisableWeb: true, Log: &logBuf})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = closeBridge() }()

	// Repeated Authorization on /api/v1/overview -> 401 with auth=malformed.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/overview", nil)
	req.Header.Add("Authorization", "Bearer "+tok.Token)
	req.Header.Add("Authorization", "Bearer other")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("/api/v1/overview repeated Authorization status=%d, want 401", rec.Code)
	}
	if !strings.Contains(logBuf.String(), "auth=malformed") {
		t.Fatalf("expected auth=malformed in log, got %q", logBuf.String())
	}

	// Repeated Authorization on /mcp -> 401.
	mcpReq := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	mcpReq.Header.Add("Authorization", "Bearer "+tok.Token)
	mcpReq.Header.Add("Authorization", "Bearer other")
	mcpRec := httptest.NewRecorder()
	handler.ServeHTTP(mcpRec, mcpReq)
	if mcpRec.Code != http.StatusUnauthorized {
		t.Fatalf("/mcp repeated Authorization status=%d, want 401", mcpRec.Code)
	}

	// Repeated Origin on OPTIONS -> no Access-Control-Allow-Origin.
	optReq := httptest.NewRequest(http.MethodOptions, "/api/v1/overview", nil)
	optReq.Header.Add("Origin", ctx.PublicURL())
	optReq.Header.Add("Origin", "https://evil.example")
	optRec := httptest.NewRecorder()
	handler.ServeHTTP(optRec, optReq)
	if got := optRec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("OPTIONS with repeated Origin set ACAO=%q", got)
	}

	// Repeated Origin on POST /api/v1/session -> 403.
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/session", strings.NewReader(`{"username":"a","password":"b"}`))
	loginReq.Header.Add("Origin", ctx.PublicURL())
	loginReq.Header.Add("Origin", "https://evil.example")
	loginRec := httptest.NewRecorder()
	handler.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusForbidden {
		t.Fatalf("POST /api/v1/session repeated Origin status=%d, want 403", loginRec.Code)
	}
}

func TestOAuthLargeBodyReturns413(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")
	auth.ResetOAuthMemory()
	t.Cleanup(auth.ResetOAuthMemory)

	ctx, err := NewContext(Options{Host: "127.0.0.1", HasHost: true, Port: 4321, HasPort: true})
	if err != nil {
		t.Fatal(err)
	}
	handler, closeBridge, err := NewHandler(ctx, Options{DisableWeb: true, DisableLog: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = closeBridge() }()

	big := strings.Repeat("a", int(MaxRequestBodyBytes)+128)
	for _, path := range []string{"/oauth/register", "/oauth/token"} {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(big))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Errorf("POST %s with >1MiB body status=%d, want 413", path, rec.Code)
		}
	}
}

func TestAccessLogSanitizesControlChars(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")

	ctx, err := NewContext(Options{Host: "127.0.0.1", HasHost: true, Port: 4321, HasPort: true})
	if err != nil {
		t.Fatal(err)
	}
	var logBuf bytes.Buffer
	handler, closeBridge, err := NewHandler(ctx, Options{DisableWeb: true, Log: &logBuf})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = closeBridge() }()

	req := httptest.NewRequest(http.MethodGet, "/foo%0afake-line", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	lines := strings.Split(strings.TrimSuffix(logBuf.String(), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 log line, got %d: %q", len(lines), logBuf.String())
	}
	if !strings.Contains(lines[0], `\x0a`) {
		t.Fatalf("expected escaped newline in log line, got %q", lines[0])
	}
}

func TestEmbeddedAssetsTraversalAndHeaders(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")

	ctx, err := NewContext(Options{Host: "127.0.0.1", HasHost: true, Port: 4321, HasPort: true})
	if err != nil {
		t.Fatal(err)
	}
	handler, closeBridge, err := NewHandler(ctx, Options{DisableLog: true})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = closeBridge() }()

	// Path traversal under /assets/ must return 404, never file contents.
	req := httptest.NewRequest(http.MethodGet, "/assets/../../etc/passwd", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("traversal status=%d, want 404", rec.Code)
	}

	// Index page must have no-store, DENY framing, and frame-ancestors 'none'.
	idxRec := httptest.NewRecorder()
	handler.ServeHTTP(idxRec, httptest.NewRequest(http.MethodGet, "/oauth/consent", nil))
	if idxRec.Code != http.StatusOK {
		t.Fatalf("consent page status=%d, want 200", idxRec.Code)
	}
	if got := idxRec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if got := idxRec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q, want DENY", got)
	}
	if got := idxRec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'none'") {
		t.Errorf("CSP missing frame-ancestors 'none': %q", got)
	}
}

func TestVaultPermissionsAndGracefulShutdown(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")

	if _, err := auth.CreateUser("alice", "valid-password-123"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{config.CredentialsPath(), config.MasterKeyPath()} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat %s: %v", path, err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("%s permissions = %04o, want 0600", path, perm)
		}
	}

	running, err := Start(Options{Host: "127.0.0.1", HasHost: true, Port: 0, HasPort: true, DisableWeb: true, DisableLog: true})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(running.Ctx.PublicURL() + "/healthz")
	if err != nil {
		_ = running.Stop(nil)
		t.Fatal(err)
	}
	_, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := running.Stop(stopCtx); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
}
