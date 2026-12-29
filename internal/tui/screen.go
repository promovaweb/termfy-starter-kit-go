// Contract of a TUI screen (tab).
//
// Each screen lives in `screens/<id>.go`, implements Screen and is listed in
// `screens/registry.go`; the order of the list is the order of the tabs.
//
// Every interaction has a key, a mouse path and a palette entry. A screen
// declares its commands in Actions: the shell runs each one by key, shows it
// in the key bar, in the help box and in the command palette (Ctrl+K), and
// runs it on a click. Clickable elements inside the content (rows, buttons)
// call the same function an action calls.
//
// Bubble Tea's rule holds: Update never blocks. A screen that reads files,
// decrypts the vault or renders Markdown does it in ctx.Async, which runs
// the work as a tea.Cmd and hands the result to Screen.Update. A result that
// arrives after the screen was left or rebuilt is discarded by the shell.
//
// The shell owns layout and dialogs. Screens read ctx.Layout() to compose
// for the current width, ask with ctx.Confirm, ctx.Prompt and ctx.Choose,
// hand a one-time secret to ctx.Secret, report with ctx.Notify and
// ctx.Status, and list files in Watch to be refreshed when another process
// changes them.
package tui

// NotifyTone is the tone of a toast.
type NotifyTone string

// Toast tones.
const (
	ToneInfo  NotifyTone = "info"
	ToneOK    NotifyTone = "ok"
	ToneWarn  NotifyTone = "warn"
	ToneError NotifyTone = "error"
)

// Layout is the width class: wide from 120 columns, medium from 80,
// compact below. Below 60×16 the shell shows "Terminal too small" instead.
type Layout string

// Width classes.
const (
	LayoutWide    Layout = "wide"
	LayoutMedium  Layout = "medium"
	LayoutCompact Layout = "compact"
)

// ConfirmOptions configure a yes/no dialog.
type ConfirmOptions struct {
	Title   string
	Message string
	// ConfirmLabel is the label of the confirm button; "Confirm" by default.
	ConfirmLabel string
	// Danger paints the confirm button with the error color.
	Danger bool
}

// PromptOptions configure a one-line text dialog.
type PromptOptions struct {
	Title       string
	Label       string
	Initial     string
	Placeholder string
	// Secret shows bullets; the typed value never reaches a frame.
	Secret bool
	// Validate returns a message to keep the dialog open, or "" to accept.
	Validate func(string) string
}

// ChooseOptions configure a single-choice dialog.
type ChooseOptions struct {
	Title   string
	Items   []string
	Initial int
}

// SecretOptions configure the one-time secret dialog. The value starts
// hidden; it reaches the frame only after `v` and leaves the dialog's memory
// when it closes.
type SecretOptions struct {
	Title   string
	Message string
	Value   string
}

// Action is a command reachable by key, mouse, help and palette.
type Action struct {
	// Keys are Bubble Tea key strings ("r", "enter", "delete", "pgup", "G").
	Keys []string
	// Label is the key shown in the bar and help; the first key by default.
	Label string
	// Description is the short verb shown next to the key and searched by the palette.
	Description string
	Icon        IconName
	// Hidden keeps the action out of the key bar (still in help, palette and keys).
	Hidden bool
	Run    func(ctx *Context)
}

// KeyLabel returns the label shown for the action key.
func (a Action) KeyLabel() string {
	if a.Label != "" {
		return a.Label
	}
	if len(a.Keys) > 0 {
		return a.Keys[0]
	}
	return ""
}

// Screen is one tab of the TUI.
type Screen interface {
	// ID is stable and used by tui.initialTab and --tab.
	ID() string
	// Title is the short tab title.
	Title() string
	// Icon is shown in the tab, the help and the palette.
	Icon() IconName
	// Description is shown in the help and the palette.
	Description() string
	// Actions are the commands of the screen.
	Actions() []Action
	// Watch lists files whose change on disk refreshes the screen.
	Watch() []string
	// Mount (re)builds the state: on first display, on refresh and when the
	// width class changes. Slow work goes through ctx.Async.
	Mount(ctx *Context)
	// Render draws the screen into area. It must not block or change files.
	Render(ctx *Context, c *Canvas, area Rect)
	// Update receives the results of ctx.Async.
	Update(ctx *Context, msg any)
	// OnEnter runs when the tab is shown.
	OnEnter(ctx *Context)
	// OnLeave runs when the tab is hidden, rebuilt or the TUI closes.
	OnLeave(ctx *Context)
	// OnPause runs when the terminal window loses focus; stop timers here.
	OnPause(ctx *Context)
	// OnResume runs when the terminal window gets the focus back.
	OnResume(ctx *Context)
}

// BaseScreen gives no-op lifecycle methods to embed in a screen.
type BaseScreen struct{}

// Actions returns no actions.
func (BaseScreen) Actions() []Action { return nil }

// Watch returns no files.
func (BaseScreen) Watch() []string { return nil }

// Update ignores async results.
func (BaseScreen) Update(*Context, any) {}

// OnEnter does nothing.
func (BaseScreen) OnEnter(*Context) {}

// OnLeave does nothing.
func (BaseScreen) OnLeave(*Context) {}

// OnPause does nothing.
func (BaseScreen) OnPause(*Context) {}

// OnResume does nothing.
func (BaseScreen) OnResume(*Context) {}
