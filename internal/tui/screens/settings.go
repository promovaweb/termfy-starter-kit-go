// Settings tab: schema-driven preferences with a table and a detail card.
//
// Wide and medium put the details on the right; compact stacks them below.
// Enter or e edits, x or Delete restores the default, r reloads, ↑ k and
// ↓ j change the selection. Enum values use Choose, booleans toggle and the
// other types use a Prompt validated by config.ConvertValue, the same
// conversion `config set` uses. Reading and writing settings.toml run in
// commands. Watches settings.toml for changes made outside the TUI.
package screens

import (
	"fmt"
	"strings"

	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui"
)

type settingsLoaded struct {
	settings config.Settings
	err      error
}

type settingsSaved struct {
	key string
	err error
}

// Settings is the Settings tab.
type Settings struct {
	tui.BaseScreen
	loaded   bool
	err      error
	settings config.Settings
	table    tui.Table
	current  string
	details  tui.ScrollPanel
}

// NewSettings returns the Settings tab.
func NewSettings() *Settings {
	s := &Settings{}
	s.table.Columns = []tui.Column{{Key: "key", Title: "Key"}, {Key: "value", Title: "Value"}, {Key: "default", Title: "Default"}}
	s.table.Empty = "No settings"
	return s
}

// ID returns "settings".
func (s *Settings) ID() string { return "settings" }

// Title returns the tab title.
func (s *Settings) Title() string { return "Settings" }

// Icon returns the tab icon.
func (s *Settings) Icon() tui.IconName { return tui.IconSettings }

// Description returns the line shown in help and palette.
func (s *Settings) Description() string { return "Inspect and edit preferences" }

// Watch returns settings.toml.
func (s *Settings) Watch() []string { return []string{config.SettingsPath()} }

// Actions returns edit, reset, reload and the hidden selection keys.
func (s *Settings) Actions() []tui.Action {
	return []tui.Action{
		{Keys: []string{"enter", "e"}, Label: "Enter/e", Description: "edit", Icon: tui.IconSettings, Run: s.edit},
		{Keys: []string{"x", "delete"}, Description: "reset to default", Icon: tui.IconSettings, Run: s.reset},
		{Keys: []string{"r"}, Description: "reload", Icon: tui.IconRefresh, Run: func(ctx *tui.Context) { ctx.Refresh() }},
		{Keys: []string{"up", "k"}, Description: "previous setting", Icon: tui.IconSelect, Hidden: true, Run: func(ctx *tui.Context) { s.move(ctx, -1) }},
		{Keys: []string{"down", "j"}, Description: "next setting", Icon: tui.IconSelect, Hidden: true, Run: func(ctx *tui.Context) { s.move(ctx, 1) }},
	}
}

func (s *Settings) move(ctx *tui.Context, delta int) {
	s.table.Move(delta)
	s.syncCurrent(ctx)
}

func (s *Settings) syncCurrent(ctx *tui.Context) {
	if row := s.table.Current(); row != nil {
		s.current = row["key"]
		s.details.Offset = 0
	}
	ctx.Status(plural(len(s.table.Rows()), "setting") + " · " + s.current)
}

// Mount reads settings.toml in a command.
func (s *Settings) Mount(ctx *tui.Context) {
	s.loaded, s.err = false, nil
	ctx.Async(func() any {
		settings, err := config.ReadSettings()
		return settingsLoaded{settings: settings, err: err}
	})
}

func display(v any) string {
	if v == nil {
		return "—"
	}
	return fmt.Sprint(v)
}

// Update receives the loaded settings and the result of a save.
func (s *Settings) Update(ctx *tui.Context, msg any) {
	switch msg := msg.(type) {
	case settingsLoaded:
		s.loaded, s.err, s.settings = true, msg.err, msg.settings
		if msg.err != nil {
			ctx.Status("Settings unavailable")
			ctx.Notify(errText(msg.err, "Read failed"), tui.ToneError)
			return
		}
		rows := []map[string]string{}
		for _, e := range config.Flatten(msg.settings) {
			def := "—"
			if d, ok := config.DefinitionOf(e.Key); ok {
				def = display(d.Default)
			}
			rows = append(rows, map[string]string{"key": e.Key, "value": display(e.Value), "default": def})
		}
		s.table.SetRows(rows)
		for i, r := range s.table.Rows() {
			if r["key"] == s.current {
				s.table.Select(i)
			}
		}
		s.syncCurrent(ctx)
	case settingsSaved:
		if msg.err != nil {
			ctx.Notify(errText(msg.err, "Could not save settings"), tui.ToneError)
			return
		}
		ctx.Refresh()
		if strings.HasPrefix(msg.key, "tui.") {
			ctx.Notify("Applies the next time the TUI opens", tui.ToneOK)
		} else {
			ctx.Notify("Settings saved", tui.ToneOK)
		}
	}
}

// write applies a change to settings.toml in a command.
func (s *Settings) write(ctx *tui.Context, key string, change func(config.Settings)) {
	ctx.Async(func() any {
		settings, err := config.ReadSettings()
		if err == nil {
			change(settings)
			_, err = config.WriteSettings(settings)
		}
		return settingsSaved{key: key, err: err}
	})
}

func (s *Settings) edit(ctx *tui.Context) {
	key := s.current
	if !s.loaded || s.err != nil || key == "" {
		return
	}
	def, _ := config.DefinitionOf(key)
	previous, _ := config.GetPath(s.settings, key)
	switch {
	case def.Type == config.SettingBoolean:
		b, _ := previous.(bool)
		s.write(ctx, key, func(st config.Settings) { config.SetPath(st, key, !b) })
	case def.Type == config.SettingEnum && len(def.Values) > 0:
		initial := 0
		for i, v := range def.Values {
			if v == fmt.Sprint(previous) {
				initial = i
			}
		}
		ctx.Choose(tui.ChooseOptions{Title: key, Items: def.Values, Initial: initial}, func(i int, ok bool) {
			if ok {
				value := def.Values[i]
				s.write(ctx, key, func(st config.Settings) { config.SetPath(st, key, value) })
			}
		})
	default:
		initial := ""
		if previous != nil {
			initial = fmt.Sprint(previous)
		}
		ctx.Prompt(tui.PromptOptions{
			Title: "Edit " + key, Label: "Value", Initial: initial,
			Validate: func(input string) string {
				if _, err := config.ConvertValue(key, input); err != nil {
					return errText(err, "Invalid value")
				}
				return ""
			},
		}, func(text string, ok bool) {
			if !ok {
				return
			}
			value, err := config.ConvertValue(key, text)
			if err != nil {
				ctx.Notify(errText(err, "Invalid value"), tui.ToneError)
				return
			}
			s.write(ctx, key, func(st config.Settings) { config.SetPath(st, key, value) })
		})
	}
}

func (s *Settings) reset(ctx *tui.Context) {
	key := s.current
	if !s.loaded || s.err != nil || key == "" {
		return
	}
	ctx.Confirm(tui.ConfirmOptions{Title: "Reset setting", Message: "Restore " + key + " to its default?"}, func(ok bool) {
		if ok {
			s.write(ctx, key, func(st config.Settings) { config.RemovePath(st, key) })
		}
	})
}

// Render draws the table and the details.
func (s *Settings) Render(ctx *tui.Context, c *tui.Canvas, area tui.Rect) {
	if !s.loaded {
		tui.StateView(ctx, c, area, tui.StateViewOptions{Kind: tui.StateLoading, Title: "Loading settings"})
		return
	}
	if s.err != nil {
		tui.StateView(ctx, c, area, tui.StateViewOptions{
			Kind: tui.StateError, Title: "Unable to load settings",
			Message: errText(s.err, "Read failed") + " Fix settings.toml or press r to try again.",
			Action:  &tui.ButtonSpec{Key: "r", Label: "reload", ID: "settings.reload", OnPress: func() { ctx.Refresh() }},
		})
		return
	}
	sp := ctx.Space()
	layout := ctx.Layout()
	rows := len(s.table.Rows())
	h := area.H
	if layout == tui.LayoutCompact {
		h = min(h, 17)
	} else {
		h = min(h, rows+6)
	}
	keyW := 3
	for _, r := range s.table.Rows() {
		keyW = max(keyW, tui.TextWidth(r["key"]))
	}
	s.table.Columns[0].Width = keyW
	var tableR, detailR tui.Rect
	if layout == tui.LayoutCompact {
		detailH := min(6, max(0, h-4-sp.GapY))
		tableR = tui.Rect{X: area.X, Y: area.Y, W: area.W, H: h - detailH - sp.GapY}
		detailR = tui.Rect{X: area.X, Y: tableR.Y + tableR.H + sp.GapY, W: area.W, H: detailH}
	} else {
		pct := 40
		if layout == tui.LayoutMedium {
			pct = 34
		}
		detailW := area.W * pct / 100
		tableR = tui.Rect{X: area.X, Y: area.Y, W: area.W - detailW - sp.GapX, H: h}
		detailR = tui.Rect{X: tableR.X + tableR.W + sp.GapX, Y: area.Y, W: detailW, H: h}
	}
	inner := tui.Panel(ctx, c, tableR, tui.PanelOptions{Title: "Settings", Active: true})
	s.table.Render(ctx, c, inner, tui.TableOptions{
		FocusID:    "settings.table",
		OnActivate: func() { s.edit(ctx) },
		OnSelect:   func() { s.syncCurrent(ctx) },
	})
	if detailR.H < 3 {
		return
	}
	th := ctx.Theme()
	width := detailR.W - 2 - 2*sp.CardPadX
	def, known := config.DefinitionOf(s.current)
	lines := []tui.Line{tui.Heading(ctx, s.current), {}}
	desc := "Custom setting"
	typ := "string"
	if known {
		desc, typ = def.Description, string(def.Type)
	}
	for _, w := range tui.Wrap(desc, width) {
		lines = append(lines, tui.L(w, tui.Fg(th.Text)))
	}
	lines = append(lines, tui.Line{{Text: "Type: ", Style: tui.Fg(th.TextDim)}, {Text: typ, Style: tui.Fg(th.Text)}})
	if known && def.Type == config.SettingEnum {
		for i, w := range tui.Wrap("Accepted: "+strings.Join(def.Values, ", "), width) {
			if i == 0 {
				lines = append(lines, tui.Line{{Text: "Accepted: ", Style: tui.Fg(th.TextDim)}, {Text: strings.TrimPrefix(w, "Accepted: "), Style: tui.Fg(th.Text)}})
			} else {
				lines = append(lines, tui.L(w, tui.Fg(th.Text)))
			}
		}
	}
	s.details.Render(ctx, c, detailR, tui.PanelOptions{Title: "Setting details"}, lines)
}
