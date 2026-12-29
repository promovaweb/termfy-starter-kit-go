// Tests for registry-generated Bash, Zsh and Fish shell completion scripts.
package cli_test

import (
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
)

func demoRoot() *cli.Command {
	return &cli.Command{
		Name:        "demo",
		Description: "Demo",
		Subcommands: []*cli.Command{
			{
				Name:        "config",
				Description: "Config",
				Subcommands: []*cli.Command{
					{
						Name:        "get",
						Description: "Get",
						Arguments: []cli.ArgumentDefinition{
							{Name: "key", Description: "Key", Values: []string{"theme", "format"}},
						},
						Options: []cli.OptionDefinition{
							{Name: "--mode", Description: "Mode", Argument: &cli.OptionArgument{Name: "mode", Values: []string{"fast", "slow"}}},
						},
					},
				},
			},
			{Name: "hidden", Description: "Hidden", Hidden: true},
		},
	}
}

func TestCompletionScriptsContainNestedCommandsGlobalsAndEnums(t *testing.T) {
	root := demoRoot()
	for _, shellName := range cli.CompletionShells() {
		shell := cli.CompletionShell(shellName)
		script := cli.GenerateCompletion(root, shell)
		for _, want := range []string{"config", "get", "--json", "--mode", "fast", "theme"} {
			if !strings.Contains(script, want) {
				t.Fatalf("%s script missing %q", shellName, want)
			}
		}
		if strings.Contains(script, "hidden") {
			t.Fatalf("%s script should not contain hidden command", shellName)
		}
		if script != cli.GenerateCompletion(root, shell) {
			t.Fatalf("%s script is not deterministic", shellName)
		}
	}
}

func runBashComplete(t *testing.T, root *cli.Command, words []string) []string {
	t.Helper()
	escaped := make([]string, len(words))
	for i, w := range words {
		escaped[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
	}
	cmdStr := fmt.Sprintf(
		"%s\nCOMP_WORDS=(%s); COMP_CWORD=%d; _complete_demo; printf '%%s\\n' \"${COMPREPLY[@]}\"",
		cli.GenerateCompletion(root, cli.ShellBash),
		strings.Join(escaped, " "),
		len(words)-1,
	)
	out, err := exec.Command("bash", "-c", cmdStr).CombinedOutput()
	if err != nil {
		t.Fatalf("bash completion failed: %v\n%s", err, string(out))
	}
	trimmed := strings.TrimSpace(string(out))
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "\n")
}

func TestBashCompletionContextBehavior(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	root := demoRoot()

	got := runBashComplete(t, root, []string{"demo", "config", ""})
	if !slices.Contains(got, "get") {
		t.Fatalf("expected 'get' in %v", got)
	}
	if slices.Contains(got, "--mode") {
		t.Fatalf("did not expect '--mode' in %v", got)
	}
	if got := runBashComplete(t, root, []string{"demo", "config", "get", "--mode", "f"}); !slices.Equal(got, []string{"fast"}) {
		t.Fatalf("got %v, want [fast]", got)
	}
	if got := runBashComplete(t, root, []string{"demo", "--json", "config", "get", "t"}); !slices.Equal(got, []string{"theme"}) {
		t.Fatalf("got %v, want [theme]", got)
	}
	if got := runBashComplete(t, root, []string{"demo", "config", "get", "--mode=sl"}); !slices.Equal(got, []string{"--mode=slow"}) {
		t.Fatalf("got %v, want [--mode=slow]", got)
	}
	if got := runBashComplete(t, root, []string{"demo", "config", "get", "--", "t"}); !slices.Equal(got, []string{"theme"}) {
		t.Fatalf("got %v, want [theme]", got)
	}
}

func TestCompletionShellSyntax(t *testing.T) {
	root := demoRoot()
	for _, shellName := range cli.CompletionShells() {
		if _, err := exec.LookPath(shellName); err != nil {
			continue
		}
		cmd := exec.Command(shellName, "-n")
		cmd.Stdin = strings.NewReader(cli.GenerateCompletion(root, cli.CompletionShell(shellName)))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s -n failed: %v\n%s", shellName, err, string(out))
		}
	}
}

func TestNativeZshCompletion(t *testing.T) {
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh not available")
	}
	root := demoRoot()
	script := cli.GenerateCompletion(root, cli.ShellZsh)
	if strings.Contains(script, "bashcompinit") {
		t.Fatalf("zsh script must not use bashcompinit")
	}
	cmd := exec.Command("zsh", "-c", script+`
		[[ $_comps[demo] = _complete_demo ]] || exit 1
		compadd() { print -rl -- "${COMPREPLY[@]}"; }
		words=(demo config get --mode f); CURRENT=5
		_complete_demo
	`)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("zsh completion failed: %v\n%s", err, string(out))
	}
	if strings.TrimSpace(string(out)) != "fast" {
		t.Fatalf("zsh completion output = %q, want fast", strings.TrimSpace(string(out)))
	}
}
