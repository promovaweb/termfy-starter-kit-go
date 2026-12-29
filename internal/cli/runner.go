// CLI execution engine.
//
// RunCLI mounts the Cobra command tree from the registry, parses argv,
// handles global options (--help, --version, --skill, --opencli), runs the
// resolved command and formats text or --json output without calling os.Exit.
package cli

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/spf13/cobra"
)

// IO bundles streams used by RunCLIWithIO for production or tests.
type IO struct {
	Stdin  *os.File
	Stdout io.Writer
	Stderr io.Writer
}

// DefaultIO returns the standard process streams.
func DefaultIO() IO {
	return IO{
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}
}

// SkillProvider resolves embedded documentation text for --skill [topic].
type SkillProvider func(root *Command, topic string) (string, error)

type successEnvelope struct {
	OK      bool   `json:"ok"`
	Command string `json:"command"`
	Data    any    `json:"data"`
}

type errorEnvelope struct {
	OK      bool          `json:"ok"`
	Command string        `json:"command"`
	Error   app.ErrorJSON `json:"error"`
}

func writeLine(w io.Writer, text string) {
	if text == "" || w == nil {
		return
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	_, _ = io.WriteString(w, text)
}

func prefersJSON() bool {
	settings, err := config.ReadSettings()
	if err != nil {
		return false
	}
	val, ok := config.GetPath(settings, "output.format")
	if !ok {
		return false
	}
	s, _ := val.(string)
	return s == "json"
}

// PrintJSON writes the stable JSON success envelope to w.
func PrintJSON(w io.Writer, command string, data any) {
	out, err := MarshalJSONIndent(successEnvelope{
		OK:      true,
		Command: command,
		Data:    data,
	})
	if err != nil {
		return
	}
	writeLine(w, out)
}

// PrintErrorJSON writes the stable JSON error envelope to w.
func PrintErrorJSON(w io.Writer, command string, err *app.Error) {
	out, marshalErr := MarshalJSONIndent(errorEnvelope{
		OK:      false,
		Command: command,
		Error:   err.ToJSON(),
	})
	if marshalErr != nil {
		return
	}
	writeLine(w, out)
}

// RunCLI executes the CLI using standard process streams and returns the exit code.
func RunCLI(root *Command, argv []string, skillFn SkillProvider) app.ExitCode {
	return RunCLIWithIO(root, argv, skillFn, DefaultIO())
}

func hasJSONFlagBeforeDash(argv []string) bool {
	for _, tok := range argv {
		if tok == "--" {
			return false
		}
		if tok == "--json" {
			return true
		}
	}
	return false
}

// RunCLIWithIO executes the CLI using explicit IO streams and returns the exit code.
func RunCLIWithIO(root *Command, argv []string, skillFn SkillProvider, streams IO) app.ExitCode {
	m := app.GetManifest()
	jsonMode := hasJSONFlagBeforeDash(argv) || prefersJSON()
	commandName := m.Bin

	// Reset forcedColors after each run so in-process tests remain isolated.
	defer ForceColors(nil)

	// Mount the Cobra command tree from the registry.
	cobraRoot := BuildCobraTree(root)

	handleErr := func(err error) app.ExitCode {
		appErr := app.AsError(err)
		if appErr == nil {
			appErr = app.NewError(app.ExitGenericError, err.Error())
		}
		if jsonMode {
			PrintErrorJSON(streams.Stdout, commandName, appErr)
		} else {
			writeLine(
				streams.Stderr,
				fmt.Sprintf("%s %s %s", Color.Error("error"), appErr.Message, Color.Dim(fmt.Sprintf("[%d %s]", appErr.Code, app.ExitCodeName(appErr.Code)))),
			)
			if appErr.Code == app.ExitUsage {
				writeLine(streams.Stderr, Color.Dim(fmt.Sprintf("Use %q.", commandName+" --help")))
			}
		}
		return appErr.Code
	}

	parsed, err := Parse(root, argv)
	if err != nil {
		return handleErr(err)
	}

	if len(parsed.Path) > 0 {
		commandName = m.Bin + " " + strings.Join(parsed.Path, " ")
	}
	if parsed.Options.Bool("json") {
		jsonMode = true
	} else if !parsed.Options.Has("json") {
		jsonMode = prefersJSON()
	}
	// The stdio MCP server owns stdout exclusively for JSON-RPC frames.
	if len(parsed.Path) == 1 && parsed.Path[0] == "mcp" && !parsed.Options.Bool("list") &&
		!parsed.Options.Bool("help") && !parsed.Options.Bool("version") && !parsed.Options.Has("skill") && !parsed.Options.Bool("opencli") {
		jsonMode = false
	}
	if parsed.Options.Bool("no-color") {
		f := false
		ForceColors(&f)
	}

	if parsed.Options.Bool("version") {
		if jsonMode {
			PrintJSON(streams.Stdout, commandName, map[string]any{
				"bin":     m.Bin,
				"version": m.Version,
			})
		} else {
			writeLine(streams.Stdout, fmt.Sprintf("%s %s", m.Bin, m.Version))
		}
		return app.ExitSuccess
	}

	if parsed.Options.Bool("opencli") {
		doc := GenerateOpenCLI(root)
		out, marshalErr := MarshalJSONIndent(doc)
		if marshalErr != nil {
			return handleErr(marshalErr)
		}
		writeLine(streams.Stdout, out)
		return app.ExitSuccess
	}

	if parsed.Options.Has("skill") {
		topic := parsed.Options.String("skill")
		if skillFn == nil {
			return handleErr(app.ErrConfig("Embedded documentation provider is not configured."))
		}
		text, skillErr := skillFn(root, topic)
		if skillErr != nil {
			return handleErr(skillErr)
		}
		if jsonMode {
			topicLabel := topic
			if topicLabel == "" {
				topicLabel = "all"
			}
			PrintJSON(streams.Stdout, commandName, map[string]any{
				"topic":    topicLabel,
				"markdown": text,
			})
		} else {
			writeLine(streams.Stdout, text)
		}
		return app.ExitSuccess
	}

	if parsed.Options.Bool("help") || parsed.Command.Run == nil {
		help := RenderHelp(root, parsed.Path, parsed.Command)
		if jsonMode {
			PrintJSON(streams.Stdout, commandName, map[string]any{
				"help": StripANSI(help),
			})
		} else {
			writeLine(streams.Stdout, help)
		}
		if parsed.Options.Bool("help") {
			return app.ExitSuccess
		}
		return app.ExitUsage
	}

	// Dispatch through the Cobra command tree matching parsed.Path.
	targetCobra := cobraRoot
	for _, seg := range parsed.Path {
		if found, _, findErr := targetCobra.Find([]string{seg}); findErr == nil && found != nil {
			targetCobra = found
		}
	}

	var result Result
	targetCobra.RunE = func(_ *cobra.Command, _ []string) error {
		outFile, _ := streams.Stdout.(*os.File)
		ctx := &Context{
			Args:        parsed.Args,
			Options:     parsed.Options,
			JSON:        jsonMode,
			Path:        parsed.Path,
			Stdout:      func(s string) { writeLine(streams.Stdout, s) },
			Stderr:      func(s string) { writeLine(streams.Stderr, s) },
			Stdin:       streams.Stdin,
			StderrRaw:   streams.Stderr,
			Interactive: IsTTY(streams.Stdin) && IsTTY(outFile),
		}
		var runErr error
		result, runErr = parsed.Command.Run(ctx)
		return runErr
	}
	cobraRoot.SetArgs(parsed.Path)
	if err := cobraRoot.Execute(); err != nil {
		return handleErr(err)
	}

	if !result.SuppressOutput {
		if jsonMode {
			PrintJSON(streams.Stdout, commandName, result.Data)
		} else {
			writeLine(streams.Stdout, result.RenderText())
		}
	}
	return result.Code
}
