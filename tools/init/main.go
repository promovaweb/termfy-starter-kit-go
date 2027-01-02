// Customizes the template for a new binary.
//
// Usage:
//
//	go run ./tools/init --name mycli [--title "My CLI"] [--description "..."]
//	                     [--author "Org"] [--repository URL] [--site URL]
//	                     [--module example.com/mycli] [--no-links]
//
// Rewrites termfy.toml (identity, version, starter_kit and links), the module
// path in go.mod and in every Go import, and the literal mentions of the
// previous bin and title in README.md, AGENTS.md, CLAUDE.md, .env.example,
// web/package.json and .github/workflows/*.yml. It does not touch docs/,
// which reads the identity from the manifest at runtime, nor
// internal/web/dist/: the embedded panel takes its title, links and
// version from /api/v1/about, so a renamed project serves its own name
// with no web rebuild.
//
// When the previous identity is the template itself (termfy), the new
// project starts at version 0.1.0 with a fresh CHANGELOG.md, the template
// repository URL is not inherited unless --repository is given, the
// template-only blocks of README.md are removed and brand/sponsors/ is deleted.
//
// Prints what changed and exits with 0; invalid arguments exit with 2.
package main

import (
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// Options are the command line options of the init tool.
type Options struct {
	Name        string
	Title       string
	Description string
	Author      string
	Repository  string
	Site        string
	Module      string
	NoLinks     bool
}

type rawLink struct {
	Label string `toml:"label"`
	URL   string `toml:"url"`
}

type rawManifest struct {
	Stack       string    `toml:"stack"`
	Bin         string    `toml:"bin"`
	Title       string    `toml:"title"`
	Version     string    `toml:"version"`
	Description string    `toml:"description"`
	Author      string    `toml:"author"`
	Site        string    `toml:"site"`
	Repository  string    `toml:"repository"`
	License     string    `toml:"license"`
	StarterKit  string    `toml:"starter_kit"`
	Links       []rawLink `toml:"links"`
}

var nameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,39}$`)

func parseOptions(argv []string) (Options, error) {
	var opts Options
	valueOptions := map[string]*string{
		"--name": &opts.Name, "--title": &opts.Title, "--description": &opts.Description,
		"--author": &opts.Author, "--repository": &opts.Repository, "--site": &opts.Site,
		"--module": &opts.Module,
	}
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--no-links" {
			opts.NoLinks = true
			continue
		}
		target, ok := valueOptions[arg]
		if !ok {
			return opts, fmt.Errorf("unknown option %s", arg)
		}
		if i+1 >= len(argv) || strings.HasPrefix(argv[i+1], "--") {
			return opts, fmt.Errorf("option %s needs a value", arg)
		}
		*target = argv[i+1]
		i++
	}
	if !nameRe.MatchString(opts.Name) {
		return opts, fmt.Errorf("provide --name with lower-case letters, digits and hyphens (2 to 40 characters), starting with a letter")
	}
	return opts, nil
}

func tomlString(value string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range value {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func writeManifest(path string, m rawManifest) error {
	var b strings.Builder
	b.WriteString("# Language of this project. The Termfy skills read it to pick the right\n# guide: references/<stack>/guide.md.\n")
	fmt.Fprintf(&b, "stack = %s\n", tomlString(m.Stack))
	fmt.Fprintf(&b, "bin = %s\n", tomlString(m.Bin))
	fmt.Fprintf(&b, "title = %s\n", tomlString(m.Title))
	fmt.Fprintf(&b, "version = %s\n", tomlString(m.Version))
	fmt.Fprintf(&b, "description = %s\n", tomlString(m.Description))
	fmt.Fprintf(&b, "author = %s\n", tomlString(m.Author))
	fmt.Fprintf(&b, "site = %s\n", tomlString(m.Site))
	fmt.Fprintf(&b, "repository = %s\n", tomlString(m.Repository))
	fmt.Fprintf(&b, "license = %s\n", tomlString(m.License))
	if m.StarterKit != "" {
		fmt.Fprintf(&b, "starter_kit = %s\n", tomlString(m.StarterKit))
	}
	for _, link := range m.Links {
		b.WriteString("\n[[links]]\n")
		fmt.Fprintf(&b, "label = %s\n", tomlString(link.Label))
		fmt.Fprintf(&b, "url = %s\n", tomlString(link.URL))
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

var frameworkReferences = []*regexp.Regexp{
	regexp.MustCompile(`promovaweb/termfy(?:-starter-kit(?:-(?:bun|go))?)?`),
	regexp.MustCompile(`promovaweb\.com/(?:docs/)?termfy/`),
	regexp.MustCompile(`termfy-(?:init|brand|clispec|spec|api-import|api|command-set|cli|tui|mcp-client|mcp|config|database|test|review|docs|release|starter-kit|\*)`),
	// The skill, never the package of web/package.json, which is renamed.
	regexp.MustCompile("(?:`|skills/)termfy-web\\b"),
	regexp.MustCompile(`termfytemplate`),
	regexp.MustCompile(`termfy\.toml`),
	regexp.MustCompile("`termfy`[:,] (?:a )?porta de entrada"),
	regexp.MustCompile(`\[Termfy\]\(`),
	regexp.MustCompile(`(?:framework|starter kit do|Termfy Starter) Termfy|Termfy Starter Kit`),
}

// renameIdentity replaces the binary identity in text, keeping framework
// references with the Termfy name when keepFramework is set.
func renameIdentity(text, previous, previousTitle, nextName, nextTitle string, keepFramework bool) string {
	var kept []string
	masked := text
	if keepFramework {
		for _, pattern := range frameworkReferences {
			masked = pattern.ReplaceAllStringFunc(masked, func(match string) string {
				kept = append(kept, match)
				return fmt.Sprintf("\x00%d\x00", len(kept)-1)
			})
		}
	}
	previousPrefix := strings.ToUpper(regexp.MustCompile(`[^a-z0-9]`).ReplaceAllString(previous, "_"))
	nextPrefix := strings.ToUpper(regexp.MustCompile(`[^a-z0-9]`).ReplaceAllString(nextName, "_"))
	renamed := strings.ReplaceAll(masked, previousPrefix+"_", nextPrefix+"_")
	renamed = strings.ReplaceAll(renamed, previousTitle, nextTitle)
	renamed = strings.ReplaceAll(renamed, previous, nextName)
	return regexp.MustCompile("\x00(\\d+)\x00").ReplaceAllStringFunc(renamed, func(match string) string {
		var index int
		_, _ = fmt.Sscanf(match, "\x00%d\x00", &index)
		if index >= 0 && index < len(kept) {
			return kept[index]
		}
		return match
	})
}

// RunInit rewrites the project at root and returns the list of changed files.
func RunInit(root string, opts Options) ([]string, error) {
	manifestPath := filepath.Join(root, "termfy.toml")
	var manifest rawManifest
	if _, err := toml.DecodeFile(manifestPath, &manifest); err != nil {
		return nil, fmt.Errorf("termfy.toml missing or invalid: %w", err)
	}
	previous := manifest.Bin
	if previous == "" {
		previous = "termfy"
	}
	previousTitle := manifest.Title
	if previousTitle == "" {
		previousTitle = previous
	}
	fromTemplate := previous == "termfy" && opts.Name != "termfy"
	title := opts.Title
	if title == "" {
		if fromTemplate {
			title = opts.Name
		} else {
			title = previousTitle
		}
	}
	kitVersion := manifest.Version
	if fromTemplate {
		// The recorded starter kit is the template version being left behind.
		kitVersion = manifest.Version
	} else if manifest.StarterKit != "" {
		kitVersion = manifest.StarterKit
	}

	// Resolve the new module path before touching any file.
	goModPath := filepath.Join(root, "go.mod")
	goModData, err := os.ReadFile(goModPath)
	if err != nil {
		return nil, fmt.Errorf("go.mod missing: %w", err)
	}
	oldModule := ""
	for _, line := range strings.Split(string(goModData), "\n") {
		if strings.HasPrefix(line, "module ") {
			oldModule = strings.TrimSpace(strings.TrimPrefix(line, "module "))
			break
		}
	}
	if oldModule == "" {
		return nil, fmt.Errorf("go.mod has no module line")
	}
	newModule := opts.Module
	if newModule == "" && opts.Repository != "" {
		newModule = strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(opts.Repository, "https://"), "http://"), "/"), ".git")
	}
	if newModule == "" {
		if idx := strings.LastIndex(oldModule, "/"); idx >= 0 {
			newModule = oldModule[:idx+1] + opts.Name
		} else {
			newModule = opts.Name
		}
	}

	var changed []string

	version := manifest.Version
	if fromTemplate {
		version = "0.1.0"
	}
	repository := manifest.Repository
	if opts.Repository != "" {
		repository = opts.Repository
	} else if fromTemplate {
		repository = ""
	}
	description := manifest.Description
	if opts.Description != "" {
		description = opts.Description
	}
	author := manifest.Author
	if opts.Author != "" {
		author = opts.Author
	}
	site := manifest.Site
	if opts.Site != "" {
		site = opts.Site
	}
	var links []rawLink
	if !opts.NoLinks {
		for _, link := range manifest.Links {
			if strings.TrimSpace(link.Label) != "" && strings.HasPrefix(strings.TrimSpace(link.URL), "https://") {
				links = append(links, link)
			}
		}
	}
	if links == nil {
		links = []rawLink{}
	}
	next := rawManifest{
		Stack: "go", Bin: opts.Name, Title: title, Version: version,
		Description: description, Author: author, Site: site, Repository: repository,
		License: manifest.License, StarterKit: kitVersion, Links: links,
	}
	if next.License == "" {
		next.License = "MIT"
	}
	if err := writeManifest(manifestPath, next); err != nil {
		return changed, err
	}
	changed = append(changed, "termfy.toml")

	if newModule != oldModule {
		newGoMod := strings.Replace(string(goModData), "module "+oldModule, "module "+newModule, 1)
		if err := os.WriteFile(goModPath, []byte(newGoMod), 0o644); err != nil {
			return changed, err
		}
		changed = append(changed, "go.mod")
		// Rewrite every Go import of the old module path.
		err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if entry.IsDir() {
				if entry.Name() == ".git" || entry.Name() == "dist" || entry.Name() == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if !strings.Contains(string(data), oldModule) {
				return nil
			}
			updated := []byte(strings.ReplaceAll(string(data), oldModule, newModule))
			if formatted, fmtErr := format.Source(updated); fmtErr == nil {
				updated = formatted
			}
			if err := os.WriteFile(path, updated, 0o644); err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			changed = append(changed, rel)
			return nil
		})
		if err != nil {
			return changed, err
		}
	}

	targets := []string{".env.example", ".goreleaser.yaml", "Makefile", "README.md", "CONTRIBUTING.md", "AGENTS.md", "CLISPEC.md", filepath.Join("web", "package.json"), filepath.Join("skills", "termfy-app", "SKILL.md")}
	if !fromTemplate {
		targets = append(targets, "CHANGELOG.md")
	}
	// CLAUDE.md is usually a symlink to AGENTS.md; rewriting AGENTS.md is enough.
	claudePath := filepath.Join(root, "CLAUDE.md")
	if info, err := os.Lstat(claudePath); err == nil && info.Mode()&os.ModeSymlink == 0 {
		targets = append(targets, "CLAUDE.md")
	}
	workflowsDir := filepath.Join(root, ".github", "workflows")
	if entries, err := os.ReadDir(workflowsDir); err == nil {
		for _, entry := range entries {
			targets = append(targets, filepath.Join(".github", "workflows", entry.Name()))
		}
	}
	templateOnlyRe := regexp.MustCompile(`(?s)\n*<!--\s*template-only:start\s*-->.*?<!--\s*template-only:end\s*-->\n*`)
	firstHeadingRe := regexp.MustCompile(`(?m)^# .*$`)
	for _, file := range targets {
		path := filepath.Join(root, file)
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		text := renameIdentity(string(data), previous, previousTitle, opts.Name, title, fromTemplate)
		if fromTemplate && file == "README.md" {
			text = firstHeadingRe.ReplaceAllLiteralString(text, "# "+title+"\n\n"+description)
			text = strings.TrimSpace(templateOnlyRe.ReplaceAllString(text, "\n\n")) + "\n"
		}
		if fromTemplate && file == "CONTRIBUTING.md" {
			text = firstHeadingRe.ReplaceAllString(text, "# Contribuir com "+title)
		}
		if fromTemplate && file == "AGENTS.md" {
			text = strings.Replace(text,
				"Este repositório é o starter kit do Termfy:",
				fmt.Sprintf("Este repositório é o binário `%s`, criado com o starter kit do\nTermfy:", opts.Name), 1)
		}
		if text != string(data) {
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				return changed, err
			}
			changed = append(changed, file)
		}
	}

	// The binary's own skill follows the binary: skills/termfy-app
	// becomes skills/<bin>-app (the SKILL.md text was renamed above).
	appSkillDir := filepath.Join(root, "skills", "termfy-app")
	if _, err := os.Stat(appSkillDir); err == nil && opts.Name != previous {
		next := filepath.Join(root, "skills", opts.Name+"-app")
		if err := os.Rename(appSkillDir, next); err != nil {
			return changed, err
		}
		changed = append(changed, filepath.Join("skills", opts.Name+"-app")+"/")
	}

	if fromTemplate {
		sponsors := filepath.Join(root, "brand", "sponsors")
		if _, err := os.Stat(sponsors); err == nil {
			if err := os.RemoveAll(sponsors); err != nil {
				return changed, err
			}
			changed = append(changed, "brand/sponsors/ (removed)")
		}
		for _, tplFile := range []string{"COMECE-COM-AGENTE.md", "agent_guide_test.go"} {
			p := filepath.Join(root, tplFile)
			if _, err := os.Stat(p); err == nil {
				if err := os.Remove(p); err != nil {
					return changed, err
				}
				changed = append(changed, tplFile+" (removed)")
			}
		}
		today := time.Now().Format("2006-01-02")
		changelog := fmt.Sprintf("# Changelog\n\nFormato baseado em Keep a Changelog. Versões seguem SemVer.\n\n## [0.1.0] - %s\n\n### Adicionado\n\n- Projeto criado a partir do Termfy Starter Kit.\n", today)
		if err := os.WriteFile(filepath.Join(root, "CHANGELOG.md"), []byte(changelog), 0o644); err != nil {
			return changed, err
		}
		changed = append(changed, "CHANGELOG.md")
	}

	sort.Strings(changed)
	return changed, nil
}

func main() {
	opts, err := parseOptions(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error()+".")
		os.Exit(2)
	}
	root, _ := os.Getwd()
	changed, err := RunInit(root, opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "✗ "+err.Error())
		os.Exit(1)
	}
	for _, file := range changed {
		fmt.Println("✓ " + file)
	}
	fmt.Println("\nDone. Check with: go run . --version && go run . --help")
	fmt.Println("Then run: make opencli && make validate")
}
