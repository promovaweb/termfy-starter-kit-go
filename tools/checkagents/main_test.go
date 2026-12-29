// Tests for the agent configuration checker, against isolated fixtures.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixture(t *testing.T, root, rel, text string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFixture(t, root, "AGENTS.md", "Rules\n")
	if err := os.Symlink("AGENTS.md", filepath.Join(root, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, ".agents/skills/demo/SKILL.md", "---\nname: demo\ndescription: Test skill\n---\n")
	if err := os.MkdirAll(filepath.Join(root, ".claude/skills"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../.agents/skills/demo", filepath.Join(root, ".claude/skills/demo")); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestAcceptsSharedRulesWithoutMCP checks the happy path.
func TestAcceptsSharedRulesWithoutMCP(t *testing.T) {
	if errs := CheckAgents(fixture(t)); len(errs) != 0 {
		t.Fatalf("errs=%v", errs)
	}
}

// TestRejectsBrokenClaudeLink checks missing, copied and broken skill links.
func TestRejectsBrokenClaudeLink(t *testing.T) {
	for _, mode := range []string{"missing", "copy", "broken"} {
		root := fixture(t)
		link := filepath.Join(root, ".claude/skills/demo")
		_ = os.Remove(link)
		if mode == "copy" {
			_ = os.MkdirAll(link, 0o755)
		}
		if mode == "broken" {
			_ = os.Symlink("missing", link)
		}
		if errs := CheckAgents(root); len(errs) == 0 {
			t.Fatalf("mode %s: expected errors", mode)
		}
	}
}

// TestRejectsInvalidFrontmatter checks name and description validation.
func TestRejectsInvalidFrontmatter(t *testing.T) {
	for _, meta := range []string{"name: [", "name: other\ndescription: ok", "name: demo", "name: demo\ndescription: text: invalid"} {
		root := fixture(t)
		writeFixture(t, root, ".agents/skills/demo/SKILL.md", "---\n"+meta+"\n---\n")
		if errs := CheckAgents(root); len(errs) == 0 {
			t.Fatalf("meta %q: expected errors", meta)
		}
	}
}

// TestRulesBoundary checks equal copies, divergence and the byte limit.
func TestRulesBoundary(t *testing.T) {
	root := fixture(t)
	_ = os.Remove(filepath.Join(root, "CLAUDE.md"))
	writeFixture(t, root, "CLAUDE.md", "Rules\n")
	if errs := CheckAgents(root); len(errs) != 0 {
		t.Fatalf("equal copies should pass: %v", errs)
	}
	writeFixture(t, root, "CLAUDE.md", "Other")
	if errs := CheckAgents(root); len(errs) == 0 {
		t.Fatal("divergent CLAUDE.md should fail")
	}
	writeFixture(t, root, "AGENTS.md", strings.Repeat("a", 24000))
	_ = os.Remove(filepath.Join(root, "CLAUDE.md"))
	_ = os.Symlink("AGENTS.md", filepath.Join(root, "CLAUDE.md"))
	if errs := CheckAgents(root); len(errs) == 0 {
		t.Fatal("24000-byte AGENTS.md should fail")
	}
}

// TestMCPParity checks the three MCP mirrors.
func TestMCPParity(t *testing.T) {
	root := fixture(t)
	config := `{"mcpServers":{"demo":{"command":"/bin/demo","args":["mcp"]}}}`
	writeFixture(t, root, ".mcp.json", config)
	if errs := CheckAgents(root); len(errs) == 0 {
		t.Fatal("missing mirrors should fail")
	}
	writeFixture(t, root, ".codex/config.toml", "[mcp_servers.demo]\ncommand = \"/bin/demo\"\nargs = [\"mcp\"]\n")
	writeFixture(t, root, ".agents/plugins/demo/mcp_config.json", config)
	writeFixture(t, root, ".agents/plugins/demo/plugin.json", `{"name":"demo"}`)
	if errs := CheckAgents(root); len(errs) != 0 {
		t.Fatalf("matching mirrors should pass: %v", errs)
	}
}
