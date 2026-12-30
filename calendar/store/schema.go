package store

import (
	"github.com/stubbedev/lys/calendar/calendarapi"
	"github.com/stubbedev/lys/lib/itemsync/sqlstore"
	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/textsearch"
)

func migrations() []sqlitedb.Migration {
	return []sqlitedb.Migration{{Schema: sqlstore.Schema + `
	CREATE TABLE calendars (
		id INTEGER PRIMARY KEY,
		key TEXT NOT NULL,
		kind TEXT NOT NULL,
		account TEXT NOT NULL,
		place TEXT NOT NULL,
		name TEXT NOT NULL,
		color TEXT NOT NULL,
		shown INTEGER NOT NULL CHECK (shown IN (0, 1)),
		position INTEGER NOT NULL,
		events INTEGER NOT NULL CHECK (events IN (0, 1)),
		todos INTEGER NOT NULL CHECK (todos IN (0, 1)),
		read_only INTEGER NOT NULL CHECK (read_only IN (0, 1)),
		removed INTEGER NOT NULL DEFAULT 0 CHECK (removed IN (0, 1))
	) STRICT;
	CREATE UNIQUE INDEX calendars_by_key ON calendars (key);

	CREATE TABLE usual (
		todo INTEGER PRIMARY KEY CHECK (todo IN (0, 1)),
		calendar INTEGER NOT NULL REFERENCES calendars (id) ON DELETE CASCADE
	) STRICT;
	CREATE INDEX usual_by_calendar ON usual (calendar);

	CREATE TABLE items (
		id INTEGER PRIMARY KEY,
		calendar INTEGER NOT NULL REFERENCES calendars (id) ON DELETE CASCADE,
		name TEXT NOT NULL,
		type TEXT NOT NULL,
		data BLOB NOT NULL
	) STRICT;
	CREATE UNIQUE INDEX items_by_name ON items (calendar, name);

	CREATE TABLE series (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		item INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
		calendar INTEGER NOT NULL REFERENCES calendars (id) ON DELETE CASCADE,
		uid TEXT NOT NULL,
		todo INTEGER NOT NULL CHECK (todo IN (0, 1)),
		open INTEGER NOT NULL CHECK (open IN (0, 1)),
		first INTEGER NOT NULL,
		personal INTEGER NOT NULL CHECK (personal IN (0, 1)),
		asked INTEGER NOT NULL CHECK (asked IN (0, 1)),
		alarm INTEGER,
		done INTEGER NOT NULL,
		position INTEGER NOT NULL,
		parent TEXT NOT NULL
	) STRICT;
	CREATE UNIQUE INDEX series_by_item ON series (item, uid);
	CREATE INDEX series_by_uid ON series (uid);
	CREATE INDEX series_by_calendar ON series (calendar);
	CREATE INDEX series_open ON series (todo, first) WHERE open = 1;
	CREATE INDEX series_personal ON series (item) WHERE personal = 1;
	CREATE INDEX series_asked ON series (id) WHERE asked = 1;
	CREATE INDEX series_by_alarm ON series (alarm) WHERE alarm IS NOT NULL;
	CREATE INDEX series_to_do ON series (calendar, position, id) WHERE todo = 1 AND done = 0;
	CREATE INDEX series_done ON series (done, id) WHERE todo = 1 AND done > 0;
	CREATE INDEX series_done_in ON series (calendar, done, id) WHERE todo = 1 AND done > 0;
	CREATE INDEX series_parts ON series (parent, id) WHERE parent != '';

	CREATE TABLE months (
		todo INTEGER NOT NULL,
		month INTEGER NOT NULL,
		series INTEGER NOT NULL REFERENCES series (id) ON DELETE CASCADE,
		PRIMARY KEY (todo, month, series)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX months_by_series ON months (series);

	CREATE VIRTUAL TABLE words USING fts5 (
		summary, location, rest,
		content = '', contentless_delete = 1,
		` + textsearch.Option + `
	);
	CREATE TRIGGER series_words_delete AFTER DELETE ON series
	BEGIN
		DELETE FROM words WHERE rowid = OLD.id;
	END;

	CREATE TABLE reminders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		series INTEGER NOT NULL REFERENCES series (id) ON DELETE CASCADE,
		kind TEXT NOT NULL,
		seconds INTEGER NOT NULL,
		zone TEXT NOT NULL,
		due INTEGER NOT NULL,
		again INTEGER
	) STRICT;
	CREATE UNIQUE INDEX reminders_by_series ON reminders (series);
	CREATE INDEX reminders_waiting ON reminders (due, id) WHERE again IS NULL;
	CREATE INDEX reminders_again ON reminders (again) WHERE again IS NOT NULL;

	CREATE TABLE problems (
		id INTEGER PRIMARY KEY,
		calendar INTEGER NOT NULL REFERENCES calendars (id) ON DELETE CASCADE,
		kind TEXT NOT NULL,
		item TEXT NOT NULL,
		copy TEXT NOT NULL,
		summary TEXT NOT NULL,
		said TEXT NOT NULL,
		at INTEGER NOT NULL
	) STRICT;
	CREATE INDEX problems_by_calendar ON problems (calendar);
	CREATE UNIQUE INDEX problems_refused ON problems (calendar, item) WHERE kind = '` + string(calendarapi.Refused) + `';

	CREATE TABLE letters (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		letter BLOB NOT NULL,
		due INTEGER NOT NULL,
		attempts INTEGER NOT NULL DEFAULT 0,
		failure TEXT NOT NULL DEFAULT ''
	) STRICT;
	CREATE INDEX letters_by_due ON letters (due, id);
	CREATE INDEX letters_failed ON letters (id) WHERE failure != '';

	CREATE TABLE adopted (
		folder TEXT PRIMARY KEY
	) STRICT, WITHOUT ROWID;`}, {Schema: sqlstore.ProblemsSchema + sqlitedb.MarksSchema + `
	INSERT INTO sync_problems (id, collection, kind, item, copy, title, said, at)
		SELECT p.id, s.id, p.kind, p.item, p.copy, p.summary, p.said, p.at
		FROM problems p JOIN calendars c ON c.id = p.calendar JOIN sync_collections s ON s.name = c.key;
	DROP TABLE problems;
	INSERT INTO marks SELECT folder FROM adopted;
	DROP TABLE adopted;`}, {Schema: `
	ALTER TABLE calendars ADD COLUMN teller TEXT NOT NULL DEFAULT '` + string(calendarapi.Asked) + `';`}, {Schema: `
	ALTER TABLE series ADD COLUMN asks INTEGER NOT NULL DEFAULT 0;
	ALTER TABLE series ADD COLUMN told INTEGER NOT NULL DEFAULT 0;
	CREATE INDEX series_untold ON series (id) WHERE asks > told;`}, textsearch.Reindex(textsearch.Texts{Table: "words", Columns: []string{"summary", "location", "rest"}}), {Schema: textsearch.KeepVocabulary("words")}}
}
