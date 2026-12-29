// TUI shell: the Bubble Tea model that owns the frame.
//
// Frame layout:
//
//	▌ Title  v0.1.0  platform
//	╭ Menu ───────────────────────────────────────────╮
//	│ 1 ⌂ Overview   2 ⚙ Settings   3 ◈ Credentials …  │
//	╰─────────────────────────────────────────────────╯
//	active screen (or "Terminal too small" below 60×16)
//	status   screen actions   ? help   q quit          ^K commands
//
// Every command has a key, a mouse path and a palette entry. Keys: ← → [ ]
// and 1..9 switch tabs; Tab and Shift+Tab walk the menu, the controls of the
// screen and the footer in visual order and wrap around; Ctrl+K or : opens
// the palette; ? opens the help; q, Esc or Ctrl+C quit (Esc closes a dialog
// first). Mouse: click a tab, a bar item, a palette or help row, a button or
// a row; the wheel over the tabs switches tabs.
//
// The shell remounts the active screen when the width class changes,
// refreshes screens whose Watch files change on disk (polled once a second),
// pauses the active screen while the terminal window is in the background,
// sets the window title and drops async results of screens that were left.
package tui

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

// Smallest terminal the shell lays screens out in.
const (
	MinWidth  = 60
	MinHeight = 16
)

// paletteWait is how long the shell waits for the terminal palette answer.
const paletteWait = 300 * time.Millisecond

// watchInterval is how often the files of the active screen are checked.
const watchInterval = time.Second

// Options configure the shell.
type Options struct {
	// Screens are the tabs, in order.
	Screens []Screen
	// InitialTab is the id of the first tab; empty uses the first screen.
	InitialTab string
	Icons      IconSet
	Motion     bool
	Mouse      bool
	// Theme skips the palette query and uses this theme (tests).
	Theme *Theme
	// Width and Height set the initial size (tests); the terminal reports it otherwise.
	Width, Height int
	// Manual keeps timers out of Bubble Tea so tests fire them by hand.
	Manual bool
	// System is the platform label in the header; empty detects it.
	System string
}

type asyncMsg struct {
	screen  string
	gen     int
	payload any
}

// doneMsg answers Context.Do and is never dropped.
type doneMsg struct {
	target  Screen
	payload any
}

type paletteTimeoutMsg struct{}
type watchTickMsg struct{}
type watchResultMsg struct {
	screen string
	gen    int
	sig    string
}
type animTickMsg struct{}
type slideMsg struct{}

// timer is a delayed message kept by the shell in Manual mode.
type timer struct {
	at  time.Duration
	msg tea.Msg
}

// Model is the Bubble Tea model of the TUI.
type Model struct {
	opts    Options
	screens []Screen
	active  int

	width, height int
	layout        Layout
	small         bool

	theme      Theme
	themeReady bool
	colors     TerminalColors
	icons      IconSet
	motion     bool
	mouse      bool
	system     string

	gens     map[string]int
	statuses map[string]string

	pending []tea.Cmd
	timers  []timer

	zones   []Zone
	focus   []FocusStop
	focusID string
	hoverID string
	pointer bool

	modal        modal
	modalFocus   string
	modalSlide   int
	toasts       []*toast
	toastSeq     int
	frame        int
	animWanted   bool
	animRunning  bool
	paused       bool
	watchSig     string
	watchPending bool

	quitting bool
	last     *Canvas
}

// NewModel builds the shell. The initial tab is mounted at once.
func NewModel(opts Options) *Model {
	m := &Model{
		opts:     opts,
		screens:  opts.Screens,
		active:   -1,
		icons:    opts.Icons,
		motion:   opts.Motion,
		mouse:    opts.Mouse,
		gens:     map[string]int{},
		statuses: map[string]string{},
		width:    opts.Width,
		height:   opts.Height,
		system:   opts.System,
	}
	if m.icons.glyphs == nil {
		m.icons = IconSets["unicode"]
	}
	if m.system == "" {
		m.system = CurrentSystemLabel()
	}
	if opts.Theme != nil {
		m.theme, m.themeReady = *opts.Theme, true
	} else {
		m.theme = TerminalTheme(nil)
	}
	m.layout = LayoutFor(m.width)
	m.small = m.width < MinWidth || m.height < MinHeight
	start := 0
	for i, s := range m.screens {
		if s.ID() == opts.InitialTab {
			start = i
		}
	}
	m.show(start)
	return m
}

// Init starts the palette query, the file watch and the first loads.
func (m *Model) Init() tea.Cmd {
	if !m.themeReady {
		m.pending = append(m.pending, tea.Raw(PaletteQuery()), tea.RequestForegroundColor, tea.RequestBackgroundColor)
		m.after(paletteWait, paletteTimeoutMsg{})
	}
	m.after(watchInterval, watchTickMsg{})
	return m.flush()
}

// ctx returns the context for a screen (nil for the shell itself).
func (m *Model) ctx(s Screen) *Context { return &Context{m: m, screen: s} }

func (m *Model) current() Screen {
	if m.active < 0 || m.active >= len(m.screens) {
		return nil
	}
	return m.screens[m.active]
}

// after delivers msg after d, through Bubble Tea or, in Manual mode, the
// shell's own list fired by FireTimers.
func (m *Model) after(d time.Duration, msg tea.Msg) {
	if m.opts.Manual {
		m.timers = append(m.timers, timer{at: d, msg: msg})
		return
	}
	m.pending = append(m.pending, tea.Tick(d, func(time.Time) tea.Msg { return msg }))
}

func (m *Model) flush() tea.Cmd {
	if len(m.pending) == 0 {
		return nil
	}
	cmds := m.pending
	m.pending = nil
	return tea.Batch(cmds...)
}

// show switches to tab index: OnLeave on the old one, Mount and OnEnter on
// the new one.
func (m *Model) show(index int) {
	if index < 0 || index >= len(m.screens) || index == m.active {
		return
	}
	if prev := m.current(); prev != nil {
		prev.OnLeave(m.ctx(prev))
		m.gens[prev.ID()]++
	}
	m.active = index
	s := m.current()
	m.gens[s.ID()]++
	s.Mount(m.ctx(s))
	s.OnEnter(m.ctx(s))
	m.watchSig = ""
	if strings.HasPrefix(m.focusID, "tab:") || m.focusID == "" {
		return
	}
	// Focus inside the previous screen does not survive the switch.
	m.focusID = "tab:" + s.ID()
}

// refresh rebuilds the active screen.
func (m *Model) refresh() {
	s := m.current()
	if s == nil {
		return
	}
	s.OnLeave(m.ctx(s))
	m.gens[s.ID()]++
	s.Mount(m.ctx(s))
	s.OnEnter(m.ctx(s))
	m.watchSig = ""
}

func (m *Model) step(delta int) {
	if n := len(m.screens); n > 0 {
		m.show(((m.active+delta)%n + n) % n)
	}
}

func (m *Model) quit() {
	if m.quitting {
		return
	}
	m.quitting = true
	if m.modal != nil {
		m.modal = nil
	}
	if s := m.current(); s != nil {
		s.OnLeave(m.ctx(s))
		m.gens[s.ID()]++
	}
	m.pending = append(m.pending, tea.Quit)
}

func (m *Model) openModal(d modal) {
	if m.quitting {
		return
	}
	if m.modal != nil {
		m.modal.cancel(m)
	}
	m.modalFocus = m.focusID
	m.modal = d
	m.modalSlide = 0
	if m.motion {
		m.modalSlide = 2
		m.after(30*time.Millisecond, slideMsg{})
	}
}

func (m *Model) closeModal() {
	m.modal = nil
	m.focusID = m.modalFocus
}

// Actions of the active screen.
func (m *Model) screenActions() []Action {
	if s := m.current(); s != nil {
		return s.Actions()
	}
	return nil
}

func (m *Model) globalActions() []Action {
	return []Action{
		{Keys: []string{"?"}, Description: "help", Icon: IconHelp, Run: func(*Context) { m.openHelp() }},
		{Keys: []string{"q", "esc"}, Description: "quit", Icon: IconQuit, Run: func(*Context) { m.quit() }},
	}
}

func (m *Model) runAction(a Action) {
	if a.Run == nil {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			m.toast(fmt.Sprint(r), ToneError)
		}
	}()
	a.Run(m.ctx(m.current()))
}

func (m *Model) openPalette() {
	var entries []PaletteEntry
	s := m.current()
	if s != nil {
		for _, a := range s.Actions() {
			a := a
			entries = append(entries, PaletteEntry{Label: s.Title() + ": " + a.Description, Hint: a.KeyLabel(), Icon: a.Icon, Run: func() { m.runAction(a) }})
		}
	}
	for i, t := range m.screens {
		if i == m.active {
			continue
		}
		i := i
		hint := ""
		if i < 9 {
			hint = itoa(i + 1)
		}
		entries = append(entries, PaletteEntry{Label: "Go to " + t.Title(), Hint: hint, Icon: t.Icon(), Run: func() { m.show(i) }})
	}
	for i, t := range m.screens {
		if i == m.active {
			continue
		}
		i := i
		for _, a := range t.Actions() {
			a := a
			entries = append(entries, PaletteEntry{Label: t.Title() + ": " + a.Description, Icon: a.Icon, Run: func() {
				m.show(i)
				m.runAction(a)
			}})
		}
	}
	entries = append(entries,
		PaletteEntry{Label: "Reload this screen", Icon: IconRefresh, Run: func() { m.refresh() }},
		PaletteEntry{Label: "Help: keys and mouse", Hint: "?", Icon: IconHelp, Run: func() { m.openHelp() }},
		PaletteEntry{Label: "Quit", Hint: "q", Icon: IconQuit, Run: func() { m.quit() }},
	)
	m.openModal(&paletteModal{entries: entries})
}

func (m *Model) openHelp() {
	var sections []HelpSection
	if s := m.current(); s != nil && len(s.Actions()) > 0 {
		var rows []HelpRow
		for _, a := range s.Actions() {
			a := a
			rows = append(rows, HelpRow{Key: a.KeyLabel(), Description: a.Description, Icon: a.Icon, Run: func() { m.runAction(a) }})
		}
		sections = append(sections, HelpSection{Title: WithIcon(m.icons, s.Icon(), s.Title()), Rows: rows})
	}
	sections = append(sections, HelpSection{Title: "Global", Rows: []HelpRow{
		{Key: "Ctrl+K  :", Description: "command palette", Icon: IconKeyboard, Run: func() { m.openPalette() }},
		{Key: "←  →  [  ]", Description: "previous / next tab", Icon: IconTabs, Run: func() { m.step(1) }},
		{Key: "1 … " + itoa(min(9, len(m.screens))), Description: "go to the tab with that number"},
		{Key: "Tab  Shift+Tab", Description: "next / previous control"},
		{Key: "Esc", Description: "close a dialog; quit when none is open", Icon: IconClose},
		{Key: "q  Ctrl+C", Description: "quit", Icon: IconQuit, Run: func() { m.quit() }},
	}})
	sections = append(sections, HelpSection{Title: "Mouse", Rows: []HelpRow{
		{Key: "click", Description: "tab, bar item, button, row, dialog button", Literal: true},
		{Key: "wheel", Description: "scroll a list; over the tabs, switch tab", Literal: true},
		{Key: "Shift+drag", Description: "select text in most terminals", Literal: true},
	}})
	m.openModal(&helpModal{sections: sections})
}

// Update handles one message. It never blocks: slow work runs in commands.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.update(msg)
	if m.animWanted && !m.animRunning && !m.paused && !m.quitting {
		m.animRunning = true
		m.after(100*time.Millisecond, animTickMsg{})
	}
	return m, m.flush()
}

func (m *Model) update(msg tea.Msg) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	case tea.KeyPressMsg:
		m.handleKey(msg)
	case tea.PasteMsg:
		if m.modal != nil {
			m.modal.paste(m, msg.Content)
		}
	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft {
			m.click(msg.X, msg.Y)
		}
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelUp, tea.MouseWheelLeft:
			m.wheel(msg.X, msg.Y, -1)
		case tea.MouseWheelDown, tea.MouseWheelRight:
			m.wheel(msg.X, msg.Y, 1)
		}
	case tea.MouseMotionMsg:
		m.hover(msg.X, msg.Y)
	case tea.FocusMsg:
		m.paused = false
		if s := m.current(); s != nil {
			s.OnResume(m.ctx(s))
		}
	case tea.BlurMsg:
		m.paused = true
		if s := m.current(); s != nil {
			s.OnPause(m.ctx(s))
		}
	case tea.ForegroundColorMsg:
		m.colors.Foreground = FromColor(msg.Color)
		m.checkPalette()
	case tea.BackgroundColorMsg:
		m.colors.Background = FromColor(msg.Color)
		m.checkPalette()
	case paletteTimeoutMsg:
		m.resolveTheme()
	case asyncMsg:
		s := m.current()
		if s == nil || s.ID() != msg.screen || m.gens[msg.screen] != msg.gen {
			return // a late answer of a screen that was left or rebuilt
		}
		s.Update(m.ctx(s), msg.payload)
	case doneMsg:
		msg.target.Update(m.ctx(msg.target), msg.payload)
	case toastExpireMsg:
		m.dropToast(msg.id)
	case slideMsg:
		more := false
		if m.modalSlide > 0 {
			m.modalSlide--
			more = more || m.modalSlide > 0
		}
		for _, t := range m.toasts {
			if t.slide > 0 {
				t.slide--
				more = more || t.slide > 0
			}
		}
		if more {
			m.after(30*time.Millisecond, slideMsg{})
		}
	case animTickMsg:
		m.animRunning = false
		if m.animWanted && !m.paused {
			m.frame++
		}
	case watchTickMsg:
		m.startWatch()
		m.after(watchInterval, watchTickMsg{})
	case watchResultMsg:
		m.finishWatch(msg)
	case tea.InterruptMsg:
		m.quit()
	default:
		// OSC 4 answers arrive as an unknown OSC event (a string type).
		if v := reflect.ValueOf(msg); v.IsValid() && v.Kind() == reflect.String {
			if slot, rgb, ok := ParsePaletteReply(v.String()); ok {
				m.colors.Palette[slot] = rgb
				m.checkPalette()
			}
		}
	}
}

func (m *Model) checkPalette() {
	if !m.themeReady && m.colors.Complete() {
		m.resolveTheme()
	}
}

// resolveTheme fixes the slots for this session. Later answers are ignored.
func (m *Model) resolveTheme() {
	if m.themeReady {
		return
	}
	colors := m.colors
	m.theme = TerminalTheme(&colors)
	m.themeReady = true
}

func (m *Model) resize(w, h int) {
	changed := w != m.width || h != m.height
	m.width, m.height = w, h
	m.layout = LayoutFor(w)
	m.small = w < MinWidth || h < MinHeight
	// Screens size their content (wrapped text, rendered Markdown) in Mount,
	// so any size change rebuilds the active one.
	if changed {
		m.refresh()
	}
}

// matchKey reports whether the key string is one of keys.
func matchKey(keys []string, k string) bool {
	for _, key := range keys {
		if key == k {
			return true
		}
	}
	return false
}

func (m *Model) handleKey(k tea.KeyPressMsg) {
	s := k.String()
	if s == "ctrl+c" {
		m.quit()
		return
	}
	if m.modal != nil {
		m.modal.key(m, k)
		return
	}
	if s == "ctrl+k" {
		m.openPalette()
		return
	}
	if m.small {
		if s == "q" || s == "esc" {
			m.quit()
		}
		return
	}
	switch s {
	case ":":
		m.openPalette()
		return
	case "tab":
		m.cycleFocus(1)
		return
	case "shift+tab":
		m.cycleFocus(-1)
		return
	case "enter":
		for _, f := range m.focus {
			if f.ID == m.focusID && f.Activate != nil {
				f.Activate()
				return
			}
		}
	}
	for _, a := range m.screenActions() {
		if matchKey(a.Keys, s) {
			m.runAction(a)
			return
		}
	}
	switch s {
	case "left", "[":
		m.step(-1)
		return
	case "right", "]":
		m.step(1)
		return
	}
	if len(s) == 1 && s[0] >= '1' && s[0] <= '9' {
		if i := int(s[0] - '1'); i < len(m.screens) {
			m.show(i)
		}
		return
	}
	for _, a := range m.globalActions() {
		if matchKey(a.Keys, s) {
			m.runAction(a)
			return
		}
	}
}

// cycleFocus moves the focus along the Tab ring of the last frame and wraps.
func (m *Model) cycleFocus(delta int) {
	if len(m.focus) == 0 {
		return
	}
	cur := -1
	for i, f := range m.focus {
		if f.ID == m.focusID {
			cur = i
		}
	}
	next := 0
	switch {
	case cur < 0 && delta < 0:
		next = len(m.focus) - 1
	case cur >= 0:
		next = ((cur+delta)%len(m.focus) + len(m.focus)) % len(m.focus)
	}
	m.focusID = m.focus[next].ID
}

// FocusRing returns the ids of the Tab stops of the last frame, in order.
func (m *Model) FocusRing() []string {
	out := make([]string, len(m.focus))
	for i, f := range m.focus {
		out[i] = f.ID
	}
	return out
}

// FocusID returns the id of the focused control.
func (m *Model) FocusID() string { return m.focusID }

func (m *Model) zoneAt(x, y int, want func(Zone) bool) *Zone {
	for i := len(m.zones) - 1; i >= 0; i-- {
		z := m.zones[i]
		if m.modal != nil && !z.Modal {
			continue
		}
		if z.Rect.Contains(x, y) && want(z) {
			return &m.zones[i]
		}
	}
	return nil
}

func (m *Model) click(x, y int) {
	if z := m.zoneAt(x, y, func(z Zone) bool { return z.Click != nil }); z != nil {
		z.Click()
	}
}

func (m *Model) wheel(x, y, delta int) {
	if z := m.zoneAt(x, y, func(z Zone) bool { return z.Wheel != nil }); z != nil {
		z.Wheel(delta)
	}
}

func (m *Model) hover(x, y int) {
	id, clickable := "", false
	if z := m.zoneAt(x, y, func(z Zone) bool { return z.ID != "" || z.Click != nil }); z != nil {
		id, clickable = z.ID, z.Click != nil
	}
	m.hoverID = id
	if clickable != m.pointer {
		m.pointer = clickable
		shape := "default"
		if clickable {
			shape = "pointer"
		}
		// OSC 22 sets the pointer shape: a hand over what is clickable.
		m.pending = append(m.pending, tea.Raw("\x1b]22;"+shape+"\x1b\\"))
	}
}

// startWatch checks the files of the active screen in a command.
func (m *Model) startWatch() {
	s := m.current()
	if s == nil || m.watchPending || m.paused {
		return
	}
	files := s.Watch()
	if len(files) == 0 {
		return
	}
	m.watchPending = true
	id, gen := s.ID(), m.gens[s.ID()]
	m.pending = append(m.pending, func() tea.Msg {
		return watchResultMsg{screen: id, gen: gen, sig: fileSignature(files)}
	})
}

func (m *Model) finishWatch(msg watchResultMsg) {
	m.watchPending = false
	s := m.current()
	if s == nil || s.ID() != msg.screen || m.gens[msg.screen] != msg.gen {
		return
	}
	switch {
	case m.watchSig == "":
		m.watchSig = msg.sig
	case msg.sig != m.watchSig && m.modal == nil:
		m.refresh()
		m.watchSig = msg.sig
		m.toast("Updated from disk", ToneInfo)
	}
}

// fileSignature summarizes size and modification time of files.
func fileSignature(files []string) string {
	var b strings.Builder
	for _, f := range files {
		info, err := os.Stat(f)
		if err != nil {
			b.WriteString(f + ":missing;")
			continue
		}
		fmt.Fprintf(&b, "%s:%d:%d;", f, info.Size(), info.ModTime().UnixNano())
	}
	return b.String()
}

// View renders the frame.
func (m *Model) View() tea.View {
	var v tea.View
	if m.quitting {
		v.SetContent("")
		return v
	}
	c := m.Draw()
	v.SetContent(c.Render())
	v.AltScreen = true
	v.ReportFocus = true
	if m.mouse {
		v.MouseMode = tea.MouseModeAllMotion
	}
	title := app.GetManifest().Title
	if s := m.current(); s != nil {
		title += " · " + s.Title()
	}
	v.WindowTitle = title
	return v
}

// Draw renders the frame into a canvas and keeps its zones and Tab stops.
func (m *Model) Draw() *Canvas {
	c := NewCanvas(m.width, m.height)
	m.animWanted = false
	if !m.themeReady {
		// Hold the first frame until the palette answer or its timeout.
		m.last = c
		return c
	}
	if m.small {
		m.drawTooSmall(c)
	} else {
		m.drawShell(c)
	}
	if m.modal != nil {
		m.drawModal(c)
	}
	m.drawToasts(m.ctx(nil), c)
	m.zones = c.Zones()
	m.focus = c.FocusStops()
	m.last = c
	return c
}

// Last returns the canvas of the last frame.
func (m *Model) Last() *Canvas { return m.last }

func (m *Model) drawTooSmall(c *Canvas) {
	th := m.theme
	lines := []Line{
		L(WithIcon(m.icons, IconWarn, fmt.Sprintf("Terminal too small: %d×%d, needs %d×%d.", m.width, m.height, MinWidth, MinHeight)), Fg(th.Warn)),
		{{Text: "Enlarge the window or press ", Style: Fg(th.TextDim)}, ShortcutBadge(th, "q"), {Text: " to quit.", Style: Fg(th.TextDim)}},
	}
	y := max(0, (m.height-len(lines))/2)
	for i, l := range lines {
		x := max(0, (m.width-l.Width())/2)
		c.Line(x, y+i, m.width-x, l)
	}
}

// tabFit says how the tabs fit: with icons, plain titles or numbers only.
type tabFit struct {
	icons       bool
	numbersOnly bool
	// tight drops the space between number and title, so tabs keep a gap.
	tight bool
	gap   int
}

func (m *Model) tabLabel(i int, withIcon bool) string {
	s := m.screens[i]
	if withIcon {
		return WithIcon(m.icons, s.Icon(), s.Title())
	}
	return s.Title()
}

func (m *Model) fitTabs(room int) tabFit {
	n := len(m.screens)
	labels := func(icons bool) int {
		sum := 0
		for i := range m.screens {
			sum += TextWidth(m.tabLabel(i, icons))
			if i < 9 {
				sum += 2
			}
		}
		return sum
	}
	f := tabFit{}
	f.icons = m.width >= 80 && room-labels(true) >= n-1
	used := labels(f.icons)
	if !f.icons && room-used < n-1 {
		if saved := min(n, 9); room-used+saved >= n-1 {
			f.tight = true
			used -= saved
		} else {
			f.numbersOnly = true
		}
	}
	if f.numbersOnly {
		longest := 0
		for i := range m.screens {
			longest = max(longest, TextWidth(m.screens[i].Title())+1)
		}
		used = n + longest
	}
	f.gap = max(0, min(3, (room-used)/max(1, n-1)))
	return f
}

func (m *Model) drawShell(c *Canvas) {
	th := m.theme
	sp := SpacingFor(m.layout)
	man := app.GetManifest()

	// Header: identity and host.
	x := sp.PageX
	x += c.Line(x, 0, m.width-sp.PageX-x, Line{
		{Text: Glyphs.Block + " ", Style: Fg(th.Accent)},
		{Text: man.Title, Style: Style{FG: th.TextStrong, BG: DefaultColor, Bold: true}},
		{Text: "  v" + man.Version, Style: Fg(th.TextDim)},
	})
	x += ControlGap
	if rest := m.width - sp.PageX - x; rest > 0 {
		c.Text(x, 0, rest, FitText(m.system, rest, false), Fg(th.TextDim))
	}
	y := 1
	if m.height >= 20 {
		y++
	}

	// Menu: one item per screen inside a bordered box.
	menu := Rect{X: sp.PageX, Y: y, W: m.width - 2*sp.PageX, H: 3}
	c.Box(menu, Fg(th.BorderActive), L(" Menu ", Fg(th.TextDim)), m.icons.Name == "ascii")
	c.Zone(Zone{Rect: menu, Wheel: func(d int) { m.step(d) }})
	fit := m.fitTabs(menu.W - 4)
	tx := menu.X + 2
	for i, s := range m.screens {
		selected := i == m.active
		id := "tab:" + s.ID()
		var line Line
		badge := ShortcutBadge(th, itoa(i+1))
		titleSt := Fg(th.Text)
		switch {
		case selected:
			titleSt = Style{FG: th.KeyText, BG: th.Accent, Bold: true}
		case m.hoverID == id:
			titleSt = Fg(th.Accent)
		}
		if m.focusID == id && m.modal == nil {
			titleSt.Underline = true
		}
		if fit.numbersOnly && !selected && i < 9 {
			line = Line{badge}
		} else if i < 9 {
			label := m.tabLabel(i, fit.icons)
			if !fit.tight {
				label = " " + label
			}
			line = Line{badge, {Text: label, Style: titleSt}}
		} else {
			line = Line{{Text: m.tabLabel(i, fit.icons), Style: titleSt}}
		}
		w := c.Line(tx, menu.Y+1, menu.X+menu.W-2-tx, line)
		r := Rect{X: tx, Y: menu.Y + 1, W: w, H: 1}
		idx := i
		c.Zone(Zone{Rect: r, ID: id, Click: func() { m.show(idx) }})
		c.Focusable(FocusStop{ID: id, Rect: r, Activate: func() { m.show(idx) }})
		tx += w + fit.gap
	}
	y += 3 + sp.PageY

	// Content.
	barY := m.height - 1
	content := Rect{X: sp.PageX, Y: y, W: m.width - 2*sp.PageX, H: barY - sp.PageY - y}
	if s := m.current(); s != nil && content.H > 0 && content.W > 0 {
		prev := c.Clip(content)
		s.Render(m.ctx(s), c, content)
		c.SetClip(prev)
	}

	m.drawBar(c, barY, sp)
}

func actionWidth(a Action) int { return TextWidth(a.KeyLabel()) + 1 + TextWidth(a.Description) }

func (m *Model) drawBar(c *Canvas, y int, sp Spacing) {
	th := m.theme
	const paletteW = 12
	globals := m.globalActions()
	globalW := 0
	for i, a := range globals {
		if i > 0 {
			globalW += ControlGap
		}
		globalW += actionWidth(a)
	}
	inner := m.width - 2*sp.PageX
	status := ""
	if s := m.current(); s != nil {
		status = m.statuses[s.ID()]
	}
	maxStatus := max(0, inner-paletteW-4-globalW)
	status = FitText(status, maxStatus, false)
	x := sp.PageX
	if status != "" {
		x += c.Text(x, y, maxStatus, status, Fg(th.BarText)) + ControlGap
	}
	budget := m.width - sp.PageX - paletteW - 2 - x - globalW
	var items []Action
	if m.layout != LayoutCompact {
		for _, a := range m.screenActions() {
			if a.Hidden {
				continue
			}
			if w := actionWidth(a) + ControlGap; w <= budget {
				items = append(items, a)
				budget -= w
			}
		}
	}
	items = append(items, globals...)
	for i, a := range items {
		if i > 0 {
			x += ControlGap
		}
		a := a
		x += m.barItem(c, x, y, a.KeyLabel(), a.Description, "bar:"+a.KeyLabel(), func() { m.runAction(a) })
	}
	px := m.width - sp.PageX - paletteW
	if px > x {
		m.barItem(c, px, y, "^K", "commands", "bar:palette", func() { m.openPalette() })
	}
}

func (m *Model) barItem(c *Canvas, x, y int, key, desc, id string, run func()) int {
	th := m.theme
	st := Fg(th.BarText)
	if m.hoverID == id {
		st.FG = th.Text
	}
	if m.focusID == id && m.modal == nil {
		st = Style{FG: th.Accent, BG: DefaultColor, Bold: true, Underline: true}
	}
	w := c.Line(x, y, m.width-x, Line{ShortcutBadge(th, key), {Text: " " + desc, Style: st}})
	r := Rect{X: x, Y: y, W: w, H: 1}
	c.Zone(Zone{Rect: r, ID: id, Click: run})
	c.Focusable(FocusStop{ID: id, Rect: r, Activate: run})
	return w
}

func (m *Model) drawModal(c *Canvas) {
	th := m.theme
	title, icon, w, h := m.modal.layout(m)
	w = min(w, max(20, m.width-4))
	w = min(w, m.width)
	h = min(h, max(5, m.height-2))
	h = min(h, m.height)
	left := max(0, (m.width-w)/2)
	top := max(0, (m.height-h)/3) - m.modalSlide
	top = max(0, top)
	r := Rect{X: left, Y: top, W: w, H: h}
	// Backdrop: a click outside the dialog cancels it.
	md := m.modal
	c.Zone(Zone{Rect: Rect{W: m.width, H: m.height}, Modal: true, Click: func() { md.cancel(m) }})
	c.Fill(r, Style{FG: DefaultColor, BG: th.SurfaceHigh})
	c.Box(r, Fg(th.BorderActive), L(" "+WithIcon(m.icons, icon, title)+" ", Style{FG: th.Accent, BG: DefaultColor, Bold: true}), m.icons.Name == "ascii")
	// The dialog area itself swallows clicks so they do not reach the backdrop.
	c.Zone(Zone{Rect: r, Modal: true, Click: func() {}})
	inner := Rect{X: r.X + 1 + ModalPadX, Y: r.Y + 1 + ModalPadY, W: r.W - 2 - 2*ModalPadX, H: r.H - 2 - 2*ModalPadY}
	prev := c.Clip(inner)
	m.modal.draw(m, m.ctx(nil), c, inner)
	c.SetClip(prev)
}

// ModalOpen reports whether a dialog, the palette or the help is open.
func (m *Model) ModalOpen() bool { return m.modal != nil }

// Quitting reports whether the shell asked Bubble Tea to quit.
func (m *Model) Quitting() bool { return m.quitting }

// FireTimers delivers the messages scheduled in Manual mode and returns
// their commands. Tests use it to expire toasts and run the file watch.
func (m *Model) FireTimers() []tea.Cmd {
	ts := m.timers
	m.timers = nil
	var cmds []tea.Cmd
	for _, t := range ts {
		_, cmd := m.Update(t.msg)
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return cmds
}
