// Tests for argv parsing, registry validation and Cobra tree parity.
package cli_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli/commands"
)

func TestParserNestedSubcommandsArgsAndOptions(t *testing.T) {
	root := commands.Root()
	p, err := cli.Parse(root, []string{"config", "set", "output.format", "json", "--json"})
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if !slices.Equal(p.Path, []string{"config", "set"}) {
		t.Fatalf("Path = %v, want [config set]", p.Path)
	}
	if !slices.Equal(p.Args, []string{"output.format", "json"}) {
		t.Fatalf("Args = %v, want [output.format json]", p.Args)
	}
	if !p.Options.Bool("json") {
		t.Fatalf("expected --json=true")
	}
}

func TestParserInlineAndAliases(t *testing.T) {
	root := commands.Root()
	p, err := cli.Parse(root, []string{"tui", "--tab=about"})
	if err != nil || p.Options.String("tab") != "about" {
		t.Fatalf("expected tab=about, got %q, %v", p.Options.String("tab"), err)
	}
	h, err := cli.Parse(root, []string{"-h"})
	if err != nil || !h.Options.Bool("help") {
		t.Fatalf("expected help=true, got %v, %v", h.Options["help"], err)
	}
}

func TestParserSkillOptionalValue(t *testing.T) {
	root := commands.Root()
	p1, err := cli.Parse(root, []string{"--skill"})
	if err != nil || !p1.Options.Bool("skill") {
		t.Fatalf("expected --skill=true, got %v, %v", p1.Options["skill"], err)
	}
	p2, err := cli.Parse(root, []string{"--skill", "mcp"})
	if err != nil || p2.Options.String("skill") != "mcp" {
		t.Fatalf("expected --skill=mcp, got %q, %v", p2.Options.String("skill"), err)
	}
}

func TestParserRejectsUnknownOptionAndShortGrouping(t *testing.T) {
	root := commands.Root()
	for _, argv := range [][]string{{"about", "--nothing"}, {"-hV"}} {
		_, err := cli.Parse(root, argv)
		appErr := app.AsError(err)
		if appErr == nil || appErr.Code != app.ExitUsage {
			t.Fatalf("argv=%v: expected ExitUsage, got %v", argv, err)
		}
	}
}

func TestParserMissingRequiredAndInvalidEnum(t *testing.T) {
	root := commands.Root()
	if _, err := cli.Parse(root, []string{"config", "get"}); err == nil || !strings.Contains(err.Error(), "Missing arguments") {
		t.Fatalf("expected missing arguments error, got %v", err)
	}
	if _, err := cli.Parse(root, []string{"tui", "--tab", "nothing"}); err == nil || !strings.Contains(err.Error(), "Accepted") {
		t.Fatalf("expected accepted values error for --tab, got %v", err)
	}
	if _, err := cli.Parse(root, []string{"skill", "nothing"}); err == nil || !strings.Contains(err.Error(), "Accepted") {
		t.Fatalf("expected accepted values error for skill, got %v", err)
	}
}

func TestParserDoubleDashEndsOptions(t *testing.T) {
	root := commands.Root()
	p, err := cli.Parse(root, []string{"config", "get", "--", "--json"})
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if !slices.Equal(p.Args, []string{"--json"}) {
		t.Fatalf("Args = %v, want [--json]", p.Args)
	}
	if p.Options.Has("json") {
		t.Fatalf("expected json option to be unset")
	}
}

func TestCobraTreeMirrorsRegistry(t *testing.T) {
	root := commands.Root()
	cobraRoot := cli.BuildCobraTree(root)
	if cobraRoot.Use != root.Name {
		t.Fatalf("cobra root Use = %q, want %q", cobraRoot.Use, root.Name)
	}
	if len(cobraRoot.Commands()) != len(root.Subcommands) {
		t.Fatalf("cobra subcommand count = %d, want %d", len(cobraRoot.Commands()), len(root.Subcommands))
	}
}
