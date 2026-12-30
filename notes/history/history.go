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

	"github.com/stubbedev/lys/lib/diff"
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
	CREATE INDEX versions_by_note ON versions (note, at, id, bytes);`}, {Schema: `
	ALTER TABLE versions ADD COLUMN written INTEGER NOT NULL DEFAULT 0;
	UPDATE versions SET written = at;
	DROP INDEX versions_by_note;
	CREATE INDEX versions_by_note ON versions (note, at, id);`}, {Schema: `
	ALTER TABLE versions ADD COLUMN home TEXT NOT NULL DEFAULT '';
	DROP INDEX versions_by_note;
	CREATE INDEX versions_by_note ON versions (home, note, at, id);
	CREATE TABLE moving (
		one INTEGER PRIMARY KEY CHECK (one = 1),
		source TEXT NOT NULL,
		target TEXT NOT NULL,
		dir TEXT NOT NULL
	) STRICT;`}}
}

// History is the versions of the notes in one folder.
type History struct {
	db   *sqlitedb.DB
	home string
}

// Open opens the history at path. What it keeps is nowhere else, so it
// survives a power cut.
func Open(ctx context.Context, path string) (*History, error) {
	db, err := sqlitedb.Open(ctx, sqlitedb.Config{Path: path, Migrations: migrations(), Survives: sqlitedb.PowerCut})
	if err != nil {
		return nil, fmt.Errorf("open the history of the notes: %w", err)
	}
	return &History{db: db}, nil
}

// In is the history of the notes in the folder called home, "" for the usual one.
func (h *History) In(home string) *History { return &History{h.db, home} }

// Close closes the history, whichever folder it is of.
func (h *History) Close() error { return h.db.Close() }

const (
	lastSQL = `SELECT at, text FROM versions WHERE home = ? AND note = ? ORDER BY at DESC, id DESC LIMIT 1`
	keepSQL = `INSERT INTO versions (home, note, written, at, bytes, text) VALUES (?, ?, ?, ?, ?, ?)`
	timeSQL = `SELECT id, at FROM versions WHERE home = ? AND note = ? ORDER BY at DESC, id DESC`
	listSQL = `SELECT id, written, at, bytes, text FROM versions WHERE home = ? AND note = ? ORDER BY at DESC, id DESC`
	dropSQL = `DELETE FROM versions WHERE id IN (SELECT value FROM json_each(?))`
	textSQL = `SELECT text FROM versions WHERE id = ? AND home = ? AND note = ?`
	moveSQL = `UPDATE versions SET note = ? WHERE home = ? AND note = ?`
	homeSQL = `UPDATE versions SET home = ? WHERE home = ?`

	movingSQL  = `INSERT OR REPLACE INTO moving (one, source, target, dir) VALUES (1, ?, ?, ?)`
	pendingSQL = `SELECT source, target, dir FROM moving WHERE one = 1`
	settledSQL = `DELETE FROM moving WHERE one = 1`
)

// Text is what a note held from when it was written.
type Text struct {
	Text    []byte
	Written time.Time
}

// Keep keeps was as what a note held until at, unless the last version is the
// same, or not older than apart.
func (h *History) Keep(ctx context.Context, id notesapi.ID, was Text, at time.Time, apart time.Duration) error {
	return h.db.InTx(ctx, "keep a version of "+string(id), func(tx *sql.Tx) error {
		var lastAt int64
		var last []byte
		switch err := tx.QueryRowContext(ctx, lastSQL, h.home, id).Scan(&lastAt, &last); {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		case bytes.Equal(last, was.Text) || at.Sub(time.Unix(0, lastAt)) < apart:
			return nil
		}
		text := was.Text
		if text == nil {
			text = []byte{}
		}
		if _, err := tx.ExecContext(ctx, keepSQL, h.home, id, min(was.Written.UnixNano(), at.UnixNano()), at.UnixNano(), len(text), text); err != nil {
			return err
		}
		kept, err := h.times(ctx, tx, id)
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

// times are the versions of a note by when they stopped being so, the last
// first.
func (h *History) times(ctx context.Context, tx *sql.Tx, id notesapi.ID) ([]notesapi.Version, error) {
	rows, err := tx.QueryContext(ctx, timeSQL, h.home, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []notesapi.Version
	for rows.Next() {
		var v notesapi.Version
		if err := rows.Scan(&v.ID, &v.At); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// Versions are what a note once held, the last first. They stay a bounded
// number for each year of it.
func (h *History) Versions(ctx context.Context, id notesapi.ID) ([]notesapi.Version, error) {
	out, err := h.versions(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("read the versions of %s: %w", id, err)
	}
	return out, nil
}

func (h *History) versions(ctx context.Context, id notesapi.ID) ([]notesapi.Version, error) {
	rows, err := h.db.Read.QueryContext(ctx, listSQL, h.home, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []notesapi.Version{}
	var newer string
	for rows.Next() {
		var v notesapi.Version
		var text []byte
		if err := rows.Scan(&v.ID, &v.Written, &v.At, &v.Bytes, &text); err != nil {
			return nil, err
		}
		if n := len(out); n > 0 {
			out[n-1].Changed = int64(diff.WordsChanged(string(text), newer))
		}
		newer = string(text)
		out = append(out, v)
	}
	return out, rows.Err()
}

// Text is what a note held in a version, or notesapi.ErrNoSuchVersion.
func (h *History) Text(ctx context.Context, id notesapi.ID, version int64) ([]byte, error) {
	var text []byte
	err := h.db.Read.QueryRowContext(ctx, textSQL, version, h.home, id).Scan(&text)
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
	if _, err := h.db.Write.ExecContext(ctx, moveSQL, to, h.home, from); err != nil {
		return fmt.Errorf("move the versions of %s to %s: %w", from, to, err)
	}
	return nil
}

// Moving is a move of all notes to another folder that began: where it ends is
// for the choice that is kept to say.
type Moving struct {
	// Source and Target are what the folders are called.
	Source, Target string
	// Dir is where the notes were.
	Dir string
}

// Begin keeps that a move began, for the next start to see it through.
func (h *History) Begin(ctx context.Context, m Moving) error {
	if _, err := h.db.Write.ExecContext(ctx, movingSQL, m.Source, m.Target, m.Dir); err != nil {
		return fmt.Errorf("begin to move the notes: %w", err)
	}
	return nil
}

// Begun is a move that began and did not end, false for none.
func (h *History) Begun(ctx context.Context) (Moving, bool, error) {
	var m Moving
	err := h.db.Read.QueryRowContext(ctx, pendingSQL).Scan(&m.Source, &m.Target, &m.Dir)
	if errors.Is(err, sql.ErrNoRows) {
		return Moving{}, false, nil
	}
	if err != nil {
		return Moving{}, false, fmt.Errorf("find a move of the notes that did not end: %w", err)
	}
	return m, true, nil
}

// End has all versions follow the notes that moved.
func (h *History) End(ctx context.Context, m Moving) error {
	return h.db.InTx(ctx, "move the versions of the notes", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, homeSQL, m.Target, m.Source); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, settledSQL)
		return err
	})
}

// Forget forgets a move that was not made.
func (h *History) Forget(ctx context.Context) error {
	if _, err := h.db.Write.ExecContext(ctx, settledSQL); err != nil {
		return fmt.Errorf("forget a move of the notes: %w", err)
	}
	return nil
}
