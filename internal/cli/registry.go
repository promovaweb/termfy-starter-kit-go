// Package cli provides the declarative command registry, parser, Cobra tree
// builder, help renderer, OpenCLI generator, shell completion and execution loop.
//
// Every command is declared as a *Command describing name, arguments, options,
// subcommands, examples and exit codes. The Cobra tree, parser, --help,
// --opencli, completion and --skill all read this single registry.
package cli

import (
	"io"
	"os"
	"strings"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

// ArgumentDefinition describes a positional argument.
type ArgumentDefinition struct {
	Name        string
	Description string
	Required    bool
	Variadic    bool
	Values      []string
}

// OptionArgument describes the value accepted by a named option.
type OptionArgument struct {
	Name     string
	Values   []string
	Optional bool
}

// OptionDefinition describes a named CLI option (--flag or --key value).
type OptionDefinition struct {
	Name        string
	Aliases     []string
	Description string
	Argument    *OptionArgument
	Recursive   bool
	Default     any
	Hidden      bool
}

// Options maps long option names (without leading hyphens) to parsed values.
// Boolean flags hold bool(true); value options hold string (or bool(true) when
// an optional value was omitted).
type Options map[string]any

// Bool reports whether a boolean option was set to true.
func (o Options) Bool(key string) bool {
	v, ok := o[key].(bool)
	return ok && v
}

// String returns the string value of an option, or empty string if absent.
func (o Options) String(key string) string {
	v, _ := o[key].(string)
	return v
}

// Has reports whether an option was explicitly passed.
func (o Options) Has(key string) bool {
	_, ok := o[key]
	return ok
}

// Context is handed to a command's Run function.
type Context struct {
	Args        []string
	Options     Options
	JSON        bool
	Path        []string
	Stdout      func(string)
	Stderr      func(string)
	Stdin       *os.File
	StderrRaw   io.Writer
	Interactive bool
}

// Result is the standard output returned by a command.
type Result struct {
	Data           any
	Text           string
	TextFunc       func() string
	Code           app.ExitCode
	SuppressOutput bool
}

// RenderText returns the human-readable text for the result.
func (r Result) RenderText() string {
	if r.TextFunc != nil {
		return r.TextFunc()
	}
	return r.Text
}

// Command defines a CLI command or subcommand in the declarative registry.
type Command struct {
	Name            string
	Aliases         []string
	Description     string
	LongDescription string
	Arguments       []ArgumentDefinition
	Options         []OptionDefinition
	Subcommands     []*Command
	Examples        []string
	ExitCodes       []app.ExitCode
	Interactive     bool
	Hidden          bool
	Run             func(ctx *Context) (Result, error)
}

// GlobalOptions returns the global options accepted before or after any subcommand.
func GlobalOptions() []OptionDefinition {
	return []OptionDefinition{
		{
			Name:        "--help",
			Aliases:     []string{"-h"},
			Description: "Show help for the current command and exit with code 0.",
			Recursive:   true,
		},
		{
			Name:        "--version",
			Aliases:     []string{"-V"},
			Description: "Print the version and exit with code 0.",
			Recursive:   true,
		},
		{
			Name:        "--json",
			Description: "Return JSON output with the envelope { ok, command, data } or { ok, command, error }. Errors are JSON too.",
			Recursive:   true,
		},
		{
			Name: "--skill",
			Argument: &OptionArgument{
				Name:     "topic",
				Optional: true,
				Values:   []string{"cli", "tui", "mcp", "web", "config", "exit-codes", "reference"},
			},
			Description: "Print the full documentation embedded in the binary, written for AI agents. With a topic, print only that section.",
			Recursive:   true,
		},
		{
			Name:        "--opencli",
			Description: "Print the OpenCLI description (JSON) of the whole command tree.",
			Recursive:   true,
		},
		{
			Name:        "--no-color",
			Description: "Disable ANSI colors in text output. Same as NO_COLOR=1.",
			Recursive:   true,
		},
	}
}

// FindSubcommand looks up a direct subcommand by name or alias.
func FindSubcommand(parent *Command, name string) *Command {
	for _, sub := range parent.Subcommands {
		if sub.Name == name {
			return sub
		}
		for _, alias := range sub.Aliases {
			if alias == name {
				return sub
			}
		}
	}
	return nil
}

// OptionKey returns the long option name without leading hyphens.
func OptionKey(name string) string {
	if strings.HasPrefix(name, "--") {
		return name[2:]
	}
	return strings.TrimPrefix(name, "-")
}
