// Binary manifest loaded from termfy.toml.
//
// Single source of identity for the executable: command name, title, version,
// description, author and links. Help text, the About command, the MCP server
// and the OpenCLI description all read from here. In compiled binaries,
// embed.go injects the embedded termfy.toml bytes at init time; during tests
// and maintenance tools, LoadManifest falls back to reading termfy.toml from
// the repository root.
package app

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
)

// Link is an external link declared in termfy.toml under [[links]].
type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Manifest holds the static identity of the executable.
type Manifest struct {
	Stack       string
	Bin         string
	Title       string
	Version     string
	Description string
	Author      string
	Site        string
	Repository  string
	License     string
	StarterKit  string
	Links       []Link
	EnvPrefix   string
}

// Credit describes an open-source library or tool shown by `about`.
type Credit struct {
	Name string `json:"name"`
	Role string `json:"role"`
	URL  string `json:"url"`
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

// ParseLinks keeps only entries with a label and a valid https:// URL.
func ParseLinks(raw []rawLink) []Link {
	out := []Link{}
	for _, l := range raw {
		label, url := strings.TrimSpace(l.Label), strings.TrimSpace(l.URL)
		if label == "" || !strings.HasPrefix(url, "https://") {
			continue
		}
		out = append(out, Link{Label: label, URL: url})
	}
	return out
}

var (
	manifestMu     sync.RWMutex
	embeddedTOML   []byte
	cachedManifest *Manifest
	nonAlnumRe     = regexp.MustCompile(`[^a-zA-Z0-9]`)
)

// SetEmbeddedManifest registers the embedded termfy.toml content so the
// compiled binary does not depend on the repository filesystem.
func SetEmbeddedManifest(data []byte) {
	manifestMu.Lock()
	defer manifestMu.Unlock()
	embeddedTOML = append([]byte(nil), data...)
	cachedManifest = nil
}

// GetManifest returns the parsed binary manifest.
func GetManifest() Manifest {
	manifestMu.RLock()
	if cachedManifest != nil {
		m := *cachedManifest
		manifestMu.RUnlock()
		return m
	}
	data := embeddedTOML
	manifestMu.RUnlock()

	if len(data) == 0 {
		if diskData, err := readRepoManifest(); err == nil {
			data = diskData
		}
	}

	m := parseManifest(data)

	manifestMu.Lock()
	cachedManifest = &m
	manifestMu.Unlock()
	return m
}

func readRepoManifest() ([]byte, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return nil, os.ErrNotExist
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	return os.ReadFile(filepath.Join(root, "termfy.toml"))
}

func parseManifest(data []byte) Manifest {
	var raw rawManifest
	if len(data) > 0 {
		_, _ = toml.Decode(string(data), &raw)
	}
	bin := strings.TrimSpace(raw.Bin)
	if bin == "" {
		bin = "termfy"
	}
	title := strings.TrimSpace(raw.Title)
	if title == "" {
		title = bin
	}
	license := strings.TrimSpace(raw.License)
	if license == "" {
		license = "UNLICENSED"
	}
	stack := strings.TrimSpace(raw.Stack)
	if stack == "" {
		stack = "go"
	}
	return Manifest{
		Stack:       stack,
		Bin:         bin,
		Title:       title,
		Version:     strings.TrimSpace(raw.Version),
		Description: strings.TrimSpace(raw.Description),
		Author:      strings.TrimSpace(raw.Author),
		Site:        strings.TrimSpace(raw.Site),
		Repository:  strings.TrimSpace(raw.Repository),
		License:     license,
		StarterKit:  strings.TrimSpace(raw.StarterKit),
		Links:       ParseLinks(raw.Links),
		EnvPrefix:   strings.ToUpper(nonAlnumRe.ReplaceAllString(bin, "_")),
	}
}

var defaultCredits = []Credit{
	{Name: "Go", Role: "compiler, runtime and standard library", URL: "https://go.dev"},
	{Name: "Cobra", Role: "command-line interface tree", URL: "https://cobra.dev"},
	{Name: "Bubble Tea", Role: "terminal user interface framework", URL: "https://charm.land"},
	{Name: "MCP Go SDK", Role: "Model Context Protocol server over stdio", URL: "https://modelcontextprotocol.io"},
	{Name: "OpenCLI", Role: "standard description of the command-line interface", URL: "https://opencli.org"},
	{Name: "BurntSushi TOML", Role: "TOML configuration parser and encoder", URL: "https://github.com/BurntSushi/toml"},
}

// Credits returns the list of credits shown by `about` and the TUI About tab.
func Credits() []Credit {
	out := make([]Credit, len(defaultCredits))
	copy(out, defaultCredits)
	return out
}
