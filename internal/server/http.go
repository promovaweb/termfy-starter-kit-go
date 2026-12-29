// HTTP helpers of the web mode: server context, JSON responses, APIErrorBody
// encoding, cookies, security headers, CORS, CSRF guard and request limits.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

// MaxRequestBodyBytes is the maximum HTTP request body size accepted by the
// server (1 MiB).
const MaxRequestBodyBytes int64 = 1 << 20

// CSP is the Content Security Policy applied to every response.
const CSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'; object-src 'none'"

// SecurityHeaders are added to every response that does not already set them.
var SecurityHeaders = map[string]string{
	"Content-Security-Policy":    CSP,
	"X-Frame-Options":            "DENY",
	"Referrer-Policy":            "no-referrer",
	"X-Content-Type-Options":     "nosniff",
	"Cross-Origin-Opener-Policy": "same-origin",
}

// Context holds the runtime configuration shared across all HTTP routes.
// PublicURL, MCPURL, Port and Secure are protected by a mutex so live updates
// from settings.toml or PUT /api/v1/config are race-free.
type Context struct {
	mu              sync.RWMutex
	host            string
	port            int
	publicURL       string
	mcpURL          string
	publicURLLocked bool
	allowedOrigins  map[string]bool
	trustProxy      bool
	startedAt       string
	secure          bool
}

// ContextSnapshot is a consistent point-in-time view of Context.
type ContextSnapshot struct {
	Host            string
	Port            int
	PublicURL       string
	MCPURL          string
	PublicURLLocked bool
	TrustProxy      bool
	StartedAt       string
	Secure          bool
}

// Snapshot returns a race-free copy of the server context fields.
func (c *Context) Snapshot() ContextSnapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return ContextSnapshot{
		Host:            c.host,
		Port:            c.port,
		PublicURL:       c.publicURL,
		MCPURL:          c.mcpURL,
		PublicURLLocked: c.publicURLLocked,
		TrustProxy:      c.trustProxy,
		StartedAt:       c.startedAt,
		Secure:          c.secure,
	}
}

// PublicURL returns the current public base URL without a trailing slash.
func (c *Context) PublicURL() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.publicURL
}

// MCPURL returns the current `<publicUrl>/mcp` OAuth resource URL.
func (c *Context) MCPURL() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.mcpURL
}

// Host returns the configured listen host.
func (c *Context) Host() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.host
}

// Port returns the active listen port.
func (c *Context) Port() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.port
}

// PublicURLLocked reports whether --public-url locked the runtime URL.
func (c *Context) PublicURLLocked() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.publicURLLocked
}

// TrustProxy reports whether proxy headers from loopback are trusted.
func (c *Context) TrustProxy() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.trustProxy
}

// IsSecure reports whether the public URL uses HTTPS.
func (c *Context) IsSecure() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.secure
}

// SetPort updates the active listen port (used after binding port 0).
func (c *Context) SetPort(port int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.port = port
}

// ApplyPublicURL validates and updates publicURL, mcpURL and secure on a
// running context. An empty configured value falls back to LocalBaseURL.
func (c *Context) ApplyPublicURL(configured string) error {
	normalized, err := config.NormalizePublicURL(configured)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	next := normalized
	if next == "" {
		next = LocalBaseURL(c.host, c.port)
	}
	c.publicURL = next
	c.mcpURL = next + "/mcp"
	c.secure = strings.HasPrefix(next, "https://")
	return nil
}

// LocalBaseURL computes the local fallback base URL for a host and port.
func LocalBaseURL(host string, port int) string {
	shown := host
	if shown == "0.0.0.0" || shown == "::" || shown == "" {
		shown = "127.0.0.1"
	}
	if strings.Contains(shown, ":") && !strings.HasPrefix(shown, "[") {
		shown = "[" + shown + "]"
	}
	return fmt.Sprintf("http://%s:%d", shown, port)
}

// authFailureHolder stores the log-only 401 reason for a request.
type authFailureKey struct{}

type authFailureHolder struct {
	reason auth.BearerFailureReason
}

func withAuthFailureHolder(r *http.Request) (*http.Request, *authFailureHolder) {
	h := &authFailureHolder{}
	return r.WithContext(context.WithValue(r.Context(), authFailureKey{}, h)), h
}

// SetAuthFailure records the log-only reason why a request failed authentication.
func SetAuthFailure(r *http.Request, reason auth.BearerFailureReason) {
	if h, ok := r.Context().Value(authFailureKey{}).(*authFailureHolder); ok && h != nil {
		h.reason = reason
	}
}

// GetAuthFailure reads the log-only authentication failure reason for a request.
func GetAuthFailure(r *http.Request) auth.BearerFailureReason {
	if h, ok := r.Context().Value(authFailureKey{}).(*authFailureHolder); ok && h != nil {
		return h.reason
	}
	return ""
}

// HTTPError is a structured route error rendered as APIErrorBody.
type HTTPError struct {
	Status  int
	Code    string
	Message string
	Issues  []ValidationIssue
	Headers map[string]string
}

// Error implements the error interface.
func (e *HTTPError) Error() string { return e.Message }

// ApplySecurityHeaders adds SecurityHeaders to w without replacing existing ones.
func ApplySecurityHeaders(h http.Header) {
	for k, v := range SecurityHeaders {
		if h.Get(k) == "" {
			h.Set(k, v)
		}
	}
}

// WriteJSON writes a JSON response with Cache-Control: no-store.
func WriteJSON(w http.ResponseWriter, status int, data any, headers ...map[string]string) {
	body, err := json.Marshal(data)
	if err != nil {
		body = []byte(`{"error":{"code":"internal","message":"Unexpected server error."}}`)
		status = http.StatusInternalServerError
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	for _, hdrs := range headers {
		for k, v := range hdrs {
			w.Header().Set(k, v)
		}
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// WriteNoContent writes an empty 204 response with optional headers.
func WriteNoContent(w http.ResponseWriter, headers ...map[string]string) {
	for _, hdrs := range headers {
		for k, v := range hdrs {
			w.Header().Set(k, v)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

var appErrorStatus = map[app.ExitCode]int{
	app.ExitUsage:       http.StatusBadRequest,
	app.ExitConfig:      http.StatusBadRequest,
	app.ExitCredentials: http.StatusInternalServerError,
	app.ExitNotFound:    http.StatusNotFound,
	app.ExitAuth:        http.StatusUnauthorized,
	app.ExitPermission:  http.StatusInternalServerError,
}

// WriteError converts an error into an APIErrorBody response.
func WriteError(w http.ResponseWriter, err error) {
	var he *HTTPError
	if errors.As(err, &he) {
		WriteJSON(w, he.Status, APIErrorBody{
			Error: APIErrorDetail{
				Code:    he.Code,
				Message: he.Message,
				Issues:  he.Issues,
			},
		}, he.Headers)
		return
	}
	var maxBytesErr *http.MaxBytesError
	if errors.As(err, &maxBytesErr) {
		WriteJSON(w, http.StatusRequestEntityTooLarge, APIErrorBody{
			Error: APIErrorDetail{
				Code:    "payload_too_large",
				Message: "Request body is too large.",
			},
		})
		return
	}
	if ae := app.AsError(err); ae != nil {
		status, ok := appErrorStatus[ae.Code]
		if !ok {
			status = http.StatusInternalServerError
		}
		code := "internal"
		switch status {
		case http.StatusNotFound:
			code = "not_found"
		case http.StatusBadRequest:
			code = "invalid"
		case http.StatusUnauthorized:
			code = "unauthenticated"
		}
		WriteJSON(w, status, APIErrorBody{
			Error: APIErrorDetail{Code: code, Message: ae.Message},
		})
		return
	}
	WriteJSON(w, http.StatusInternalServerError, APIErrorBody{
		Error: APIErrorDetail{Code: "internal", Message: "Unexpected server error."},
	})
}

// readBodyBytes reads the request body respecting http.MaxBytesReader.
func readBodyBytes(r *http.Request) ([]byte, error) {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return nil, &HTTPError{Status: http.StatusRequestEntityTooLarge, Code: "payload_too_large", Message: "Request body is too large."}
		}
		return nil, &HTTPError{Status: http.StatusBadRequest, Code: "invalid", Message: "Could not read request body."}
	}
	return data, nil
}

// ReadCookies parses the Cookie header into a map, ignoring malformed entries.
func ReadCookies(r *http.Request) map[string]string {
	out := map[string]string{}
	raw := r.Header.Get("Cookie")
	if raw == "" {
		return out
	}
	for _, part := range strings.Split(raw, ";") {
		idx := strings.Index(part, "=")
		if idx <= 0 {
			continue
		}
		name := strings.TrimSpace(part[:idx])
		val, err := url.QueryUnescape(strings.TrimSpace(part[idx+1:]))
		if err != nil {
			continue
		}
		out[name] = val
	}
	return out
}

// SerializeCookie builds a Set-Cookie header value matching the Bun kit.
func SerializeCookie(name, value string, maxAge int, secure bool) string {
	parts := []string{
		name + "=" + url.QueryEscape(value),
		"Path=/",
		"HttpOnly",
		"SameSite=Lax",
		fmt.Sprintf("Max-Age=%d", maxAge),
	}
	if secure {
		parts = append(parts, "Secure")
	}
	return strings.Join(parts, "; ")
}

// ClientAddress returns the caller address for rate limiting. X-Forwarded-For
// is trusted only when server.trust_proxy is true AND the TCP connection comes
// from a loopback or private-network address, using its last item (the one the
// proxy writes; the caller can invent the others).
func ClientAddress(r *http.Request, ctx *Context) string {
	if ctx != nil && ctx.TrustProxy() && auth.IsLocalProxyAddr(r.RemoteAddr) {
		if last := auth.LastForwardedValue(r.Header.Values("X-Forwarded-For")); last != "" {
			return last
		}
	}
	host := strings.TrimSpace(r.RemoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil && h != "" {
		return h
	}
	if host != "" {
		return host
	}
	return "unknown"
}

func originOfURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
}

func requestOrigin(r *http.Request, ctx *Context) string {
	if r.URL != nil && r.URL.Scheme != "" && r.URL.Host != "" {
		return strings.ToLower(r.URL.Scheme) + "://" + strings.ToLower(r.URL.Host)
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	} else if ctx != nil && ctx.TrustProxy() && auth.IsLocalProxyAddr(r.RemoteAddr) {
		if proto := strings.ToLower(auth.LastForwardedValue(r.Header.Values("X-Forwarded-Proto"))); proto == "https" || proto == "http" {
			scheme = proto
		}
	}
	if r.Host != "" {
		return scheme + "://" + strings.ToLower(r.Host)
	}
	return ""
}

// CORSHeaders returns CORS headers for an allowed origin, or an empty map.
func CORSHeaders(r *http.Request, ctx *Context) map[string]string {
	origins := r.Header.Values("Origin")
	if len(origins) != 1 || strings.TrimSpace(origins[0]) == "" {
		return nil
	}
	origin := strings.TrimSpace(origins[0])
	pubOrigin := originOfURL(ctx.PublicURL())
	allowed := strings.EqualFold(origin, pubOrigin)
	if !allowed {
		ctx.mu.RLock()
		allowed = ctx.allowedOrigins[origin]
		ctx.mu.RUnlock()
	}
	if !allowed {
		return nil
	}
	return map[string]string{
		"Access-Control-Allow-Origin":   origin,
		"Access-Control-Allow-Methods":  "GET, POST, DELETE, OPTIONS",
		"Access-Control-Allow-Headers":  "authorization, content-type, mcp-protocol-version, mcp-session-id, last-event-id",
		"Access-Control-Expose-Headers": "WWW-Authenticate, Mcp-Session-Id, MCP-Protocol-Version",
		"Access-Control-Max-Age":        "600",
		"Vary":                          "Origin",
	}
}

// AssertSameOrigin enforces the CSRF guard for cookie-authenticated writes:
// Origin must be a single header matching either the public URL origin or the
// request origin.
func AssertSameOrigin(r *http.Request, ctx *Context) error {
	origins := r.Header.Values("Origin")
	if len(origins) != 1 || strings.TrimSpace(origins[0]) == "" {
		return &HTTPError{Status: http.StatusForbidden, Code: "forbidden", Message: "Cross-origin requests cannot change data with a browser session."}
	}
	normOrigin := strings.ToLower(strings.TrimSpace(origins[0]))
	pubOrigin := originOfURL(ctx.PublicURL())
	reqOrigin := requestOrigin(r, ctx)
	if normOrigin == pubOrigin || (reqOrigin != "" && normOrigin == reqOrigin) {
		return nil
	}
	return &HTTPError{Status: http.StatusForbidden, Code: "forbidden", Message: "Cross-origin requests cannot change data with a browser session."}
}
