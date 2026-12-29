// OpenCLI 0.1 description generator backed by the declarative registry.
//
// Converts the command tree into the JSON document defined by the OpenCLI
// Specification 0.1 (https://opencli.org). `make opencli` writes the output to
// docs/opencli.json and `tools/checkopencli` verifies it stays in sync.
package cli

import (
	"fmt"
	"slices"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

// OpenCLIArity describes minimum and optional maximum occurrences of an argument.
type OpenCLIArity struct {
	Minimum int  `json:"minimum"`
	Maximum *int `json:"maximum,omitempty"`
}

// OpenCLIArgument describes a positional or option argument in OpenCLI 0.1.
type OpenCLIArgument struct {
	Name           string        `json:"name"`
	Description    string        `json:"description,omitempty"`
	Required       bool          `json:"required"`
	Arity          *OpenCLIArity `json:"arity,omitempty"`
	AcceptedValues []string      `json:"acceptedValues,omitempty"`
}

// OpenCLIMetadata stores vendor extension entries such as x-default.
type OpenCLIMetadata struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

// OpenCLIOption describes a CLI option in OpenCLI 0.1.
type OpenCLIOption struct {
	Name        string            `json:"name"`
	Aliases     []string          `json:"aliases,omitempty"`
	Description string            `json:"description"`
	Required    bool              `json:"required,omitempty"`
	Recursive   bool              `json:"recursive,omitempty"`
	Arguments   []OpenCLIArgument `json:"arguments,omitempty"`
	Metadata    []OpenCLIMetadata `json:"metadata,omitempty"`
}

// OpenCLIExitCode pairs an exit code with its description.
type OpenCLIExitCode struct {
	Code        app.ExitCode `json:"code"`
	Description string       `json:"description"`
}

// OpenCLICommand describes a command node in OpenCLI 0.1.
type OpenCLICommand struct {
	Name        string            `json:"name"`
	Aliases     []string          `json:"aliases,omitempty"`
	Description string            `json:"description,omitempty"`
	Arguments   []OpenCLIArgument `json:"arguments,omitempty"`
	Options     []OpenCLIOption   `json:"options,omitempty"`
	Commands    []OpenCLICommand  `json:"commands,omitempty"`
	ExitCodes   []OpenCLIExitCode `json:"exitCodes,omitempty"`
	Examples    []string          `json:"examples,omitempty"`
	Interactive bool              `json:"interactive,omitempty"`
	Hidden      bool              `json:"hidden,omitempty"`
}

// OpenCLIContact identifies the project maintainer.
type OpenCLIContact struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// OpenCLILicense identifies the project license.
type OpenCLILicense struct {
	Name string `json:"name"`
}

// OpenCLIInfo holds top-level metadata in the OpenCLI document.
type OpenCLIInfo struct {
	Title       string          `json:"title"`
	Version     string          `json:"version"`
	Summary     string          `json:"summary"`
	Description string          `json:"description"`
	Contact     *OpenCLIContact `json:"contact,omitempty"`
	License     *OpenCLILicense `json:"license,omitempty"`
}

// OpenCLIConventions documents option parsing conventions.
type OpenCLIConventions struct {
	GroupOptions    bool   `json:"groupOptions"`
	OptionSeparator string `json:"optionSeparator"`
}

// OpenCLIDocument is the root OpenCLI 0.1 JSON document.
type OpenCLIDocument struct {
	Schema      string             `json:"$schema"`
	OpenCLI     string             `json:"opencli"`
	Info        OpenCLIInfo        `json:"info"`
	Conventions OpenCLIConventions `json:"conventions"`
	Command     OpenCLICommand     `json:"command"`
}

func openCLIArgument(a ArgumentDefinition) OpenCLIArgument {
	out := OpenCLIArgument{
		Name:        a.Name,
		Description: a.Description,
		Required:    a.Required,
	}
	if a.Variadic {
		min := 0
		if a.Required {
			min = 1
		}
		out.Arity = &OpenCLIArity{Minimum: min}
	}
	if len(a.Values) > 0 {
		out.AcceptedValues = append([]string(nil), a.Values...)
	}
	return out
}

func openCLIOption(o OptionDefinition) OpenCLIOption {
	out := OpenCLIOption{
		Name:        o.Name,
		Description: o.Description,
	}
	if len(o.Aliases) > 0 {
		out.Aliases = append([]string(nil), o.Aliases...)
	}
	if o.Recursive {
		out.Recursive = true
	}
	if o.Argument != nil {
		min := 1
		if o.Argument.Optional {
			min = 0
		}
		max := 1
		arg := OpenCLIArgument{
			Name:     o.Argument.Name,
			Required: !o.Argument.Optional,
			Arity:    &OpenCLIArity{Minimum: min, Maximum: &max},
		}
		if len(o.Argument.Values) > 0 {
			arg.AcceptedValues = append([]string(nil), o.Argument.Values...)
		}
		out.Arguments = []OpenCLIArgument{arg}
	}
	if o.Default != nil {
		out.Metadata = []OpenCLIMetadata{{Name: "x-default", Value: o.Default}}
	}
	return out
}

func openCLICommand(c *Command, isRoot bool) OpenCLICommand {
	m := app.GetManifest()
	name := c.Name
	if isRoot {
		name = m.Bin
	}
	out := OpenCLICommand{
		Name:        name,
		Description: c.Description,
	}
	if len(c.Aliases) > 0 {
		out.Aliases = append([]string(nil), c.Aliases...)
	}
	if len(c.Arguments) > 0 {
		out.Arguments = make([]OpenCLIArgument, len(c.Arguments))
		for i, a := range c.Arguments {
			out.Arguments[i] = openCLIArgument(a)
		}
	}
	var allOpts []OptionDefinition
	if isRoot {
		allOpts = append(allOpts, GlobalOptions()...)
	}
	allOpts = append(allOpts, c.Options...)
	for _, o := range allOpts {
		if !o.Hidden {
			out.Options = append(out.Options, openCLIOption(o))
		}
	}
	for _, sub := range c.Subcommands {
		if !sub.Hidden {
			out.Commands = append(out.Commands, openCLICommand(sub, false))
		}
	}
	if len(c.Examples) > 0 {
		out.Examples = append([]string(nil), c.Examples...)
	}
	if c.Interactive {
		out.Interactive = true
	}
	if c.Hidden {
		out.Hidden = true
	}
	base := []app.ExitCode{app.ExitSuccess, app.ExitGenericError, app.ExitUsage}
	for _, d := range app.ExitCodeDescriptions() {
		if isRoot || slices.Contains(base, d.Code) || slices.Contains(c.ExitCodes, d.Code) {
			out.ExitCodes = append(out.ExitCodes, OpenCLIExitCode{
				Code:        d.Code,
				Description: fmt.Sprintf("%s: %s", d.Name, d.Description),
			})
		}
	}
	return out
}

// GenerateOpenCLI builds the OpenCLI 0.1 document from the registry root.
func GenerateOpenCLI(root *Command) OpenCLIDocument {
	m := app.GetManifest()
	info := OpenCLIInfo{
		Title:   m.Title,
		Version: m.Version,
		Summary: m.Description,
		Description: fmt.Sprintf(
			"%s Without arguments it opens the TUI; %q starts the MCP server over stdio; any other command runs as a CLI with text or --json output.",
			m.Description,
			m.Bin+" mcp",
		),
		License: &OpenCLILicense{Name: m.License},
	}
	if m.Author != "" {
		url := m.Site
		if url == "" {
			url = m.Repository
		}
		info.Contact = &OpenCLIContact{Name: m.Author, URL: url}
	}
	return OpenCLIDocument{
		Schema:      "https://opencli.org/draft.json",
		OpenCLI:     "0.1",
		Info:        info,
		Conventions: OpenCLIConventions{GroupOptions: false, OptionSeparator: " "},
		Command:     openCLICommand(root, true),
	}
}
