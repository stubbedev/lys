package store

import (
	"context"

	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/sqlstore"
	"github.com/stubbedev/lys/lib/sqlitedb"
)

const namedSQL = entryFrom + ` WHERE i.calendar = (SELECT id FROM calendars WHERE key = ?) AND i.name IN (SELECT value FROM json_each(?)) ORDER BY s.id`

// Problems are the changes of entries that did not go as they were made, those of
// a calendar by its ID.
func (s *Store) Problems() sqlstore.Problems { return sqlstore.Problems{DB: s.db} }

// Marks remember which folders were made calendars once, for the shell's
// configuration that named them.
func (s *Store) Marks() sqlitedb.Marks { return sqlitedb.Marks{DB: s.db} }

// InItems are the entries of items of a calendar.
func (s *Store) InItems(ctx context.Context, in calendarapi.CalendarID, items []itemsync.ID) ([]Entry, error) {
	names, err := sqlitedb.List(items)
	if err != nil {
		return nil, err
	}
	return s.entries(ctx, "read the entries of items", namedSQL, in, names)
}
