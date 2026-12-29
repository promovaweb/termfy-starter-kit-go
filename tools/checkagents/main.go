// Validates shared project rules, skill links and MCP parity without writing files.
//
// Checks: AGENTS.md smaller than 24000 bytes and CLAUDE.md with the same
// content; every symlink under .agents, .claude and .codex resolves; every
// skill in .agents/skills has YAML frontmatter with a matching name and a
// nonempty description and a .claude/skills link to the same source; MCP
// servers match between .mcp.json, .codex/config.toml and the Antigravity
// plugins in .agents/plugins. Absent MCP configuration is allowed.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/BurntSushi/toml"
)

// CheckAgents returns diagnostics for a repository; absent MCP configuration is allowed.
func CheckAgents(root string) []string {
	var errs []string
	attempt := func(label string, fn func() error) {
		if err := fn(); err != nil {
			errs = append(errs, label+": "+err.Error())
		}
	}

	attempt("rules", func() error {
		agents, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
		if err != nil {
			return err
		}
		if len(agents) >= 24000 {
			errs = append(errs, "AGENTS.md must be smaller than 24000 bytes")
		}
		claude, err := os.ReadFile(filepath.Join(root, "CLAUDE.md"))
		if err != nil {
			return err
		}
		if string(claude) != string(agents) {
			errs = append(errs, "CLAUDE.md must resolve to the same rules as AGENTS.md")
		}
		return nil
	})

	var walk func(path string)
	walk = func(path string) {
		entries, err := os.ReadDir(path)
		if err != nil {
			return
		}
		for _, entry := range entries {
			child := filepath.Join(path, entry.Name())
			info, err := os.Lstat(child)
			if err != nil {
				continue
			}
			if info.Mode()&os.ModeSymlink != 0 {
				attempt(child, func() error {
					_, err := filepath.EvalSymlinks(child)
					return err
				})
			} else if entry.IsDir() {
				walk(child)
			}
		}
	}
	for _, dir := range []string{".agents", ".claude", ".codex"} {
		walk(filepath.Join(root, dir))
	}

	skillsDir := filepath.Join(root, ".agents", "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		errs = append(errs, ".agents/skills missing")
	} else {
		for _, entry := range entries {
			name := entry.Name()
			attempt("skill "+name, func() error {
				source := filepath.Join(skillsDir, name)
				text, err := os.ReadFile(filepath.Join(source, "SKILL.md"))
				if err != nil {
					return err
				}
				meta, err := parseFrontmatter(string(text))
				if err != nil {
					return err
				}
				if meta["name"] != name || strings.TrimSpace(meta["description"]) == "" {
					return fmt.Errorf("frontmatter requires matching name and nonempty description")
				}
				link := filepath.Join(root, ".claude", "skills", name)
				info, err := os.Lstat(link)
				if err != nil {
					return err
				}
				if info.Mode()&os.ModeSymlink == 0 {
					return fmt.Errorf("Claude skill must link to .agents/skills source")
				}
				resolvedLink, err := filepath.EvalSymlinks(link)
				if err != nil {
					return err
				}
				resolvedSource, err := filepath.EvalSymlinks(source)
				if err != nil {
					return err
				}
				if resolvedLink != resolvedSource {
					return fmt.Errorf("Claude skill must link to .agents/skills source")
				}
				return nil
			})
		}
	}

	attempt("MCP", func() error {
		source := map[string]any{}
		if data, err := os.ReadFile(filepath.Join(root, ".mcp.json")); err == nil {
			var doc struct {
				MCPServers map[string]any `json:"mcpServers"`
			}
			if err := json.Unmarshal(data, &doc); err != nil {
				return err
			}
			if doc.MCPServers != nil {
				source = doc.MCPServers
			}
		}
		codex := map[string]any{}
		if data, err := os.ReadFile(filepath.Join(root, ".codex", "config.toml")); err == nil {
			var doc struct {
				MCPServers map[string]any `toml:"mcp_servers"`
			}
			if _, err := toml.Decode(string(data), &doc); err != nil {
				return err
			}
			if doc.MCPServers != nil {
				codex = tomlToJSON(doc.MCPServers)
			}
		}
		agy := map[string]any{}
		pluginsDir := filepath.Join(root, ".agents", "plugins")
		if pluginEntries, err := os.ReadDir(pluginsDir); err == nil {
			for _, pe := range pluginEntries {
				configPath := filepath.Join(pluginsDir, pe.Name(), "mcp_config.json")
				if _, err := os.Stat(configPath); err != nil {
					continue
				}
				manifestData, err := os.ReadFile(filepath.Join(pluginsDir, pe.Name(), "plugin.json"))
				if err != nil {
					return err
				}
				var manifest map[string]any
				if err := json.Unmarshal(manifestData, &manifest); err != nil {
					return err
				}
				if disabled, ok := manifest["disabled"].(bool); ok && disabled {
					return fmt.Errorf("%s: invalid or disabled plugin", pe.Name())
				}
				data, err := os.ReadFile(configPath)
				if err != nil {
					return err
				}
				var doc struct {
					MCPServers map[string]any `json:"mcpServers"`
				}
				if err := json.Unmarshal(data, &doc); err != nil {
					return err
				}
				for key, value := range doc.MCPServers {
					if _, exists := agy[key]; exists {
						return fmt.Errorf("duplicate plugin server: %s", key)
					}
					agy[key] = value
				}
			}
		}
		normalize := func(servers map[string]any) (map[string]any, error) {
			out := map[string]any{}
			for name, raw := range servers {
				server, ok := raw.(map[string]any)
				if !ok {
					return nil, fmt.Errorf("%s: invalid server", name)
				}
				config := map[string]any{}
				for k, v := range server {
					if k == "type" {
						if v != "stdio" && v != "http" {
							return nil, fmt.Errorf("%s: unsupported transport", name)
						}
						continue
					}
					config[k] = v
				}
				if _, hasCommand := config["command"]; hasCommand {
					if _, ok := config["args"]; !ok {
						config["args"] = []any{}
					}
					if _, ok := config["env"]; !ok {
						config["env"] = map[string]any{}
					}
				}
				out[name] = config
			}
			return out, nil
		}
		normSource, err := normalize(source)
		if err != nil {
			return err
		}
		normCodex, err := normalize(codex)
		if err != nil {
			return err
		}
		normAgy, err := normalize(agy)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(normSource, normCodex) {
			errs = append(errs, "MCP servers differ: .mcp.json / Codex")
		}
		if !reflect.DeepEqual(normSource, normAgy) {
			errs = append(errs, "MCP servers differ: .mcp.json / Antigravity plugins")
		}
		return nil
	})

	return errs
}

// parseFrontmatter parses the YAML frontmatter of a SKILL.md file. It accepts
// plain `key: value` lines and rejects values a YAML parser would reject.
func parseFrontmatter(text string) (map[string]string, error) {
	if !strings.HasPrefix(text, "---\n") && !strings.HasPrefix(text, "---\r\n") {
		return nil, fmt.Errorf("missing YAML frontmatter")
	}
	rest := strings.TrimPrefix(text, "---\r\n")
	rest = strings.TrimPrefix(rest, "---\n")
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return nil, fmt.Errorf("missing YAML frontmatter")
	}
	meta := map[string]string{}
	for _, line := range strings.Split(rest[:end], "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("invalid frontmatter line: %s", line)
		}
		value = strings.TrimSpace(value)
		if strings.HasPrefix(value, "[") && !strings.HasSuffix(value, "]") {
			return nil, fmt.Errorf("invalid frontmatter value for %s", key)
		}
		if !strings.HasPrefix(value, "\"") && strings.Contains(value, ": ") {
			return nil, fmt.Errorf("invalid frontmatter value for %s", key)
		}
		meta[strings.TrimSpace(key)] = strings.Trim(value, "\"")
	}
	return meta, nil
}

// tomlToJSON converts TOML-decoded values to JSON-like values for comparison.
func tomlToJSON(in map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range in {
		out[k] = convertValue(v)
	}
	return out
}

func convertValue(v any) any {
	switch value := v.(type) {
	case map[string]any:
		return tomlToJSON(value)
	case []map[string]any:
		out := make([]any, len(value))
		for i, item := range value {
			out[i] = tomlToJSON(item)
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, item := range value {
			out[i] = convertValue(item)
		}
		return out
	case int64:
		return float64(value)
	default:
		return v
	}
}

func main() {
	root, _ := os.Getwd()
	errs := CheckAgents(root)
	for _, e := range errs {
		fmt.Fprintln(os.Stderr, "✗ "+e)
	}
	if len(errs) > 0 {
		os.Exit(1)
	}
	fmt.Println("✓ Agent rules, skill links, YAML and MCP configurations match")
}
