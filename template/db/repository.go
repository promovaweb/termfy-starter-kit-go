//go:build termfytemplate

// Repository stub. Copy to internal/db/<resource>.go (for example
// internal/db/notes.go) and adjust the imports.
//
// A repository is the only place with SQL for its table. Commands, MCP tools
// and TUI screens call these functions, so the three modes read and write the
// same way. Functions receive the open database handle, which keeps them
// testable with OpenDatabase(":memory:", true).
//
// Rules: prepared statements with bound parameters, never string
// concatenation of values; rows mapped to camelCase fields; a missing row
// raises NOT_FOUND (6) with the id in the message.
package db

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/promovaweb/termfy-starter-kit-go/internal/app"
)

// Note is one row of the notes table.
type Note struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	CreatedAt string `json:"createdAt"`
}

// ListNotes lists notes, newest first, up to limit.
func ListNotes(db *sql.DB, limit int) ([]Note, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := db.Query("SELECT id, title, body, created_at FROM notes ORDER BY created_at DESC, id DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	notes := []Note{}
	for rows.Next() {
		var n Note
		if err := rows.Scan(&n.ID, &n.Title, &n.Body, &n.CreatedAt); err != nil {
			return nil, err
		}
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

// AddNote inserts a note and returns it with its id.
func AddNote(db *sql.DB, title, body string, now time.Time) (Note, error) {
	var n Note
	err := db.QueryRow(
		"INSERT INTO notes (title, body, created_at) VALUES (?, ?, ?) RETURNING id, title, body, created_at",
		title, body, now.UTC().Format(time.RFC3339),
	).Scan(&n.ID, &n.Title, &n.Body, &n.CreatedAt)
	return n, err
}

// GetNote returns one note or raises NOT_FOUND.
func GetNote(db *sql.DB, id int64) (Note, error) {
	var n Note
	err := db.QueryRow("SELECT id, title, body, created_at FROM notes WHERE id = ?", id).Scan(&n.ID, &n.Title, &n.Body, &n.CreatedAt)
	if err == sql.ErrNoRows {
		return Note{}, app.ErrNotFound(fmt.Sprintf("Note %d not found.", id))
	}
	return n, err
}

// RemoveNote removes a note or raises NOT_FOUND.
func RemoveNote(db *sql.DB, id int64) error {
	res, err := db.Exec("DELETE FROM notes WHERE id = ?", id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return app.ErrNotFound(fmt.Sprintf("Note %d not found.", id))
	}
	return nil
}
