// Contract tests comparing the Go HTTP server against the compiled Bun starter
// kit binary (`termfy-starter-kit-bun/dist/termfy`) route by route: status
// codes, security headers, WWW-Authenticate and JSON body shapes. Skipped when
// the Bun binary is not present on disk.
package server_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/server"
)

func bunBinaryPath() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return ""
	}
	goRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	candidate := filepath.Clean(filepath.Join(goRoot, "..", "termfy-starter-kit-bun", "dist", "termfy"))
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return candidate
	}
	return ""
}

var servingURLRe = regexp.MustCompile(`http://127\.0\.0\.1:\d+`)

func startBunServer(t *testing.T, bunBin, homeDir string) (string, func()) {
	t.Helper()
	cmd := exec.Command(bunBin, "serve", "--host", "127.0.0.1", "--port", "0")
	env := make([]string, 0, len(os.Environ())+3)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, config.HomeVariable()+"=") || strings.HasPrefix(kv, config.MasterKeyVariable()+"=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, config.HomeVariable()+"="+homeDir, "NO_COLOR=1")
	cmd.Env = env
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatalf("StderrPipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start bun serve: %v", err)
	}
	urlCh := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			line := sc.Text()
			if m := servingURLRe.FindString(line); m != "" {
				select {
				case urlCh <- m:
				default:
				}
			}
		}
	}()
	var base string
	select {
	case base = <-urlCh:
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Signal(syscall.SIGTERM)
		_ = cmd.Wait()
		t.Fatalf("timed out waiting for bun serve URL")
	}
	stop := func() {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	}
	return base, stop
}

func jsonKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func TestContractAgainstBunServer(t *testing.T) {
	bunBin := bunBinaryPath()
	if bunBin == "" {
		t.Skip("termfy-starter-kit-bun/dist/termfy not found")
	}

	// Prepare one isolated home with a user + admin API token, shared by both
	// kits sequentially or mirrored in two isolated homes with identical state.
	bunHome := t.TempDir()
	goHome := isolateHome(t)

	// Create admin user & admin token in Bun home via Bun CLI.
	runBun := func(args ...string) string {
		cmd := exec.Command(bunBin, args...)
		env := append([]string{}, os.Environ()...)
		env = append(env, config.HomeVariable()+"="+bunHome, "NO_COLOR=1")
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("bun %v failed: %v\n%s", args, err, string(out))
		}
		return string(out)
	}
	runBun("server", "user", "set", "admin", "--generate")
	tokOut := runBun("server", "token", "create", "contract", "--scope", "read,write,admin", "--json")
	var bunTokEnv struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(tokOut), &bunTokEnv); err != nil || bunTokEnv.Data.Token == "" {
		t.Fatalf("parse bun token: %v\n%s", err, tokOut)
	}
	bunToken := bunTokEnv.Data.Token

	// Create matching admin user & admin token in Go home.
	_, err := auth.CreateUser("admin", "correct horse battery")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	goTok, err := auth.CreateApiToken("contract", []auth.Scope{auth.ScopeRead, auth.ScopeWrite, auth.ScopeAdmin}, "")
	if err != nil {
		t.Fatalf("CreateApiToken: %v", err)
	}
	_ = goHome

	bunBase, stopBun := startBunServer(t, bunBin, bunHome)
	t.Cleanup(stopBun)

	goTS, _ := newTestServer(t, server.Options{DisableWeb: true})
	goBase := goTS.URL

	type probeCase struct {
		name      string
		method    string
		path      string
		body      string
		headers   map[string]string
		withToken bool
	}

	cases := []probeCase{
		{name: "healthz", method: http.MethodGet, path: "/healthz"},
		{name: "session-anon", method: http.MethodGet, path: "/api/v1/session"},
		{name: "about", method: http.MethodGet, path: "/api/v1/about"},
		{name: "openapi", method: http.MethodGet, path: "/api/v1/openapi.json"},
		{name: "overview-unauth", method: http.MethodGet, path: "/api/v1/overview"},
		{name: "overview-auth", method: http.MethodGet, path: "/api/v1/overview", withToken: true},
		{name: "doctor-auth", method: http.MethodGet, path: "/api/v1/doctor", withToken: true},
		{name: "docs-auth", method: http.MethodGet, path: "/api/v1/docs", withToken: true},
		{name: "tools-auth", method: http.MethodGet, path: "/api/v1/tools", withToken: true},
		{name: "config-auth", method: http.MethodGet, path: "/api/v1/config", withToken: true},
		{name: "credentials-auth", method: http.MethodGet, path: "/api/v1/credentials", withToken: true},
		{name: "tokens-auth", method: http.MethodGet, path: "/api/v1/tokens", withToken: true},
		{name: "oauth-clients-auth", method: http.MethodGet, path: "/api/v1/oauth/clients", withToken: true},
		{name: "api-404", method: http.MethodGet, path: "/api/v1/does-not-exist", withToken: true},
		{name: "oauth-as-meta", method: http.MethodGet, path: "/.well-known/oauth-authorization-server"},
		{name: "oauth-pr-meta", method: http.MethodGet, path: "/.well-known/oauth-protected-resource/mcp"},
		{name: "mcp-unauth", method: http.MethodPost, path: "/mcp", body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`, headers: map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}},
		{name: "mcp-get-405", method: http.MethodGet, path: "/mcp", withToken: true},
		{name: "mcp-tools-list", method: http.MethodPost, path: "/mcp", body: `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`, headers: map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}, withToken: true},
	}

	callOne := func(base, tok string, tc probeCase) (int, http.Header, []byte) {
		hdrs := map[string]string{}
		for k, v := range tc.headers {
			hdrs[k] = v
		}
		if tc.withToken {
			hdrs["Authorization"] = "Bearer " + tok
		}
		var body io.Reader
		if tc.body != "" {
			body = bytes.NewReader([]byte(tc.body))
		}
		resp := doReq(t, tc.method, base+tc.path, body, hdrs)
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp.StatusCode, resp.Header, raw
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bStatus, bHdr, bBody := callOne(bunBase, bunToken, tc)
			gStatus, gHdr, gBody := callOne(goBase, goTok.Token, tc)

			if gStatus != bStatus {
				t.Fatalf("status mismatch: go=%d bun=%d\ngo=%s\nbun=%s", gStatus, bStatus, string(gBody), string(bBody))
			}
			for _, secHdr := range []string{"X-Frame-Options", "Referrer-Policy", "X-Content-Type-Options", "Cross-Origin-Opener-Policy", "Content-Security-Policy"} {
				if gHdr.Get(secHdr) != bHdr.Get(secHdr) {
					t.Fatalf("header %s mismatch: go=%q bun=%q", secHdr, gHdr.Get(secHdr), bHdr.Get(secHdr))
				}
			}
			if bCT := bHdr.Get("Content-Type"); bCT != "" {
				if !strings.EqualFold(gHdr.Get("Content-Type"), bCT) {
					t.Fatalf("Content-Type mismatch: go=%q bun=%q", gHdr.Get("Content-Type"), bCT)
				}
			}
			if bWWW := bHdr.Get("WWW-Authenticate"); bWWW != "" {
				normBun := strings.ReplaceAll(bWWW, bunBase, "<BASE>")
				normGo := strings.ReplaceAll(gHdr.Get("WWW-Authenticate"), goBase, "<BASE>")
				if normGo != normBun {
					t.Fatalf("WWW-Authenticate mismatch:\ngo =%q\nbun=%q", normGo, normBun)
				}
			}

			// Compare top-level JSON object keys when both return JSON objects.
			var bObj, gObj map[string]any
			if json.Unmarshal(bBody, &bObj) == nil && bObj != nil {
				if err := json.Unmarshal(gBody, &gObj); err != nil || gObj == nil {
					t.Fatalf("go body is not JSON object: %s", string(gBody))
				}
				bk := strings.Join(jsonKeys(bObj), ",")
				gk := strings.Join(jsonKeys(gObj), ",")
				if gk != bk {
					t.Fatalf("JSON keys mismatch:\ngo =%s\nbun=%s", gk, bk)
				}
			}
		})
	}
}
