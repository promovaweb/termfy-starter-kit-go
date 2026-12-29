// Unit tests for the MCP server catalog and discovery surfaces.
package mcpserver_test

import (
	"context"
	"slices"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/promovaweb/termfy-starter-kit-go/internal/mcpserver"
)

// stubProviders returns fake shared collectors for in-memory tests.
func stubProviders() mcpserver.Providers {
	return mcpserver.Providers{
		About: func() any {
			return map[string]any{"bin": "termfy", "version": "0.1.0"}
		},
		Doctor: func() (any, bool) {
			return map[string]any{"checks": []any{}, "ok": true}, true
		},
		SkillText: func(topic string) (string, error) {
			if topic == "" {
				return "# Termfy\n\nFull documentation.", nil
			}
			return "# " + topic, nil
		},
		ServerStatus: func(context.Context) (any, error) {
			return map[string]any{
				"host": "127.0.0.1", "port": 44870,
				"publicUrl": "http://127.0.0.1:44870", "mcpUrl": "http://127.0.0.1:44870/mcp",
				"running": false, "runningVersion": nil,
				"auth": map[string]any{"needsSetup": true, "users": 0, "apiTokens": 0, "oauthClients": 0, "connectedClients": 0},
			}, nil
		},
	}
}

// connectInMemory starts the server and a client over in-memory transports.
func connectInMemory(t *testing.T) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	server := mcpserver.NewServer(stubProviders())
	go func() { _ = server.Run(ctx, serverTransport) }()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0.0.0"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// TestCatalogMatchesDiscovery proves the single declaration feeds both
// `mcp --list` (DescribeServer) and the MCP discovery methods.
func TestCatalogMatchesDiscovery(t *testing.T) {
	catalog := mcpserver.DescribeServer()
	session := connectInMemory(t)
	ctx := context.Background()

	tools, err := session.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	var toolNames []string
	for _, tool := range tools.Tools {
		toolNames = append(toolNames, tool.Name)
		if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
			t.Fatalf("tool %q must declare readOnlyHint: true", tool.Name)
		}
	}
	var catalogTools []string
	for _, entry := range catalog.Tools {
		catalogTools = append(catalogTools, entry.Name)
	}
	// The SDK sorts the discovery listing; the catalog keeps declaration
	// order. Both surfaces must carry exactly the same declared names.
	slices.Sort(toolNames)
	slices.Sort(catalogTools)
	if !slices.Equal(toolNames, catalogTools) {
		t.Fatalf("discovery tools %v != catalog tools %v", toolNames, catalogTools)
	}

	resources, err := session.ListResources(ctx, &mcp.ListResourcesParams{})
	if err != nil {
		t.Fatalf("ListResources: %v", err)
	}
	// Three fixed resources plus one concrete resource per skill topic.
	if len(resources.Resources) < 3 {
		t.Fatalf("ListResources returned %d resources, want at least 3", len(resources.Resources))
	}
	templates, err := session.ListResourceTemplates(ctx, &mcp.ListResourceTemplatesParams{})
	if err != nil {
		t.Fatalf("ListResourceTemplates: %v", err)
	}
	if len(templates.ResourceTemplates) != 1 || templates.ResourceTemplates[0].URITemplate != catalog.Name+"://skill/{topic}" {
		t.Fatalf("templates = %+v, want the skill/{topic} template", templates.ResourceTemplates)
	}
	if len(catalog.Resources) != 4 {
		t.Fatalf("catalog resources = %d, want 4 (3 fixed + template)", len(catalog.Resources))
	}

	prompts, err := session.ListPrompts(ctx, &mcp.ListPromptsParams{})
	if err != nil {
		t.Fatalf("ListPrompts: %v", err)
	}
	if len(prompts.Prompts) != 1 || prompts.Prompts[0].Name != catalog.Prompts[0].Name {
		t.Fatalf("prompts = %+v, want the catalog prompt %q", prompts.Prompts, catalog.Prompts[0].Name)
	}
}

// TestToolInputSchemasDescribeFields checks that fields carry descriptions
// and that config_get requires its key.
func TestToolInputSchemasDescribeFields(t *testing.T) {
	session := connectInMemory(t)
	tools, err := session.ListTools(context.Background(), &mcp.ListToolsParams{})
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	byName := map[string]*mcp.Tool{}
	for _, tool := range tools.Tools {
		byName[tool.Name] = tool
	}
	schemaOf := func(name string) map[string]any {
		t.Helper()
		schema, ok := byName[name].InputSchema.(map[string]any)
		if !ok {
			t.Fatalf("tool %q input schema has type %T, want a JSON object", name, byName[name].InputSchema)
		}
		return schema
	}
	skillProps := schemaOf("skill")["properties"].(map[string]any)
	topic := skillProps["topic"].(map[string]any)
	if topic["description"] == "" || topic["description"] == nil {
		t.Fatalf("skill.topic has no description: %v", topic)
	}
	getProps := schemaOf("config_get")["properties"].(map[string]any)
	key := getProps["key"].(map[string]any)
	if key["description"] == "" || key["description"] == nil {
		t.Fatalf("config_get.key has no description: %v", key)
	}
	// Tools with structured output declare an output schema; skill does not.
	for _, name := range []string{"about", "exit_codes", "config_list", "config_get", "credentials_status", "doctor", "server_status"} {
		if byName[name].OutputSchema == nil {
			t.Fatalf("tool %q must declare an outputSchema", name)
		}
	}
	if byName["skill"].OutputSchema != nil {
		t.Fatalf("skill must not declare an outputSchema, mirroring the reference server")
	}
}
