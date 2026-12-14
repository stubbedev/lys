package store

var migrations = []string{
	`CREATE TABLE accounts (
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
		tokenize = 'unicode61 remove_diacritics 2'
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
	END;`,
	`CREATE INDEX messages_by_message_id ON messages (message_id);`,
	`ALTER TABLE folders ADD COLUMN delim TEXT NOT NULL DEFAULT '';`,
}
