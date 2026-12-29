// `credentials` command: encrypted vault in credentials.json.
//
// Subcommands: set, get, list, remove, status, clear and rotate-key.
// Secret values are never accepted as command-line arguments.
package commands

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

// CredentialsCommand returns the declarative `credentials` command tree.
func CredentialsCommand() *cli.Command {
	m := app.GetManifest()
	codes := []app.ExitCode{app.ExitCredentials, app.ExitPermission, app.ExitInterrupted}
	masterKeyVar := config.MasterKeyVariable()

	set := &cli.Command{
		Name:        "set",
		Description: "Save or replace a credential. The value is read without echo or from stdin.",
		Arguments: []cli.ArgumentDefinition{
			{
				Name:        "name",
				Description: "Credential identifier: lower-case letters, digits, dot, hyphen and underscore (e.g. openai.api_key).",
				Required:    true,
			},
		},
		Options: []cli.OptionDefinition{
			{Name: "--stdin", Description: "Force reading the value from the first stdin line, even on an interactive terminal."},
		},
		ExitCodes:   codes,
		Interactive: true,
		Examples: []string{
			m.Bin + " credentials set openai.api_key",
			fmt.Sprintf(`printf '%%s' "$TOKEN" | %s credentials set github.token --stdin`, m.Bin),
		},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			name, err := config.ValidateName(ctx.Args[0])
			if err != nil {
				return cli.Result{}, err
			}
			var value string
			if ctx.Options.Bool("stdin") {
				raw, readErr := cli.ReadStdin(ctx.Stdin)
				if readErr != nil {
					return cli.Result{}, app.ErrUsage("No value received on stdin.")
				}
				value = strings.TrimSpace(cli.FirstLine(raw))
				if value == "" {
					return cli.Result{}, app.ErrUsage("No value received on stdin.")
				}
			} else {
				value, err = cli.ReadSecret("Value for "+name, ctx.Stdin, ctx.StderrRaw)
				if err != nil {
					return cli.Result{}, err
				}
			}
			if err := config.SetCredential(name, value); err != nil {
				return cli.Result{}, err
			}
			file := config.CredentialsPath()
			return cli.Result{
				Data: map[string]any{"name": name, "file": file, "saved": true},
				TextFunc: func() string {
					return fmt.Sprintf("%s credential %q saved to %s", cli.Color.OK("✓"), name, file)
				},
			}, nil
		},
	}

	get := &cli.Command{
		Name:        "get",
		Description: "Show a masked credential. Use --reveal for the full value.",
		Arguments: []cli.ArgumentDefinition{
			{Name: "name", Description: "Credential identifier.", Required: true},
		},
		Options: []cli.OptionDefinition{
			{Name: "--reveal", Description: "Print the value in clear. In --json the field becomes `value`."},
		},
		ExitCodes: codes,
		Examples:  []string{m.Bin + " credentials get openai.api_key", m.Bin + " credentials get openai.api_key --reveal"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			name, err := config.ValidateName(ctx.Args[0])
			if err != nil {
				return cli.Result{}, err
			}
			value, err := config.GetCredential(name)
			if err != nil {
				return cli.Result{}, err
			}
			reveal := ctx.Options.Bool("reveal")
			if reveal {
				return cli.Result{
					Data: map[string]any{"name": name, "value": value},
					Text: value,
				}, nil
			}
			masked := config.Mask(value)
			return cli.Result{
				Data: map[string]any{"name": name, "masked": masked, "length": len([]rune(value))},
				Text: masked,
			}, nil
		},
	}

	list := &cli.Command{
		Name:        "list",
		Aliases:     []string{"ls"},
		Description: "List saved names. Never shows values.",
		ExitCodes:   codes,
		Examples:    []string{m.Bin + " credentials list --json"},
		Run: func(_ *cli.Context) (cli.Result, error) {
			names, err := config.ListCredentials()
			if err != nil {
				return cli.Result{}, err
			}
			if names == nil {
				names = []string{}
			}
			return cli.Result{
				Data: map[string]any{"count": len(names), "names": names},
				TextFunc: func() string {
					if len(names) == 0 {
						return cli.Color.Dim("no credentials saved")
					}
					return strings.Join(names, "\n")
				},
			}, nil
		},
	}

	remove := &cli.Command{
		Name:        "remove",
		Aliases:     []string{"rm"},
		Description: "Remove a credential from the vault.",
		Arguments: []cli.ArgumentDefinition{
			{Name: "name", Description: "Credential identifier.", Required: true},
		},
		ExitCodes: codes,
		Examples:  []string{m.Bin + " credentials remove github.token"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			name, err := config.ValidateName(ctx.Args[0])
			if err != nil {
				return cli.Result{}, err
			}
			removed, err := config.RemoveCredential(name)
			if err != nil {
				return cli.Result{}, err
			}
			return cli.Result{
				Data: map[string]any{"name": name, "removed": removed},
				TextFunc: func() string {
					if removed {
						return fmt.Sprintf("%s %q removed", cli.Color.OK("✓"), name)
					}
					return fmt.Sprintf("%s %q did not exist", cli.Color.Warn("•"), name)
				},
			}, nil
		},
	}

	status := &cli.Command{
		Name:        "status",
		Description: "Show file, master key source and number of credentials.",
		Examples:    []string{m.Bin + " credentials status"},
		Run: func(_ *cli.Context) (cli.Result, error) {
			s := config.VaultStatus()
			sourceLabels := map[config.MasterKeySource]string{
				config.MasterKeyEnv:  "variable " + masterKeyVar,
				config.MasterKeyFile: config.MasterKeyPath(),
				config.MasterKeyNone: "none (created on first write)",
			}
			return cli.Result{
				Data: map[string]any{
					"file":              s.File,
					"exists":            s.Exists,
					"masterKeySource":   s.MasterKeySource,
					"count":             s.Count,
					"names":             s.Names,
					"masterKeyVariable": masterKeyVar,
					"algorithm":         "aes-256-gcm",
				},
				TextFunc: func() string {
					fileLabel := s.File
					if !s.Exists {
						fileLabel += cli.Color.Dim(" (not created)")
					}
					var nameLines string
					if len(s.Names) > 0 {
						lines := make([]string, len(s.Names))
						for i, n := range s.Names {
							lines[i] = fmt.Sprintf("  %s %s", cli.Color.Dim("•"), n)
						}
						nameLines = strings.Join(lines, "\n")
					}
					return cli.Blocks(
						cli.Table([][2]string{
							{"File", fileLabel},
							{"Cipher", "AES-256-GCM"},
							{"Master key", sourceLabels[s.MasterKeySource]},
							{"Credentials", strconv.Itoa(s.Count)},
						}),
						nameLines,
					)
				},
			}, nil
		},
	}

	clear := &cli.Command{
		Name:        "clear",
		Description: "Delete credentials.json entirely. Keeps master.key. Asks for confirmation on a terminal.",
		Options: []cli.OptionDefinition{
			{Name: "--yes", Aliases: []string{"-y"}, Description: "Skip the confirmation."},
		},
		ExitCodes:   codes,
		Interactive: true,
		Examples:    []string{m.Bin + " credentials clear --yes"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			if !ctx.Options.Bool("yes") {
				ok := cli.Confirm(fmt.Sprintf("Delete %s?", config.CredentialsPath()), false, ctx.Stdin, ctx.StderrRaw)
				if !ok {
					return cli.Result{}, app.ErrInterrupted("Operation cancelled.")
				}
			}
			deleted, err := config.ClearVault()
			if err != nil {
				return cli.Result{}, err
			}
			return cli.Result{
				Data: map[string]any{"file": config.CredentialsPath(), "deleted": deleted},
				TextFunc: func() string {
					if deleted {
						return fmt.Sprintf("%s vault deleted", cli.Color.OK("✓"))
					}
					return cli.Color.Dim("there was no vault to delete")
				},
			}, nil
		},
	}

	rotateKey := &cli.Command{
		Name:            "rotate-key",
		Description:     "Re-encrypt the existing vault with a new master key and write master.key with mode 0600.",
		LongDescription: fmt.Sprintf("With --from-env, master.key decrypts the vault and %s supplies the new key. Without it, a random key is generated; unset the old environment variable in your shell afterward.", masterKeyVar),
		Options: []cli.OptionDefinition{
			{Name: "--from-env", Description: fmt.Sprintf("Use %s (64 hex characters) as the new key; read the current key from master.key.", masterKeyVar)},
		},
		ExitCodes: codes,
		Run: func(ctx *cli.Context) (cli.Result, error) {
			hadEnv := os.Getenv(masterKeyVar) != ""
			res, err := config.RotateMasterKey(ctx.Options.Bool("from-env"))
			if err != nil {
				return cli.Result{}, err
			}
			if hadEnv && res.Source == "file" {
				ctx.Stderr(fmt.Sprintf("Unset %s in your shell before reading the vault again.", masterKeyVar))
			}
			return cli.Result{
				Data: res,
				Text: "✓ Master key rotated; vault re-encrypted.",
			}, nil
		},
	}

	return &cli.Command{
		Name:        "credentials",
		Aliases:     []string{"cred"},
		Description: fmt.Sprintf("Store encrypted secrets (AES-256-GCM) in ~/.%s/credentials.json.", m.Bin),
		LongDescription: fmt.Sprintf(
			"Values are encrypted with a 32-byte master key. The key comes from the variable\n"+
				"%s (64 hex characters) or from master.key, created with mode 0600 on\n"+
				"first write. Commands that call APIs read the value with GetCredential(name) and exit\n"+
				"with code 4 when the credential does not exist.",
			masterKeyVar,
		),
		Subcommands: []*cli.Command{set, get, list, remove, status, clear, rotateKey},
		ExitCodes:   codes,
	}
}
