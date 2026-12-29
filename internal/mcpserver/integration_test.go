// Integration tests: a real SDK client conversation with the compiled
// binary in a subprocess over stdio, plus raw JSON-RPC checks of stdout
// purity, EOF shutdown and cancellation.
package mcpserver_test

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/mcpserver"
)

// buildBinary compiles the binary under test into a temporary directory.
func buildBinary(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("unable to locate module root")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	binPath := filepath.Join(t.TempDir(), "termfy")
	cmd := exec.Command("go", "build", "-o", binPath, ".")
	cmd.Dir = repoRoot
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, string(out))
	}
	return binPath
}

// testEnv returns a subprocess environment with an isolated data directory.
func testEnv(home string) []string {
	env := make([]string, 0, len(os.Environ())+2)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, config.HomeVariable()+"=") || strings.HasPrefix(kv, config.MasterKeyVariable()+"=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, config.HomeVariable()+"="+home, "NO_COLOR=1")
}

// connectBinary starts the compiled binary as an MCP server and connects a client.
func connectBinary(t *testing.T, binPath, home string) *mcp.ClientSession {
	t.Helper()
	cmd := exec.Command(binPath, "mcp")
	cmd.Env = testEnv(home)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.0.0"}, nil)
	session, err := client.Connect(context.Background(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// textOf extracts the first text content of a tool result.
func textOf(t *testing.T, result *mcp.CallToolResult) string {
	t.Helper()
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			return text.Text
		}
	}
	t.Fatalf("result has no text content: %+v", result)
	return ""
}

// structuredMap decodes the structured content of a tool result as an object.
func structuredMap(t *testing.T, result *mcp.CallToolResult) map[string]any {
	t.Helper()
	raw, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("structured content is not an object: %v (%s)", err, raw)
	}
	return out
}

// TestMCPOverStdio exercises listing, every tool, resources, prompts,
// completion, invalid input and credential secrecy against the binary.
func TestMCPOverStdio(t *testing.T) {
	binPath := buildBinary(t)
	home := t.TempDir()

	// Save one credential through the CLI; MCP must never expose its value.
	const secret = "mcp-secret-value-12345"
	setCmd := exec.Command(binPath, "credentials", "set", "demo.token", "--stdin")
	setCmd.Env = testEnv(home)
	setCmd.Stdin = strings.NewReader(secret)
	if out, err := setCmd.CombinedOutput(); err != nil {
		t.Fatalf("credentials set failed: %v\n%s", err, string(out))
	}

	session := connectBinary(t, binPath, home)
	ctx := context.Background()
	catalog := mcpserver.DescribeServer()

	t.Run("lists tools matching the catalog", func(t *testing.T) {
		result, err := session.ListTools(ctx, &mcp.ListToolsParams{})
		if err != nil {
			t.Fatalf("ListTools: %v", err)
		}
		if len(result.Tools) != len(catalog.Tools) {
			t.Fatalf("listed %d tools, catalog has %d", len(result.Tools), len(catalog.Tools))
		}
		listed := map[string]bool{}
		for _, tool := range result.Tools {
			listed[tool.Name] = true
		}
		for _, entry := range catalog.Tools {
			if !listed[entry.Name] {
				t.Fatalf("catalog tool %q is missing from discovery", entry.Name)
			}
		}
	})

	t.Run("calls about", func(t *testing.T) {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "about"})
		if err != nil {
			t.Fatalf("CallTool about: %v", err)
		}
		if result.IsError {
			t.Fatalf("about returned an error: %s", textOf(t, result))
		}
		data := structuredMap(t, result)
		if data["bin"] != catalog.Name || data["version"] != catalog.Version {
			t.Fatalf("about data = %v", data)
		}
	})

	t.Run("calls exit_codes", func(t *testing.T) {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "exit_codes"})
		if err != nil {
			t.Fatalf("CallTool exit_codes: %v", err)
		}
		codes := structuredMap(t, result)["codes"].([]any)
		first := codes[0].(map[string]any)
		if first["code"].(float64) != 0 || first["name"] != "SUCCESS" {
			t.Fatalf("first exit code = %v", first)
		}
	})

	t.Run("calls skill with and without topic", func(t *testing.T) {
		byTopic, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "skill", Arguments: map[string]any{"topic": "mcp"}})
		if err != nil {
			t.Fatalf("CallTool skill mcp: %v", err)
		}
		if !strings.Contains(textOf(t, byTopic), "# MCP") {
			t.Fatalf("skill mcp text does not contain the MCP heading")
		}
		full, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "skill"})
		if err != nil {
			t.Fatalf("CallTool skill: %v", err)
		}
		if !strings.Contains(textOf(t, full), "Embedded documentation") {
			t.Fatalf("full skill text is missing the embedded documentation header")
		}
	})

	t.Run("calls config_list and config_get", func(t *testing.T) {
		list, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "config_list"})
		if err != nil {
			t.Fatalf("CallTool config_list: %v", err)
		}
		data := structuredMap(t, list)
		if data["file"] == "" || data["values"] == nil || data["schema"] == nil {
			t.Fatalf("config_list data = %v", data)
		}
		get, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "config_get", Arguments: map[string]any{"key": "output.format"}})
		if err != nil {
			t.Fatalf("CallTool config_get: %v", err)
		}
		got := structuredMap(t, get)
		if got["exists"] != true || got["value"] != "text" {
			t.Fatalf("config_get output.format = %v", got)
		}
	})

	t.Run("config_get with a nonexistent key is an error result", func(t *testing.T) {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "config_get", Arguments: map[string]any{"key": "no.such.key"}})
		if err != nil {
			t.Fatalf("CallTool config_get missing key: %v", err)
		}
		if !result.IsError {
			t.Fatalf("missing key must set isError, got %+v", result)
		}
		data := structuredMap(t, result)
		if data["exists"] != false || data["value"] != nil {
			t.Fatalf("missing key data = %v", data)
		}
	})

	t.Run("invalid input is an error result", func(t *testing.T) {
		badTopic, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "skill", Arguments: map[string]any{"topic": "nope"}})
		if err != nil {
			t.Fatalf("CallTool skill invalid topic: %v", err)
		}
		if !badTopic.IsError {
			t.Fatalf("invalid topic must set isError")
		}
		missingKey, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "config_get", Arguments: map[string]any{}})
		if err != nil {
			t.Fatalf("CallTool config_get without key: %v", err)
		}
		if !missingKey.IsError {
			t.Fatalf("missing key argument must set isError")
		}
	})

	t.Run("credentials_status never exposes values", func(t *testing.T) {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "credentials_status"})
		if err != nil {
			t.Fatalf("CallTool credentials_status: %v", err)
		}
		data := structuredMap(t, result)
		names, _ := data["names"].([]any)
		found := false
		for _, name := range names {
			if name == "demo.token" {
				found = true
			}
		}
		if !found || data["count"].(float64) != 1 {
			t.Fatalf("credentials_status data = %v", data)
		}
		raw, _ := json.Marshal(result)
		if strings.Contains(string(raw), secret) {
			t.Fatalf("credentials_status leaked the credential value")
		}
	})

	t.Run("calls doctor", func(t *testing.T) {
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "doctor"})
		if err != nil {
			t.Fatalf("CallTool doctor: %v", err)
		}
		data := structuredMap(t, result)
		checks, _ := data["checks"].([]any)
		if len(checks) == 0 {
			t.Fatalf("doctor returned no checks: %v", data)
		}
		if _, hasOK := data["ok"]; !hasOK {
			t.Fatalf("doctor data has no ok field: %v", data)
		}
	})

	t.Run("lists and reads resources", func(t *testing.T) {
		list, err := session.ListResources(ctx, &mcp.ListResourcesParams{})
		if err != nil {
			t.Fatalf("ListResources: %v", err)
		}
		uris := map[string]bool{}
		for _, resource := range list.Resources {
			uris[resource.URI] = true
		}
		for _, want := range []string{catalog.Name + "://about", catalog.Name + "://exit-codes", catalog.Name + "://skill", catalog.Name + "://skill/cli"} {
			if !uris[want] {
				t.Fatalf("ListResources is missing %q: %v", want, uris)
			}
		}
		templates, err := session.ListResourceTemplates(ctx, &mcp.ListResourceTemplatesParams{})
		if err != nil {
			t.Fatalf("ListResourceTemplates: %v", err)
		}
		if len(templates.ResourceTemplates) != 1 {
			t.Fatalf("templates = %d, want 1", len(templates.ResourceTemplates))
		}
		about, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: catalog.Name + "://about"})
		if err != nil {
			t.Fatalf("ReadResource about: %v", err)
		}
		var aboutData map[string]any
		if err := json.Unmarshal([]byte(about.Contents[0].Text), &aboutData); err != nil || aboutData["bin"] != catalog.Name {
			t.Fatalf("about resource = %q (err %v)", about.Contents[0].Text, err)
		}
		topic, err := session.ReadResource(ctx, &mcp.ReadResourceParams{URI: catalog.Name + "://skill/mcp"})
		if err != nil {
			t.Fatalf("ReadResource skill/mcp: %v", err)
		}
		if !strings.Contains(topic.Contents[0].Text, "# MCP") {
			t.Fatalf("skill/mcp resource does not contain the MCP heading")
		}
	})

	t.Run("operate prompt carries the task", func(t *testing.T) {
		prompts, err := session.ListPrompts(ctx, &mcp.ListPromptsParams{})
		if err != nil {
			t.Fatalf("ListPrompts: %v", err)
		}
		if len(prompts.Prompts) != 1 || prompts.Prompts[0].Name != "operate" {
			t.Fatalf("prompts = %+v", prompts.Prompts)
		}
		result, err := session.GetPrompt(ctx, &mcp.GetPromptParams{Name: "operate", Arguments: map[string]string{"task": "list config"}})
		if err != nil {
			t.Fatalf("GetPrompt operate: %v", err)
		}
		text, ok := result.Messages[0].Content.(*mcp.TextContent)
		if !ok || !strings.Contains(text.Text, "list config") {
			t.Fatalf("operate prompt = %+v", result.Messages[0].Content)
		}
	})

	t.Run("completes the skill topic", func(t *testing.T) {
		result, err := session.Complete(ctx, &mcp.CompleteParams{
			Ref:      &mcp.CompleteReference{Type: "ref/resource", URI: catalog.Name + "://skill/{topic}"},
			Argument: mcp.CompleteParamsArgument{Name: "topic", Value: "c"},
		})
		if err != nil {
			t.Fatalf("Complete: %v", err)
		}
		joined := strings.Join(result.Completion.Values, ",")
		if !strings.Contains(joined, "cli") || !strings.Contains(joined, "config") {
			t.Fatalf("completion values = %v", result.Completion.Values)
		}
	})

	t.Run("cancelled call returns an error", func(t *testing.T) {
		cancelled, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := session.CallTool(cancelled, &mcp.CallToolParams{Name: "about"}); err == nil {
			t.Fatalf("a call with a cancelled context must fail")
		}
	})
}

// TestStdoutCarriesOnlyJSONRPCAndEOFExitsZero speaks raw JSON-RPC to the
// binary, checks that every stdout line is a JSON-RPC frame and that
// closing stdin ends the process with exit code 0.
func TestStdoutCarriesOnlyJSONRPCAndEOFExitsZero(t *testing.T) {
	binPath := buildBinary(t)
	home := t.TempDir()
	cmd := exec.Command(binPath, "mcp")
	cmd.Env = testEnv(home)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("StdinPipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start binary: %v", err)
	}
	reader := bufio.NewReader(stdout)
	send := func(line string) {
		t.Helper()
		if _, err := stdin.Write([]byte(line + "\n")); err != nil {
			t.Fatalf("write to stdin: %v", err)
		}
	}
	readFrame := func() map[string]any {
		t.Helper()
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read frame: %v", err)
		}
		var frame map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(line)), &frame); err != nil {
			t.Fatalf("stdout line is not JSON: %q (%v)", line, err)
		}
		if frame["jsonrpc"] != "2.0" {
			t.Fatalf("stdout frame is not JSON-RPC: %q", line)
		}
		return frame
	}

	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"raw-test","version":"0.0.0"}}}`)
	initFrame := readFrame()
	if initFrame["id"].(float64) != 1 {
		t.Fatalf("initialize frame = %v", initFrame)
	}
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	send(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	listFrame := readFrame()
	if listFrame["id"].(float64) != 2 {
		t.Fatalf("tools/list frame = %v", listFrame)
	}

	if err := stdin.Close(); err != nil {
		t.Fatalf("close stdin: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("EOF shutdown must exit with code 0, got %v", err)
		}
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("binary did not exit after stdin EOF")
	}
}
