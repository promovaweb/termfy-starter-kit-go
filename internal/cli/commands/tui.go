// `tui` command: terminal user interface.
//
// Opens the Bubble Tea interface with the tabs of internal/tui/screens. The
// tabs use the same collectors as the CLI (AboutData, the embedded
// documentation), injected through screens.Deps. Without a TTY on stdin and
// stdout it returns ExitNoTTY (code 8).
package commands

import (
	"errors"
	"fmt"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/skill"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui/screens"
)

// TUIDeps returns the collectors the TUI tabs share with the CLI.
func TUIDeps(getRoot func() *cli.Command) screens.Deps {
	return screens.Deps{
		About: func() screens.AboutInfo {
			d := AboutData()
			return screens.AboutInfo{
				Bin: d.Bin, Title: d.Title, Version: d.Version, Description: d.Description,
				Author: d.Author, Site: d.Site, Repository: d.Repository, License: d.License,
				Executable: d.Executable, Runtime: d.Runtime, Platform: d.Platform, PID: d.PID,
				DataDir: d.DataDir, Links: d.Links, Credits: d.Credits,
			}
		},
		SkillText: func(topic string) (string, error) { return skill.SkillText(getRoot(), topic) },
		Topics:    skill.Topics,
	}
}

// TUICommand returns the declarative `tui` command definition.
func TUICommand(getRoot func() *cli.Command) *cli.Command {
	m := app.GetManifest()
	return &cli.Command{
		Name:        "tui",
		Description: "Open the terminal interface. Requires a TTY.",
		Options: []cli.OptionDefinition{
			{
				Name: "--tab",
				Argument: &cli.OptionArgument{
					Name:   "tab",
					Values: screens.IDs,
				},
				Description: "Initial tab. Overrides tui.initialTab from settings.toml.",
			},
		},
		ExitCodes:   []app.ExitCode{app.ExitNoTTY, app.ExitInterrupted},
		Interactive: true,
		Examples:    []string{m.Bin, m.Bin + " tui --tab about"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			if !ctx.Interactive {
				return cli.Result{}, app.ErrNoTTY(
					fmt.Sprintf("The TUI needs an interactive terminal. Use %q for the commands.", m.Bin+" --help"),
				)
			}
			err := tui.Start(tui.StartOptions{
				Screens:    screens.All(TUIDeps(getRoot)),
				InitialTab: ctx.Options.String("tab"),
			})
			if errors.Is(err, tui.ErrInterrupted) {
				return cli.Result{}, app.NewError(app.ExitInterrupted, "The TUI was interrupted.")
			}
			if err != nil {
				return cli.Result{}, app.NewError(app.ExitGenericError, "The TUI stopped: "+err.Error())
			}
			return cli.Result{Data: map[string]any{"closed": true}, Text: "", SuppressOutput: true}, nil
		},
	}
}
