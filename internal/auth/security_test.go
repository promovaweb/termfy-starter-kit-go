package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

func TestIsInternalHostSSRF(t *testing.T) {
	internal := []string{
		"",
		"localhost",
		"sub.localhost",
		"host.local",
		"host.internal",
		"127.0.0.1",
		"0.0.0.0",
		"10.0.0.1",
		"100.64.0.1",
		"169.254.169.254",
		"172.16.0.1",
		"192.168.1.1",
		// Alternative IPv4 forms
		"2130706433",
		"0x7f000001",
		"0x7f.0.0.1",
		"0177.0.0.1",
		"0177.0.0.01",
		"127.1",
		"127.0.1",
		"10.1",
		"169.254.43518",
		// IPv6 loopback, ULA, link-local, unspecified, multicast, zones
		"[::]",
		"[::1]",
		"::1",
		"[::1%lo]",
		"[fe80::1%eth0]",
		"[fc00::1]",
		"[fd12:3456::1]",
		"[fe80::1]",
		"[ff02::1]",
		// IPv4-mapped IPv6 (compressed and expanded), SIIT, IPv4-compatible
		"[::ffff:127.0.0.1]",
		"::ffff:127.0.0.1",
		"[0:0:0:0:0:ffff:127.0.0.1]",
		"[0:0:0:0:0:ffff:100.64.0.1]",
		"[0:0:0:0:0:ffff:0.0.0.0]",
		"[::ffff:0:127.0.0.1]",
		"[::127.0.0.1]",
		// NAT64, 6to4, Teredo
		"[64:ff9b::127.0.0.1]",
		"[64:ff9b::7f00:1]",
		"64:ff9b::7f00:1",
		"[64:ff9b:1::a00:1]",
		"[2002:7f00:0001::]",
		"[2001:0000:4136:e378:8000:63bf:3fff:fdd2]",
	}
	for _, host := range internal {
		if !IsInternalHost(host) {
			t.Errorf("IsInternalHost(%q) = false, want true", host)
		}
	}

	public := []string{
		"example.com",
		"chatgpt.com",
		"claude.ai",
		"1.1.1.1",
		"8.8.8.8",
		"[2606:4700:4700::1111]",
		"2606:4700:4700::1111",
	}
	for _, host := range public {
		if IsInternalHost(host) {
			t.Errorf("IsInternalHost(%q) = true, want false", host)
		}
	}
}

func TestCIMDIgnoresProxyEnvAndRefusesRedirect(t *testing.T) {
	var proxyHits atomic.Int32
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		proxyHits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer proxySrv.Close()

	t.Setenv("HTTPS_PROXY", proxySrv.URL)
	t.Setenv("HTTP_PROXY", proxySrv.URL)
	t.Setenv("ALL_PROXY", proxySrv.URL)

	// Target server that redirects to localhost.
	var targetHits atomic.Int32
	targetSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		http.Redirect(w, r, "https://127.0.0.1/secret", http.StatusFound)
	}))
	defer targetSrv.Close()

	resolver := NewCIMDResolver()
	resolver.AllowInternal = true
	resolver.Lookup = nil
	// Use defaultFetch against the TLS server: self-signed cert fails TLS,
	// and crucially the proxy trap must never be contacted.
	_, err := resolver.Resolve(context.Background(), targetSrv.URL+"/client.json")
	if err == nil {
		t.Fatal("expected error fetching self-signed/redirecting CIMD document")
	}
	if proxyHits.Load() != 0 {
		t.Fatalf("CIMD fetch contacted HTTPS_PROXY (%d hits)", proxyHits.Load())
	}

	// Verify 302 redirect response is never followed and is rejected.
	resolver2 := NewCIMDResolver()
	resolver2.Lookup = nil
	resolver2.Fetch = func(_ context.Context, _ string) (CIMDResponse, error) {
		return CIMDResponse{
			Status: http.StatusFound,
			Header: http.Header{"Location": []string{"https://127.0.0.1/secret"}},
		}, nil
	}
	if _, err := resolver2.Resolve(context.Background(), "https://client.example/meta.json"); err == nil {
		t.Fatal("expected redirect response to be rejected")
	}
}

func TestValidAndMatchRedirectURIHardening(t *testing.T) {
	bad := []string{
		"https:///callback",
		"https://",
		"https://user:pass@example.com/callback",
		"http://user:pass@127.0.0.1:8080/callback",
		"https://example.com/cb#frag",
		"https://example.com/cb#",
		"javascript:alert(1)",
	}
	for _, uri := range bad {
		if ValidRedirectURI(uri) {
			t.Errorf("ValidRedirectURI(%q) = true, want false", uri)
		}
	}
	if MatchRedirectURI([]string{"http://127.0.0.1/cb"}, "http://127.0.0.1:9999/cb#") {
		t.Error("MatchRedirectURI accepted trailing '#' on loopback redirect")
	}
	if !MatchRedirectURI([]string{"http://127.0.0.1/cb"}, "http://127.0.0.1:9999/cb") {
		t.Error("MatchRedirectURI rejected valid loopback port change")
	}
}

func TestConsumeSetupCodeConcurrent(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")
	ResetSetupCode()
	t.Cleanup(ResetSetupCode)

	code, err := SetupCode()
	if err != nil {
		t.Fatal(err)
	}

	const workers = 16
	var wins atomic.Int32
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			<-start
			ok, err := ConsumeSetupCode(code)
			if err != nil {
				t.Errorf("ConsumeSetupCode error: %v", err)
				return
			}
			if ok {
				wins.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if wins.Load() != 1 {
		t.Fatalf("expected exactly 1 ConsumeSetupCode winner, got %d", wins.Load())
	}
}

func TestOAuthClientAddressUsesLastForwardedFor(t *testing.T) {
	ResetOAuthMemory()
	t.Cleanup(ResetOAuthMemory)

	ctx := OAuthContext{PublicURL: "https://tools.example.com", TrustProxy: true}
	req := httptest.NewRequest(http.MethodPost, "/oauth/token", nil)
	req.RemoteAddr = "127.0.0.1:43210"
	req.Header.Add("X-Forwarded-For", "198.51.100.1, 198.51.100.2")
	req.Header.Add("X-Forwarded-For", "203.0.113.55")

	if got := oauthClientAddress(req, ctx); got != "203.0.113.55" {
		t.Fatalf("oauthClientAddress = %q, want %q", got, "203.0.113.55")
	}

	// Non-loopback remote address must ignore X-Forwarded-For.
	req2 := httptest.NewRequest(http.MethodPost, "/oauth/token", nil)
	req2.RemoteAddr = "198.51.100.9:5555"
	req2.Header.Set("X-Forwarded-For", "203.0.113.55")
	if got := oauthClientAddress(req2, ctx); got != "198.51.100.9" {
		t.Fatalf("oauthClientAddress(non-loopback) = %q, want %q", got, "198.51.100.9")
	}

	// Rate limit on /oauth/register cannot be bypassed by rotating spoofed prefix.
	routes := OAuthRoutes(ctx)
	got429 := false
	for i := 0; i < 25; i++ {
		r := httptest.NewRequest(http.MethodPost, "/oauth/register", strings.NewReader(`{"redirect_uris":["https://app.example/cb"]}`))
		r.RemoteAddr = "127.0.0.1:50000"
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Forwarded-For", "10.0.0."+string(rune('1'+(i%9)))+", 203.0.113.77")
		rec := httptest.NewRecorder()
		routes(rec, r)
		if rec.Code == http.StatusTooManyRequests {
			got429 = true
			break
		}
	}
	if !got429 {
		t.Fatal("spoofed X-Forwarded-For prefix bypassed /oauth/register rate limit")
	}
}

func TestOAuthSameOriginProxyAndRepeatedOrigin(t *testing.T) {
	ctx := OAuthContext{PublicURL: "http://127.0.0.1:4321", TrustProxy: true}

	// Repeated Origin header must be rejected.
	r := httptest.NewRequest(http.MethodPost, "/oauth/authorize", nil)
	r.Host = "127.0.0.1:4321"
	r.RemoteAddr = "127.0.0.1:50001"
	r.Header.Add("Origin", "http://127.0.0.1:4321")
	r.Header.Add("Origin", "https://evil.example")
	if sameOriginRequest(r, ctx) {
		t.Fatal("sameOriginRequest accepted repeated Origin headers")
	}

	// Behind a loopback HTTPS proxy with TrustProxy, X-Forwarded-Proto: https is honored.
	r2 := httptest.NewRequest(http.MethodPost, "/oauth/authorize", nil)
	r2.Host = "tools.example.com"
	r2.RemoteAddr = "127.0.0.1:50002"
	r2.Header.Set("X-Forwarded-Proto", "http, https")
	r2.Header.Set("Origin", "https://tools.example.com")
	if !sameOriginRequest(r2, ctx) {
		t.Fatal("sameOriginRequest rejected valid Origin behind HTTPS loopback proxy")
	}
}

func TestOAuthCodeSingleUseConcurrent(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")
	ResetOAuthMemory()
	t.Cleanup(ResetOAuthMemory)

	if _, err := CreateUser("alice", "valid-password-123"); err != nil {
		t.Fatal(err)
	}
	verifier := "abcdefghijklmnopqrstuvwxyz0123456789-._~abcde"
	challenge := S256(verifier)
	ctx := OAuthContext{
		PublicURL: "https://tools.example.com",
		SessionUser: func(*http.Request) (string, bool) {
			return "alice", true
		},
	}
	routes := OAuthRoutes(ctx)

	// Register client.
	regReq := httptest.NewRequest(http.MethodPost, "/oauth/register", strings.NewReader(`{"client_name":"Test","redirect_uris":["https://app.example/cb"]}`))
	regReq.Header.Set("Content-Type", "application/json")
	regRec := httptest.NewRecorder()
	routes(regRec, regReq)
	if regRec.Code != 201 {
		t.Fatalf("register status=%d body=%s", regRec.Code, regRec.Body.String())
	}
	clientID := extractJSONField(t, regRec.Body.String(), "client_id")

	// Start authorize.
	authURL := "/oauth/authorize?response_type=code&client_id=" + url.QueryEscape(clientID) +
		"&redirect_uri=" + url.QueryEscape("https://app.example/cb") +
		"&code_challenge=" + url.QueryEscape(challenge) +
		"&code_challenge_method=S256&scope=read"
	authRec := httptest.NewRecorder()
	routes(authRec, httptest.NewRequest(http.MethodGet, authURL, nil))
	if authRec.Code != http.StatusFound {
		t.Fatalf("authorize status=%d", authRec.Code)
	}
	loc, _ := url.Parse(authRec.Header().Get("Location"))
	reqID := loc.Query().Get("request_id")

	// Approve.
	decReq := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(`{"request_id":"`+reqID+`","approve":true,"scopes":["read"]}`))
	decReq.Header.Set("Content-Type", "application/json")
	decReq.Header.Set("Origin", "https://tools.example.com")
	decRec := httptest.NewRecorder()
	routes(decRec, decReq)
	if decRec.Code != 200 {
		t.Fatalf("decision status=%d body=%s", decRec.Code, decRec.Body.String())
	}
	redir := extractJSONField(t, decRec.Body.String(), "redirect")
	redirURL, _ := url.Parse(redir)
	code := redirURL.Query().Get("code")
	if code == "" {
		t.Fatalf("missing code in redirect %q", redir)
	}

	// Race 8 concurrent exchanges for the same code.
	const workers = 8
	var okCount atomic.Int32
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(workers)
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {clientID},
		"redirect_uri":  {"https://app.example/cb"},
		"code_verifier": {verifier},
	}.Encode()
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			<-start
			tr := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(form))
			tr.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			rec := httptest.NewRecorder()
			routes(rec, tr)
			if rec.Code == 200 {
				okCount.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()

	if okCount.Load() != 1 {
		t.Fatalf("expected exactly 1 code exchange to succeed, got %d", okCount.Load())
	}
}

func TestRateLimiterBoundedMemory(t *testing.T) {
	orig := MaxRateLimiterEntries
	MaxRateLimiterEntries = 50
	t.Cleanup(func() { MaxRateLimiterEntries = orig })

	lim := NewRateLimiter(5, 15*time.Minute)
	now := time.Now()
	for i := 0; i < 200; i++ {
		lim.Hit("ip-"+itoa(int64(i)), now.Add(time.Duration(i)*time.Millisecond))
	}
	lim.mu.Lock()
	size := len(lim.hits)
	lim.mu.Unlock()
	if size > MaxRateLimiterEntries {
		t.Fatalf("rate limiter grew to %d entries, max is %d", size, MaxRateLimiterEntries)
	}
}

func extractJSONField(t *testing.T, body, field string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatalf("unmarshal %s: %v", body, err)
	}
	v, ok := m[field].(string)
	if !ok {
		t.Fatalf("field %q not string in %s", field, body)
	}
	return v
}
