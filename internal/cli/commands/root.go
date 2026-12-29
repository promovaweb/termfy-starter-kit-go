// Root of the command registry and top-level CLI runners.
package commands

import (
	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/skill"
)

// Root constructs the root command tree from all registered subcommands.
func Root() *cli.Command {
	m := app.GetManifest()
	var root *cli.Command
	getRoot := func() *cli.Command { return root }

	root = &cli.Command{
		Name:        m.Bin,
		Description: m.Description,
		Subcommands: []*cli.Command{
			TUICommand(getRoot),
			AboutCommand(),
			ConfigCommand(),
			CredentialsCommand(),
			MCPCommand(getRoot),
			ServeCommand(getRoot),
			ServerCommand(),
			SkillCommand(getRoot),
			DoctorCommand(),
			CompletionCommand(getRoot),
		},
		Examples: []string{
			m.Bin,
			m.Bin + " about --json",
			m.Bin + " config set output.format json",
			m.Bin + " credentials set openai.api_key",
			m.Bin + " mcp",
			m.Bin + " serve",
			m.Bin + " server status",
			m.Bin + " --skill",
		},
	}
	return root
}

// Run executes the CLI against the standard process streams.
func Run(argv []string) app.ExitCode {
	return cli.RunCLI(Root(), argv, skill.SkillText)
}

// RunWithIO executes the CLI against explicit IO streams.
func RunWithIO(argv []string, streams cli.IO) app.ExitCode {
	return cli.RunCLIWithIO(Root(), argv, skill.SkillText, streams)
}
