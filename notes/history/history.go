// Package history keeps what notes held before they were changed, more of the
// last hours than of the last months.
package history

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/notes/notesapi"
)

func migrations() []sqlitedb.Migration {
	return []sqlitedb.Migration{{Schema: `
	CREATE TABLE versions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		note TEXT NOT NULL,
		at INTEGER NOT NULL,
		bytes INTEGER NOT NULL,
		text BLOB NOT NULL
	) STRICT;
	CREATE INDEX versions_by_note ON versions (note, at, id, bytes);`}}
}

// History is the versions of the notes.
type History struct{ db *sqlitedb.DB }

// Open opens the history at path. What it keeps is nowhere else, so it
// survives a power cut.
func Open(ctx context.Context, path string) (*History, error) {
	db, err := sqlitedb.Open(ctx, sqlitedb.Config{Path: path, Migrations: migrations(), Survives: sqlitedb.PowerCut})
	if err != nil {
		return nil, fmt.Errorf("open the history of the notes: %w", err)
	}
	return &History{db}, nil
}

// Close closes the history.
func (h *History) Close() error { return h.db.Close() }

const (
	lastSQL = `SELECT at, text FROM versions WHERE note = ? ORDER BY at DESC, id DESC LIMIT 1`
	keepSQL = `INSERT INTO versions (note, at, bytes, text) VALUES (?, ?, ?, ?)`
	listSQL = `SELECT id, at, bytes FROM versions WHERE note = ? ORDER BY at DESC, id DESC`
	dropSQL = `DELETE FROM versions WHERE id IN (SELECT value FROM json_each(?))`
	textSQL = `SELECT text FROM versions WHERE id = ? AND note = ?`
	moveSQL = `UPDATE versions SET note = ? WHERE note = ?`
)

// Keep keeps text as what a note held until at, unless the last version is
// the same, or not older than apart.
func (h *History) Keep(ctx context.Context, id notesapi.ID, text []byte, at time.Time, apart time.Duration) error {
	return h.db.InTx(ctx, "keep a version of "+string(id), func(tx *sql.Tx) error {
		var lastAt int64
		var last []byte
		switch err := tx.QueryRowContext(ctx, lastSQL, id).Scan(&lastAt, &last); {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		case bytes.Equal(last, text) || at.Sub(time.Unix(0, lastAt)) < apart:
			return nil
		}
		if text == nil {
			text = []byte{}
		}
		if _, err := tx.ExecContext(ctx, keepSQL, id, at.UnixNano(), len(text), text); err != nil {
			return err
		}
		kept, err := versions(ctx, tx, id)
		if err != nil {
			return err
		}
		drop, err := json.Marshal(surplus(kept, at))
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, dropSQL, string(drop))
		return err
	})
}

// ages are how far apart versions stay once they are as old as each says:
// all of a day, one an hour for a week, one a day for a season, and one a week
// from then on.
var ages = []struct{ old, apart time.Duration }{
	{90 * 24 * time.Hour, 7 * 24 * time.Hour},
	{7 * 24 * time.Hour, 24 * time.Hour},
	{24 * time.Hour, time.Hour},
}

// surplus are the versions, given the last first, that are too close to an
// older one that stays for their age at now.
func surplus(all []notesapi.Version, now time.Time) []int64 {
	drop := []int64{}
	for i := len(all) - 2; i >= 0; i-- {
		older := all[i+1]
		for _, age := range ages {
			if now.Sub(time.Unix(0, all[i].At)) < age.old {
				continue
			}
			if time.Duration(all[i].At-older.At) < age.apart {
				drop = append(drop, all[i].ID)
				all[i] = older
			}
			break
		}
	}
	return drop
}

type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func versions(ctx context.Context, db querier, id notesapi.ID) ([]notesapi.Version, error) {
	rows, err := db.QueryContext(ctx, listSQL, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []notesapi.Version{}
	for rows.Next() {
		var v notesapi.Version
		if err := rows.Scan(&v.ID, &v.At, &v.Bytes); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Versions are what a note once held, the last first. They stay a bounded
// number for each year of it.
func (h *History) Versions(ctx context.Context, id notesapi.ID) ([]notesapi.Version, error) {
	out, err := versions(ctx, h.db.Read, id)
	if err != nil {
		return nil, fmt.Errorf("read the versions of %s: %w", id, err)
	}
	return out, nil
}

// Text is what a note held in a version, or notesapi.ErrNoSuchVersion.
func (h *History) Text(ctx context.Context, id notesapi.ID, version int64) ([]byte, error) {
	var text []byte
	err := h.db.Read.QueryRowContext(ctx, textSQL, version, id).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		err = notesapi.ErrNoSuchVersion
	}
	if err != nil {
		return nil, fmt.Errorf("read version %d of %s: %w", version, id, err)
	}
	return text, nil
}

// Move has the versions of a note follow it to the name it has now.
func (h *History) Move(ctx context.Context, from, to notesapi.ID) error {
	if _, err := h.db.Write.ExecContext(ctx, moveSQL, to, from); err != nil {
		return fmt.Errorf("move the versions of %s to %s: %w", from, to, err)
	}
	return nil
}
