// Markdown rendering for the TUI with glamour.
//
// The style config is built here from the theme, so every color glamour
// emits is a palette slot (`"4"`, `"5"`…), never a 256-color index or RGB.
// Code blocks are not highlighted (chroma brings fixed colors). The ANSI
// output is parsed back into styled lines for the canvas; ParseANSI drops
// any color outside the 16 slots as a second guard.
package tui

import (
	"regexp"
	"strings"

	"charm.land/glamour/v2"
	gansi "charm.land/glamour/v2/ansi"
)

func slotRef(c Color) *string {
	if c < 0 || c > 15 {
		return nil
	}
	s := itoa(int(c))
	return &s
}

func boolRef(b bool) *bool    { return &b }
func uintRef(u uint) *uint    { return &u }
func strRef(s string) *string { return &s }

// MarkdownStyle returns the glamour style config of the theme.
func MarkdownStyle(t Theme, ascii bool) gansi.StyleConfig {
	bullet, rule, quote := "• ", "──────", "│ "
	if ascii {
		bullet, rule, quote = "* ", "------", "| "
	}
	heading := gansi.StylePrimitive{Color: slotRef(t.Accent), Bold: boolRef(true)}
	return gansi.StyleConfig{
		Document:              gansi.StyleBlock{Margin: uintRef(0)},
		BlockQuote:            gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{Color: slotRef(t.TextDim)}, Indent: uintRef(1), IndentToken: strRef(quote)},
		Paragraph:             gansi.StyleBlock{},
		List:                  gansi.StyleList{LevelIndent: 2},
		Heading:               gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{BlockSuffix: "\n", Color: slotRef(t.Accent), Bold: boolRef(true)}},
		H1:                    gansi.StyleBlock{StylePrimitive: heading},
		H2:                    gansi.StyleBlock{StylePrimitive: heading},
		H3:                    gansi.StyleBlock{StylePrimitive: heading},
		H4:                    gansi.StyleBlock{StylePrimitive: heading},
		H5:                    gansi.StyleBlock{StylePrimitive: heading},
		H6:                    gansi.StyleBlock{StylePrimitive: heading},
		Strikethrough:         gansi.StylePrimitive{CrossedOut: boolRef(true)},
		Emph:                  gansi.StylePrimitive{Italic: boolRef(true)},
		Strong:                gansi.StylePrimitive{Bold: boolRef(true)},
		HorizontalRule:        gansi.StylePrimitive{Color: slotRef(t.Border), Format: "\n" + rule + "\n"},
		Item:                  gansi.StylePrimitive{BlockPrefix: bullet},
		Enumeration:           gansi.StylePrimitive{BlockPrefix: ". "},
		Task:                  gansi.StyleTask{Ticked: "[x] ", Unticked: "[ ] "},
		Link:                  gansi.StylePrimitive{Color: slotRef(t.AccentSecondary), Underline: boolRef(true)},
		LinkText:              gansi.StylePrimitive{Color: slotRef(t.AccentSecondary), Bold: boolRef(true)},
		Image:                 gansi.StylePrimitive{Color: slotRef(t.AccentSecondary), Underline: boolRef(true)},
		ImageText:             gansi.StylePrimitive{Color: slotRef(t.TextDim), Format: "Image: {{.text}} →"},
		Code:                  gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{Color: slotRef(t.Accent)}},
		CodeBlock:             gansi.StyleCodeBlock{StyleBlock: gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{Color: slotRef(t.TextDim)}, Margin: uintRef(2)}},
		Table:                 gansi.StyleTable{},
		DefinitionDescription: gansi.StylePrimitive{BlockPrefix: "\n  "},
	}
}

// RenderMarkdown renders Markdown wrapped at width cells into styled lines.
// Leading and trailing blank lines are removed.
func RenderMarkdown(source string, width int, t Theme, ascii bool) ([]Line, error) {
	// Two columns stay free for the hanging indent of list items.
	r, err := glamour.NewTermRenderer(glamour.WithStyles(MarkdownStyle(t, ascii)), glamour.WithWordWrap(max(10, width-2)))
	if err != nil {
		return nil, err
	}
	out, err := r.Render(source)
	if err != nil {
		return nil, err
	}
	lines := hangIndent(ParseANSI(strings.TrimRight(out, "\n "), Plain()))
	for len(lines) > 0 && strings.TrimSpace(lines[0].String()) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1].String()) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines, nil
}

var listItem = regexp.MustCompile(`^(\s*)(• |\* |\d+\. )`)

// hangIndent aligns the wrapped lines of a list item under its text, after
// the bullet, instead of under the bullet.
func hangIndent(lines []Line) []Line {
	indent := -1
	for i, l := range lines {
		text := l.String()
		if strings.TrimSpace(text) == "" {
			indent = -1
			continue
		}
		if m := listItem.FindStringSubmatch(text); m != nil {
			indent = TextWidth(m[0])
			continue
		}
		if indent < 0 {
			continue
		}
		lead := TextWidth(text) - TextWidth(strings.TrimLeft(text, " "))
		if lead < indent {
			lines[i] = append(Line{{Text: strings.Repeat(" ", indent-lead), Style: Plain()}}, l...)
		}
	}
	return lines
}
