// Text helpers of the TUI: styled lines, cell width, truncation with an
// ellipsis, word wrapping and the parser that turns ANSI-styled text (the
// Markdown rendered by glamour) back into styled segments for the canvas.
package tui

import (
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
)

// Seg is a run of text in one style.
type Seg struct {
	Text  string
	Style Style
}

// Line is a sequence of styled segments drawn on one row.
type Line []Seg

// L builds a one-segment line.
func L(text string, st Style) Line { return Line{{Text: text, Style: st}} }

// Width returns the cell width of the line.
func (l Line) Width() int {
	w := 0
	for _, s := range l {
		w += TextWidth(s.Text)
	}
	return w
}

// String returns the text of the line without styles.
func (l Line) String() string {
	var b strings.Builder
	for _, s := range l {
		b.WriteString(s.Text)
	}
	return b.String()
}

// TextWidth returns the number of terminal cells s takes.
func TextWidth(s string) int { return lipgloss.Width(s) }

// FitText cuts s to at most max cells. It keeps the start and ends with "…",
// or, with middle, keeps the start and the end around a "…" (paths and URLs
// keep their suffix).
func FitText(s string, maxW int, middle bool) string {
	if maxW <= 0 {
		return ""
	}
	if TextWidth(s) <= maxW {
		return s
	}
	if maxW == 1 {
		return "…"
	}
	runes := []rune(s)
	if !middle {
		return takeCells(runes, maxW-1) + "…"
	}
	right := (maxW - 1) / 2
	left := maxW - 1 - right
	head := takeCells(runes, left)
	// Take the tail from the end.
	tail := []rune{}
	used := 0
	for i := len(runes) - 1; i >= 0; i-- {
		w := TextWidth(string(runes[i]))
		if used+w > right {
			break
		}
		tail = append([]rune{runes[i]}, tail...)
		used += w
	}
	return head + "…" + string(tail)
}

func takeCells(runes []rune, n int) string {
	used := 0
	var b strings.Builder
	for _, r := range runes {
		w := TextWidth(string(r))
		if used+w > n {
			break
		}
		b.WriteRune(r)
		used += w
	}
	return b.String()
}

// Wrap breaks s into lines of at most width cells, at spaces when possible.
// Existing newlines are kept; a word longer than the width is split.
func Wrap(s string, width int) []string {
	if width <= 0 {
		return nil
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range words {
			for TextWidth(word) > width {
				if line != "" {
					out = append(out, line)
					line = ""
				}
				runes := []rune(word)
				head := takeCells(runes, width)
				if head == "" && len(runes) > 0 {
					head = string(runes[0])
				}
				out = append(out, head)
				word = string(runes[len([]rune(head)):])
			}
			if word == "" {
				continue
			}
			switch {
			case line == "":
				line = word
			case TextWidth(line)+1+TextWidth(word) <= width:
				line += " " + word
			default:
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// ParseANSI converts text with SGR escape sequences into styled lines.
// Only palette colors survive: 30-37, 90-97, 40-47, 100-107 and the
// 256-color forms with an index below 16. Any other color (an index of 16 or
// more, or RGB) falls back to the base color, so a rendered document can never
// bring a fixed color into the TUI. OSC 8 hyperlinks become Style.Link.
func ParseANSI(s string, base Style) []Line {
	var lines []Line
	cur := Line{}
	st := base
	var text strings.Builder
	flush := func() {
		if text.Len() > 0 {
			cur = append(cur, Seg{Text: text.String(), Style: st})
			text.Reset()
		}
	}
	for i := 0; i < len(s); {
		ch := s[i]
		switch {
		case ch == '\n':
			flush()
			lines = append(lines, cur)
			cur = Line{}
			i++
		case ch == 0x1b && i+1 < len(s) && s[i+1] == '[':
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j >= len(s) {
				i = len(s)
				break
			}
			if s[j] == 'm' {
				flush()
				st = applySGR(st, base, s[i+2:j])
			}
			i = j + 1
		case ch == 0x1b && i+1 < len(s) && s[i+1] == ']':
			// OSC: read until BEL or ST.
			j := i + 2
			end := -1
			for j < len(s) {
				if s[j] == 0x07 {
					end = j
					j++
					break
				}
				if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
					end = j
					j += 2
					break
				}
				j++
			}
			if end > 0 {
				body := s[i+2 : end]
				if strings.HasPrefix(body, "8;") {
					flush()
					parts := strings.SplitN(body, ";", 3)
					if len(parts) == 3 {
						st.Link = parts[2]
					}
				}
			}
			i = j
		case ch == 0x1b:
			i += 2
		default:
			text.WriteByte(ch)
			i++
		}
	}
	flush()
	lines = append(lines, cur)
	return lines
}

func applySGR(st, base Style, params string) Style {
	if params == "" {
		params = "0"
	}
	codes := strings.Split(params, ";")
	for k := 0; k < len(codes); k++ {
		n, err := strconv.Atoi(codes[k])
		if err != nil {
			continue
		}
		switch {
		case n == 0:
			link := st.Link
			st = base
			st.Link = link
		case n == 1:
			st.Bold = true
		case n == 2:
			st.Faint = true
		case n == 3:
			st.Italic = true
		case n == 4:
			st.Underline = true
		case n == 7:
			st.Reverse = true
		case n == 22:
			st.Bold, st.Faint = false, false
		case n == 23:
			st.Italic = false
		case n == 24:
			st.Underline = false
		case n == 27:
			st.Reverse = false
		case n >= 30 && n <= 37:
			st.FG = Color(n - 30)
		case n >= 90 && n <= 97:
			st.FG = Color(n - 90 + 8)
		case n == 39:
			st.FG = base.FG
		case n >= 40 && n <= 47:
			st.BG = Color(n - 40)
		case n >= 100 && n <= 107:
			st.BG = Color(n - 100 + 8)
		case n == 49:
			st.BG = base.BG
		case n == 38 || n == 48:
			target := &st.FG
			fallback := base.FG
			if n == 48 {
				target, fallback = &st.BG, base.BG
			}
			if k+2 < len(codes) && codes[k+1] == "5" {
				idx, _ := strconv.Atoi(codes[k+2])
				if idx >= 0 && idx < 16 {
					*target = Color(idx)
				} else {
					*target = fallback
				}
				k += 2
			} else if k+4 < len(codes) && codes[k+1] == "2" {
				*target = fallback
				k += 4
			}
		}
	}
	return st
}
