// Server tab: the web mode at a glance.
//
// Shows the configured address, whether the server answers /healthz, the MCP
// URL, the access counts and how to connect ChatGPT or claude.ai. Everything
// is read from settings.toml and the vault in a background command, so the
// tab works with the server stopped and never blocks the keyboard. Users,
// API tokens and OAuth connections are managed in the Access tab.
//
// Actions: u edits server.public_url; r probes /healthz again; c copies the
// MCP URL; a opens the Access tab. Each action also runs from the key bar,
// the command palette and the buttons of the panels.
package screens

import (
	"context"
	"fmt"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/server"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui"
)

type serverProbed struct {
	status   server.ServerStatus
	err      error
	announce bool
}

type serverPublicURLSaved struct {
	normalized string
	err        error
}

// Server is the Server tab.
type Server struct {
	tui.BaseScreen
	probe   *server.ServerStatus
	probing bool
	err     error
	connect tui.ScrollPanel
}

// NewServer returns the Server tab.
func NewServer() *Server { return &Server{} }

// ID returns "server".
func (s *Server) ID() string { return "server" }

// Title returns the tab title.
func (s *Server) Title() string { return "Server" }

// Icon returns the tab icon.
func (s *Server) Icon() tui.IconName { return tui.IconLink }

// Description returns the line shown in help and palette.
func (s *Server) Description() string {
	return "Web mode: address, state, MCP URL, access counts and how to connect"
}

// Watch returns settings.toml and credentials.json.
func (s *Server) Watch() []string {
	return []string{config.SettingsPath(), config.CredentialsPath()}
}

// Actions returns public URL, check again, copy MCP URL and manage access.
func (s *Server) Actions() []tui.Action {
	return []tui.Action{
		{Keys: []string{"u"}, Description: "public URL", Icon: tui.IconLink, Run: s.editPublicURL},
		{Keys: []string{"r"}, Description: "check again", Icon: tui.IconRefresh, Run: func(ctx *tui.Context) { s.runProbe(ctx, true) }},
		{Keys: []string{"c"}, Description: "copy MCP URL", Icon: tui.IconCopy, Run: s.copyMCPURL},
		{Keys: []string{"a"}, Description: "manage access", Icon: tui.IconVault, Run: func(ctx *tui.Context) { ctx.GoTo("access") }},
	}
}

func (s *Server) runProbe(ctx *tui.Context, announce bool) {
	if s.probing {
		return
	}
	s.probing = true
	if s.probe == nil {
		ctx.Status("checking…")
	}
	ctx.Async(func() any {
		st, err := server.Status(context.Background(), 800*time.Millisecond)
		return serverProbed{status: st, err: err, announce: announce}
	})
}

func (s *Server) copyMCPURL(ctx *tui.Context) {
	url := ""
	if s.probe != nil {
		url = s.probe.MCPURL
	}
	ctx.Copy(url, "MCP URL")
}

func (s *Server) editPublicURL(ctx *tui.Context) {
	settings, err := config.ReadSettings()
	if err != nil {
		ctx.Notify(errText(err, "Could not read settings"), tui.ToneError)
		return
	}
	initial := ""
	if v, ok := config.GetPath(settings, "server.public_url"); ok && v != nil {
		initial = fmt.Sprint(v)
	}
	ctx.Prompt(tui.PromptOptions{
		Title:   "Public URL",
		Label:   "URL (empty for local address)",
		Initial: initial,
		Validate: func(input string) string {
			if _, err := config.NormalizePublicURL(input); err != nil {
				return errText(err, "Invalid public URL")
			}
			return ""
		},
	}, func(text string, ok bool) {
		if !ok {
			return
		}
		normalized, err := config.NormalizePublicURL(text)
		if err != nil {
			ctx.Notify(errText(err, "Invalid public URL"), tui.ToneError)
			return
		}
		ctx.Do(func() any {
			st, err := config.ReadSettings()
			if err == nil {
				config.SetPath(st, "server.public_url", normalized)
				_, err = config.WriteSettings(st)
			}
			return serverPublicURLSaved{normalized: normalized, err: err}
		})
	})
}

// Mount probes /healthz and reads the auth summary in a background command.
func (s *Server) Mount(ctx *tui.Context) {
	s.probing = false
	s.err = nil
	s.runProbe(ctx, false)
}

// Update receives the probe result and public URL save result.
func (s *Server) Update(ctx *tui.Context, msg any) {
	switch msg := msg.(type) {
	case serverProbed:
		s.probing = false
		s.err = msg.err
		if msg.err != nil {
			ctx.Status("Server status unavailable")
			ctx.Notify(errText(msg.err, "Could not read server status"), tui.ToneError)
			return
		}
		st := msg.status
		s.probe = &st
		if st.Running {
			ctx.Status("running · " + st.PublicURL)
		} else {
			ctx.Status("stopped")
		}
		if msg.announce {
			if st.Running {
				ctx.Notify("Server is running", tui.ToneOK)
			} else {
				ctx.Notify("Server is stopped", tui.ToneInfo)
			}
		}
	case serverPublicURLSaved:
		if msg.err != nil {
			ctx.Notify(errText(msg.err, "Could not save public URL"), tui.ToneError)
			return
		}
		if msg.normalized != "" {
			ctx.Notify("Public URL saved", tui.ToneOK)
		} else {
			ctx.Notify("Public URL cleared", tui.ToneOK)
		}
		ctx.Refresh()
	}
}

// Render draws the Server, Access and Connect cards.
func (s *Server) Render(ctx *tui.Context, c *tui.Canvas, area tui.Rect) {
	if s.err != nil && s.probe == nil {
		tui.StateView(ctx, c, area, tui.StateViewOptions{
			Kind:    tui.StateError,
			Title:   "Unable to read server status",
			Message: errText(s.err, "Check settings.toml and the vault, then press r."),
			Action:  &tui.ButtonSpec{Key: "r", Label: "check again", ID: "server.retry", OnPress: func() { s.runProbe(ctx, true) }},
		})
		return
	}
	th, sp := ctx.Theme(), ctx.Space()
	compact := ctx.Layout() == tui.LayoutCompact
	tall := ctx.Height() >= 30
	m := app.GetManifest()

	topWant := 9
	if tall {
		topWant = 10
	}
	if compact {
		topWant = 7
		if tall {
			topWant = 8
		}
	}
	topH := min(topWant, area.H)
	leftW := (area.W - sp.GapX) / 2
	stateR := tui.Rect{X: area.X, Y: area.Y, W: leftW, H: topH}
	accessR := tui.Rect{X: area.X + leftW + sp.GapX, Y: area.Y, W: area.W - leftW - sp.GapX, H: topH}

	// Server card.
	stateRow := tui.KVRow{Label: "State", Value: tui.Glyphs.Bullet + " checking", Color: th.TextDim, Colored: true}
	listenVal, webVal, mcpVal := "…", "…", "…"
	if s.probing && s.probe == nil {
		stateRow.Value = tui.Spinner(ctx) + " checking"
	} else if s.probe != nil {
		st := s.probe
		listenVal = fmt.Sprintf("%s:%d", st.Host, st.Port)
		webVal = st.PublicURL
		mcpVal = st.MCPURL
		if s.probing {
			stateRow.Value = tui.Spinner(ctx) + " checking"
		} else if st.Running {
			val := tui.Glyphs.OK + " running"
			if st.RunningVersion != nil && *st.RunningVersion != "" {
				val += " v" + *st.RunningVersion
			}
			stateRow = tui.KVRow{Label: "State", Value: val, Color: th.OK, Colored: true}
		} else {
			stateRow = tui.KVRow{Label: "State", Value: tui.Glyphs.Bullet + " stopped", Color: th.TextDim, Colored: true}
		}
	}
	stateRows := []tui.KVRow{stateRow, tui.KV("Listen", listenVal)}
	if tall {
		stateRows = append(stateRows, tui.KV("Web app", webVal))
	}
	stateRows = append(stateRows, tui.KV("MCP", mcpVal))
	var statePanel tui.ScrollPanel
	statePanel.Render(ctx, c, stateR, tui.PanelOptions{Title: "Server", Active: true}, tui.KeyValueTable(ctx, stateRows))

	// Access summary card.
	accessInner := tui.Panel(ctx, c, accessR, tui.PanelOptions{Title: "Access"})
	if accessInner.H > 0 {
		var accessRows []tui.KVRow
		if s.probe == nil {
			accessRows = []tui.KVRow{
				tui.KV("Users", "…"),
				tui.KV("Tokens", "…"),
				tui.KV("Clients", "…"),
			}
		} else {
			auth := s.probe.Auth
			usersRow := tui.KVRow{Label: "Users", Value: itoa(auth.Users), Color: th.Text, Colored: true}
			if auth.NeedsSetup {
				usersRow = tui.KVRow{Label: "Users", Value: tui.Glyphs.Warn + " no user yet", Color: th.Warn, Colored: true}
			}
			clientsCol := th.TextDim
			if auth.ConnectedClients > 0 {
				clientsCol = th.OK
			}
			accessRows = []tui.KVRow{
				usersRow,
				tui.KV("Tokens", itoa(auth.APITokens)),
				{
					Label:   "Clients",
					Value:   fmt.Sprintf("%d of %d connected", auth.ConnectedClients, auth.OAuthClients),
					Color:   clientsCol,
					Colored: true,
				},
			}
		}
		kvLines := tui.KeyValueTable(ctx, accessRows)
		maxKV := max(0, accessInner.H-1)
		for i := 0; i < len(kvLines) && i < maxKV; i++ {
			c.Line(accessInner.X, accessInner.Y+i, accessInner.W, kvLines[i])
		}
		tui.Button(ctx, c, accessInner.X, accessInner.Y+accessInner.H-1, accessInner.W, tui.ButtonSpec{
			Key: "a", Label: "manage access", ID: "server.access",
			OnPress: func() { ctx.GoTo("access") },
		})
	}

	// Connect card.
	connectH := area.H - topH - sp.GapY
	if connectH < 4 {
		return
	}
	connectR := tui.Rect{X: area.X, Y: area.Y + topH + sp.GapY, W: area.W, H: connectH}
	inner := tui.Panel(ctx, c, connectR, tui.PanelOptions{Title: "Connect"})
	if inner.H < 1 {
		return
	}
	var lines []tui.Line
	if !compact {
		lines = append(lines, tui.Heading(ctx, "CHATGPT AND CLAUDE.AI"))
	}
	lines = append(lines, tui.Bullets(ctx, []string{
		m.Bin + " serve  " + tui.Glyphs.Arrow + " start the server",
		"config set server.public_url https://…  " + tui.Glyphs.Arrow + " HTTPS address of a tunnel or proxy",
		m.Bin + " server connect  " + tui.Glyphs.Arrow + " check that ChatGPT and claude.ai can reach it",
		"add the MCP URL as a connector; the browser asks you to log in and allow",
	}, tui.Glyphs.Arrow)...)

	controlsGap := 0
	if inner.H >= 7 {
		controlsGap = 1
	}
	readH := inner.H - 1 - controlsGap
	if readH > 0 {
		s.connect.Body(ctx, c, tui.Rect{X: inner.X, Y: inner.Y, W: inner.W, H: readH}, connectR, lines)
	}
	tui.Buttons(ctx, c, inner.X, inner.Y+inner.H-1, inner.W, []tui.ButtonSpec{
		{Key: "u", Label: "public URL", ID: "server.public_url", OnPress: func() { s.editPublicURL(ctx) }},
		{Key: "c", Label: "copy MCP URL", ID: "server.copy_mcp", OnPress: func() { s.copyMCPURL(ctx) }},
		{Key: "a", Label: "manage access", ID: "server.connect_access", OnPress: func() { ctx.GoTo("access") }},
		{Key: "r", Label: "check again", ID: "server.check", OnPress: func() { s.runProbe(ctx, true) }},
	})
}
