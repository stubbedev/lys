package store

import (
	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/textsearch"
)

var migrations = []sqlitedb.Migration{
	{Schema: `CREATE TABLE accounts (
		id INTEGER PRIMARY KEY,
		name TEXT NOT NULL
	) STRICT;
	CREATE UNIQUE INDEX accounts_by_name ON accounts (name);

	CREATE TABLE folders (
		id INTEGER PRIMARY KEY,
		account INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
		name TEXT NOT NULL,
		role TEXT NOT NULL,
		uidvalidity INTEGER NOT NULL DEFAULT 0,
		uidnext INTEGER NOT NULL DEFAULT 0,
		highestmodseq INTEGER NOT NULL DEFAULT 0,
		unread INTEGER NOT NULL DEFAULT 0 CHECK (unread >= 0)
	) STRICT;
	CREATE UNIQUE INDEX folders_by_name ON folders (account, name);

	CREATE TABLE threads (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		account INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE
	) STRICT;
	CREATE INDEX threads_by_account ON threads (account);

	CREATE TABLE thread_refs (
		account INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
		message_id TEXT NOT NULL,
		thread INTEGER NOT NULL REFERENCES threads (id) ON DELETE CASCADE,
		PRIMARY KEY (account, message_id)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX thread_refs_by_thread ON thread_refs (thread);

	CREATE TABLE messages (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		folder INTEGER NOT NULL REFERENCES folders (id) ON DELETE CASCADE,
		uid INTEGER NOT NULL,
		thread INTEGER NOT NULL REFERENCES threads (id),
		message_id TEXT NOT NULL,
		in_reply_to TEXT NOT NULL,
		date INTEGER NOT NULL,
		sender_name TEXT NOT NULL,
		sender_addr TEXT NOT NULL,
		subject TEXT NOT NULL,
		recipients TEXT NOT NULL,
		snippet TEXT NOT NULL,
		size INTEGER NOT NULL,
		flags INTEGER NOT NULL,
		seen INTEGER NOT NULL GENERATED ALWAYS AS (flags & 1) STORED
	) STRICT;
	CREATE UNIQUE INDEX messages_by_uid ON messages (folder, uid);
	CREATE INDEX messages_flags ON messages (folder, uid, flags);
	CREATE INDEX messages_by_date ON messages (folder, date, id);
	CREATE INDEX messages_unread ON messages (folder, date, id) WHERE seen = 0;
	CREATE INDEX messages_by_thread ON messages (thread, date, id);

	CREATE VIRTUAL TABLE message_text USING fts5 (
		sender, subject, body,
		content = '', contentless_delete = 1,
		` + textsearch.Option + `
	);

	CREATE TRIGGER messages_unread_insert AFTER INSERT ON messages WHEN NEW.seen = 0
	BEGIN
		UPDATE folders SET unread = unread + 1 WHERE id = NEW.folder;
	END;
	CREATE TRIGGER messages_unread_delete AFTER DELETE ON messages WHEN OLD.seen = 0
	BEGIN
		UPDATE folders SET unread = unread - 1 WHERE id = OLD.folder;
	END;
	CREATE TRIGGER messages_unread_update AFTER UPDATE OF flags, folder ON messages
	WHEN OLD.seen != NEW.seen OR OLD.folder != NEW.folder
	BEGIN
		UPDATE folders SET unread = unread - (1 - OLD.seen) WHERE id = OLD.folder;
		UPDATE folders SET unread = unread + (1 - NEW.seen) WHERE id = NEW.folder;
	END;
	CREATE TRIGGER messages_text_delete AFTER DELETE ON messages
	BEGIN
		DELETE FROM message_text WHERE rowid = OLD.id;
	END;`},
	{Schema: `CREATE INDEX messages_by_message_id ON messages (message_id);`},
	{Schema: `ALTER TABLE folders ADD COLUMN delim TEXT NOT NULL DEFAULT '';`},
	{Schema: `CREATE TABLE addresses (
		id INTEGER PRIMARY KEY,
		addr TEXT NOT NULL,
		name TEXT NOT NULL,
		sent INTEGER NOT NULL DEFAULT 0 CHECK (sent >= 0),
		received INTEGER NOT NULL DEFAULT 0 CHECK (received >= 0)
	) STRICT;
	CREATE UNIQUE INDEX addresses_by_addr ON addresses (addr);
	CREATE INDEX addresses_by_rank ON addresses (sent DESC, received DESC, id);

	CREATE TABLE address_uses (
		address INTEGER NOT NULL REFERENCES addresses (id) ON DELETE CASCADE,
		message TEXT NOT NULL,
		account INTEGER NOT NULL REFERENCES accounts (id) ON DELETE CASCADE,
		use INTEGER NOT NULL,
		PRIMARY KEY (address, message)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX address_uses_by_account ON address_uses (account);

	CREATE TABLE address_keys (
		address INTEGER NOT NULL REFERENCES addresses (id) ON DELETE CASCADE,
		word TEXT NOT NULL,
		prefix TEXT NOT NULL,
		sent INTEGER NOT NULL,
		received INTEGER NOT NULL,
		PRIMARY KEY (address, word, prefix)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX address_keys_by_rank ON address_keys (prefix, sent DESC, received DESC, address, word);

	CREATE TRIGGER address_uses_insert AFTER INSERT ON address_uses
	BEGIN
		UPDATE addresses SET sent = sent + (NEW.use = ` + useSent.literal() + `), received = received + (NEW.use = ` + useReceived.literal() + `)
		WHERE id = NEW.address;
	END;
	CREATE TRIGGER address_uses_delete AFTER DELETE ON address_uses
	BEGIN
		UPDATE addresses SET sent = sent - (OLD.use = ` + useSent.literal() + `), received = received - (OLD.use = ` + useReceived.literal() + `)
		WHERE id = OLD.address;
		DELETE FROM addresses WHERE id = OLD.address
			AND NOT EXISTS (SELECT 1 FROM address_uses WHERE address = OLD.address);
	END;
	CREATE TRIGGER addresses_rank AFTER UPDATE OF sent, received ON addresses
	BEGIN
		UPDATE address_keys SET sent = NEW.sent, received = NEW.received WHERE address = NEW.id;
	END;`, Fill: fillAddresses},
	{Schema: `ALTER TABLE messages ADD COLUMN attachments INTEGER NOT NULL DEFAULT 0 CHECK (attachments IN (0, 1));`},
	{Schema: `CREATE INDEX messages_by_sender ON messages (sender_addr COLLATE NOCASE, date, id);`},
	{Schema: `ALTER TABLE messages ADD COLUMN pending INTEGER NOT NULL DEFAULT 0;
	CREATE INDEX messages_pending ON messages (folder, uid) WHERE pending != 0;`},
	{Schema: `ALTER TABLE messages ADD COLUMN flagged INTEGER NOT NULL GENERATED ALWAYS AS ((flags & ` + FlagFlagged.literal() + `) != 0) VIRTUAL;
	CREATE INDEX messages_flagged ON messages (folder, date, id) WHERE flagged = 1;
	CREATE INDEX messages_attached ON messages (folder, date, id) WHERE attachments = 1;`},
	// A first fetch used to keep what an interrupted one before it had left,
	// and a server asked for the changes since a modseq names neither what was
	// expunged nor what was read before it. A folder that knows no modseq is
	// compared with the server in full, once.
	{Schema: `UPDATE folders SET highestmodseq = 0;`},
	{Fill: clearSnippets},
	// The contacts find addresses now, and are told of every one there is.
	{Schema: `DROP TRIGGER addresses_rank;
	DROP TABLE address_keys;
	DROP INDEX addresses_by_rank;
	ALTER TABLE addresses ADD COLUMN told INTEGER NOT NULL DEFAULT 0 CHECK (told IN (0, 1));
	CREATE INDEX addresses_untold ON addresses (id) WHERE told = 0;
	CREATE TRIGGER addresses_change AFTER UPDATE OF name, sent, received ON addresses WHEN NEW.told = 1
	BEGIN
		UPDATE addresses SET told = 0 WHERE id = NEW.id;
	END;`},
	textsearch.Reindex(textsearch.Texts{Table: "message_text", Columns: []string{"sender", "subject", "body"}}),
	{Schema: textsearch.KeepVocabulary("message_text")},
}
