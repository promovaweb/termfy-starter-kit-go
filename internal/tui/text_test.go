// Unit tests of the pure helpers: palette replies, ANSI parsing, text
// fitting and wrapping, and the palette search.
package tui

import (
	"strings"
	"testing"
)

func TestParsePaletteReply(t *testing.T) {
	idx, c, ok := ParsePaletteReply("\x1b]4;12;rgb:7a7a/a6a6/dada\x07")
	if !ok || idx != 12 || *c != (RGB{0x7a, 0xa6, 0xda}) {
		t.Fatalf("got %d %+v %v", idx, c, ok)
	}
	if _, _, ok := ParsePaletteReply("4;1;rgb:ff/00/00"); ok {
		t.Fatal("text without the OSC prefix (a clipboard string) is not a reply")
	}
	if _, _, ok := ParsePaletteReply("\x1b]4;16;rgb:ff/00/00\x1b\\"); ok {
		t.Fatal("only the 16 ANSI slots are read")
	}
}

func TestParseANSIKeepsOnlySlots(t *testing.T) {
	lines := ParseANSI("\x1b[1;34mblue\x1b[0m \x1b[38;2;1;2;3mrgb\x1b[0m \x1b[38;5;9mbright\x1b[0m", Plain())
	if len(lines) != 1 || lines[0].String() != "blue rgb bright" {
		t.Fatalf("text changed: %q", lines[0].String())
	}
	for _, seg := range lines[0] {
		switch seg.Text {
		case "blue":
			if seg.Style.FG != ANSIBlue || !seg.Style.Bold {
				t.Fatalf("blue: %+v", seg.Style)
			}
		case "rgb":
			if seg.Style.FG != DefaultColor {
				t.Fatalf("RGB must fall back to the base color: %+v", seg.Style)
			}
		case "bright":
			if seg.Style.FG != ANSIBrightRed {
				t.Fatalf("256-color index under 16 maps to the slot: %+v", seg.Style)
			}
		}
	}
}

func TestFitAndWrap(t *testing.T) {
	if got := FitText("abcdefghij", 6, false); got != "abcde…" {
		t.Fatalf("end ellipsis: %q", got)
	}
	if got := FitText("/home/user/file.json", 12, true); TextWidth(got) != 12 || !strings.HasSuffix(got, ".json") || !strings.Contains(got, "…") {
		t.Fatalf("middle ellipsis keeps the end: %q", got)
	}
	if TextWidth("界a") != 3 {
		t.Fatal("wide runes take two cells")
	}
	for _, l := range Wrap("one two three four five six", 9) {
		if TextWidth(l) > 9 {
			t.Fatalf("wrapped line too wide: %q", l)
		}
	}
}

func TestWrapWideRuneAtWidthOneTerminates(t *testing.T) {
	got := Wrap("中文", 1)
	if len(got) != 2 || got[0] != "中" || got[1] != "文" {
		t.Fatalf("Wrap wide runes at width 1: got %q", got)
	}
	got2 := Wrap("😀a", 1)
	if len(got2) != 2 || got2[0] != "😀" || got2[1] != "a" {
		t.Fatalf("Wrap emoji at width 1: got %q", got2)
	}
}

func TestMatches(t *testing.T) {
	if !Matches("gtab", "Go to About") || Matches("gtab", "Go to Settings") || !Matches("", "anything") {
		t.Fatal("subsequence search")
	}
}

func TestLayoutBands(t *testing.T) {
	if LayoutFor(79) != LayoutCompact || LayoutFor(80) != LayoutMedium || LayoutFor(120) != LayoutWide {
		t.Fatal("bands are compact < 80 <= medium < 120 <= wide")
	}
}
