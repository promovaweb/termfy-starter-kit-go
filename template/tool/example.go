//go:build termfytemplate

// MCP tool stub. Copy to internal/mcpserver/tools_<name>.go, adjust the
// imports and declare the tool in buildToolDefs (internal/mcpserver/server.go)
// following the groups in tools_base.go, tools_config.go and tools_doctor.go.
//
// Rules: every input field has a description in the schema; the description
// says when to use the tool and what it returns; the text content equals the
// structured content; never echo secrets; expected failures use isError.
//
// The termfytemplate build tag keeps this stub out of the binary. The test in
// template/ compiles it with that tag.
package tool

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ExampleInput is the input of the example_query tool.
type ExampleInput struct {
	Target string `json:"target" jsonschema:"Target identifier."`
	Limit  int    `json:"limit,omitempty" jsonschema:"Maximum number of items. Default 10."`
}

// ExampleOutput is the output of the example_query tool.
type ExampleOutput struct {
	Target string   `json:"target"`
	State  string   `json:"state"`
	Items  []string `json:"items"`
}

// RegisterExampleTools registers the example_query tool on the server.
func RegisterExampleTools(server *mcp.Server) {
	mcp.AddTool(server, &mcp.Tool{
		Name:        "example_query",
		Title:       "Query example",
		Description: "Use when the user asks for information about a target. Returns target, state and the items found.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, _ *mcp.CallToolRequest, input ExampleInput) (*mcp.CallToolResult, ExampleOutput, error) {
		limit := input.Limit
		if limit <= 0 {
			limit = 10
		}
		items := []string{input.Target}
		if len(items) > limit {
			items = items[:limit]
		}
		return nil, ExampleOutput{Target: input.Target, State: "ok", Items: items}, nil
	})
}
