// Package store keeps calendars in SQLite: what itemsync knows of their items,
// and beside it what they are found by, which changes with them in one
// transaction.
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/digest"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/sqlstore"
	"github.com/stubbedev/lys/lib/sqlitedb"
)

// Store is the calendars and what they hold.
type Store struct {
	db     *sqlitedb.DB
	now    func() time.Time
	reader atomic.Pointer[digest.Reader]
}

// Open opens the store at path, read by reader, its reminders those to come at
// now. What was changed offline is nowhere else, so it survives a power cut.
func Open(ctx context.Context, path string, reader digest.Reader, now func() time.Time) (*Store, error) {
	db, err := sqlitedb.Open(ctx, sqlitedb.Config{Path: path, Migrations: migrations(), Survives: sqlitedb.PowerCut})
	if err != nil {
		return nil, fmt.Errorf("open the calendars: %w", err)
	}
	s := &Store{db: db, now: now}
	s.reader.Store(&reader)
	return s, nil
}

// Close closes the store.
func (s *Store) Close() error { return s.db.Close() }

// Reader is who the calendars are read by.
func (s *Store) Reader() digest.Reader { return *s.reader.Load() }

// ErrNoCalendar is a calendar there is none of.
var ErrNoCalendar = errors.New("no such calendar")

// Calendar is a calendar and where it is kept. Place is a folder, the address
// of a subscription, or that of a collection on a server.
type Calendar struct {
	ID       calendarapi.CalendarID
	Kind     calendarapi.Kind
	Look     calendarapi.Look
	Account  string
	Place    string
	Holds    calendarapi.Holds
	ReadOnly bool
}

const (
	calendarColumns = `c.key, c.kind, c.account, c.place, c.name, c.color, c.shown, c.position, c.events, c.todos, c.read_only`
	// calendarsSQL and removedSQL go through every calendar: there are as many
	// as a person keeps.
	calendarsSQL   = `SELECT ` + calendarColumns + ` FROM calendars c WHERE c.removed = 0 ORDER BY c.account, c.position, c.id`
	removedSQL     = `SELECT ` + calendarColumns + ` FROM calendars c WHERE c.removed = 1 ORDER BY c.id`
	calendarAddSQL = `INSERT INTO calendars (key, kind, account, place, name, color, shown, position, events, todos, read_only)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	calendarSetSQL = `UPDATE calendars SET place = ?, name = ?, color = ?, shown = ?, position = ?, events = ?, todos = ?, read_only = ?
		WHERE key = ? AND removed = 0`
	calendarRemovedSQL = `UPDATE calendars SET removed = ? WHERE key = ?`
	calendarDropSQL    = `DELETE FROM calendars WHERE key = ?`
	calendarRowSQL     = `SELECT id FROM calendars WHERE key = ?`

	usualSQL    = `SELECT u.todo, c.key FROM usual u JOIN calendars c ON c.id = u.calendar WHERE c.removed = 0 ORDER BY u.todo`
	usualSetSQL = `INSERT INTO usual (todo, calendar) SELECT ?, id FROM calendars WHERE key = ? AND removed = 0
		ON CONFLICT (todo) DO UPDATE SET calendar = excluded.calendar`
)

// each has scan read each row of a query.
func each(ctx context.Context, db interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}, scan func(*sql.Rows) error, query string, args ...any,
) error {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (s *Store) calendars(ctx context.Context, query string) ([]Calendar, error) {
	var out []Calendar
	err := each(ctx, s.db.Read, func(rows *sql.Rows) error {
		var c Calendar
		err := rows.Scan(&c.ID, &c.Kind, &c.Account, &c.Place, &c.Look.Name, &c.Look.Color, &c.Look.Shown, &c.Look.Order, &c.Holds.Events, &c.Holds.Todos, &c.ReadOnly)
		out = append(out, c)
		return err
	}, query)
	if err != nil {
		return nil, fmt.Errorf("list the calendars: %w", err)
	}
	return out, nil
}

// Calendars are the calendars there are, by account and in their order.
func (s *Store) Calendars(ctx context.Context) ([]Calendar, error) {
	return s.calendars(ctx, calendarsSQL)
}

// Removed are those that were removed and are not forgotten yet.
func (s *Store) Removed(ctx context.Context) ([]Calendar, error) {
	return s.calendars(ctx, removedSQL)
}

// AddCalendar adds c, whose ID no other has.
func (s *Store) AddCalendar(ctx context.Context, c Calendar) error {
	if _, err := s.db.Write.ExecContext(ctx, calendarAddSQL, c.ID, c.Kind, c.Account, c.Place, c.Look.Name, c.Look.Color, c.Look.Shown, c.Look.Order,
		c.Holds.Events, c.Holds.Todos, c.ReadOnly); err != nil {
		return fmt.Errorf("add the calendar %q: %w", c.Look.Name, err)
	}
	return nil
}

// found is ErrNoCalendar for a statement that met no calendar.
func found(done sql.Result, id calendarapi.CalendarID) error {
	n, err := done.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: %s", ErrNoCalendar, id)
	}
	return nil
}

func (s *Store) onCalendar(ctx context.Context, what string, id calendarapi.CalendarID, query string, args ...any) error {
	done, err := s.db.Write.ExecContext(ctx, query, args...)
	if err == nil {
		err = found(done, id)
	}
	if err != nil {
		return fmt.Errorf("%s the calendar %s: %w", what, id, err)
	}
	return nil
}

// SetCalendar makes the calendar of c's ID as c is, but for its kind and its
// account, which stay.
func (s *Store) SetCalendar(ctx context.Context, c Calendar) error {
	return s.onCalendar(ctx, "change", c.ID, calendarSetSQL, c.Place, c.Look.Name, c.Look.Color, c.Look.Shown, c.Look.Order,
		c.Holds.Events, c.Holds.Todos, c.ReadOnly, c.ID)
}

// Remove hides the calendar and all it has until Restore or Forget.
func (s *Store) Remove(ctx context.Context, id calendarapi.CalendarID) error {
	return s.onCalendar(ctx, "remove", id, calendarRemovedSQL, true, id)
}

// Restore brings a removed calendar back.
func (s *Store) Restore(ctx context.Context, id calendarapi.CalendarID) error {
	return s.onCalendar(ctx, "bring back", id, calendarRemovedSQL, false, id)
}

// Forget deletes the calendar with all it has.
func (s *Store) Forget(ctx context.Context, id calendarapi.CalendarID) error {
	if err := s.onCalendar(ctx, "forget", id, calendarDropSQL, id); err != nil {
		return err
	}
	return sqlstore.Forget(ctx, s.db, string(id))
}

// Usual are the calendars that new events and new todos go to, "" for none.
type Usual struct{ Events, Todos calendarapi.CalendarID }

// Usual is where new entries go.
func (s *Store) Usual(ctx context.Context) (Usual, error) {
	var u Usual
	err := each(ctx, s.db.Read, func(rows *sql.Rows) error {
		var todo bool
		var id calendarapi.CalendarID
		if err := rows.Scan(&todo, &id); err != nil {
			return err
		}
		if todo {
			u.Todos = id
		} else {
			u.Events = id
		}
		return nil
	}, usualSQL)
	if err != nil {
		return Usual{}, fmt.Errorf("read the usual calendars: %w", err)
	}
	return u, nil
}

// SetUsual has new events, or todos, go to the calendar.
func (s *Store) SetUsual(ctx context.Context, id calendarapi.CalendarID, todos bool) error {
	return s.onCalendar(ctx, "make usual", id, usualSetSQL, todos, id)
}

// Items are the records of a calendar, for an itemsync.Engine.
func (s *Store) Items(ctx context.Context, id calendarapi.CalendarID) (itemsync.Store, error) {
	var row int64
	if err := s.db.Read.QueryRowContext(ctx, calendarRowSQL, id).Scan(&row); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrNoCalendar
		}
		return nil, fmt.Errorf("open the calendar %s: %w", id, err)
	}
	items, err := sqlstore.Open(ctx, s.db, string(id), index{s: s, calendar: row})
	if err != nil {
		return nil, fmt.Errorf("open the calendar %s: %w", id, err)
	}
	return items, nil
}

// list is values as json_each reads them.
func list[T any](values []T) (string, error) {
	b, err := json.Marshal(values)
	return string(b), err
}
