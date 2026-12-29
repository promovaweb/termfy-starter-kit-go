// Prompts: conversation templates that help the agent operate the binary.
//
// The skeleton ships a single guidance prompt; derived projects add
// domain-specific ones.
package mcpserver

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

// operatePromptName is the registered name of the guidance prompt.
const operatePromptName = "operate"

// operateCatalogDescription is the short catalog description of the operate prompt.
const operateCatalogDescription = "Guides the agent to read the documentation and run a task through the CLI."

// registerPrompts registers the operate prompt.
func registerPrompts(server *mcp.Server) {
	m := app.GetManifest()
	server.AddPrompt(&mcp.Prompt{
		Name:        operatePromptName,
		Title:       fmt.Sprintf("Operate %s", m.Title),
		Description: "Builds an instruction for the agent to read the embedded documentation and complete a task using the CLI with --json.",
		Arguments: []*mcp.PromptArgument{
			{Name: "task", Description: "What the user wants to do with the binary.", Required: true},
		},
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		task := ""
		if req.Params != nil {
			task = req.Params.Arguments["task"]
		}
		if task == "" {
			return nil, fmt.Errorf("argument \"task\" is required")
		}
		text := fmt.Sprintf(
			"You will operate the %q binary (v%s). "+
				"First call the \"skill\" tool with topic \"cli\" to learn the commands, options and exit codes. "+
				"Then run the needed commands always with the --json option and handle the exit code: 0 is success, "+
				"2 is usage error, 3 configuration, 4 credentials. Never ask the user for a credential value in chat; "+
				"tell them to run \"%s credentials set <name>\" in their own terminal.\n\nTask: %s",
			m.Bin, m.Version, m.Bin, task,
		)
		return &mcp.GetPromptResult{
			Messages: []*mcp.PromptMessage{
				{Role: "user", Content: &mcp.TextContent{Text: text}},
			},
		}, nil
	})
}
