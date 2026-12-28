package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/digest"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
)

// Entry is an event or a todo as its calendar holds it.
type Entry struct {
	ID       int64
	Calendar calendarapi.CalendarID
	// Item is the item it is in, Content what that holds and File the same,
	// read.
	Item    itemsync.ID
	Content itemsync.Content
	File    *ical.Calendar
	Series  digest.Series
}

// Kind is events or todos.
type Kind bool

const (
	Events Kind = false
	Todos  Kind = true
)

const (
	entryColumns = `SELECT s.id, s.uid, c.key, i.id, i.name, i.type, i.data`
	entryJoins   = ` JOIN items i ON i.id = s.item JOIN calendars c ON c.id = s.calendar`
	entryFrom    = entryColumns + ` FROM series s` + entryJoins
	there        = ` AND c.removed = 0`
	shown        = there + ` AND c.shown = 1`

	// withinSQL are the series with a time in some months, and those without
	// end that began before then.
	withinSQL = entryColumns + ` FROM (
			SELECT series AS id FROM months WHERE todo = ?1 AND month BETWEEN ?2 AND ?3
			UNION SELECT id FROM series WHERE open = 1 AND todo = ?1 AND first < ?4
		) w CROSS JOIN series s ON s.id = w.id` + entryJoins + ` WHERE c.shown = 1` + there
	byIDSQL       = entryFrom + ` WHERE s.id IN (SELECT value FROM json_each(?))` + there
	byUIDSQL      = entryFrom + ` WHERE s.uid = ?` + there + ` ORDER BY s.id LIMIT ?`
	inCalendarSQL = entryColumns + ` FROM series s INDEXED BY series_by_calendar` + entryJoins + ` WHERE s.calendar = (SELECT id FROM calendars WHERE key = ?) AND s.id > ? ORDER BY s.id LIMIT ?`
	uidInSQL      = entryFrom + ` WHERE s.uid = ? AND c.key = ? ORDER BY s.id LIMIT 1`
	partsSQL      = entryFrom + ` WHERE s.parent != '' AND s.parent IN (SELECT value FROM json_each(?))` + there + ` ORDER BY s.id LIMIT ?`
	askedSQL      = entryFrom + ` WHERE s.asked = 1` + there + ` ORDER BY s.id LIMIT ?`
	searchSQL     = entryColumns + ` FROM words JOIN series s ON s.id = words.rowid` + entryJoins + `
		WHERE words MATCH ? AND s.todo = ?` + shown + ` ORDER BY words.rowid DESC LIMIT ?`

	toDoSQL = entryFrom + ` WHERE s.todo = 1 AND s.done = 0 AND s.calendar IN (SELECT id FROM calendars WHERE removed = 0 AND (key = ?1 OR ?1 = '' AND shown = 1))
		ORDER BY s.calendar, s.position, s.id LIMIT ?2`
	doneSQL   = entryFrom + ` WHERE s.todo = 1 AND s.done > 0 AND (s.done, s.id) < (?, ?)` + shown + ` ORDER BY s.done DESC, s.id DESC LIMIT ?`
	doneInSQL = entryFrom + ` WHERE s.todo = 1 AND s.done > 0 AND s.calendar = (SELECT id FROM calendars WHERE key = ?) AND (s.done, s.id) < (?, ?)` + there + `
		ORDER BY s.done DESC, s.id DESC LIMIT ?`
	positionsSQL = `SELECT s.position FROM series s WHERE s.todo = 1 AND s.done = 0 AND s.calendar = (SELECT id FROM calendars WHERE key = ?)
		ORDER BY s.position DESC LIMIT 1`
)

// entries reads the rows of a query of entryColumns, an item that holds
// several once.
func (s *Store) entries(ctx context.Context, what, query string, args ...any) ([]Entry, error) {
	type file struct {
		read   *ical.Calendar
		series map[string]digest.Series
	}
	files := map[int64]file{}
	zone := s.Reader().Zone
	var out []Entry
	err := each(ctx, s.db.Read, func(rows *sql.Rows) error {
		var e Entry
		var uid string
		var item int64
		var data []byte
		if err := rows.Scan(&e.ID, &uid, &e.Calendar, &item, &e.Item, &e.Content.Type, &data); err != nil {
			return err
		}
		f, ok := files[item]
		if !ok {
			read, err := ical.Read(data, zone)
			if err != nil {
				return fmt.Errorf("item %s: %w", e.Item, err)
			}
			f = file{read: read, series: map[string]digest.Series{}}
			for _, one := range digest.Of(read) {
				f.series[one.UID] = one
			}
			files[item] = f
		}
		e.Content.Data, e.File, e.Series = string(data), f.read, f.series[uid]
		out = append(out, e)
		return nil
	}, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

// Within are the entries of a kind, of calendars that are shown, that may have
// a time in the range: every one that does, and some near it.
func (s *Store) Within(ctx context.Context, kind Kind, from, to time.Time) ([]Entry, error) {
	return s.entries(ctx, "read the entries of a time", withinSQL, bool(kind), digest.Month(from), digest.Month(to), to.Unix())
}

// ByID are the entries of ids that there are.
func (s *Store) ByID(ctx context.Context, ids ...int64) ([]Entry, error) {
	names, err := list(ids)
	if err != nil {
		return nil, err
	}
	return s.entries(ctx, "read entries", byIDSQL, names)
}

// ByUID are the entries of a UID, of which each calendar may have one.
func (s *Store) ByUID(ctx context.Context, uid string, limit int) ([]Entry, error) {
	return s.entries(ctx, "read the entries of a UID", byUIDSQL, uid, limit)
}

// UIDIn is the entry of a UID in a calendar, false for none.
func (s *Store) UIDIn(ctx context.Context, uid string, id calendarapi.CalendarID) (Entry, bool, error) {
	found, err := s.entries(ctx, "read the entry of a UID", uidInSQL, uid, id)
	if err != nil || len(found) == 0 {
		return Entry{}, false, err
	}
	return found[0], true, nil
}

// InCalendar are the entries of a calendar, limit of them after the one of an
// ID.
func (s *Store) InCalendar(ctx context.Context, id calendarapi.CalendarID, after int64, limit int) ([]Entry, error) {
	return s.entries(ctx, "read a calendar", inCalendarSQL, id, after, limit)
}

// Parts are the todos that are parts of those of uids.
func (s *Store) Parts(ctx context.Context, uids []string, limit int) ([]Entry, error) {
	names, err := list(uids)
	if err != nil {
		return nil, err
	}
	return s.entries(ctx, "read the parts of todos", partsSQL, names, limit)
}

// Asked are the invitations nobody answered.
func (s *Store) Asked(ctx context.Context, limit int) ([]Entry, error) {
	return s.entries(ctx, "read the invitations", askedSQL, limit)
}

// match is an FTS5 query for the beginnings of words, "" for none.
func match(words string) string {
	var b strings.Builder
	for word := range strings.FieldsSeq(words) {
		if b.Len() > 0 {
			b.WriteByte(' ')
		}
		b.WriteByte('"')
		b.WriteString(strings.ReplaceAll(word, `"`, `""`))
		b.WriteString(`"*`)
	}
	return b.String()
}

// Search are the entries of a kind with words that begin as those given do,
// the last added first.
func (s *Store) Search(ctx context.Context, kind Kind, words string, limit int) ([]Entry, error) {
	query := match(words)
	if query == "" {
		return nil, nil
	}
	return s.entries(ctx, "search the calendars", searchSQL, query, bool(kind), limit)
}

// ToDo are the todos of a list that are not done, in its order, or of every
// list that is shown for "".
func (s *Store) ToDo(ctx context.Context, in calendarapi.CalendarID, limit int) ([]Entry, error) {
	return s.entries(ctx, "read the todos", toDoSQL, in, limit)
}

// Done are the todos of a list, or of every one for "", that are done: the
// last first, those before the one of an ID that was done at a time.
func (s *Store) Done(ctx context.Context, in calendarapi.CalendarID, before time.Time, id int64, limit int) ([]Entry, error) {
	const what = "read the todos that are done"
	if in == "" {
		return s.entries(ctx, what, doneSQL, before.Unix(), id, limit)
	}
	return s.entries(ctx, what, doneInSQL, in, before.Unix(), id, limit)
}

// LastPosition is the place of the last todo in a list, 0 for none.
func (s *Store) LastPosition(ctx context.Context, in calendarapi.CalendarID) (int, error) {
	var last int
	if err := each(ctx, s.db.Read, func(rows *sql.Rows) error { return rows.Scan(&last) }, positionsSQL, in); err != nil {
		return 0, fmt.Errorf("find the end of a list: %w", err)
	}
	return last, nil
}
