// Tests for the OAuth 2.1 server driven through httptest, without a port.
package auth_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
)

const oauthPublic = "https://tools.example.com"

func oauthCtx(user string) auth.OAuthContext {
	return auth.OAuthContext{
		PublicURL: oauthPublic,
		SessionUser: func(r *http.Request) (string, bool) {
			if user == "" {
				return "", false
			}
			return user, true
		},
	}
}

func callOAuth(t *testing.T, ctx auth.OAuthContext, method, target string, headers map[string]string, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	handled := auth.OAuthRoutes(ctx)(rec, req)
	if !handled {
		t.Fatalf("route not handled: %s %s", method, target)
	}
	return rec
}

func registerClient(t *testing.T, ctx auth.OAuthContext, redirectURI string) string {
	t.Helper()
	payload := fmt.Sprintf(`{"client_name":"Test app","redirect_uris":[%q]}`, redirectURI)
	rec := callOAuth(t, ctx, "POST", oauthPublic+"/oauth/register",
		map[string]string{"Content-Type": "application/json"}, payload)
	if rec.Code != 201 {
		t.Fatalf("register status = %d body = %s", rec.Code, rec.Body.String())
	}
	var out struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.ClientID == "" {
		t.Fatalf("register body = %s err = %v", rec.Body.String(), err)
	}
	return out.ClientID
}

// fullFlow runs register, authorize, consent, exchange and returns the pair.
func fullFlow(t *testing.T, redirectURI string) (clientID, access, refresh string) {
	t.Helper()
	ctx := oauthCtx("alice")
	setupAuthTest(t)
	if _, err := auth.CreateUser("alice", "correct-horse-battery"); err != nil {
		t.Fatal(err)
	}
	clientID = registerClient(t, ctx, redirectURI)
	verifier := strings.Repeat("a", 43) + "extra-verifier-padding-1234567890"
	verifier = verifier[:50]
	challenge := auth.S256(verifier)
	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", "code")
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	q.Set("scope", "read write")
	q.Set("state", "state-1")
	q.Set("resource", oauthPublic+"/mcp")
	rec := callOAuth(t, ctx, "GET", oauthPublic+"/oauth/authorize?"+q.Encode(), nil, "")
	if rec.Code != 302 || !strings.Contains(rec.Header().Get("Location"), "/oauth/consent?request_id=") {
		t.Fatalf("authorize = %d loc = %q body = %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
	loc, _ := url.Parse(rec.Header().Get("Location"))
	requestID := loc.Query().Get("request_id")
	if requestID == "" {
		t.Fatalf("missing request_id in %q", loc.String())
	}
	info := callOAuth(t, ctx, "GET", oauthPublic+"/oauth/authorize/request?request_id="+url.QueryEscape(requestID), nil, "")
	if info.Code != 200 || !strings.Contains(info.Body.String(), `"clientName":"Test app"`) {
		t.Fatalf("request info = %d %s", info.Code, info.Body.String())
	}
	decision := callOAuth(t, ctx, "POST", oauthPublic+"/oauth/authorize",
		map[string]string{"Content-Type": "application/json", "Origin": oauthPublic},
		fmt.Sprintf(`{"request_id":%q,"approve":true}`, requestID))
	if decision.Code != 200 {
		t.Fatalf("decision = %d %s", decision.Code, decision.Body.String())
	}
	var dec struct {
		Redirect string `json:"redirect"`
	}
	if err := json.Unmarshal(decision.Body.Bytes(), &dec); err != nil || dec.Redirect == "" {
		t.Fatalf("decision body = %s", decision.Body.String())
	}
	redir, _ := url.Parse(dec.Redirect)
	code := redir.Query().Get("code")
	if code == "" || redir.Query().Get("state") != "state-1" {
		t.Fatalf("redirect = %q", dec.Redirect)
	}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("client_id", clientID)
	form.Set("redirect_uri", redirectURI)
	form.Set("code_verifier", verifier)
	exchange := callOAuth(t, ctx, "POST", oauthPublic+"/oauth/token",
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, form.Encode())
	if exchange.Code != 200 {
		t.Fatalf("exchange = %d %s", exchange.Code, exchange.Body.String())
	}
	var pair struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Scope   string `json:"scope"`
		Expires int    `json:"expires_in"`
	}
	if err := json.Unmarshal(exchange.Body.Bytes(), &pair); err != nil || pair.Access == "" || pair.Refresh == "" {
		t.Fatalf("exchange body = %s err = %v", exchange.Body.String(), err)
	}
	if pair.Expires != 3600 || pair.Scope != "read write" {
		t.Fatalf("pair = %+v", pair)
	}
	// The code cannot be reused.
	replay := callOAuth(t, ctx, "POST", oauthPublic+"/oauth/token",
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, form.Encode())
	if replay.Code != 400 || !strings.Contains(replay.Body.String(), `"error":"invalid_grant"`) {
		t.Fatalf("replay = %d %s", replay.Code, replay.Body.String())
	}
	return clientID, pair.Access, pair.Refresh
}

func TestOAuthFullFlowAndRefreshRotation(t *testing.T) {
	clientID, access, refresh := fullFlow(t, "https://client.example/callback")
	resource := oauthPublic + "/mcp"
	principal, err := auth.MatchAccessToken(access, resource)
	if err != nil || principal == nil || principal.Subject != clientID {
		t.Fatalf("MatchAccessToken = %+v, %v", principal, err)
	}
	// Wrong resource is reported before expiry.
	res, err := auth.CheckAccessToken(access, "https://other.example/mcp")
	if err != nil || res.Reason != auth.ReasonWrongResource {
		t.Fatalf("wrong resource = %+v, %v", res, err)
	}
	// Refresh rotates: the new pair works, the old refresh revokes all.
	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("refresh_token", refresh)
	form.Set("client_id", clientID)
	ctx := oauthCtx("alice")
	renewed := callOAuth(t, ctx, "POST", oauthPublic+"/oauth/token",
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, form.Encode())
	if renewed.Code != 200 {
		t.Fatalf("refresh = %d %s", renewed.Code, renewed.Body.String())
	}
	var pair struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}
	if err := json.Unmarshal(renewed.Body.Bytes(), &pair); err != nil || pair.Refresh == refresh {
		t.Fatalf("renewed = %s", renewed.Body.String())
	}
	reuse := callOAuth(t, ctx, "POST", oauthPublic+"/oauth/token",
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, form.Encode())
	if reuse.Code != 400 {
		t.Fatalf("reuse = %d %s", reuse.Code, reuse.Body.String())
	}
	principal, err = auth.MatchAccessToken(pair.Access, resource)
	if err != nil || principal != nil {
		t.Fatalf("after reuse the grant must be revoked, got %+v, %v", principal, err)
	}
	clients, err := auth.ListOAuthClients()
	if err != nil || len(clients) != 1 || clients[0].Connected {
		t.Fatalf("clients = %+v, %v", clients, err)
	}
	removed, err := auth.RevokeOAuthClient(clientID)
	if err != nil || !removed {
		t.Fatalf("RevokeOAuthClient = %v, %v", removed, err)
	}
	clients, err = auth.ListOAuthClients()
	if err != nil || len(clients) != 0 {
		t.Fatalf("clients after revoke = %+v", clients)
	}
}

func TestOAuthRejections(t *testing.T) {
	setupAuthTest(t)
	ctx := oauthCtx("alice")
	// Metadata documents.
	meta := callOAuth(t, ctx, "GET", oauthPublic+"/.well-known/oauth-authorization-server", nil, "")
	if meta.Code != 200 || !strings.Contains(meta.Body.String(), `"issuer":"`+oauthPublic+`"`) {
		t.Fatalf("metadata = %d %s", meta.Code, meta.Body.String())
	}
	resMeta := callOAuth(t, ctx, "GET", oauthPublic+"/.well-known/oauth-protected-resource/mcp", nil, "")
	if resMeta.Code != 200 || !strings.Contains(resMeta.Body.String(), `"resource":"`+oauthPublic+`/mcp"`) {
		t.Fatalf("resource metadata = %d %s", resMeta.Code, resMeta.Body.String())
	}
	// Bad redirect at registration.
	bad := callOAuth(t, ctx, "POST", oauthPublic+"/oauth/register",
		map[string]string{"Content-Type": "application/json"}, `{"redirect_uris":["http://evil.example/cb"]}`)
	if bad.Code != 400 || !strings.Contains(bad.Body.String(), "invalid_redirect_uri") {
		t.Fatalf("bad redirect = %d %s", bad.Code, bad.Body.String())
	}
	clientID := registerClient(t, ctx, "https://client.example/callback")
	// Redirect mismatch at authorize shows the HTML error page.
	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("redirect_uri", "https://client.example/other")
	q.Set("response_type", "code")
	q.Set("code_challenge", auth.S256(strings.Repeat("a", 50)))
	q.Set("code_challenge_method", "S256")
	mismatch := callOAuth(t, ctx, "GET", oauthPublic+"/oauth/authorize?"+q.Encode(), nil, "")
	if mismatch.Code != 400 || !strings.Contains(mismatch.Body.String(), "Authorization failed") {
		t.Fatalf("mismatch = %d %s", mismatch.Code, mismatch.Body.String())
	}
	// Missing PKCE redirects back with invalid_request.
	q.Set("redirect_uri", "https://client.example/callback")
	q.Del("code_challenge")
	noPKCE := callOAuth(t, ctx, "GET", oauthPublic+"/oauth/authorize?"+q.Encode(), nil, "")
	if noPKCE.Code != 302 || !strings.Contains(noPKCE.Header().Get("Location"), "error=invalid_request") {
		t.Fatalf("no PKCE = %d loc = %q", noPKCE.Code, noPKCE.Header().Get("Location"))
	}
	// Without a session, authorize sends the browser to login.
	anon := oauthCtx("")
	q.Set("code_challenge", auth.S256(strings.Repeat("a", 50)))
	login := callOAuth(t, anon, "GET", oauthPublic+"/oauth/authorize?"+q.Encode(), nil, "")
	if login.Code != 302 || !strings.Contains(login.Header().Get("Location"), "/login?next=") {
		t.Fatalf("login redirect = %d loc = %q", login.Code, login.Header().Get("Location"))
	}
	// Unsupported grant type.
	grant := callOAuth(t, ctx, "POST", oauthPublic+"/oauth/token",
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, "grant_type=password")
	if grant.Code != 400 || !strings.Contains(grant.Body.String(), "unsupported_grant_type") {
		t.Fatalf("grant = %d %s", grant.Code, grant.Body.String())
	}
	// Revoking an unknown access token still answers 200 without leaking.
	rev := callOAuth(t, ctx, "POST", oauthPublic+"/oauth/revoke",
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, "token=oat_unknown")
	if rev.Code != 200 {
		t.Fatalf("revoke = %d %s", rev.Code, rev.Body.String())
	}
	// Loopback redirects match on any port.
	if !auth.MatchRedirectURI([]string{"http://127.0.0.1/callback"}, "http://127.0.0.1:8912/callback") {
		t.Fatal("loopback port-insensitive match failed")
	}
	if auth.ValidRedirectURI("javascript:alert(1)") || auth.ValidRedirectURI("https://a.example/cb#frag") {
		t.Fatal("forbidden redirect accepted")
	}
}

func TestCIMDDocuments(t *testing.T) {
	setupAuthTest(t)
	good := map[string]any{
		"client_id":     "https://client.example/oauth/client.json",
		"client_name":   "Hosted app",
		"redirect_uris": []any{"https://client.example/callback"},
	}
	client, err := auth.ParseCIMDDocument("https://client.example/oauth/client.json", good)
	if err != nil || client.Name != "Hosted app (client.example)" {
		t.Fatalf("ParseCIMDDocument = %+v, %v", client, err)
	}
	badID := map[string]any{"client_id": "https://other.example/x", "client_name": "X", "redirect_uris": []any{"https://a.example/cb"}}
	if _, err := auth.ParseCIMDDocument("https://client.example/oauth/client.json", badID); err == nil {
		t.Fatal("mismatched client_id should fail")
	}
	if !auth.IsCIMDClientID("https://client.example/oauth/client.json") || auth.IsCIMDClientID("https://client.example/") {
		t.Fatal("IsCIMDClientID shape wrong")
	}
	for _, host := range []string{"localhost", "10.0.0.5", "192.168.1.1", "[::1]", "app.local", "169.254.1.1"} {
		if !auth.IsInternalHost(host) {
			t.Fatalf("IsInternalHost(%s) = false", host)
		}
	}
	if auth.IsInternalHost("client.example") {
		t.Fatal("public host flagged internal")
	}
	// Injected fetch: no port, no DNS, cached answer.
	calls := 0
	resolver := &auth.CIMDResolver{AllowInternal: true}
	resolver.Fetch = func(ctx context.Context, rawURL string) (auth.CIMDResponse, error) {
		calls++
		body, _ := json.Marshal(good)
		return auth.CIMDResponse{Status: 200, Header: http.Header{"Cache-Control": {"max-age=3600"}}, Body: body}, nil
	}
	first, err := resolver.Resolve(context.Background(), "https://client.example/oauth/client.json")
	if err != nil || first.ClientID == "" {
		t.Fatalf("Resolve = %+v, %v", first, err)
	}
	second, err := resolver.Resolve(context.Background(), "https://client.example/oauth/client.json")
	if err != nil || second.ClientID != first.ClientID || calls != 1 {
		t.Fatalf("cached Resolve = %+v calls = %d err = %v", second, calls, err)
	}
	// Internal hosts are refused before any fetch.
	guarded := auth.NewCIMDResolver()
	if _, err := guarded.Resolve(context.Background(), "https://127.0.0.1/oauth/client.json"); err == nil {
		t.Fatal("internal CIMD host should be refused")
	}
}

func TestOAuthAccessTokenExpiry(t *testing.T) {
	_, access, _ := fullFlow(t, "https://client.example/callback")
	// Age every access token past its expiry through the vault.
	if err := auth.MutateAuth(func(s *auth.AuthState) (bool, error) {
		past := auth.FormatISO(time.Now().Add(-time.Second))
		for i := range s.Grants {
			for j := range s.Grants[i].Access {
				s.Grants[i].Access[j].ExpiresAt = past
			}
		}
		return true, nil
	}); err != nil {
		t.Fatalf("age tokens: %v", err)
	}
	res, err := auth.CheckAccessToken(access, oauthPublic+"/mcp")
	if err != nil || res.Reason != auth.ReasonExpired {
		t.Fatalf("expired access = %+v, %v", res, err)
	}
	// WWW-Authenticate points at the resource metadata.
	hdr := auth.WWWAuthenticate(oauthPublic, "invalid_token")
	if !strings.Contains(hdr, "oauth-protected-resource/mcp") || !strings.Contains(hdr, `error="invalid_token"`) {
		t.Fatalf("WWWAuthenticate = %q", hdr)
	}
	_ = io.Discard
}

// TestRemovingUserEndsConnections removes the account that approved a client.
func TestRemovingUserEndsConnections(t *testing.T) {
	clientID, access, refresh := fullFlow(t, "https://app.example.com/callback")
	if removed, err := auth.RemoveUser("alice"); err != nil || !removed {
		t.Fatalf("remove = %v, %v", removed, err)
	}
	if p, err := auth.MatchAccessToken(access, oauthPublic+"/mcp"); err != nil || p != nil {
		t.Fatalf("access token still valid: %v, %v", p, err)
	}
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {clientID}}
	rec := callOAuth(t, oauthCtx(""), "POST", oauthPublic+"/oauth/token",
		map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, form.Encode())
	if rec.Code != 400 {
		t.Fatalf("refresh = %d %s", rec.Code, rec.Body.String())
	}
}

// TestCIMDDialRefusesInternalAddress covers a name that passes the lookup and
// then resolves to an internal address.
func TestCIMDDialRefusesInternalAddress(t *testing.T) {
	resolver := auth.NewCIMDResolver()
	resolver.Lookup = func(context.Context, string) ([]string, error) { return []string{"93.184.216.34"}, nil }
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the internal server was reached")
	}))
	defer server.Close()
	if _, err := resolver.Fetch(context.Background(), server.URL+"/client.json"); err == nil {
		t.Fatal("an internal address must be refused")
	}
}
