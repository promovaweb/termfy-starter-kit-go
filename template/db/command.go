//go:build termfytemplate

// Database command stub. Copy to internal/cli/commands/db.go, adjust the
// imports and register DBCommand in Root (internal/cli/commands/root.go).
// Only for binaries that have a database.
//
// `db status` reports the schema version and the pending migrations without
// applying them; `db migrate` applies them. Every other command that opens
// the database applies pending migrations on its own, so `db migrate` is for
// people and scripts that want to do it explicitly.
package db

import (
	"fmt"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/cli"
)

// DBCommand returns the `db` command with status and migrate subcommands.
func DBCommand() *cli.Command {
	m := app.GetManifest()
	status := &cli.Command{
		Name:        "status",
		Description: "Show the database file, schema version and pending migrations.",
		Examples:    []string{m.Bin + " db status", m.Bin + " db status --json"},
		ExitCodes:   []app.ExitCode{app.ExitConfig, app.ExitPermission},
		Run: func(_ *cli.Context) (cli.Result, error) {
			file, err := DatabasePath()
			if err != nil {
				return cli.Result{}, err
			}
			list, err := Migrations()
			if err != nil {
				return cli.Result{}, err
			}
			db, err := OpenDatabaseWith(file, false, list)
			if err != nil {
				return cli.Result{}, err
			}
			defer db.Close()
			st, err := MigrationStatus(db, file, list)
			if err != nil {
				return cli.Result{}, err
			}
			return cli.Result{
				Data: st,
				TextFunc: func() string {
					return cli.Table([][2]string{
						{"File", st.File},
						{"Version", fmt.Sprintf("%d of %d", st.Current, st.Latest)},
						{"Pending", fmt.Sprintf("%d", len(st.Pending))},
					})
				},
			}, nil
		},
	}
	migrateCmd := &cli.Command{
		Name:        "migrate",
		Description: "Apply the pending migrations to the database.",
		Examples:    []string{m.Bin + " db migrate"},
		ExitCodes:   []app.ExitCode{app.ExitConfig, app.ExitPermission},
		Run: func(_ *cli.Context) (cli.Result, error) {
			file, err := DatabasePath()
			if err != nil {
				return cli.Result{}, err
			}
			list, err := Migrations()
			if err != nil {
				return cli.Result{}, err
			}
			db, err := OpenDatabaseWith(file, false, list)
			if err != nil {
				return cli.Result{}, err
			}
			defer db.Close()
			before, err := MigrationStatus(db, file, list)
			if err != nil {
				return cli.Result{}, err
			}
			version, err := Migrate(db, file, list)
			if err != nil {
				return cli.Result{}, err
			}
			data := map[string]any{"file": file, "from": before.Current, "to": version, "applied": before.Pending}
			text := fmt.Sprintf("Schema already at version %d.", version)
			if len(before.Pending) > 0 {
				text = fmt.Sprintf("Applied %d migration(s); schema at version %d.", len(before.Pending), version)
			}
			return cli.Result{Data: data, Text: text}, nil
		},
	}
	return &cli.Command{
		Name:        "db",
		Description: "Inspect and migrate the local SQLite database.",
		Subcommands: []*cli.Command{status, migrateCmd},
		ExitCodes:   []app.ExitCode{app.ExitConfig, app.ExitPermission},
	}
}
