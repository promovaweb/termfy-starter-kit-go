// Tests matching tests/server-public-url.test.ts from the Bun kit:
// live server.public_url updates via PUT /api/v1/config and settings.toml,
// OAuth token audience rejection after a URL change, --public-url lock
// precedence and /api/v1/about manifest links.
package server_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/server"
)

func bootWithAdmin(t *testing.T, publicURL string, hasPublicURL bool) (string, string) {
	t.Helper()
	ts, _ := newTestServer(t, server.Options{
		PublicURL:    publicURL,
		HasPublicURL: hasPublicURL,
		DisableWeb:   true,
	})
	local := ts.URL
	code, err := auth.SetupCode()
	if err != nil {
		t.Fatalf("SetupCode: %v", err)
	}
	body, _ := json.Marshal(map[string]any{
		"setupCode": code, "username": "admin", "password": "correct horse battery",
	})
	resp := doReq(t, http.MethodPost, local+"/api/v1/setup", bytes.NewReader(body), map[string]string{
		"Content-Type": "application/json",
		"Origin":       local,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("setup = %d, want 201", resp.StatusCode)
	}
	cookie := strings.Split(resp.Header.Get("Set-Cookie"), ";")[0]
	resp.Body.Close()
	return local, cookie
}

func TestAboutLinksAndLivePublicURL(t *testing.T) {
	t.Run("GET /api/v1/about returns manifest links", func(t *testing.T) {
		isolateHome(t)
		local, _ := bootWithAdmin(t, "", false)
		about := readJSONMap(t, doReq(t, http.MethodGet, local+"/api/v1/about", nil, nil))
		links := about["links"].([]any)
		var labels []string
		for _, raw := range links {
			labels = append(labels, raw.(map[string]any)["label"].(string))
		}
		var want []string
		for _, link := range app.GetManifest().Links {
			want = append(want, link.Label)
		}
		if !slices.Equal(labels, want) {
			t.Fatalf("links = %v, want the manifest links %v", labels, want)
		}
	})

	t.Run("PUT /api/v1/config validates and applies server.public_url without restart", func(t *testing.T) {
		isolateHome(t)
		local, cookie := bootWithAdmin(t, "", false)

		invalid := doReq(t, http.MethodPut, local+"/api/v1/config",
			strings.NewReader(`{"key":"server.public_url","value":"https://bad.example/?q=1"}`),
			map[string]string{"Content-Type": "application/json", "Origin": local, "Cookie": cookie})
		invalid.Body.Close()
		if invalid.StatusCode != 400 {
			t.Fatalf("invalid public_url = %d, want 400", invalid.StatusCode)
		}

		saved := doReq(t, http.MethodPut, local+"/api/v1/config",
			strings.NewReader(`{"key":"server.public_url","value":"https://tools.example.com/"}`),
			map[string]string{"Content-Type": "application/json", "Origin": local, "Cookie": cookie})
		if saved.StatusCode != 200 {
			t.Fatalf("save public_url = %d, want 200", saved.StatusCode)
		}
		if got := readJSONMap(t, saved)["value"]; got != "https://tools.example.com" {
			t.Fatalf("saved value = %v", got)
		}

		ov := readJSONMap(t, doReq(t, http.MethodGet, local+"/api/v1/overview", nil, map[string]string{"Cookie": cookie}))
		srv := ov["server"].(map[string]any)
		if srv["publicUrl"] != "https://tools.example.com" || srv["mcpUrl"] != "https://tools.example.com/mcp" || srv["publicUrlLocked"] != false {
			t.Fatalf("unexpected overview server: %+v", srv)
		}

		authMeta := readJSONMap(t, doReq(t, http.MethodGet, local+"/.well-known/oauth-authorization-server", nil, nil))
		if authMeta["issuer"] != "https://tools.example.com" {
			t.Fatalf("issuer = %v", authMeta["issuer"])
		}
		resMeta := readJSONMap(t, doReq(t, http.MethodGet, local+"/.well-known/oauth-protected-resource/mcp", nil, nil))
		if resMeta["resource"] != "https://tools.example.com/mcp" {
			t.Fatalf("resource = %v", resMeta["resource"])
		}

		// External settings.toml edit is picked up without restart.
		time.Sleep(10 * time.Millisecond)
		st, _ := config.ReadSettings()
		config.SetPath(st, "server.public_url", "https://cli-updated.example.com")
		_, _ = config.WriteSettings(st)

		authMeta2 := readJSONMap(t, doReq(t, http.MethodGet, local+"/.well-known/oauth-authorization-server", nil, nil))
		if authMeta2["issuer"] != "https://cli-updated.example.com" {
			t.Fatalf("live reload issuer = %v", authMeta2["issuer"])
		}
		resMeta2 := readJSONMap(t, doReq(t, http.MethodGet, local+"/.well-known/oauth-protected-resource/mcp", nil, nil))
		if resMeta2["resource"] != "https://cli-updated.example.com/mcp" {
			t.Fatalf("live reload resource = %v", resMeta2["resource"])
		}
	})

	t.Run("OAuth access token is rejected after public_url changes", func(t *testing.T) {
		isolateHome(t)
		local, cookie := bootWithAdmin(t, "", false)

		verBytes := make([]byte, 32)
		_, _ = rand.Read(verBytes)
		verifier := base64.RawURLEncoding.EncodeToString(verBytes)
		challenge := auth.S256(verifier)
		redirectURI := "https://chatgpt.com/connector_platform_oauth_redirect"

		reg := readJSONMap(t, doReq(t, http.MethodPost, local+"/oauth/register",
			strings.NewReader(`{"client_name":"ChatGPT","redirect_uris":["`+redirectURI+`"]}`),
			map[string]string{"Content-Type": "application/json"}))
		clientID := reg["client_id"].(string)

		q := url.Values{
			"response_type": {"code"}, "client_id": {clientID}, "redirect_uri": {redirectURI},
			"code_challenge": {challenge}, "code_challenge_method": {"S256"},
			"scope": {"read"}, "resource": {local + "/mcp"},
		}
		authz := doReq(t, http.MethodGet, local+"/oauth/authorize?"+q.Encode(), nil, map[string]string{"Cookie": cookie})
		u, _ := url.Parse(authz.Header.Get("Location"))
		authz.Body.Close()
		consent := readJSONMap(t, doReq(t, http.MethodPost, local+"/oauth/authorize",
			strings.NewReader(`{"request_id":"`+u.Query().Get("request_id")+`","approve":true,"scopes":["read"]}`),
			map[string]string{"Content-Type": "application/json", "Origin": local, "Cookie": cookie}))
		back, _ := url.Parse(consent["redirect"].(string))
		tokens := readJSONMap(t, doReq(t, http.MethodPost, local+"/oauth/token", strings.NewReader(url.Values{
			"grant_type": {"authorization_code"}, "code": {back.Query().Get("code")},
			"client_id": {clientID}, "redirect_uri": {redirectURI}, "code_verifier": {verifier},
		}.Encode()), map[string]string{"Content-Type": "application/x-www-form-urlencoded"}))
		access := tokens["access_token"].(string)

		before := doReq(t, http.MethodPost, local+"/mcp",
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`),
			map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream", "Authorization": "Bearer " + access})
		before.Body.Close()
		if before.StatusCode != 200 {
			t.Fatalf("before URL change = %d, want 200", before.StatusCode)
		}

		upd := doReq(t, http.MethodPut, local+"/api/v1/config",
			strings.NewReader(`{"key":"server.public_url","value":"https://moved.example.com"}`),
			map[string]string{"Content-Type": "application/json", "Origin": local, "Cookie": cookie})
		upd.Body.Close()
		if upd.StatusCode != 200 {
			t.Fatalf("update public_url = %d", upd.StatusCode)
		}

		after := doReq(t, http.MethodPost, local+"/mcp",
			strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`),
			map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream", "Authorization": "Bearer " + access})
		after.Body.Close()
		if after.StatusCode != 401 {
			t.Fatalf("after URL change = %d, want 401", after.StatusCode)
		}
	})

	t.Run("--public-url locks the runtime URL over settings.toml", func(t *testing.T) {
		isolateHome(t)
		local, cookie := bootWithAdmin(t, "https://flag.example.com/", true)

		ov := readJSONMap(t, doReq(t, http.MethodGet, local+"/api/v1/overview", nil, map[string]string{"Cookie": cookie}))
		srv := ov["server"].(map[string]any)
		if srv["publicUrl"] != "https://flag.example.com" || srv["mcpUrl"] != "https://flag.example.com/mcp" || srv["publicUrlLocked"] != true {
			t.Fatalf("locked overview server = %+v", srv)
		}

		st, _ := config.ReadSettings()
		config.SetPath(st, "server.public_url", "https://settings.example.com")
		_, _ = config.WriteSettings(st)

		authMeta := readJSONMap(t, doReq(t, http.MethodGet, local+"/.well-known/oauth-authorization-server", nil, nil))
		if authMeta["issuer"] != "https://flag.example.com" {
			t.Fatalf("locked issuer changed to %v", authMeta["issuer"])
		}
	})
}
