// Cell canvas of the TUI.
//
// Bubble Tea renders whatever string View returns. The shell does not glue
// styled strings together: it draws every frame into a grid of cells, one
// per terminal column and row, and turns the grid into a string at the end.
// That gives three guarantees the tests rely on:
//
//   - every line of a frame has exactly the terminal width;
//   - text is clipped to the rectangle it was drawn in, so it never lands
//     on a border or leaves its panel;
//   - mouse zones and focus stops are recorded with the same coordinates the
//     text was drawn at, so a click always hits what the person sees.
//
// Overlays (dialogs, palette, help, toasts) are drawn on the same grid after
// the screen, so they cover it cell by cell.
package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// Color is a palette reference: a slot from 0 to 15 of the terminal's ANSI
// palette, or DefaultColor for the terminal's own foreground or background.
// The TUI never holds an RGB value.
type Color int

// DefaultColor is the terminal's default foreground (as FG) or background (as BG).
const DefaultColor Color = -1

// Style is the look of one cell. Colors are palette references only.
type Style struct {
	FG        Color
	BG        Color
	Bold      bool
	Faint     bool
	Italic    bool
	Underline bool
	Reverse   bool
	// Link turns the cell into part of an OSC 8 hyperlink.
	Link string
}

// Plain returns the style of unstyled text in the terminal's default colors.
func Plain() Style { return Style{FG: DefaultColor, BG: DefaultColor} }

// Fg returns a plain style with the given foreground.
func Fg(c Color) Style { return Style{FG: c, BG: DefaultColor} }

// Rect is a rectangle of cells.
type Rect struct{ X, Y, W, H int }

// Contains reports whether the cell (x, y) is inside the rectangle.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H
}

// Inset shrinks the rectangle by dx columns and dy rows on each side.
func (r Rect) Inset(dx, dy int) Rect {
	out := Rect{X: r.X + dx, Y: r.Y + dy, W: r.W - 2*dx, H: r.H - 2*dy}
	if out.W < 0 {
		out.W = 0
	}
	if out.H < 0 {
		out.H = 0
	}
	return out
}

// Intersect returns the part of r that is also inside o.
func (r Rect) Intersect(o Rect) Rect {
	x0, y0 := max(r.X, o.X), max(r.Y, o.Y)
	x1, y1 := min(r.X+r.W, o.X+o.W), min(r.Y+r.H, o.Y+o.H)
	if x1 <= x0 || y1 <= y0 {
		return Rect{X: x0, Y: y0}
	}
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// Cell is one terminal cell. A wide character occupies its cell and marks the
// next one as a continuation.
type Cell struct {
	Ch    string
	Style Style
	cont  bool
}

// Zone is a clickable or hoverable rectangle recorded while drawing.
type Zone struct {
	Rect Rect
	// ID identifies the zone for hover highlighting; empty means no hover.
	ID string
	// Click runs on a left click inside the zone.
	Click func()
	// Wheel runs on a wheel event inside the zone; delta is -1 up, +1 down.
	Wheel func(delta int)
	// Modal marks zones drawn by an open dialog; other zones ignore clicks then.
	Modal bool
}

// FocusStop is one control reachable by Tab, in drawing (visual) order.
type FocusStop struct {
	ID       string
	Rect     Rect
	Activate func()
}

// Canvas is the grid one frame is drawn into.
type Canvas struct {
	W, H  int
	cells [][]Cell
	zones []Zone
	focus []FocusStop
	// clip limits every drawing call; the shell sets it per region.
	clip Rect
}

// NewCanvas returns a blank canvas of w×h cells in the default colors.
func NewCanvas(w, h int) *Canvas {
	w, h = max(w, 0), max(h, 0)
	c := &Canvas{W: w, H: h, clip: Rect{W: w, H: h}}
	c.cells = make([][]Cell, h)
	for y := range c.cells {
		row := make([]Cell, w)
		for x := range row {
			row[x] = Cell{Ch: " ", Style: Plain()}
		}
		c.cells[y] = row
	}
	return c
}

// Clip restricts drawing to r (inside the canvas) and returns the previous clip.
func (c *Canvas) Clip(r Rect) Rect {
	prev := c.clip
	c.clip = r.Intersect(Rect{W: c.W, H: c.H})
	return prev
}

// SetClip restores a clip returned by Clip.
func (c *Canvas) SetClip(r Rect) { c.clip = r }

// CellAt returns the cell at (x, y); out of range returns a blank cell.
func (c *Canvas) CellAt(x, y int) Cell {
	if y < 0 || y >= c.H || x < 0 || x >= c.W {
		return Cell{Ch: " ", Style: Plain()}
	}
	return c.cells[y][x]
}

func (c *Canvas) put(x, y int, ch string, st Style, cont bool) {
	if !c.clip.Contains(x, y) {
		return
	}
	cell := &c.cells[y][x]
	// Overwriting half of a wide character blanks the other half.
	if cell.cont && x > 0 {
		c.cells[y][x-1] = Cell{Ch: " ", Style: c.cells[y][x-1].Style}
	}
	if !cont && x+1 < c.W && c.cells[y][x+1].cont {
		c.cells[y][x+1] = Cell{Ch: " ", Style: c.cells[y][x+1].Style}
	}
	*cell = Cell{Ch: ch, Style: st, cont: cont}
}

// Fill paints every cell of r with a space in style st.
func (c *Canvas) Fill(r Rect, st Style) {
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			c.put(x, y, " ", st, false)
		}
	}
}

// Text draws s at (x, y) using at most maxW cells and returns the cells used.
// Control characters are dropped; wide characters that do not fit are cut.
func (c *Canvas) Text(x, y, maxW int, s string, st Style) int {
	used := 0
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			continue
		}
		ch := string(r)
		w := lipgloss.Width(ch)
		if w == 0 {
			// Combining mark: attach it to the previous cell.
			if used > 0 && c.clip.Contains(x+used-1, y) {
				prev := &c.cells[y][x+used-1]
				if prev.cont && x+used-2 >= 0 {
					prev = &c.cells[y][x+used-2]
				}
				prev.Ch += ch
			}
			continue
		}
		if used+w > maxW {
			break
		}
		c.put(x+used, y, ch, st, false)
		if w == 2 {
			c.put(x+used+1, y, "", st, true)
		}
		used += w
	}
	return used
}

// Line draws a styled line at (x, y) within maxW cells and returns the cells used.
func (c *Canvas) Line(x, y, maxW int, line Line) int {
	used := 0
	for _, seg := range line {
		if used >= maxW {
			break
		}
		used += c.Text(x+used, y, maxW-used, seg.Text, seg.Style)
	}
	return used
}

// Border styles.
var (
	roundedBorder = [6]string{"╭", "╮", "╰", "╯", "─", "│"}
	asciiBorder   = [6]string{"+", "+", "+", "+", "-", "|"}
)

// Box draws a rounded border around r with an optional title inside the top
// edge. The title is clipped so it never covers a corner.
func (c *Canvas) Box(r Rect, border Style, title Line, ascii bool) {
	if r.W < 2 || r.H < 2 {
		return
	}
	b := roundedBorder
	if ascii {
		b = asciiBorder
	}
	c.Text(r.X, r.Y, 1, b[0], border)
	c.Text(r.X+r.W-1, r.Y, 1, b[1], border)
	c.Text(r.X, r.Y+r.H-1, 1, b[2], border)
	c.Text(r.X+r.W-1, r.Y+r.H-1, 1, b[3], border)
	for x := r.X + 1; x < r.X+r.W-1; x++ {
		c.Text(x, r.Y, 1, b[4], border)
		c.Text(x, r.Y+r.H-1, 1, b[4], border)
	}
	for y := r.Y + 1; y < r.Y+r.H-1; y++ {
		c.Text(r.X, y, 1, b[5], border)
		c.Text(r.X+r.W-1, y, 1, b[5], border)
	}
	if len(title) > 0 && r.W > 6 {
		c.Line(r.X+2, r.Y, r.W-4, title)
	}
}

// Zone records a mouse zone; it is clipped to the current clip.
func (c *Canvas) Zone(z Zone) {
	z.Rect = z.Rect.Intersect(c.clip)
	if z.Rect.W <= 0 || z.Rect.H <= 0 {
		return
	}
	c.zones = append(c.zones, z)
}

// Focusable records a Tab stop in visual order.
func (c *Canvas) Focusable(stop FocusStop) {
	c.focus = append(c.focus, stop)
}

// Zones returns the mouse zones recorded in drawing order.
func (c *Canvas) Zones() []Zone { return c.zones }

// FocusStops returns the Tab stops recorded in drawing order.
func (c *Canvas) FocusStops() []FocusStop { return c.focus }

// PlainLines returns the frame as text without styles, one string per row.
func (c *Canvas) PlainLines() []string {
	out := make([]string, c.H)
	for y, row := range c.cells {
		var b strings.Builder
		for _, cell := range row {
			if cell.cont {
				continue
			}
			b.WriteString(cell.Ch)
		}
		out[y] = b.String()
	}
	return out
}

// Render returns the frame with ANSI styles, rows joined by newlines.
func (c *Canvas) Render() string {
	var b strings.Builder
	for y, row := range c.cells {
		if y > 0 {
			b.WriteByte('\n')
		}
		var run strings.Builder
		var runStyle Style
		flush := func() {
			if run.Len() == 0 {
				return
			}
			b.WriteString(renderRun(run.String(), runStyle))
			run.Reset()
		}
		for x, cell := range row {
			if cell.cont {
				continue
			}
			if x == 0 || cell.Style != runStyle {
				flush()
				runStyle = cell.Style
			}
			run.WriteString(cell.Ch)
		}
		flush()
	}
	return b.String()
}

// lipglossColor maps a palette reference to a lipgloss color.
func lipglossColor(c Color) any {
	if c < 0 || c > 15 {
		return nil
	}
	return lipgloss.Color(itoa(int(c)))
}

func renderRun(text string, st Style) string {
	if st == Plain() {
		return text
	}
	s := lipgloss.NewStyle()
	if col := lipglossColor(st.FG); col != nil {
		s = s.Foreground(lipgloss.Color(itoa(int(st.FG))))
	}
	if col := lipglossColor(st.BG); col != nil {
		s = s.Background(lipgloss.Color(itoa(int(st.BG))))
	}
	s = s.Bold(st.Bold).Faint(st.Faint).Italic(st.Italic).Underline(st.Underline).Reverse(st.Reverse)
	if st.Link != "" {
		s = s.Hyperlink(st.Link)
	}
	return s.Render(text)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
