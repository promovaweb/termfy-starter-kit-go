// Base tools: binary identity, exit codes and documentation.
//
// Every derived project keeps these, because they let an agent discover
// what the binary does without leaving the protocol.
package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/skill"
)

const emptyInputSchema = `{"type":"object","properties":{},"additionalProperties":false}`

const aboutOutputSchema = `{"type":"object","properties":{"bin":{"type":"string"},"title":{"type":"string"},"version":{"type":"string"},"description":{"type":"string"},"author":{"type":"string"},"site":{"type":"string"},"repository":{"type":"string"},"license":{"type":"string"},"executable":{"type":"string"},"runtime":{"type":"string"},"platform":{"type":"string"},"pid":{"type":"integer"},"dataDir":{"type":"string"},"links":{"type":"array","items":{"type":"object","properties":{"label":{"type":"string"},"url":{"type":"string"}},"required":["label","url"]}},"credits":{"type":"array","items":{"type":"object","properties":{"name":{"type":"string"},"role":{"type":"string"},"url":{"type":"string"}},"required":["name","role","url"]}}},"required":["bin","title","version","description","author","site","repository","license","executable","runtime","platform","pid","dataDir","links","credits"]}`

const exitCodesOutputSchema = `{"type":"object","properties":{"codes":{"type":"array","items":{"type":"object","properties":{"code":{"type":"integer"},"name":{"type":"string"},"description":{"type":"string"}},"required":["code","name","description"]}}},"required":["codes"]}`

// baseToolDefs declares the about, exit_codes and skill tools.
func baseToolDefs(p Providers) []toolDef {
	return []toolDef{
		{
			name:               "about",
			title:              "About the binary",
			catalogDescription: "Version, executable, runtime, platform and credits of the binary.",
			description:        "Returns version, executable path, runtime, platform, data directory and credits.",
			inputSchema:        emptyInputSchema,
			outputSchema:       aboutOutputSchema,
			annotations:        readOnly(),
			handler: func(_ context.Context, _ json.RawMessage) (*mcp.CallToolResult, error) {
				if p.About == nil {
					return errorResult("Tool is not available."), nil
				}
				return structuredResult(p.About(), false)
			},
		},
		{
			name:               "exit_codes",
			title:              "Exit codes",
			catalogDescription: "Process exit-code table.",
			description:        "Lists the CLI exit codes with symbolic name and description. 0 is success.",
			inputSchema:        emptyInputSchema,
			outputSchema:       exitCodesOutputSchema,
			annotations:        readOnly(),
			handler: func(_ context.Context, _ json.RawMessage) (*mcp.CallToolResult, error) {
				data := map[string]any{"codes": app.ExitCodeDescriptions()}
				return structuredResult(data, false)
			},
		},
		{
			name:               "skill",
			title:              "Embedded documentation",
			catalogDescription: "Embedded documentation, whole or by topic.",
			description: "Returns the binary documentation in Markdown. Without a topic, returns everything. " +
				"Topics: " + strings.Join(skill.Topics, ", ") + ". Read \"cli\" before suggesting commands to the user.",
			inputSchema: fmt.Sprintf(
				`{"type":"object","properties":{"topic":{"type":"string","enum":[%s],"description":"Desired section. Omit for everything."}},"additionalProperties":false}`,
				quotedTopics(),
			),
			annotations: readOnly(),
			handler: func(_ context.Context, args json.RawMessage) (*mcp.CallToolResult, error) {
				var input struct {
					Topic *string `json:"topic"`
				}
				if err := json.Unmarshal(args, &input); err != nil {
					return errorResult("Invalid arguments: expected an object with an optional \"topic\" string."), nil
				}
				topic := ""
				if input.Topic != nil {
					topic = *input.Topic
				}
				if topic != "" && !slices.Contains(skill.Topics, topic) {
					return errorResult(fmt.Sprintf("Unknown topic: %s. Accepted: %s.", topic, strings.Join(skill.Topics, ", "))), nil
				}
				if p.SkillText == nil {
					return errorResult("Tool is not available."), nil
				}
				text, err := p.SkillText(topic)
				if err != nil {
					if appErr := app.AsError(err); appErr != nil {
						return errorResult(appErr.Message), nil
					}
					return errorResult("Failed to read the documentation."), nil
				}
				return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
			},
		},
	}
}

// quotedTopics renders the skill topics as a JSON array of quoted strings.
func quotedTopics() string {
	parts := make([]string, len(skill.Topics))
	for i, t := range skill.Topics {
		parts[i] = fmt.Sprintf("%q", t)
	}
	return strings.Join(parts, ",")
}
