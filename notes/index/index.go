// Package index is what the notes are listed and found by. It is read from
// their files and holds nothing that is not in them: one that is gone or
// broken is made again.
package index

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"time"

	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/textsearch"
	"github.com/stubbedev/lys/notes/digest"
	"github.com/stubbedev/lys/notes/notesapi"
)

func migrations() []sqlitedb.Migration {
	return []sqlitedb.Migration{{Schema: `
	CREATE TABLE notes (
		id INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		folder TEXT NOT NULL,
		stamp TEXT NOT NULL,
		modified INTEGER NOT NULL,
		title TEXT NOT NULL,
		excerpt TEXT NOT NULL,
		picture TEXT NOT NULL,
		pinned INTEGER NOT NULL CHECK (pinned IN (0, 1))
	) STRICT;
	CREATE UNIQUE INDEX notes_by_name ON notes (name);
	CREATE INDEX notes_by_time ON notes (modified, name);
	CREATE INDEX notes_by_folder ON notes (folder, modified, name);
	CREATE INDEX notes_pinned ON notes (modified, name) WHERE pinned = 1;

	CREATE TABLE tags (
		tag TEXT NOT NULL,
		modified INTEGER NOT NULL,
		name TEXT NOT NULL,
		note INTEGER NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
		PRIMARY KEY (tag, modified, name)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX tags_by_note ON tags (note, tag);

	CREATE TABLE folders (
		path TEXT PRIMARY KEY
	) STRICT, WITHOUT ROWID;

	CREATE VIRTUAL TABLE words USING fts5 (
		title, body,
		content = '', contentless_delete = 1,
		` + textsearch.Option + `
	);
	CREATE TRIGGER notes_words_delete AFTER DELETE ON notes
	BEGIN
		DELETE FROM words WHERE rowid = OLD.id;
	END;`}, {Schema: readAnew}, {Schema: `
	CREATE TABLE names (
		known TEXT NOT NULL,
		modified INTEGER NOT NULL,
		name TEXT NOT NULL,
		note INTEGER NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
		PRIMARY KEY (known, modified, name)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX names_by_note ON names (note, known);

	CREATE TABLE links (
		known TEXT NOT NULL,
		target TEXT NOT NULL,
		note INTEGER NOT NULL REFERENCES notes (id) ON DELETE CASCADE,
		PRIMARY KEY (known, target, note)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX links_by_note ON links (note);
	` + readAnew}, {Schema: `ALTER TABLE notes ADD COLUMN icon TEXT NOT NULL DEFAULT ''; ` + readAnew}, textsearch.Reindex(textsearch.Texts{Table: "words", Columns: []string{"title", "body"}}), {Schema: textsearch.KeepVocabulary("words")}}
}

// readAnew forgets the notes, for all of them to be read again: a digest says
// something else than it did.
const readAnew = `DELETE FROM notes`

// Index is the notes as they are listed and found.
type Index struct {
	db    *sqlitedb.DB
	words *textsearch.Vocabulary
}

func over(db *sqlitedb.DB) *Index {
	return &Index{db: db, words: textsearch.NewVocabulary(db.Read, "words")}
}

// Open opens the index at path. One that cannot be read is made anew, and
// empty.
func Open(ctx context.Context, path string) (*Index, error) {
	cfg := sqlitedb.Config{Path: path, Migrations: migrations()}
	db, err := sqlitedb.Open(ctx, cfg)
	if err != nil && ctx.Err() == nil {
		if removeErr := remove(path); removeErr != nil {
			return nil, fmt.Errorf("open the index of the notes: %w", errors.Join(err, removeErr))
		}
		db, err = sqlitedb.Open(ctx, cfg)
	}
	if err != nil {
		return nil, fmt.Errorf("open the index of the notes: %w", err)
	}
	return over(db), nil
}

// remove removes the database at path and what SQLite keeps beside it.
func remove(path string) error {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Close closes the index.
func (x *Index) Close() error {
	x.words.Close()
	return x.db.Close()
}

// Note is a note to index: its file's stamp and time, and what was read.
type Note struct {
	ID       notesapi.ID
	Stamp    string
	Modified time.Time
	digest.Digest
}

// leads are the links that are to notes.
func (n Note) leads() []notesapi.Link {
	var out []notesapi.Link
	for _, l := range n.Links {
		if to, ok := digest.Leads(l, n.ID); ok {
			out = append(out, to)
		}
	}
	return out
}

// Change is what is no longer as the index has it.
type Change struct {
	Put  []Note
	Gone []notesapi.ID
	// Folders are all the folders there are, nil for the ones there were.
	Folders []string
}

const (
	stampsSQL = `SELECT name, stamp FROM notes`

	dropSQL = `DELETE FROM notes WHERE name IN (SELECT value FROM json_each(?))`
	putSQL  = `INSERT INTO notes (name, folder, stamp, modified, title, excerpt, picture, pinned, icon) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`
	tagSQL  = `INSERT INTO tags (tag, modified, name, note) SELECT value, ?, ?, ? FROM json_each(?)`
	wordSQL = `INSERT INTO words (rowid, title, body) VALUES (?, ?, ?)`
	nameSQL = `INSERT INTO names (known, modified, name, note) SELECT value, ?, ?, ? FROM json_each(?)`
	linkSQL = `INSERT OR IGNORE INTO links (known, target, note) SELECT value ->> 'Name', value ->> 'ID', ? FROM json_each(?)`

	foldersDropSQL = `DELETE FROM folders`
	foldersAddSQL  = `INSERT INTO folders (path) SELECT value FROM json_each(?)`

	columns = ` n.name, n.title, n.excerpt, n.picture, n.pinned, n.icon, n.modified,
		(SELECT json_group_array(t.tag) FROM tags t WHERE t.note = n.id) `

	allSQL = `SELECT` + columns + `FROM notes n
		WHERE n.modified >= ?1 AND (n.modified, n.name) < (?2, ?3)
		ORDER BY n.modified DESC, n.name DESC LIMIT ?4`
	pinnedSQL = `SELECT` + columns + `FROM notes n
		WHERE n.pinned = 1 AND n.modified >= ?1 AND (n.modified, n.name) < (?2, ?3)
		ORDER BY n.modified DESC, n.name DESC LIMIT ?4`
	withinSQL = `SELECT` + columns + `FROM notes n
		WHERE n.folder = ?5 AND n.modified >= ?1 AND (n.modified, n.name) < (?2, ?3)
		ORDER BY n.modified DESC, n.name DESC LIMIT ?4`
	taggedSQL = `SELECT` + columns + `FROM tags g CROSS JOIN notes n ON n.id = g.note
		WHERE g.tag = ?5 AND g.modified >= ?1 AND (g.modified, g.name) < (?2, ?3)
		ORDER BY g.modified DESC, g.name DESC LIMIT ?4`

	// searchSQL ranks every note that fits, and holds and looks up only those
	// it shows: FTS5 would sort them all by its rank.
	searchSQL = `SELECT` + columns + `FROM (
			SELECT rowid AS note, bm25(words, 10.0, 1.0) AS score FROM words
			WHERE words MATCH ?1 ORDER BY score, rowid LIMIT ?2) f
		CROSS JOIN notes n ON n.id = f.note ORDER BY f.score, f.note`

	knownSQL = `SELECT` + columns + `FROM names g CROSS JOIN notes n ON n.id = g.note
		WHERE g.known = ?1 ORDER BY g.modified DESC, g.name DESC LIMIT ?2`
	// linksToSQL sorts what it finds, the notes that link to one.
	linksToSQL = `SELECT` + columns + `FROM notes n WHERE n.id IN (
			SELECT l.note FROM notes t CROSS JOIN names k ON k.note = t.id CROSS JOIN links l ON l.known = k.known
			WHERE t.name = ?1 AND l.note <> t.id
				AND (l.target = ?1 OR NOT EXISTS (SELECT 1 FROM notes o WHERE o.name = l.target)))
		ORDER BY n.modified DESC, n.name DESC LIMIT ?2`

	entrySQL = `SELECT` + columns + `FROM notes n WHERE n.name = ?`

	foldersSQL = `SELECT f.path, (SELECT COUNT(*) FROM notes n WHERE n.folder = f.path) FROM folders f ORDER BY f.path`
	tagsSQL    = `SELECT tag, COUNT(*) FROM tags GROUP BY tag ORDER BY tag`
)

func list[T any](values []T) (string, error) {
	out, err := json.Marshal(values)
	return string(out), err
}

// Stamps are the stamps of all notes, as their files had them.
func (x *Index) Stamps(ctx context.Context) (map[notesapi.ID]string, error) {
	out := map[notesapi.ID]string{}
	err := x.each(ctx, func(rows *sql.Rows) error {
		var id notesapi.ID
		var stamp string
		err := rows.Scan(&id, &stamp)
		out[id] = stamp
		return err
	}, stampsSQL)
	if err != nil {
		return nil, fmt.Errorf("read what notes are known: %w", err)
	}
	return out, nil
}

// Apply makes a change, all of it or nothing.
func (x *Index) Apply(ctx context.Context, c Change) error {
	return x.db.InTx(ctx, "index the notes", func(tx *sql.Tx) error {
		drop := make([]notesapi.ID, 0, len(c.Gone)+len(c.Put))
		drop = append(drop, c.Gone...)
		for _, n := range c.Put {
			drop = append(drop, n.ID)
		}
		names, err := list(drop)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, dropSQL, names); err != nil {
			return err
		}
		if err := put(ctx, tx, c.Put); err != nil {
			return err
		}
		if c.Folders == nil {
			return nil
		}
		folders, err := list(c.Folders)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, foldersDropSQL); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, foldersAddSQL, folders)
		return err
	})
}

func put(ctx context.Context, tx *sql.Tx, notes []Note) (err error) {
	if len(notes) == 0 {
		return nil
	}
	var prepared [5]*sql.Stmt
	for i, query := range [...]string{putSQL, tagSQL, wordSQL, nameSQL, linkSQL} {
		if prepared[i], err = tx.PrepareContext(ctx, query); err != nil {
			return err
		}
		defer func() { err = errors.Join(err, prepared[i].Close()) }()
	}
	addNote, addTags, addWords, addNames, addLinks := prepared[0], prepared[1], prepared[2], prepared[3], prepared[4]
	for _, n := range notes {
		modified := n.Modified.UnixNano()
		added, err := addNote.ExecContext(ctx, n.ID, n.ID.Folder(), n.Stamp, modified, n.Title, n.Excerpt, n.Picture, n.Pinned, n.Icon)
		if err != nil {
			return err
		}
		row, err := added.LastInsertId()
		if err != nil {
			return err
		}
		if len(n.Tags) > 0 {
			tags, err := list(n.Tags)
			if err != nil {
				return err
			}
			if _, err := addTags.ExecContext(ctx, modified, n.ID, row, tags); err != nil {
				return err
			}
		}
		if _, err := addWords.ExecContext(ctx, row, n.Title, n.Words); err != nil {
			return err
		}
		names, err := list(notesapi.Entry{ID: n.ID, Title: n.Title}.Names())
		if err != nil {
			return err
		}
		if _, err := addNames.ExecContext(ctx, modified, n.ID, row, names); err != nil {
			return err
		}
		if leads := n.leads(); len(leads) > 0 {
			links, err := list(leads)
			if err != nil {
				return err
			}
			if _, err := addLinks.ExecContext(ctx, row, links); err != nil {
				return err
			}
		}
	}
	return nil
}

func (x *Index) each(ctx context.Context, row func(*sql.Rows) error, query string, args ...any) error {
	rows, err := x.db.Read.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := row(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// entries are the notes a query finds, their Path left to who knows the
// folder.
func (x *Index) entries(ctx context.Context, what, query string, args ...any) ([]notesapi.Entry, error) {
	out := []notesapi.Entry{}
	err := x.each(ctx, func(rows *sql.Rows) error {
		var e notesapi.Entry
		var tags string
		if err := rows.Scan(&e.ID, &e.Title, &e.Excerpt, &e.Picture, &e.Pinned, &e.Icon, &e.Modified, &tags); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(tags), &e.Tags); err != nil {
			return err
		}
		slices.Sort(e.Tags)
		out = append(out, e)
		return nil
	}, query, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return out, nil
}

// views are the queries of the kinds of view.
var views = map[notesapi.Kind]struct {
	query string
	named bool
}{
	notesapi.All:    {query: allSQL},
	notesapi.Pinned: {query: pinnedSQL},
	notesapi.Within: {query: withinSQL, named: true},
	notesapi.Tagged: {query: taggedSQL, named: true},
}

// List is the notes of a view after a place in it, the last changed first.
func (x *Index) List(ctx context.Context, v notesapi.View, after notesapi.Place, limit int) ([]notesapi.Entry, error) {
	view, ok := views[v.Kind]
	if !ok {
		return nil, fmt.Errorf("list the notes: no view is called %q", v.Kind)
	}
	if after == (notesapi.Place{}) {
		after.Modified = 1<<63 - 1
	}
	args := []any{v.Since, after.Modified, after.ID, limit}
	if view.named {
		args = append(args, v.Name)
	}
	return x.entries(ctx, "list the notes", view.query, args...)
}

// Search is the notes that words, a textsearch.Query of beginnings, find, the
// ones that are more about them first.
func (x *Index) Search(ctx context.Context, words string, limit int) ([]notesapi.Entry, error) {
	return x.search(ctx, textsearch.Parse(words, textsearch.EachBegins), limit)
}

// Find is Search that goes on, as a textsearch.Search does, where that finds
// too little.
func (x *Index) Find(ctx context.Context, words string, limit int) (notesapi.Found, error) {
	s := x.words.Search(words, textsearch.EachBegins)
	entries, err := textsearch.All(ctx, s, limit, func(q textsearch.Query, limit int) ([]notesapi.Entry, error) { return x.search(ctx, q, limit) })
	if err != nil {
		return notesapi.Found{}, fmt.Errorf("find notes by %q: %w", words, err)
	}
	return notesapi.Found{Entries: entries, Instead: s.Reach().Instead}, nil
}

func (x *Index) search(ctx context.Context, q textsearch.Query, limit int) ([]notesapi.Entry, error) {
	return x.entries(ctx, "search the notes", searchSQL, q.Match(), limit)
}

// Linked are the notes a link may mean: the one that has its ID, or else all
// that are known by its name, the last changed first.
func (x *Index) Linked(ctx context.Context, to notesapi.Link, limit int) ([]notesapi.Entry, error) {
	const what = "find what a link leads to"
	if found, err := x.entries(ctx, what, entrySQL, to.ID); err != nil || len(found) > 0 {
		return found, err
	}
	return x.entries(ctx, what, knownSQL, to.Name, limit)
}

// LinksTo are the notes with a link that may mean the one at id, the last
// changed first.
func (x *Index) LinksTo(ctx context.Context, id notesapi.ID, limit int) ([]notesapi.Entry, error) {
	return x.entries(ctx, "find what links to a note", linksToSQL, id, limit)
}

// Entry is one note, or notesapi.ErrNoSuchNote.
func (x *Index) Entry(ctx context.Context, id notesapi.ID) (notesapi.Entry, error) {
	found, err := x.entries(ctx, "look a note up", entrySQL, id)
	if err != nil {
		return notesapi.Entry{}, err
	}
	if len(found) == 0 {
		return notesapi.Entry{}, fmt.Errorf("%s: %w", id, notesapi.ErrNoSuchNote)
	}
	return found[0], nil
}

// Folders are the folders and how many notes are right in each, by their
// paths.
func (x *Index) Folders(ctx context.Context) ([]notesapi.Folder, error) {
	out := []notesapi.Folder{}
	err := x.each(ctx, func(rows *sql.Rows) error {
		var f notesapi.Folder
		err := rows.Scan(&f.Path, &f.Notes)
		out = append(out, f)
		return err
	}, foldersSQL)
	if err != nil {
		return nil, fmt.Errorf("read the folders of the notes: %w", err)
	}
	return out, nil
}

// Tags are the tags and how many notes have each, by their names.
func (x *Index) Tags(ctx context.Context) ([]notesapi.Tag, error) {
	out := []notesapi.Tag{}
	err := x.each(ctx, func(rows *sql.Rows) error {
		var t notesapi.Tag
		err := rows.Scan(&t.Name, &t.Notes)
		out = append(out, t)
		return err
	}, tagsSQL)
	if err != nil {
		return nil, fmt.Errorf("read the tags of the notes: %w", err)
	}
	return out, nil
}
