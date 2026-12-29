// About tab: binary identity, version, paths and credits.
//
// Uses the same data as the `about` command, so the two surfaces never tell
// different stories. Compact uses one scrolling card with Binary, Project
// and Credits in sequence. Medium stacks Binary and Project on the left with
// Credits on the right; wide adds Standards below Credits. Executable and
// Data are cut in the middle to keep the end of the path. Links are OSC 8
// hyperlinks; a click copies the URL.
//
// Action: `c` copies the repository URL (or the site) through OSC 52, by
// key, key bar or button.
package screens

import (
	"strings"

	"github.com/promovaweb/termfy-starter-kit-go/internal/tui"
)

// About is the About tab.
type About struct {
	tui.BaseScreen
	deps   Deps
	data   AboutInfo
	single tui.ScrollPanel
	panels [4]tui.ScrollPanel
}

// NewAbout returns the About tab.
func NewAbout(d Deps) *About { return &About{deps: d} }

// ID returns "about".
func (s *About) ID() string { return "about" }

// Title returns the tab title.
func (s *About) Title() string { return "About" }

// Icon returns the tab icon.
func (s *About) Icon() tui.IconName { return tui.IconAbout }

// Description returns the line shown in help and palette.
func (s *About) Description() string { return "Binary, version, license and credits" }

// Actions returns copy link.
func (s *About) Actions() []tui.Action {
	return []tui.Action{{Keys: []string{"c"}, Description: "copy link", Icon: tui.IconCopy, Run: s.copyLink}}
}

func (s *About) copyLink(ctx *tui.Context) {
	url := s.data.Repository
	if url == "" {
		url = s.data.Site
	}
	if url == "" {
		ctx.Notify("No repository or site in termfy.toml", tui.ToneWarn)
		return
	}
	ctx.Copy(url, "Link")
}

// Mount collects the about data.
func (s *About) Mount(ctx *tui.Context) {
	ctx.Async(func() any { return s.deps.About() })
}

// Update stores the about data.
func (s *About) Update(ctx *tui.Context, msg any) {
	if d, ok := msg.(AboutInfo); ok {
		s.data = d
		ctx.Status(d.Title + " v" + d.Version)
	}
}

const labelW = 10

func (s *About) kv(ctx *tui.Context, label, value string, width int, middle bool) tui.Line {
	th, gap := ctx.Theme(), ctx.Space().LabelGap
	pad := label + strings.Repeat(" ", max(0, labelW-tui.TextWidth(label))+gap)
	return tui.Line{{Text: pad, Style: tui.Fg(th.TextDim)}, {Text: tui.FitText(value, width-tui.TextWidth(pad), middle), Style: tui.Fg(th.Text)}}
}

func (s *About) linkRow(ctx *tui.Context, label, url string, width int) tui.Line {
	th, gap := ctx.Theme(), ctx.Space().LabelGap
	pad := label + strings.Repeat(" ", max(0, labelW-tui.TextWidth(label))+gap)
	return tui.Line{{Text: pad, Style: tui.Fg(th.TextDim)}, tui.Link(ctx, url, tui.FitText(url, width-tui.TextWidth(pad), true))}
}

func orDash(v string) string {
	if v == "" {
		return "-"
	}
	return v
}

func (s *About) binary(ctx *tui.Context, w int) []tui.Line {
	d := s.data
	return []tui.Line{
		tui.Heading(ctx, d.Title+"  v"+d.Version),
		s.kv(ctx, "Executable", d.Executable, w, true),
		s.kv(ctx, "Runtime", d.Runtime, w, false),
		s.kv(ctx, "Platform", d.Platform, w, false),
		s.kv(ctx, "PID", itoa(d.PID), w, false),
		s.kv(ctx, "Data", d.DataDir, w, true),
	}
}

// project returns the lines and the URL on each line (for click zones).
func (s *About) project(ctx *tui.Context, w int) ([]tui.Line, []string) {
	d := s.data
	lines := []tui.Line{s.kv(ctx, "Author", orDash(d.Author), w, false), s.kv(ctx, "License", d.License, w, false)}
	urls := []string{"", ""}
	if d.Site != "" {
		lines = append(lines, s.linkRow(ctx, "Site", d.Site, w))
		urls = append(urls, d.Site)
	}
	if d.Repository != "" {
		lines = append(lines, s.linkRow(ctx, "Repository", d.Repository, w))
		urls = append(urls, d.Repository)
	}
	for _, l := range d.Links {
		lines = append(lines, s.linkRow(ctx, l.Label, l.URL, w))
		urls = append(urls, l.URL)
	}
	return lines, urls
}

func (s *About) credits(ctx *tui.Context, w int, spaced bool) ([]tui.Line, []string) {
	th := ctx.Theme()
	var lines []tui.Line
	var urls []string
	for i, cr := range s.data.Credits {
		if i > 0 && spaced {
			lines = append(lines, tui.Line{})
			urls = append(urls, "")
		}
		gap := ctx.Space().LabelGap
		name := tui.Seg{Text: cr.Name + strings.Repeat(" ", gap), Style: tui.Style{FG: th.TextStrong, BG: tui.DefaultColor, Bold: true}}
		lines = append(lines, tui.Line{name, tui.Link(ctx, cr.URL, tui.FitText(cr.URL, w-tui.TextWidth(name.Text), true))})
		urls = append(urls, cr.URL)
		for _, r := range tui.Wrap(cr.Role, w) {
			lines = append(lines, tui.Dim(ctx, r))
			urls = append(urls, "")
		}
	}
	return lines, urls
}

func (s *About) standards(ctx *tui.Context) []tui.Line {
	lines := []tui.Line{tui.Heading(ctx, "Interface")}
	lines = append(lines, tui.Bullets(ctx, []string{"OpenCLI 0.1 for the CLI description", "MCP 2025-11-25 over stdio", "Fixed exit codes (0 success)"}, tui.Glyphs.Bullet)...)
	lines = append(lines, tui.Line{}, tui.Heading(ctx, "Data"))
	return append(lines, tui.Bullets(ctx, []string{"settings.toml in plain text (TOML)", "credentials.json with AES-256-GCM", "master.key with mode 0600"}, tui.Glyphs.Bullet)...)
}

// linkZones makes the visible link rows of a scrolled card clickable.
func linkZones(ctx *tui.Context, c *tui.Canvas, inner tui.Rect, offset int, urls []string) {
	for i, u := range urls {
		y := inner.Y + i - offset
		if u == "" || y < inner.Y || y >= inner.Y+inner.H {
			continue
		}
		tui.LinkZone(ctx, c, tui.Rect{X: inner.X, Y: y, W: inner.W, H: 1}, u)
	}
}

// Render draws the cards for the current width class.
func (s *About) Render(ctx *tui.Context, c *tui.Canvas, area tui.Rect) {
	if s.data.Title == "" {
		tui.StateView(ctx, c, area, tui.StateViewOptions{Kind: tui.StateLoading, Title: "Reading the binary"})
		return
	}
	sp := ctx.Space()
	textW := func(w int) int { return w - 2 - 2*sp.CardPadX - 1 }
	button := tui.ButtonSpec{Key: "c", Label: "copy link", ID: "about.copy", OnPress: func() { s.copyLink(ctx) }}
	layout := ctx.Layout()
	if layout == tui.LayoutCompact {
		w := textW(area.W)
		lines := append([]tui.Line{tui.Heading(ctx, "Binary")}, s.binary(ctx, w)...)
		urls := make([]string, len(lines))
		proj, purls := s.project(ctx, w)
		lines = append(lines, tui.Line{}, tui.Heading(ctx, "Project"))
		urls = append(urls, "", "")
		lines, urls = append(lines, proj...), append(urls, purls...)
		cred, curls := s.credits(ctx, w, false)
		lines = append(lines, tui.Line{}, tui.Heading(ctx, "Credits"))
		urls = append(urls, "", "")
		lines, urls = append(lines, cred...), append(urls, curls...)
		inner := tui.Panel(ctx, c, area, tui.PanelOptions{Title: "About", Active: true})
		body := tui.Rect{X: inner.X, Y: inner.Y, W: inner.W, H: max(0, inner.H-1)}
		s.single.Body(ctx, c, body, area, lines)
		linkZones(ctx, c, body, s.single.Offset, urls)
		tui.Button(ctx, c, inner.X, inner.Y+inner.H-1, inner.W, button)
		return
	}
	colW := (area.W - sp.GapX) / 2
	left := tui.Rect{X: area.X, Y: area.Y, W: colW, H: area.H}
	right := tui.Rect{X: area.X + colW + sp.GapX, Y: area.Y, W: area.W - colW - sp.GapX, H: area.H}
	proj, purls := s.project(ctx, textW(colW))
	lh := tui.Split(left.H, sp.GapY, 4, 6+2+2*sp.CardPadY, len(proj)+2+2+2*sp.CardPadY)
	binR := tui.Rect{X: left.X, Y: left.Y, W: left.W, H: lh[0]}
	s.panels[0].Render(ctx, c, binR, tui.PanelOptions{Title: "Binary", Active: true}, s.binary(ctx, textW(colW)))
	projR := tui.Rect{X: left.X, Y: left.Y + lh[0] + sp.GapY, W: left.W, H: lh[1]}
	pin := tui.Panel(ctx, c, projR, tui.PanelOptions{Title: "Project"})
	if pin.H > 0 {
		body := tui.Rect{X: pin.X, Y: pin.Y, W: pin.W, H: max(0, pin.H-2)}
		if pin.H <= len(proj) {
			body.H = max(0, pin.H-1)
		}
		s.panels[1].Body(ctx, c, body, projR, proj)
		linkZones(ctx, c, body, s.panels[1].Offset, purls)
		tui.Button(ctx, c, pin.X, pin.Y+pin.H-1, pin.W, button)
	}
	wide := layout == tui.LayoutWide
	cred, curls := s.credits(ctx, textW(right.W), wide)
	wants := []int{len(cred) + 2 + 2*sp.CardPadY}
	if wide {
		wants = append(wants, 9+2+2*sp.CardPadY)
	}
	rh := tui.Split(right.H, sp.GapY, 4, wants...)
	credR := tui.Rect{X: right.X, Y: right.Y, W: right.W, H: rh[0]}
	cin := s.panels[2].Render(ctx, c, credR, tui.PanelOptions{Title: "Credits"}, cred)
	linkZones(ctx, c, cin, s.panels[2].Offset, curls)
	if wide {
		stdR := tui.Rect{X: right.X, Y: right.Y + rh[0] + sp.GapY, W: right.W, H: rh[1]}
		s.panels[3].Render(ctx, c, stdR, tui.PanelOptions{Title: "Standards"}, s.standards(ctx))
	}
}
