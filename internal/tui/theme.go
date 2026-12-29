// Theme of the TUI: every role points at a slot of the terminal's 16-color
// ANSI palette or at the terminal's default foreground and background.
//
// There is no RGB color in this file or anywhere in the TUI. The terminal
// paints each slot with its own theme, so changing the terminal theme changes
// the TUI at once and transparency keeps working. When the terminal answers
// the palette query (OSC 4 for the 16 slots, OSC 10 and OSC 11 for the
// defaults) within 300 ms, ChooseTerminalSlots uses the reported colors only
// to decide which slot fills each role (readable dim text, selection shade,
// accents with contrast, key bar text). Without an answer the defaults hold.
package tui

import (
	"image/color"
	"math"
	"strconv"
	"strings"
)

// ANSI slot numbers by name.
const (
	ANSIBlack Color = iota
	ANSIRed
	ANSIGreen
	ANSIYellow
	ANSIBlue
	ANSIMagenta
	ANSICyan
	ANSIWhite
	ANSIBrightBlack
	ANSIBrightRed
	ANSIBrightGreen
	ANSIBrightYellow
	ANSIBrightBlue
	ANSIBrightMagenta
	ANSIBrightCyan
	ANSIBrightWhite
)

// Theme holds the semantic roles of the TUI, all palette references.
type Theme struct {
	Name            string
	Background      Color
	Surface         Color
	SurfaceHigh     Color
	FormBackground  Color
	FormText        Color
	Border          Color
	BorderActive    Color
	Text            Color
	TextDim         Color
	TextStrong      Color
	Accent          Color
	AccentSecondary Color
	OK              Color
	Warn            Color
	Error           Color
	BarBackground   Color
	BarText         Color
	KeyBackground   Color
	KeyText         Color
}

// TerminalSlots says which slot fills each role. DefaultColor stands for the
// terminal default ("bg" or "fg" in the Bun kit).
type TerminalSlots struct {
	SurfaceHigh     Color
	Border          Color
	TextDim         Color
	Accent          Color
	AccentSecondary Color
	OK              Color
	Warn            Color
	Error           Color
	KeyText         Color
}

// DefaultTerminalSlots are the slots used when the terminal does not report
// its colors. They are the brand of the binary in the terminal theme:
// `termfy-brand` changes Accent to another ANSI slot, never to a fixed color.
var DefaultTerminalSlots = TerminalSlots{
	SurfaceHigh:     DefaultColor,
	Border:          ANSIBrightBlack,
	TextDim:         ANSIBrightBlack,
	Accent:          ANSIBlue,
	AccentSecondary: ANSIMagenta,
	OK:              ANSIGreen,
	Warn:            ANSIYellow,
	Error:           ANSIRed,
	KeyText:         DefaultColor,
}

// RGB is a color reported by the terminal, used only to measure contrast.
type RGB [3]uint8

// TerminalColors is what the terminal answered to the palette query.
// A nil entry means no answer for that slot.
type TerminalColors struct {
	Foreground *RGB
	Background *RGB
	Palette    [16]*RGB
}

// Complete reports whether both defaults and all 16 slots arrived.
func (t TerminalColors) Complete() bool {
	if t.Foreground == nil || t.Background == nil {
		return false
	}
	for _, c := range t.Palette {
		if c == nil {
			return false
		}
	}
	return true
}

// FromColor converts a color reported by Bubble Tea into an RGB value.
func FromColor(c color.Color) *RGB {
	if c == nil {
		return nil
	}
	r, g, b, _ := c.RGBA()
	return &RGB{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)}
}

// ParseXColor parses the forms terminals use in OSC answers:
// `rgb:rrrr/gggg/bbbb` (1 to 4 hex digits per channel) and `#rrggbb`.
func ParseXColor(s string) *RGB {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "rgb:") {
		parts := strings.Split(s[4:], "/")
		if len(parts) != 3 {
			return nil
		}
		var out RGB
		for i, p := range parts {
			if len(p) == 0 || len(p) > 4 {
				return nil
			}
			v, err := strconv.ParseUint(p, 16, 16)
			if err != nil {
				return nil
			}
			maxV := uint64(1)<<(4*len(p)) - 1
			out[i] = uint8(v * 255 / maxV)
		}
		return &out
	}
	if strings.HasPrefix(s, "#") && len(s) == 7 {
		v, err := strconv.ParseUint(s[1:], 16, 32)
		if err != nil {
			return nil
		}
		return &RGB{uint8(v >> 16), uint8(v >> 8), uint8(v)}
	}
	return nil
}

// ParsePaletteReply reads one OSC 4 answer (`ESC ] 4 ; N ; rgb:… BEL`) and
// returns the slot and its color. ok is false for anything else.
func ParsePaletteReply(s string) (slot int, rgb *RGB, ok bool) {
	if !strings.HasPrefix(s, "\x1b]") {
		return 0, nil, false
	}
	s = s[2:]
	s = strings.TrimSuffix(strings.TrimSuffix(s, "\x07"), "\x1b\\")
	if !strings.HasPrefix(s, "4;") {
		return 0, nil, false
	}
	parts := strings.SplitN(s[2:], ";", 2)
	if len(parts) != 2 {
		return 0, nil, false
	}
	n, err := strconv.Atoi(parts[0])
	if err != nil || n < 0 || n > 15 {
		return 0, nil, false
	}
	c := ParseXColor(parts[1])
	if c == nil {
		return 0, nil, false
	}
	return n, c, true
}

// PaletteQuery is the escape sequence that asks the terminal for the 16
// palette slots (OSC 4). OSC 10 and 11 are asked through Bubble Tea.
func PaletteQuery() string {
	var b strings.Builder
	for i := 0; i < 16; i++ {
		b.WriteString("\x1b]4;")
		b.WriteString(strconv.Itoa(i))
		b.WriteString(";?\x07")
	}
	return b.String()
}

func luminance(c RGB) float64 {
	ch := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c[0]) + 0.7152*ch(c[1]) + 0.0722*ch(c[2])
}

// Contrast returns the WCAG contrast ratio between two colors, from 1 to 21.
func Contrast(a, b RGB) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// ChooseTerminalSlots picks the slot for each role from the reported colors.
// An incomplete answer keeps the defaults: contrast cannot be checked for
// slots whose colors are unknown.
func ChooseTerminalSlots(colors *TerminalColors) TerminalSlots {
	slots := DefaultTerminalSlots
	if colors == nil || !colors.Complete() {
		return slots
	}
	bg, fg := *colors.Background, *colors.Foreground
	slot := func(i Color) RGB { return *colors.Palette[i] }
	vsBg := func(i Color) float64 { return Contrast(slot(i), bg) }

	// Dim text: the first gray readable on the background but quieter than
	// the foreground. Some themes paint bright black equal to the background.
	fgContrast := Contrast(fg, bg)
	slots.TextDim = DefaultColor
	for _, i := range []Color{ANSIBrightBlack, ANSIWhite} {
		if vsBg(i) >= 2.2 && vsBg(i) < fgContrast {
			slots.TextDim = i
			break
		}
	}

	// Borders may be fainter than dim text, but never invisible.
	slots.Border = ANSIWhite
	for _, i := range []Color{ANSIBrightBlack, ANSIBlack, ANSIWhite} {
		if vsBg(i) >= 1.35 {
			slots.Border = i
			break
		}
	}

	// Selection shade: close to the background, foreground readable on it.
	slots.SurfaceHigh = DefaultColor
	for _, i := range []Color{ANSIBlack, ANSIBrightBlack} {
		c := Contrast(slot(i), bg)
		if c >= 1.08 && c <= 2.6 && Contrast(fg, slot(i)) >= 4 {
			slots.SurfaceHigh = i
			break
		}
	}

	// Accents keep their slot, switching between the normal and the bright
	// variant (index ± 8) when the configured one almost disappears.
	readable := func(configured Color) Color {
		other := configured + 8
		if configured >= 8 {
			other = configured - 8
		}
		if vsBg(configured) >= 2.5 || vsBg(other) <= vsBg(configured) {
			return configured
		}
		return other
	}
	slots.Accent = readable(DefaultTerminalSlots.Accent)
	slots.AccentSecondary = readable(DefaultTerminalSlots.AccentSecondary)
	slots.OK = readable(DefaultTerminalSlots.OK)
	slots.Warn = readable(DefaultTerminalSlots.Warn)
	slots.Error = readable(DefaultTerminalSlots.Error)

	// Key bar text: the candidate with the most contrast over the accent.
	accent := slot(slots.Accent)
	best, bestC := DefaultColor, Contrast(fg, accent)
	for _, cand := range []Color{ANSIBlack, ANSIBrightWhite} {
		if c := Contrast(slot(cand), accent); c > bestC {
			best, bestC = cand, c
		}
	}
	slots.KeyText = best
	return slots
}

// TerminalTheme builds the theme from the chosen slots. nil colors give the
// default mapping.
func TerminalTheme(colors *TerminalColors) Theme {
	s := ChooseTerminalSlots(colors)
	form, formText := s.SurfaceHigh, DefaultColor
	if s.SurfaceHigh == DefaultColor {
		form, formText = ANSIBlack, ANSIBrightWhite
	}
	return Theme{
		Name:            "terminal",
		Background:      DefaultColor,
		Surface:         DefaultColor,
		SurfaceHigh:     s.SurfaceHigh,
		FormBackground:  form,
		FormText:        formText,
		Border:          s.Border,
		BorderActive:    s.Accent,
		Text:            DefaultColor,
		TextDim:         s.TextDim,
		TextStrong:      DefaultColor,
		Accent:          s.Accent,
		AccentSecondary: s.AccentSecondary,
		OK:              s.OK,
		Warn:            s.Warn,
		Error:           s.Error,
		BarBackground:   DefaultColor,
		BarText:         s.TextDim,
		KeyBackground:   s.Accent,
		KeyText:         s.KeyText,
	}
}

// ToneColor returns the color of a notification tone.
func (t Theme) ToneColor(tone NotifyTone) Color {
	switch tone {
	case ToneOK:
		return t.OK
	case ToneWarn:
		return t.Warn
	case ToneError:
		return t.Error
	}
	return t.Accent
}

// Glyphs used by the screens; all take one cell.
var Glyphs = struct{ Bullet, Arrow, OK, Warn, Error, Separator, Block, Select string }{
	Bullet: "•", Arrow: "→", OK: "✓", Warn: "!", Error: "✗", Separator: "│", Block: "▌", Select: "›",
}
