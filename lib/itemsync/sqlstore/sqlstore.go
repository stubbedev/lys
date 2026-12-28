// Package sqlstore keeps the records of itemsync in a SQLite database
// that also holds what an application makes of its items: both change in
// one transaction.
package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/stubbedev/lys/lib/itemsync"
)

// Schema makes the tables, all of which begin with sync_. It is one step
// of the migrations of the database's owner.
const Schema = `CREATE TABLE sync_collections (
		id INTEGER PRIMARY KEY,
		name TEXT NOT NULL,
		token TEXT NOT NULL DEFAULT ''
	) STRICT;
	CREATE UNIQUE INDEX sync_collections_by_name ON sync_collections (name);

	CREATE TABLE sync_items (
		row INTEGER PRIMARY KEY,
		collection INTEGER NOT NULL REFERENCES sync_collections (id) ON DELETE CASCADE,
		id TEXT NOT NULL,
		name TEXT NOT NULL,
		ref TEXT,
		etag TEXT,
		type TEXT,
		data BLOB,
		CHECK ((ref IS NULL) = (etag IS NULL) AND (ref IS NULL) = (type IS NULL) AND (ref IS NULL) = (data IS NULL))
	) STRICT;
	CREATE UNIQUE INDEX sync_items_by_id ON sync_items (collection, id);
	CREATE UNIQUE INDEX sync_items_by_ref ON sync_items (collection, ref) WHERE ref IS NOT NULL;

	CREATE TABLE sync_edits (
		item INTEGER PRIMARY KEY REFERENCES sync_items (row) ON DELETE CASCADE,
		collection INTEGER NOT NULL REFERENCES sync_collections (id) ON DELETE CASCADE,
		due INTEGER NOT NULL,
		id TEXT NOT NULL,
		state INTEGER NOT NULL,
		attempts INTEGER NOT NULL CHECK (attempts >= 0),
		failure TEXT NOT NULL,
		type TEXT,
		data BLOB,
		sent INTEGER NOT NULL CHECK (sent IN (0, 1)),
		sent_type TEXT,
		sent_data BLOB,
		CHECK ((type IS NULL) = (data IS NULL) AND (sent_type IS NULL) = (sent_data IS NULL) AND (sent = 1 OR sent_data IS NULL))
	) STRICT;
	CREATE INDEX sync_edits_by_due ON sync_edits (collection, due, id);`

const (
	collectionAddSQL    = `INSERT INTO sync_collections (name) VALUES (?) ON CONFLICT (name) DO NOTHING`
	collectionByNameSQL = `SELECT id FROM sync_collections WHERE name = ?`
	collectionDropSQL   = `DELETE FROM sync_collections WHERE name = ?`

	tokenSQL    = `SELECT token FROM sync_collections WHERE id = ?`    //nolint:gosec // a sync token is no credential
	tokenSetSQL = `UPDATE sync_collections SET token = ? WHERE id = ?` //nolint:gosec // a sync token is no credential
	stampsSQL   = `SELECT ref, etag FROM sync_items WHERE collection = ? AND ref IS NOT NULL ORDER BY ref`

	recordColumns = `SELECT i.id, i.name, i.ref, i.etag, i.type, i.data,
		e.due, e.state, e.attempts, e.failure, e.type, e.data, e.sent, e.sent_type, e.sent_data`
	recordFrom = recordColumns + ` FROM sync_items i LEFT JOIN sync_edits e ON e.item = i.row`
	byRefSQL   = recordFrom + ` WHERE i.collection = ? AND i.ref IN (SELECT value FROM json_each(?))`
	byIDSQL    = recordFrom + ` WHERE i.collection = ? AND i.id IN (SELECT value FROM json_each(?))`
	editsSQL   = recordColumns + ` FROM sync_edits e JOIN sync_items i ON i.row = e.item WHERE e.collection = ? ORDER BY e.due, e.id`

	itemWriteSQL = `INSERT INTO sync_items (collection, id, name, ref, etag, type, data) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (collection, id) DO UPDATE SET name = excluded.name, ref = excluded.ref, etag = excluded.etag, type = excluded.type, data = excluded.data
		RETURNING row`
	editWriteSQL = `INSERT INTO sync_edits (item, collection, due, id, state, attempts, failure, type, data, sent, sent_type, sent_data)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (item) DO UPDATE SET due = excluded.due, state = excluded.state, attempts = excluded.attempts, failure = excluded.failure,
		type = excluded.type, data = excluded.data, sent = excluded.sent, sent_type = excluded.sent_type, sent_data = excluded.sent_data`
	editDropSQL  = `DELETE FROM sync_edits WHERE item = ?`
	itemsDropSQL = `DELETE FROM sync_items WHERE collection = ? AND id IN (SELECT value FROM json_each(?))`
)

// Index is what an application keeps of the items to read them by.
type Index interface {
	// Written is told of records in the transaction that writes them, and
	// Dropped of the items that one removes.
	Written(ctx context.Context, tx *sql.Tx, records []itemsync.Record) error
	Dropped(ctx context.Context, tx *sql.Tx, ids []itemsync.ID) error
}

// Store is an itemsync.Store in a database.
type Store struct {
	db         *sql.DB
	collection int64
	name       string
	index      Index
}

// Open is the store of the collection called name, which it adds when
// there is none. db has the Schema, enforces foreign keys, and allows one
// writer. For a change to survive a power cut as well as a crash it
// commits with synchronous=FULL.
func Open(ctx context.Context, db *sql.DB, name string, index Index) (*Store, error) {
	if _, err := db.ExecContext(ctx, collectionAddSQL, name); err != nil {
		return nil, fmt.Errorf("add the collection %q: %w", name, err)
	}
	s := &Store{db: db, name: name, index: index}
	if err := db.QueryRowContext(ctx, collectionByNameSQL, name).Scan(&s.collection); err != nil {
		return nil, fmt.Errorf("open the collection %q: %w", name, err)
	}
	return s, nil
}

// Forget removes the collection called name with its records from db. The
// owner of an Index clears that.
func Forget(ctx context.Context, db *sql.DB, name string) error {
	if _, err := db.ExecContext(ctx, collectionDropSQL, name); err != nil {
		return fmt.Errorf("forget the collection %q: %w", name, err)
	}
	return nil
}

// Update implements itemsync.Store.
func (s *Store) Update(ctx context.Context, do func(itemsync.Tx) error) error {
	inner, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("the collection %q: %w", s.name, err)
	}
	if err := do(&tx{Tx: inner, s: s}); err != nil {
		return errors.Join(err, inner.Rollback())
	}
	if err := inner.Commit(); err != nil {
		return fmt.Errorf("the collection %q: %w", s.name, err)
	}
	return nil
}

// tx implements itemsync.Tx.
type tx struct {
	*sql.Tx
	s *Store
}

// Token implements itemsync.Tx.
func (t *tx) Token(ctx context.Context) (itemsync.Token, error) {
	var token itemsync.Token
	if err := t.QueryRowContext(ctx, tokenSQL, t.s.collection).Scan(&token); err != nil {
		return "", fmt.Errorf("read the sync token of %q: %w", t.s.name, err)
	}
	return token, nil
}

// SetToken implements itemsync.Tx.
func (t *tx) SetToken(ctx context.Context, token itemsync.Token) error {
	if _, err := t.ExecContext(ctx, tokenSetSQL, token, t.s.collection); err != nil {
		return fmt.Errorf("write the sync token of %q: %w", t.s.name, err)
	}
	return nil
}

// Stamps implements itemsync.Tx.
func (t *tx) Stamps(ctx context.Context) (map[itemsync.Ref]itemsync.ETag, error) {
	out := map[itemsync.Ref]itemsync.ETag{}
	err := t.each(ctx, func(rows *sql.Rows) error {
		var ref itemsync.Ref
		var etag itemsync.ETag
		if err := rows.Scan(&ref, &etag); err != nil {
			return err
		}
		out[ref] = etag
		return nil
	}, stampsSQL, t.s.collection)
	if err != nil {
		return nil, fmt.Errorf("read the versions of %q: %w", t.s.name, err)
	}
	return out, nil
}

// each has scan read each row of query.
func (t *tx) each(ctx context.Context, scan func(*sql.Rows) error, query string, args ...any) error {
	rows, err := t.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// ByRef implements itemsync.Tx.
func (t *tx) ByRef(ctx context.Context, refs []itemsync.Ref) ([]itemsync.Record, error) {
	list, err := json.Marshal(refs)
	if err != nil {
		return nil, fmt.Errorf("read items of %q: %w", t.s.name, err)
	}
	return t.records(ctx, byRefSQL, t.s.collection, string(list))
}

// ByID implements itemsync.Tx.
func (t *tx) ByID(ctx context.Context, ids []itemsync.ID) ([]itemsync.Record, error) {
	list, err := json.Marshal(ids)
	if err != nil {
		return nil, fmt.Errorf("read items of %q: %w", t.s.name, err)
	}
	return t.records(ctx, byIDSQL, t.s.collection, string(list))
}

// Edits implements itemsync.Tx.
func (t *tx) Edits(ctx context.Context) ([]itemsync.Record, error) {
	return t.records(ctx, editsSQL, t.s.collection)
}

func (t *tx) records(ctx context.Context, query string, args ...any) ([]itemsync.Record, error) {
	var out []itemsync.Record
	err := t.each(ctx, func(rows *sql.Rows) error {
		r, err := scanRecord(rows)
		out = append(out, r)
		return err
	}, query, args...)
	if err != nil {
		return nil, fmt.Errorf("read items of %q: %w", t.s.name, err)
	}
	return out, nil
}

// content is the content two columns hold, nil when they are NULL.
type content struct{ mime, data sql.NullString }

func (c content) value() *itemsync.Content {
	if !c.data.Valid {
		return nil
	}
	return &itemsync.Content{Type: c.mime.String, Data: c.data.String}
}

// columns are the two columns that hold c. A blob that is empty is not
// NULL.
func columns(c *itemsync.Content) (mime, data any) {
	if c == nil {
		return nil, nil
	}
	return c.Type, append([]byte{}, c.Data...)
}

func scanRecord(rows *sql.Rows) (itemsync.Record, error) {
	var r itemsync.Record
	var ref, etag, failure sql.NullString
	var base, edited, sent content
	var due, state, attempts sql.NullInt64
	var wasSent sql.NullBool
	if err := rows.Scan(&r.ID, &r.Name, &ref, &etag, &base.mime, &base.data,
		&due, &state, &attempts, &failure, &edited.mime, &edited.data, &wasSent, &sent.mime, &sent.data); err != nil {
		return itemsync.Record{}, err
	}
	r.Ref = itemsync.Ref(ref.String)
	if held := base.value(); held != nil {
		r.Base = &itemsync.Revision{ETag: itemsync.ETag(etag.String), Content: *held}
	}
	if !due.Valid {
		return r, nil
	}
	states := [...]itemsync.State{itemsync.Queued, itemsync.Refused}
	if state.Int64 < 0 || int(state.Int64) >= len(states) {
		return itemsync.Record{}, fmt.Errorf("the change to %s is in the state %d, which there is none of", r.ID, state.Int64)
	}
	r.Edit = &itemsync.Edit{
		Content: edited.value(), State: states[state.Int64], Due: time.Unix(0, due.Int64).UTC(),
		Attempts: int(attempts.Int64), Failure: failure.String,
	}
	if wasSent.Bool {
		r.Edit.Sent = &itemsync.Sent{Content: sent.value()}
	}
	return r, nil
}

// Write implements itemsync.Tx.
func (t *tx) Write(ctx context.Context, records []itemsync.Record) error {
	if err := t.write(ctx, records); err != nil {
		return fmt.Errorf("write %d items of %q: %w", len(records), t.s.name, err)
	}
	return t.s.index.Written(ctx, t.Tx, records)
}

func (t *tx) write(ctx context.Context, records []itemsync.Record) error {
	item, err := t.PrepareContext(ctx, itemWriteSQL)
	if err != nil {
		return err
	}
	defer func() { _ = item.Close() }()
	edit, err := t.PrepareContext(ctx, editWriteSQL)
	if err != nil {
		return err
	}
	defer func() { _ = edit.Close() }()
	settled, err := t.PrepareContext(ctx, editDropSQL)
	if err != nil {
		return err
	}
	defer func() { _ = settled.Close() }()
	for _, r := range records {
		var ref, etag, mime, data any
		if r.Base != nil {
			ref, etag = r.Ref, r.Base.ETag
			mime, data = columns(&r.Base.Content)
		}
		var row int64
		if err := item.QueryRowContext(ctx, t.s.collection, r.ID, r.Name, ref, etag, mime, data).Scan(&row); err != nil {
			return err
		}
		if r.Edit == nil {
			if _, err := settled.ExecContext(ctx, row); err != nil {
				return err
			}
			continue
		}
		mime, data = columns(r.Edit.Content)
		var sentMime, sentData any
		if r.Edit.Sent != nil {
			sentMime, sentData = columns(r.Edit.Sent.Content)
		}
		if _, err := edit.ExecContext(ctx, row, t.s.collection, r.Edit.Due.UnixNano(), r.ID, int64(r.Edit.State), r.Edit.Attempts, r.Edit.Failure,
			mime, data, r.Edit.Sent != nil, sentMime, sentData); err != nil {
			return err
		}
	}
	return nil
}

// Drop implements itemsync.Tx.
func (t *tx) Drop(ctx context.Context, ids []itemsync.ID) error {
	list, err := json.Marshal(ids)
	if err != nil {
		return fmt.Errorf("remove items of %q: %w", t.s.name, err)
	}
	if _, err := t.ExecContext(ctx, itemsDropSQL, t.s.collection, string(list)); err != nil {
		return fmt.Errorf("remove %d items of %q: %w", len(ids), t.s.name, err)
	}
	return t.s.index.Dropped(ctx, t.Tx, ids)
}
