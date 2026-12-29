// `completion` command: generates standalone shell completion scripts.
package commands

import (
	"fmt"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
)

// CompletionCommand returns the declarative `completion` command definition.
func CompletionCommand(getRoot func() *cli.Command) *cli.Command {
	m := app.GetManifest()
	return &cli.Command{
		Name:        "completion",
		Description: "Print a registry-generated completion script for bash, zsh or fish.",
		LongDescription: fmt.Sprintf(
			"Install for the current session:\nBash: eval \"$('%s' completion bash)\"\nZsh: eval \"$('%s' completion zsh)\"\nFish: %s completion fish | source\nAdd the matching line to your shell startup file for future sessions.",
			m.Bin, m.Bin, m.Bin,
		),
		Arguments: []cli.ArgumentDefinition{
			{
				Name:        "shell",
				Required:    true,
				Values:      cli.CompletionShells(),
				Description: "Shell to generate completion for: bash, zsh or fish.",
			},
		},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			shell := cli.CompletionShell(ctx.Args[0])
			script := cli.GenerateCompletion(getRoot(), shell)
			return cli.Result{
				Data: map[string]any{"shell": string(shell), "script": script},
				Text: script,
			}, nil
		},
	}
}
