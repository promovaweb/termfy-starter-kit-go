// Checks that the Termfy framework skills are installed in the project.
//
// The starter kit depends on .agents/skills/termfy-*, installed by
// `make skills-install` (which calls `npx skills add`) and recorded in
// skills-lock.json. This program fails when a skill is missing or absent
// from the lock, so `make validate` reminds you to reinstall. It also flags
// termfy-* skills that the framework no longer ships, requires
// stack = "go" in termfy.toml and reads the "Compatibilidade" line of each
// skill (SKILL.md or references/go/guide.md when it exists) and warns when a
// skill needs a newer starter kit than the one the project came from
// (starter_kit in termfy.toml, recorded by tools/init). It never installs
// skills.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// ExpectedSkills are the Termfy framework skills every derived project installs.
var ExpectedSkills = []string{
	"termfy", "termfy-init", "termfy-brand", "termfy-clispec", "termfy-spec", "termfy-api-import", "termfy-config", "termfy-api", "termfy-database",
	"termfy-cli", "termfy-command-set", "termfy-mcp", "termfy-tui", "termfy-test", "termfy-review", "termfy-docs",
	"termfy-release", "termfy-mcp-client", "termfy-web",
}

type lockFile struct {
	Skills map[string]struct {
		Source string `json:"source"`
	} `json:"skills"`
}

type manifestFile struct {
	Stack      string `toml:"stack"`
	Bin        string `toml:"bin"`
	Version    string `toml:"version"`
	StarterKit string `toml:"starter_kit"`
}

func versionNumber(v string) int {
	n := 0
	for _, part := range strings.Split(v, ".") {
		num, _ := strconv.Atoi(part)
		n = n*1000 + num
	}
	return n
}

// CheckSkills returns errors and warnings for the project at root.
func CheckSkills(root string) (errs []string, warnings []string) {
	var lock lockFile
	lockData, err := os.ReadFile(filepath.Join(root, "skills-lock.json"))
	if err != nil || json.Unmarshal(lockData, &lock) != nil {
		errs = append(errs, "skills-lock.json missing or invalid. Run: make skills-install")
		lock.Skills = map[string]struct {
			Source string `json:"source"`
		}{}
	}

	var manifest manifestFile
	if _, err := toml.DecodeFile(filepath.Join(root, "termfy.toml"), &manifest); err != nil {
		errs = append(errs, "termfy.toml missing or invalid. Create it with: stack = \"go\"")
	} else if manifest.Stack != "go" {
		errs = append(errs, fmt.Sprintf("termfy.toml must declare stack = \"go\"; found %q", manifest.Stack))
	}

	kitVersion := manifest.Version
	if manifest.Bin != "termfy" && manifest.StarterKit != "" {
		kitVersion = manifest.StarterKit
	}

	compatRe := regexp.MustCompile(`Starter kit a partir da v(\d+\.\d+\.\d+)`)
	for _, name := range ExpectedSkills {
		dir := filepath.Join(root, ".agents", "skills", name)
		skillFile := filepath.Join(dir, "SKILL.md")
		if _, err := os.Stat(skillFile); err != nil {
			errs = append(errs, filepath.Join(".agents", "skills", name, "SKILL.md")+" missing")
		}
		if _, err := os.Stat(filepath.Join(dir, "references")); err != nil {
			errs = append(errs, filepath.Join(".agents", "skills", name, "references")+" missing")
		}
		if _, ok := lock.Skills[name]; !ok {
			errs = append(errs, name+" not recorded in skills-lock.json")
		}
		if data, err := os.ReadFile(skillFile); err == nil {
			text := string(data)
			guide := filepath.Join(dir, "references", "go", "guide.md")
			if guideData, err := os.ReadFile(guide); err == nil {
				text += string(guideData)
			}
			if m := compatRe.FindStringSubmatch(text); m != nil && kitVersion != "" {
				if versionNumber(m[1]) > versionNumber(kitVersion) {
					warnings = append(warnings, fmt.Sprintf("%s needs starter kit %s or later; this project came from %s. Compare internal/ with the starter kit before relying on the skill.", name, m[1], kitVersion))
				}
			}
		}
	}

	installedSet := map[string]bool{}
	if entries, err := os.ReadDir(filepath.Join(root, ".agents", "skills")); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "termfy") {
				installedSet[e.Name()] = true
			}
		}
	}
	for name := range lock.Skills {
		if strings.HasPrefix(name, "termfy") {
			installedSet[name] = true
		}
	}
	var stale []string
	for name := range installedSet {
		found := false
		for _, expected := range ExpectedSkills {
			if expected == name {
				found = true
				break
			}
		}
		if !found {
			stale = append(stale, name)
		}
	}
	sort.Strings(stale)
	for _, name := range stale {
		errs = append(errs, fmt.Sprintf("%s is no longer a Termfy skill; remove .agents/skills/%s, .claude/skills/%s and its skills-lock.json entry", name, name, name))
	}
	return errs, warnings
}

func main() {
	root, _ := os.Getwd()
	errs, warnings := CheckSkills(root)
	for _, w := range warnings {
		fmt.Fprintln(os.Stderr, "! "+w)
	}
	if len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintln(os.Stderr, "✗ "+e)
		}
		fmt.Fprintln(os.Stderr, "Reinstall with: make skills-install")
		os.Exit(1)
	}
	source := "unknown source"
	var lock lockFile
	if data, err := os.ReadFile("skills-lock.json"); err == nil {
		_ = json.Unmarshal(data, &lock)
		if first, ok := lock.Skills[ExpectedSkills[0]]; ok && first.Source != "" {
			source = first.Source
		}
	}
	fmt.Printf("✓ %d Termfy skills installed (%s)\n", len(ExpectedSkills), source)
}
