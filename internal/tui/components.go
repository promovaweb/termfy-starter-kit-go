// Shared components of the TUI.
//
// Every component draws into a rectangle of the canvas and clips to it, so
// content never lands on a border or outside its panel. Components that can
// be clicked record a mouse zone with the same rectangle they drew, and the
// ones that take the keyboard record a Tab stop in drawing order. A click on
// a button runs the same function as the key of its action.
//
//   - ShortcutBadge: a key in bold reverse video, used wherever a key shows.
//   - Panel: rounded card with the title inside the top border.
//   - ScrollPanel: Panel with a viewport, wheel scrolling and a thin
//     scrollbar on the right border, shown only when the content overflows.
//   - KeyValueTable: dim labels and values aligned in two columns.
//   - Table: header that sorts on click, `›` selection, rows that select on
//     the first click and activate on the second, keyboard and wheel.
//   - ListPanel: list with scrolling, selection and clickable rows.
//   - StateView: centered block for loading, empty and error, with a button.
//   - Spinner, ProgressBar, Link and Button.
package tui

import (
	"sort"
	"strings"

	"charm.land/bubbles/v2/spinner"
)

// ShortcutBadge returns a key drawn in bold reverse video with the terminal's
// own foreground and background.
func ShortcutBadge(t Theme, key string) Seg {
	return Seg{Text: key, Style: Style{FG: t.TextStrong, BG: t.Background, Bold: true, Reverse: true}}
}

// PanelOptions configure a card.
type PanelOptions struct {
	Title  string
	Icon   IconName
	Active bool
}

// Panel draws a rounded card and returns the content rectangle inside the
// border and the card padding.
func Panel(ctx *Context, c *Canvas, r Rect, opts PanelOptions) Rect {
	t := ctx.Theme()
	border := Fg(t.Border)
	titleStyle := Fg(t.TextDim)
	if opts.Active {
		border = Fg(t.BorderActive)
		titleStyle = Style{FG: t.Accent, BG: DefaultColor, Bold: true}
	}
	var title Line
	if opts.Title != "" {
		text := opts.Title
		if opts.Icon != "" {
			text = WithIcon(ctx.Icons(), opts.Icon, text)
		}
		title = L(" "+text+" ", titleStyle)
	}
	c.Fill(r, Plain())
	c.Box(r, border, title, ctx.Icons().Name == "ascii")
	sp := ctx.Space()
	inner := Rect{X: r.X + 1 + sp.CardPadX, Y: r.Y + 1 + sp.CardPadY, W: r.W - 2 - 2*sp.CardPadX, H: r.H - 2 - 2*sp.CardPadY}
	if inner.W < 0 {
		inner.W = 0
	}
	if inner.H < 0 {
		inner.H = 0
	}
	return inner
}

// ScrollPanel is a card with a vertical viewport over lines of content.
type ScrollPanel struct {
	// Offset is the first visible line.
	Offset int
	// lastView is the visible height of the last render, for paging.
	lastView int
	total    int
}

// ScrollBy moves the viewport by delta lines, clamped to the content.
func (s *ScrollPanel) ScrollBy(delta int) {
	s.Offset += delta
	s.clamp()
}

// ScrollTo moves the viewport to a line; a negative value goes to the end.
func (s *ScrollPanel) ScrollTo(line int) {
	if line < 0 {
		line = s.total
	}
	s.Offset = line
	s.clamp()
}

// Page returns the visible height of the last render (at least 1).
func (s *ScrollPanel) Page() int { return max(1, s.lastView-1) }

func (s *ScrollPanel) clamp() {
	maxOff := max(0, s.total-s.lastView)
	s.Offset = min(max(0, s.Offset), maxOff)
}

// Render draws the card with lines and returns the content rectangle.
func (s *ScrollPanel) Render(ctx *Context, c *Canvas, r Rect, opts PanelOptions, lines []Line) Rect {
	inner := Panel(ctx, c, r, opts)
	s.Body(ctx, c, inner, r, lines)
	return inner
}

// Body draws lines in a viewport inside frame (a card already drawn): the
// scrollbar goes on the right border of frame and the wheel scrolls.
func (s *ScrollPanel) Body(ctx *Context, c *Canvas, inner, frame Rect, lines []Line) {
	s.total = len(lines)
	s.lastView = inner.H
	s.clamp()
	prev := c.Clip(inner)
	for i := 0; i < inner.H && s.Offset+i < len(lines); i++ {
		c.Line(inner.X, inner.Y+i, inner.W, lines[s.Offset+i])
	}
	c.SetClip(prev)
	s.drawScrollbar(ctx, c, Rect{X: frame.X, Y: inner.Y - 1, W: frame.W, H: inner.H + 2})
	c.Zone(Zone{Rect: frame, Wheel: func(d int) { s.ScrollBy(d) }})
}

// Split divides avail rows among parts separated by gap rows. Each part gets
// what it wants when everything fits; otherwise parts shrink in proportion,
// keeping at least minH rows each while there is room.
func Split(avail, gap, minH int, wants ...int) []int {
	out := make([]int, len(wants))
	if len(wants) == 0 {
		return out
	}
	room := avail - gap*(len(wants)-1)
	total := 0
	for _, w := range wants {
		total += w
	}
	if total <= room {
		copy(out, wants)
		return out
	}
	used := 0
	for i, w := range wants {
		out[i] = max(minH, w*max(0, room)/max(1, total))
		used += out[i]
	}
	for i := len(out) - 1; used > room && i >= 0; i-- {
		cut := min(used-room, max(0, out[i]-1))
		out[i] -= cut
		used -= cut
	}
	return out
}

// drawScrollbar paints a thumb on the right border when content overflows.
func (s *ScrollPanel) drawScrollbar(ctx *Context, c *Canvas, r Rect) {
	track := r.H - 2
	if s.total <= s.lastView || track <= 0 || s.lastView <= 0 {
		return
	}
	thumb := max(1, track*s.lastView/s.total)
	maxOff := s.total - s.lastView
	pos := 0
	if maxOff > 0 {
		pos = (track - thumb) * s.Offset / maxOff
	}
	glyph := "┃"
	if ctx.Icons().Name == "ascii" {
		glyph = "#"
	}
	for i := 0; i < thumb; i++ {
		c.Text(r.X+r.W-1, r.Y+1+pos+i, 1, glyph, Fg(ctx.Theme().TextDim))
	}
}

// KVRow is one row of a KeyValueTable. Without Colored the value uses the text color.
type KVRow struct {
	Label   string
	Value   string
	Color   Color
	Colored bool
}

// KeyValueTable returns dim labels padded to the widest one and the values.
func KeyValueTable(ctx *Context, rows []KVRow) []Line {
	t := ctx.Theme()
	width := 0
	for _, r := range rows {
		width = max(width, TextWidth(r.Label))
	}
	gap := strings.Repeat(" ", ctx.Space().LabelGap)
	out := make([]Line, 0, len(rows))
	for _, r := range rows {
		col := t.Text
		if r.Colored {
			col = r.Color
		}
		label := r.Label + strings.Repeat(" ", width-TextWidth(r.Label))
		out = append(out, Line{{Text: label + gap, Style: Fg(t.TextDim)}, {Text: r.Value, Style: Fg(col)}})
	}
	return out
}

// KV builds a KVRow in the text color.
func KV(label, value string) KVRow { return KVRow{Label: label, Value: value} }

// Column describes a Table column.
type Column struct {
	Key   string
	Title string
	// Width fixes the column width; 0 shares the remaining space.
	Width int
}

// Table is a sortable, selectable table. Rows are maps from column key to text.
type Table struct {
	Columns []Column
	rows    []map[string]string
	// Selected is the index in the displayed (sorted) order.
	Selected int
	offset   int
	sortKey  string
	desc     bool
	// Empty is the text shown without rows.
	Empty string
}

// SetRows replaces the rows and keeps the selection when it still exists.
func (t *Table) SetRows(rows []map[string]string) {
	t.rows = rows
	t.applySort()
	t.Selected = min(max(0, t.Selected), max(0, len(t.rows)-1))
}

// Rows returns the rows in display order.
func (t *Table) Rows() []map[string]string { return t.rows }

// Current returns the selected row, or nil without rows.
func (t *Table) Current() map[string]string {
	if t.Selected < 0 || t.Selected >= len(t.rows) {
		return nil
	}
	return t.rows[t.Selected]
}

// Move changes the selection by delta rows.
func (t *Table) Move(delta int) {
	if len(t.rows) == 0 {
		return
	}
	t.Selected = min(max(0, t.Selected+delta), len(t.rows)-1)
}

// Select selects a displayed row by index.
func (t *Table) Select(i int) {
	if i >= 0 && i < len(t.rows) {
		t.Selected = i
	}
}

// SortBy sorts by a column key; sorting the same key again flips the order.
func (t *Table) SortBy(key string) {
	cur := t.Current()
	if t.sortKey == key {
		t.desc = !t.desc
	} else {
		t.sortKey, t.desc = key, false
	}
	t.applySort()
	for i, r := range t.rows {
		if cur != nil && sameRow(r, cur) {
			t.Selected = i
		}
	}
}

func sameRow(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func (t *Table) applySort() {
	if t.sortKey == "" {
		return
	}
	key, desc := t.sortKey, t.desc
	sort.SliceStable(t.rows, func(i, j int) bool {
		if desc {
			return t.rows[i][key] > t.rows[j][key]
		}
		return t.rows[i][key] < t.rows[j][key]
	})
}

// TableOptions configure one render of a Table.
type TableOptions struct {
	// FocusID registers the table as a Tab stop.
	FocusID string
	// OnActivate runs on Enter while focused and on a second click on a row.
	OnActivate func()
	// OnSelect runs when a click changes the selection.
	OnSelect func()
}

// Render draws the header and the visible rows inside r.
func (t *Table) Render(ctx *Context, c *Canvas, r Rect, opts TableOptions) {
	th := ctx.Theme()
	if r.W <= 0 || r.H <= 0 {
		return
	}
	prev := c.Clip(r)
	defer c.SetClip(prev)
	if opts.FocusID != "" {
		c.Focusable(FocusStop{ID: opts.FocusID, Rect: r, Activate: opts.OnActivate})
	}
	widths := t.widths(r.W - 2)
	// Header.
	x := r.X + 2
	for i, col := range t.Columns {
		title := strings.ToUpper(col.Title)
		if t.sortKey == col.Key {
			if t.desc {
				title += " ↓"
			} else {
				title += " ↑"
			}
		}
		c.Text(x, r.Y, widths[i], FitText(title, widths[i], false), Style{FG: th.TextDim, BG: DefaultColor, Bold: true})
		key := col.Key
		c.Zone(Zone{Rect: Rect{X: x, Y: r.Y, W: widths[i], H: 1}, ID: "th:" + key, Click: func() { t.SortBy(key) }})
		x += widths[i] + 2
	}
	visible := r.H - 1
	if len(t.rows) == 0 {
		if t.Empty != "" && visible > 0 {
			c.Text(r.X+2, r.Y+1, r.W-2, FitText(t.Empty, r.W-2, false), Fg(th.TextDim))
		}
		return
	}
	if t.Selected < t.offset {
		t.offset = t.Selected
	}
	if visible > 0 && t.Selected >= t.offset+visible {
		t.offset = t.Selected - visible + 1
	}
	t.offset = min(t.offset, max(0, len(t.rows)-visible))
	focused := opts.FocusID != "" && ctx.Focused(opts.FocusID)
	for i := 0; i < visible && t.offset+i < len(t.rows); i++ {
		idx := t.offset + i
		row := t.rows[idx]
		y := r.Y + 1 + i
		selected := idx == t.Selected
		zoneID := opts.FocusID + ":row:" + itoa(idx)
		st := Fg(th.Text)
		if selected {
			st = Style{FG: th.Accent, BG: th.SurfaceHigh, Bold: true}
			c.Fill(Rect{X: r.X, Y: y, W: r.W, H: 1}, Style{FG: DefaultColor, BG: th.SurfaceHigh})
			marker := Glyphs.Select
			if ctx.Icons().Name == "ascii" {
				marker = ">"
			}
			c.Text(r.X, y, 1, marker, st)
		} else if ctx.Hovered(zoneID) {
			st = Fg(th.Accent)
		}
		if selected && focused {
			st.Underline = true
		}
		x := r.X + 2
		for ci, col := range t.Columns {
			c.Text(x, y, widths[ci], FitText(row[col.Key], widths[ci], false), st)
			x += widths[ci] + 2
		}
		c.Zone(Zone{Rect: Rect{X: r.X, Y: y, W: r.W, H: 1}, ID: zoneID, Click: func() {
			if t.Selected == idx {
				if opts.OnActivate != nil {
					opts.OnActivate()
				}
				return
			}
			t.Selected = idx
			if opts.OnSelect != nil {
				opts.OnSelect()
			}
		}})
	}
	c.Zone(Zone{Rect: Rect{X: r.X, Y: r.Y + 1, W: r.W, H: max(0, r.H-1)}, Wheel: func(d int) { t.Move(d) }})
}

// widths distributes the available width among the columns, two cells apart.
func (t *Table) widths(avail int) []int {
	n := len(t.Columns)
	out := make([]int, n)
	if n == 0 {
		return out
	}
	free := avail - 2*(n-1)
	flex := 0
	for i, col := range t.Columns {
		if col.Width > 0 {
			out[i] = min(col.Width, max(0, free))
			free -= out[i]
		} else {
			flex++
		}
	}
	if flex > 0 {
		share := max(0, free) / flex
		rest := max(0, free) - share*flex
		for i, col := range t.Columns {
			if col.Width == 0 {
				out[i] = share
				if rest > 0 {
					out[i]++
					rest--
				}
			}
		}
	}
	return out
}

// List is a selectable list of items.
type List struct {
	Selected int
	offset   int
}

// Move changes the highlight by delta without activating.
func (l *List) Move(delta, n int) {
	if n == 0 {
		return
	}
	l.Selected = min(max(0, l.Selected+delta), n-1)
}

// ListOptions configure one render of a ListPanel.
type ListOptions struct {
	Title   string
	Icon    IconName
	Items   []string
	Active  bool
	FocusID string
	// OnSelect runs when a row is clicked or Enter is pressed while focused.
	OnSelect func(index int)
}

// ListPanel draws a list inside a card.
func (l *List) ListPanel(ctx *Context, c *Canvas, r Rect, opts ListOptions) {
	th := ctx.Theme()
	active := opts.Active || (opts.FocusID != "" && ctx.Focused(opts.FocusID))
	inner := Panel(ctx, c, r, PanelOptions{Title: opts.Title, Icon: opts.Icon, Active: active})
	if opts.FocusID != "" {
		c.Focusable(FocusStop{ID: opts.FocusID, Rect: r, Activate: func() {
			if opts.OnSelect != nil {
				opts.OnSelect(l.Selected)
			}
		}})
	}
	prev := c.Clip(inner)
	defer c.SetClip(prev)
	n := len(opts.Items)
	if l.Selected < l.offset {
		l.offset = l.Selected
	}
	if inner.H > 0 && l.Selected >= l.offset+inner.H {
		l.offset = l.Selected - inner.H + 1
	}
	for i := 0; i < inner.H && l.offset+i < n; i++ {
		idx := l.offset + i
		y := inner.Y + i
		zoneID := opts.FocusID + ":item:" + itoa(idx)
		st := Fg(th.Text)
		if idx == l.Selected {
			st = Style{FG: th.Accent, BG: th.SurfaceHigh, Bold: true}
			c.Fill(Rect{X: inner.X, Y: y, W: inner.W, H: 1}, Style{FG: DefaultColor, BG: th.SurfaceHigh})
			c.Text(inner.X, y, 1, Glyphs.Select, st)
		} else if ctx.Hovered(zoneID) {
			st = Fg(th.Accent)
		}
		c.Text(inner.X+2, y, inner.W-2, FitText(opts.Items[idx], inner.W-2, false), st)
		c.Zone(Zone{Rect: Rect{X: inner.X, Y: y, W: inner.W, H: 1}, ID: zoneID, Click: func() {
			l.Selected = idx
			if opts.OnSelect != nil {
				opts.OnSelect(idx)
			}
		}})
	}
	c.Zone(Zone{Rect: inner, Wheel: func(d int) { l.Move(d, n) }})
}

// StateKind is the kind of a StateView.
type StateKind string

// State kinds.
const (
	StateLoading StateKind = "loading"
	StateEmpty   StateKind = "empty"
	StateError   StateKind = "error"
)

// ButtonSpec describes a button: key, label and the function it runs.
type ButtonSpec struct {
	Key     string
	Label   string
	ID      string
	OnPress func()
	Danger  bool
}

// StateViewOptions configure a StateView.
type StateViewOptions struct {
	Kind    StateKind
	Title   string
	Message string
	Action  *ButtonSpec
}

// StateView draws a centered block for loading, empty or error states.
func StateView(ctx *Context, c *Canvas, r Rect, opts StateViewOptions) {
	th := ctx.Theme()
	icon, color := ctx.Icons().Get(IconList), th.TextDim
	switch opts.Kind {
	case StateLoading:
		icon, color = Spinner(ctx), th.Accent
	case StateError:
		icon, color = ctx.Icons().Get(IconError), th.Error
	}
	lines := []Line{}
	title := opts.Title
	if icon != "" {
		title = icon + " " + title
	}
	lines = append(lines, L(title, Style{FG: color, BG: DefaultColor, Bold: true}))
	for _, w := range Wrap(opts.Message, max(1, r.W-2)) {
		lines = append(lines, L(w, Fg(th.TextDim)))
	}
	h := len(lines)
	if opts.Action != nil {
		h += 2
	}
	y := r.Y + max(0, (r.H-h)/2)
	prev := c.Clip(r)
	defer c.SetClip(prev)
	for _, l := range lines {
		x := r.X + max(0, (r.W-l.Width())/2)
		c.Line(x, y, r.W, l)
		y++
	}
	if opts.Action != nil {
		w := ButtonWidth(*opts.Action)
		Button(ctx, c, r.X+max(0, (r.W-w)/2), y+1, r.W, *opts.Action)
	}
}

// Spinner returns the current spinner frame and asks for animation frames.
func Spinner(ctx *Context) string {
	ctx.Animate()
	frames := spinner.MiniDot.Frames
	if ctx.Icons().Name == "ascii" {
		frames = spinner.Line.Frames
	}
	return frames[ctx.Frame()%len(frames)]
}

// ProgressBar returns a bar of width cells for a value from 0 to 1.
func ProgressBar(ctx *Context, value float64, width int, label string) Line {
	th := ctx.Theme()
	value = min(max(value, 0), 1)
	barW := width
	pct := itoa(int(value*100+0.5)) + "%"
	suffix := " " + pct
	if label != "" {
		suffix += " " + label
	}
	barW = max(0, width-TextWidth(suffix))
	filled := int(float64(barW)*value + 0.5)
	full, empty := "━", "─"
	if ctx.Icons().Name == "ascii" {
		full, empty = "#", "-"
	}
	return Line{
		{Text: strings.Repeat(full, filled), Style: Fg(th.Accent)},
		{Text: strings.Repeat(empty, barW-filled), Style: Fg(th.Border)},
		{Text: FitText(suffix, width-barW, false), Style: Fg(th.TextDim)},
	}
}

// Link returns a hyperlink segment (OSC 8) in the secondary accent.
func Link(ctx *Context, url, text string) Seg {
	return Seg{Text: text, Style: Style{FG: ctx.Theme().AccentSecondary, BG: DefaultColor, Underline: true, Link: url}}
}

// LinkZone makes a drawn link clickable: the click copies the URL.
func LinkZone(ctx *Context, c *Canvas, r Rect, url string) {
	c.Zone(Zone{Rect: r, ID: "link:" + url, Click: func() { ctx.Copy(url, "Link") }})
}

// ButtonWidth returns the cells a button takes.
func ButtonWidth(b ButtonSpec) int { return TextWidth(b.Key) + 1 + TextWidth(b.Label) }

// Button draws a key badge and a label, records a zone and a Tab stop, and
// returns its width.
func Button(ctx *Context, c *Canvas, x, y, maxW int, b ButtonSpec) int {
	th := ctx.Theme()
	id := b.ID
	if id == "" {
		id = "button:" + b.Key + ":" + b.Label
	}
	label := Fg(th.TextDim)
	if b.Danger {
		label = Fg(th.Error)
	}
	if ctx.Hovered(id) {
		label.FG = th.Text
	}
	if ctx.Focused(id) {
		label = Style{FG: th.Accent, BG: DefaultColor, Bold: true, Underline: true}
	}
	w := c.Line(x, y, maxW, Line{ShortcutBadge(th, b.Key), {Text: " " + b.Label, Style: label}})
	r := Rect{X: x, Y: y, W: w, H: 1}
	if b.OnPress != nil {
		c.Zone(Zone{Rect: r, ID: id, Click: b.OnPress})
		c.Focusable(FocusStop{ID: id, Rect: r, Activate: b.OnPress})
	}
	return w
}

// Buttons draws a row of buttons two cells apart and returns the width used.
func Buttons(ctx *Context, c *Canvas, x, y, maxW int, buttons []ButtonSpec) int {
	used := 0
	for i, b := range buttons {
		if i > 0 {
			used += ControlGap
		}
		if used+ButtonWidth(b) > maxW {
			break
		}
		used += Button(ctx, c, x+used, y, maxW-used, b)
	}
	return used
}

// Heading returns a bold heading line.
func Heading(ctx *Context, text string) Line {
	return L(text, Style{FG: ctx.Theme().TextStrong, BG: DefaultColor, Bold: true})
}

// Dim returns a dim line.
func Dim(ctx *Context, text string) Line { return L(text, Fg(ctx.Theme().TextDim)) }

// Bullets returns one line per item with a marker.
func Bullets(ctx *Context, items []string, marker string) []Line {
	out := make([]Line, 0, len(items))
	for _, it := range items {
		out = append(out, Line{{Text: marker + " ", Style: Fg(ctx.Theme().Accent)}, {Text: it, Style: Fg(ctx.Theme().Text)}})
	}
	return out
}
