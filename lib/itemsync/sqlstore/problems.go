package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/standing"
	"github.com/stubbedev/lys/lib/sqlitedb"
)

// ProblemsSchema makes the table of Problems, beside those of Schema.
const ProblemsSchema = `CREATE TABLE sync_problems (
		id INTEGER PRIMARY KEY,
		collection INTEGER NOT NULL REFERENCES sync_collections (id) ON DELETE CASCADE,
		kind TEXT NOT NULL,
		item TEXT NOT NULL,
		copy TEXT NOT NULL,
		title TEXT NOT NULL,
		said TEXT NOT NULL,
		at INTEGER NOT NULL
	) STRICT;
	CREATE INDEX sync_problems_by_collection ON sync_problems (collection);
	CREATE UNIQUE INDEX sync_problems_refused ON sync_problems (collection, item) WHERE kind = '` + string(standing.Refused) + `';`

const (
	problemAddSQL = `INSERT INTO sync_problems (collection, kind, item, copy, title, said, at) SELECT id, ?, ?, ?, ?, ?, ? FROM sync_collections WHERE name = ?`
	// refusedSQL and refusedLeftSQL name the kind as sync_problems_refused
	// does, which a parameter could not.
	refusedSQL = problemAddSQL + ` ON CONFLICT (collection, item) WHERE kind = '` + string(standing.Refused) + `'
		DO UPDATE SET said = excluded.said, title = excluded.title WHERE said != excluded.said`
	refusedLeftSQL = `DELETE FROM sync_problems WHERE collection = (SELECT id FROM sync_collections WHERE name = ?) AND kind = '` + string(standing.Refused) + `'
		AND item NOT IN (SELECT value FROM json_each(?))`
	problemColumns = `SELECT p.id, c.name, p.kind, p.item, p.copy, p.title, p.said, p.at
		FROM sync_problems p CROSS JOIN sync_collections c ON c.id = p.collection`
	problemSQL = problemColumns + ` WHERE p.id = ?`
	// problemsSQL reads the newest by their row, which grows with time.
	problemsSQL    = problemColumns + ` ORDER BY p.id DESC LIMIT ?`
	problemDropSQL = `DELETE FROM sync_problems WHERE id = ?`
)

// Problem is an item that both sides changed, and how both were kept, or a
// change that the server refused.
type Problem struct {
	ID         int64
	Collection string
	Kind       standing.ProblemKind
	// Copy is the new item of what was changed here, "" for none.
	Item, Copy itemsync.ID
	// Title is what the item is called, and Said why the server refused.
	Title, Said string
	At          time.Time
}

func (p Problem) row() []any {
	return []any{p.Kind, p.Item, p.Copy, p.Title, p.Said, p.At.Unix(), p.Collection}
}

func scanProblem(rows *sql.Rows, p *Problem) error {
	var at int64
	err := rows.Scan(&p.ID, &p.Collection, &p.Kind, &p.Item, &p.Copy, &p.Title, &p.Said, &at)
	p.At = time.Unix(at, 0)
	return err
}

// Problems are what became of changes that did not go as they were made, until
// each is settled. DB has the ProblemsSchema.
type Problems struct{ DB *sqlitedb.DB }

// Add notes problems.
func (s Problems) Add(ctx context.Context, problems ...Problem) error {
	return s.DB.InTx(ctx, "note a conflict", func(tx *sql.Tx) error {
		for _, p := range problems {
			if _, err := tx.ExecContext(ctx, problemAddSQL, p.row()...); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetRefused has the changes of a collection that its server refused be those
// of problems, by their Item, and reports whether they were others.
func (s Problems) SetRefused(ctx context.Context, collection string, problems []Problem) (changed bool, err error) {
	items := make([]itemsync.ID, len(problems))
	for i, p := range problems {
		items[i] = p.Item
	}
	names, err := sqlitedb.List(items)
	if err != nil {
		return false, err
	}
	count := func(done sql.Result, err error) error {
		if err != nil {
			return err
		}
		n, err := done.RowsAffected()
		changed = changed || n > 0
		return err
	}
	err = s.DB.InTx(ctx, "note what a server refused", func(tx *sql.Tx) error {
		for _, p := range problems {
			p.Kind, p.Collection = standing.Refused, collection
			if err := count(tx.ExecContext(ctx, refusedSQL, p.row()...)); err != nil {
				return err
			}
		}
		return count(tx.ExecContext(ctx, refusedLeftSQL, collection, names))
	})
	return changed, err
}

// ErrSettled is a problem there is none of, or no longer.
var ErrSettled = errors.New("the problem is settled")

// Get is a problem.
func (s Problems) Get(ctx context.Context, id int64) (Problem, error) {
	found, err := sqlitedb.All(ctx, s.DB.Read, scanProblem, problemSQL, id)
	if err != nil {
		return Problem{}, fmt.Errorf("read a conflict: %w", err)
	}
	if len(found) == 0 {
		return Problem{}, ErrSettled
	}
	return found[0], nil
}

// Last are the last problems nobody settled, the newest first.
func (s Problems) Last(ctx context.Context, limit int) ([]Problem, error) {
	out, err := sqlitedb.All(ctx, s.DB.Read, scanProblem, problemsSQL, limit)
	if err != nil {
		return nil, fmt.Errorf("read the conflicts: %w", err)
	}
	return out, nil
}

// Settle is done with a problem.
func (s Problems) Settle(ctx context.Context, id int64) error {
	if _, err := s.DB.Write.ExecContext(ctx, problemDropSQL, id); err != nil {
		return fmt.Errorf("settle a conflict: %w", err)
	}
	return nil
}
