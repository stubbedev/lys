package store

import (
	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/textsearch"
)

var migrations = []sqlitedb.Migration{
	{Schema: `
	CREATE TABLE workspaces (
		num INTEGER PRIMARY KEY,
		id TEXT NOT NULL,
		root TEXT NOT NULL,
		trusted INTEGER NOT NULL DEFAULT 0,
		opened INTEGER NOT NULL
	) STRICT;
	CREATE UNIQUE INDEX workspaces_by_id ON workspaces (id);
	CREATE UNIQUE INDEX workspaces_by_root ON workspaces (root);
	CREATE INDEX workspaces_by_opened ON workspaces (opened, num);

	CREATE TABLE sessions (
		num INTEGER PRIMARY KEY,
		id TEXT NOT NULL,
		workspace TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
		parent TEXT REFERENCES sessions (id) ON DELETE CASCADE,
		title TEXT NOT NULL,
		updated INTEGER NOT NULL,
		unattended INTEGER NOT NULL,
		session TEXT NOT NULL,
		setup TEXT
	) STRICT;
	CREATE UNIQUE INDEX sessions_by_id ON sessions (id);
	CREATE INDEX sessions_by_updated ON sessions (updated, num) WHERE parent IS NULL;
	CREATE INDEX sessions_by_workspace ON sessions (workspace, updated, num) WHERE parent IS NULL;
	CREATE INDEX sessions_of_workspace ON sessions (workspace);
	CREATE INDEX sessions_by_parent ON sessions (parent) WHERE parent IS NOT NULL;

	CREATE VIRTUAL TABLE session_titles USING fts5 (
		title, content = '', contentless_delete = 1, ` + textsearch.Option + `
	);
	CREATE TRIGGER session_titles_insert AFTER INSERT ON sessions WHEN NEW.parent IS NULL BEGIN
		INSERT INTO session_titles (rowid, title) VALUES (NEW.num, NEW.title);
	END;
	CREATE TRIGGER session_titles_update AFTER UPDATE OF title ON sessions
	WHEN NEW.parent IS NULL AND NEW.title <> OLD.title BEGIN
		INSERT OR REPLACE INTO session_titles (rowid, title) VALUES (NEW.num, NEW.title);
	END;
	CREATE TRIGGER session_titles_delete AFTER DELETE ON sessions WHEN OLD.parent IS NULL BEGIN
		DELETE FROM session_titles WHERE rowid = OLD.num;
	END;

	CREATE TABLE messages (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		session TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
		kind TEXT NOT NULL,
		provider TEXT NOT NULL,
		model TEXT NOT NULL,
		created INTEGER NOT NULL,
		finish TEXT,
		sent TEXT,
		introduced TEXT,
		keeps INTEGER,
		open INTEGER NOT NULL
	) STRICT;
	CREATE INDEX messages_by_session ON messages (session, id);
	CREATE INDEX messages_summaries ON messages (session, id, keeps) WHERE keeps IS NOT NULL;
	CREATE INDEX messages_open ON messages (id, session) WHERE open = 1;

	CREATE TABLE parts (
		message INTEGER NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
		idx INTEGER NOT NULL,
		part TEXT NOT NULL,
		PRIMARY KEY (message, idx)
	) STRICT;
	CREATE TABLE deltas (
		message INTEGER NOT NULL,
		idx INTEGER NOT NULL,
		start INTEGER NOT NULL,
		text TEXT NOT NULL,
		PRIMARY KEY (message, idx, start),
		FOREIGN KEY (message, idx) REFERENCES parts (message, idx) ON DELETE CASCADE
	) STRICT, WITHOUT ROWID;

	CREATE TABLE prompts (
		session TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
		place INTEGER NOT NULL,
		run TEXT NOT NULL,
		text TEXT NOT NULL,
		files TEXT,
		PRIMARY KEY (session, place)
	) STRICT;

	CREATE TABLE seen (
		session TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
		path TEXT NOT NULL,
		version TEXT NOT NULL,
		PRIMARY KEY (session, path)
	) STRICT, WITHOUT ROWID;

	CREATE TABLE usage (
		id INTEGER PRIMARY KEY,
		at INTEGER NOT NULL,
		session TEXT NOT NULL,
		provider TEXT NOT NULL,
		model TEXT NOT NULL,
		input INTEGER NOT NULL,
		cache_read INTEGER NOT NULL,
		cache_write INTEGER NOT NULL,
		output INTEGER NOT NULL,
		reasoning INTEGER NOT NULL,
		cost INTEGER NOT NULL,
		took INTEGER NOT NULL
	) STRICT;
	CREATE INDEX usage_by_time ON usage (at);
	`},
	{Schema: `
	CREATE TABLE consents (
		workspace TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
		what TEXT NOT NULL,
		digest TEXT NOT NULL,
		PRIMARY KEY (workspace, what)
	) STRICT, WITHOUT ROWID;
	`},
	{Schema: `
	CREATE TABLE memories (
		num INTEGER PRIMARY KEY,
		id TEXT NOT NULL,
		scope TEXT NOT NULL,
		category TEXT NOT NULL,
		title TEXT NOT NULL,
		content TEXT NOT NULL,
		pinned INTEGER NOT NULL,
		updated INTEGER NOT NULL,
		uses INTEGER NOT NULL
	) STRICT;
	CREATE UNIQUE INDEX memories_by_id ON memories (id);
	CREATE UNIQUE INDEX memories_by_title ON memories (scope, title);
	CREATE INDEX memories_by_updated ON memories (scope, pinned, updated, num);
	CREATE INDEX memories_by_uses ON memories (scope, pinned, uses, updated, num);

	CREATE VIRTUAL TABLE memory_texts USING fts5 (
		title, content, content = '', contentless_delete = 1, ` + textsearch.Option + `
	);
	CREATE TRIGGER memory_texts_insert AFTER INSERT ON memories BEGIN
		INSERT INTO memory_texts (rowid, title, content) VALUES (NEW.num, NEW.title, NEW.content);
	END;
	CREATE TRIGGER memory_texts_update AFTER UPDATE OF title, content ON memories BEGIN
		DELETE FROM memory_texts WHERE rowid = OLD.num;
		INSERT INTO memory_texts (rowid, title, content) VALUES (NEW.num, NEW.title, NEW.content);
	END;
	CREATE TRIGGER memory_texts_delete AFTER DELETE ON memories BEGIN
		DELETE FROM memory_texts WHERE rowid = OLD.num;
	END;
	`},
	{Schema: `
	CREATE TABLE rewinds (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		session TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
		restored TEXT NOT NULL,
		former INTEGER NOT NULL,
		todos TEXT,
		context INTEGER NOT NULL
	) STRICT;
	CREATE INDEX rewinds_by_session ON rewinds (session);

	CREATE TABLE checkpoints (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		workspace TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
		message INTEGER REFERENCES messages (id) ON DELETE CASCADE,
		rewind INTEGER REFERENCES rewinds (id) ON DELETE CASCADE,
		files TEXT NOT NULL,
		CHECK ((message IS NULL) <> (rewind IS NULL))
	) STRICT;
	CREATE INDEX checkpoints_by_workspace ON checkpoints (workspace, id);
	CREATE UNIQUE INDEX checkpoints_by_message ON checkpoints (message);
	CREATE UNIQUE INDEX checkpoints_by_rewind ON checkpoints (rewind);

	ALTER TABLE workspaces ADD COLUMN gone INTEGER;

	ALTER TABLE messages ADD COLUMN dropped INTEGER;
	DROP INDEX messages_by_session;
	CREATE INDEX messages_by_session ON messages (session, dropped, id);
	DROP INDEX messages_summaries;
	CREATE INDEX messages_summaries ON messages (session, dropped, id, keeps) WHERE keeps IS NOT NULL;

	CREATE TABLE written (
		session TEXT NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
		path TEXT NOT NULL,
		digest TEXT NOT NULL,
		PRIMARY KEY (session, path, digest)
	) STRICT, WITHOUT ROWID;
	`},
	{Schema: `ALTER TABLE sessions ADD COLUMN role TEXT;`},
	{Schema: `ALTER TABLE prompts ADD COLUMN peer TEXT;`},
	{Schema: `
	ALTER TABLE sessions ADD COLUMN deleted INTEGER;
	DROP INDEX sessions_by_updated;
	CREATE INDEX sessions_by_updated ON sessions (updated, num) WHERE parent IS NULL AND deleted IS NULL;
	DROP INDEX sessions_by_workspace;
	CREATE INDEX sessions_by_workspace ON sessions (workspace, updated, num) WHERE parent IS NULL AND deleted IS NULL;
	CREATE INDEX sessions_by_deleted ON sessions (deleted, num DESC) WHERE deleted IS NOT NULL;
	`},
	{Schema: `
	CREATE TABLE allowances (
		num INTEGER PRIMARY KEY,
		id TEXT NOT NULL,
		workspace TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
		rule TEXT NOT NULL,
		folders TEXT NOT NULL,
		says TEXT NOT NULL
	) STRICT;
	CREATE UNIQUE INDEX allowances_by_id ON allowances (id);
	CREATE UNIQUE INDEX allowances_by_rule ON allowances (workspace, rule, folders);
	CREATE INDEX allowances_by_workspace ON allowances (workspace, num);
	`},
	{Schema: `UPDATE sessions SET session = json_set(session, '$.approvals', 'never') WHERE session ->> '$.approvals' = 'all';`},
	{Schema: `ALTER TABLE usage ADD COLUMN priced INTEGER NOT NULL DEFAULT 0;`},
	textsearch.Reindex(
		textsearch.Texts{Table: "session_titles", Columns: []string{"title"}},
		textsearch.Texts{Table: "memory_texts", Columns: []string{"title", "content"}},
	),
	{Schema: textsearch.KeepVocabulary("session_titles")},
	{Schema: `
	ALTER TABLE messages ADD COLUMN said TEXT;
	UPDATE messages SET said = (SELECT workspace FROM sessions WHERE id = messages.session AND parent IS NULL) WHERE kind = 'prompt';
	CREATE INDEX messages_said ON messages (said, id) WHERE said IS NOT NULL AND dropped IS NULL;
	CREATE INDEX messages_said_in ON messages (session, dropped, id, said) WHERE said IS NOT NULL;
	`},
	{Schema: `
	CREATE TABLE changes (
		message INTEGER NOT NULL,
		idx INTEGER NOT NULL,
		path TEXT NOT NULL,
		added INTEGER NOT NULL,
		removed INTEGER NOT NULL,
		PRIMARY KEY (message, idx, path),
		FOREIGN KEY (message, idx) REFERENCES parts (message, idx) ON DELETE CASCADE
	) STRICT, WITHOUT ROWID;
	INSERT INTO changes
		SELECT p.message, p.idx, p.part ->> '$.value.detail.path', coalesce(p.part ->> '$.value.detail.added', 0), coalesce(p.part ->> '$.value.detail.removed', 0)
		FROM messages m JOIN parts p ON p.message = m.id
		WHERE m.kind = 'results' AND p.part ->> '$.value.detail.path' <> '' AND coalesce(p.part ->> '$.value.detail.added', p.part ->> '$.value.detail.removed') IS NOT NULL;
	`},
	{Schema: `ALTER TABLE sessions ADD COLUMN off TEXT;`},
}
