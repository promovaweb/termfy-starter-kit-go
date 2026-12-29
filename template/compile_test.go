//go:build termfytemplate

// Compile test for every template stub. Run with:
//
//	go test -tags termfytemplate ./template/...
//
// Without the tag the stubs stay out of the binary and this test does not run.
package template_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/mcpserver"
	"github.com/promovaweb/termfy-starter-kit-go/internal/server"
	templcommand "github.com/promovaweb/termfy-starter-kit-go/template/command"
	templdb "github.com/promovaweb/termfy-starter-kit-go/template/db"
	templscreen "github.com/promovaweb/termfy-starter-kit-go/template/screen"
	templtool "github.com/promovaweb/termfy-starter-kit-go/template/tool"
)

// TestStubsCompile references the stub entry points so a broken internal API
// fails this test instead of surprising the first derived project.
func TestStubsCompile(t *testing.T) {
	if cmd := templcommand.ExampleCommand(); cmd == nil || cmd.Name != "example" {
		t.Fatalf("command stub: %v", cmd)
	}
	if cmd := templdb.DBCommand(); cmd == nil || cmd.Name != "db" {
		t.Fatalf("db command stub: %v", cmd)
	}
	if s := templscreen.NewExample(); s == nil || s.ID() != "example" {
		t.Fatalf("screen stub: %v", s)
	}
	// RegisterExampleTools needs a server; referencing it checks its signature.
	_ = templtool.RegisterExampleTools
}

// TestTemplateToolAppearsInAPIV1Tools proves that a new MCP tool registered
// from template/tool is automatically exposed by GET /api/v1/tools and
// callable through POST /api/v1/tools/:name.
func TestTemplateToolAppearsInAPIV1Tools(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")

	created, err := auth.CreateApiToken("template-test", []auth.Scope{auth.ScopeRead, auth.ScopeWrite}, "")
	if err != nil {
		t.Fatalf("create api token: %v", err)
	}

	ctx, err := server.NewContext(server.Options{Host: "127.0.0.1", HasHost: true, Port: 0, HasPort: true})
	if err != nil {
		t.Fatalf("new context: %v", err)
	}
	handler, closeBridge, err := server.NewHandler(ctx, server.Options{
		Providers: mcpserver.Providers{
			ExtraTools: templtool.RegisterExampleTools,
		},
		DisableWeb: true,
		DisableLog: true,
	})
	if err != nil {
		t.Fatalf("new handler: %v", err)
	}
	defer func() { _ = closeBridge() }()

	// 1. GET /api/v1/tools lists example_query.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tools", nil)
	req.Header.Set("Authorization", "Bearer "+created.Token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/tools status=%d body=%s", rec.Code, rec.Body.String())
	}
	var listBody []struct {
		Name     string `json:"name"`
		ReadOnly bool   `json:"readOnly"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listBody); err != nil {
		t.Fatalf("decode tools: %v", err)
	}
	found := false
	for _, tool := range listBody {
		if tool.Name == "example_query" {
			found = true
			if !tool.ReadOnly {
				t.Fatal("example_query should report readOnly=true")
			}
		}
	}
	if !found {
		t.Fatalf("example_query not found in /api/v1/tools: %s", rec.Body.String())
	}

	// 2. POST /api/v1/tools/example_query invokes it and returns structured data.
	callReq := httptest.NewRequest(http.MethodPost, "/api/v1/tools/example_query", bytes.NewBufferString(`{"target":"alpha","limit":2}`))
	callReq.Header.Set("Authorization", "Bearer "+created.Token)
	callReq.Header.Set("Content-Type", "application/json")
	callRec := httptest.NewRecorder()
	handler.ServeHTTP(callRec, callReq)
	if callRec.Code != http.StatusOK {
		t.Fatalf("POST /api/v1/tools/example_query status=%d body=%s", callRec.Code, callRec.Body.String())
	}
	var callBody struct {
		IsError bool           `json:"isError"`
		Data    map[string]any `json:"data"`
	}
	if err := json.Unmarshal(callRec.Body.Bytes(), &callBody); err != nil {
		t.Fatalf("decode call: %v", err)
	}
	if callBody.IsError || callBody.Data["target"] != "alpha" || callBody.Data["state"] != "ok" {
		t.Fatalf("unexpected tool result: %+v", callBody)
	}
}
