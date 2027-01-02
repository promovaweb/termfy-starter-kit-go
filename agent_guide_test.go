package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// agentGuideMaxBytes is the upper size limit for COMECE-COM-AGENTE.md so an
// agent can read the entire guide in a single pass.
const agentGuideMaxBytes = 24 * 1024

// TestAgentGuideREADMEURLAndReferences verifies that COMECE-COM-AGENTE.md stays
// within 24 KB, README.md includes the standard copy-paste prompts pointing to
// the raw guide URL, no forbidden origin disclaimer appears, and every key
// repository file and Makefile target cited in the guide exists.
func TestAgentGuideREADMEURLAndReferences(t *testing.T) {
	t.Parallel()

	repoRoot, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}

	guideBytes, err := os.ReadFile(filepath.Join(repoRoot, "COMECE-COM-AGENTE.md"))
	if err != nil {
		t.Fatalf("read COMECE-COM-AGENTE.md: %v", err)
	}
	if len(guideBytes) > agentGuideMaxBytes {
		t.Fatalf("COMECE-COM-AGENTE.md has %d bytes, want <= %d bytes", len(guideBytes), agentGuideMaxBytes)
	}
	guide := string(guideBytes)

	readmeBytes, err := os.ReadFile(filepath.Join(repoRoot, "README.md"))
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}
	readme := string(readmeBytes)

	expectedURL := "https://raw.githubusercontent.com/promovaweb/termfy-starter-kit-go/main/COMECE-COM-AGENTE.md"
	if !strings.Contains(readme, "## Comece com seu agente") {
		t.Fatal("README.md missing '## Comece com seu agente' section")
	}
	if !strings.Contains(readme, expectedURL) {
		t.Fatalf("README.md does not contain expected guide URL %q", expectedURL)
	}
	for _, required := range []string{
		"O que eu quero fazer: [ESCREVA AQUI,",
		"Antes de escrever código, leia este arquivo inteiro e siga na ordem:",
		"teste com o servidor falso",
		"Não peça minhas chaves na conversa nem grave chaves no código. Pergunte antes de chamar a API de verdade.",
		"servidor MCP",
	} {
		if !strings.Contains(readme, required) {
			t.Errorf("README.md 'Comece com seu agente' missing required prompt fragment %q", required)
		}
	}

	forbiddenOrigin := "não " + "oficial"
	if strings.Contains(strings.ToLower(readme), forbiddenOrigin) {
		t.Fatal("README.md must not contain the forbidden origin disclaimer")
	}
	if strings.Contains(strings.ToLower(guide), forbiddenOrigin) {
		t.Fatal("COMECE-COM-AGENTE.md must not contain the forbidden origin disclaimer")
	}

	for _, relPath := range []string{
		"AGENTS.md",
		"CLISPEC.md",
		"termfy.toml",
		".env.example",
		"tools/init/main.go",
		"internal/app/exitcodes.go",
		"internal/cli/commands/root.go",
		"internal/tui/screens/registry.go",
		"internal/config/settings.go",
		"internal/config/credentials.go",
		"template/command/example.go",
		"template/screen/example.go",
		"template/tool/example.go",
		"skills/termfy-app/SKILL.md",
		"docs/customize-template.md",
		"docs/architecture.md",
		"docs/cli.md",
		"docs/tui.md",
		"docs/mcp.md",
		"docs/web.md",
		"docs/configuration.md",
		"docs/exit-codes.md",
		"docs/docker.md",
		"docs/release.md",
	} {
		if _, statErr := os.Stat(filepath.Join(repoRoot, relPath)); statErr != nil {
			t.Errorf("file %q cited in COMECE-COM-AGENTE.md does not exist: %v", relPath, statErr)
		}
	}

	makeBytes, err := os.ReadFile(filepath.Join(repoRoot, "Makefile"))
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	makefile := string(makeBytes)
	for _, target := range []string{"opencli:", "validate:", "build:", "web:", "web-check:", "docker-build:", "test:", "test-template:"} {
		if !strings.Contains(makefile, target) {
			t.Errorf("Makefile target %q cited in COMECE-COM-AGENTE.md not found", target)
		}
	}
}
