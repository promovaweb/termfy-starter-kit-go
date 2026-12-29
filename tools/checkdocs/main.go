// Checks that the embedded documentation covers the code.
//
// Every command path of the registry must appear in docs/cli.md, every
// screen id in docs/tui.md, every MCP tool, resource and prompt name in
// docs/mcp.md, every settings key in docs/configuration.md and every exit
// code name in docs/exit-codes.md. The check reads the Markdown as text and
// looks for the name inside backticks or as a table cell, so prose can keep
// its own wording. Exits with 1 on the first missing group.
package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli/commands"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/mcpserver"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui/screens"
)

func readDoc(file string, errs *[]string) string {
	data, err := os.ReadFile(file)
	if err != nil {
		*errs = append(*errs, file+" missing")
		return ""
	}
	m := app.GetManifest()
	r := strings.NewReplacer(
		"{{bin}}", m.Bin,
		"{{title}}", m.Title,
		"{{version}}", m.Version,
		"{{BIN}}", m.EnvPrefix,
	)
	return r.Replace(string(data))
}

func mentions(text, name string) bool {
	escaped := regexp.QuoteMeta(name)
	re := regexp.MustCompile("(`[^`]*" + escaped + "[^`]*`|\\|\\s*" + escaped + "\\s*\\||(^|\\W)" + escaped + "(\\W|$))")
	return re.MatchString(text)
}

func commandPaths(cmd *cli.Command, prefix []string) []string {
	var paths []string
	for _, sub := range cmd.Subcommands {
		if sub.Hidden {
			continue
		}
		path := append(append([]string{}, prefix...), sub.Name)
		paths = append(paths, strings.Join(path, " "))
		paths = append(paths, commandPaths(sub, path)...)
	}
	return paths
}

func main() {
	var errs []string

	cliDoc := readDoc("docs/cli.md", &errs)
	for _, path := range commandPaths(commands.Root(), nil) {
		parts := strings.Split(path, " ")
		direct := mentions(cliDoc, path)
		grouped := false
		if len(parts) == 2 {
			grouped = regexp.MustCompile(regexp.QuoteMeta(parts[0]) + "[^\\n]*" + regexp.QuoteMeta(parts[1])).MatchString(cliDoc)
		}
		if !direct && !grouped {
			errs = append(errs, fmt.Sprintf("docs/cli.md does not mention command %q", path))
		}
	}

	tuiDoc := readDoc("docs/tui.md", &errs)
	for _, id := range screens.IDs {
		if !mentions(tuiDoc, id) {
			errs = append(errs, fmt.Sprintf("docs/tui.md does not mention screen %q", id))
		}
	}

	mcpDoc := readDoc("docs/mcp.md", &errs)
	catalog := mcpserver.DescribeServer()
	for _, tool := range catalog.Tools {
		if !mentions(mcpDoc, tool.Name) {
			errs = append(errs, fmt.Sprintf("docs/mcp.md does not mention tool %q", tool.Name))
		}
	}
	for _, resource := range catalog.Resources {
		uri := regexp.MustCompile(`\{[^}]+\}`).ReplaceAllString(resource.URI, "{topic}")
		if !mentions(mcpDoc, uri) {
			errs = append(errs, fmt.Sprintf("docs/mcp.md does not mention resource %q", resource.URI))
		}
	}
	for _, prompt := range catalog.Prompts {
		if !mentions(mcpDoc, prompt.Name) {
			errs = append(errs, fmt.Sprintf("docs/mcp.md does not mention prompt %q", prompt.Name))
		}
	}

	confDoc := readDoc("docs/configuration.md", &errs)
	for _, setting := range config.SettingsSchema() {
		if !mentions(confDoc, setting.Key) {
			errs = append(errs, fmt.Sprintf("docs/configuration.md does not mention key %q", setting.Key))
		}
	}

	exitDoc := readDoc("docs/exit-codes.md", &errs)
	for _, code := range app.ExitCodeDescriptions() {
		if !mentions(exitDoc, code.Name) {
			errs = append(errs, fmt.Sprintf("docs/exit-codes.md does not mention exit code %q", code.Name))
		}
	}

	if len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintln(os.Stderr, "✗ "+e)
		}
		os.Exit(1)
	}
	fmt.Println("✓ docs/ covers every command, screen, tool, resource, prompt, setting and exit code")
}
