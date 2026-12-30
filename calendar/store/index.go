package store

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"time"

	"github.com/stubbedev/lys/calendar/digest"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/sqlitedb"
)

const (
	itemWriteSQL = `INSERT INTO items (calendar, name, type, data) VALUES (?, ?, ?, ?)
		ON CONFLICT (calendar, name) DO UPDATE SET type = excluded.type, data = excluded.data RETURNING id`
	itemsDropSQL = `DELETE FROM items WHERE calendar = ? AND name IN (SELECT value FROM json_each(?))`

	alarmsSQL      = `SELECT uid, alarm FROM series WHERE item = ? AND alarm IS NOT NULL ORDER BY uid`
	seriesWriteSQL = `INSERT INTO series (item, calendar, uid, todo, open, first, personal, asked, asks, alarm, done, position, parent)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (item, uid) DO UPDATE SET todo = excluded.todo, open = excluded.open, first = excluded.first, personal = excluded.personal,
		asked = excluded.asked, asks = excluded.asks, alarm = excluded.alarm, done = excluded.done, position = excluded.position, parent = excluded.parent
		RETURNING id`
	seriesLeftSQL = `DELETE FROM series WHERE item = ? AND uid NOT IN (SELECT value FROM json_each(?))`
	monthsDropSQL = `DELETE FROM months WHERE series = ?`
	monthsAddSQL  = `INSERT INTO months (todo, month, series) SELECT ?, value, ? FROM json_each(?)`
	wordsDropSQL  = `DELETE FROM words WHERE rowid = ?`
	wordsAddSQL   = `INSERT INTO words (rowid, summary, location, rest) VALUES (?, ?, ?, ?)`
	remindedSQL   = `DELETE FROM reminders WHERE series = ?`

	// personalSQL are the items that are others for another reader.
	personalSQL = `SELECT id, calendar, data FROM items WHERE id IN (SELECT item FROM series WHERE personal = 1) ORDER BY id`
)

// index implements sqlstore.Index for one calendar.
type index struct {
	s        *Store
	calendar int64
}

// Written implements sqlstore.Index.
func (x index) Written(ctx context.Context, tx *sql.Tx, records []itemsync.Record) error {
	w, err := newWriter(ctx, tx, x.s.Reader(), x.s.now())
	if err != nil {
		return fmt.Errorf("find what changed by: %w", err)
	}
	defer w.close()
	var deleted []itemsync.ID
	for _, r := range records {
		shown := r.Shown()
		if shown == nil {
			deleted = append(deleted, r.ID)
			continue
		}
		var item int64
		if err := w.stmts[itemWriteSQL].QueryRowContext(ctx, x.calendar, r.ID, shown.Type, []byte(shown.Data)).Scan(&item); err != nil {
			return fmt.Errorf("find %s by: %w", r.ID, err)
		}
		if err := w.write(ctx, item, x.calendar, []byte(shown.Data)); err != nil {
			return fmt.Errorf("find %s by: %w", r.ID, err)
		}
	}
	if len(deleted) == 0 {
		return nil
	}
	return x.Dropped(ctx, tx, deleted)
}

// Dropped implements sqlstore.Index.
func (x index) Dropped(ctx context.Context, tx *sql.Tx, ids []itemsync.ID) error {
	names, err := sqlitedb.List(ids)
	if err == nil {
		_, err = tx.ExecContext(ctx, itemsDropSQL, x.calendar, names)
	}
	if err != nil {
		return fmt.Errorf("take %d items out: %w", len(ids), err)
	}
	return nil
}

// writer writes what items are found by.
type writer struct {
	stmts  map[string]*sql.Stmt
	reader digest.Reader
	now    time.Time
}

func newWriter(ctx context.Context, tx *sql.Tx, reader digest.Reader, now time.Time) (*writer, error) {
	w := &writer{stmts: map[string]*sql.Stmt{}, reader: reader, now: now}
	for _, query := range [...]string{
		itemWriteSQL, alarmsSQL, seriesWriteSQL, seriesLeftSQL, monthsDropSQL, monthsAddSQL, wordsDropSQL, wordsAddSQL, remindedSQL,
	} {
		st, err := tx.PrepareContext(ctx, query)
		if err != nil {
			w.close()
			return nil, err
		}
		w.stmts[query] = st
	}
	return w, nil
}

func (w *writer) close() {
	for _, st := range w.stmts {
		_ = st.Close()
	}
}

// exec runs queries of the same arguments' order one after the other.
func (w *writer) exec(ctx context.Context, query string, args ...any) error {
	_, err := w.stmts[query].ExecContext(ctx, args...)
	return err
}

// overdue are the alarms of an item that came and were not told of yet, by
// UID: writing the item anew does not lose them.
func (w *writer) overdue(ctx context.Context, item int64) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	rows, err := w.stmts[alarmsSQL].QueryContext(ctx, item)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var uid string
		var alarm int64
		if err := rows.Scan(&uid, &alarm); err != nil {
			return nil, err
		}
		if at := time.Unix(alarm, 0); !at.After(w.now) {
			out[uid] = at
		}
	}
	return out, rows.Err()
}

// write tells what the item is found by. One that does not read is found by
// nothing.
func (w *writer) write(ctx context.Context, item, calendar int64, data []byte) error {
	file, err := ical.Read(data, w.reader.Zone)
	var all []digest.Series
	if err != nil {
		log.Printf("calendar: an item does not read: %v", err)
	} else {
		all = digest.Of(file)
	}
	overdue, err := w.overdue(ctx, item)
	if err != nil {
		return err
	}
	uids := make([]string, len(all))
	for i := range all {
		uids[i] = all[i].UID
		if err := w.series(ctx, item, calendar, &all[i], overdue[all[i].UID]); err != nil {
			return err
		}
	}
	kept, err := sqlitedb.List(uids)
	if err != nil {
		return err
	}
	return w.exec(ctx, seriesLeftSQL, item, kept)
}

func (w *writer) series(ctx context.Context, item, calendar int64, s *digest.Series, overdue time.Time) error {
	x := s.Extent(w.reader)
	after := w.now
	if !overdue.IsZero() {
		after = overdue.Add(-time.Nanosecond)
	}
	var alarm sql.NullInt64
	if next := s.Next(after, w.reader); !next.IsZero() {
		alarm = sql.NullInt64{Int64: next.Unix(), Valid: true}
	}
	done := int64(0)
	if s.Todo {
		if at := s.Done(); !at.IsZero() {
			done = max(1, at.Unix())
		}
	}
	first := int64(0)
	if !x.First.IsZero() {
		first = x.First.Unix()
	}
	asks := s.Asks(w.reader)
	var id int64
	if err := w.stmts[seriesWriteSQL].QueryRowContext(ctx, item, calendar, s.UID, s.Todo, x.Open, first, s.Personal(), asks > 0, asks,
		alarm, done, s.Entry.Order, s.Entry.Parent).Scan(&id); err != nil {
		return err
	}
	months, err := sqlitedb.List(x.Months)
	if err != nil {
		return err
	}
	if done > 0 {
		if err := w.exec(ctx, remindedSQL, id); err != nil {
			return err
		}
	}
	if err := w.exec(ctx, monthsDropSQL, id); err != nil {
		return err
	}
	if len(x.Months) > 0 {
		if err := w.exec(ctx, monthsAddSQL, s.Todo, id, months); err != nil {
			return err
		}
	}
	if err := w.exec(ctx, wordsDropSQL, id); err != nil {
		return err
	}
	summary, location, rest := s.Words()
	return w.exec(ctx, wordsAddSQL, id, summary, location, rest)
}

// SetReader has the calendars read by another, which changes when days and
// floating times are, and what the reader was asked to.
func (s *Store) SetReader(ctx context.Context, reader digest.Reader) error {
	s.reader.Store(&reader)
	return s.db.InTx(ctx, "read the calendars for another", func(tx *sql.Tx) error {
		type item struct {
			id, calendar int64
			data         []byte
		}
		var items []item
		if err := sqlitedb.Each(ctx, tx, func(rows *sql.Rows) error {
			var i item
			err := rows.Scan(&i.id, &i.calendar, &i.data)
			items = append(items, i)
			return err
		}, personalSQL); err != nil {
			return err
		}
		w, err := newWriter(ctx, tx, reader, s.now())
		if err != nil {
			return err
		}
		defer w.close()
		for _, i := range items {
			if err := w.write(ctx, i.id, i.calendar, i.data); err != nil {
				return err
			}
		}
		return nil
	})
}
