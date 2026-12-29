// Tests matching tests/server-access.test.ts from the Bun kit:
//   - CheckServerConnect (every check in ok, warn, fail, redirect and skipped states)
//   - 401 access log reasons (missing, malformed, unknown, expired, wrong_resource)
//     without leaking tokens and without changing HTTP responses.
package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/server"
)

func jsonHTTPResp(status int, body any, headers ...map[string]string) *http.Response {
	var raw []byte
	if s, ok := body.(string); ok {
		raw = []byte(s)
	} else if body != nil {
		raw, _ = json.Marshal(body)
	}
	hdr := http.Header{"Content-Type": []string{"application/json"}}
	for _, h := range headers {
		for k, v := range h {
			hdr.Set(k, v)
		}
	}
	return &http.Response{
		StatusCode: status,
		Header:     hdr,
		Body:       io.NopCloser(bytes.NewReader(raw)),
	}
}

func healthyDoer(publicURL string, overrides map[string]func(*http.Request) (*http.Response, error)) server.ConnectDoer {
	m := app.GetManifest()
	return func(req *http.Request) (*http.Response, error) {
		if fn, ok := overrides[req.URL.Path]; ok {
			return fn(req)
		}
		switch req.URL.Path {
		case "/healthz":
			return jsonHTTPResp(200, map[string]any{"ok": true, "name": m.Bin, "version": m.Version}), nil
		case "/.well-known/oauth-protected-resource/mcp":
			return jsonHTTPResp(200, auth.ProtectedResourceMetadata(publicURL)), nil
		case "/.well-known/oauth-authorization-server":
			return jsonHTTPResp(200, auth.AuthorizationServerMetadata(publicURL)), nil
		case "/mcp":
			return jsonHTTPResp(401, map[string]any{
				"error": map[string]any{"code": "unauthenticated", "message": "Send a bearer token."},
			}, map[string]string{"WWW-Authenticate": auth.WWWAuthenticate(publicURL, "")}), nil
		default:
			return jsonHTTPResp(404, "not found"), nil
		}
	}
}

func findCheck(checks []server.ConnectCheck, name string) *server.ConnectCheck {
	for i := range checks {
		if checks[i].Name == name {
			return &checks[i]
		}
	}
	return nil
}

func TestCheckServerConnect(t *testing.T) {
	isolateHome(t)
	const pub = "https://tools.example.com"
	ctx := context.Background()

	t.Run("all checks pass on healthy HTTPS port 443", func(t *testing.T) {
		rep, err := server.CheckServerConnect(ctx, server.ConnectOptions{
			PublicURL: pub, HasPublicURL: true, Do: healthyDoer(pub, nil),
		})
		if err != nil {
			t.Fatalf("CheckServerConnect: %v", err)
		}
		if !rep.OK {
			t.Fatalf("expected ok=true, checks=%+v", rep.Checks)
		}
		wantOrder := []string{"public-url", "https", "port-443", "healthz", "resource-metadata", "oauth-metadata", "mcp-challenge"}
		if len(rep.Checks) != len(wantOrder) {
			t.Fatalf("checks count = %d, want %d", len(rep.Checks), len(wantOrder))
		}
		for i, name := range wantOrder {
			if rep.Checks[i].Name != name || rep.Checks[i].Status != server.ConnectOK {
				t.Fatalf("check[%d] = %+v, want %s ok", i, rep.Checks[i], name)
			}
		}
	})

	t.Run("missing public URL fails and skips remaining", func(t *testing.T) {
		rep, _ := server.CheckServerConnect(ctx, server.ConnectOptions{
			PublicURL: "", HasPublicURL: true, Do: healthyDoer(pub, nil),
		})
		if rep.OK || rep.Checks[0].Name != "public-url" || rep.Checks[0].Status != server.ConnectFail || rep.Checks[0].Fix == "" {
			t.Fatalf("unexpected report: %+v", rep)
		}
		for _, c := range rep.Checks[1:] {
			if c.Status != server.ConnectSkipped {
				t.Fatalf("expected skipped for %s, got %s", c.Name, c.Status)
			}
		}
	})

	t.Run("HTTP URL fails https check", func(t *testing.T) {
		httpURL := "http://tools.example.com"
		rep, _ := server.CheckServerConnect(ctx, server.ConnectOptions{
			PublicURL: httpURL, HasPublicURL: true, Do: healthyDoer(httpURL, nil),
		})
		if rep.OK || findCheck(rep.Checks, "https").Status != server.ConnectFail || findCheck(rep.Checks, "port-443").Status != server.ConnectWarn {
			t.Fatalf("unexpected HTTP report: %+v", rep)
		}
	})

	t.Run("non-443 HTTPS port warns without failing", func(t *testing.T) {
		alt := "https://tools.example.com:8443"
		rep, _ := server.CheckServerConnect(ctx, server.ConnectOptions{
			PublicURL: alt, HasPublicURL: true, Do: healthyDoer(alt, nil),
		})
		c := findCheck(rep.Checks, "port-443")
		if !rep.OK || c.Status != server.ConnectWarn || c.Fix == "" {
			t.Fatalf("unexpected non-443 report: %+v", rep)
		}
	})

	t.Run("healthz failure skips dependent checks", func(t *testing.T) {
		rep, _ := server.CheckServerConnect(ctx, server.ConnectOptions{
			PublicURL: pub, HasPublicURL: true,
			Do: healthyDoer(pub, map[string]func(*http.Request) (*http.Response, error){
				"/healthz": func(*http.Request) (*http.Response, error) { return nil, errors.New("ECONNREFUSED") },
			}),
		})
		if rep.OK || findCheck(rep.Checks, "healthz").Status != server.ConnectFail ||
			findCheck(rep.Checks, "resource-metadata").Status != server.ConnectSkipped ||
			findCheck(rep.Checks, "oauth-metadata").Status != server.ConnectSkipped ||
			findCheck(rep.Checks, "mcp-challenge").Status != server.ConnectSkipped {
			t.Fatalf("unexpected healthz failure report: %+v", rep)
		}
	})

	t.Run("healthz redirect or wrong binary name fails", func(t *testing.T) {
		redir, _ := server.CheckServerConnect(ctx, server.ConnectOptions{
			PublicURL: pub, HasPublicURL: true,
			Do: healthyDoer(pub, map[string]func(*http.Request) (*http.Response, error){
				"/healthz": func(*http.Request) (*http.Response, error) {
					return jsonHTTPResp(302, "", map[string]string{"Location": "https://other.example"}), nil
				},
			}),
		})
		if redir.OK || findCheck(redir.Checks, "healthz").Status != server.ConnectFail || findCheck(redir.Checks, "mcp-challenge").Status != server.ConnectSkipped {
			t.Fatalf("unexpected redirect report: %+v", redir)
		}

		wrongBin, _ := server.CheckServerConnect(ctx, server.ConnectOptions{
			PublicURL: pub, HasPublicURL: true,
			Do: healthyDoer(pub, map[string]func(*http.Request) (*http.Response, error){
				"/healthz": func(*http.Request) (*http.Response, error) {
					return jsonHTTPResp(200, map[string]any{"ok": true, "name": "other-bin"}), nil
				},
			}),
		})
		if wrongBin.OK || findCheck(wrongBin.Checks, "healthz").Status != server.ConnectFail {
			t.Fatalf("unexpected wrong bin report: %+v", wrongBin)
		}
	})

	t.Run("resource-metadata mismatch fails", func(t *testing.T) {
		rep, _ := server.CheckServerConnect(ctx, server.ConnectOptions{
			PublicURL: pub, HasPublicURL: true,
			Do: healthyDoer(pub, map[string]func(*http.Request) (*http.Response, error){
				"/.well-known/oauth-protected-resource/mcp": func(*http.Request) (*http.Response, error) {
					return jsonHTTPResp(200, map[string]any{"resource": "https://wrong.example/mcp"}), nil
				},
			}),
		})
		if rep.OK || findCheck(rep.Checks, "resource-metadata").Status != server.ConnectFail {
			t.Fatalf("unexpected resource-metadata report: %+v", rep)
		}
	})

	t.Run("oauth-metadata missing issuer, PKCE S256 or registration fails", func(t *testing.T) {
		rep, _ := server.CheckServerConnect(ctx, server.ConnectOptions{
			PublicURL: pub, HasPublicURL: true,
			Do: healthyDoer(pub, map[string]func(*http.Request) (*http.Response, error){
				"/.well-known/oauth-authorization-server": func(*http.Request) (*http.Response, error) {
					return jsonHTTPResp(200, map[string]any{"issuer": "https://wrong.example", "code_challenge_methods_supported": []string{"plain"}}), nil
				},
			}),
		})
		c := findCheck(rep.Checks, "oauth-metadata")
		if rep.OK || c.Status != server.ConnectFail || !strings.Contains(c.Detail, "issuer") || !strings.Contains(c.Detail, "S256") || !strings.Contains(c.Detail, "registration_endpoint") {
			t.Fatalf("unexpected oauth-metadata check: %+v", c)
		}
	})

	t.Run("mcp-challenge fails on non-401 or wrong resource_metadata", func(t *testing.T) {
		r1, _ := server.CheckServerConnect(ctx, server.ConnectOptions{
			PublicURL: pub, HasPublicURL: true,
			Do: healthyDoer(pub, map[string]func(*http.Request) (*http.Response, error){
				"/mcp": func(*http.Request) (*http.Response, error) { return jsonHTTPResp(200, "ok"), nil },
			}),
		})
		if r1.OK || findCheck(r1.Checks, "mcp-challenge").Status != server.ConnectFail {
			t.Fatalf("expected mcp-challenge fail on 200")
		}

		r2, _ := server.CheckServerConnect(ctx, server.ConnectOptions{
			PublicURL: pub, HasPublicURL: true,
			Do: healthyDoer(pub, map[string]func(*http.Request) (*http.Response, error){
				"/mcp": func(*http.Request) (*http.Response, error) { return jsonHTTPResp(401, "nope"), nil },
			}),
		})
		if r2.OK || findCheck(r2.Checks, "mcp-challenge").Status != server.ConnectFail {
			t.Fatalf("expected mcp-challenge fail without header")
		}

		r3, _ := server.CheckServerConnect(ctx, server.ConnectOptions{
			PublicURL: pub, HasPublicURL: true,
			Do: healthyDoer(pub, map[string]func(*http.Request) (*http.Response, error){
				"/mcp": func(*http.Request) (*http.Response, error) {
					return jsonHTTPResp(401, "nope", map[string]string{"WWW-Authenticate": auth.WWWAuthenticate("https://wrong.example", "")}), nil
				},
			}),
		})
		if r3.OK || !strings.Contains(findCheck(r3.Checks, "mcp-challenge").Detail, "wrong.example") {
			t.Fatalf("expected wrong.example in detail: %+v", findCheck(r3.Checks, "mcp-challenge"))
		}
	})
}

type syncLogBuffer struct {
	mu    sync.Mutex
	lines []string
}

func (b *syncLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines = append(b.lines, string(p))
	return len(p), nil
}

func (b *syncLogBuffer) last() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.lines) == 0 {
		return ""
	}
	return b.lines[len(b.lines)-1]
}

func TestAccessLog401Reasons(t *testing.T) {
	isolateHome(t)
	logBuf := &syncLogBuffer{}
	ts, _ := newTestServer(t, server.Options{DisableWeb: true, Log: logBuf})
	base := ts.URL
	m := app.GetManifest()

	postMCP := func(authorization string, hasAuth bool) *http.Response {
		hdrs := map[string]string{
			"Content-Type": "application/json",
			"Accept":       "application/json, text/event-stream",
		}
		if hasAuth {
			hdrs["Authorization"] = authorization
		}
		return doReq(t, http.MethodPost, base+"/mcp",
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`), hdrs)
	}

	// 1. missing
	r := postMCP("", false)
	if r.StatusCode != 401 || r.Header.Get("WWW-Authenticate") != auth.WWWAuthenticate(base, "") {
		t.Fatalf("missing: status=%d www=%q", r.StatusCode, r.Header.Get("WWW-Authenticate"))
	}
	r.Body.Close()
	if !strings.Contains(logBuf.last(), "POST /mcp 401 ") || !strings.Contains(logBuf.last(), "auth=missing") {
		t.Fatalf("missing log = %q", logBuf.last())
	}

	// 2. malformed
	basicSecret := "dXNlcjpzdXBlcnNlY3JldA=="
	r = postMCP("Basic "+basicSecret, true)
	r.Body.Close()
	if r.StatusCode != 401 || r.Header.Get("WWW-Authenticate") != auth.WWWAuthenticate(base, "invalid_token") {
		t.Fatalf("malformed: status=%d www=%q", r.StatusCode, r.Header.Get("WWW-Authenticate"))
	}
	if !strings.Contains(logBuf.last(), "auth=malformed") || strings.Contains(logBuf.last(), basicSecret) || strings.Contains(logBuf.last(), "Basic") {
		t.Fatalf("malformed log = %q", logBuf.last())
	}

	// 3. unknown (never existed & revoked)
	unknownToken := m.Bin + "_AbCdEfGhIjKlMnOpQrStUvWxYz012345"
	r = postMCP("Bearer "+unknownToken, true)
	r.Body.Close()
	if r.StatusCode != 401 || !strings.Contains(logBuf.last(), "auth=unknown") || strings.Contains(logBuf.last(), unknownToken[:10]) {
		t.Fatalf("unknown log = %q", logBuf.last())
	}

	toRevoke, _ := auth.CreateApiToken("revoked", []auth.Scope{auth.ScopeRead}, "")
	_, _ = auth.RevokeApiToken(toRevoke.Info.ID)
	r = postMCP("Bearer "+toRevoke.Token, true)
	r.Body.Close()
	if r.StatusCode != 401 || !strings.Contains(logBuf.last(), "auth=unknown") || strings.Contains(logBuf.last(), toRevoke.Info.Prefix) {
		t.Fatalf("revoked log = %q", logBuf.last())
	}

	// 4. expired API token
	future := auth.FormatISO(time.Now().Add(time.Minute))
	toExpire, _ := auth.CreateApiToken("expiring", []auth.Scope{auth.ScopeRead}, future)
	_ = auth.MutateAuth(func(st *auth.AuthState) (bool, error) {
		past := auth.FormatISO(time.Now().Add(-time.Second))
		for i := range st.Tokens {
			if st.Tokens[i].ID == toExpire.Info.ID {
				st.Tokens[i].ExpiresAt = &past
			}
		}
		return true, nil
	})
	r = postMCP("Bearer "+toExpire.Token, true)
	r.Body.Close()
	if r.StatusCode != 401 || !strings.Contains(logBuf.last(), "auth=expired") || strings.Contains(logBuf.last(), toExpire.Info.Prefix) {
		t.Fatalf("expired log = %q", logBuf.last())
	}

	// 5. wrong_resource (valid & expired)
	foreignAccess := "oat_foreignTokenSecretValue1234567890abcdef"
	nowISO := auth.NowISO()
	futISO := auth.FormatISO(time.Now().Add(time.Hour))
	_ = auth.MutateAuth(func(st *auth.AuthState) (bool, error) {
		st.Grants = append(st.Grants, auth.StoredGrant{
			ID:                   "grant_wrong_res",
			ClientID:             "client_other",
			Username:             "admin",
			Scopes:               []auth.Scope{auth.ScopeRead},
			Resource:             "https://other.example/mcp",
			RefreshHash:          auth.SHA256Hex("ort_dummy"),
			RetiredRefreshHashes: []string{},
			Access:               []auth.StoredAccess{{Hash: auth.SHA256Hex(foreignAccess), ExpiresAt: futISO}},
			CreatedAt:            nowISO,
			LastUsedAt:           nowISO,
			ExpiresAt:            futISO,
		})
		return true, nil
	})
	r = postMCP("Bearer "+foreignAccess, true)
	r.Body.Close()
	if r.StatusCode != 401 || !strings.Contains(logBuf.last(), "auth=wrong_resource") || strings.Contains(logBuf.last(), "oat_") {
		t.Fatalf("wrong_resource log = %q", logBuf.last())
	}

	// Also /api/v1/overview without credentials logs auth=missing
	r = doReq(t, http.MethodGet, base+"/api/v1/overview", nil, nil)
	r.Body.Close()
	if r.StatusCode != 401 || !strings.Contains(logBuf.last(), "GET /api/v1/overview 401 ") || !strings.Contains(logBuf.last(), "auth=missing") {
		t.Fatalf("api missing log = %q", logBuf.last())
	}
}
