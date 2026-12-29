// Web mode MCP tool: `server_status` reports the configured address, whether
// the web server answers and the authentication counts without secrets.
package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const serverStatusOutputSchema = `{
  "type": "object",
  "properties": {
    "host": { "type": "string" },
    "port": { "type": "integer" },
    "publicUrl": { "type": "string" },
    "mcpUrl": { "type": "string" },
    "running": { "type": "boolean" },
    "runningVersion": { "type": ["string", "null"] },
    "auth": {
      "type": "object",
      "properties": {
        "needsSetup": { "type": "boolean" },
        "users": { "type": "integer" },
        "apiTokens": { "type": "integer" },
        "oauthClients": { "type": "integer" },
        "connectedClients": { "type": "integer" }
      }
    }
  },
  "required": ["host", "port", "publicUrl", "mcpUrl", "running", "auth"]
}`

func serverToolDefs(p Providers) []toolDef {
	return []toolDef{
		{
			name:               "server_status",
			title:              "Web mode status",
			catalogDescription: "Address, running state and authentication counts of the web mode.",
			description:        "Returns host, port, public URL, MCP URL, whether the web server answers and the counts of users, API tokens and OAuth clients. Never returns secrets.",
			inputSchema:        `{"type":"object","properties":{}}`,
			outputSchema:       serverStatusOutputSchema,
			annotations:        readOnly(),
			handler: func(ctx context.Context, _ json.RawMessage) (*mcp.CallToolResult, error) {
				if p.ServerStatus == nil {
					return errorResult("Server status collector is not configured."), nil
				}
				data, err := p.ServerStatus(ctx)
				if err != nil {
					return errorResult("Failed to read server status."), nil
				}
				return structuredResult(data, false)
			},
		},
	}
}
