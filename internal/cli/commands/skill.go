// `skill` command: explicit form of --skill.
package commands

import (
	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/skill"
)

// SkillCommand returns the declarative `skill` command definition.
func SkillCommand(getRoot func() *cli.Command) *cli.Command {
	m := app.GetManifest()
	return &cli.Command{
		Name:        "skill",
		Description: "Print the embedded documentation, whole or by topic. Same effect as --skill.",
		Arguments: []cli.ArgumentDefinition{
			{
				Name:        "topic",
				Description: "Desired section. Without it, prints everything.",
				Values:      skill.Topics,
			},
		},
		Examples: []string{m.Bin + " skill", m.Bin + " skill mcp", m.Bin + " --skill cli"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			topic := ""
			if len(ctx.Args) > 0 {
				topic = ctx.Args[0]
			}
			text, err := skill.SkillText(getRoot(), topic)
			if err != nil {
				return cli.Result{}, err
			}
			topicLabel := topic
			if topicLabel == "" {
				topicLabel = "all"
			}
			return cli.Result{
				Data: map[string]any{"topic": topicLabel, "markdown": text},
				Text: text,
			}, nil
		},
	}
}
