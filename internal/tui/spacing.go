// Spacing tokens of the TUI, in terminal cells, by width class.
package tui

// Spacing holds the margins, paddings and gaps of one width class.
type Spacing struct {
	PageX, PageY       int
	CardPadX, CardPadY int
	GapX, GapY         int
	TabGap, LabelGap   int
}

var (
	roomySpacing   = Spacing{PageX: 3, PageY: 1, CardPadX: 2, CardPadY: 1, GapX: 4, GapY: 1, TabGap: 4, LabelGap: 3}
	compactSpacing = Spacing{PageX: 1, PageY: 0, CardPadX: 1, CardPadY: 0, GapX: 1, GapY: 0, TabGap: 2, LabelGap: 2}
)

// SpacingFor returns the tokens of a width class.
func SpacingFor(l Layout) Spacing {
	if l == LayoutCompact {
		return compactSpacing
	}
	return roomySpacing
}

// Control spacing for inline controls and modal content.
const (
	ControlGap = 2
	ModalPadX  = 2
	ModalPadY  = 1
)

// LayoutFor returns the width class of a terminal width.
func LayoutFor(width int) Layout {
	switch {
	case width >= 120:
		return LayoutWide
	case width >= 80:
		return LayoutMedium
	}
	return LayoutCompact
}
