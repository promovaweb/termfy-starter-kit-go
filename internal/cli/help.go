// --help rendering built from the declarative command registry.
//
// Produces help for the root and any subcommand including usage, description,
// arguments, local options, global options, subcommands, examples and the
// exit-code table.
package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

func argumentUsage(a ArgumentDefinition) string {
	name := a.Name
	if a.Variadic {
		name += "..."
	}
	if a.Required {
		return "<" + name + ">"
	}
	return "[" + name + "]"
}

func optionLabel(o OptionDefinition) string {
	names := make([]string, 0, len(o.Aliases)+1)
	names = append(names, o.Aliases...)
	names = append(names, o.Name)
	label := strings.Join(names, ", ")
	if o.Argument == nil {
		return label
	}
	arg := "<" + o.Argument.Name + ">"
	if o.Argument.Optional {
		arg = "[" + o.Argument.Name + "]"
	}
	return label + " " + arg
}

func optionDescription(o OptionDefinition) string {
	parts := []string{o.Description}
	if o.Argument != nil && len(o.Argument.Values) > 0 {
		parts = append(parts, Color.Dim("Values: "+strings.Join(o.Argument.Values, ", ")+"."))
	}
	if o.Default != nil {
		parts = append(parts, Color.Dim(fmt.Sprintf("Default: %v.", o.Default)))
	}
	return strings.Join(parts, " ")
}

// UsageLine builds the usage line for a command, e.g. `termfy config set <key> <value> [options]`.
func UsageLine(path []string, command *Command) string {
	m := app.GetManifest()
	parts := make([]string, 0, 2+len(path)+len(command.Arguments))
	parts = append(parts, m.Bin)
	parts = append(parts, path...)
	if len(command.Subcommands) > 0 {
		parts = append(parts, "<subcommand>")
	}
	for _, a := range command.Arguments {
		parts = append(parts, argumentUsage(a))
	}
	if len(command.Options) > 0 || len(GlobalOptions()) > 0 {
		parts = append(parts, "[options]")
	}
	return strings.Join(parts, " ")
}

// ExitCodeTable renders the exit-code table, optionally filtered to base + command codes.
func ExitCodeTable(filter []app.ExitCode) string {
	base := []app.ExitCode{app.ExitSuccess, app.ExitGenericError, app.ExitUsage}
	all := app.ExitCodeDescriptions()
	rows := make([][2]string, 0, len(all))
	for _, d := range all {
		if filter != nil && !slices.Contains(base, d.Code) && !slices.Contains(filter, d.Code) {
			continue
		}
		rows = append(rows, [2]string{fmt.Sprintf("%3d  %s", d.Code, d.Name), d.Description})
	}
	return Table(rows)
}

// RenderHelp renders the full help output for the command at path.
func RenderHelp(root *Command, path []string, command *Command) string {
	m := app.GetManifest()
	isRoot := len(path) == 0

	var title string
	if isRoot {
		title = fmt.Sprintf("%s %s\n%s", Color.Strong(m.Title), Color.Dim("v"+m.Version), m.Description)
	} else {
		full := append([]string{m.Bin}, path...)
		title = fmt.Sprintf("%s\n%s", Color.Strong(strings.Join(full, " ")), command.Description)
	}

	usageBody := "  " + UsageLine(path, command)
	if isRoot {
		usageBody += fmt.Sprintf("\n  %s                      %s", m.Bin, Color.Dim("opens the TUI (no arguments, interactive terminal)"))
		usageBody += fmt.Sprintf("\n  %s mcp                  %s", m.Bin, Color.Dim("starts the MCP server over stdio"))
	}
	usage := Blocks(Section("Usage"), usageBody)

	var longDesc string
	if command.LongDescription != "" {
		longDesc = Blocks(Section("Description"), indentLines(command.LongDescription))
	}

	var argsBlock string
	if len(command.Arguments) > 0 {
		rows := make([][2]string, len(command.Arguments))
		for i, a := range command.Arguments {
			desc := a.Description
			if len(a.Values) > 0 {
				desc += " " + Color.Dim("Values: "+strings.Join(a.Values, ", ")+".")
			}
			rows[i] = [2]string{argumentUsage(a), desc}
		}
		argsBlock = Blocks(Section("Arguments"), Table(rows))
	}

	var subBlock string
	var visibleSubs [][2]string
	for _, sub := range command.Subcommands {
		if sub.Hidden {
			continue
		}
		name := sub.Name
		if len(sub.Aliases) > 0 {
			name = fmt.Sprintf("%s (%s)", sub.Name, strings.Join(sub.Aliases, ", "))
		}
		visibleSubs = append(visibleSubs, [2]string{name, sub.Description})
	}
	if len(visibleSubs) > 0 {
		heading := "Subcommands"
		if isRoot {
			heading = "Commands"
		}
		subBlock = Blocks(Section(heading), Table(visibleSubs))
	}

	var localOptBlock string
	var localRows [][2]string
	for _, op := range command.Options {
		if op.Hidden {
			continue
		}
		localRows = append(localRows, [2]string{optionLabel(op), optionDescription(op)})
	}
	if len(localRows) > 0 {
		localOptBlock = Blocks(Section("Options"), Table(localRows))
	}

	var globalRows [][2]string
	for _, op := range GlobalOptions() {
		if op.Hidden {
			continue
		}
		globalRows = append(globalRows, [2]string{optionLabel(op), optionDescription(op)})
	}
	globalOptBlock := Blocks(Section("Global options"), Table(globalRows))

	var examplesBlock string
	if len(command.Examples) > 0 {
		lines := make([]string, len(command.Examples))
		for i, ex := range command.Examples {
			lines[i] = "  " + Color.Code(ex)
		}
		examplesBlock = Blocks(Section("Examples"), strings.Join(lines, "\n"))
	}

	var codesBlock string
	if isRoot {
		codesBlock = Blocks(Section("Exit codes"), ExitCodeTable(nil))
	} else {
		codesBlock = Blocks(Section("Exit codes"), ExitCodeTable(command.ExitCodes))
	}

	var footer string
	if isRoot {
		footer = Color.Dim(
			fmt.Sprintf("User data lives in ~/.%s/ (settings.toml and credentials.json). Use %q for the full embedded documentation.", m.Bin, m.Bin+" --skill"),
		)
	} else {
		footer = Color.Dim(fmt.Sprintf("See %q for the other commands.", m.Bin+" --help"))
	}

	return Blocks(title, usage, longDesc, argsBlock, subBlock, localOptBlock, globalOptBlock, examplesBlock, codesBlock, footer)
}

func indentLines(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = "  " + l
		}
	}
	return strings.Join(lines, "\n")
}
