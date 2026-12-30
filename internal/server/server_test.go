// End-to-end HTTP server tests matching tests/server.test.ts from the Bun kit,
// plus body size limit, rate limits, pending OAuth request cap and loopback-only
// X-Forwarded-For checks. Uses httptest with an isolated TERMFY_HOME.
package server_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/mcpserver"
	"github.com/promovaweb/termfy-starter-kit-go/internal/server"
)

func isolateHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")
	auth.ResetSetupCode()
	auth.ResetOAuthMemory()
	return dir
}

func testProviders() mcpserver.Providers {
	return mcpserver.Providers{
		About: func() any { return server.About() },
		Doctor: func() (any, bool) {
			return server.DoctorReport{
				Checks: []server.DoctorCheck{
					{Name: "go", Status: "ok", Detail: "1.27"},
					{Name: "stdin", Status: "warn", Detail: "Not a TTY"},
					{Name: "stdout", Status: "warn", Detail: "Not a TTY"},
				},
				OK: true,
			}, true
		},
		SkillText: func(topic string) (string, error) {
			return "# Docs\n\nEmbedded documentation.", nil
		},
		CLIDocument: func() any {
			return map[string]any{"command": map[string]any{"name": "termfy"}}
		},
	}
}

func newTestServer(t *testing.T, opts server.Options) (*httptest.Server, *server.Context) {
	t.Helper()
	if opts.Providers.About == nil && opts.Providers.Doctor == nil {
		opts.Providers = testProviders()
	}
	opts.DisableLog = opts.Log == nil
	ctx, err := server.NewContext(opts)
	if err != nil {
		t.Fatalf("NewContext: %v", err)
	}
	h, closeFn, err := server.NewHandler(ctx, opts)
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	ts := httptest.NewServer(h)
	if !ctx.PublicURLLocked() {
		u, _ := url.Parse(ts.URL)
		_ = ctx.ApplyPublicURL(u.String())
	}
	t.Cleanup(func() {
		ts.Close()
		_ = closeFn()
	})
	return ts, ctx
}

func doReq(t *testing.T, method, target string, body io.Reader, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, target, body)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do %s %s: %v", method, target, err)
	}
	return resp
}

func readJSONMap(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	defer resp.Body.Close()
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	return m
}

func readJSONSlice(t *testing.T, resp *http.Response) []any {
	t.Helper()
	defer resp.Body.Close()
	var s []any
	if err := json.NewDecoder(resp.Body).Decode(&s); err != nil {
		t.Fatalf("decode json array: %v", err)
	}
	return s
}

func TestSetupSessionTokensMCPAndOAuth(t *testing.T) {
	isolateHome(t)
	ts, _ := newTestServer(t, server.Options{DisableWeb: true})
	base := ts.URL
	var cookie string

	apiReq := func(method, path string, payload any, authToken string) *http.Response {
		hdrs := map[string]string{"Origin": base}
		var body io.Reader
		if payload != nil {
			b, _ := json.Marshal(payload)
			body = bytes.NewReader(b)
			hdrs["Content-Type"] = "application/json"
		}
		if authToken != "" {
			hdrs["Authorization"] = "Bearer " + authToken
		} else if cookie != "" {
			hdrs["Cookie"] = cookie
		}
		return doReq(t, method, base+path, body, hdrs)
	}

	mcpReq := func(token string, payload any) *http.Response {
		b, _ := json.Marshal(payload)
		hdrs := map[string]string{
			"Content-Type": "application/json",
			"Accept":       "application/json, text/event-stream",
		}
		if token != "" {
			hdrs["Authorization"] = "Bearer " + token
		}
		return doReq(t, http.MethodPost, base+"/mcp", bytes.NewReader(b), hdrs)
	}

	rpc := func(method string, params any) map[string]any {
		return map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}
	}

	// 1. healthz, security headers, anonymous session
	resp := doReq(t, http.MethodGet, base+"/healthz", nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("healthz status = %d", resp.StatusCode)
	}
	if resp.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("X-Frame-Options = %q", resp.Header.Get("X-Frame-Options"))
	}
	if !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatalf("CSP = %q", resp.Header.Get("Content-Security-Policy"))
	}
	hz := readJSONMap(t, resp)
	if hz["ok"] != true {
		t.Fatalf("healthz ok = %v", hz["ok"])
	}

	sess := readJSONMap(t, apiReq(http.MethodGet, "/api/v1/session", nil, ""))
	if sess["authenticated"] != false || sess["username"] != nil || sess["needsSetup"] != true {
		t.Fatalf("unexpected initial session: %+v", sess)
	}
	if r := apiReq(http.MethodGet, "/api/v1/overview", nil, ""); r.StatusCode != 401 {
		r.Body.Close()
		t.Fatalf("anonymous overview = %d, want 401", r.StatusCode)
	}

	// 2. Setup with wrong code refused, right code creates user
	code, err := auth.SetupCode()
	if err != nil {
		t.Fatalf("SetupCode: %v", err)
	}
	wrong := apiReq(http.MethodPost, "/api/v1/setup", map[string]any{
		"setupCode": "WRONG", "username": "admin", "password": "correct horse battery",
	}, "")
	wrong.Body.Close()
	if wrong.StatusCode != 401 {
		t.Fatalf("wrong setup code = %d, want 401", wrong.StatusCode)
	}

	okSetup := apiReq(http.MethodPost, "/api/v1/setup", map[string]any{
		"setupCode": code, "username": "admin", "password": "correct horse battery",
	}, "")
	if okSetup.StatusCode != 201 {
		t.Fatalf("setup = %d, want 201", okSetup.StatusCode)
	}
	cookie = strings.Split(okSetup.Header.Get("Set-Cookie"), ";")[0]
	okSetup.Body.Close()
	if !strings.Contains(cookie, "_session=") {
		t.Fatalf("missing session cookie: %q", cookie)
	}

	again := apiReq(http.MethodPost, "/api/v1/setup", map[string]any{
		"setupCode": "X", "username": "b", "password": "correct horse battery",
	}, "")
	again.Body.Close()
	if again.StatusCode != 409 {
		t.Fatalf("second setup = %d, want 409", again.StatusCode)
	}

	// 3. Login & CSRF guard
	badLogin := apiReq(http.MethodPost, "/api/v1/session", map[string]any{
		"username": "admin", "password": "nope nope nope",
	}, "")
	badLogin.Body.Close()
	if badLogin.StatusCode != 401 {
		t.Fatalf("bad login = %d, want 401", badLogin.StatusCode)
	}
	goodLogin := apiReq(http.MethodPost, "/api/v1/session", map[string]any{
		"username": "admin", "password": "correct horse battery",
	}, "")
	goodLogin.Body.Close()
	if goodLogin.StatusCode != 200 {
		t.Fatalf("good login = %d, want 200", goodLogin.StatusCode)
	}
	csrf := doReq(t, http.MethodPost, base+"/api/v1/tokens",
		strings.NewReader(`{"name":"x","scopes":["read"],"expiresAt":null}`),
		map[string]string{"Cookie": cookie, "Origin": "https://evil.example", "Content-Type": "application/json"},
	)
	csrf.Body.Close()
	if csrf.StatusCode != 403 {
		t.Fatalf("csrf write = %d, want 403", csrf.StatusCode)
	}

	// 4. Overview, tools, tool call and OpenAPI
	overview := readJSONMap(t, apiReq(http.MethodGet, "/api/v1/overview", nil, ""))
	authMap := overview["auth"].(map[string]any)
	if authMap["users"] != float64(1) {
		t.Fatalf("overview users = %v, want 1", authMap["users"])
	}
	// Doctor filters out stdin and stdout
	docMap := overview["doctor"].(map[string]any)
	for _, raw := range docMap["checks"].([]any) {
		c := raw.(map[string]any)
		if c["name"] == "stdin" || c["name"] == "stdout" {
			t.Fatalf("server doctor should filter out %v", c["name"])
		}
	}

	tools := readJSONSlice(t, apiReq(http.MethodGet, "/api/v1/tools", nil, ""))
	foundServerStatus := false
	for _, raw := range tools {
		if raw.(map[string]any)["name"] == "server_status" {
			foundServerStatus = true
		}
	}
	if !foundServerStatus {
		t.Fatalf("tools missing server_status: %+v", tools)
	}

	callRes := readJSONMap(t, apiReq(http.MethodPost, "/api/v1/tools/about", map[string]any{}, ""))
	if callRes["isError"] != false {
		t.Fatalf("about tool call isError = %v", callRes["isError"])
	}
	if _, ok := callRes["data"].(map[string]any)["bin"].(string); !ok {
		t.Fatalf("about tool call missing bin: %+v", callRes)
	}

	// Resource documentation: the CLI document and the MCP catalog.
	cliDoc := readJSONMap(t, apiReq(http.MethodGet, "/api/v1/cli", nil, ""))
	if _, ok := cliDoc["command"]; !ok {
		t.Fatalf("cli document missing command tree: %+v", cliDoc)
	}
	mcpCatalog := readJSONMap(t, apiReq(http.MethodGet, "/api/v1/mcp", nil, ""))
	for _, key := range []string{"tools", "resources", "prompts"} {
		if _, ok := mcpCatalog[key]; !ok {
			t.Fatalf("mcp catalog missing %s: %+v", key, mcpCatalog)
		}
	}
	if r := apiReq(http.MethodGet, "/api/v1/cli", nil, ""); r.StatusCode != 200 {
		r.Body.Close()
		t.Fatalf("cli route = %d, want 200", r.StatusCode)
	}

	openapi := readJSONMap(t, apiReq(http.MethodGet, "/api/v1/openapi.json", nil, ""))
	paths := openapi["paths"].(map[string]any)
	if _, ok := paths["/api/v1/tools/about"]; !ok {
		t.Fatalf("openapi missing /api/v1/tools/about")
	}
	for _, p := range []string{"/api/v1/cli", "/api/v1/mcp"} {
		if _, ok := paths[p]; !ok {
			t.Fatalf("openapi missing %s", p)
		}
	}

	// 5. API tokens: create, list without secret, read vs admin, MCP, revoke
	created := readJSONMap(t, apiReq(http.MethodPost, "/api/v1/tokens", map[string]any{
		"name": "ci", "scopes": []string{"read"}, "expiresAt": nil,
	}, ""))
	readToken := created["token"].(string)
	tokenID := created["info"].(map[string]any)["id"].(string)
	if len(readToken) <= 30 {
		t.Fatalf("short token: %q", readToken)
	}
	listResp := apiReq(http.MethodGet, "/api/v1/tokens", nil, "")
	listRaw, _ := io.ReadAll(listResp.Body)
	listResp.Body.Close()
	if strings.Contains(string(listRaw), readToken) {
		t.Fatalf("token list leaked plain token")
	}

	if r := apiReq(http.MethodGet, "/api/v1/overview", nil, readToken); r.StatusCode != 200 {
		r.Body.Close()
		t.Fatalf("read token overview = %d, want 200", r.StatusCode)
	}
	if r := apiReq(http.MethodGet, "/api/v1/tokens", nil, readToken); r.StatusCode != 403 {
		r.Body.Close()
		t.Fatalf("read token admin route = %d, want 403", r.StatusCode)
	}
	if r := apiReq(http.MethodGet, "/api/v1/overview", nil, "bogus"); r.StatusCode != 401 {
		r.Body.Close()
		t.Fatalf("bogus token = %d, want 401", r.StatusCode)
	}

	// MCP with token: list tools & call read-only tool
	mcpList := readJSONMap(t, mcpReq(readToken, rpc("tools/list", map[string]any{})))
	mcpTools := mcpList["result"].(map[string]any)["tools"].([]any)
	if len(mcpTools) <= 3 {
		t.Fatalf("expected >3 mcp tools, got %d", len(mcpTools))
	}
	mcpCall := readJSONMap(t, mcpReq(readToken, rpc("tools/call", map[string]any{"name": "about", "arguments": map[string]any{}})))
	sc := mcpCall["result"].(map[string]any)["structuredContent"].(map[string]any)
	if _, ok := sc["bin"].(string); !ok {
		t.Fatalf("mcp about structuredContent missing bin: %+v", sc)
	}

	// MCP without token: 401 with resource metadata
	noTok := mcpReq("", rpc("tools/list", map[string]any{}))
	noTok.Body.Close()
	if noTok.StatusCode != 401 || !strings.Contains(noTok.Header.Get("WWW-Authenticate"), "/.well-known/oauth-protected-resource/mcp") {
		t.Fatalf("no token mcp: status=%d www-auth=%q", noTok.StatusCode, noTok.Header.Get("WWW-Authenticate"))
	}

	// MCP GET/DELETE: 405
	getMCP := doReq(t, http.MethodGet, base+"/mcp", nil, map[string]string{"Authorization": "Bearer " + readToken})
	getMCP.Body.Close()
	if getMCP.StatusCode != 405 {
		t.Fatalf("GET /mcp = %d, want 405", getMCP.StatusCode)
	}

	// Revoke token
	delTok := apiReq(http.MethodDelete, "/api/v1/tokens/"+tokenID, nil, "")
	delTok.Body.Close()
	if delTok.StatusCode != 204 {
		t.Fatalf("revoke token = %d, want 204", delTok.StatusCode)
	}
	revokedMCP := mcpReq(readToken, rpc("tools/list", map[string]any{}))
	revokedMCP.Body.Close()
	if revokedMCP.StatusCode != 401 {
		t.Fatalf("revoked token mcp = %d, want 401", revokedMCP.StatusCode)
	}

	// 6. Full OAuth 2.1 flow
	verBytes := make([]byte, 32)
	_, _ = rand.Read(verBytes)
	verifier := base64.RawURLEncoding.EncodeToString(verBytes)
	challenge := auth.S256(verifier)
	redirectURI := "https://chatgpt.com/connector_platform_oauth_redirect"

	resMeta := readJSONMap(t, doReq(t, http.MethodGet, base+"/.well-known/oauth-protected-resource/mcp", nil, nil))
	if resMeta["resource"] != base+"/mcp" {
		t.Fatalf("resource metadata = %+v", resMeta)
	}
	authMeta := readJSONMap(t, doReq(t, http.MethodGet, base+"/.well-known/oauth-authorization-server", nil, nil))
	if authMeta["registration_endpoint"] != base+"/oauth/register" {
		t.Fatalf("oauth metadata = %+v", authMeta)
	}

	regBody, _ := json.Marshal(map[string]any{"client_name": "ChatGPT", "redirect_uris": []string{redirectURI}})
	regResp := doReq(t, http.MethodPost, base+"/oauth/register", bytes.NewReader(regBody), map[string]string{"Content-Type": "application/json"})
	if regResp.StatusCode != 201 {
		t.Fatalf("register = %d, want 201", regResp.StatusCode)
	}
	clientID := readJSONMap(t, regResp)["client_id"].(string)

	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"state":                 {"s1"},
		"scope":                 {"read write"},
		"resource":              {base + "/mcp"},
	}
	anonAuth := doReq(t, http.MethodGet, base+"/oauth/authorize?"+q.Encode(), nil, nil)
	anonAuth.Body.Close()
	if !strings.HasPrefix(anonAuth.Header.Get("Location"), "/login?next=") {
		t.Fatalf("anon authorize location = %q", anonAuth.Header.Get("Location"))
	}

	startAuth := doReq(t, http.MethodGet, base+"/oauth/authorize?"+q.Encode(), nil, map[string]string{"Cookie": cookie})
	consentLoc := startAuth.Header.Get("Location")
	startAuth.Body.Close()
	if !strings.HasPrefix(consentLoc, "/oauth/consent?request_id=") {
		t.Fatalf("consent location = %q", consentLoc)
	}
	uConsent, _ := url.Parse(consentLoc)
	reqID := uConsent.Query().Get("request_id")
	reqInfo := readJSONMap(t, apiReq(http.MethodGet, "/oauth/authorize/request?request_id="+reqID, nil, ""))
	if reqInfo["clientName"] != "ChatGPT" {
		t.Fatalf("request info = %+v", reqInfo)
	}
	dec := readJSONMap(t, apiReq(http.MethodPost, "/oauth/authorize", map[string]any{
		"request_id": reqID, "approve": true, "scopes": []string{"read"},
	}, ""))
	backURL, _ := url.Parse(dec["redirect"].(string))
	if backURL.Query().Get("state") != "s1" {
		t.Fatalf("state mismatch: %s", dec["redirect"])
	}
	badVer := doReq(t, http.MethodPost, base+"/oauth/token", strings.NewReader(url.Values{
		"grant_type": {"authorization_code"}, "code": {backURL.Query().Get("code")},
		"client_id": {clientID}, "redirect_uri": {redirectURI}, "code_verifier": {strings.Repeat("x", 50)},
	}.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	badVer.Body.Close()
	if badVer.StatusCode != 400 {
		t.Fatalf("bad verifier = %d, want 400", badVer.StatusCode)
	}

	// Fresh code -> token exchange -> MCP call & /api/v1 rejection
	start2 := doReq(t, http.MethodGet, base+"/oauth/authorize?"+q.Encode(), nil, map[string]string{"Cookie": cookie})
	u2, _ := url.Parse(start2.Header.Get("Location"))
	start2.Body.Close()
	dec2 := readJSONMap(t, apiReq(http.MethodPost, "/oauth/authorize", map[string]any{
		"request_id": u2.Query().Get("request_id"), "approve": true, "scopes": []string{"read"},
	}, ""))
	back2, _ := url.Parse(dec2["redirect"].(string))
	tokResp := doReq(t, http.MethodPost, base+"/oauth/token", strings.NewReader(url.Values{
		"grant_type": {"authorization_code"}, "code": {back2.Query().Get("code")},
		"client_id": {clientID}, "redirect_uri": {redirectURI}, "code_verifier": {verifier},
	}.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	tokens := readJSONMap(t, tokResp)
	access := tokens["access_token"].(string)
	refresh := tokens["refresh_token"].(string)
	if tokens["scope"] != "read" {
		t.Fatalf("scope = %v, want read", tokens["scope"])
	}

	oauthCall := readJSONMap(t, mcpReq(access, rpc("tools/call", map[string]any{"name": "about", "arguments": map[string]any{}})))
	if _, ok := oauthCall["result"].(map[string]any)["structuredContent"].(map[string]any)["bin"].(string); !ok {
		t.Fatalf("oauth mcp call failed: %+v", oauthCall)
	}
	if r := apiReq(http.MethodGet, "/api/v1/overview", nil, access); r.StatusCode != 403 {
		r.Body.Close()
		t.Fatalf("oauth token on /api/v1 = %d, want 403", r.StatusCode)
	}

	// Read grant cannot call non-read-only tool (unknown/write tool)
	writeCall := mcpReq(access, rpc("tools/call", map[string]any{"name": "config_set", "arguments": map[string]any{"key": "output.format", "value": "json"}}))
	writeCall.Body.Close()
	if writeCall.StatusCode != 403 || !strings.Contains(writeCall.Header.Get("WWW-Authenticate"), "insufficient_scope") {
		t.Fatalf("write call with read token: status=%d www=%q", writeCall.StatusCode, writeCall.Header.Get("WWW-Authenticate"))
	}

	// Refresh rotates and reuse revokes grant
	rotResp := doReq(t, http.MethodPost, base+"/oauth/token", strings.NewReader(url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {clientID},
	}.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	rotated := readJSONMap(t, rotResp)
	if rotated["refresh_token"] == refresh {
		t.Fatalf("refresh token did not rotate")
	}
	reuse := doReq(t, http.MethodPost, base+"/oauth/token", strings.NewReader(url.Values{
		"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {clientID},
	}.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	reuse.Body.Close()
	if reuse.StatusCode != 400 {
		t.Fatalf("reused refresh = %d, want 400", reuse.StatusCode)
	}
	revokedAccess := mcpReq(rotated["access_token"].(string), rpc("tools/list", map[string]any{}))
	revokedAccess.Body.Close()
	if revokedAccess.StatusCode != 401 {
		t.Fatalf("access after reuse revocation = %d, want 401", revokedAccess.StatusCode)
	}

	// Clients list & revoke
	clients := readJSONSlice(t, apiReq(http.MethodGet, "/api/v1/oauth/clients", nil, ""))
	if len(clients) == 0 {
		t.Fatalf("expected oauth clients")
	}
	delClient := apiReq(http.MethodDelete, "/api/v1/oauth/clients/"+clientID, nil, "")
	delClient.Body.Close()
	if delClient.StatusCode != 204 {
		t.Fatalf("revoke oauth client = %d, want 204", delClient.StatusCode)
	}
}

func TestBodyLimitRateLimitsPendingCapAndLoopbackXFF(t *testing.T) {
	isolateHome(t)
	// Enable trust_proxy to test loopback vs non-loopback X-Forwarded-For
	s, _ := config.ReadSettings()
	config.SetPath(s, "server.trust_proxy", true)
	_, _ = config.WriteSettings(s)

	ctx, err := server.NewContext(server.Options{})
	if err != nil {
		t.Fatalf("NewContext: %v", err)
	}
	h, closeFn, err := server.NewHandler(ctx, server.Options{DisableWeb: true, DisableLog: true, Providers: testProviders()})
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	t.Cleanup(func() { _ = closeFn() })

	// 1. ClientAddress trusts the last X-Forwarded-For item ONLY from loopback when trust_proxy=true
	reqLoopback := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	reqLoopback.RemoteAddr = "127.0.0.1:54321"
	reqLoopback.Header.Set("X-Forwarded-For", "10.0.0.1, 198.51.100.42")
	if got := server.ClientAddress(reqLoopback, ctx); got != "198.51.100.42" {
		t.Fatalf("loopback XFF = %q, want 198.51.100.42", got)
	}

	reqExternal := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	reqExternal.RemoteAddr = "203.0.113.9:54321"
	reqExternal.Header.Set("X-Forwarded-For", "198.51.100.42")
	if got := server.ClientAddress(reqExternal, ctx); got != "203.0.113.9" {
		t.Fatalf("non-loopback must ignore XFF: got %q, want 203.0.113.9", got)
	}

	// 2. Request body > 1 MiB is rejected with 413
	bigBody := bytes.NewReader(bytes.Repeat([]byte("a"), int(server.MaxRequestBodyBytes)+1024))
	reqBig := httptest.NewRequest(http.MethodPost, ctx.PublicURL()+"/api/v1/session", bigBody)
	reqBig.Header.Set("Origin", ctx.PublicURL())
	reqBig.Header.Set("Content-Type", "application/json")
	recBig := httptest.NewRecorder()
	h.ServeHTTP(recBig, reqBig)
	if recBig.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status = %d, want 413", recBig.Code)
	}

	// 3. Setup rate limit (10 attempts per 15 min -> 11th returns 429)
	for i := 0; i < 11; i++ {
		req := httptest.NewRequest(http.MethodPost, ctx.PublicURL()+"/api/v1/setup",
			strings.NewReader(`{"setupCode":"BAD","username":"admin","password":"correct horse battery"}`))
		req.RemoteAddr = "127.0.0.1:1000"
		req.Header.Set("X-Forwarded-For", "198.51.100.1")
		req.Header.Set("Origin", ctx.PublicURL())
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if i < 10 && rec.Code != 401 {
			t.Fatalf("setup attempt %d = %d, want 401", i+1, rec.Code)
		}
		if i == 10 && rec.Code != 429 {
			t.Fatalf("setup attempt 11 = %d, want 429", rec.Code)
		}
	}

	// 4. OAuth pending requests cap
	prevCap := auth.MaxPendingOAuthRequests
	auth.MaxPendingOAuthRequests = 2
	t.Cleanup(func() { auth.MaxPendingOAuthRequests = prevCap })

	regReq := httptest.NewRequest(http.MethodPost, ctx.PublicURL()+"/oauth/register",
		strings.NewReader(`{"client_name":"CapTest","redirect_uris":["https://client.example/cb"]}`))
	regReq.Header.Set("Content-Type", "application/json")
	regRec := httptest.NewRecorder()
	h.ServeHTTP(regRec, regReq)
	var regData map[string]any
	_ = json.Unmarshal(regRec.Body.Bytes(), &regData)
	cid := regData["client_id"].(string)

	challenge := auth.S256("a12345678901234567890123456789012345678901234567890")
	authQuery := url.Values{
		"response_type": {"code"}, "client_id": {cid}, "redirect_uri": {"https://client.example/cb"},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"},
	}.Encode()
	for i := 0; i < 3; i++ {
		r := httptest.NewRequest(http.MethodGet, ctx.PublicURL()+"/oauth/authorize?"+authQuery, nil)
		r.RemoteAddr = "127.0.0.1:2000"
		r.Header.Set("X-Forwarded-For", "198.51.100.2")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if i < 2 && rec.Code != http.StatusFound {
			t.Fatalf("authorize %d = %d, want 302", i+1, rec.Code)
		}
		if i == 2 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("authorize over pending cap = %d, want 429", rec.Code)
		}
	}

	// 5. /oauth/authorize rate limit (30/min -> 31st returns 429)
	auth.MaxPendingOAuthRequests = 100
	auth.ResetOAuthMemory()
	for i := 0; i < 31; i++ {
		r := httptest.NewRequest(http.MethodGet, ctx.PublicURL()+"/oauth/authorize?"+authQuery, nil)
		r.RemoteAddr = "127.0.0.1:3000"
		r.Header.Set("X-Forwarded-For", "198.51.100.3")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if i < 30 && rec.Code != http.StatusFound {
			t.Fatalf("authorize rate attempt %d = %d, want 302", i+1, rec.Code)
		}
		if i == 30 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("authorize rate attempt 31 = %d, want 429", rec.Code)
		}
	}
}

func TestServerStatusHelper(t *testing.T) {
	isolateHome(t)
	st, err := server.Status(context.Background(), 0)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Running {
		t.Fatalf("expected Running=false when server is stopped")
	}
	if !st.Auth.NeedsSetup {
		t.Fatalf("expected NeedsSetup=true")
	}
}
