// Docs tab: the embedded documentation with a topic index and a scrollable
// document rendered by glamour.
//
// Wide and medium show the topic index on the left; compact shows only the
// document and t chooses the topic. ↑ k, ↓ j, PgUp, PgDn, g Home and G End
// scroll. The text comes from the same function as `--skill <topic>` and is
// rendered in a command at the width of the card; a result that arrives
// after the tab was left, or for another topic, is discarded.
package screens

import (
	"regexp"

	"github.com/promovaweb/termfy-starter-kit-go/internal/tui"
)

type docLoaded struct {
	topic int
	width int
	lines []tui.Line
	err   error
}

// Docs is the Docs tab.
type Docs struct {
	tui.BaseScreen
	deps    Deps
	topic   int
	topics  tui.List
	doc     tui.ScrollPanel
	loading bool
	err     error
	lines   []tui.Line
	width   int
	request int
}

// NewDocs returns the Docs tab.
func NewDocs(d Deps) *Docs { return &Docs{deps: d} }

// ID returns "docs".
func (s *Docs) ID() string { return "docs" }

// Title returns the tab title.
func (s *Docs) Title() string { return "Docs" }

// Icon returns the tab icon.
func (s *Docs) Icon() tui.IconName { return tui.IconDocs }

// Description returns the line shown in help and palette.
func (s *Docs) Description() string { return "Read the embedded documentation" }

// Actions returns the topic chooser and the hidden scroll keys.
func (s *Docs) Actions() []tui.Action {
	return []tui.Action{
		{Keys: []string{"t"}, Description: "choose topic", Icon: tui.IconDocs, Run: s.choose},
		{Keys: []string{"up", "k"}, Description: "scroll up", Icon: tui.IconSelect, Hidden: true, Run: func(*tui.Context) { s.doc.ScrollBy(-1) }},
		{Keys: []string{"down", "j"}, Description: "scroll down", Icon: tui.IconSelect, Hidden: true, Run: func(*tui.Context) { s.doc.ScrollBy(1) }},
		{Keys: []string{"pgup"}, Description: "page up", Icon: tui.IconSelect, Hidden: true, Run: func(*tui.Context) { s.doc.ScrollBy(-s.doc.Page()) }},
		{Keys: []string{"pgdown"}, Description: "page down", Icon: tui.IconSelect, Hidden: true, Run: func(*tui.Context) { s.doc.ScrollBy(s.doc.Page()) }},
		{Keys: []string{"g", "home"}, Description: "start", Icon: tui.IconSelect, Hidden: true, Run: func(*tui.Context) { s.doc.ScrollTo(0) }},
		{Keys: []string{"G", "end"}, Description: "end", Icon: tui.IconSelect, Hidden: true, Run: func(*tui.Context) { s.doc.ScrollTo(-1) }},
	}
}

func (s *Docs) choose(ctx *tui.Context) {
	ctx.Choose(tui.ChooseOptions{Title: "Documentation topic", Items: s.deps.Topics, Initial: s.topic}, func(i int, ok bool) {
		if ok {
			s.load(ctx, i)
		}
	})
}

// docWidth is the text width of the document card for the current size.
func docWidth(ctx *tui.Context) int {
	sp := ctx.Space()
	w := ctx.Width() - 2*sp.PageX
	switch ctx.Layout() {
	case tui.LayoutWide:
		w -= 26 + sp.GapX
	case tui.LayoutMedium:
		w -= 20 + sp.GapX
	}
	// Border, padding and one column kept free for the scrollbar.
	return max(10, w-2-2*sp.CardPadX-1)
}

var leadingHeading = regexp.MustCompile(`^# [^\n]+\n+`)

// load renders a topic in a command.
func (s *Docs) load(ctx *tui.Context, index int) {
	if index < 0 || index >= len(s.deps.Topics) {
		return
	}
	if index != s.topic {
		s.doc.Offset = 0
		s.lines = nil
	}
	s.topic = index
	s.topics.Selected = index
	s.loading, s.err = true, nil
	s.request++
	topic, width, th, ascii := s.deps.Topics[index], docWidth(ctx), ctx.Theme(), ctx.Icons().Name == "ascii"
	request := s.request
	ctx.Status("docs: " + topic)
	ctx.Async(func() any {
		text, err := s.deps.SkillText(topic)
		if err != nil {
			return docLoaded{topic: request, err: err}
		}
		lines, err := tui.RenderMarkdown(leadingHeading.ReplaceAllString(text, ""), width, th, ascii)
		return docLoaded{topic: request, width: width, lines: lines, err: err}
	})
}

// Mount renders the current topic for the current width.
func (s *Docs) Mount(ctx *tui.Context) { s.load(ctx, s.topic) }

// Update receives a rendered topic; a superseded request is ignored.
func (s *Docs) Update(ctx *tui.Context, msg any) {
	d, ok := msg.(docLoaded)
	if !ok || d.topic != s.request {
		return
	}
	s.loading, s.err = false, d.err
	if d.err != nil {
		ctx.Notify(errText(d.err, "Unable to load documentation"), tui.ToneError)
		return
	}
	s.lines, s.width = d.lines, d.width
}

// Render draws the index and the document.
func (s *Docs) Render(ctx *tui.Context, c *tui.Canvas, area tui.Rect) {
	sp := ctx.Space()
	docR := area
	if ctx.Layout() != tui.LayoutCompact {
		w := 20
		if ctx.Layout() == tui.LayoutWide {
			w = 26
		}
		h := min(area.H, len(s.deps.Topics)+2+2*sp.CardPadY)
		s.topics.ListPanel(ctx, c, tui.Rect{X: area.X, Y: area.Y, W: w, H: h}, tui.ListOptions{
			Title: "Topics", Items: s.deps.Topics, FocusID: "docs.topics",
			OnSelect: func(i int) { s.load(ctx, i) },
		})
		docR = tui.Rect{X: area.X + w + sp.GapX, Y: area.Y, W: area.W - w - sp.GapX, H: area.H}
	}
	switch {
	case s.err != nil:
		tui.StateView(ctx, c, docR, tui.StateViewOptions{
			Kind: tui.StateError, Title: "Unable to load documentation",
			Message: "Choose another topic or reopen the tab.",
			Action:  &tui.ButtonSpec{Key: "t", Label: "choose topic", ID: "docs.choose", OnPress: func() { s.choose(ctx) }},
		})
	case s.loading && len(s.lines) == 0:
		tui.StateView(ctx, c, docR, tui.StateViewOptions{Kind: tui.StateLoading, Title: "Loading documentation"})
	default:
		title := ""
		if s.topic < len(s.deps.Topics) {
			title = s.deps.Topics[s.topic]
		}
		s.doc.Render(ctx, c, docR, tui.PanelOptions{Title: title, Active: true}, s.lines)
	}
}
