// Command-line argv parser backed by the declarative registry.
//
// Walks the command tree consuming subcommands, separates options from
// positional arguments and validates against the definitions. Supports
// --key value, --key=value, optional option arguments (--skill [topic]),
// global options in any position and -- to terminate option parsing.
// Short flag grouping (-abc) is intentionally rejected.
package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

// Parsed holds the resolved command, path, positional arguments and options.
type Parsed struct {
	Command *Command
	Path    []string
	Args    []string
	Options Options
}

func visibleOptions(chain []*Command) []OptionDefinition {
	list := GlobalOptions()
	for idx, cmd := range chain {
		isLast := idx == len(chain)-1
		for _, op := range cmd.Options {
			if isLast || op.Recursive {
				list = append(list, op)
			}
		}
	}
	return list
}

func findOption(list []OptionDefinition, token string) (*OptionDefinition, bool) {
	for i := range list {
		op := &list[i]
		if op.Name == token {
			return op, true
		}
		if slices.Contains(op.Aliases, token) {
			return op, true
		}
	}
	return nil, false
}

func splitInline(token string) (string, string, bool) {
	if strings.HasPrefix(token, "--") {
		if eq := strings.IndexByte(token, '='); eq > 2 {
			return token[:eq], token[eq+1:], true
		}
	}
	return token, "", false
}

// Parse resolves argv (without the executable name) against the registry root.
func Parse(root *Command, argv []string) (Parsed, error) {
	chain := []*Command{root}
	path := []string{}
	args := []string{}
	options := Options{}
	readingOptions := true

	for i := 0; i < len(argv); i++ {
		token := argv[i]

		if readingOptions && token == "--" {
			readingOptions = false
			continue
		}

		if readingOptions && strings.HasPrefix(token, "-") && token != "-" {
			rawName, inlineVal, hasInline := splitInline(token)
			def, ok := findOption(visibleOptions(chain), rawName)
			if !ok {
				cmdLabel := root.Name
				if len(path) > 0 {
					cmdLabel = strings.Join(path, " ")
				}
				return Parsed{}, app.ErrUsage(
					fmt.Sprintf("Unknown option: %s. Use --help to see the options.", rawName),
					map[string]any{"option": rawName, "command": cmdLabel},
				)
			}
			key := OptionKey(def.Name)
			if def.Argument != nil {
				val := inlineVal
				hasVal := hasInline
				if !hasVal {
					if i+1 < len(argv) && !strings.HasPrefix(argv[i+1], "-") {
						val = argv[i+1]
						hasVal = true
						i++
					} else if !def.Argument.Optional {
						return Parsed{}, app.ErrUsage(
							fmt.Sprintf("Option %s requires a value <%s>.", def.Name, def.Argument.Name),
							map[string]any{"option": def.Name},
						)
					}
				}
				if hasVal && len(def.Argument.Values) > 0 && !slices.Contains(def.Argument.Values, val) {
					return Parsed{}, app.ErrUsage(
						fmt.Sprintf("Invalid value for %s: %q. Accepted: %s.", def.Name, val, strings.Join(def.Argument.Values, ", ")),
						map[string]any{"option": def.Name, "value": val, "accepted": def.Argument.Values},
					)
				}
				if hasVal {
					options[key] = val
				} else {
					options[key] = true
				}
			} else {
				if hasInline {
					return Parsed{}, app.ErrUsage(
						fmt.Sprintf("Option %s does not take a value.", def.Name),
						map[string]any{"option": def.Name},
					)
				}
				options[key] = true
			}
			continue
		}

		current := chain[len(chain)-1]
		if len(args) == 0 {
			if sub := FindSubcommand(current, token); sub != nil {
				chain = append(chain, sub)
				path = append(path, sub.Name)
				continue
			}
		}

		args = append(args, token)
	}

	command := chain[len(chain)-1]
	asksMeta := options.Bool("help") || options.Bool("version") || options.Has("skill") || options.Bool("opencli")
	if !asksMeta {
		fullName := root.Name
		if len(path) > 0 {
			fullName = strings.Join(path, " ")
		}
		if err := validateArguments(command, args, fullName); err != nil {
			return Parsed{}, err
		}
	}

	return Parsed{
		Command: command,
		Path:    path,
		Args:    args,
		Options: options,
	}, nil
}

func validateArguments(command *Command, args []string, fullName string) error {
	defs := command.Arguments
	required := 0
	for _, d := range defs {
		if d.Required {
			required++
		}
	}
	if len(args) < required {
		var missing []string
		reqIdx := 0
		for _, d := range defs {
			if !d.Required {
				continue
			}
			if reqIdx >= len(args) {
				missing = append(missing, "<"+d.Name+">")
			}
			reqIdx++
		}
		return app.ErrUsage(
			fmt.Sprintf("Missing arguments for %q: %s.", fullName, strings.Join(missing, " ")),
			map[string]any{"command": fullName, "missing": missing},
		)
	}

	acceptsVariadic := len(defs) > 0 && defs[len(defs)-1].Variadic
	if !acceptsVariadic && len(args) > len(defs) {
		if len(command.Subcommands) > 0 && len(defs) == 0 {
			return app.ErrUsage(
				fmt.Sprintf("Unknown subcommand for %q: %q. Use --help.", fullName, args[0]),
				map[string]any{"command": fullName, "received": args[0]},
			)
		}
		return app.ErrUsage(
			fmt.Sprintf("Too many arguments for %q: %s.", fullName, strings.Join(args[len(defs):], " ")),
			map[string]any{"command": fullName, "extra": args[len(defs):]},
		)
	}

	for idx, def := range defs {
		if idx < len(args) && len(def.Values) > 0 && !slices.Contains(def.Values, args[idx]) {
			return app.ErrUsage(
				fmt.Sprintf("Invalid value for <%s>: %q. Accepted: %s.", def.Name, args[idx], strings.Join(def.Values, ", ")),
				map[string]any{"argument": def.Name, "value": args[idx], "accepted": def.Values},
			)
		}
	}
	return nil
}
