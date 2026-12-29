// Doctor tool: read-only environment diagnostics shared with the CLI.
//
// The same collector behind the `doctor` command feeds this tool, so both
// surfaces report identical checks. It never writes files and never
// returns credential values.
package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
)

const doctorDescription = "Diagnose runtime, terminal and configuration health. Returns checks and ok without credential values or file changes."

const doctorOutputSchema = `{"type":"object","properties":{"checks":{"type":"array","items":{"type":"object","properties":{"name":{"type":"string"},"status":{"type":"string","enum":["ok","warn","fail"]},"detail":{"type":"string"}},"required":["name","status","detail"]}},"ok":{"type":"boolean"}},"required":["checks","ok"]}`

// doctorToolDefs declares the doctor tool.
func doctorToolDefs(p Providers) []toolDef {
	return []toolDef{
		{
			name:               "doctor",
			title:              "Environment diagnostics",
			catalogDescription: doctorDescription,
			description:        doctorDescription,
			inputSchema:        emptyInputSchema,
			outputSchema:       doctorOutputSchema,
			annotations:        readOnly(),
			handler: func(_ context.Context, _ json.RawMessage) (*mcp.CallToolResult, error) {
				if p.Doctor == nil {
					return errorResult("Tool is not available."), nil
				}
				data, ok := p.Doctor()
				text := cli.MarshalJSONCompact(data)
				return &mcp.CallToolResult{
					Content:           []mcp.Content{&mcp.TextContent{Text: text}},
					StructuredContent: data,
					IsError:           !ok,
				}, nil
			},
		},
	}
}
