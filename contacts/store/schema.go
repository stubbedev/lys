package store

import (
	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/lib/itemsync/sqlstore"
	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/textsearch"
)

const (
	sameName  = `'` + string(contactsapi.SameName) + `'`
	sameEmail = `'` + string(contactsapi.SameEmail) + `'`
)

func migrations() []sqlitedb.Migration {
	return []sqlitedb.Migration{{Schema: sqlstore.Schema + sqlstore.ProblemsSchema + sqlitedb.MarksSchema + `
	CREATE TABLE books (
		id INTEGER PRIMARY KEY,
		key TEXT NOT NULL,
		kind TEXT NOT NULL,
		account TEXT NOT NULL,
		place TEXT NOT NULL,
		name TEXT NOT NULL,
		read_only INTEGER NOT NULL CHECK (read_only IN (0, 1)),
		removed INTEGER NOT NULL DEFAULT 0 CHECK (removed IN (0, 1)),
		usual INTEGER NOT NULL DEFAULT 0 CHECK (usual IN (0, 1))
	) STRICT;
	CREATE UNIQUE INDEX books_by_key ON books (key);

	CREATE TABLE items (
		id INTEGER PRIMARY KEY,
		book INTEGER NOT NULL REFERENCES books (id) ON DELETE CASCADE,
		name TEXT NOT NULL,
		type TEXT NOT NULL,
		data BLOB NOT NULL
	) STRICT;
	CREATE UNIQUE INDEX items_by_name ON items (book, name);

	CREATE TABLE cards (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		key TEXT NOT NULL,
		item INTEGER NOT NULL REFERENCES items (id) ON DELETE CASCADE,
		book INTEGER NOT NULL REFERENCES books (id) ON DELETE CASCADE,
		nth INTEGER NOT NULL,
		uid TEXT NOT NULL,
		is_group INTEGER NOT NULL CHECK (is_group IN (0, 1)),
		person INTEGER NOT NULL,
		name TEXT NOT NULL,
		sort TEXT NOT NULL,
		organization TEXT NOT NULL,
		email TEXT NOT NULL,
		phone TEXT NOT NULL,
		picture TEXT NOT NULL,
		face TEXT NOT NULL,
		sent INTEGER NOT NULL,
		received INTEGER NOT NULL
	) STRICT;
	CREATE UNIQUE INDEX cards_by_key ON cards (key);
	CREATE INDEX cards_by_item ON cards (item, nth);
	CREATE INDEX cards_by_uid ON cards (book, uid);
	CREATE INDEX cards_by_person ON cards (person, book, id);
	CREATE INDEX cards_by_picture ON cards (picture) WHERE picture != '';
	CREATE INDEX cards_people ON cards (sort, id) WHERE person = id AND is_group = 0;
	CREATE INDEX cards_in_book ON cards (book, is_group, sort, id);

	CREATE TABLE traits (
		kind TEXT NOT NULL,
		value TEXT NOT NULL,
		card INTEGER NOT NULL REFERENCES cards (id) ON DELETE CASCADE,
		PRIMARY KEY (kind, value, card)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX traits_by_card ON traits (card);

	CREATE TABLE members (
		card INTEGER NOT NULL REFERENCES cards (id) ON DELETE CASCADE,
		uid TEXT NOT NULL,
		PRIMARY KEY (card, uid)
	) STRICT, WITHOUT ROWID;

	CREATE TABLE categories (
		book INTEGER NOT NULL REFERENCES books (id) ON DELETE CASCADE,
		name TEXT NOT NULL,
		card INTEGER NOT NULL REFERENCES cards (id) ON DELETE CASCADE,
		PRIMARY KEY (book, name, card)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX categories_by_card ON categories (card);

	CREATE TABLE days (
		month INTEGER NOT NULL,
		day INTEGER NOT NULL,
		card INTEGER NOT NULL REFERENCES cards (id) ON DELETE CASCADE,
		occasion TEXT NOT NULL,
		year INTEGER NOT NULL,
		PRIMARY KEY (month, day, card, occasion)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX days_by_card ON days (card);

	CREATE VIRTUAL TABLE card_words USING fts5 (
		names, rest,
		content = '', contentless_delete = 1,
		` + textsearch.Option + `, prefix = '1 2 3'
	);
	CREATE TRIGGER cards_words_delete AFTER DELETE ON cards
	BEGIN
		DELETE FROM card_words WHERE rowid = OLD.id;
	END;

	CREATE TABLE links (
		a TEXT NOT NULL,
		b TEXT NOT NULL,
		together INTEGER NOT NULL CHECK (together IN (0, 1)),
		PRIMARY KEY (a, b),
		CHECK (a < b)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX links_by_b ON links (b, a);

	CREATE TABLE met (
		id INTEGER PRIMARY KEY,
		address TEXT NOT NULL,
		name TEXT NOT NULL,
		sent INTEGER NOT NULL,
		received INTEGER NOT NULL,
		forgotten INTEGER NOT NULL DEFAULT 0 CHECK (forgotten IN (0, 1))
	) STRICT;
	CREATE UNIQUE INDEX met_by_address ON met (address);
	CREATE INDEX met_by_rank ON met (sent DESC, received DESC, id) WHERE forgotten = 0;

	CREATE TABLE met_keys (
		met INTEGER NOT NULL REFERENCES met (id) ON DELETE CASCADE,
		word TEXT NOT NULL,
		prefix TEXT NOT NULL,
		sent INTEGER NOT NULL,
		received INTEGER NOT NULL,
		PRIMARY KEY (met, word, prefix)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX met_keys_by_rank ON met_keys (prefix, sent DESC, received DESC, met, word);

	CREATE TABLE pictures (
		picture TEXT NOT NULL,
		side INTEGER NOT NULL,
		data BLOB NOT NULL,
		PRIMARY KEY (picture, side)
	) STRICT;`}, {Schema: textsearch.KeepVocabulary("card_words")}}
}
