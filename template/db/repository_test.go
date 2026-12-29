//go:build termfytemplate

// Tests for the database stub. Each test opens its own :memory: database:
// migrations run from zero, nothing touches ~/.<bin>/, and tests stay
// independent. Run with: go test -tags termfytemplate ./template/...
package db

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

// TestMigrationsIdempotent checks that migrations set user_version and rerun cleanly.
func TestMigrationsIdempotent(t *testing.T) {
	db, err := OpenDatabase(":memory:", true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	list, err := Migrations()
	if err != nil {
		t.Fatal(err)
	}
	latest, err := Migrate(db, ":memory:", list)
	if err != nil {
		t.Fatal(err)
	}
	if latest != list[len(list)-1].Version {
		t.Fatalf("latest=%d want %d", latest, list[len(list)-1].Version)
	}
}

// TestStatusReportsPending checks pending migrations before they are applied.
func TestStatusReportsPending(t *testing.T) {
	db, err := OpenDatabase(":memory:", false)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	list, _ := Migrations()
	st, err := MigrationStatus(db, ":memory:", list)
	if err != nil {
		t.Fatal(err)
	}
	if st.Current != 0 || len(st.Pending) != len(list) {
		t.Fatalf("status=%+v", st)
	}
}

// TestCheckMigrationsRefusesGaps checks gaps and blank SQL are refused.
func TestCheckMigrationsRefusesGaps(t *testing.T) {
	if _, err := CheckMigrations([]Migration{{Version: 2, Name: "gap", Up: "SELECT 1"}}); err == nil {
		t.Fatal("expected gap error")
	}
	if _, err := CheckMigrations([]Migration{{Version: 1, Name: "blank", Up: " "}}); err == nil {
		t.Fatal("expected blank error")
	}
}

// TestNotesCRUD checks add, list, read and remove.
func TestNotesCRUD(t *testing.T) {
	db, err := OpenDatabase(":memory:", true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	note, err := AddNote(db, "First", "", time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	notes, err := ListNotes(db, 50)
	if err != nil || len(notes) != 1 || notes[0].ID != note.ID {
		t.Fatalf("notes=%v err=%v", notes, err)
	}
	got, err := GetNote(db, note.ID)
	if err != nil || got.Title != "First" {
		t.Fatalf("got=%v err=%v", got, err)
	}
	if err := RemoveNote(db, note.ID); err != nil {
		t.Fatal(err)
	}
	notes, _ = ListNotes(db, 50)
	if len(notes) != 0 {
		t.Fatalf("notes=%v", notes)
	}
}

// TestMissingNoteRaisesNotFound checks the NOT_FOUND error.
func TestMissingNoteRaisesNotFound(t *testing.T) {
	db, err := OpenDatabase(":memory:", true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = GetNote(db, 99)
	appErr := app.AsError(err)
	if appErr == nil || appErr.Code != app.ExitNotFound {
		t.Fatalf("err=%v want NOT_FOUND", err)
	}
}

// TestBackupBeforeNewMigrations checks the .bak copy on a file database.
func TestBackupBeforeNewMigrations(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "data.db")
	db, err := OpenDatabase(file, true)
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	list, _ := Migrations()
	next := append(append([]Migration{}, list...), Migration{Version: len(list) + 1, Name: "add_notes_pinned", Up: "ALTER TABLE notes ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0"})
	db2, err := OpenDatabaseWith(file, true, next)
	if err != nil {
		t.Fatal(err)
	}
	_ = db2.Close()
	if _, err := os.Stat(file + ".v1.bak"); err != nil {
		t.Fatalf("backup missing: %v", err)
	}
}

// TestNewerDatabaseRefused checks a newer schema is refused.
func TestNewerDatabaseRefused(t *testing.T) {
	db, err := OpenDatabase(":memory:", true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("PRAGMA user_version = 999"); err != nil {
		t.Fatal(err)
	}
	list, _ := Migrations()
	if _, err := Migrate(db, ":memory:", list); err == nil {
		t.Fatal("expected refusal")
	}
}
