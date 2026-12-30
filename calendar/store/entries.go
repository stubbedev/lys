package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/calendar/digest"
	"github.com/stubbedev/lys/lib/ical"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/textsearch"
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
	byUIDsSQL     = entryFrom + ` WHERE s.uid IN (SELECT value FROM json_each(?))` + there
	inCalendarSQL = entryColumns + ` FROM series s INDEXED BY series_by_calendar` + entryJoins + ` WHERE s.calendar = (SELECT id FROM calendars WHERE key = ?) AND s.id > ? ORDER BY s.id LIMIT ?`
	uidsInSQL     = entryColumns + ` FROM series s INDEXED BY series_by_uid` + entryJoins + ` WHERE s.uid IN (SELECT value FROM json_each(?)) AND c.key = ? ORDER BY s.id`
	partsSQL      = entryFrom + ` WHERE s.parent != '' AND s.parent IN (SELECT value FROM json_each(?))` + there + ` ORDER BY s.id LIMIT ?`
	partCountsSQL = `SELECT c.key, s.parent, COUNT(*), SUM(s.done > 0) FROM series s JOIN calendars c ON c.id = s.calendar
		WHERE s.parent != '' AND s.parent IN (SELECT value FROM json_each(?)) AND s.todo = 1` + there + ` GROUP BY s.parent, c.key`
	askedSQL  = entryFrom + ` WHERE s.asked = 1` + there + ` ORDER BY s.id LIMIT ?`
	untoldSQL = entryFrom + ` WHERE s.asks > s.told` + shown + ` ORDER BY s.id LIMIT ?`
	toldSQL   = `UPDATE series SET told = asks WHERE id IN (SELECT value FROM json_each(?))`
	searchSQL = entryColumns + ` FROM words JOIN series s ON s.id = words.rowid` + entryJoins + `
		WHERE words MATCH ? AND s.todo = ?` + shown + ` ORDER BY words.rowid DESC LIMIT ?`

	toDoSQL = entryFrom + ` WHERE s.todo = 1 AND s.done = 0 AND s.calendar IN (SELECT id FROM calendars WHERE removed = 0 AND (key = ?1 OR ?1 = '' AND shown = 1))
		ORDER BY s.calendar, s.position, s.id LIMIT ?2`
	doneSQL   = entryFrom + ` WHERE s.todo = 1 AND s.done > 0 AND (s.done, s.id) < (?, ?)` + shown + ` ORDER BY s.done DESC, s.id DESC LIMIT ?`
	doneInSQL = entryFrom + ` WHERE s.todo = 1 AND s.done > 0 AND s.calendar = (SELECT id FROM calendars WHERE key = ?) AND (s.done, s.id) < (?, ?)` + there + `
		ORDER BY s.done DESC, s.id DESC LIMIT ?`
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
	err := sqlitedb.Each(ctx, s.db.Read, func(rows *sql.Rows) error {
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
	names, err := sqlitedb.List(ids)
	if err != nil {
		return nil, err
	}
	return s.entries(ctx, "read entries", byIDSQL, names)
}

// ByUID are the entries of a UID, of which each calendar may have one.
func (s *Store) ByUID(ctx context.Context, uid string, limit int) ([]Entry, error) {
	return s.entries(ctx, "read the entries of a UID", byUIDSQL, uid, limit)
}

// ByUIDs are the entries of some UIDs in every calendar.
func (s *Store) ByUIDs(ctx context.Context, uids []string) ([]Entry, error) {
	names, err := sqlitedb.List(uids)
	if err != nil {
		return nil, err
	}
	return s.entries(ctx, "read the entries of UIDs", byUIDsSQL, names)
}

// UIDsIn are the entries of some UIDs in a calendar.
func (s *Store) UIDsIn(ctx context.Context, uids []string, id calendarapi.CalendarID) ([]Entry, error) {
	names, err := sqlitedb.List(uids)
	if err != nil {
		return nil, err
	}
	return s.entries(ctx, "read the entries of UIDs", uidsInSQL, names, id)
}

// InCalendar are the entries of a calendar, limit of them after the one of an
// ID.
func (s *Store) InCalendar(ctx context.Context, id calendarapi.CalendarID, after int64, limit int) ([]Entry, error) {
	return s.entries(ctx, "read a calendar", inCalendarSQL, id, after, limit)
}

// Parts are the todos that are parts of those of uids.
func (s *Store) Parts(ctx context.Context, uids []string, limit int) ([]Entry, error) {
	names, err := sqlitedb.List(uids)
	if err != nil {
		return nil, err
	}
	return s.entries(ctx, "read the parts of todos", partsSQL, names, limit)
}

// Whole is a todo that others are parts of.
type Whole struct {
	Calendar calendarapi.CalendarID
	UID      string
}

// PartCount is how many parts a todo has, and how many of them are done.
type PartCount struct{ All, Done uint32 }

// PartCounts are those of the todos of uids that have parts.
func (s *Store) PartCounts(ctx context.Context, uids []string) (map[Whole]PartCount, error) {
	names, err := sqlitedb.List(uids)
	if err != nil {
		return nil, err
	}
	out := map[Whole]PartCount{}
	if err := sqlitedb.Each(ctx, s.db.Read, func(rows *sql.Rows) error {
		var w Whole
		var n PartCount
		err := rows.Scan(&w.Calendar, &w.UID, &n.All, &n.Done)
		out[w] = n
		return err
	}, partCountsSQL, names); err != nil {
		return nil, fmt.Errorf("count the parts of %d todos: %w", len(uids), err)
	}
	return out, nil
}

// Asked are the invitations nobody answered.
func (s *Store) Asked(ctx context.Context, limit int) ([]Entry, error) {
	return s.entries(ctx, "read the invitations", askedSQL, limit)
}

// Untold are the invitations that nobody answered and that Told did not name as
// they are now, of calendars that are shown.
func (s *Store) Untold(ctx context.Context, limit int) ([]Entry, error) {
	return s.entries(ctx, "read the new invitations", untoldSQL, limit)
}

// Told notes that the user was told of invitations.
func (s *Store) Told(ctx context.Context, ids []int64) error {
	names, err := sqlitedb.List(ids)
	if err == nil {
		_, err = s.db.Write.ExecContext(ctx, toldSQL, names)
	}
	if err != nil {
		return fmt.Errorf("note the invitations that were told of: %w", err)
	}
	return nil
}

// Search are the entries of a kind that words, a textsearch.Query of
// beginnings, find, the last added first.
func (s *Store) Search(ctx context.Context, kind Kind, words string, limit int) ([]Entry, error) {
	return s.search(ctx, kind, textsearch.Parse(words, textsearch.EachBegins), limit)
}

func (s *Store) search(ctx context.Context, kind Kind, q textsearch.Query, limit int) ([]Entry, error) {
	return s.entries(ctx, "search the calendars", searchSQL, q.Match(), bool(kind), limit)
}

// Turn is what one turn of a textsearch.Search found, the last added first.
type Turn struct{ Events, Todos []Entry }

// Find is Search for events and todos that goes on where that finds too little,
// limit of each at most. It tells what was searched for instead of words, ""
// for nothing else.
func (s *Store) Find(ctx context.Context, words string, limit int) (turns []Turn, instead string, err error) {
	look := s.words.Search(words, textsearch.EachBegins)
	events, todos := 0, 0
	for {
		var turn Turn
		if turn.Events, err = s.search(ctx, Events, look.Query(), limit-events); err != nil {
			return nil, "", err
		}
		if turn.Todos, err = s.search(ctx, Todos, look.Query(), limit-todos); err != nil {
			return nil, "", err
		}
		turns = append(turns, turn)
		events, todos = events+len(turn.Events), todos+len(turn.Todos)
		if events == limit && todos == limit {
			break
		}
		if more, err := look.Loosen(ctx, events+todos > 0); err != nil {
			return nil, "", fmt.Errorf("find events and todos by %q: %w", words, err)
		} else if !more {
			break
		}
	}
	return turns, look.Reach().Instead, nil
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
