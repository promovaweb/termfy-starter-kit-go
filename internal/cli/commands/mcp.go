// `mcp` command: Model Context Protocol server over stdio.
//
// The process then speaks JSON-RPC on stdin/stdout, so nothing else may be
// written to stdout. Diagnostics go to stderr. The command only returns when
// the client closes the transport (EOF on stdin), or on Ctrl+C.
package commands

import (
	"context"
	"fmt"
	"strings"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/mcpserver"
	"github.com/promovaweb/termfy-starter-kit-go/internal/server"
	"github.com/promovaweb/termfy-starter-kit-go/internal/skill"
)

// MCPCommand returns the declarative `mcp` command definition.
func MCPCommand(getRoot func() *cli.Command) *cli.Command {
	m := app.GetManifest()
	return &cli.Command{
		Name:        "mcp",
		Description: "Start the MCP server (stdio) with tools, resources and prompts for agents.",
		LongDescription: fmt.Sprintf(
			"Configure in the MCP client: { \"command\": %q, \"args\": [\"mcp\"] }.\n"+
				"Run %q to see the registered tools, resources and prompts.\n"+
				"No tool returns the value of a credential.",
			m.Bin,
			m.Bin+" mcp --list",
		),
		Options: []cli.OptionDefinition{
			{
				Name:        "--list",
				Description: "Instead of starting the server, list registered tools, resources and prompts and exit.",
			},
		},
		ExitCodes: []app.ExitCode{app.ExitMCP},
		Examples:  []string{m.Bin + " mcp", m.Bin + " mcp --list --json"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			if ctx.Options.Bool("list") {
				d := mcpserver.DescribeServer()
				return cli.Result{
					Data: d,
					TextFunc: func() string {
						lines := []string{
							fmt.Sprintf("MCP server %s v%s", d.Name, d.Version),
							"",
							"Tools:",
						}
						for _, t := range d.Tools {
							lines = append(lines, fmt.Sprintf("  %s  %s", t.Name, t.Description))
						}
						lines = append(lines, "", "Resources:")
						for _, r := range d.Resources {
							lines = append(lines, fmt.Sprintf("  %s  %s", r.URI, r.Description))
						}
						lines = append(lines, "", "Prompts:")
						for _, p := range d.Prompts {
							lines = append(lines, fmt.Sprintf("  %s  %s", p.Name, p.Description))
						}
						return strings.Join(lines, "\n")
					},
				}, nil
			}
			providers := mcpserver.Providers{
				About: func() any { return AboutData() },
				Doctor: func() (any, bool) {
					report := CollectDoctorChecks()
					return report, report.OK
				},
				SkillText: func(topic string) (string, error) {
					return skill.SkillText(getRoot(), topic)
				},
				ServerStatus: func(c context.Context) (any, error) {
					return server.Status(c, 0)
				},
			}
			if err := mcpserver.RunStdio(providers, ctx.StderrRaw); err != nil {
				return cli.Result{}, app.ErrMCP(fmt.Sprintf("Failed to start the MCP server: %s", err.Error()))
			}
			return cli.Result{Data: map[string]any{"closed": true}, Text: "", SuppressOutput: true}, nil
		},
	}
}
