// Test harness of the TUI: drives the Bubble Tea model by messages, without
// a terminal. Commands returned by Update run synchronously and their
// messages go back into Update, so async loads, dialogs and saves resolve
// inside one call. Timers stay with the shell (Manual mode) and fire only
// through fire(). Every send draws a frame, as Bubble Tea does after Update.
package tui_test

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli/commands"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui/screens"
)

type harness struct {
	t         *testing.T
	m         *tui.Model
	quit      bool
	clipboard []string
	raw       []string
	// hold collects commands instead of running them.
	hold   bool
	held   []tea.Cmd
	canvas *tui.Canvas
}

// fixedAbout keeps the About frames stable across machines.
func fixedAbout() screens.AboutInfo {
	m := app.GetManifest()
	return screens.AboutInfo{
		Bin: m.Bin, Title: m.Title, Version: m.Version, Description: m.Description,
		Author: m.Author, Site: m.Site, Repository: m.Repository, License: m.License,
		Executable: "/usr/local/bin/" + m.Bin, Runtime: "Go 1.27", Platform: "linux-amd64",
		PID: 4242, DataDir: "/home/user/." + m.Bin, Credits: app.Credits(),
	}
}

func testDeps() screens.Deps {
	d := commands.TUIDeps(commands.Root)
	d.About = fixedAbout
	return d
}

// setupHome points the data folder at a temporary directory.
func setupHome(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv(config.HomeVariable(), dir)
	t.Setenv(config.MasterKeyVariable(), "")
	return dir
}

type harnessOptions struct {
	screens []tui.Screen
	theme   *tui.Theme
	tab     string
	icons   string
}

func newHarness(t *testing.T, w, h int, o harnessOptions) *harness {
	t.Helper()
	th := tui.TerminalTheme(nil)
	if o.theme != nil {
		th = *o.theme
	}
	list := o.screens
	if list == nil {
		list = screens.All(testDeps())
	}
	icons := o.icons
	if icons == "" {
		icons = "unicode"
	}
	hs := &harness{t: t}
	hs.m = tui.NewModel(tui.Options{
		Screens: list, InitialTab: o.tab, Icons: tui.IconSets[icons], Mouse: true,
		Theme: &th, Width: w, Height: h, Manual: true, System: "Test OS",
	})
	hs.exec(hs.m.Init())
	hs.draw()
	return hs
}

// tabKey returns the number key of a tab, so tests survive new tabs.
func tabKey(t *testing.T, id string) string {
	t.Helper()
	for i, s := range screens.All(testDeps()) {
		if s.ID() == id {
			return strconv.Itoa(i + 1)
		}
	}
	t.Fatalf("tab %q not found", id)
	return ""
}

func (h *harness) draw() { h.canvas = h.m.Draw() }

func (h *harness) exec(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	if h.hold {
		h.held = append(h.held, cmd)
		return
	}
	msg := cmd()
	switch msg := msg.(type) {
	case nil:
		return
	case tea.BatchMsg:
		for _, c := range msg {
			h.exec(c)
		}
		return
	case tea.QuitMsg:
		h.quit = true
		return
	}
	if v := reflect.ValueOf(msg); v.Kind() == reflect.String {
		name := fmt.Sprintf("%T", msg)
		switch {
		case strings.Contains(name, "lipboard"):
			h.clipboard = append(h.clipboard, v.String())
			return
		case strings.Contains(name, "aw"):
			h.raw = append(h.raw, v.String())
			return
		}
	}
	if _, ok := msg.(tea.RawMsg); ok {
		return
	}
	h.send(msg)
}

func (h *harness) release() {
	h.hold = false
	cmds := h.held
	h.held = nil
	for _, c := range cmds {
		h.exec(c)
	}
	h.draw()
}

func (h *harness) send(msg tea.Msg) {
	_, cmd := h.m.Update(msg)
	h.exec(cmd)
	h.draw()
}

func (h *harness) fire() {
	for _, c := range h.m.FireTimers() {
		h.exec(c)
	}
	h.draw()
}

// keyMsg builds a key press from a Bubble Tea key string.
func keyMsg(s string) tea.KeyPressMsg {
	named := map[string]tea.KeyPressMsg{
		"tab": {Code: tea.KeyTab}, "shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
		"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape},
		"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown}, "left": {Code: tea.KeyLeft}, "right": {Code: tea.KeyRight},
		"pgup": {Code: tea.KeyPgUp}, "pgdown": {Code: tea.KeyPgDown}, "home": {Code: tea.KeyHome}, "end": {Code: tea.KeyEnd},
		"backspace": {Code: tea.KeyBackspace}, "delete": {Code: tea.KeyDelete},
		"ctrl+k": {Code: 'k', Mod: tea.ModCtrl}, "ctrl+c": {Code: 'c', Mod: tea.ModCtrl}, "ctrl+u": {Code: 'u', Mod: tea.ModCtrl},
		"space": {Code: tea.KeySpace, Text: " "},
	}
	if k, ok := named[s]; ok {
		return k
	}
	r := []rune(s)[0]
	return tea.KeyPressMsg{Code: r, Text: s}
}

func (h *harness) key(keys ...string) {
	for _, k := range keys {
		msg := keyMsg(k)
		if msg.String() != k {
			h.t.Fatalf("key %q builds %q", k, msg.String())
		}
		h.send(msg)
	}
}

func (h *harness) typeText(s string) {
	for _, r := range s {
		h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (h *harness) click(x, y int) {
	h.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (h *harness) wheel(x, y, delta int) {
	b := tea.MouseWheelDown
	if delta < 0 {
		b = tea.MouseWheelUp
	}
	h.send(tea.MouseWheelMsg{X: x, Y: y, Button: b})
}

func (h *harness) lines() []string { return h.canvas.PlainLines() }

func (h *harness) text() string { return strings.Join(h.lines(), "\n") }

// find returns the cell where text starts, failing the test when absent.
func (h *harness) find(text string) (int, int) {
	h.t.Helper()
	for y, line := range h.lines() {
		if i := strings.Index(line, text); i >= 0 {
			return tui.TextWidth(line[:i]), y
		}
	}
	h.t.Fatalf("%q not in frame:\n%s", text, h.text())
	return 0, 0
}

func (h *harness) clickText(text string) {
	h.t.Helper()
	x, y := h.find(text)
	h.click(x, y)
}

func (h *harness) contains(text string) bool { return strings.Contains(h.text(), text) }

func (h *harness) mustContain(texts ...string) {
	h.t.Helper()
	for _, s := range texts {
		if !h.contains(s) {
			h.t.Fatalf("frame lacks %q:\n%s", s, h.text())
		}
	}
}

func (h *harness) mustNotContain(texts ...string) {
	h.t.Helper()
	for _, s := range texts {
		if h.contains(s) {
			h.t.Fatalf("frame has %q:\n%s", s, h.text())
		}
	}
}

// checkGeometry asserts the frame has h lines of exactly w cells.
func (h *harness) checkGeometry(w, ht int) {
	h.t.Helper()
	lines := h.lines()
	if len(lines) != ht {
		h.t.Fatalf("frame has %d lines, want %d", len(lines), ht)
	}
	for i, l := range lines {
		if got := tui.TextWidth(l); got != w {
			h.t.Fatalf("line %d is %d cells, want %d: %q", i, got, w, l)
		}
	}
}

// findWithin is find limited to the first maxX columns.
func (h *harness) findWithin(text string, maxX int) (int, int) {
	h.t.Helper()
	for y, line := range h.lines() {
		r := []rune(line)
		if len(r) > maxX {
			r = r[:maxX]
		}
		if i := strings.Index(string(r), text); i >= 0 {
			return tui.TextWidth(string(r)[:i]), y
		}
	}
	h.t.Fatalf("%q not in the first %d columns:\n%s", text, maxX, h.text())
	return 0, 0
}
