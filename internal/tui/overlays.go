// Modal layer of the TUI: dialogs, command palette, help and toasts.
//
// One modal is open at a time. While it is open it receives every key, the
// shell's Tab ring is suspended (the dialog keeps Tab inside itself) and a
// backdrop zone covers the screen: a click outside the modal cancels it. On
// close the focus goes back to the control that had it. Every modal works by
// keyboard and mouse:
//
//   - confirm: Enter runs the focused button, y and n answer, ← → and Tab
//     move between buttons, Esc cancels.
//   - prompt: one-line editor (typing, paste, Backspace, Ctrl+U clears,
//     ← → Home End), Enter submits through Validate, Esc cancels. Secret
//     prompts show bullets; the value never reaches a frame.
//   - choose and palette: ↑ ↓, PgUp PgDn, Home End, Enter, Esc; j and k in
//     choose; the palette filters by the typed text (letters in sequence).
//   - secret: a one-time value hidden by bullets; c copies through OSC 52,
//     v shows or hides, Esc closes; Tab, Shift+Tab, ← → move between the
//     buttons. The value is wiped from the dialog when it closes.
//   - help: rows with a command run on click or Enter; Esc or ? closes it.
//
// Toasts stack at the bottom right, at most three, close after 4 seconds or
// on a click and never take the keyboard.
package tui

import (
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// ToastDuration is how long a toast stays on screen.
const ToastDuration = 4 * time.Second

// maxToasts is the number of toasts kept at once; older ones close first.
const maxToasts = 3

// modal is a dialog drawn by the shell over the screen.
type modal interface {
	// layout returns the title, the icon and the outer size wanted.
	layout(m *Model) (title string, icon IconName, w, h int)
	// draw fills the inner rectangle.
	draw(m *Model, ctx *Context, c *Canvas, inner Rect)
	key(m *Model, k tea.KeyPressMsg)
	paste(m *Model, text string)
	// cancel closes the modal as Esc does.
	cancel(m *Model)
}

// PaletteEntry is one runnable entry of the command palette.
type PaletteEntry struct {
	Label string
	Hint  string
	Icon  IconName
	Run   func()
}

// HelpRow is one row of the help box; Run makes it clickable.
type HelpRow struct {
	Key         string
	Description string
	Icon        IconName
	Run         func()
	// Literal shows the key as plain text instead of a badge (mouse rows).
	Literal bool
}

// HelpSection groups help rows under a title.
type HelpSection struct {
	Title string
	Rows  []HelpRow
}

// Matches is the case-insensitive subsequence match used by the palette.
func Matches(query, label string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	text := strings.ToLower(label)
	at := 0
	for _, ch := range q {
		if ch == ' ' {
			continue
		}
		i := strings.IndexRune(text[at:], ch)
		if i < 0 {
			return false
		}
		at += i + utf8.RuneLen(ch)
	}
	return true
}

// buttonRow draws dialog buttons and marks the focused one.
func buttonRow(ctx *Context, c *Canvas, x, y, w int, buttons []ButtonSpec, focus int) {
	th := ctx.Theme()
	used := 0
	for i, b := range buttons {
		if i > 0 {
			used += ControlGap
		}
		st := Fg(th.TextDim)
		if b.Danger {
			st = Fg(th.Error)
		}
		if ctx.Hovered(b.ID) {
			st.FG = th.Text
			if b.Danger {
				st.FG = th.Error
			}
		}
		if i == focus {
			st.Bold, st.Underline = true, true
			if !b.Danger {
				st.FG = th.Accent
			}
		}
		bw := c.Line(x+used, y, w-used, Line{ShortcutBadge(th, b.Key), {Text: " " + b.Label, Style: st}})
		c.Zone(Zone{Rect: Rect{X: x + used, Y: y, W: bw, H: 1}, ID: b.ID, Click: b.OnPress, Modal: true})
		used += bw
	}
}

func nextFocus(cur, n, delta int) int { return ((cur+delta)%n + n) % n }

// ------------------------------------------------------------------ confirm

type confirmModal struct {
	opts   ConfirmOptions
	answer func(bool)
	focus  int
}

func newConfirm(opts ConfirmOptions, answer func(bool)) *confirmModal {
	return &confirmModal{opts: opts, answer: answer}
}

func (d *confirmModal) layout(m *Model) (string, IconName, int, int) {
	w := max(44, min(72, TextWidth(d.opts.Message)+8))
	lines := len(Wrap(d.opts.Message, w-2-2*ModalPadX))
	icon := IconHelp
	if d.opts.Danger {
		icon = IconWarn
	}
	return d.opts.Title, icon, w, 2 + 2*ModalPadY + lines + 2
}

func (d *confirmModal) resolve(m *Model, ok bool) {
	m.closeModal()
	if d.answer != nil {
		d.answer(ok)
	}
}

func (d *confirmModal) buttons(m *Model) []ButtonSpec {
	label := d.opts.ConfirmLabel
	if label == "" {
		label = "Confirm"
	}
	return []ButtonSpec{
		{Key: "y", Label: label, ID: "dialog:confirm", Danger: d.opts.Danger, OnPress: func() { d.resolve(m, true) }},
		{Key: "Esc", Label: "Cancel", ID: "dialog:cancel", OnPress: func() { d.resolve(m, false) }},
	}
}

func (d *confirmModal) draw(m *Model, ctx *Context, c *Canvas, inner Rect) {
	y := inner.Y
	for _, l := range Wrap(d.opts.Message, inner.W) {
		c.Text(inner.X, y, inner.W, l, Fg(ctx.Theme().Text))
		y++
	}
	buttonRow(ctx, c, inner.X, y+1, inner.W, d.buttons(m), d.focus)
}

func (d *confirmModal) key(m *Model, k tea.KeyPressMsg) {
	switch k.String() {
	case "y":
		d.resolve(m, true)
	case "n", "esc":
		d.resolve(m, false)
	case "left", "right", "tab", "shift+tab":
		d.focus = nextFocus(d.focus, 2, 1)
	case "enter":
		d.buttons(m)[d.focus].OnPress()
	}
}

func (d *confirmModal) paste(*Model, string) {}

func (d *confirmModal) cancel(m *Model) { d.resolve(m, false) }

// ------------------------------------------------------------------- prompt

type promptModal struct {
	opts   PromptOptions
	answer func(string, bool)
	value  []rune
	cursor int
	err    string
	focus  int // 0 field, 1 OK, 2 Cancel
}

func newPrompt(opts PromptOptions, answer func(string, bool)) *promptModal {
	v := []rune(opts.Initial)
	return &promptModal{opts: opts, answer: answer, value: v, cursor: len(v)}
}

func (d *promptModal) layout(m *Model) (string, IconName, int, int) {
	icon := IconSettings
	if d.opts.Secret {
		icon = IconVault
	}
	return d.opts.Title, icon, 60, 2 + 2*ModalPadY + 1 + 3 + 1 + 2
}

func (d *promptModal) finish(m *Model, value string, ok bool) {
	// Wipe the typed value from the dialog before handing it over.
	for i := range d.value {
		d.value[i] = 0
	}
	d.value = nil
	m.closeModal()
	if d.answer != nil {
		d.answer(value, ok)
	}
}

func (d *promptModal) submit(m *Model) {
	value := string(d.value)
	if d.opts.Validate != nil {
		if msg := d.opts.Validate(value); msg != "" {
			d.err = msg
			return
		}
	}
	d.finish(m, value, true)
}

func (d *promptModal) buttons(m *Model) []ButtonSpec {
	return []ButtonSpec{
		{Key: "Enter", Label: "OK", ID: "dialog:ok", OnPress: func() { d.submit(m) }},
		{Key: "Esc", Label: "Cancel", ID: "dialog:cancel", OnPress: func() { d.finish(m, "", false) }},
	}
}

func (d *promptModal) draw(m *Model, ctx *Context, c *Canvas, inner Rect) {
	th := ctx.Theme()
	c.Text(inner.X, inner.Y, inner.W, d.opts.Label, Fg(th.TextDim))
	box := Rect{X: inner.X, Y: inner.Y + 1, W: inner.W, H: 3}
	border := Fg(th.Border)
	if d.focus == 0 {
		border = Fg(th.BorderActive)
	}
	field := Style{FG: th.FormText, BG: th.FormBackground}
	c.Fill(box.Inset(1, 1), field)
	c.Box(box, border, nil, ctx.Icons().Name == "ascii")
	c.Zone(Zone{Rect: box, ID: "dialog:field", Modal: true, Click: func() { d.focus = 0 }})
	area := box.Inset(2, 1)
	shown := d.value
	if d.opts.Secret {
		shown = []rune(strings.Repeat("•", len(d.value)))
	}
	if len(shown) == 0 && d.opts.Placeholder != "" {
		c.Text(area.X+1, area.Y, area.W-1, d.opts.Placeholder, Style{FG: th.TextDim, BG: th.FormBackground})
	}
	// Keep the cursor visible by scrolling the text horizontally in display cells.
	start := 0
	for start < d.cursor {
		prefixW := TextWidth(string(shown[start:d.cursor]))
		cursorW := 1
		if d.cursor < len(shown) {
			if w := TextWidth(string(shown[d.cursor])); w > 0 {
				cursorW = w
			}
		}
		if prefixW+cursorW <= area.W {
			break
		}
		start++
	}
	col := 0
	for idx := start; idx <= len(shown) && col < area.W; idx++ {
		ch := " "
		if idx < len(shown) {
			ch = string(shown[idx])
		}
		w := TextWidth(ch)
		if w == 0 {
			w = 1
		}
		if col+w > area.W {
			break
		}
		st := field
		if d.focus == 0 && idx == d.cursor {
			st.Reverse = true
		}
		if ch != " " || st.Reverse {
			c.Text(area.X+col, area.Y, area.W-col, ch, st)
		}
		col += w
	}
	if d.err != "" {
		c.Text(inner.X, inner.Y+4, inner.W, WithIcon(ctx.Icons(), IconError, d.err), Fg(th.Error))
	}
	focus := -1
	if d.focus > 0 {
		focus = d.focus - 1
	}
	buttonRow(ctx, c, inner.X, inner.Y+6, inner.W, d.buttons(m), focus)
}

func (d *promptModal) insert(text string) {
	r := []rune(text)
	d.value = append(d.value[:d.cursor], append(r, d.value[d.cursor:]...)...)
	d.cursor += len(r)
	d.err = ""
}

func (d *promptModal) key(m *Model, k tea.KeyPressMsg) {
	switch s := k.String(); s {
	case "esc":
		d.finish(m, "", false)
	case "tab":
		d.focus = nextFocus(d.focus, 3, 1)
	case "shift+tab":
		d.focus = nextFocus(d.focus, 3, -1)
	case "enter":
		if d.focus == 2 {
			d.finish(m, "", false)
		} else {
			d.submit(m)
		}
	case "backspace":
		if d.focus == 0 && d.cursor > 0 {
			d.value = append(d.value[:d.cursor-1], d.value[d.cursor:]...)
			d.cursor--
			d.err = ""
		}
	case "delete":
		if d.focus == 0 && d.cursor < len(d.value) {
			d.value = append(d.value[:d.cursor], d.value[d.cursor+1:]...)
		}
	case "ctrl+u":
		d.value, d.cursor, d.err = nil, 0, ""
	case "left":
		if d.focus == 0 {
			d.cursor = max(0, d.cursor-1)
		} else {
			d.focus = nextFocus(d.focus-1, 2, -1) + 1
		}
	case "right":
		if d.focus == 0 {
			d.cursor = min(len(d.value), d.cursor+1)
		} else {
			d.focus = nextFocus(d.focus-1, 2, 1) + 1
		}
	case "home", "ctrl+a":
		d.cursor = 0
	case "end", "ctrl+e":
		d.cursor = len(d.value)
	default:
		if d.focus == 0 && k.Text != "" && k.Mod&^tea.ModShift == 0 {
			d.insert(k.Text)
		}
	}
}

func (d *promptModal) paste(m *Model, text string) {
	d.focus = 0
	d.insert(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(text))
}

func (d *promptModal) cancel(m *Model) { d.finish(m, "", false) }

// ------------------------------------------------------------- choose list

// pickList is the scrolling list shared by choose and the palette.
type pickList struct {
	selected int
	offset   int
}

func (p *pickList) move(delta, n int) {
	if n == 0 {
		return
	}
	p.selected = min(max(0, p.selected+delta), n-1)
}

func (p *pickList) keys(s string, n, page int, vim bool) bool {
	switch s {
	case "up":
		p.move(-1, n)
	case "down":
		p.move(1, n)
	case "k":
		if !vim {
			return false
		}
		p.move(-1, n)
	case "j":
		if !vim {
			return false
		}
		p.move(1, n)
	case "pgup":
		p.move(-page, n)
	case "pgdown":
		p.move(page, n)
	case "home":
		p.selected = 0
	case "end":
		p.selected = max(0, n-1)
	default:
		return false
	}
	return true
}

func (p *pickList) draw(ctx *Context, c *Canvas, r Rect, labels []string, hints []string, run func(int)) {
	th := ctx.Theme()
	n := len(labels)
	if p.selected < p.offset {
		p.offset = p.selected
	}
	if r.H > 0 && p.selected >= p.offset+r.H {
		p.offset = p.selected - r.H + 1
	}
	for i := 0; i < r.H && p.offset+i < n; i++ {
		idx := p.offset + i
		y := r.Y + i
		id := "dialog:item:" + itoa(idx)
		st := Fg(th.Text)
		if idx == p.selected {
			st = Style{FG: th.Accent, BG: th.SurfaceHigh, Bold: true}
			c.Fill(Rect{X: r.X, Y: y, W: r.W, H: 1}, Style{FG: DefaultColor, BG: th.SurfaceHigh})
			c.Text(r.X, y, 1, Glyphs.Select, st)
		} else if ctx.Hovered(id) {
			st = Fg(th.Accent)
		}
		hintW := 0
		if hints != nil && hints[idx] != "" {
			hintW = TextWidth(hints[idx])
			c.Line(r.X+r.W-hintW, y, hintW, Line{ShortcutBadge(th, hints[idx])})
			hintW++
		}
		c.Text(r.X+2, y, r.W-2-hintW, FitText(labels[idx], r.W-2-hintW, false), st)
		c.Zone(Zone{Rect: Rect{X: r.X, Y: y, W: r.W, H: 1}, ID: id, Modal: true, Click: func() { run(idx) }})
	}
	c.Zone(Zone{Rect: r, Modal: true, Wheel: func(d int) { p.move(d, n) }})
}

type chooseModal struct {
	opts   ChooseOptions
	answer func(int, bool)
	list   pickList
}

func newChoose(opts ChooseOptions, answer func(int, bool)) *chooseModal {
	d := &chooseModal{opts: opts, answer: answer}
	d.list.selected = min(max(0, opts.Initial), max(0, len(opts.Items)-1))
	return d
}

func (d *chooseModal) visible() int { return max(1, min(len(d.opts.Items), 10)) }

func (d *chooseModal) layout(m *Model) (string, IconName, int, int) {
	longest := 0
	for _, it := range d.opts.Items {
		longest = max(longest, TextWidth(it))
	}
	return d.opts.Title, IconList, max(40, min(70, longest+10)), d.visible() + 2 + 2*ModalPadY + 2
}

func (d *chooseModal) resolve(m *Model, i int, ok bool) {
	m.closeModal()
	if d.answer != nil {
		d.answer(i, ok)
	}
}

func (d *chooseModal) draw(m *Model, ctx *Context, c *Canvas, inner Rect) {
	list := Rect{X: inner.X, Y: inner.Y, W: inner.W, H: min(d.visible(), inner.H-2)}
	d.list.draw(ctx, c, list, d.opts.Items, nil, func(i int) { d.resolve(m, i, true) })
	th := ctx.Theme()
	c.Line(inner.X, inner.Y+inner.H-1, inner.W, Line{
		ShortcutBadge(th, "↑↓"), {Text: " move  ", Style: Fg(th.TextDim)},
		ShortcutBadge(th, "Enter"), {Text: " choose  ", Style: Fg(th.TextDim)},
		ShortcutBadge(th, "Esc"), {Text: " cancel", Style: Fg(th.TextDim)},
	})
}

func (d *chooseModal) key(m *Model, k tea.KeyPressMsg) {
	s := k.String()
	switch s {
	case "esc":
		d.resolve(m, 0, false)
	case "enter":
		if len(d.opts.Items) > 0 {
			d.resolve(m, d.list.selected, true)
		}
	case "tab":
		d.list.move(1, len(d.opts.Items))
	case "shift+tab":
		d.list.move(-1, len(d.opts.Items))
	default:
		d.list.keys(s, len(d.opts.Items), d.visible(), true)
	}
}

func (d *chooseModal) paste(*Model, string) {}

func (d *chooseModal) cancel(m *Model) { d.resolve(m, 0, false) }

// ------------------------------------------------------------------- secret

type secretModal struct {
	opts  SecretOptions
	done  func()
	shown bool
	focus int // 0 Copy, 1 Show/Hide, 2 Close
}

func newSecret(opts SecretOptions, done func()) *secretModal {
	return &secretModal{opts: opts, done: done}
}

func (d *secretModal) inner() int {
	return max(52, min(72, TextWidth(d.opts.Value)+12)) - 2 - 2*ModalPadX
}

func (d *secretModal) layout(m *Model) (string, IconName, int, int) {
	w := max(52, min(72, TextWidth(d.opts.Value)+12))
	msg := len(Wrap(d.opts.Message, d.inner()))
	warn := len(Wrap(secretWarning, d.inner()-2))
	return d.opts.Title, IconVault, w, 2 + 2*ModalPadY + msg + 1 + 3 + warn + 2
}

const secretWarning = "It is not shown again: copy it or note it now."

func (d *secretModal) close(m *Model) {
	d.opts.Value = ""
	d.shown = false
	m.closeModal()
	if d.done != nil {
		d.done()
	}
}

func (d *secretModal) copy(m *Model) {
	m.pending = append(m.pending, tea.SetClipboard(d.opts.Value))
	m.toast("Sent to the terminal clipboard (OSC 52). Paste it to make sure it arrived.", ToneOK)
}

func (d *secretModal) buttons(m *Model) []ButtonSpec {
	toggle := "Show"
	if d.shown {
		toggle = "Hide"
	}
	return []ButtonSpec{
		{Key: "c", Label: "Copy", ID: "dialog:copy", OnPress: func() { d.copy(m) }},
		{Key: "v", Label: toggle, ID: "dialog:toggle", OnPress: func() { d.shown = !d.shown }},
		{Key: "Esc", Label: "Close", ID: "dialog:close", OnPress: func() { d.close(m) }},
	}
}

func (d *secretModal) draw(m *Model, ctx *Context, c *Canvas, inner Rect) {
	th := ctx.Theme()
	y := inner.Y
	for _, l := range Wrap(d.opts.Message, inner.W) {
		c.Text(inner.X, y, inner.W, l, Fg(th.Text))
		y++
	}
	y++
	box := Rect{X: inner.X, Y: y, W: inner.W, H: 3}
	field := Style{FG: th.FormText, BG: th.FormBackground}
	c.Fill(box.Inset(1, 1), field)
	c.Box(box, Fg(th.Border), nil, ctx.Icons().Name == "ascii")
	value := strings.Repeat("•", min(utf8.RuneCountInString(d.opts.Value), box.W-4))
	if d.shown {
		value = d.opts.Value
	}
	c.Text(box.X+2, box.Y+1, box.W-4, value, field)
	y += 3
	for _, l := range Wrap(secretWarning, inner.W-2) {
		c.Text(inner.X, y, inner.W, WithIcon(ctx.Icons(), IconWarn, l), Fg(th.Warn))
		y++
	}
	buttonRow(ctx, c, inner.X, y+1, inner.W, d.buttons(m), d.focus)
}

func (d *secretModal) key(m *Model, k tea.KeyPressMsg) {
	switch k.String() {
	case "c":
		d.copy(m)
	case "v":
		d.shown = !d.shown
	case "esc":
		d.close(m)
	case "tab", "right":
		d.focus = nextFocus(d.focus, 3, 1)
	case "shift+tab", "left":
		d.focus = nextFocus(d.focus, 3, -1)
	case "enter":
		d.buttons(m)[d.focus].OnPress()
	}
}

func (d *secretModal) paste(*Model, string) {}

func (d *secretModal) cancel(m *Model) { d.close(m) }

// ------------------------------------------------------------------ palette

type paletteModal struct {
	entries []PaletteEntry
	query   string
	list    pickList
}

func (d *paletteModal) filtered() []PaletteEntry {
	out := []PaletteEntry{}
	for _, e := range d.entries {
		if Matches(d.query, e.Label) {
			out = append(out, e)
		}
	}
	return out
}

func (d *paletteModal) visible() int { return max(1, min(len(d.entries), 10)) }

func (d *paletteModal) layout(m *Model) (string, IconName, int, int) {
	return "Commands", IconKeyboard, 64, d.visible() + 2 + 2*ModalPadY + 2
}

func (d *paletteModal) run(m *Model, e PaletteEntry) {
	m.closeModal()
	if e.Run != nil {
		e.Run()
	}
}

func (d *paletteModal) draw(m *Model, ctx *Context, c *Canvas, inner Rect) {
	th := ctx.Theme()
	query := d.query
	c.Line(inner.X, inner.Y, inner.W, Line{
		{Text: Glyphs.Select + " ", Style: Fg(th.Accent)},
		{Text: query, Style: Fg(th.Text)},
		{Text: " ", Style: Style{FG: th.Text, BG: DefaultColor, Reverse: true}},
	})
	if query == "" {
		c.Text(inner.X+3, inner.Y, inner.W-3, "Type to filter", Fg(th.TextDim))
	}
	items := d.filtered()
	labels := make([]string, len(items))
	hints := make([]string, len(items))
	for i, e := range items {
		labels[i] = WithIcon(ctx.Icons(), e.Icon, e.Label)
		if e.Icon == "" {
			labels[i] = e.Label
		}
		hints[i] = e.Hint
	}
	list := Rect{X: inner.X, Y: inner.Y + 2, W: inner.W, H: inner.H - 2}
	if len(items) == 0 {
		c.Text(list.X+2, list.Y, list.W-2, "No command matches. Backspace edits the search.", Fg(th.TextDim))
		return
	}
	d.list.draw(ctx, c, list, labels, hints, func(i int) { d.run(m, items[i]) })
}

func (d *paletteModal) key(m *Model, k tea.KeyPressMsg) {
	s := k.String()
	items := d.filtered()
	switch s {
	case "esc":
		m.closeModal()
	case "enter":
		if len(items) > 0 {
			d.run(m, items[d.list.selected])
		}
	case "backspace":
		if r := []rune(d.query); len(r) > 0 {
			d.query = string(r[:len(r)-1])
			d.list = pickList{}
		}
	case "ctrl+u":
		d.query, d.list = "", pickList{}
	case "tab":
		d.list.move(1, len(items))
	case "shift+tab":
		d.list.move(-1, len(items))
	default:
		if d.list.keys(s, len(items), d.visible(), false) {
			return
		}
		if k.Text != "" && k.Mod&^tea.ModShift == 0 {
			d.query += k.Text
			d.list = pickList{}
		}
	}
}

func (d *paletteModal) paste(m *Model, text string) {
	d.query += strings.ReplaceAll(text, "\n", " ")
	d.list = pickList{}
}

func (d *paletteModal) cancel(m *Model) { m.closeModal() }

// --------------------------------------------------------------------- help

type helpModal struct {
	sections []HelpSection
	sel      int // index among runnable rows
	offset   int
}

func (d *helpModal) runnable() []HelpRow {
	out := []HelpRow{}
	for _, s := range d.sections {
		for _, r := range s.Rows {
			if r.Run != nil {
				out = append(out, r)
			}
		}
	}
	return out
}

func (d *helpModal) lineCount() int {
	n := 0
	for i, s := range d.sections {
		if i > 0 {
			n++
		}
		n += 1 + len(s.Rows)
	}
	return n
}

func (d *helpModal) layout(m *Model) (string, IconName, int, int) {
	return "Keys", IconHelp, 62, d.lineCount() + 2 + 2*ModalPadY
}

func (d *helpModal) draw(m *Model, ctx *Context, c *Canvas, inner Rect) {
	th := ctx.Theme()
	type row struct {
		line  Line
		run   func()
		index int
	}
	var rows []row
	runIndex := 0
	for i, s := range d.sections {
		if i > 0 {
			rows = append(rows, row{index: -1})
		}
		rows = append(rows, row{line: L(s.Title, Style{FG: th.TextDim, BG: DefaultColor, Bold: true}), index: -1})
		for _, r := range s.Rows {
			key := ShortcutBadge(th, r.Key)
			if r.Literal {
				key = Seg{Text: r.Key, Style: Fg(th.Accent)}
			}
			pad := max(1, 18-TextWidth(r.Key))
			desc := r.Description
			if r.Icon != "" {
				desc = WithIcon(ctx.Icons(), r.Icon, desc)
			}
			idx := -1
			st := Fg(th.Text)
			if r.Run != nil {
				idx = runIndex
				if runIndex == d.sel {
					st = Style{FG: th.Accent, BG: DefaultColor, Bold: true, Underline: true}
				}
				runIndex++
			}
			rows = append(rows, row{line: Line{key, {Text: strings.Repeat(" ", pad) + desc, Style: st}}, run: r.Run, index: idx})
		}
	}
	// Keep the selected row visible when the help is taller than the screen.
	for i, r := range rows {
		if r.index == d.sel && d.sel >= 0 {
			if i < d.offset {
				d.offset = i
			}
			if i >= d.offset+inner.H {
				d.offset = i - inner.H + 1
			}
		}
	}
	d.offset = min(d.offset, max(0, len(rows)-inner.H))
	for i := 0; i < inner.H && d.offset+i < len(rows); i++ {
		r := rows[d.offset+i]
		y := inner.Y + i
		c.Line(inner.X, y, inner.W, r.line)
		if r.run != nil {
			run := r.run
			c.Zone(Zone{Rect: Rect{X: inner.X, Y: y, W: inner.W, H: 1}, ID: "help:" + itoa(r.index), Modal: true, Click: func() {
				m.closeModal()
				run()
			}})
		}
	}
	c.Zone(Zone{Rect: inner, Modal: true, Wheel: func(delta int) {
		d.offset = min(max(0, d.offset+delta), max(0, len(rows)-inner.H))
	}})
}

func (d *helpModal) key(m *Model, k tea.KeyPressMsg) {
	rows := d.runnable()
	switch k.String() {
	case "esc", "?", "q":
		m.closeModal()
	case "down", "j", "tab":
		if len(rows) > 0 {
			d.sel = nextFocus(d.sel, len(rows), 1)
		}
	case "up", "k", "shift+tab":
		if len(rows) > 0 {
			d.sel = nextFocus(d.sel, len(rows), -1)
		}
	case "enter":
		if d.sel >= 0 && d.sel < len(rows) {
			m.closeModal()
			rows[d.sel].Run()
		}
	}
}

func (d *helpModal) paste(*Model, string) {}

func (d *helpModal) cancel(m *Model) { m.closeModal() }

// ------------------------------------------------------------------- toasts

type toast struct {
	id      int
	message string
	tone    NotifyTone
	slide   int
}

type toastExpireMsg struct{ id int }

// drawToasts stacks the toasts at the bottom right, newest at the bottom.
func (m *Model) drawToasts(ctx *Context, c *Canvas) {
	th := m.theme
	bottom := m.height - 2
	for i := len(m.toasts) - 1; i >= 0; i-- {
		t := m.toasts[i]
		icon := IconOK
		switch t.tone {
		case ToneInfo:
			icon = IconAbout
		case ToneWarn:
			icon = IconWarn
		case ToneError:
			icon = IconError
		}
		text := WithIcon(m.icons, icon, t.message)
		w := min(max(24, TextWidth(text)+2+2*ModalPadX), max(24, m.width-4))
		w = min(w, m.width)
		lines := Wrap(text, max(1, w-2-2*ModalPadX))
		h := len(lines) + 2 + 2*ModalPadY
		x := m.width - 1 - w + t.slide*2
		y := bottom - h
		if y < 0 {
			break
		}
		r := Rect{X: x, Y: y, W: w, H: h}
		c.Fill(r, Style{FG: DefaultColor, BG: th.SurfaceHigh})
		c.Box(r, Fg(th.ToneColor(t.tone)), nil, m.icons.Name == "ascii")
		for j, l := range lines {
			c.Text(r.X+1+ModalPadX, r.Y+1+ModalPadY+j, r.W-2-2*ModalPadX, l, Style{FG: th.Text, BG: th.SurfaceHigh})
		}
		id := t.id
		c.Zone(Zone{Rect: r, ID: "toast:" + itoa(id), Click: func() { m.dropToast(id) }})
		bottom = y
	}
}

func (m *Model) toast(message string, tone NotifyTone) {
	m.toastSeq++
	t := &toast{id: m.toastSeq, message: message, tone: tone}
	if m.motion {
		t.slide = 2
		m.after(30*time.Millisecond, slideMsg{})
	}
	m.toasts = append(m.toasts, t)
	for len(m.toasts) > maxToasts {
		m.toasts = m.toasts[1:]
	}
	m.after(ToastDuration, toastExpireMsg{id: t.id})
}

func (m *Model) dropToast(id int) {
	for i, t := range m.toasts {
		if t.id == id {
			m.toasts = append(m.toasts[:i], m.toasts[i+1:]...)
			return
		}
	}
}
