// Overview tab: the environment at a glance.
//
// Shows the binary, the platform, the settings and vault state, and the
// first suggested actions. It is the default initial tab and the natural
// place for derived projects to show their own indicators.
//
// Wide and medium put Environment and State side by side above Next steps,
// with commands and the MCP configuration in two columns. Compact keeps the
// cards with smaller padding, one column of commands and no MCP block. The
// Next steps reading area scrolls; its buttons stay visible at the bottom.
// Watches settings.toml, credentials.json and master.key.
//
// Actions: `r` reloads the panels from disk; `c` copies the MCP client
// configuration through OSC 52. Both also run from the key bar and from the
// buttons in Next steps.
package screens

import (
	"runtime"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui"
)

// MCPClientConfig is the MCP client configuration suggested to agents.
func MCPClientConfig() string {
	return `{ "command": "` + app.GetManifest().Bin + `", "args": ["mcp"] }`
}

type overviewData struct {
	vault       config.VaultStatusInfo
	hasSettings bool
}

// Overview is the Overview tab.
type Overview struct {
	tui.BaseScreen
	loaded  bool
	data    overviewData
	reading tui.ScrollPanel
}

// NewOverview returns the Overview tab.
func NewOverview() *Overview { return &Overview{} }

// ID returns "overview".
func (s *Overview) ID() string { return "overview" }

// Title returns the tab title.
func (s *Overview) Title() string { return "Overview" }

// Icon returns the tab icon.
func (s *Overview) Icon() tui.IconName { return tui.IconOverview }

// Description returns the line shown in help and palette.
func (s *Overview) Description() string {
	return "Environment, configuration and vault at a glance"
}

// Watch returns the files the tab reads.
func (s *Overview) Watch() []string {
	return []string{config.SettingsPath(), config.CredentialsPath(), config.MasterKeyPath()}
}

func (s *Overview) reload(ctx *tui.Context) {
	ctx.Refresh()
	ctx.Notify("Reloaded", tui.ToneOK)
}

func (s *Overview) copyConfig(ctx *tui.Context) { ctx.Copy(MCPClientConfig(), "MCP config") }

// Actions returns reload and copy.
func (s *Overview) Actions() []tui.Action {
	return []tui.Action{
		{Keys: []string{"r"}, Description: "reload", Icon: tui.IconRefresh, Run: s.reload},
		{Keys: []string{"c"}, Description: "copy MCP config", Icon: tui.IconCopy, Run: s.copyConfig},
	}
}

// Mount reads the settings and vault state in a command.
func (s *Overview) Mount(ctx *tui.Context) {
	s.loaded = false
	ctx.Async(func() any {
		return overviewData{vault: config.VaultStatus(), hasSettings: config.Exists(config.SettingsPath())}
	})
}

// Update stores the loaded state.
func (s *Overview) Update(ctx *tui.Context, msg any) {
	if d, ok := msg.(overviewData); ok {
		s.data, s.loaded = d, true
		state := "defaults"
		if d.hasSettings {
			state = "saved"
		}
		ctx.Status(plural(d.vault.Count, "credential") + " · " + state)
	}
}

// Render draws the three cards.
func (s *Overview) Render(ctx *tui.Context, c *tui.Canvas, area tui.Rect) {
	th, sp := ctx.Theme(), ctx.Space()
	compact := ctx.Layout() == tui.LayoutCompact
	m := app.GetManifest()
	topWant, nextWant := 8, 11
	if compact {
		topWant, nextWant = 6, 7
	}
	// Environment and State keep their height; Next steps takes what is left
	// and scrolls its reading area, with the buttons always visible.
	topH := min(topWant, area.H)
	nextH := min(nextWant, area.H-topH-sp.GapY)
	leftW := (area.W - sp.GapX) / 2
	env := tui.Rect{X: area.X, Y: area.Y, W: leftW, H: topH}
	state := tui.Rect{X: area.X + leftW + sp.GapX, Y: area.Y, W: area.W - leftW - sp.GapX, H: topH}

	var envPanel, statePanel tui.ScrollPanel
	envPanel.Render(ctx, c, env, tui.PanelOptions{Title: "Environment", Active: true}, tui.KeyValueTable(ctx, []tui.KVRow{
		tui.KV("Binary", m.Bin+" v"+m.Version),
		tui.KV("Platform", runtime.GOOS+"-"+runtime.GOARCH),
	}))
	var stateLines []tui.Line
	if !s.loaded {
		stateLines = []tui.Line{tui.L(tui.Spinner(ctx)+" Reading settings and vault…", tui.Fg(th.TextDim))}
	} else {
		v := s.data.vault
		settings := tui.KVRow{Label: "Settings", Value: tui.Glyphs.Bullet + " defaults", Color: th.TextDim, Colored: true}
		if s.data.hasSettings {
			settings = tui.KVRow{Label: "Settings", Value: tui.Glyphs.OK + " saved", Color: th.OK, Colored: true}
		}
		vault := tui.KVRow{Label: "Vault", Value: tui.Glyphs.Bullet + " empty", Color: th.TextDim, Colored: true}
		if v.Exists {
			vault = tui.KVRow{Label: "Vault", Value: tui.Glyphs.OK + " " + plural(v.Count, "credential"), Color: th.OK, Colored: true}
		}
		source := string(v.MasterKeySource)
		if v.MasterKeySource == config.MasterKeyNone {
			source = "not created"
		}
		stateLines = tui.KeyValueTable(ctx, []tui.KVRow{settings, vault, tui.KV("Master key", source)})
	}
	statePanel.Render(ctx, c, state, tui.PanelOptions{Title: "State"}, stateLines)

	if nextH < 4 {
		return
	}
	next := tui.Rect{X: area.X, Y: area.Y + topH + sp.GapY, W: area.W, H: nextH}
	inner := tui.Panel(ctx, c, next, tui.PanelOptions{Title: "Next steps"})
	if inner.H < 1 {
		return
	}
	tall := ctx.Height() >= 28
	commands := []string{m.Bin + " --help", m.Bin + " credentials set <name>", m.Bin + " --skill"}
	var lines []tui.Line
	if compact {
		lines = tui.Bullets(ctx, commands, tui.Glyphs.Arrow)
	} else {
		colW := (inner.W - sp.GapX) / 2
		left := tui.Bullets(ctx, commands, tui.Glyphs.Arrow)
		right := []tui.Line{
			tui.Dim(ctx, `{ "command": "`+m.Bin+`",`),
			tui.Dim(ctx, `  "args": ["mcp"] }`),
		}
		if tall {
			left = append([]tui.Line{tui.Heading(ctx, "IN THE TERMINAL")}, left...)
			right = append([]tui.Line{tui.Heading(ctx, "FOR AGENTS")}, right...)
		}
		for i := 0; i < max(len(left), len(right)); i++ {
			var l tui.Line
			if i < len(left) {
				l = append(l, fitLine(left[i], colW)...)
			}
			pad := colW + sp.GapX - l.Width()
			l = append(l, tui.Seg{Text: spaces(pad), Style: tui.Plain()})
			if i < len(right) {
				l = append(l, right[i]...)
			}
			lines = append(lines, l)
		}
	}
	controlsGap := 0
	if tall {
		controlsGap = sp.GapY
	}
	readH := inner.H - 1 - controlsGap
	if readH > 0 {
		s.reading.Body(ctx, c, tui.Rect{X: inner.X, Y: inner.Y, W: inner.W, H: readH}, next, lines)
	}
	tui.Buttons(ctx, c, inner.X, inner.Y+inner.H-1, inner.W, []tui.ButtonSpec{
		{Key: "c", Label: "copy MCP config", ID: "overview.copy", OnPress: func() { s.copyConfig(ctx) }},
		{Key: "r", Label: "reload", ID: "overview.reload", OnPress: func() { s.reload(ctx) }},
	})
}

func spaces(n int) string {
	if n <= 0 {
		return ""
	}
	b := make([]byte, n)
	for i := range b {
		b[i] = ' '
	}
	return string(b)
}

// fitLine cuts a styled line to width cells.
func fitLine(l tui.Line, width int) tui.Line {
	out := tui.Line{}
	used := 0
	for _, seg := range l {
		w := tui.TextWidth(seg.Text)
		if used+w <= width {
			out = append(out, seg)
			used += w
			continue
		}
		out = append(out, tui.Seg{Text: tui.FitText(seg.Text, width-used, false), Style: seg.Style})
		break
	}
	return out
}
