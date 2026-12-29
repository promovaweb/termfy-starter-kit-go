//go:build termfytemplate

// SQLite database stub. Copy this package to internal/db/ and adjust the
// imports (internal/ stays internal/).
//
// The binary keeps its data in ~/.<bin>/data.db, next to settings.toml and
// the vault, so <BIN>_HOME redirects it in tests and CI. The driver is
// modernc.org/sqlite, a pure Go driver: CGO_ENABLED=0 stays valid and no C
// compiler is needed.
//
// Rules: open through OpenDatabase only; foreign keys on; WAL journal;
// schema changes only through migrations (see migrations.go); errors become
// *app.Error with CONFIG or PERMISSION, never a raw SQLite stack.
//
// The termfytemplate build tag keeps this stub out of the binary. The tests
// in this package compile and run it with that tag.
package db

import (
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	// Pure Go SQLite driver, registered as "sqlite".
	_ "modernc.org/sqlite"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
	"github.com/promovaweb/termfy-starter-kit-go/internal/config"
)

// Migration is one embedded schema change.
type Migration struct {
	// Version is sequential, equal to the file number.
	Version int
	// Name is the snake_case summary: the file name after the number.
	Name string
	// Up is the SQL that moves the schema from Version-1 to Version.
	Up string
}

//go:embed migrations/*.sql
var migrationsFS embed.FS

// Migrations returns the embedded migrations in version order.
func Migrations() ([]Migration, error) {
	entries, err := migrationsFS.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	var list []Migration
	for _, e := range entries {
		name := e.Name()
		num, rest, ok := strings.Cut(strings.TrimSuffix(name, ".sql"), "-")
		if !ok {
			return nil, fmt.Errorf("migration file %s must be named NNNN-name.sql", name)
		}
		version, err := strconv.Atoi(num)
		if err != nil {
			return nil, fmt.Errorf("migration file %s: %w", name, err)
		}
		data, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return nil, err
		}
		list = append(list, Migration{Version: version, Name: strings.ReplaceAll(rest, "-", "_"), Up: string(data)})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Version < list[j].Version })
	return CheckMigrations(list)
}

// CheckMigrations refuses gaps, repeats and blank SQL. It returns the list unchanged.
func CheckMigrations(list []Migration) ([]Migration, error) {
	for i, m := range list {
		if m.Version != i+1 {
			return nil, fmt.Errorf("migration %s has version %d; expected %d", m.Name, m.Version, i+1)
		}
		if strings.TrimSpace(m.Up) == "" {
			return nil, fmt.Errorf("migration %s has no SQL", m.Name)
		}
	}
	return list, nil
}

// DatabasePath returns the path of the database file inside the data directory.
func DatabasePath() (string, error) {
	base, err := config.EnsureBaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "data.db"), nil
}

func userVersion(db *sql.DB) (int, error) {
	var v int
	if err := db.QueryRow("PRAGMA user_version").Scan(&v); err != nil {
		return 0, err
	}
	return v, nil
}

// BackupDatabase copies the database to <file>.v<version>.bak with
// VACUUM INTO, which gives a consistent copy even in WAL mode. It returns
// the backup path, or an empty string for in-memory databases.
func BackupDatabase(db *sql.DB, file string, version int) (string, error) {
	if file == "" || file == ":memory:" {
		return "", nil
	}
	target := fmt.Sprintf("%s.v%d.bak", file, version)
	_ = os.Remove(target)
	escaped := strings.ReplaceAll(target, "'", "''")
	if _, err := db.Exec("VACUUM INTO '" + escaped + "'"); err != nil {
		return "", app.ClassifyFSError(err, app.ExitConfig, "Could not back up the database to "+target)
	}
	return target, nil
}

// Migrate applies pending migrations in order, each in its own transaction,
// and records the version in PRAGMA user_version. A database newer than the
// binary is refused. Before changing a database that already has a schema,
// the current file is copied to data.db.v<version>.bak.
func Migrate(db *sql.DB, file string, list []Migration) (int, error) {
	current, err := userVersion(db)
	if err != nil {
		return 0, app.ClassifyFSError(err, app.ExitConfig, "Could not read the database schema version")
	}
	latest := 0
	if len(list) > 0 {
		latest = list[len(list)-1].Version
	}
	if current > latest {
		return 0, app.NewError(app.ExitConfig, fmt.Sprintf("Database schema %d is newer than this binary (%d). Update the binary.", current, latest))
	}
	if current > 0 && current < latest {
		if _, err := BackupDatabase(db, file, current); err != nil {
			return 0, err
		}
	}
	for _, m := range list {
		if m.Version <= current {
			continue
		}
		tx, err := db.Begin()
		if err != nil {
			return 0, err
		}
		if _, err := tx.Exec(m.Up); err != nil {
			_ = tx.Rollback()
			return 0, app.ClassifyFSError(err, app.ExitConfig, "Migration "+m.Name+" failed")
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", m.Version)); err != nil {
			_ = tx.Rollback()
			return 0, err
		}
		if err := tx.Commit(); err != nil {
			return 0, err
		}
	}
	return latest, nil
}

// Status is the migration state of a database.
type Status struct {
	File    string      `json:"file"`
	Current int         `json:"current"`
	Latest  int         `json:"latest"`
	Pending []Migration `json:"pending"`
}

// MigrationStatus reports the current schema version and pending migrations.
func MigrationStatus(db *sql.DB, file string, list []Migration) (Status, error) {
	current, err := userVersion(db)
	if err != nil {
		return Status{}, err
	}
	latest := 0
	if len(list) > 0 {
		latest = list[len(list)-1].Version
	}
	pending := []Migration{}
	for _, m := range list {
		if m.Version > current {
			pending = append(pending, Migration{Version: m.Version, Name: m.Name})
		}
	}
	return Status{File: file, Current: current, Latest: latest, Pending: pending}, nil
}

// OpenDatabase opens the database (:memory: in tests), turns on foreign keys
// and WAL and, unless apply is false, applies the pending migrations. The db
// status command opens with apply false to report them. Close it with Close.
func OpenDatabase(path string, apply bool) (*sql.DB, error) {
	list, err := Migrations()
	if err != nil {
		return nil, app.NewError(app.ExitConfig, err.Error())
	}
	return OpenDatabaseWith(path, apply, list)
}

// OpenDatabaseWith is OpenDatabase with an explicit migration list, for tests.
func OpenDatabaseWith(path string, apply bool, list []Migration) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, app.ClassifyFSError(err, app.ExitConfig, "Could not open the database at "+path)
	}
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		_ = db.Close()
		return nil, app.ClassifyFSError(err, app.ExitConfig, "Could not open the database at "+path)
	}
	if path != ":memory:" {
		if _, err := db.Exec("PRAGMA journal_mode = WAL"); err != nil {
			_ = db.Close()
			return nil, app.ClassifyFSError(err, app.ExitConfig, "Could not open the database at "+path)
		}
	}
	if apply {
		if _, err := Migrate(db, path, list); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	return db, nil
}
