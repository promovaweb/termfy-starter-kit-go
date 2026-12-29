// TUI icons.
//
// Three sets with the same role names, chosen by `tui.icons` in
// settings.toml:
//
//   - nerd: Nerd Font glyphs. Ghostty, Kitty and WezTerm ship them as a
//     fallback font; Omarchy configures a Nerd Font in its terminals.
//   - unicode: single-cell symbols found in common monospace fonts.
//   - ascii: plain characters for the Linux console and minimal fonts.
//
// `auto` (default) picks nerd on terminals known to draw Nerd Font glyphs,
// ascii on the Linux console and unicode elsewhere. Screens read icons from
// the context and never hard-code a glyph.
package tui

import (
	"os"
	"path/filepath"
	"strings"
)

// IconName is the role of an icon: what it means, not how it looks.
type IconName string

// Icon roles.
const (
	IconOverview IconName = "overview"
	IconAbout    IconName = "about"
	IconSettings IconName = "settings"
	IconKeyboard IconName = "keyboard"
	IconHelp     IconName = "help"
	IconQuit     IconName = "quit"
	IconTabs     IconName = "tabs"
	IconTerminal IconName = "terminal"
	IconState    IconName = "state"
	IconVault    IconName = "vault"
	IconAgent    IconName = "agent"
	IconList     IconName = "list"
	IconSelect   IconName = "select"
	IconRefresh  IconName = "refresh"
	IconCopy     IconName = "copy"
	IconLink     IconName = "link"
	IconUser     IconName = "user"
	IconDocs     IconName = "docs"
	IconCode     IconName = "code"
	IconOK       IconName = "ok"
	IconWarn     IconName = "warn"
	IconError    IconName = "error"
	IconClose    IconName = "close"
)

// IconSet maps every role to a glyph; an empty glyph means no icon.
type IconSet struct {
	Name   string
	glyphs map[IconName]string
}

// Get returns the glyph of a role.
func (s IconSet) Get(name IconName) string { return s.glyphs[name] }

// IconModes are the values accepted by `tui.icons`; the first is the default.
var IconModes = []string{"auto", "nerd", "unicode", "ascii"}

// IconSets holds the three glyph sets by name.
var IconSets = map[string]IconSet{
	"nerd": {Name: "nerd", glyphs: map[IconName]string{
		IconOverview: "\uf015", IconAbout: "\uf05a", IconSettings: "\uf013", IconKeyboard: "\uf11c",
		IconHelp: "\uf059", IconQuit: "\uf011", IconTabs: "\uf0ec", IconTerminal: "\uf120",
		IconState: "\uf1c0", IconVault: "\uf023", IconAgent: "\uf1e6", IconList: "\uf03a",
		IconSelect: "\uf054", IconRefresh: "\uf021", IconCopy: "\uf0c5", IconLink: "\uf0ac",
		IconUser: "\uf007", IconDocs: "\uf02d", IconCode: "\uf121", IconOK: "\uf00c",
		IconWarn: "\uf071", IconError: "\uf00d", IconClose: "\uf00d",
	}},
	"unicode": {Name: "unicode", glyphs: map[IconName]string{
		IconOverview: "⌂", IconAbout: "ℹ", IconSettings: "⚙", IconKeyboard: "⌨",
		IconHelp: "?", IconQuit: "✕", IconTabs: "⇄", IconTerminal: "❯",
		IconState: "◉", IconVault: "◈", IconAgent: "⇌", IconList: "≡",
		IconSelect: "▸", IconRefresh: "↻", IconCopy: "❐", IconLink: "↗",
		IconUser: "●", IconDocs: "≡", IconCode: "λ", IconOK: "✓",
		IconWarn: "!", IconError: "✗", IconClose: "✕",
	}},
	"ascii": {Name: "ascii", glyphs: map[IconName]string{
		IconHelp: "?", IconQuit: "x", IconTerminal: ">", IconSelect: ">",
		IconOK: "+", IconWarn: "!", IconError: "x", IconClose: "x",
	}},
}

// IconEnvironment is what DetectIconSet reads; injectable for tests.
type IconEnvironment struct {
	Getenv func(string) string
	Home   string
	Exists func(string) bool
}

// DetectIconSet chooses the set for `auto`: nerd on Ghostty, Kitty, WezTerm
// and Omarchy, ascii on the Linux console and `dumb`, unicode elsewhere.
func DetectIconSet(env IconEnvironment) string {
	get := env.Getenv
	if get == nil {
		get = os.Getenv
	}
	exists := env.Exists
	if exists == nil {
		exists = func(p string) bool { _, err := os.Stat(p); return err == nil }
	}
	term := get("TERM")
	program := strings.ToLower(get("TERM_PROGRAM"))
	if term == "linux" || term == "dumb" {
		return "ascii"
	}
	if program == "ghostty" || program == "wezterm" || term == "xterm-ghostty" || term == "xterm-kitty" ||
		term == "wezterm" || get("GHOSTTY_RESOURCES_DIR") != "" || get("KITTY_WINDOW_ID") != "" ||
		get("WEZTERM_PANE") != "" || get("OMARCHY_PATH") != "" ||
		(env.Home != "" && exists(filepath.Join(env.Home, ".local", "share", "omarchy"))) {
		return "nerd"
	}
	return "unicode"
}

// ResolveIcons returns the set for a mode; `auto` and unknown values detect.
func ResolveIcons(mode string, env IconEnvironment) IconSet {
	if set, ok := IconSets[mode]; ok {
		return set
	}
	return IconSets[DetectIconSet(env)]
}

// WithIcon prefixes text with the icon and a space; an empty icon adds nothing.
func WithIcon(icons IconSet, name IconName, text string) string {
	if g := icons.Get(name); g != "" {
		return g + " " + text
	}
	return text
}
