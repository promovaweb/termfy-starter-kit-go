// Cobra command tree builder mounted from the declarative registry.
//
// Constructs the *cobra.Command hierarchy directly from *cli.Command so that
// Cobra owns the command tree structure while Parse enforces the exact
// Termfy option and argument contract (space-separated optional values for
// --skill, no short-flag grouping, global options in any position).
package cli

import (
	"strings"

	"github.com/spf13/cobra"
)

// BuildCobraTree constructs a *cobra.Command tree mirroring root and all its subcommands.
func BuildCobraTree(root *Command) *cobra.Command {
	return buildCobraNode(root, true)
}

func buildCobraNode(cmd *Command, isRoot bool) *cobra.Command {
	c := &cobra.Command{
		Use:                cmd.Name,
		Aliases:            append([]string(nil), cmd.Aliases...),
		Short:              cmd.Description,
		Long:               cmd.LongDescription,
		Hidden:             cmd.Hidden,
		SilenceErrors:      true,
		SilenceUsage:       true,
		DisableFlagParsing: true,
	}

	if isRoot {
		for _, opt := range GlobalOptions() {
			registerCobraFlag(c, opt, true)
		}
	}
	for _, opt := range cmd.Options {
		registerCobraFlag(c, opt, opt.Recursive)
	}
	for _, sub := range cmd.Subcommands {
		c.AddCommand(buildCobraNode(sub, false))
	}
	return c
}

func registerCobraFlag(c *cobra.Command, opt OptionDefinition, persistent bool) {
	flags := c.Flags()
	if persistent {
		flags = c.PersistentFlags()
	}
	longName := OptionKey(opt.Name)
	if flags.Lookup(longName) != nil {
		return
	}
	short := ""
	for _, alias := range opt.Aliases {
		if strings.HasPrefix(alias, "-") && !strings.HasPrefix(alias, "--") && len(alias) == 2 {
			short = alias[1:]
			break
		}
	}
	if opt.Argument != nil {
		defVal, _ := opt.Default.(string)
		if short != "" {
			flags.StringP(longName, short, defVal, opt.Description)
		} else {
			flags.String(longName, defVal, opt.Description)
		}
	} else {
		defVal, _ := opt.Default.(bool)
		if short != "" {
			flags.BoolP(longName, short, defVal, opt.Description)
		} else {
			flags.Bool(longName, defVal, opt.Description)
		}
	}
	if opt.Hidden {
		_ = flags.MarkHidden(longName)
	}
}
