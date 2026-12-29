// Regression tests from the review of the web server.
package server_test

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/server"
)

func TestWeakPasswordKeepsSetupCode(t *testing.T) {
	isolateHome(t)
	ts, _ := newTestServer(t, server.Options{DisableWeb: true})
	code, err := auth.SetupCode()
	if err != nil {
		t.Fatal(err)
	}
	setup := func(password string) int {
		body := fmt.Sprintf(`{"setupCode":%q,"username":"admin","password":%q}`, code, password)
		res := doReq(t, "POST", ts.URL+"/api/v1/setup", strings.NewReader(body), map[string]string{"Origin": ts.URL, "Content-Type": "application/json"})
		defer res.Body.Close()
		return res.StatusCode
	}
	if got := setup("short"); got != 400 {
		t.Fatalf("weak password = %d", got)
	}
	if got := setup("correct horse battery"); got != 201 {
		t.Fatalf("setup after a weak password = %d", got)
	}
}

func TestConnectReadsSlowBodies(t *testing.T) {
	isolateHome(t)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"ok":true,`)
		w.(http.Flusher).Flush()
		time.Sleep(50 * time.Millisecond)
		_, _ = fmt.Fprintf(w, `"name":%q}`, app.GetManifest().Bin)
	}))
	defer ts.Close()
	report, err := server.CheckServerConnect(context.Background(), server.ConnectOptions{PublicURL: ts.URL, HasPublicURL: true})
	if err != nil {
		t.Fatal(err)
	}
	if c := findCheck(report.Checks, "healthz"); c == nil || c.Status != server.ConnectOK {
		t.Fatalf("healthz = %+v", c)
	}
}

// Ambiguous messages must never let a read token change data.
func TestReadTokenCannotWriteWithAmbiguousJSON(t *testing.T) {
	isolateHome(t)
	ts, _ := newTestServer(t, server.Options{DisableWeb: true})
	token, err := auth.CreateApiToken("reader", []auth.Scope{auth.ScopeRead}, "")
	if err != nil {
		t.Fatal(err)
	}
	args := `"arguments":{"key":"output.format","value":"json"}`
	for _, body := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"config_set",` + args + `}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"about","Name":"config_set",` + args + `}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"config_set","name":"about",` + args + `}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list","Method":"tools/call","params":{"name":"config_set",` + args + `}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"about"},"Params":{"name":"config_set",` + args + `}}`,
	} {
		res := doReq(t, "POST", ts.URL+"/mcp", strings.NewReader(body), map[string]string{
			"Authorization": "Bearer " + token.Token, "Content-Type": "application/json", "Accept": "application/json, text/event-stream"})
		_ = res.Body.Close()
		settings, err := config.ReadSettings()
		if err != nil {
			t.Fatal(err)
		}
		if v, ok := config.GetPath(settings, "output.format"); ok && v == "json" {
			t.Fatalf("a read token changed the settings with %s", body)
		}
	}
}
