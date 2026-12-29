// Package screens holds the tabs of the TUI, one file per screen.
//
// The order of All is the order of the tabs. To add a tab, create
// `screens/<id>.go` with a type that implements tui.Screen and append it
// here; when its id is a valid initial tab, add it to `tui.initialTab` in
// internal/config/settings.go and to `--tab` in internal/cli/commands/tui.go.
//
// Screens use the same functions as the CLI: config.ReadSettings,
// config.VaultStatus, config.SetCredential, the about collector and the
// embedded documentation. Collectors that live in internal/cli/commands
// arrive through Deps, so this package does not import the command tree.
package screens

import (
	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/tui"
)

// AboutInfo is the data of the `about` command, shown by the About tab.
type AboutInfo struct {
	Bin         string
	Title       string
	Version     string
	Description string
	Author      string
	Site        string
	Repository  string
	License     string
	Executable  string
	Runtime     string
	Platform    string
	PID         int
	DataDir     string
	Links       []app.Link
	Credits     []app.Credit
}

// Deps are the collectors shared with the CLI and the MCP server.
type Deps struct {
	// About returns the same data as `<bin> about`.
	About func() AboutInfo
	// SkillText returns one topic of the embedded documentation.
	SkillText func(topic string) (string, error)
	// Topics are the documentation topics, in order.
	Topics []string
}

// IDs are the screen ids in tab order, accepted by tui.initialTab and --tab.
var IDs = []string{"overview", "settings", "credentials", "docs", "about", "server", "access"}

// All returns a fresh set of screens in tab order.
func All(d Deps) []tui.Screen {
	return []tui.Screen{
		NewOverview(),
		NewSettings(),
		NewCredentials(),
		NewDocs(d),
		NewAbout(d),
		NewServer(),
		NewAccess(),
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return itoa(n) + " " + word + "s"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	b := []byte{}
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func errText(err error, fallback string) string {
	if err == nil || err.Error() == "" {
		return fallback
	}
	return err.Error()
}
