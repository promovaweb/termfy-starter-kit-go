// `server` command: access control of the web mode.
//
// Everything lives in the encrypted vault under @auth/, so these commands
// work with the server stopped.
//
//   - `server user set|list|remove`: web users. Passwords never come from
//     an argument: they are typed without echo or read from stdin.
//   - `server token create|list|revoke|rotate`: API tokens. The value is
//     printed once, by create and rotate.
//   - `server oauth list|revoke`: OAuth clients (ChatGPT, claude.ai...).
//   - `server reset-auth`: removes every user, token and OAuth grant.
//
// `serve` and `server status|connect` arrive with the HTTP server.
package commands

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/server"
)

func serverWhen(iso *string) string {
	if iso == nil || *iso == "" {
		return "never"
	}
	v := strings.Replace(*iso, "T", " ", 1)
	if len(v) > 16 {
		v = v[:16]
	}
	return v
}

func serverWhenStr(iso string) string {
	if iso == "" {
		return "never"
	}
	v := strings.Replace(iso, "T", " ", 1)
	if len(v) > 16 {
		v = v[:16]
	}
	return v
}

func readServerPassword(ctx *cli.Context, stdinFlag bool) (string, error) {
	first, err := cli.ReadSecret("Password", ctx.Stdin, ctx.StderrRaw)
	if err != nil {
		return "", err
	}
	if !stdinFlag && cli.IsTTY(ctx.Stdin) {
		again, err := cli.ReadSecret("Repeat the password", ctx.Stdin, ctx.StderrRaw)
		if err != nil {
			return "", err
		}
		if again != first {
			return "", app.ErrUsage("The passwords do not match.")
		}
	}
	if len([]rune(first)) < auth.PasswordMin {
		return "", app.ErrUsage(fmt.Sprintf("Use at least %d characters.", auth.PasswordMin))
	}
	return first, nil
}

func parseServerExpiry(raw string, present bool) (string, bool, error) {
	if !present {
		return "", false, nil
	}
	days, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || days < 1 || days > 3650 {
		return "", false, app.ErrUsage("--expires takes a number of days from 1 to 3650.")
	}
	return auth.FormatISO(time.Now().Add(time.Duration(days) * 24 * time.Hour)), true, nil
}

func scopeNames(scopes []auth.Scope) []string {
	out := make([]string, len(scopes))
	for i, s := range scopes {
		out[i] = string(s)
	}
	return out
}

// ServerCommand returns the declarative `server` command tree.
func ServerCommand() *cli.Command {
	m := app.GetManifest()
	codes := []app.ExitCode{app.ExitCredentials, app.ExitAuth, app.ExitNotFound}

	status := &cli.Command{
		Name:        "status",
		Description: "Show the configured address, whether the server answers and the authentication counts.",
		ExitCodes:   []app.ExitCode{app.ExitServer},
		Examples:    []string{m.Bin + " server status", m.Bin + " server status --json"},
		Run: func(_ *cli.Context) (cli.Result, error) {
			s, err := server.Status(context.Background(), 0)
			if err != nil {
				return cli.Result{}, err
			}
			return cli.Result{
				Data: s,
				TextFunc: func() string {
					header := cli.Color.Dim("○ stopped")
					if s.Running {
						header = cli.Color.OK("● running")
					}
					ver := ""
					if s.RunningVersion != nil && *s.RunningVersion != "" {
						ver = cli.Color.Dim("  v" + *s.RunningVersion)
					}
					usersText := strconv.Itoa(s.Auth.Users)
					if s.Auth.NeedsSetup {
						usersText = cli.Color.Warn("none (setup pending)")
					}
					footer := ""
					if !s.Running {
						footer = cli.Color.Dim(fmt.Sprintf("Start it with %q.", m.Bin+" serve"))
					}
					return cli.Blocks(
						fmt.Sprintf("%s  %s%s", header, s.PublicURL, ver),
						cli.Table([][2]string{
							{"listen", fmt.Sprintf("%s:%d", s.Host, s.Port)},
							{"MCP", s.MCPURL},
							{"users", usersText},
							{"API tokens", strconv.Itoa(s.Auth.APITokens)},
							{"OAuth clients", fmt.Sprintf("%d (%d connected)", s.Auth.OAuthClients, s.Auth.ConnectedClients)},
						}),
						footer,
					)
				},
			}, nil
		},
	}

	connect := &cli.Command{
		Name:        "connect",
		Description: "Check whether ChatGPT and claude.ai can reach the server over its public URL.",
		ExitCodes:   []app.ExitCode{app.ExitServer},
		Examples:    []string{m.Bin + " server connect", m.Bin + " server connect --json"},
		Run: func(_ *cli.Context) (cli.Result, error) {
			report, err := server.CheckServerConnect(context.Background(), server.ConnectOptions{})
			if err != nil {
				return cli.Result{}, err
			}
			marks := map[server.ConnectCheckStatus]string{
				server.ConnectOK:      cli.Color.OK("✓"),
				server.ConnectWarn:    cli.Color.Warn("!"),
				server.ConnectFail:    cli.Color.Error("✗"),
				server.ConnectSkipped: cli.Color.Dim("-"),
			}
			code := app.ExitSuccess
			if !report.OK {
				code = app.ExitServer
			}
			return cli.Result{
				Data: report,
				Code: code,
				TextFunc: func() string {
					lines := make([]string, len(report.Checks))
					for i, c := range report.Checks {
						if c.Fix != "" {
							lines[i] = fmt.Sprintf("%s %s: %s\n  %s", marks[c.Status], c.Name, c.Detail, cli.Color.Dim(c.Fix))
						} else {
							lines[i] = fmt.Sprintf("%s %s: %s", marks[c.Status], c.Name, c.Detail)
						}
					}
					stepLines := make([]string, len(report.Steps))
					for i, s := range report.Steps {
						stepLines[i] = fmt.Sprintf("%d. %s", i+1, s)
					}
					mcpLine := ""
					if report.MCPURL != nil && *report.MCPURL != "" {
						mcpLine = "MCP URL: " + *report.MCPURL
					}
					return cli.Blocks(
						strings.Join(lines, "\n"),
						mcpLine,
						strings.Join(stepLines, "\n"),
					)
				},
			}, nil
		},
	}

	userSet := &cli.Command{
		Name:        "set",
		Description: "Create a web user or change its password. The password is typed without echo, read from stdin or generated.",
		Arguments: []cli.ArgumentDefinition{
			{Name: "username", Description: "Lower-case login: letters, digits, dot, hyphen and underscore (2 to 32).", Required: true},
		},
		Options: []cli.OptionDefinition{
			{Name: "--stdin", Description: "Read the password from the first stdin line."},
			{Name: "--generate", Description: "Generate a strong 24-character password and print it once."},
		},
		ExitCodes:   codes,
		Interactive: true,
		Examples: []string{
			m.Bin + " server user set admin",
			m.Bin + " server user set admin --generate",
			fmt.Sprintf("printf '%%s' \"$PASSWORD\" | %s server user set admin --stdin", m.Bin),
		},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			username := strings.ToLower(strings.TrimSpace(ctx.Args[0]))
			if !auth.IsValidUsername(username) {
				return cli.Result{}, app.ErrUsage("Invalid username: use 2 to 32 lower-case letters, digits, dot, hyphen or underscore.")
			}
			generate := ctx.Options.Bool("generate")
			stdinFlag := ctx.Options.Bool("stdin")
			if generate && stdinFlag {
				return cli.Result{}, app.ErrUsage("Use either --generate or --stdin, not both.")
			}
			var password string
			if generate {
				generated, err := auth.GeneratePassword()
				if err != nil {
					return cli.Result{}, err
				}
				password = generated
			} else {
				pwd, err := readServerPassword(ctx, stdinFlag)
				if err != nil {
					return cli.Result{}, err
				}
				password = pwd
			}
			users, err := auth.ListUsers()
			if err != nil {
				return cli.Result{}, err
			}
			exists := false
			for _, u := range users {
				if u.Username == username {
					exists = true
					break
				}
			}
			if exists {
				if err := auth.SetPassword(username, password); err != nil {
					return cli.Result{}, err
				}
			} else {
				if _, err := auth.CreateUser(username, password); err != nil {
					return cli.Result{}, err
				}
			}
			if generate {
				return cli.Result{
					Data: map[string]any{"username": username, "created": !exists, "password": password},
					TextFunc: func() string {
						verb := "user created:"
						if exists {
							verb = "password changed for"
						}
						return cli.Blocks(
							fmt.Sprintf("%s %s %s", cli.Color.OK("✓"), verb, username),
							password,
							cli.Color.Warn("This is the only time the password is shown."),
						)
					},
				}, nil
			}
			return cli.Result{
				Data: map[string]any{"username": username, "created": !exists},
				TextFunc: func() string {
					verb := "user created:"
					if exists {
						verb = "password changed for"
					}
					return fmt.Sprintf("%s %s %s", cli.Color.OK("✓"), verb, username)
				},
			}, nil
		},
	}

	userList := &cli.Command{
		Name:        "list",
		Description: "List web users with creation and last login dates.",
		ExitCodes:   codes,
		Examples:    []string{m.Bin + " server user list"},
		Run: func(_ *cli.Context) (cli.Result, error) {
			users, err := auth.ListUsers()
			if err != nil {
				return cli.Result{}, err
			}
			return cli.Result{
				Data: map[string]any{"users": users},
				TextFunc: func() string {
					if len(users) == 0 {
						return cli.Color.Dim("no users yet")
					}
					rows := make([][2]string, len(users))
					for i, u := range users {
						rows[i] = [2]string{u.Username, fmt.Sprintf("created %s · last login %s", serverWhenStr(u.CreatedAt), serverWhen(u.LastLoginAt))}
					}
					return cli.Table(rows)
				},
			}, nil
		},
	}

	userRemove := &cli.Command{
		Name:        "remove",
		Description: "Remove a web user. Its browser sessions stop working at once.",
		Arguments: []cli.ArgumentDefinition{
			{Name: "username", Description: "Login to remove.", Required: true},
		},
		ExitCodes: codes,
		Examples:  []string{m.Bin + " server user remove alice"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			username := strings.ToLower(strings.TrimSpace(ctx.Args[0]))
			removed, err := auth.RemoveUser(username)
			if err != nil {
				return cli.Result{}, err
			}
			if !removed {
				return cli.Result{}, app.ErrNotFound(fmt.Sprintf("User %q does not exist.", username))
			}
			return cli.Result{
				Data: map[string]any{"username": username, "removed": true},
				Text: fmt.Sprintf("%s user removed: %s", cli.Color.OK("✓"), username),
			}, nil
		},
	}

	user := &cli.Command{
		Name:        "user",
		Description: "Manage the users of the web app.",
		Subcommands: []*cli.Command{userSet, userList, userRemove},
	}

	tokenCreate := &cli.Command{
		Name:        "create",
		Description: "Create an API token. The value is shown once; store it in the client that uses it.",
		Arguments: []cli.ArgumentDefinition{
			{Name: "name", Description: "Label that identifies where the token is used (e.g. n8n, ci).", Required: true},
		},
		Options: []cli.OptionDefinition{
			{Name: "--scope", Description: "Comma-separated scopes: read, write, admin (default read,write).", Argument: &cli.OptionArgument{Name: "scopes"}, Default: "read,write"},
			{Name: "--expires", Description: "Days until the token expires. Without it the token does not expire.", Argument: &cli.OptionArgument{Name: "days"}},
		},
		ExitCodes: codes,
		Examples:  []string{m.Bin + " server token create n8n", m.Bin + " server token create ci --scope read --expires 90"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			rawStr := ctx.Options.String("scope")
			if rawStr == "" {
				rawStr = "read,write"
			}
			var raw []string
			for _, s := range strings.Split(rawStr, ",") {
				if t := strings.TrimSpace(s); t != "" {
					raw = append(raw, t)
				}
			}
			var invalid []string
			for _, s := range raw {
				found := false
				for _, k := range auth.Scopes {
					if s == string(k) {
						found = true
						break
					}
				}
				if !found {
					invalid = append(invalid, s)
				}
			}
			if len(invalid) > 0 {
				names := scopeNames(auth.Scopes)
				return cli.Result{}, app.ErrUsage(fmt.Sprintf("Unknown scope: %s. Use %s.", strings.Join(invalid, ", "), strings.Join(names, ", ")))
			}
			normalized, err := auth.NormalizeScopes(raw)
			if err != nil {
				return cli.Result{}, err
			}
			expiresRaw, expiresPresent := "", false
			if ctx.Options.Has("expires") {
				expiresRaw = ctx.Options.String("expires")
				expiresPresent = true
			}
			expiresAt, _, err := parseServerExpiry(expiresRaw, expiresPresent)
			if err != nil {
				return cli.Result{}, err
			}
			created, err := auth.CreateApiToken(ctx.Args[0], normalized, expiresAt)
			if err != nil {
				return cli.Result{}, err
			}
			return cli.Result{
				Data: created,
				TextFunc: func() string {
					expiry := "no expiry"
					if created.Info.ExpiresAt != nil {
						expiry = "expires " + serverWhen(created.Info.ExpiresAt)
					}
					return cli.Blocks(
						created.Token,
						cli.Color.Dim(fmt.Sprintf("%s · %s · %s", created.Info.Name, strings.Join(scopeNames(created.Info.Scopes), ", "), expiry)),
						cli.Color.Warn("This is the only time the token is shown."),
					)
				},
			}, nil
		},
	}

	tokenList := &cli.Command{
		Name:        "list",
		Description: "List API tokens without their values.",
		ExitCodes:   codes,
		Examples:    []string{m.Bin + " server token list --json"},
		Run: func(_ *cli.Context) (cli.Result, error) {
			tokens, err := auth.ListApiTokens()
			if err != nil {
				return cli.Result{}, err
			}
			return cli.Result{
				Data: map[string]any{"tokens": tokens},
				TextFunc: func() string {
					if len(tokens) == 0 {
						return cli.Color.Dim("no API tokens")
					}
					rows := make([][2]string, len(tokens))
					for i, t := range tokens {
						expiry := ""
						if t.ExpiresAt != nil {
							expiry = fmt.Sprintf(" · expires %s", serverWhen(t.ExpiresAt))
						}
						rows[i] = [2]string{t.ID, fmt.Sprintf("%s · %s… · %s · last used %s%s", t.Name, t.Prefix, strings.Join(scopeNames(t.Scopes), ","), serverWhen(t.LastUsedAt), expiry)}
					}
					return cli.Table(rows)
				},
			}, nil
		},
	}

	tokenRotate := &cli.Command{
		Name:        "rotate",
		Description: "Generate a new value for an API token and invalidate the old one in the same vault write. Keeps name and scopes.",
		Arguments: []cli.ArgumentDefinition{
			{Name: "id", Description: "Token id shown by `server token list` (tok_...).", Required: true},
		},
		Options: []cli.OptionDefinition{
			{Name: "--expires", Description: "Days until the new token expires. Without it, keeps the original expiry rule.", Argument: &cli.OptionArgument{Name: "days"}},
		},
		ExitCodes: codes,
		Examples:  []string{m.Bin + " server token rotate tok_0123456789", m.Bin + " server token rotate tok_0123456789 --expires 90"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			id := ctx.Args[0]
			override := ctx.Options.Has("expires")
			var expiresAt string
			if override {
				v, _, err := parseServerExpiry(ctx.Options.String("expires"), true)
				if err != nil {
					return cli.Result{}, err
				}
				expiresAt = v
			}
			rotated, err := auth.RotateApiToken(id, expiresAt, override)
			if err != nil {
				return cli.Result{}, err
			}
			return cli.Result{
				Data: rotated,
				TextFunc: func() string {
					expiry := "no expiry"
					if rotated.Info.ExpiresAt != nil {
						expiry = "expires " + serverWhen(rotated.Info.ExpiresAt)
					}
					return cli.Blocks(
						rotated.Token,
						cli.Color.Dim(fmt.Sprintf("%s · %s (replaced %s) · %s · %s", rotated.Info.Name, rotated.Info.ID, rotated.Replaced, strings.Join(scopeNames(rotated.Info.Scopes), ", "), expiry)),
						cli.Color.Warn("This is the only time the token is shown."),
					)
				},
			}, nil
		},
	}

	tokenRevoke := &cli.Command{
		Name:        "revoke",
		Description: "Revoke an API token by id.",
		Arguments: []cli.ArgumentDefinition{
			{Name: "id", Description: "Token id shown by `server token list` (tok_...).", Required: true},
		},
		ExitCodes: codes,
		Examples:  []string{m.Bin + " server token revoke tok_0123456789"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			id := ctx.Args[0]
			removed, err := auth.RevokeApiToken(id)
			if err != nil {
				return cli.Result{}, err
			}
			if !removed {
				return cli.Result{}, app.ErrNotFound(fmt.Sprintf("Token %q does not exist.", id))
			}
			return cli.Result{
				Data: map[string]any{"id": id, "revoked": true},
				Text: fmt.Sprintf("%s token revoked: %s", cli.Color.OK("✓"), id),
			}, nil
		},
	}

	token := &cli.Command{
		Name:        "token",
		Description: "Manage API tokens for /api/v1 and /mcp.",
		Subcommands: []*cli.Command{tokenCreate, tokenList, tokenRotate, tokenRevoke},
	}

	oauthList := &cli.Command{
		Name:        "list",
		Description: "List OAuth clients (ChatGPT, claude.ai and others) and whether they are connected.",
		ExitCodes:   codes,
		Examples:    []string{m.Bin + " server oauth list"},
		Run: func(_ *cli.Context) (cli.Result, error) {
			clients, err := auth.ListOAuthClients()
			if err != nil {
				return cli.Result{}, err
			}
			return cli.Result{
				Data: map[string]any{"clients": clients},
				TextFunc: func() string {
					if len(clients) == 0 {
						return cli.Color.Dim("no OAuth clients")
					}
					rows := make([][2]string, len(clients))
					for i, c := range clients {
						state := cli.Color.Dim("not connected")
						if c.Connected {
							state = cli.Color.OK("connected")
						}
						scopes := strings.Join(scopeNames(c.Scopes), ",")
						if scopes == "" {
							scopes = "-"
						}
						rows[i] = [2]string{c.Name, fmt.Sprintf("%s · %s · last used %s · %s", state, scopes, serverWhen(c.LastUsedAt), c.ClientID)}
					}
					return cli.Table(rows)
				},
			}, nil
		},
	}

	oauthRevoke := &cli.Command{
		Name:        "revoke",
		Description: "Disconnect an OAuth client and revoke its tokens.",
		Arguments: []cli.ArgumentDefinition{
			{Name: "client-id", Description: "Client id shown by `server oauth list`.", Required: true},
		},
		ExitCodes: codes,
		Examples:  []string{m.Bin + " server oauth revoke client_abc123"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			id := ctx.Args[0]
			removed, err := auth.RevokeOAuthClient(id)
			if err != nil {
				return cli.Result{}, err
			}
			if !removed {
				return cli.Result{}, app.ErrNotFound(fmt.Sprintf("OAuth client %q does not exist.", id))
			}
			return cli.Result{
				Data: map[string]any{"clientId": id, "revoked": true},
				Text: fmt.Sprintf("%s OAuth client revoked: %s", cli.Color.OK("✓"), id),
			}, nil
		},
	}

	oauth := &cli.Command{
		Name:        "oauth",
		Description: "Manage OAuth clients connected to /mcp.",
		Subcommands: []*cli.Command{oauthList, oauthRevoke},
	}

	resetAuth := &cli.Command{
		Name:        "reset-auth",
		Description: "Remove every user, API token and OAuth connection. Credentials are kept.",
		Options: []cli.OptionDefinition{
			{Name: "--yes", Aliases: []string{"-y"}, Description: "Skip the confirmation."},
		},
		ExitCodes:   append(append([]app.ExitCode{}, codes...), app.ExitInterrupted),
		Interactive: true,
		Examples:    []string{m.Bin + " server reset-auth --yes"},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			if !ctx.Options.Bool("yes") {
				ok := cli.Confirm("Remove every user, API token and OAuth connection?", false, ctx.Stdin, ctx.StderrRaw)
				if !ok {
					return cli.Result{}, app.ErrInterrupted("Operation cancelled.")
				}
			}
			if err := auth.ResetAuth(); err != nil {
				return cli.Result{}, err
			}
			return cli.Result{
				Data: map[string]any{"reset": true},
				Text: fmt.Sprintf("%s authentication reset; the next %q prints a new setup code", cli.Color.OK("✓"), m.Bin+" serve"),
			}, nil
		},
	}

	return &cli.Command{
		Name:        "server",
		Description: "Status, connectivity, users, API tokens and OAuth clients of the web mode.",
		Subcommands: []*cli.Command{status, connect, user, token, oauth, resetAuth},
		Examples: []string{
			m.Bin + " server status",
			m.Bin + " server connect",
			m.Bin + " server user set admin --generate",
			m.Bin + " server token create n8n --scope read",
			m.Bin + " server oauth list",
		},
	}
}
