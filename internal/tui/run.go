// Entry point of the TUI on a real terminal.
//
// Start reads the TUI preferences from settings.toml (initial tab, icons,
// motion, mouse), builds the shell over the screens it receives and runs
// the Bubble Tea program until the person quits with q, Esc or Ctrl+C.
// Bubble Tea leaves the alternate screen, the mouse modes and the raw mode
// on every exit path, so the terminal is handed back as it was.
package tui

import (
	"os"
	"os/signal"
	"syscall"

	tea "charm.land/bubbletea/v2"

	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

// Preferences are the `tui.*` settings the shell reads.
type Preferences struct {
	InitialTab string
	Icons      string
	Motion     bool
	Mouse      bool
}

// ReadPreferences reads `tui.*` from settings.toml. A missing or unreadable
// file gives the defaults: first tab, automatic icons, motion and mouse on.
func ReadPreferences() Preferences {
	p := Preferences{Icons: "auto", Motion: true, Mouse: true}
	settings, err := config.ReadSettings()
	if err != nil {
		return p
	}
	if v, ok := config.GetPath(settings, "tui.initialTab"); ok {
		if s, ok := v.(string); ok {
			p.InitialTab = s
		}
	}
	if v, ok := config.GetPath(settings, "tui.icons"); ok {
		if s, ok := v.(string); ok {
			p.Icons = s
		}
	}
	if v, ok := config.GetPath(settings, "tui.motion"); ok {
		if b, ok := v.(bool); ok {
			p.Motion = b
		}
	}
	if v, ok := config.GetPath(settings, "tui.mouse"); ok {
		if b, ok := v.(bool); ok {
			p.Mouse = b
		}
	}
	return p
}

// StartOptions configure Start.
type StartOptions struct {
	Screens []Screen
	// InitialTab overrides tui.initialTab (the --tab option).
	InitialTab string
}

// ErrInterrupted is returned by Start when a SIGINT from outside the TUI
// (kill -INT) closed it. Ctrl+C inside the TUI is a normal exit.
var ErrInterrupted = tea.ErrInterrupted

// Start opens the TUI on the process terminal and returns when it closes.
func Start(opts StartOptions) error {
	prefs := ReadPreferences()
	home, _ := os.UserHomeDir()
	initial := opts.InitialTab
	if initial == "" {
		initial = prefs.InitialTab
	}
	model := NewModel(Options{
		Screens:    opts.Screens,
		InitialTab: initial,
		Icons:      ResolveIcons(prefs.Icons, IconEnvironment{Home: home}),
		Motion:     prefs.Motion,
		Mouse:      prefs.Mouse,
	})
	// main.go exits on SIGINT for the CLI. While the TUI runs, Bubble Tea owns
	// the signal so it can restore the terminal before the process ends.
	signal.Reset(os.Interrupt, syscall.SIGINT)
	program := tea.NewProgram(model)
	_, err := program.Run()
	return err
}
