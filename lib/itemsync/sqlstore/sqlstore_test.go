package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/itemsynctest"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/urischeme"
)

// shown is an Index of what each item shows.
type shown struct{ fails error }

const shownSchema = `CREATE TABLE shown (id TEXT PRIMARY KEY, data BLOB) STRICT, WITHOUT ROWID`

func (s shown) Written(ctx context.Context, tx *sql.Tx, records []itemsync.Record) error {
	for _, r := range records {
		if c := r.Shown(); c != nil {
			if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO shown VALUES (?, ?)`, r.ID, []byte(c.Data)); err != nil {
				return err
			}
		} else if err := s.Dropped(ctx, tx, []itemsync.ID{r.ID}); err != nil {
			return err
		}
	}
	return s.fails
}

func (shown) Dropped(ctx context.Context, tx *sql.Tx, ids []itemsync.ID) error {
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `DELETE FROM shown WHERE id = ?`, id); err != nil {
			return err
		}
	}
	return nil
}

func database(t testing.TB) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", urischeme.AnyFile+filepath.Join(t.TempDir(), "sync.db")+"?_foreign_keys=1&_journal_mode=WAL&_synchronous=OFF&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, q := range []string{Schema, shownSchema} {
		if _, err := db.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func open(t testing.TB, db *sql.DB, name string, index Index) *Store {
	t.Helper()
	s, err := Open(t.Context(), db, name, index)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTheStoreConforms(t *testing.T) {
	db := database(t)
	other := open(t, db, "other", shown{})
	if err := other.Update(t.Context(), func(tx itemsync.Tx) error {
		return tx.Write(t.Context(), []itemsync.Record{{ID: "clean", Name: "n", Ref: "/r1", Base: &itemsync.Revision{ETag: "other"}}})
	}); err != nil {
		t.Fatal(err)
	}
	itemsynctest.ConformStore(t, func() itemsync.Store { return open(t, db, "work", shown{}) })
	if held, err := itemsynctest.Records(t.Context(), other); err != nil || held["clean"].Base.ETag != "other" {
		t.Fatalf("the other collection holds %+v, %v", held, err)
	}
	if err := Forget(t.Context(), db, "work"); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"sync_collections": 1, "sync_items": 1, "sync_edits": 0} {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil || n != want {
			t.Errorf("%s has %d rows once a collection is forgotten, %v; want %d", table, n, err, want)
		}
	}
}

func TestTheMemoryStoreConforms(t *testing.T) {
	s := itemsynctest.NewStore()
	itemsynctest.ConformStore(t, func() itemsync.Store { return s })
}

func TestAnIndexChangesWithTheItemsOrNotAtAll(t *testing.T) {
	db := database(t)
	c := itemsync.Content{Type: "t", Data: "x"}
	made := []itemsync.Record{{ID: "a", Name: "a", Edit: &itemsync.Edit{Content: &c}}}
	count := func() (n int) {
		t.Helper()
		if err := db.QueryRow(`SELECT (SELECT count(*) FROM shown) * 10 + (SELECT count(*) FROM sync_items)`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	broken := errors.New("broken")
	write := func(s *Store) error {
		return s.Update(t.Context(), func(tx itemsync.Tx) error { return tx.Write(t.Context(), made) })
	}
	if err := write(open(t, db, "work", shown{fails: broken})); !errors.Is(err, broken) || count() != 0 {
		t.Fatalf("an index that fails: %v, %d", err, count())
	}
	s := open(t, db, "work", shown{})
	if err := write(s); err != nil || count() != 11 {
		t.Fatalf("%v, %d", err, count())
	}
	if err := s.Update(t.Context(), func(tx itemsync.Tx) error { return tx.Drop(t.Context(), []itemsync.ID{"a"}) }); err != nil || count() != 0 {
		t.Fatalf("%v, %d", err, count())
	}
}

func TestNoOrderOfTwoChangesLosesOneInADatabase(t *testing.T) {
	if testbuild.Race {
		t.Skip("the orders share no memory between goroutines, and SQLite under the race detector takes minutes")
	}
	itemsynctest.OneOrderOfEach(t, func() itemsynctest.World {
		remote := itemsynctest.NewRemote(true)
		return itemsynctest.World{Store: open(t, database(t), "work", shown{}), Remote: remote, Server: remote}
	})
}

func plan(t *testing.T, db *sql.DB, query string, args ...any) string {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), `EXPLAIN QUERY PLAN `+query, args...)
	if err != nil {
		t.Fatalf("explain %s: %v", query, err)
	}
	defer func() { _ = rows.Close() }()
	var lines []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines, "\n")
}

func TestEveryQueryUsesItsIndex(t *testing.T) {
	db := database(t)
	s := open(t, db, "work", shown{})
	c := itemsync.Content{Type: "t", Data: "x"}
	var records []itemsync.Record
	for i := range 5000 {
		r := itemsync.Record{ID: itemsync.ID(strconv.Itoa(i)), Name: "n", Ref: itemsync.Ref("/" + strconv.Itoa(i)), Base: &itemsync.Revision{ETag: "1", Content: c}}
		if i%100 == 0 {
			r.Edit = &itemsync.Edit{Content: &c}
		}
		records = append(records, r)
	}
	if err := s.Update(t.Context(), func(tx itemsync.Tx) error { return tx.Write(t.Context(), records) }); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `ANALYZE`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		query string
		args  []any
		want  []string
	}{
		{collectionByNameSQL, []any{"work"}, []string{"sync_collections_by_name (name=?)"}},
		{collectionDropSQL, []any{"work"}, []string{"sync_collections_by_name (name=?)"}},
		{tokenSQL, []any{1}, []string{"INTEGER PRIMARY KEY (rowid=?)"}},
		{tokenSetSQL, []any{"t", 1}, []string{"INTEGER PRIMARY KEY (rowid=?)"}},
		{stampsSQL, []any{1}, []string{"sync_items_by_ref (collection=?"}},
		{byRefSQL, []any{1, `["/1"]`}, []string{"sync_items_by_ref (collection=? AND ref=?)", "SEARCH e USING INTEGER PRIMARY KEY"}},
		{byIDSQL, []any{1, `["1"]`}, []string{"sync_items_by_id (collection=? AND id=?)", "SEARCH e USING INTEGER PRIMARY KEY"}},
		{editsSQL, []any{1}, []string{"sync_edits_by_due (collection=?)", "SEARCH i USING INTEGER PRIMARY KEY"}},
		{editDropSQL, []any{1}, []string{"INTEGER PRIMARY KEY (rowid=?)"}},
		{itemsDropSQL, []any{1, `["1"]`}, []string{"sync_items_by_id (collection=? AND id=?)"}},
	} {
		got := plan(t, db, tc.query, tc.args...)
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s\nplan:\n%s\nwant %s", tc.query, got, want)
			}
		}
		for line := range strings.Lines(got) {
			if strings.Contains(line, "TEMP B-TREE") || strings.HasPrefix(line, "SCAN") && !strings.Contains(line, "json_each") {
				t.Errorf("%s\nplan:\n%s\nscans or sorts", tc.query, got)
			}
		}
	}
}
