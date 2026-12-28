package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/itemsync"
)

const (
	problemAddSQL = `INSERT INTO problems (calendar, kind, item, copy, summary, said, at) SELECT id, ?, ?, ?, ?, ?, ? FROM calendars WHERE key = ?`
	// refusedSQL and refusedLeftSQL name the kind as problems_refused does,
	// which a parameter could not.
	refusedSQL = problemAddSQL + ` ON CONFLICT (calendar, item) WHERE kind = '` + string(calendarapi.Refused) + `'
		DO UPDATE SET said = excluded.said, summary = excluded.summary WHERE said != excluded.said`
	refusedLeftSQL = `DELETE FROM problems WHERE calendar = (SELECT id FROM calendars WHERE key = ?) AND kind = '` + string(calendarapi.Refused) + `'
		AND item NOT IN (SELECT value FROM json_each(?))`
	problemSQL = `SELECT p.kind, c.key, p.item FROM problems p JOIN calendars c ON c.id = p.calendar WHERE p.id = ?`
	// problemsSQL reads the newest by their row, which grows with time.
	problemsSQL = `SELECT p.id, p.kind, c.key, p.item, p.copy, p.summary, p.said, p.at, coalesce(i.id, 0), coalesce(j.id, 0)
		FROM problems p CROSS JOIN calendars c ON c.id = p.calendar
		LEFT JOIN items i ON i.calendar = p.calendar AND i.name = p.item
		LEFT JOIN items j ON j.calendar = p.calendar AND j.name = p.copy
		WHERE c.removed = 0 ORDER BY p.id DESC LIMIT ?`
	problemDropSQL = `DELETE FROM problems WHERE id = ?`
	inItemsSQL     = `SELECT item, min(id) FROM series WHERE item IN (SELECT value FROM json_each(?)) GROUP BY item`
	namedSQL       = entryFrom + ` WHERE i.calendar = (SELECT id FROM calendars WHERE key = ?) AND i.name IN (SELECT value FROM json_each(?)) ORDER BY s.id`
)

// Problem is an entry that both sides changed, and how both were kept, or a
// change that the server refused.
type Problem struct {
	ID       int64
	Kind     calendarapi.ProblemKind
	Calendar calendarapi.CalendarID
	// Item is the item, and Copy the new one of what was changed here; Entry
	// and CopyEntry the first entry of each, 0 for one that is gone.
	Item, Copy       itemsync.ID
	Entry, CopyEntry int64
	// Summary is what the entry is called, and Said why the server refused.
	Summary, Said string
	At            time.Time
}

func (p Problem) row() []any {
	return []any{p.Kind, p.Item, p.Copy, p.Summary, p.Said, p.At.Unix(), p.Calendar}
}

// AddProblem notes a problem.
func (s *Store) AddProblem(ctx context.Context, p Problem) error {
	if _, err := s.db.Write.ExecContext(ctx, problemAddSQL, p.row()...); err != nil {
		return fmt.Errorf("note a conflict: %w", err)
	}
	return nil
}

// SetRefused has the changes of a calendar that its server refused be those of
// problems, by their Item, and reports whether they were others.
func (s *Store) SetRefused(ctx context.Context, in calendarapi.CalendarID, problems []Problem) (changed bool, err error) {
	items := make([]itemsync.ID, len(problems))
	for i, p := range problems {
		items[i] = p.Item
	}
	names, err := list(items)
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
	err = s.db.InTx(ctx, "note what a server refused", func(tx *sql.Tx) error {
		for _, p := range problems {
			p.Kind, p.Calendar = calendarapi.Refused, in
			if err := count(tx.ExecContext(ctx, refusedSQL, p.row()...)); err != nil {
				return err
			}
		}
		return count(tx.ExecContext(ctx, refusedLeftSQL, in, names))
	})
	return changed, err
}

// Problem is what a problem is of, false for one that is settled.
func (s *Store) Problem(ctx context.Context, id int64) (Problem, bool, error) {
	p := Problem{ID: id}
	err := s.db.Read.QueryRowContext(ctx, problemSQL, id).Scan(&p.Kind, &p.Calendar, &p.Item)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Problem{}, false, nil
	case err != nil:
		return Problem{}, false, fmt.Errorf("read a conflict: %w", err)
	}
	return p, true, nil
}

// Problems are the last problems nobody settled, the newest first.
func (s *Store) Problems(ctx context.Context, limit int) ([]Problem, error) {
	const what = "read the conflicts"
	var out []Problem
	var items []int64
	if err := each(ctx, s.db.Read, func(rows *sql.Rows) error {
		var p Problem
		var at int64
		err := rows.Scan(&p.ID, &p.Kind, &p.Calendar, &p.Item, &p.Copy, &p.Summary, &p.Said, &at, &p.Entry, &p.CopyEntry)
		p.At = time.Unix(at, 0)
		out, items = append(out, p), append(items, p.Entry, p.CopyEntry)
		return err
	}, problemsSQL, limit); err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	names, err := list(items)
	if err != nil {
		return nil, err
	}
	first := map[int64]int64{}
	if err := each(ctx, s.db.Read, func(rows *sql.Rows) error {
		var item, id int64
		err := rows.Scan(&item, &id)
		first[item] = id
		return err
	}, inItemsSQL, names); err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	for i := range out {
		out[i].Entry, out[i].CopyEntry = first[out[i].Entry], first[out[i].CopyEntry]
	}
	return out, nil
}

// Settle is done with a problem.
func (s *Store) Settle(ctx context.Context, id int64) error {
	if _, err := s.db.Write.ExecContext(ctx, problemDropSQL, id); err != nil {
		return fmt.Errorf("settle a conflict: %w", err)
	}
	return nil
}

// InItems are the entries of items of a calendar.
func (s *Store) InItems(ctx context.Context, in calendarapi.CalendarID, items []itemsync.ID) ([]Entry, error) {
	names, err := list(items)
	if err != nil {
		return nil, err
	}
	return s.entries(ctx, "read the entries of items", namedSQL, in, names)
}
