//go:build termfytemplate

// Example screen with a selectable list and a status line.
//
// Copy this file to internal/tui/screens/<id>.go, adjust its imports and
// register the factory in screens.All (internal/tui/screens/registry.go).
// Keep selection inside the factory so separate instances do not share state.
//
// Actions provide the keyboard and command-palette routes. The shell owns
// dialogs, status messages and file watching; the screen only declares its
// data sources.
//
// The termfytemplate build tag keeps this stub out of the binary. The test in
// template/ compiles it with that tag.
package screen

import (
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui"
)

// Example is the example tab.
type Example struct {
	tui.BaseScreen
	entries  []string
	selected int
}

// NewExample returns the example tab, optionally with supplied entries.
func NewExample(entries ...string) *Example {
	if len(entries) == 0 {
		entries = []string{"First item", "Second item", "Third item"}
	}
	return &Example{entries: entries}
}

// ID returns "example".
func (s *Example) ID() string { return "example" }

// Title returns the tab title.
func (s *Example) Title() string { return "Example" }

// Icon returns the tab icon.
func (s *Example) Icon() tui.IconName { return tui.IconList }

// Description returns the line shown in help and palette.
func (s *Example) Description() string { return "Select and open an item" }

// Actions returns the keyboard actions of the screen.
func (s *Example) Actions() []tui.Action {
	return []tui.Action{
		{Keys: []string{"up", "k"}, Description: "up", Hidden: true, Run: func(_ *tui.Context) { s.move(-1) }},
		{Keys: []string{"down", "j"}, Description: "down", Hidden: true, Run: func(_ *tui.Context) { s.move(1) }},
		{Keys: []string{"enter"}, Label: "Enter", Description: "select", Run: func(ctx *tui.Context) { s.activate(ctx) }},
		{Keys: []string{"r"}, Description: "reset", Run: func(_ *tui.Context) { s.selected = 0 }},
	}
}

func (s *Example) move(delta int) {
	s.selected += delta
	if s.selected < 0 {
		s.selected = 0
	}
	if s.selected >= len(s.entries) {
		s.selected = len(s.entries) - 1
	}
}

func (s *Example) activate(ctx *tui.Context) {
	if s.selected >= 0 && s.selected < len(s.entries) {
		ctx.Status("Selected item " + s.entries[s.selected])
	}
}

// Mount reports the item count in the status line.
func (s *Example) Mount(ctx *tui.Context) {
	ctx.Status("Example items")
}

// Render draws a single panel with the selectable entries.
func (s *Example) Render(ctx *tui.Context, c *tui.Canvas, area tui.Rect) {
	if len(s.entries) == 0 {
		tui.StateView(ctx, c, area, tui.StateViewOptions{Kind: tui.StateEmpty, Title: "No items"})
		return
	}
	inner := tui.Panel(ctx, c, area, tui.PanelOptions{Title: "Items", Active: true})
	lines := make([]tui.Line, len(s.entries))
	for i, entry := range s.entries {
		marker := "  "
		if i == s.selected {
			marker = "› "
		}
		lines[i] = tui.Line{{Text: marker + entry, Style: tui.Fg(ctx.Theme().Text)}}
	}
	var panel tui.ScrollPanel
	panel.Body(ctx, c, inner, area, lines)
}
