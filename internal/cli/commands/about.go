// Package commands implements the built-in CLI commands and wires the root
// command registry.
//
// `about` command: binary metadata, version, runtime, platform and credits.
package commands

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

// AboutInfo is the structured payload returned by `about`, MCP and the TUI About tab.
type AboutInfo struct {
	Bin         string       `json:"bin"`
	Title       string       `json:"title"`
	Version     string       `json:"version"`
	Description string       `json:"description"`
	Author      string       `json:"author"`
	Site        string       `json:"site"`
	Repository  string       `json:"repository"`
	License     string       `json:"license"`
	Executable  string       `json:"executable"`
	Runtime     string       `json:"runtime"`
	Platform    string       `json:"platform"`
	PID         int          `json:"pid"`
	DataDir     string       `json:"dataDir"`
	Links       []app.Link   `json:"links"`
	Credits     []app.Credit `json:"credits"`
}

// AboutData collects runtime and manifest metadata for `about`, MCP and TUI.
func AboutData() AboutInfo {
	m := app.GetManifest()
	links := append([]app.Link{}, m.Links...)
	execPath, err := os.Executable()
	if err != nil {
		execPath = m.Bin
	}
	return AboutInfo{
		Bin:         m.Bin,
		Title:       m.Title,
		Version:     m.Version,
		Description: m.Description,
		Author:      m.Author,
		Site:        m.Site,
		Repository:  m.Repository,
		License:     m.License,
		Executable:  execPath,
		Runtime:     "Go " + strings.TrimPrefix(runtime.Version(), "go"),
		Platform:    runtime.GOOS + "-" + runtime.GOARCH,
		PID:         os.Getpid(),
		DataDir:     config.BaseDir(),
		Links:       links,
		Credits:     app.Credits(),
	}
}

// linkRows renders the manifest links for the text output of `about`.
func linkRows(d AboutInfo) [][2]string {
	if len(d.Links) == 0 {
		return [][2]string{{"Links", "-"}}
	}
	rows := make([][2]string, len(d.Links))
	for i, l := range d.Links {
		rows[i] = [2]string{l.Label, l.URL}
	}
	return rows
}

func orDash(value string) string {
	if value == "" {
		return "-"
	}
	return value
}

// AboutCommand returns the declarative `about` command definition.
func AboutCommand() *cli.Command {
	m := app.GetManifest()
	return &cli.Command{
		Name:        "about",
		Description: "Show version, executable, runtime, platform and credits.",
		Examples:    []string{m.Bin + " about", m.Bin + " about --json"},
		Run: func(_ *cli.Context) (cli.Result, error) {
			d := AboutData()
			return cli.Result{
				Data: d,
				TextFunc: func() string {
					creditRows := make([][2]string, len(d.Credits))
					for i, c := range d.Credits {
						creditRows[i] = [2]string{c.Name, fmt.Sprintf("%s %s", c.Role, cli.Color.Dim(c.URL))}
					}
					return cli.Blocks(
						fmt.Sprintf("%s %s\n%s", cli.Color.Strong(d.Title), cli.Color.Dim("v"+d.Version), d.Description),
						cli.Blocks(
							cli.Section("Binary"),
							cli.Table([][2]string{
								{"Executable", d.Executable},
								{"Runtime", d.Runtime},
								{"Platform", d.Platform},
								{"PID", strconv.Itoa(d.PID)},
								{"Data", d.DataDir},
								{"License", d.License},
							}),
						),
						cli.Blocks(
							cli.Section("Project"),
							cli.Table([][2]string{
								{"Author", orDash(d.Author)},
								{"Site", orDash(d.Site)},
								{"Repository", orDash(d.Repository)},
							}),
						),
						cli.Blocks(cli.Section("Links"), cli.Table(linkRows(d))),
						cli.Blocks(cli.Section("Credits"), cli.Table(creditRows)),
					)
				},
			}, nil
		},
	}
}
