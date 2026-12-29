//go:build termfytemplate

// Command stub. Copy to internal/cli/commands/<name>.go, adjust the imports
// (they point to internal/ from template/) and register it in Root
// (internal/cli/commands/root.go).
//
// Checklist:
//   - every option and argument has a description;
//   - examples start with the binary name;
//   - ExitCodes lists the families the command can return;
//   - Data is serializable and Text is readable;
//   - secrets are read with the vault, never from arguments.
//
// The termfytemplate build tag keeps this stub out of the binary. The test in
// template/ compiles it with that tag, so a broken internal API fails there.
package command

import (
	"strconv"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
)

// ExampleCommand returns the example command definition.
func ExampleCommand() *cli.Command {
	m := app.GetManifest()
	return &cli.Command{
		Name:            "example",
		Description:     "Describe in one line what the command does.",
		LongDescription: "Optional paragraph with details, prerequisites and side effects.",
		Arguments: []cli.ArgumentDefinition{
			{Name: "target", Description: "What the command processes.", Required: true},
		},
		Options: []cli.OptionDefinition{
			{Name: "--force", Aliases: []string{"-f"}, Description: "Run without confirmation."},
			{Name: "--limit", Argument: &cli.OptionArgument{Name: "n"}, Description: "Maximum number of items.", Default: "10"},
		},
		ExitCodes: []app.ExitCode{app.ExitNotFound, app.ExitNetworkOrAPI},
		Examples:  []string{m.Bin + " example file.txt", m.Bin + " example file.txt --limit 5 --json"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			target := ctx.Args[0]
			limit := 10
			if raw := ctx.Options.String("limit"); raw != "" {
				n, err := strconv.Atoi(raw)
				if err != nil || n <= 0 {
					return cli.Result{}, app.ErrUsage("--limit must be a number greater than zero.")
				}
				limit = n
			}
			// Real work goes here. Use ctx.Stderr for progress in text mode.
			items := []string{target}
			if len(items) > limit {
				items = items[:limit]
			}
			data := map[string]any{"target": target, "limit": limit, "items": items}
			return cli.Result{
				Data: data,
				TextFunc: func() string {
					rows := make([][2]string, len(items))
					for i, item := range items {
						rows[i] = [2]string{strconv.Itoa(i + 1), item}
					}
					return cli.Table(rows)
				},
			}, nil
		},
	}
}
