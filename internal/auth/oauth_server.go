// OAuth 2.1 authorization server of the web mode, so ChatGPT, claude.ai
// and other MCP clients connect to /mcp.
//
// Discovery: RFC 8414 metadata and RFC 9728 protected resource metadata.
// Clients: dynamic registration (RFC 7591, public clients) and Client ID
// Metadata Documents (an HTTPS client_id). Every client is public and
// protected by PKCE S256 and the exact redirect URI match. Codes are
// single-use (60 s, in memory), access tokens live 1 hour and refresh
// tokens rotate every 30 days. Presenting a rotated refresh token
// revokes the whole grant. Tokens are stored as SHA-256 in the vault.
// Scopes: read and write. Admin is never granted through OAuth.
//
// The handler never opens a port: tests drive it with httptest recorders
// and W2 mounts it on the HTTP server.
package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

// OAuth lifetimes and limits.
const (
	AccessTokenSeconds = 3600
	RefreshTokenDays   = 30
	CodeTTL            = 60 * time.Second
	RequestTTL         = 10 * time.Minute
)

// MaxPendingOAuthRequests and MaxIssuedOAuthCodes bound the in-memory OAuth
// maps. They are variables so tests can verify the cap without allocating
// thousands of entries.
var (
	MaxPendingOAuthRequests = 1000
	MaxIssuedOAuthCodes     = 1000
)

// OAuthScopes lists the scopes an OAuth client may receive.
var OAuthScopes = []Scope{ScopeRead, ScopeWrite}

const oauthLastUsedResolution = 60 * time.Second
const maxRedirectURIs = 10

// OAuthError is an OAuth protocol error.
type OAuthError struct {
	Code        string
	Description string
	Status      int
}

func (e *OAuthError) Error() string { return e.Description }

type resolvedClient struct {
	ClientID     string
	Name         string
	RedirectURIs []string
	Registration string
}

type pendingRequest struct {
	id            string
	client        resolvedClient
	redirectURI   string
	state         string
	hasState      bool
	codeChallenge string
	scopes        []Scope
	resource      string
	expiresAt     time.Time
}

type issuedCode struct {
	clientID      string
	redirectURI   string
	codeChallenge string
	scopes        []Scope
	resource      string
	username      string
	client        resolvedClient
	expiresAt     time.Time
}

// OAuthContext carries what the OAuth routes need from the server.
type OAuthContext struct {
	PublicURL     string
	PublicURLFunc func() string
	SessionUser   func(r *http.Request) (string, bool)
	ClientAddress func(r *http.Request) string
	TrustProxy    bool
	Resolver      *CIMDResolver
}

func (c OAuthContext) publicURL() string {
	if c.PublicURLFunc != nil {
		return c.PublicURLFunc()
	}
	return c.PublicURL
}

var (
	oauthMu          sync.Mutex
	pendingByID      = map[string]*pendingRequest{}
	codesByValue     = map[string]*issuedCode{}
	tokenLimiter     = NewRateLimiter(60, time.Minute)
	registerLimiter  = NewRateLimiter(20, time.Minute)
	authorizeLimiter = NewRateLimiter(30, time.Minute)
	defaultResolver  = NewCIMDResolver()
)

func resolverOf(ctx OAuthContext) *CIMDResolver {
	if ctx.Resolver != nil {
		return ctx.Resolver
	}
	return defaultResolver
}

func pruneOAuthLocked() {
	now := time.Now()
	for id, req := range pendingByID {
		if !req.expiresAt.After(now) {
			delete(pendingByID, id)
		}
	}
	for code, issued := range codesByValue {
		if !issued.expiresAt.After(now) {
			delete(codesByValue, code)
		}
	}
}

// ResetOAuthMemory clears the in-memory requests, codes and limiters (tests).
func ResetOAuthMemory() {
	oauthMu.Lock()
	defer oauthMu.Unlock()
	pendingByID = map[string]*pendingRequest{}
	codesByValue = map[string]*issuedCode{}
	tokenLimiter = NewRateLimiter(60, time.Minute)
	registerLimiter = NewRateLimiter(20, time.Minute)
	authorizeLimiter = NewRateLimiter(30, time.Minute)
}

// NormalizeBase removes trailing slashes of a base URL.
func NormalizeBase(raw string) string {
	return strings.TrimRight(raw, "/")
}

// MCPResource returns the OAuth resource (RFC 8707) of the server.
func MCPResource(publicURL string) string {
	return NormalizeBase(publicURL) + "/mcp"
}

// AuthorizationServerMetadata returns the RFC 8414 metadata document.
func AuthorizationServerMetadata(publicURL string) map[string]any {
	base := NormalizeBase(publicURL)
	scopes := make([]string, len(OAuthScopes))
	for i, s := range OAuthScopes {
		scopes[i] = string(s)
	}
	return map[string]any{
		"issuer":                                     base,
		"authorization_endpoint":                     base + "/oauth/authorize",
		"token_endpoint":                             base + "/oauth/token",
		"registration_endpoint":                      base + "/oauth/register",
		"revocation_endpoint":                        base + "/oauth/revoke",
		"response_types_supported":                   []string{"code"},
		"response_modes_supported":                   []string{"query"},
		"grant_types_supported":                      []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported":           []string{"S256"},
		"token_endpoint_auth_methods_supported":      []string{"none"},
		"revocation_endpoint_auth_methods_supported": []string{"none"},
		"scopes_supported":                           scopes,
		"client_id_metadata_document_supported":      true,
		"service_documentation":                      base + "/docs",
	}
}

// ProtectedResourceMetadata returns the RFC 9728 metadata of /mcp.
func ProtectedResourceMetadata(publicURL string) map[string]any {
	base := NormalizeBase(publicURL)
	scopes := make([]string, len(OAuthScopes))
	for i, s := range OAuthScopes {
		scopes[i] = string(s)
	}
	return map[string]any{
		"resource":                 MCPResource(base),
		"authorization_servers":    []string{base},
		"scopes_supported":         scopes,
		"bearer_methods_supported": []string{"header"},
		"resource_name":            app.GetManifest().Title,
		"resource_documentation":   base + "/docs",
	}
}

// WWWAuthenticate returns the WWW-Authenticate header value of a 401.
func WWWAuthenticate(publicURL, errorCode string) string {
	base := NormalizeBase(publicURL)
	scopes := make([]string, len(OAuthScopes))
	for i, s := range OAuthScopes {
		scopes[i] = string(s)
	}
	parts := []string{
		fmt.Sprintf("resource_metadata=%q", base+"/.well-known/oauth-protected-resource/mcp"),
		fmt.Sprintf("scope=%q", strings.Join(scopes, " ")),
	}
	if errorCode != "" {
		parts = append(parts, fmt.Sprintf("error=%q", errorCode))
	}
	return "Bearer " + strings.Join(parts, ", ")
}

var publicCORS = map[string]string{
	"Access-Control-Allow-Origin":  "*",
	"Access-Control-Allow-Methods": "GET, POST, OPTIONS",
	"Access-Control-Allow-Headers": "authorization, content-type, mcp-protocol-version",
	"Access-Control-Max-Age":       "600",
}

func writeOAuthJSON(w http.ResponseWriter, data any, status int, cors bool) {
	body, _ := json.Marshal(data)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if cors {
		for k, v := range publicCORS {
			w.Header().Set(k, v)
		}
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func writeOAuthError(w http.ResponseWriter, e *OAuthError, cors bool) {
	writeOAuthJSON(w, map[string]any{"error": e.Code, "error_description": e.Description}, e.Status, cors)
}

func writeRedirect(w http.ResponseWriter, location string) {
	w.Header().Set("Location", location)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusFound)
}

func withParams(uri string, params map[string]string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return uri
	}
	q := u.Query()
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v := params[k]; v != "" {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func errorPageWithStatus(w http.ResponseWriter, status int, title, message string) {
	esc := html.EscapeString
	body := "<!doctype html><html lang=\"en\"><meta charset=\"utf-8\">" +
		"<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\">" +
		"<title>" + esc(title) + "</title>" +
		"<body style=\"font-family:system-ui,sans-serif;max-width:40rem;margin:4rem auto;padding:0 1rem;line-height:1.5\">" +
		"<h1>" + esc(title) + "</h1><p>" + esc(message) + "</p>" +
		"<p><a href=\"/\">" + esc(app.GetManifest().Title) + "</a></p></body></html>"
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func errorPage(w http.ResponseWriter, title, message string) {
	errorPageWithStatus(w, http.StatusBadRequest, title, message)
}

func parseOAuthScopes(raw string) []Scope {
	asked := strings.Fields(raw)
	var granted []Scope
	for _, s := range OAuthScopes {
		for _, a := range asked {
			if a == string(s) {
				granted = append(granted, s)
				break
			}
		}
	}
	if len(granted) == 0 {
		return append([]Scope(nil), OAuthScopes...)
	}
	return granted
}

func resolveOAuthClient(ctx context.Context, resolver *CIMDResolver, clientID string) (resolvedClient, error) {
	if clientID == "" {
		return resolvedClient{}, &OAuthError{Code: "invalid_client", Description: "Send client_id.", Status: 401}
	}
	if IsCIMDClientID(clientID) {
		doc, err := resolver.Resolve(ctx, clientID)
		if err != nil {
			if ce, ok := err.(*CIMDError); ok {
				return resolvedClient{}, &OAuthError{Code: "invalid_client", Description: ce.Message, Status: 401}
			}
			return resolvedClient{}, err
		}
		return resolvedClient{ClientID: doc.ClientID, Name: doc.Name, RedirectURIs: doc.RedirectURIs, Registration: "cimd"}, nil
	}
	state, err := LoadAuth()
	if err != nil {
		return resolvedClient{}, err
	}
	for _, c := range state.Clients {
		if c.ClientID == clientID && c.Registration == "dcr" {
			return resolvedClient{ClientID: c.ClientID, Name: c.Name, RedirectURIs: c.RedirectURIs, Registration: "dcr"}, nil
		}
	}
	return resolvedClient{}, &OAuthError{Code: "invalid_client", Description: "Unknown client_id. Register the client first.", Status: 401}
}

func readOAuthBody(r *http.Request) (map[string]string, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return nil, &OAuthError{Code: "invalid_request", Description: "Request body is too large.", Status: http.StatusRequestEntityTooLarge}
		}
		return map[string]string{}, nil
	}
	ct := r.Header.Get("Content-Type")
	if strings.Contains(ct, "application/json") {
		var data map[string]any
		_ = json.Unmarshal(body, &data)
		out := map[string]string{}
		for k, v := range data {
			if s, ok := v.(string); ok {
				out[k] = s
			}
		}
		return out, nil
	}
	vals, _ := url.ParseQuery(string(body))
	out := map[string]string{}
	for k := range vals {
		out[k] = vals.Get(k)
	}
	return out, nil
}

// LastForwardedValue returns the last non-empty comma-separated item across
// repeated header values (for X-Forwarded-For and X-Forwarded-Proto written
// by a local reverse proxy).
func LastForwardedValue(values []string) string {
	for i := len(values) - 1; i >= 0; i-- {
		parts := strings.Split(values[i], ",")
		for j := len(parts) - 1; j >= 0; j-- {
			if item := strings.TrimSpace(parts[j]); item != "" {
				return item
			}
		}
	}
	return ""
}

// IsLocalProxyAddr reports whether remoteAddr (host:port or host) is a
// loopback or private-network address, where a reverse proxy lives: on this
// machine or in a container network. Only those peers may send X-Forwarded-*.
func IsLocalProxyAddr(remoteAddr string) bool {
	host := strings.TrimSpace(remoteAddr)
	if host == "" {
		return false
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}

func oauthClientAddress(r *http.Request, ctx OAuthContext) string {
	if ctx.ClientAddress != nil {
		return ctx.ClientAddress(r)
	}
	if ctx.TrustProxy && IsLocalProxyAddr(r.RemoteAddr) {
		if last := LastForwardedValue(r.Header.Values("X-Forwarded-For")); last != "" {
			return last
		}
		if xr := LastForwardedValue(r.Header.Values("X-Real-IP")); xr != "" {
			return xr
		}
	}
	if host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr)); err == nil && host != "" {
		return host
	}
	if addr := strings.TrimSpace(r.RemoteAddr); addr != "" {
		return addr
	}
	return "local"
}

// ------------------------------------------------------------------ register

func handleRegister(w http.ResponseWriter, r *http.Request, ctx OAuthContext) {
	if wait := registerLimiter.Hit(oauthClientAddress(r, ctx)); wait > 0 {
		writeOAuthError(w, &OAuthError{Code: "slow_down", Description: "Too many registrations. Try again in a minute.", Status: 429}, true)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeOAuthError(w, &OAuthError{Code: "invalid_client_metadata", Description: "Request body is too large.", Status: http.StatusRequestEntityTooLarge}, true)
			return
		}
		writeOAuthError(w, &OAuthError{Code: "invalid_client_metadata", Description: "Send the client metadata as a JSON object.", Status: 400}, true)
		return
	}
	var input map[string]any
	if err := json.Unmarshal(body, &input); err != nil || input == nil {
		writeOAuthError(w, &OAuthError{Code: "invalid_client_metadata", Description: "Send the client metadata as a JSON object.", Status: 400}, true)
		return
	}
	urisRaw, ok := input["redirect_uris"].([]any)
	if !ok || len(urisRaw) == 0 || len(urisRaw) > maxRedirectURIs {
		writeOAuthError(w, &OAuthError{Code: "invalid_redirect_uri", Description: fmt.Sprintf("Send 1 to %d redirect_uris: https, http on localhost, or an app scheme.", maxRedirectURIs), Status: 400}, true)
		return
	}
	uris := make([]string, 0, len(urisRaw))
	for _, v := range urisRaw {
		s, ok := v.(string)
		if !ok || !ValidRedirectURI(s) {
			writeOAuthError(w, &OAuthError{Code: "invalid_redirect_uri", Description: fmt.Sprintf("Send 1 to %d redirect_uris: https, http on localhost, or an app scheme.", maxRedirectURIs), Status: 400}, true)
			return
		}
		uris = append(uris, s)
	}
	if gv, present := input["grant_types"]; present {
		arr, ok := gv.([]any)
		if !ok {
			writeOAuthError(w, &OAuthError{Code: "invalid_client_metadata", Description: "grant_types may hold authorization_code and refresh_token.", Status: 400}, true)
			return
		}
		for _, g := range arr {
			s, _ := g.(string)
			if s != "authorization_code" && s != "refresh_token" {
				writeOAuthError(w, &OAuthError{Code: "invalid_client_metadata", Description: "grant_types may hold authorization_code and refresh_token.", Status: 400}, true)
				return
			}
		}
	}
	rawName, _ := input["client_name"].(string)
	rawName = strings.TrimSpace(rawName)
	if rawName == "" {
		rawName = "MCP client"
	}
	if len([]rune(rawName)) > 120 {
		rawName = string([]rune(rawName)[:120])
	}
	secret, err := RandomSecret(18)
	if err != nil {
		writeOAuthError(w, &OAuthError{Code: "server_error", Description: "The client could not be registered.", Status: 500}, true)
		return
	}
	client := StoredClient{ClientID: "client_" + secret, Name: rawName, Registration: "dcr",
		RedirectURIs: dedupeStrings(uris), CreatedAt: NowISO(), LastUsedAt: nil}
	if err := MutateAuth(func(state *AuthState) (bool, error) {
		dayAgo := time.Now().Add(-24 * time.Hour)
		used := map[string]bool{}
		for _, g := range state.Grants {
			used[g.ClientID] = true
		}
		kept := make([]StoredClient, 0, len(state.Clients))
		for _, c := range state.Clients {
			if c.Registration != "dcr" || used[c.ClientID] || ParseISO(c.CreatedAt).After(dayAgo) {
				kept = append(kept, c)
			}
		}
		kept = append(kept, client)
		state.Clients = kept
		return true, nil
	}); err != nil {
		writeOAuthError(w, &OAuthError{Code: "server_error", Description: "The client could not be registered.", Status: 500}, true)
		return
	}
	issuedAt := ParseISO(client.CreatedAt).Unix()
	writeOAuthJSON(w, map[string]any{
		"client_id": client.ClientID, "client_id_issued_at": issuedAt,
		"client_name": client.Name, "redirect_uris": client.RedirectURIs,
		"grant_types":    []string{"authorization_code", "refresh_token"},
		"response_types": []string{"code"}, "token_endpoint_auth_method": "none",
	}, 201, true)
}

func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// ----------------------------------------------------------------- authorize

func handleAuthorizeStart(w http.ResponseWriter, r *http.Request, ctx OAuthContext) {
	if wait := authorizeLimiter.Hit(oauthClientAddress(r, ctx)); wait > 0 {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", wait))
		errorPageWithStatus(w, http.StatusTooManyRequests, "Too many requests", "Too many authorization requests. Try again in a minute.")
		return
	}
	oauthMu.Lock()
	pruneOAuthLocked()
	oauthMu.Unlock()
	q := r.URL.Query()
	client, err := resolveOAuthClient(r.Context(), resolverOf(ctx), q.Get("client_id"))
	if err != nil {
		if oe, ok := err.(*OAuthError); ok {
			errorPage(w, "Authorization failed", oe.Description)
			return
		}
		errorPage(w, "Authorization failed", "The client could not be resolved.")
		return
	}
	presented := q.Get("redirect_uri")
	if presented == "" && len(client.RedirectURIs) == 1 {
		presented = client.RedirectURIs[0]
	}
	if presented == "" || !MatchRedirectURI(client.RedirectURIs, presented) {
		errorPage(w, "Authorization failed", "The redirect_uri does not match the ones registered by this client.")
		return
	}
	stateVal, hasState := "", false
	if _, present := q["state"]; present {
		stateVal = q.Get("state")
		hasState = true
	}
	fail := func(code, desc string) {
		params := map[string]string{"error": code, "error_description": desc}
		if hasState {
			params["state"] = stateVal
		}
		writeRedirect(w, withParams(presented, params))
	}
	if q.Get("response_type") != "code" {
		fail("unsupported_response_type", "Use response_type=code.")
		return
	}
	challenge := q.Get("code_challenge")
	if q.Get("code_challenge_method") != "S256" || !IsCodeChallenge(challenge) {
		fail("invalid_request", "PKCE with code_challenge_method=S256 is required.")
		return
	}
	expected := MCPResource(ctx.publicURL())
	if res := q.Get("resource"); res != "" && NormalizeBase(res) != expected {
		fail("invalid_target", fmt.Sprintf("The resource must be %s.", expected))
		return
	}
	id, err := RandomSecret(18)
	if err != nil {
		errorPage(w, "Authorization failed", "The request could not be stored.")
		return
	}
	oauthMu.Lock()
	pruneOAuthLocked()
	if len(pendingByID) >= MaxPendingOAuthRequests {
		oauthMu.Unlock()
		errorPageWithStatus(w, http.StatusTooManyRequests, "Too many requests", "Too many pending authorization requests. Try again in a minute.")
		return
	}
	pendingByID[id] = &pendingRequest{id: id, client: client, redirectURI: presented, state: stateVal, hasState: hasState,
		codeChallenge: challenge, scopes: parseOAuthScopes(q.Get("scope")), resource: expected, expiresAt: time.Now().Add(RequestTTL)}
	oauthMu.Unlock()
	var user string
	logged := false
	if ctx.SessionUser != nil {
		user, logged = ctx.SessionUser(r)
	}
	if !logged || user == "" {
		next := r.URL.Path + "?" + r.URL.RawQuery
		writeRedirect(w, "/login?next="+url.QueryEscape(next))
		return
	}
	writeRedirect(w, "/oauth/consent?request_id="+url.QueryEscape(id))
}

func oauthSessionUser(ctx OAuthContext, r *http.Request) (string, bool) {
	if ctx.SessionUser == nil {
		return "", false
	}
	return ctx.SessionUser(r)
}

func handleAuthorizeRequestInfo(w http.ResponseWriter, r *http.Request, ctx OAuthContext) {
	user, logged := oauthSessionUser(ctx, r)
	if !logged || user == "" {
		writeOAuthJSON(w, map[string]any{"error": map[string]any{"code": "unauthenticated", "message": "Log in first."}}, 401, false)
		return
	}
	oauthMu.Lock()
	pruneOAuthLocked()
	found := pendingByID[r.URL.Query().Get("request_id")]
	oauthMu.Unlock()
	if found == nil {
		writeOAuthJSON(w, map[string]any{"error": map[string]any{"code": "not_found", "message": "This authorization request expired. Start the connection again in the app."}}, 404, false)
		return
	}
	host := found.redirectURI
	if u, err := url.Parse(found.redirectURI); err == nil && u.Host != "" {
		host = u.Host
	}
	scopes := make([]string, len(found.scopes))
	for i, s := range found.scopes {
		scopes[i] = string(s)
	}
	writeOAuthJSON(w, map[string]any{
		"requestId": found.id, "clientId": found.client.ClientID, "clientName": found.client.Name,
		"registration": found.client.Registration, "redirectHost": host, "scopes": scopes, "resource": found.resource,
	}, 200, false)
}

func sameOriginRequest(r *http.Request, ctx OAuthContext) bool {
	origins := r.Header.Values("Origin")
	if len(origins) != 1 || strings.TrimSpace(origins[0]) == "" {
		return false
	}
	origin := strings.ToLower(strings.TrimSpace(origins[0]))
	allowed := map[string]bool{}
	if u, err := url.Parse(ctx.publicURL()); err == nil && u.Scheme != "" && u.Host != "" {
		allowed[strings.ToLower(u.Scheme)+"://"+strings.ToLower(u.Host)] = true
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	} else if ctx.TrustProxy && IsLocalProxyAddr(r.RemoteAddr) {
		if proto := strings.ToLower(LastForwardedValue(r.Header.Values("X-Forwarded-Proto"))); proto == "https" || proto == "http" {
			scheme = proto
		}
	}
	if r.Host != "" {
		allowed[scheme+"://"+strings.ToLower(r.Host)] = true
	}
	// r.URL is usually path-only; fall back to the Host header origin.
	if r.URL != nil && r.URL.Scheme != "" && r.URL.Host != "" {
		allowed[strings.ToLower(r.URL.Scheme)+"://"+strings.ToLower(r.URL.Host)] = true
	}
	return allowed[origin]
}

func handleAuthorizeDecision(w http.ResponseWriter, r *http.Request, ctx OAuthContext) {
	if wait := authorizeLimiter.Hit(oauthClientAddress(r, ctx)); wait > 0 {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", wait))
		writeOAuthJSON(w, map[string]any{"error": map[string]any{"code": "rate_limited", "message": fmt.Sprintf("Too many attempts. Try again in %d seconds.", wait)}}, http.StatusTooManyRequests, false)
		return
	}
	user, logged := oauthSessionUser(ctx, r)
	if !logged || user == "" {
		writeOAuthJSON(w, map[string]any{"error": map[string]any{"code": "unauthenticated", "message": "Log in first."}}, 401, false)
		return
	}
	if !sameOriginRequest(r, ctx) {
		writeOAuthJSON(w, map[string]any{"error": map[string]any{"code": "forbidden", "message": "Cross-origin consent is not allowed."}}, 403, false)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeOAuthJSON(w, map[string]any{"error": map[string]any{"code": "payload_too_large", "message": "Request body is too large."}}, http.StatusRequestEntityTooLarge, false)
			return
		}
		writeOAuthJSON(w, map[string]any{"error": map[string]any{"code": "invalid", "message": "Could not read request body."}}, 400, false)
		return
	}
	var input struct {
		RequestID string   `json:"request_id"`
		Approve   bool     `json:"approve"`
		Scopes    []string `json:"scopes"`
		HasScopes bool
	}
	// Decode manually so a missing scopes field keeps every scope.
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(body, &raw)
	if v, ok := raw["request_id"]; ok {
		_ = json.Unmarshal(v, &input.RequestID)
	}
	if v, ok := raw["approve"]; ok {
		_ = json.Unmarshal(v, &input.Approve)
	}
	hasScopes := false
	if v, ok := raw["scopes"]; ok {
		hasScopes = true
		_ = json.Unmarshal(v, &input.Scopes)
	}
	oauthMu.Lock()
	pruneOAuthLocked()
	found := pendingByID[input.RequestID]
	if found != nil {
		delete(pendingByID, input.RequestID)
	}
	oauthMu.Unlock()
	if found == nil {
		writeOAuthJSON(w, map[string]any{"error": map[string]any{"code": "not_found", "message": "This authorization request expired. Start the connection again in the app."}}, 404, false)
		return
	}
	if !input.Approve {
		params := map[string]string{"error": "access_denied", "error_description": "The user denied access."}
		if found.hasState {
			params["state"] = found.state
		}
		writeOAuthJSON(w, map[string]any{"redirect": withParams(found.redirectURI, params)}, 200, false)
		return
	}
	chosen := found.scopes
	if hasScopes {
		chosen = nil
		for _, s := range found.scopes {
			for _, c := range input.Scopes {
				if c == string(s) {
					chosen = append(chosen, s)
					break
				}
			}
		}
	}
	if len(chosen) == 0 {
		writeOAuthJSON(w, map[string]any{"error": map[string]any{"code": "invalid", "message": "Choose at least one permission."}}, 400, false)
		return
	}
	code, err := RandomSecret(32)
	if err != nil {
		writeOAuthJSON(w, map[string]any{"error": map[string]any{"code": "invalid", "message": "The code could not be created."}}, 500, false)
		return
	}
	oauthMu.Lock()
	pruneOAuthLocked()
	if len(codesByValue) >= MaxIssuedOAuthCodes {
		oauthMu.Unlock()
		writeOAuthJSON(w, map[string]any{"error": map[string]any{"code": "rate_limited", "message": "Too many pending authorization codes. Try again in a minute."}}, http.StatusTooManyRequests, false)
		return
	}
	codesByValue[code] = &issuedCode{clientID: found.client.ClientID, redirectURI: found.redirectURI,
		codeChallenge: found.codeChallenge, scopes: chosen, resource: found.resource, username: user,
		client: found.client, expiresAt: time.Now().Add(CodeTTL)}
	oauthMu.Unlock()
	params := map[string]string{"code": code, "iss": NormalizeBase(ctx.publicURL())}
	if found.hasState {
		params["state"] = found.state
	}
	writeOAuthJSON(w, map[string]any{"redirect": withParams(found.redirectURI, params)}, 200, false)
}

// --------------------------------------------------------------------- token

func issuePair(grant *StoredGrant) (access, refresh string, err error) {
	accessSecret, err := RandomSecret(32)
	if err != nil {
		return "", "", err
	}
	refreshSecret, err := RandomSecret(32)
	if err != nil {
		return "", "", err
	}
	access = "oat_" + accessSecret
	refresh = "ort_" + refreshSecret
	now := time.Now()
	kept := make([]StoredAccess, 0, len(grant.Access))
	for _, a := range grant.Access {
		if ParseISO(a.ExpiresAt).After(now) {
			kept = append(kept, a)
		}
	}
	kept = append(kept, StoredAccess{Hash: SHA256Hex(access), ExpiresAt: FormatISO(now.Add(time.Duration(AccessTokenSeconds) * time.Second))})
	grant.Access = kept
	grant.RefreshHash = SHA256Hex(refresh)
	grant.ExpiresAt = FormatISO(now.Add(time.Duration(RefreshTokenDays) * 24 * time.Hour))
	grant.LastUsedAt = NowISO()
	return access, refresh, nil
}

func tokenAnswer(w http.ResponseWriter, grant StoredGrant, access, refresh string) {
	scopes := make([]string, len(grant.Scopes))
	for i, s := range grant.Scopes {
		scopes[i] = string(s)
	}
	body, _ := json.Marshal(map[string]any{
		"access_token": access, "token_type": "Bearer", "expires_in": AccessTokenSeconds,
		"refresh_token": refresh, "scope": strings.Join(scopes, " "),
	})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	for k, v := range publicCORS {
		w.Header().Set(k, v)
	}
	w.WriteHeader(200)
	_, _ = w.Write(body)
}

func hasUser(state *AuthState, username string) bool {
	for _, u := range state.Users {
		if u.Username == username {
			return true
		}
	}
	return false
}

func exchangeCode(w http.ResponseWriter, body map[string]string, ctx OAuthContext) {
	oauthMu.Lock()
	pruneOAuthLocked()
	var issued *issuedCode
	if v, ok := codesByValue[body["code"]]; ok {
		issued = v
		delete(codesByValue, body["code"])
	}
	oauthMu.Unlock()
	if issued == nil || !issued.expiresAt.After(time.Now()) {
		writeOAuthError(w, &OAuthError{Code: "invalid_grant", Description: "The authorization code is invalid or expired.", Status: 400}, true)
		return
	}
	if issued.clientID != body["client_id"] {
		writeOAuthError(w, &OAuthError{Code: "invalid_grant", Description: "The code was issued to another client.", Status: 400}, true)
		return
	}
	if body["redirect_uri"] != "" && body["redirect_uri"] != issued.redirectURI {
		writeOAuthError(w, &OAuthError{Code: "invalid_grant", Description: "The redirect_uri differs from the authorization request.", Status: 400}, true)
		return
	}
	verifier := body["code_verifier"]
	if !IsCodeVerifier(verifier) || !SafeEqual(S256(verifier), issued.codeChallenge) {
		writeOAuthError(w, &OAuthError{Code: "invalid_grant", Description: "The PKCE code_verifier does not match.", Status: 400}, true)
		return
	}
	if body["resource"] != "" && NormalizeBase(body["resource"]) != MCPResource(ctx.publicURL()) {
		writeOAuthError(w, &OAuthError{Code: "invalid_target", Description: fmt.Sprintf("The resource must be %s.", MCPResource(ctx.publicURL())), Status: 400}, true)
		return
	}
	idBytes := make([]byte, 6)
	var grant StoredGrant
	var access, refresh string
	err := MutateAuth(func(state *AuthState) (bool, error) {
		if !hasUser(state, issued.username) {
			return false, &OAuthError{Code: "invalid_grant", Description: "The user who approved this connection no longer exists.", Status: 400}
		}
		now := NowISO()
		found := false
		for i := range state.Clients {
			if state.Clients[i].ClientID == issued.clientID {
				n := now
				state.Clients[i].LastUsedAt = &n
				found = true
				break
			}
		}
		if !found {
			nowVal := now
			state.Clients = append(state.Clients, StoredClient{ClientID: issued.clientID, Name: issued.client.Name,
				Registration: issued.client.Registration, RedirectURIs: issued.client.RedirectURIs, CreatedAt: now, LastUsedAt: &nowVal})
		}
		if _, err := rand.Read(idBytes); err != nil {
			return false, err
		}
		grant = StoredGrant{ID: "grant_" + hex.EncodeToString(idBytes), ClientID: issued.clientID, Username: issued.username,
			Scopes: issued.scopes, Resource: issued.resource, RefreshHash: "", RetiredRefreshHashes: []string{}, Access: []StoredAccess{},
			CreatedAt: now, LastUsedAt: now, ExpiresAt: now}
		a, r, err := issuePair(&grant)
		if err != nil {
			return false, err
		}
		access, refresh = a, r
		state.Grants = append(state.Grants, grant)
		return true, nil
	})
	if err != nil {
		if oe, ok := err.(*OAuthError); ok {
			writeOAuthError(w, oe, true)
			return
		}
		writeOAuthError(w, &OAuthError{Code: "server_error", Description: "The token could not be issued.", Status: 500}, true)
		return
	}
	tokenAnswer(w, grant, access, refresh)
}

func refreshGrant(w http.ResponseWriter, body map[string]string) {
	presented := SHA256Hex(body["refresh_token"])
	var grantCopy StoredGrant
	var access, refresh string
	err := MutateAuth(func(state *AuthState) (bool, error) {
		for _, g := range state.Grants {
			for _, retired := range g.RetiredRefreshHashes {
				if SafeEqual(retired, presented) {
					kept := make([]StoredGrant, 0, len(state.Grants))
					for _, x := range state.Grants {
						if x.ID != g.ID {
							kept = append(kept, x)
						}
					}
					state.Grants = kept
					return true, &OAuthError{Code: "invalid_grant", Description: "This refresh token was already used; the connection was revoked for safety.", Status: 400}
				}
			}
		}
		idx := -1
		for i, g := range state.Grants {
			if SafeEqual(g.RefreshHash, presented) {
				idx = i
				break
			}
		}
		if idx == -1 || !ParseISO(state.Grants[idx].ExpiresAt).After(time.Now()) {
			return false, &OAuthError{Code: "invalid_grant", Description: "The refresh token is invalid or expired.", Status: 400}
		}
		grant := &state.Grants[idx]
		if grant.ClientID != body["client_id"] {
			return false, &OAuthError{Code: "invalid_grant", Description: "The refresh token belongs to another client.", Status: 400}
		}
		if body["scope"] != "" {
			asked := strings.Fields(body["scope"])
			var narrowed []Scope
			for _, s := range grant.Scopes {
				for _, a := range asked {
					if a == string(s) {
						narrowed = append(narrowed, s)
						break
					}
				}
			}
			if len(narrowed) > 0 {
				grant.Scopes = narrowed
			}
		}
		retired := append([]string{grant.RefreshHash}, grant.RetiredRefreshHashes...)
		if len(retired) > 10 {
			retired = retired[:10]
		}
		grant.RetiredRefreshHashes = retired
		a, r, err := issuePair(grant)
		if err != nil {
			return false, err
		}
		access, refresh = a, r
		for i := range state.Clients {
			if state.Clients[i].ClientID == grant.ClientID {
				now := NowISO()
				state.Clients[i].LastUsedAt = &now
				break
			}
		}
		grantCopy = *grant
		grantCopy.Scopes = append([]Scope(nil), grant.Scopes...)
		return true, nil
	})
	if err != nil {
		if oe, ok := err.(*OAuthError); ok {
			writeOAuthError(w, oe, true)
			return
		}
		writeOAuthError(w, &OAuthError{Code: "server_error", Description: "The token could not be issued.", Status: 500}, true)
		return
	}
	tokenAnswer(w, grantCopy, access, refresh)
}

func handleToken(w http.ResponseWriter, r *http.Request, ctx OAuthContext) {
	if wait := tokenLimiter.Hit(oauthClientAddress(r, ctx)); wait > 0 {
		writeOAuthError(w, &OAuthError{Code: "slow_down", Description: "Too many token requests. Try again in a minute.", Status: 429}, true)
		return
	}
	body, err := readOAuthBody(r)
	if err != nil {
		if oe, ok := err.(*OAuthError); ok {
			writeOAuthError(w, oe, true)
			return
		}
		writeOAuthError(w, &OAuthError{Code: "invalid_request", Description: "Could not read request body.", Status: 400}, true)
		return
	}
	switch body["grant_type"] {
	case "authorization_code":
		exchangeCode(w, body, ctx)
	case "refresh_token":
		refreshGrant(w, body)
	default:
		writeOAuthError(w, &OAuthError{Code: "unsupported_grant_type", Description: "Use authorization_code or refresh_token.", Status: 400}, true)
	}
}

func handleRevoke(w http.ResponseWriter, r *http.Request) {
	body, err := readOAuthBody(r)
	if err != nil {
		if oe, ok := err.(*OAuthError); ok {
			writeOAuthError(w, oe, true)
			return
		}
		writeOAuthError(w, &OAuthError{Code: "invalid_request", Description: "Could not read request body.", Status: 400}, true)
		return
	}
	hash := SHA256Hex(body["token"])
	_ = MutateAuth(func(state *AuthState) (bool, error) {
		kept := make([]StoredGrant, 0, len(state.Grants))
		changed := false
		for _, g := range state.Grants {
			if SafeEqual(g.RefreshHash, hash) {
				changed = true
				continue
			}
			keptAccess := make([]StoredAccess, 0, len(g.Access))
			for _, a := range g.Access {
				if !SafeEqual(a.Hash, hash) {
					keptAccess = append(keptAccess, a)
				} else {
					changed = true
				}
			}
			g.Access = keptAccess
			kept = append(kept, g)
		}
		state.Grants = kept
		return changed, nil
	})
	w.Header().Set("Cache-Control", "no-store")
	for k, v := range publicCORS {
		w.Header().Set(k, v)
	}
	w.WriteHeader(200)
}

// OAuthRoutes returns a handler for every OAuth endpoint and discovery
// document. It returns false when the path is not its own, so the server
// can fall through to the next handler.
func OAuthRoutes(ctx OAuthContext) func(w http.ResponseWriter, r *http.Request) bool {
	return func(w http.ResponseWriter, r *http.Request) bool {
		path := r.URL.Path
		method := r.Method
		isDiscovery := strings.HasPrefix(path, "/.well-known/oauth-") || strings.HasPrefix(path, "/.well-known/openid-configuration")
		isPublic := path == "/oauth/register" || path == "/oauth/token" || path == "/oauth/revoke"
		if method == http.MethodOptions && (isDiscovery || isPublic) {
			for k, v := range publicCORS {
				w.Header().Set(k, v)
			}
			w.WriteHeader(204)
			return true
		}
		if method == http.MethodGet && (path == "/.well-known/oauth-authorization-server" ||
			strings.HasPrefix(path, "/.well-known/oauth-authorization-server/") ||
			path == "/.well-known/openid-configuration" || strings.HasPrefix(path, "/.well-known/openid-configuration/")) {
			writeOAuthJSON(w, AuthorizationServerMetadata(ctx.publicURL()), 200, true)
			return true
		}
		if method == http.MethodGet && (path == "/.well-known/oauth-protected-resource" || strings.HasPrefix(path, "/.well-known/oauth-protected-resource/")) {
			writeOAuthJSON(w, ProtectedResourceMetadata(ctx.publicURL()), 200, true)
			return true
		}
		if path == "/oauth/register" && method == http.MethodPost {
			handleRegister(w, r, ctx)
			return true
		}
		if path == "/oauth/authorize" && method == http.MethodGet {
			handleAuthorizeStart(w, r, ctx)
			return true
		}
		if path == "/oauth/authorize" && method == http.MethodPost {
			handleAuthorizeDecision(w, r, ctx)
			return true
		}
		if path == "/oauth/authorize/request" && method == http.MethodGet {
			handleAuthorizeRequestInfo(w, r, ctx)
			return true
		}
		if path == "/oauth/token" && method == http.MethodPost {
			handleToken(w, r, ctx)
			return true
		}
		if path == "/oauth/revoke" && method == http.MethodPost {
			handleRevoke(w, r)
			return true
		}
		return false
	}
}

// CheckAccessToken checks an OAuth access token for resource.
func CheckAccessToken(plain, resource string) (BearerCheckResult, error) {
	if !strings.HasPrefix(plain, "oat_") {
		return BearerCheckResult{Principal: nil, Reason: ReasonUnknown}, nil
	}
	hash := SHA256Hex(plain)
	state, err := LoadAuth()
	if err != nil {
		return BearerCheckResult{}, err
	}
	var grant *StoredGrant
	var access *StoredAccess
	for i := range state.Grants {
		for j := range state.Grants[i].Access {
			if SafeEqual(state.Grants[i].Access[j].Hash, hash) {
				grant = &state.Grants[i]
				access = &state.Grants[i].Access[j]
				break
			}
		}
		if grant != nil {
			break
		}
	}
	if grant == nil || access == nil {
		return BearerCheckResult{Principal: nil, Reason: ReasonUnknown}, nil
	}
	if resource != "" && grant.Resource != NormalizeBase(resource) {
		return BearerCheckResult{Principal: nil, Reason: ReasonWrongResource}, nil
	}
	if !ParseISO(access.ExpiresAt).After(time.Now()) {
		return BearerCheckResult{Principal: nil, Reason: ReasonExpired}, nil
	}
	label := grant.ClientID
	for _, c := range state.Clients {
		if c.ClientID == grant.ClientID {
			label = c.Name
			break
		}
	}
	if grant.LastUsedAt == "" || time.Since(ParseISO(grant.LastUsedAt)) > oauthLastUsedResolution {
		id := grant.ID
		_ = MutateAuth(func(s *AuthState) (bool, error) {
			for i := range s.Grants {
				if s.Grants[i].ID == id {
					s.Grants[i].LastUsedAt = NowISO()
					return true, nil
				}
			}
			return false, nil
		})
	}
	p := Principal{Kind: PrincipalOAuth, Subject: grant.ClientID, Label: label, Scopes: grant.Scopes, Resource: grant.Resource}
	return BearerCheckResult{Principal: &p, Reason: ""}, nil
}

// MatchAccessToken returns the principal of a valid OAuth access token.
func MatchAccessToken(plain, resource string) (*Principal, error) {
	res, err := CheckAccessToken(plain, resource)
	if err != nil {
		return nil, err
	}
	return res.Principal, nil
}

// ListOAuthClients lists the OAuth clients with their connection state.
func ListOAuthClients() ([]OAuthClientInfo, error) {
	state, err := LoadAuth()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	out := make([]OAuthClientInfo, 0, len(state.Clients))
	for _, client := range state.Clients {
		var grants []StoredGrant
		for _, g := range state.Grants {
			if g.ClientID == client.ClientID {
				grants = append(grants, g)
			}
		}
		live := 0
		scopeSet := map[Scope]bool{}
		var scopes []Scope
		for _, g := range grants {
			if ParseISO(g.ExpiresAt).After(now) {
				live++
				for _, s := range g.Scopes {
					if !scopeSet[s] {
						scopeSet[s] = true
						scopes = append(scopes, s)
					}
				}
			}
		}
		if scopes == nil {
			scopes = []Scope{}
		}
		var dates []string
		if client.LastUsedAt != nil {
			dates = append(dates, *client.LastUsedAt)
		}
		for _, g := range grants {
			dates = append(dates, g.LastUsedAt)
		}
		var last *string
		if len(dates) > 0 {
			sort.Strings(dates)
			v := dates[len(dates)-1]
			last = &v
		}
		info := OAuthClientInfo{ClientID: client.ClientID, Name: client.Name, Registration: client.Registration,
			RedirectURIs: append([]string(nil), client.RedirectURIs...), Scopes: scopes, CreatedAt: client.CreatedAt,
			LastUsedAt: last, Connected: live > 0}
		if info.RedirectURIs == nil {
			info.RedirectURIs = []string{}
		}
		out = append(out, info)
	}
	filtered := make([]OAuthClientInfo, 0, len(out))
	for _, c := range out {
		if c.Connected || c.Registration == "dcr" {
			filtered = append(filtered, c)
		}
	}
	sort.Slice(filtered, func(i, j int) bool {
		ki, kj := filtered[i].CreatedAt, filtered[j].CreatedAt
		if filtered[i].LastUsedAt != nil {
			ki = *filtered[i].LastUsedAt
		}
		if filtered[j].LastUsedAt != nil {
			kj = *filtered[j].LastUsedAt
		}
		return ki > kj
	})
	if filtered == nil {
		filtered = []OAuthClientInfo{}
	}
	return filtered, nil
}

// RevokeOAuthClient revokes every grant of a client and forgets it.
func RevokeOAuthClient(clientID string) (bool, error) {
	removed := false
	err := MutateAuth(func(state *AuthState) (bool, error) {
		before := len(state.Clients) + len(state.Grants)
		keptGrants := make([]StoredGrant, 0, len(state.Grants))
		for _, g := range state.Grants {
			if g.ClientID != clientID {
				keptGrants = append(keptGrants, g)
			}
		}
		state.Grants = keptGrants
		keptClients := make([]StoredClient, 0, len(state.Clients))
		for _, c := range state.Clients {
			if c.ClientID != clientID {
				keptClients = append(keptClients, c)
			}
		}
		state.Clients = keptClients
		removed = len(state.Clients)+len(state.Grants) != before
		return removed, nil
	})
	return removed, err
}
