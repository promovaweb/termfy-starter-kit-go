// Configuration tools: reading settings.toml and the vault status.
//
// None of them writes or reveals secrets. Configuration writes stay in
// the CLI, where a human confirms them.
package mcpserver

import (
	"context"
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

const configListOutputSchema = `{"type":"object","properties":{"file":{"type":"string"},"values":{"type":"object"},"schema":{"type":"array","items":{"type":"object","properties":{"key":{"type":"string"},"type":{"type":"string"},"default":{},"description":{"type":"string"},"values":{"type":"array","items":{"type":"string"}}},"required":["key","type","default","description"]}}},"required":["file","values","schema"]}`

const configGetOutputSchema = `{"type":"object","properties":{"key":{"type":"string"},"value":{},"exists":{"type":"boolean"}},"required":["key","value","exists"]}`

const credentialsStatusOutputSchema = `{"type":"object","properties":{"file":{"type":"string"},"exists":{"type":"boolean"},"masterKeySource":{"type":"string"},"count":{"type":"integer"},"names":{"type":"array","items":{"type":"string"}}},"required":["file","exists","masterKeySource","count","names"]}`

// configToolDefs declares the config_list, config_get and credentials_status tools.
func configToolDefs() []toolDef {
	return []toolDef{
		{
			name:               "config_list",
			title:              "List configuration",
			catalogDescription: "Every settings.toml key with its effective value.",
			description:        "Lists the settings.toml keys (merged with defaults) and the known schema.",
			inputSchema:        emptyInputSchema,
			outputSchema:       configListOutputSchema,
			annotations:        readOnly(),
			handler: func(_ context.Context, _ json.RawMessage) (*mcp.CallToolResult, error) {
				settings, err := config.ReadSettings()
				if err != nil {
					return errorResult("Failed to read the configuration."), nil
				}
				values := map[string]any{}
				for _, pair := range config.Flatten(settings) {
					values[pair.Key] = pair.Value
				}
				data := map[string]any{
					"file":   config.SettingsPath(),
					"values": values,
					"schema": config.SettingsSchema(),
				}
				return structuredResult(data, false)
			},
		},
		{
			name:               "config_get",
			title:              "Read a configuration key",
			catalogDescription: "Value of a settings.toml key.",
			description:        "Returns the value of a key in dot notation, e.g. output.format.",
			inputSchema:        `{"type":"object","properties":{"key":{"type":"string","minLength":1,"description":"Key in dot notation."}},"required":["key"],"additionalProperties":false}`,
			outputSchema:       configGetOutputSchema,
			annotations:        readOnly(),
			handler: func(_ context.Context, args json.RawMessage) (*mcp.CallToolResult, error) {
				var input struct {
					Key *string `json:"key"`
				}
				if err := json.Unmarshal(args, &input); err != nil || input.Key == nil || *input.Key == "" {
					return errorResult("Invalid arguments: \"key\" is required and must be a non-empty string in dot notation."), nil
				}
				settings, err := config.ReadSettings()
				if err != nil {
					return errorResult("Failed to read the configuration."), nil
				}
				value, ok := config.GetPath(settings, *input.Key)
				data := map[string]any{"key": *input.Key, "value": value, "exists": ok}
				if !ok {
					data["value"] = nil
				}
				return structuredResult(data, !ok)
			},
		},
		{
			name:               "credentials_status",
			title:              "Credentials vault status",
			catalogDescription: "Saved names and master key source, without values.",
			description:        "Reports file, master key source, count and names of credentials. Never returns values.",
			inputSchema:        emptyInputSchema,
			outputSchema:       credentialsStatusOutputSchema,
			annotations:        readOnly(),
			handler: func(_ context.Context, _ json.RawMessage) (*mcp.CallToolResult, error) {
				return structuredResult(config.VaultStatus(), false)
			},
		},
	}
}
