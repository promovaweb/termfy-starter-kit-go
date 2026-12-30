// `serve` command: starts the web mode (HTTP API, MCP over Streamable HTTP,
// OAuth 2.1 server and embedded web app).
//
// Address and public URL come from settings.toml (`server.*`) unless overridden
// by options. While no user exists, the one-time setup code is printed to
// stderr. SIGINT and SIGTERM trigger a clean shutdown.
package commands

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/auth"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/mcpserver"
	"github.com/promovaweb/termfy-starter-kit-go/internal/server"
	"github.com/promovaweb/termfy-starter-kit-go/internal/skill"
	webembed "github.com/promovaweb/termfy-starter-kit-go/internal/web"
)

func parseServePort(raw string, present bool) (int, bool, error) {
	if !present {
		return 0, false, nil
	}
	port, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || port < 0 || port > 65535 {
		return 0, false, app.ErrUsage(fmt.Sprintf("Invalid port: %s. Use 0 to 65535.", raw))
	}
	return port, true, nil
}

func openBrowser(target string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", target)
	case "windows":
		cmd = exec.Command("cmd", "/c", "start", "", target)
	default:
		cmd = exec.Command("xdg-open", target)
	}
	_ = cmd.Start()
}

// ServeCommand returns the declarative `serve` command definition.
func ServeCommand(getRoot func() *cli.Command) *cli.Command {
	m := app.GetManifest()
	return &cli.Command{
		Name:        "serve",
		Description: "Start the web mode: web app, HTTP API, MCP over HTTP and OAuth for ChatGPT and claude.ai.",
		LongDescription: "Defaults come from settings.toml: server.host, server.port and server.public_url.\n" +
			"Set server.public_url to the HTTPS address clients use (a tunnel or reverse proxy) before connecting ChatGPT or claude.ai.\n" +
			"While no user exists, a one-time setup code is printed on stderr; open the web app and create the first user with it.",
		Options: []cli.OptionDefinition{
			{Name: "--host", Description: "Address to listen on (default server.host, 127.0.0.1). Use 0.0.0.0 to accept other machines.", Argument: &cli.OptionArgument{Name: "address"}},
			{Name: "--port", Description: "TCP port (default server.port, derived from the binary name). 0 picks a free port.", Argument: &cli.OptionArgument{Name: "number"}},
			{Name: "--public-url", Description: "Public base URL used in OAuth metadata and links (default server.public_url).", Argument: &cli.OptionArgument{Name: "url"}},
			{Name: "--open", Description: "Open the web app in the default browser after starting."},
		},
		ExitCodes: []app.ExitCode{app.ExitServer, app.ExitConfig},
		Examples: []string{
			m.Bin + " serve",
			m.Bin + " serve --port 4321 --open",
			m.Bin + " serve --host 0.0.0.0 --public-url https://tools.example.com",
		},
		Run: func(ctx *cli.Context) (cli.Result, error) {
			port, hasPort, err := parseServePort(ctx.Options.String("port"), ctx.Options.Has("port"))
			if err != nil {
				return cli.Result{}, err
			}
			providers := mcpserver.Providers{
				About: func() any { return AboutData() },
				Doctor: func() (any, bool) {
					report := CollectDoctorChecks()
					return report, report.OK
				},
				SkillText: func(topic string) (string, error) {
					return skill.SkillText(getRoot(), topic)
				},
				ServerStatus: func(c context.Context) (any, error) {
					return server.Status(c, 0)
				},
				CLIDocument: func() any {
					return cli.GenerateOpenCLI(getRoot())
				},
			}
			opts := server.Options{
				Host:         ctx.Options.String("host"),
				HasHost:      ctx.Options.Has("host"),
				Port:         port,
				HasPort:      hasPort,
				PublicURL:    ctx.Options.String("public-url"),
				HasPublicURL: ctx.Options.Has("public-url"),
				Providers:    providers,
				WebFS:        webembed.FS(),
				Log:          ctx.StderrRaw,
			}
			// Own SIGINT and SIGTERM before the port opens: a stop request that
			// arrives right after startup must shut down cleanly too.
			signal.Reset(os.Interrupt, syscall.SIGINT, syscall.SIGTERM)
			sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			running, err := server.Start(opts)
			if err != nil {
				return cli.Result{}, err
			}
			snap := running.Ctx.Snapshot()
			local := server.LocalBaseURL(snap.Host, snap.Port)
			lines := []string{
				fmt.Sprintf("%s %s %s serving on %s", cli.Color.OK("●"), m.Title, m.Version, local),
				fmt.Sprintf("  web app   %s", snap.PublicURL),
				fmt.Sprintf("  MCP       %s", snap.MCPURL),
				fmt.Sprintf("  API       %s/api/v1  (OpenAPI at /api/v1/openapi.json)", snap.PublicURL),
			}
			if summary, err := auth.AuthSummaryOf(); err == nil && summary.NeedsSetup {
				if code, err := auth.SetupCode(); err == nil {
					lines = append(lines, "", fmt.Sprintf("  %s: open %s/setup and enter the code %s", cli.Color.Warn("Setup"), snap.PublicURL, cli.Color.Strong(code)))
				}
			}
			if !strings.HasPrefix(snap.PublicURL, "https://") && snap.Host != "127.0.0.1" && snap.Host != "localhost" {
				lines = append(lines, "", cli.Color.Warn("  The public URL is not HTTPS. ChatGPT and claude.ai require HTTPS: set server.public_url behind a tunnel or proxy."))
			}
			ctx.Stderr(strings.Join(lines, "\n") + "\n\nPress Ctrl+C to stop.\n")
			if ctx.Options.Bool("open") {
				openBrowser(snap.PublicURL)
			}

			<-sigCtx.Done()
			_ = running.Stop(nil)
			return cli.Result{
				Data:           map[string]any{"stopped": true, "url": running.Ctx.PublicURL()},
				Text:           "",
				SuppressOutput: true,
			}, nil
		},
	}
}
