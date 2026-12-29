// Context handed to screens: theme, icons, layout and the services of the
// shell (navigation, toasts, status, dialogs, clipboard, async work).
//
// Every method only records what to do; the shell turns the records into
// tea.Cmd values at the end of Update. Dialogs answer through callbacks,
// because Bubble Tea never waits inside Update.
package tui

import (
	tea "charm.land/bubbletea/v2"
)

// Context is the view a screen has of the shell. It is valid only during
// the call that received it.
type Context struct {
	m      *Model
	screen Screen
}

// Theme returns the active theme.
func (c *Context) Theme() Theme { return c.m.theme }

// Icons returns the active icon set.
func (c *Context) Icons() IconSet { return c.m.icons }

// Layout returns the current width class.
func (c *Context) Layout() Layout { return c.m.layout }

// Space returns the spacing tokens of the current width class.
func (c *Context) Space() Spacing { return SpacingFor(c.m.layout) }

// Motion reports whether `tui.motion` allows short animations.
func (c *Context) Motion() bool { return c.m.motion }

// Width returns the terminal width in cells.
func (c *Context) Width() int { return c.m.width }

// Height returns the terminal height in cells.
func (c *Context) Height() int { return c.m.height }

// GoTo switches to the tab with the given id.
func (c *Context) GoTo(id string) {
	for i, s := range c.m.screens {
		if s.ID() == id {
			c.m.show(i)
			return
		}
	}
}

// Refresh rebuilds the active screen from scratch (OnLeave, Mount, OnEnter).
//
// A screen that is no longer open ignores it: opening it again mounts it.
func (c *Context) Refresh() {
	if c.screen != nil && c.m.current() != c.screen {
		return
	}
	c.m.refresh()
}

// Notify shows a toast at the bottom right for a few seconds.
func (c *Context) Notify(message string, tone NotifyTone) { c.m.toast(message, tone) }

// Status sets the text at the left of the status bar for this screen.
func (c *Context) Status(text string) {
	if c.screen != nil {
		c.m.statuses[c.screen.ID()] = text
	}
}

// Confirm opens a yes/no dialog; answer receives true on confirm.
func (c *Context) Confirm(opts ConfirmOptions, answer func(ok bool)) {
	c.m.openModal(newConfirm(opts, answer))
}

// Prompt opens a text dialog; answer receives the value and ok=false on Esc.
func (c *Context) Prompt(opts PromptOptions, answer func(value string, ok bool)) {
	c.m.openModal(newPrompt(opts, answer))
}

// Choose opens a choice dialog; answer receives the index and ok=false on Esc.
func (c *Context) Choose(opts ChooseOptions, answer func(index int, ok bool)) {
	c.m.openModal(newChoose(opts, answer))
}

// Secret shows a one-time secret; done runs when the dialog closes.
func (c *Context) Secret(opts SecretOptions, done func()) {
	c.m.openModal(newSecret(opts, done))
}

// Copy sends text to the terminal clipboard through OSC 52 and shows a toast.
// OSC 52 never confirms the write, so the toast asks to paste and check.
func (c *Context) Copy(text, what string) {
	c.m.pending = append(c.m.pending, tea.SetClipboard(text))
	c.m.toast(what+" sent to the clipboard (OSC 52)", ToneOK)
}

// Async runs work as a tea.Cmd and hands its result to Screen.Update. The
// result is dropped when the screen was left or rebuilt in the meantime.
func (c *Context) Async(work func() any) {
	if c.screen == nil {
		return
	}
	id := c.screen.ID()
	gen := c.m.gens[id]
	c.m.pending = append(c.m.pending, func() tea.Msg {
		return asyncMsg{screen: id, gen: gen, payload: work()}
	})
}

// Do runs work that changes data outside the event loop. Unlike Async, the
// answer always reaches the screen, even when it was left or reloaded in the
// meantime: a new secret shown once must never be dropped.
func (c *Context) Do(work func() any) {
	if c.screen == nil {
		return
	}
	target := c.screen
	c.m.pending = append(c.m.pending, func() tea.Msg {
		return doneMsg{target: target, payload: work()}
	})
}

// Quit closes the TUI.
func (c *Context) Quit() { c.m.quit() }

// Focused reports whether the control with this id has the keyboard focus.
func (c *Context) Focused(id string) bool { return c.m.modal == nil && c.m.focusID == id }

// Hovered reports whether the pointer is over the zone with this id.
func (c *Context) Hovered(id string) bool { return id != "" && c.m.hoverID == id }

// Frame returns the animation frame counter for spinners.
func (c *Context) Frame() int { return c.m.frame }

// Animate asks the shell for animation frames while something moves. Frames
// stop when no render asks for them and while the window is in the background.
func (c *Context) Animate() { c.m.animWanted = true }

// Focus moves the keyboard focus to the control with this id.
func (c *Context) Focus(id string) { c.m.focusID = id }
