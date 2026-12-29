// Text output formatting and JSON marshaling helpers.
//
// Centralizes ANSI colors, two-column tables and section titles. Colors honor,
// in order: --no-color, NO_COLOR, absence of a TTY and output.colors in
// settings.toml. JSON output uses SetEscapeHTML(false) so characters like < > &
// match standard JSON output without HTML escaping.
package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"golang.org/x/term"
)

var (
	colorMu      sync.RWMutex
	forcedColors *bool
	ansiRe       = regexp.MustCompile(`\x1b\[[0-9;]*m`)
)

// ForceColors overrides color detection (--no-color sets false; nil restores auto).
func ForceColors(enabled *bool) {
	colorMu.Lock()
	defer colorMu.Unlock()
	if enabled == nil {
		forcedColors = nil
		return
	}
	v := *enabled
	forcedColors = &v
}

// UseColors reports whether text output should emit ANSI escape codes.
func UseColors() bool {
	colorMu.RLock()
	fc := forcedColors
	colorMu.RUnlock()
	if fc != nil {
		return *fc
	}
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if !term.IsTerminal(int(os.Stdout.Fd())) {
		return false
	}
	settings, err := config.ReadSettings()
	if err != nil {
		return true
	}
	if val, ok := config.GetPath(settings, "output.colors"); ok {
		if b, ok := val.(bool); ok {
			return b
		}
	}
	return true
}

func paint(code, text string) string {
	if !UseColors() {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

// Color provides semantic ANSI styling functions for text output.
var Color = struct {
	Title  func(string) string
	Strong func(string) string
	Dim    func(string) string
	OK     func(string) string
	Warn   func(string) string
	Error  func(string) string
	Code   func(string) string
}{
	Title:  func(t string) string { return paint("1;36", t) },
	Strong: func(t string) string { return paint("1", t) },
	Dim:    func(t string) string { return paint("2", t) },
	OK:     func(t string) string { return paint("32", t) },
	Warn:   func(t string) string { return paint("33", t) },
	Error:  func(t string) string { return paint("31", t) },
	Code:   func(t string) string { return paint("35", t) },
}

// StripANSI removes ANSI escape sequences from a string.
func StripANSI(text string) string {
	return ansiRe.ReplaceAllString(text, "")
}

// Table formats two-column key/value rows aligned to the widest key.
func Table(rows [][2]string, indent ...int) string {
	if len(rows) == 0 {
		return ""
	}
	spaces := 2
	if len(indent) > 0 {
		spaces = indent[0]
	}
	width := 0
	for _, r := range rows {
		if l := utf8.RuneCountInString(r[0]); l > width {
			width = l
		}
	}
	pad := strings.Repeat(" ", spaces)
	lines := make([]string, len(rows))
	for i, r := range rows {
		extra := width - utf8.RuneCountInString(r[0])
		key := r[0] + strings.Repeat(" ", extra)
		lines[i] = pad + Color.Strong(key) + "  " + r[1]
	}
	return strings.Join(lines, "\n")
}

// Section renders a section heading.
func Section(title string) string {
	return Color.Title(title)
}

// Blocks joins non-empty text blocks with a blank line between them.
func Blocks(parts ...string) string {
	filtered := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			filtered = append(filtered, p)
		}
	}
	return strings.Join(filtered, "\n\n")
}

// MarshalJSONIndent serializes v as 2-space indented JSON without HTML escaping.
func MarshalJSONIndent(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

// MarshalJSONCompact serializes v as compact JSON without HTML escaping.
func MarshalJSONCompact(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "null"
	}
	return strings.TrimSuffix(buf.String(), "\n")
}
