// Shell tests: reference frames of every tab in the four reference sizes,
// exact line widths, Tab focus in both directions, every dialog accepted and
// cancelled, the command palette, mouse paths equal to key paths, light and
// dark terminal palettes, late async results and the exit keys.
package tui_test

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui/screens"
)

// versionText matches a printed version and the padding that follows it.
var versionText = regexp.MustCompile(`v\d+\.\d+\.\d+ *`)

// anyVersion hides the version so a release does not invalidate the frames.
func anyVersion(frame string) string {
	return versionText.ReplaceAllString(frame, "vX ")
}

var update = flag.Bool("update", false, "rewrite the reference frames in testdata/frames")

var sizes = [][2]int{{60, 16}, {80, 24}, {120, 32}, {200, 60}}

const secretValue = "s3cr3t-Value-42"

// seedVault stores one credential so the Credentials tab has a row.
func seedVault(t *testing.T) {
	t.Helper()
	if err := config.SetCredential("demo.token", secretValue); err != nil {
		t.Fatal(err)
	}
}

var vaultFile = regexp.MustCompile(`[/…][^\s│]*\.json`)

// normalize hides the temporary vault path, which changes on every run.
func normalize(lines []string) string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = vaultFile.ReplaceAllStringFunc(l, func(m string) string {
			w := tui.TextWidth(m)
			p := "<vault>/credentials.json"
			if len(p) >= w {
				return p[:w]
			}
			return p + strings.Repeat(" ", w-len(p))
		})
	}
	return strings.Join(out, "\n") + "\n"
}

func TestReferenceFrames(t *testing.T) {
	setupHome(t)
	seedVault(t)
	for _, tab := range []string{"overview", "settings", "credentials", "docs", "about", "server", "access"} {
		for _, size := range sizes {
			w, h := size[0], size[1]
			name := tab + "-" + strconv.Itoa(w) + "x" + strconv.Itoa(h)
			t.Run(name, func(t *testing.T) {
				hs := newHarness(t, w, h, harnessOptions{tab: tab})
				hs.checkGeometry(w, h)
				hs.mustNotContain(secretValue)
				m := app.GetManifest()
				if m.Bin != "termfy" || m.Title != "Termfy" {
					return
				}
				got := normalize(hs.lines())
				path := filepath.Join("testdata", "frames", name+".txt")
				if *update {
					if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
						t.Fatal(err)
					}
					return
				}
				want, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("missing reference frame %s; run go test ./internal/tui -update", path)
				}
				if anyVersion(string(want)) != anyVersion(got) {
					t.Fatalf("frame %s differs from the reference\n--- want\n%s--- got\n%s", name, want, got)
				}
			})
		}
	}
}

func TestTooSmall(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 59, 16, harnessOptions{})
	hs.mustContain("Terminal too small: 59×16, needs 60×16.")
	hs.checkGeometry(59, 16)
	hs.key("q")
	if !hs.quit {
		t.Fatal("q must quit on a small terminal")
	}
	hs = newHarness(t, 80, 15, harnessOptions{})
	hs.mustContain("Terminal too small: 80×15")
	hs.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	hs.mustNotContain("Terminal too small")
	hs.mustContain("Environment")
}

// extraScreen is a tab added by a project created from the kit.
type extraScreen struct{ tui.Screen }

func (extraScreen) ID() string    { return "notes" }
func (extraScreen) Title() string { return "Notes" }

// TestExtraTabKeepsTabsApart adds an eighth tab at 80 columns.
func TestExtraTabKeepsTabsApart(t *testing.T) {
	setupHome(t)
	list := screens.All(testDeps())
	list = append(list, extraScreen{list[0]})
	hs := newHarness(t, 80, 24, harnessOptions{screens: list})
	hs.mustContain("1Overview 2Settings", "7Access 8Notes")
	hs.checkGeometry(80, 24)
}

func TestTabFocusBothDirections(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 80, 24, harnessOptions{})
	ring := hs.m.FocusRing()
	if len(ring) < 8 {
		t.Fatalf("focus ring too short: %v", ring)
	}
	tabs := len(screens.All(testDeps()))
	if ring[0] != "tab:overview" || !strings.HasPrefix(ring[tabs-1], "tab:") || strings.HasPrefix(ring[tabs], "tab:") || ring[len(ring)-1] != "bar:palette" {
		t.Fatalf("ring is not in visual order (menu, content, footer): %v", ring)
	}
	seen := []string{}
	for range ring {
		hs.key("tab")
		seen = append(seen, hs.m.FocusID())
	}
	if strings.Join(seen, ",") != strings.Join(ring, ",") {
		t.Fatalf("Tab order\n got %v\nwant %v", seen, ring)
	}
	hs.key("tab")
	if hs.m.FocusID() != ring[0] {
		t.Fatalf("Tab after the last stop must wrap to the first, got %q", hs.m.FocusID())
	}
	back := []string{}
	for range ring {
		hs.key("shift+tab")
		back = append(back, hs.m.FocusID())
	}
	if back[0] != ring[len(ring)-1] || back[len(back)-1] != ring[0] {
		t.Fatalf("Shift+Tab must walk backwards and wrap: %v", back)
	}
	// Enter on a focused tab opens it.
	for hs.m.FocusID() != "tab:docs" {
		hs.key("tab")
	}
	hs.key("enter")
	hs.mustContain("Topics")
	// Enter on a focused button runs it.
	hs.key("1")
	for hs.m.FocusID() != "overview.copy" {
		hs.key("tab")
	}
	hs.key("enter")
	if len(hs.clipboard) != 1 || !strings.Contains(hs.clipboard[0], `"args": ["mcp"]`) {
		t.Fatalf("Enter on the copy button must copy the MCP config, got %v", hs.clipboard)
	}
}

func TestDialogTrapsAndReturnsFocus(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 80, 24, harnessOptions{tab: "credentials"})
	hs.key("tab", "tab")
	before := hs.m.FocusID()
	hs.key("a")
	if !hs.m.ModalOpen() {
		t.Fatal("a must open the add dialog")
	}
	hs.key("tab", "tab", "tab", "tab")
	if !hs.m.ModalOpen() || hs.m.FocusID() != before {
		t.Fatal("Tab must stay inside the dialog")
	}
	hs.key("esc")
	if hs.m.ModalOpen() || hs.m.FocusID() != before {
		t.Fatalf("closing the dialog must give the focus back to %q, got %q", before, hs.m.FocusID())
	}
}

func TestConfirmAcceptAndCancel(t *testing.T) {
	setupHome(t)
	seedVault(t)
	hs := newHarness(t, 80, 24, harnessOptions{tab: "credentials"})
	hs.mustContain("demo.token")
	hs.key("d")
	hs.mustContain("Remove credential", "Remove demo.token?", "y Remove", "Esc Cancel")
	hs.key("esc")
	if names, _ := config.ListCredentials(); len(names) != 1 {
		t.Fatal("Esc must not remove")
	}
	hs.key("d", "n")
	if names, _ := config.ListCredentials(); len(names) != 1 {
		t.Fatal("n must not remove")
	}
	// A click outside the dialog cancels.
	hs.key("d")
	hs.click(0, 23)
	if hs.m.ModalOpen() {
		t.Fatal("a click outside must close the dialog")
	}
	if names, _ := config.ListCredentials(); len(names) != 1 {
		t.Fatal("a click outside must not remove")
	}
	hs.key("d")
	hs.clickText("y Remove")
	if names, _ := config.ListCredentials(); len(names) != 0 {
		t.Fatalf("clicking Remove must remove, still %v", names)
	}
	hs.mustContain("Credential removed", "No credentials")
}

func TestPromptValidationAndSecret(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 80, 24, harnessOptions{tab: "credentials"})
	hs.mustContain("No credentials", "a add")
	hs.clickText("a add")
	hs.mustContain("Add credential", "Name")
	hs.typeText("bad name!")
	hs.key("enter")
	if !hs.m.ModalOpen() {
		t.Fatal("an invalid name must keep the dialog open")
	}
	hs.key("ctrl+u")
	hs.typeText("ci.token")
	hs.key("enter")
	hs.mustContain("Set ci.token", "Secret value")
	hs.typeText(secretValue)
	hs.mustNotContain(secretValue)
	hs.mustContain(strings.Repeat("•", len(secretValue)))
	hs.key("enter")
	if v, err := config.GetCredential("ci.token"); err != nil || v != secretValue {
		t.Fatalf("credential not saved: %q %v", v, err)
	}
	hs.mustContain("ci.token", "Credential saved")
	hs.mustNotContain(secretValue)
	// Esc cancels without saving.
	hs.key("e")
	hs.typeText("other")
	hs.key("esc")
	if v, _ := config.GetCredential("ci.token"); v != secretValue {
		t.Fatal("Esc must not save")
	}
	// Paste goes into the field.
	hs.key("e")
	hs.send(tea.PasteMsg{Content: "pasted-value"})
	hs.mustNotContain("pasted-value")
	hs.key("enter")
	if v, _ := config.GetCredential("ci.token"); v != "pasted-value" {
		t.Fatalf("paste not saved, got %q", v)
	}
}

func TestChooseAcceptAndCancel(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 80, 24, harnessOptions{tab: "settings"})
	for !strings.Contains(hs.text(), "› tui.icons") {
		hs.key("j")
	}
	hs.key("enter")
	hs.mustContain("tui.icons", "↑↓ move")
	hs.key("esc")
	if v, _ := readSetting(t, "tui.icons"); v != "auto" {
		t.Fatalf("Esc must keep the value, got %v", v)
	}
	hs.key("e", "end", "enter")
	if v, _ := readSetting(t, "tui.icons"); v != "ascii" {
		t.Fatalf("choose must save, got %v", v)
	}
	hs.mustContain("Applies the next time the TUI opens")
	// Reset asks for confirmation.
	hs.key("x")
	hs.mustContain("Restore tui.icons to its default?")
	hs.key("y")
	if v, _ := readSetting(t, "tui.icons"); v != "auto" {
		t.Fatalf("reset must restore the default, got %v", v)
	}
	// A boolean toggles; a click on the selected row does what Enter does.
	for !strings.Contains(hs.text(), "› tui.mouse") {
		hs.key("j")
	}
	hs.clickText("› tui.mouse")
	if v, _ := readSetting(t, "tui.mouse"); v != false {
		t.Fatalf("click on the selected row must toggle, got %v", v)
	}
}

func readSetting(t *testing.T, key string) (any, bool) {
	t.Helper()
	s, err := config.ReadSettings()
	if err != nil {
		t.Fatal(err)
	}
	return config.GetPath(s, key)
}

// secretScreen opens the one-time secret dialog, as a derived screen would.
type secretScreen struct {
	tui.BaseScreen
	closed  int
	updates int
}

func (s *secretScreen) ID() string             { return "secret" }
func (s *secretScreen) Title() string          { return "Secret" }
func (s *secretScreen) Icon() tui.IconName     { return tui.IconVault }
func (s *secretScreen) Description() string    { return "Test screen" }
func (s *secretScreen) Mount(ctx *tui.Context) { ctx.Async(func() any { return "loaded" }) }
func (s *secretScreen) Update(*tui.Context, any) {
	s.updates++
}
func (s *secretScreen) Render(ctx *tui.Context, c *tui.Canvas, area tui.Rect) {
	c.Text(area.X, area.Y, area.W, "secret screen", tui.Plain())
}
func (s *secretScreen) Actions() []tui.Action {
	return []tui.Action{{Keys: []string{"s"}, Description: "show token", Run: func(ctx *tui.Context) {
		ctx.Secret(tui.SecretOptions{Title: "Token ci", Message: "API token for CI.", Value: secretValue}, func() { s.closed++ })
	}}}
}

func TestSecretDialog(t *testing.T) {
	setupHome(t)
	sc := &secretScreen{}
	hs := newHarness(t, 80, 24, harnessOptions{screens: []tui.Screen{sc}})
	hs.key("s")
	hs.mustContain("Token ci", "It is not shown again", "c Copy", "v Show", "Esc Close")
	hs.mustNotContain(secretValue)
	hs.key("v")
	hs.mustContain(secretValue, "v Hide")
	hs.key("c")
	if len(hs.clipboard) != 1 || hs.clipboard[0] != secretValue {
		t.Fatalf("c must send the value through OSC 52, got %v", hs.clipboard)
	}
	hs.mustContain("Sent to the terminal clipboard")
	hs.key("esc")
	hs.mustNotContain(secretValue)
	if sc.closed != 1 {
		t.Fatal("closing must resolve the dialog")
	}
	// Buttons by Tab and Enter, and by click.
	hs.key("s", "tab", "enter")
	hs.mustContain(secretValue)
	hs.clickText("Esc Close")
	hs.mustNotContain(secretValue)
	if sc.closed != 2 {
		t.Fatal("the Close button must resolve the dialog")
	}
}

func TestLateAsyncResultIsDiscarded(t *testing.T) {
	setupHome(t)
	sc := &secretScreen{}
	other := &secretScreen{}
	hs := newHarness(t, 80, 24, harnessOptions{screens: []tui.Screen{sc, otherScreen{other}}})
	base := sc.updates
	hs.hold = true
	hs.key("2") // leave: the load of Other is held
	hs.key("1") // back: a new load of Secret is held
	hs.key("2") // leave again before it lands
	hs.release()
	if sc.updates != base {
		t.Fatalf("a result for a screen that was left must be dropped, got %d updates", sc.updates-base)
	}
}

// otherScreen is a second tab with another id.
type otherScreen struct{ *secretScreen }

func (o otherScreen) ID() string    { return "other" }
func (o otherScreen) Title() string { return "Other" }

func TestPalette(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 80, 24, harnessOptions{})
	hs.key("ctrl+k")
	hs.mustContain("Commands", "Overview: reload", "Go to About")
	hs.typeText("quit")
	hs.mustContain("Quit")
	hs.key("ctrl+u")
	hs.typeText("gtab")
	hs.mustContain("Go to About")
	hs.mustNotContain("Go to Settings")
	hs.key("enter")
	if hs.m.ModalOpen() {
		t.Fatal("Enter must run and close")
	}
	hs.mustContain("Credits")
	hs.key(":")
	hs.mustContain("Commands")
	hs.key("esc")
	if hs.m.ModalOpen() || hs.quit {
		t.Fatal("Esc must close the palette without quitting")
	}
	// The ^K item of the bar opens it; a click on a row runs it.
	hs.clickText("^K commands")
	hs.typeText("set")
	hs.clickText("Go to Settings")
	hs.mustContain("Setting details")
	// An action of another tab switches and runs.
	hs.key("ctrl+k")
	hs.typeText("copy mcp")
	hs.key("enter")
	if len(hs.clipboard) != 1 {
		t.Fatal("the palette must run actions of other tabs")
	}
	hs.mustContain("Environment")
	// Help.
	hs.key("?")
	hs.mustContain("Keys", "Global", "Mouse", "command palette")
	hs.key("esc")
	if hs.m.ModalOpen() {
		t.Fatal("Esc must close the help")
	}
}

func TestClickRunsTheSameAction(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 80, 24, harnessOptions{})
	hs.clickText("c copy MCP config")
	hs.fire()
	hs.key("c")
	hs.fire()
	if len(hs.clipboard) != 2 || hs.clipboard[0] != hs.clipboard[1] {
		t.Fatalf("key and button must copy the same text: %v", hs.clipboard)
	}
	// Bar item.
	hs.clickText("r reload")
	hs.mustContain("Reloaded")
	// Tabs by click, number and wheel over the menu.
	hs.clickText(tabKey(t, "credentials") + " Credentials")
	hs.mustContain("Vault")
	hs.key(tabKey(t, "settings"))
	hs.mustContain("Setting details")
	x, y := hs.find("Menu")
	hs.wheel(x, y, 1)
	hs.mustContain("No credentials")
	hs.wheel(x, y, -1)
	hs.mustContain("Setting details")
	hs.key("right", "]")
	hs.mustContain("Topics")
	hs.key("[", "left")
	hs.mustContain("Setting details")
	// Toasts close on click and expire.
	hs.fire()
	hs.key("1", "r")
	hs.clickText("Reloaded")
	hs.mustNotContain("Reloaded")
	hs.key("r")
	hs.fire()
	hs.mustNotContain("Reloaded")
}

func TestExitKeys(t *testing.T) {
	setupHome(t)
	for _, k := range []string{"q", "esc", "ctrl+c"} {
		hs := newHarness(t, 80, 24, harnessOptions{})
		hs.key(k)
		if !hs.quit {
			t.Fatalf("%s must quit", k)
		}
	}
	hs := newHarness(t, 80, 24, harnessOptions{})
	hs.key("?", "esc")
	if hs.quit {
		t.Fatal("Esc with a modal open closes it first")
	}
	hs.key("ctrl+k", "ctrl+c")
	if !hs.quit {
		t.Fatal("Ctrl+C quits even with a modal open")
	}
}

func TestDocsScrollAndTopics(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 120, 32, harnessOptions{tab: "docs"})
	hs.mustContain("Topics", "cli")
	first := hs.text()
	hs.key("pgdown")
	if hs.text() == first {
		t.Fatal("PgDn must scroll the document")
	}
	hs.key("g")
	if hs.text() != first {
		t.Fatal("g must go back to the start")
	}
	x, y := hs.findWithin("exit-codes", 30)
	hs.click(x, y)
	hs.mustContain("╭─ exit-codes")
	hs.key("t")
	hs.mustContain("Documentation topic")
	hs.key("home", "enter")
	hs.mustContain("╭─ cli")
	// Compact chooses by t only.
	hs.send(tea.WindowSizeMsg{Width: 70, Height: 24})
	hs.mustNotContain("Topics")
	hs.key("t", "down", "enter")
	hs.mustContain("╭─ tui")
}

func TestWatchRefreshesFromDisk(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 80, 24, harnessOptions{tab: "credentials"})
	hs.fire() // first look at the files
	seedVault(t)
	hs.fire()
	hs.mustContain("demo.token", "Updated from disk")
}

func TestThemesFromTerminalPalette(t *testing.T) {
	setupHome(t)
	dark := paletteOf("1d1f21", "c5c8c6", []string{
		"1d1f21", "cc6666", "b5bd68", "f0c674", "81a2be", "b294bb", "8abeb7", "c5c8c6",
		"1d1f21", "d54e53", "b9ca4a", "e7c547", "7aa6da", "c397d8", "70c0b1", "eaeaea",
	})
	light := paletteOf("fdf6e3", "586e75", []string{
		"eee8d5", "dc322f", "859900", "b58900", "268bd2", "d33682", "2aa198", "073642",
		"fdf6e3", "cb4b16", "93a1a1", "839496", "657b83", "6c71c4", "586e75", "002b36",
	})
	dt := tui.TerminalTheme(&dark)
	lt := tui.TerminalTheme(&light)
	if dt.TextDim == tui.ANSIBrightBlack {
		t.Fatal("bright black equal to the background must not be the dim text")
	}
	for _, th := range []tui.Theme{dt, lt} {
		th := th
		hs := newHarness(t, 80, 24, harnessOptions{theme: &th})
		hs.checkGeometry(80, 24)
		out := hs.canvas.Render()
		if regexp.MustCompile(`\x1b\[[0-9;]*(38|48);(2|5);`).MatchString(out) {
			t.Fatal("frames must use only the 16 ANSI slots and the defaults")
		}
		for y := 0; y < 24; y++ {
			for x := 0; x < 80; x++ {
				cell := hs.canvas.CellAt(x, y)
				if cell.Style.FG < tui.DefaultColor || cell.Style.FG > 15 || cell.Style.BG < tui.DefaultColor || cell.Style.BG > 15 {
					t.Fatalf("cell %d,%d uses a color outside the palette", x, y)
				}
			}
		}
	}
	// The palette answer reaches the shell as messages.
	m := tui.NewModel(tui.Options{Screens: nil, Width: 80, Height: 24, Manual: true, Icons: tui.IconSets["ascii"], System: "x"})
	m.Init()
	if c := m.Draw(); strings.TrimSpace(strings.Join(c.PlainLines(), "")) != "" {
		t.Fatal("the first frame waits for the palette answer")
	}
	m.FireTimers() // 300 ms timeout
	if c := m.Draw(); !strings.Contains(strings.Join(c.PlainLines(), "\n"), "Menu") {
		t.Fatal("after the timeout the shell draws with the default slots")
	}
}

func paletteOf(bg, fg string, slots []string) tui.TerminalColors {
	var c tui.TerminalColors
	c.Background = tui.ParseXColor("#" + bg)
	c.Foreground = tui.ParseXColor("#" + fg)
	for i, s := range slots {
		c.Palette[i] = tui.ParseXColor("#" + s)
	}
	return c
}

func TestIconSetsAndCompact(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 60, 16, harnessOptions{icons: "ascii"})
	hs.checkGeometry(60, 16)
	hs.mustNotContain("⌂", "╭")
	hs.mustContain("+- Menu")
	// Compact keeps only the global commands in the bar.
	bar := hs.lines()[15]
	if !strings.Contains(bar, "? help") || !strings.Contains(bar, "q quit") || strings.Contains(bar, "r reload") {
		t.Fatalf("compact bar must keep only the global commands: %q", bar)
	}
}

func TestErrorStateOffersRetry(t *testing.T) {
	setupHome(t)
	if err := os.WriteFile(config.SettingsPath(), []byte("output = [broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	hs := newHarness(t, 80, 24, harnessOptions{tab: "settings"})
	hs.checkGeometry(80, 24)
	hs.mustContain("Unable to load settings", "r reload")
	if err := os.WriteFile(config.SettingsPath(), []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	hs.clickText("r reload")
	hs.mustNotContain("Unable to load settings")
	hs.mustContain("output.colors")
}

func TestPromptDisplaysWideCharacters(t *testing.T) {
	setupHome(t)
	hs := newHarness(t, 80, 24, harnessOptions{tab: "credentials"})
	hs.key("a")
	hs.mustContain("Add credential")
	hs.typeText("日本語")
	hs.checkGeometry(80, 24)
	hs.mustContain("日本語")
	hs.key("esc")
}
