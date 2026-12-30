package contentindex

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/textsearch"
)

// The store's batches: the most rows one DELETE removes, so a large
// sweep never holds the write lock for long, and the most a page of a
// sweep reads.
const (
	dropBatch = 500
	pageRows  = 500
)

// migrations are the steps of the schema.
var migrations = []sqlitedb.Migration{
	{Schema: `CREATE TABLE documents (
		id INTEGER PRIMARY KEY,
		kind INTEGER NOT NULL CHECK (kind IN (` + Files.literal() + `, ` + Shots.literal() + `)),
		folder TEXT NOT NULL,
		name TEXT NOT NULL,
		mtime INTEGER NOT NULL,
		size INTEGER NOT NULL,
		bytes INTEGER NOT NULL CHECK (bytes >= 0)
	) STRICT;
	CREATE UNIQUE INDEX documents_by_path ON documents (kind, folder, name);

	CREATE VIRTUAL TABLE document_text USING fts5 (
		body,
		prefix = '2 3',
		` + textsearch.Option + `
	);

	CREATE TABLE totals (
		id INTEGER PRIMARY KEY CHECK (id = 1),
		bytes INTEGER NOT NULL CHECK (bytes >= 0)
	) STRICT;
	INSERT INTO totals (id, bytes) VALUES (1, 0);

	CREATE TRIGGER documents_insert AFTER INSERT ON documents
	BEGIN
		UPDATE totals SET bytes = bytes + NEW.bytes WHERE id = 1;
	END;
	CREATE TRIGGER documents_update AFTER UPDATE OF bytes ON documents
	BEGIN
		UPDATE totals SET bytes = bytes - OLD.bytes + NEW.bytes WHERE id = 1;
	END;
	CREATE TRIGGER documents_delete AFTER DELETE ON documents
	BEGIN
		UPDATE totals SET bytes = bytes - OLD.bytes WHERE id = 1;
		DELETE FROM document_text WHERE rowid = OLD.id;
	END;`},
	{Schema: textsearch.KeepVocabulary("document_text")},
}

const (
	docColumns = `id, folder, name, mtime, size`

	putSQL = `INSERT INTO documents (kind, folder, name, mtime, size, bytes) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (kind, folder, name) DO UPDATE SET mtime = excluded.mtime, size = excluded.size, bytes = excluded.bytes RETURNING id`
	textDropSQL = `DELETE FROM document_text WHERE rowid = ?`
	textPutSQL  = `INSERT INTO document_text (rowid, body) VALUES (?, ?)`
	textSQL     = `SELECT body FROM document_text WHERE rowid = ?`
	totalSQL    = `SELECT bytes FROM totals WHERE id = 1`

	docSQL      = `SELECT ` + docColumns + ` FROM documents WHERE kind = ? AND folder = ? AND name = ?`
	folderSQL   = `SELECT ` + docColumns + ` FROM documents WHERE kind = ? AND folder = ? ORDER BY name LIMIT ?`
	inFolderSQL = `SELECT 1 FROM documents WHERE kind = ? AND folder = ? LIMIT 1`
	underSQL    = `SELECT 1 FROM documents WHERE kind = ? AND folder >= ? AND folder < ? LIMIT 1`
	pageSQL     = `SELECT ` + docColumns + ` FROM documents WHERE kind = ? AND (folder, name) > (?, ?)
		ORDER BY folder, name LIMIT ?`

	dropSQL       = `DELETE FROM documents WHERE id IN (SELECT value FROM json_each(?))`
	dropFolderSQL = `DELETE FROM documents WHERE id IN (SELECT id FROM documents WHERE kind = ? AND folder = ? LIMIT ?)`
	dropUnderSQL  = `DELETE FROM documents WHERE id IN (SELECT id FROM documents WHERE kind = ? AND folder >= ? AND folder < ? LIMIT ?)`

	searchSQL = `SELECT d.id, d.folder, d.name FROM document_text JOIN documents d ON d.id = document_text.rowid
		WHERE document_text MATCH ? AND d.kind = ? ORDER BY document_text.rank LIMIT ?`
)

// Store is the content index on disk: each document's place, the stamp
// its text was read at and how many bytes of text it holds, and that
// text in an FTS5 table. It writes through one connection and reads
// through a few.
type Store struct {
	db    *sqlitedb.DB
	words *textsearch.Vocabulary
}

// OpenStore opens the index at path, creating it or bringing its schema
// up to date.
func OpenStore(path string) (*Store, error) {
	db, err := sqlitedb.Open(context.Background(), sqlitedb.Config{Path: path, Migrations: migrations})
	if err != nil {
		return nil, fmt.Errorf("content index: %w", err)
	}
	return &Store{db: db, words: textsearch.NewVocabulary(db.Read, "document_text")}, nil
}

// Close closes the index.
func (s *Store) Close() error {
	s.words.Close()
	return s.db.Close()
}

// Doc is a document the index holds: where it is, and the
// modification time and size its text was read at.
type Doc struct {
	ID     int64
	Folder string
	Name   string
	Stamp  Stamp
}

// Path is the document's full path.
func (d Doc) Path() string { return filepath.Join(d.Folder, d.Name) }

// Stamp is what tells a file's text may have changed: its modification
// time in nanoseconds and its size.
type Stamp struct {
	Mtime int64
	Size  int64
}

// Put keeps the document of kind at folder/name read at stamp, holding
// text: what it held before is replaced. Empty text keeps it as read,
// so it is not read again until it changes.
func (s *Store) Put(ctx context.Context, kind Kind, folder, name string, stamp Stamp, text string) error {
	return s.db.InTx(ctx, "keep "+filepath.Join(folder, name), func(tx *sql.Tx) error {
		var id int64
		if err := tx.QueryRowContext(ctx, putSQL, kind, folder, name, stamp.Mtime, stamp.Size, len(text)).Scan(&id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, textDropSQL, id); err != nil {
			return err
		}
		if text == "" {
			return nil
		}
		_, err := tx.ExecContext(ctx, textPutSQL, id, text)
		return err
	})
}

// Total is how many bytes of text the index holds.
func (s *Store) Total(ctx context.Context) (int64, error) {
	var total int64
	if err := s.db.Read.QueryRowContext(ctx, totalSQL).Scan(&total); err != nil {
		return 0, fmt.Errorf("the content index's size: %w", err)
	}
	return total, nil
}

// Doc is the document of kind at folder/name, if the index holds it.
func (s *Store) Doc(ctx context.Context, kind Kind, folder, name string) (Doc, bool, error) {
	docs, err := s.docs(ctx, docSQL, kind, folder, name)
	if err != nil {
		return Doc{}, false, fmt.Errorf("the indexed document %s: %w", filepath.Join(folder, name), err)
	}
	if len(docs) == 0 {
		return Doc{}, false, nil
	}
	return docs[0], true, nil
}

// Folder is the documents of kind in folder itself, at most limit.
func (s *Store) Folder(ctx context.Context, kind Kind, folder string, limit int) ([]Doc, error) {
	docs, err := s.docs(ctx, folderSQL, kind, folder, limit)
	if err != nil {
		return nil, fmt.Errorf("the indexed documents in %s: %w", folder, err)
	}
	return docs, nil
}

// HasTree reports whether the index holds a document of kind in dir or
// anywhere below it.
func (s *Store) HasTree(ctx context.Context, kind Kind, dir string) (bool, error) {
	lo, hi := below(dir)
	for _, q := range []struct {
		sql  string
		args []any
	}{{inFolderSQL, []any{kind, filepath.Clean(dir)}}, {underSQL, []any{kind, lo, hi}}} {
		var one int
		switch err := s.db.Read.QueryRowContext(ctx, q.sql, q.args...).Scan(&one); {
		case err == nil:
			return true, nil
		case !errors.Is(err, sql.ErrNoRows):
			return false, fmt.Errorf("the indexed documents in %s: %w", dir, err)
		}
	}
	return false, nil
}

// below is the range of folders strictly below dir: those starting
// with dir and a slash.
func below(dir string) (lo, hi string) {
	base := filepath.Clean(dir)
	if base == "/" {
		base = ""
	}
	return base + "/", base + "0"
}

// Page is up to pageRows documents of kind after folder/name, in their
// path's order: a sweep over every document, a page at a time.
func (s *Store) Page(ctx context.Context, kind Kind, folder, name string) ([]Doc, error) {
	docs, err := s.docs(ctx, pageSQL, kind, folder, name, pageRows)
	if err != nil {
		return nil, fmt.Errorf("the indexed documents after %s: %w", filepath.Join(folder, name), err)
	}
	return docs, nil
}

func (s *Store) docs(ctx context.Context, query string, args ...any) ([]Doc, error) {
	rows, err := s.db.Read.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Doc
	for rows.Next() {
		var d Doc
		if err := rows.Scan(&d.ID, &d.Folder, &d.Name, &d.Stamp.Mtime, &d.Stamp.Size); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Drop forgets the documents ids names.
func (s *Store) Drop(ctx context.Context, ids []int64) error {
	for len(ids) > 0 {
		batch := ids[:min(len(ids), dropBatch)]
		ids = ids[len(batch):]
		list, err := json.Marshal(batch)
		if err != nil {
			return fmt.Errorf("forget %d documents: %w", len(batch), err)
		}
		if _, err := s.db.Write.ExecContext(ctx, dropSQL, string(list)); err != nil {
			return fmt.Errorf("forget %d documents: %w", len(batch), err)
		}
	}
	return nil
}

// DropTree forgets the documents of kind in dir and below it.
func (s *Store) DropTree(ctx context.Context, kind Kind, dir string) error {
	lo, hi := below(dir)
	if err := s.dropAll(ctx, dropFolderSQL, kind, filepath.Clean(dir)); err != nil {
		return fmt.Errorf("forget the documents in %s: %w", dir, err)
	}
	if err := s.dropAll(ctx, dropUnderSQL, kind, lo, hi); err != nil {
		return fmt.Errorf("forget the documents below %s: %w", dir, err)
	}
	return nil
}

// dropAll runs a batched DELETE until it removes nothing.
func (s *Store) dropAll(ctx context.Context, query string, args ...any) error {
	for {
		res, err := s.db.Write.ExecContext(ctx, query, append(args, dropBatch)...)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n < dropBatch {
			return err
		}
	}
}

// Hit is a document whose text matched.
type Hit struct {
	ID   int64
	Path string
	// By is what its text matched.
	By textsearch.Query
}

// Found is what a search found.
type Found struct {
	Hits []Hit
	// Instead is what was searched for instead of what was typed, "" for
	// nothing else.
	Instead string
}

// Search is up to limit documents of kind that typed finds, best first, going
// on as a textsearch.Search does where that is too little.
func (s *Store) Search(ctx context.Context, kind Kind, typed string, limit int) (Found, error) {
	look := s.words.Search(typed, textsearch.EachBegins)
	hits, err := textsearch.All(ctx, look, limit, func(q textsearch.Query, limit int) ([]Hit, error) { return s.matching(ctx, kind, q, limit) })
	if err != nil {
		return Found{}, fmt.Errorf("search the content index for %q: %w", typed, err)
	}
	return Found{Hits: hits, Instead: look.Reach().Instead}, nil
}

// matching is up to limit documents of kind whose text matches q, best first.
func (s *Store) matching(ctx context.Context, kind Kind, q textsearch.Query, limit int) ([]Hit, error) {
	if q.Empty() {
		return nil, nil
	}
	rows, err := s.db.Read.QueryContext(ctx, searchSQL, q.Match(), kind, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Hit
	for rows.Next() {
		var id int64
		var folder, name string
		if err := rows.Scan(&id, &folder, &name); err != nil {
			return nil, err
		}
		out = append(out, Hit{ID: id, Path: filepath.Join(folder, name), By: q})
	}
	return out, rows.Err()
}

// Text is the text the index holds of the document id, "" for none.
func (s *Store) Text(ctx context.Context, id int64) (string, error) {
	var text string
	switch err := s.db.Read.QueryRowContext(ctx, textSQL, id).Scan(&text); {
	case errors.Is(err, sql.ErrNoRows):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("the text of indexed document %d: %w", id, err)
	}
	return text, nil
}
