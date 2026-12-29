// `config` command: reads and writes preferences in settings.toml.
//
// Subcommands: list, get, set, unset, path and schema.
package commands

import (
	"fmt"
	"strings"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

// ConfigCommand returns the declarative `config` command tree.
func ConfigCommand() *cli.Command {
	m := app.GetManifest()
	codes := []app.ExitCode{app.ExitConfig, app.ExitPermission, app.ExitNotFound}

	list := &cli.Command{
		Name:        "list",
		Aliases:     []string{"ls"},
		Description: "List every key with its effective value (file merged with defaults).",
		ExitCodes:   codes,
		Examples:    []string{m.Bin + " config list", m.Bin + " config list --json"},
		Run: func(_ *cli.Context) (cli.Result, error) {
			settings, err := config.ReadSettings()
			if err != nil {
				return cli.Result{}, err
			}
			pairs := config.Flatten(settings)
			values := make(map[string]any, len(pairs))
			for _, p := range pairs {
				values[p.Key] = p.Value
			}
			file := config.SettingsPath()
			present := config.Exists(file)
			return cli.Result{
				Data: map[string]any{
					"file":   file,
					"exists": present,
					"values": values,
				},
				TextFunc: func() string {
					suffix := ""
					if !present {
						suffix = cli.Color.Dim(" (not created yet; defaults)")
					}
					rows := make([][2]string, len(pairs))
					for i, p := range pairs {
						rows[i] = [2]string{p.Key, cli.MarshalJSONCompact(p.Value)}
					}
					return cli.Blocks(
						fmt.Sprintf("%s %s%s", cli.Color.Dim("File:"), file, suffix),
						cli.Table(rows),
					)
				},
			}, nil
		},
	}

	get := &cli.Command{
		Name:        "get",
		Description: "Show the value of a key.",
		Arguments: []cli.ArgumentDefinition{
			{Name: "key", Description: "Key in dot notation, e.g. output.format.", Required: true},
		},
		ExitCodes: codes,
		Examples:  []string{m.Bin + " config get tui.initialTab"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			key := ctx.Args[0]
			settings, err := config.ReadSettings()
			if err != nil {
				return cli.Result{}, err
			}
			value, ok := config.GetPath(settings, key)
			if !ok {
				return cli.Result{}, app.ErrConfig(
					fmt.Sprintf("Key %q does not exist. See %q.", key, m.Bin+" config schema"),
					map[string]any{"key": key},
				)
			}
			return cli.Result{
				Data: map[string]any{"key": key, "value": value},
				TextFunc: func() string {
					if s, ok := value.(string); ok {
						return s
					}
					return cli.MarshalJSONCompact(value)
				},
			}, nil
		},
	}

	set := &cli.Command{
		Name:        "set",
		Description: "Write a value to settings.toml, converting the type according to the schema.",
		Arguments: []cli.ArgumentDefinition{
			{Name: "key", Description: "Key in dot notation.", Required: true},
			{Name: "value", Description: "Value as text. Booleans accept true/false, yes/no, 1/0, on/off.", Required: true},
		},
		ExitCodes: codes,
		Examples:  []string{m.Bin + " config set output.format json", m.Bin + " config set output.colors false"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			key, text := ctx.Args[0], ctx.Args[1]
			value, err := config.ConvertValue(key, text)
			if err != nil {
				return cli.Result{}, err
			}
			settings, err := config.ReadSettings()
			if err != nil {
				return cli.Result{}, err
			}
			config.SetPath(settings, key, value)
			file, err := config.WriteSettings(settings)
			if err != nil {
				return cli.Result{}, err
			}
			_, known := config.DefinitionOf(key)
			unknownKey := !known
			return cli.Result{
				Data: map[string]any{
					"key":        key,
					"value":      value,
					"file":       file,
					"unknownKey": unknownKey,
				},
				TextFunc: func() string {
					extra := ""
					if unknownKey {
						extra = cli.Color.Dim(" (key outside the schema, stored as text)")
					}
					return fmt.Sprintf("%s %s = %s%s", cli.Color.OK("✓"), key, cli.MarshalJSONCompact(value), extra)
				},
			}, nil
		},
	}

	unset := &cli.Command{
		Name:        "unset",
		Aliases:     []string{"rm"},
		Description: "Remove a key from the file. The key falls back to its default, if any.",
		Arguments: []cli.ArgumentDefinition{
			{Name: "key", Description: "Key in dot notation.", Required: true},
		},
		ExitCodes: codes,
		Examples:  []string{m.Bin + " config unset telemetry.enabled"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			key := ctx.Args[0]
			settings := config.Settings{}
			if config.Exists(config.SettingsPath()) {
				var err error
				settings, err = config.ReadSettings()
				if err != nil {
					return cli.Result{}, err
				}
			}
			removed := config.RemovePath(settings, key)
			if removed {
				if _, err := config.WriteSettings(settings); err != nil {
					return cli.Result{}, err
				}
			}
			return cli.Result{
				Data: map[string]any{"key": key, "removed": removed},
				TextFunc: func() string {
					if removed {
						return fmt.Sprintf("%s %s removed", cli.Color.OK("✓"), key)
					}
					return fmt.Sprintf("%s %s was not stored", cli.Color.Warn("•"), key)
				},
			}, nil
		},
	}

	pathCmd := &cli.Command{
		Name:        "path",
		Description: "Print the data directory and file paths.",
		Examples:    []string{m.Bin + " config path"},
		Run: func(_ *cli.Context) (cli.Result, error) {
			d := map[string]string{
				"base":        config.BaseDir(),
				"settings":    config.SettingsPath(),
				"credentials": config.CredentialsPath(),
				"masterKey":   config.MasterKeyPath(),
			}
			return cli.Result{
				Data: d,
				TextFunc: func() string {
					return cli.Table([][2]string{
						{"Directory", d["base"]},
						{"settings.toml", d["settings"]},
						{"credentials.json", d["credentials"]},
						{"master.key", d["masterKey"]},
					})
				},
			}, nil
		},
	}

	schema := &cli.Command{
		Name:        "schema",
		Description: "List the known keys with type, default and description.",
		Examples:    []string{m.Bin + " config schema --json"},
		Run: func(_ *cli.Context) (cli.Result, error) {
			defs := config.SettingsSchema()
			return cli.Result{
				Data: map[string]any{"keys": defs},
				TextFunc: func() string {
					rows := make([][2]string, len(defs))
					for i, d := range defs {
						meta := string(d.Type)
						if len(d.Values) > 0 {
							meta += ": " + strings.Join(d.Values, "|")
						}
						meta += "; default " + cli.MarshalJSONCompact(d.Default)
						rows[i] = [2]string{d.Key, fmt.Sprintf("%s %s", d.Description, cli.Color.Dim("["+meta+"]"))}
					}
					return cli.Blocks(cli.Section("Known keys"), cli.Table(rows))
				},
			}, nil
		},
	}

	return &cli.Command{
		Name:        "config",
		Description: fmt.Sprintf("Read and write preferences in ~/.%s/settings.toml.", m.Bin),
		LongDescription: fmt.Sprintf(
			"Preferences are stored in plain text at %s. Nested keys use dot\n"+
				"notation. Keys outside the schema are accepted as text to leave room for project\n"+
				"extensions. Secrets never go here: use %q.",
			config.SettingsPath(),
			m.Bin+" credentials",
		),
		Subcommands: []*cli.Command{list, get, set, unset, pathCmd, schema},
		ExitCodes:   codes,
	}
}
