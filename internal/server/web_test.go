// Tests matching tests/server-web.test.ts from the Bun kit:
// fs.FS asset serving, client route fallback including /oauth/consent,
// immutable hashed assets, 404 on missing assets, placeholder page when
// WebFS is nil, and backend paths never falling back to HTML.
package server_test

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/promovaweb/termfy-starter-kit-go/internal/server"
)

func TestEmbeddedWebFS(t *testing.T) {
	isolateHome(t)
	fsys := fstest.MapFS{
		"index.html":        &fstest.MapFile{Data: []byte("<!doctype html><title>app</title><script>window.__t=1;</script><div id=root></div>")},
		"assets/app-abc.js": &fstest.MapFile{Data: []byte("console.log(1)")},
	}
	ts, _ := newTestServer(t, server.Options{WebFS: fsys})
	base := ts.URL

	for _, p := range []string{"/", "/tokens", "/oauth/consent?request_id=x", "/login"} {
		resp := doReq(t, http.MethodGet, base+p, nil, nil)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("%s status = %d, want 200", p, resp.StatusCode)
		}
		if !strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
			t.Fatalf("%s content-type = %q", p, resp.Header.Get("Content-Type"))
		}
		if resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s cache-control = %q, want no-store", p, resp.Header.Get("Cache-Control"))
		}
		if !strings.Contains(resp.Header.Get("Content-Security-Policy"), "'sha256-") {
			t.Fatalf("%s CSP missing inline script hash: %q", p, resp.Header.Get("Content-Security-Policy"))
		}
	}

	asset := doReq(t, http.MethodGet, base+"/assets/app-abc.js", nil, nil)
	etag := asset.Header.Get("ETag")
	asset.Body.Close()
	if asset.StatusCode != 200 || !strings.Contains(asset.Header.Get("Cache-Control"), "immutable") {
		t.Fatalf("asset: status=%d cache=%q", asset.StatusCode, asset.Header.Get("Cache-Control"))
	}

	notMod := doReq(t, http.MethodGet, base+"/assets/app-abc.js", nil, map[string]string{"If-None-Match": etag})
	notMod.Body.Close()
	if notMod.StatusCode != 304 {
		t.Fatalf("ETag 304 = %d", notMod.StatusCode)
	}

	missing := doReq(t, http.MethodGet, base+"/assets/missing.js", nil, nil)
	missing.Body.Close()
	if missing.StatusCode != 404 {
		t.Fatalf("missing asset = %d, want 404", missing.StatusCode)
	}

	api404 := doReq(t, http.MethodGet, base+"/api/v1/nothing", nil, nil)
	api404.Body.Close()
	if api404.StatusCode != 404 || !strings.Contains(api404.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("api 404: status=%d ct=%q", api404.StatusCode, api404.Header.Get("Content-Type"))
	}

	oauth404 := doReq(t, http.MethodGet, base+"/oauth/unknown", nil, nil)
	oauth404.Body.Close()
	if oauth404.StatusCode != 404 || !strings.Contains(oauth404.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("oauth 404: status=%d ct=%q", oauth404.StatusCode, oauth404.Header.Get("Content-Type"))
	}
}

var assetSrcRe = regexp.MustCompile(`src="(/assets/[^"]+\.js)"`)

// TestRealEmbeddedApp checks the built React panel served by default:
// client routes, the hashed asset with ETag and the CSP of the real
// index.html, whose inline theme script hashes into the policy.
func TestRealEmbeddedApp(t *testing.T) {
	isolateHome(t)
	ts, _ := newTestServer(t, server.Options{})

	var indexBody string
	for _, p := range []string{"/", "/tools", "/console", "/settings", "/tokens", "/apps", "/credentials", "/docs", "/login", "/oauth/consent?request_id=x", "/rota-qualquer"} {
		resp := doReq(t, http.MethodGet, ts.URL+p, nil, nil)
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
			t.Fatalf("%s: status=%d ct=%q", p, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		if resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: cache=%q", p, resp.Header.Get("Cache-Control"))
		}
		if !strings.Contains(string(raw), `id="root"`) {
			t.Fatalf("%s: body is not the built index.html", p)
		}
		if indexBody == "" {
			indexBody = string(raw)
			wantCSP := server.CSPWithInlineScripts(indexBody)
			if resp.Header.Get("Content-Security-Policy") != wantCSP {
				t.Fatalf("index CSP = %q, want %q", resp.Header.Get("Content-Security-Policy"), wantCSP)
			}
			if !strings.Contains(wantCSP, "'sha256-") {
				t.Fatalf("real index CSP has no inline script hash: %q", wantCSP)
			}
		}
	}

	match := assetSrcRe.FindStringSubmatch(indexBody)
	if match == nil {
		t.Fatalf("real index references no JS asset:\n%s", indexBody)
	}
	asset := doReq(t, http.MethodGet, ts.URL+match[1], nil, nil)
	etag := asset.Header.Get("ETag")
	asset.Body.Close()
	if asset.StatusCode != 200 || !strings.Contains(asset.Header.Get("Cache-Control"), "immutable") || etag == "" {
		t.Fatalf("real asset: status=%d cache=%q etag=%q", asset.StatusCode, asset.Header.Get("Cache-Control"), etag)
	}
	if !strings.Contains(asset.Header.Get("Content-Type"), "javascript") {
		t.Fatalf("real asset content-type = %q", asset.Header.Get("Content-Type"))
	}
	notMod := doReq(t, http.MethodGet, ts.URL+match[1], nil, map[string]string{"If-None-Match": etag})
	notMod.Body.Close()
	if notMod.StatusCode != 304 {
		t.Fatalf("real asset ETag = %d, want 304", notMod.StatusCode)
	}
}

func TestEmbeddedWebPageWhenNoFS(t *testing.T) {
	isolateHome(t)
	ts, _ := newTestServer(t, server.Options{})
	resp := doReq(t, http.MethodGet, ts.URL+"/", nil, nil)
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("embedded app: status=%d ct=%q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if !strings.Contains(string(raw), `id="root"`) || !strings.Contains(string(raw), `name="web-source-hash"`) {
		t.Fatalf("embedded app body is not the built index.html: %q", string(raw))
	}
}
