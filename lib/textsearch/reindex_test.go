package textsearch

import (
	"database/sql"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/sqlitedb"
	"github.com/stubbedev/lys/lib/sqlitedb/sqlitedbtest"
)

func ask(t *testing.T, db *sql.DB, query string, args ...any) []string {
	t.Helper()
	out, err := sqlitedb.All(t.Context(), db, sqlitedb.Column[string], query, args...)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return out
}

func TestAnIndexMadeAnewFindsWhatItFound(t *testing.T) {
	path := filepath.Join(t.TempDir(), "texts.db")
	steps := []sqlitedb.Migration{{Schema: `CREATE VIRTUAL TABLE bare USING fts5 (title, body, content = '', contentless_delete = 1, ` + Option + `);
		CREATE TABLE kept (id INTEGER PRIMARY KEY);
		CREATE TRIGGER kept_gone AFTER DELETE ON kept BEGIN DELETE FROM bare WHERE rowid = OLD.id; END;`}, Reindex(Texts{Table: "bare", Columns: []string{"title", "body"}})}
	open := func(steps []sqlitedb.Migration) *sqlitedb.DB {
		t.Helper()
		db, err := sqlitedb.Open(t.Context(), sqlitedb.Config{Path: path, Migrations: steps})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	run := func(db *sqlitedb.DB, query string, args ...any) {
		t.Helper()
		if _, err := db.Write.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	db := open(steps[:1])
	for id, text := range map[int][2]string{
		1: {"Čaj & Ærø's café", "tea, tea and\n\nmore TEA — 東京 naïve"}, 2: {"", "only a body of tea"}, 4: {"Only a title", ""},
		7: {"—", "…"}, 9: {"gone", "tea gone"}, 1 << 40: {strings.Repeat("far ", 3000), "ends far"},
	} {
		run(db, `INSERT INTO kept VALUES (?)`, id)
		run(db, `INSERT INTO bare (rowid, title, body) VALUES (?, ?, ?)`, id, text[0], text[1])
	}
	run(db, `DELETE FROM kept WHERE id = 9`)
	found := func(db *sqlitedb.DB) (out []string) {
		t.Helper()
		for _, query := range []string{
			`tea`, `t*`, `"more tea"`, `"tea more"`, `"tea tea and more tea 東京 naive"`, `"caj ærø s cafe"`, `title : tea`, `body : t*`, `f*`, `"far far far"`, `^only`, `gone`, `(o*) NOT (tea)`, `東*`,
		} {
			out = append(out, query+": "+strings.Join(ask(t, db.Read, `SELECT rowid FROM bare WHERE bare MATCH ? ORDER BY rank, rowid`, query), " "))
		}
		return out
	}
	before, changes := found(db), 0
	for range 2 {
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		db = open(steps)
		if after := found(db); !slices.Equal(after, before) {
			t.Errorf("made anew it finds\n%s\nand found\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
		}
		was := changes
		if changes = sqlitedbtest.SchemaChanges(t, db.Read); was != 0 && was != changes {
			t.Error("a second start makes the index again")
		}
	}
	if left := ask(t, db.Read, `SELECT name FROM sqlite_schema WHERE name LIKE '%instances'`); len(left) > 0 {
		t.Errorf("it leaves %q", left)
	}
	if made := ask(t, db.Read, `SELECT sql FROM sqlite_schema WHERE name = 'bare'`); len(made) != 1 || !strings.Contains(made[0], `prefix = '1 2'`) {
		t.Errorf("it is made with %q", made)
	}
	run(db, `DELETE FROM kept WHERE id = 1`)
	if left := ask(t, db.Read, `SELECT rowid FROM bare WHERE bare MATCH 'tea'`); !slices.Equal(left, []string{"2"}) {
		t.Errorf("after a deletion it finds %q", left)
	}
}

// Sorting the words of an index costs far more than reading them, and merging
// the pieces it is written in more than writing them.
func TestAnIndexIsMadeAnewWithoutSortingOrMerging(t *testing.T) {
	old := Texts{Table: "bare", Columns: []string{"title", "body"}}
	anew := Reindex(old)
	db, err := sqlitedb.Open(t.Context(), sqlitedb.Config{Path: filepath.Join(t.TempDir(), "texts.db"), Migrations: []sqlitedb.Migration{{Schema: `
		CREATE VIRTUAL TABLE bare USING fts5 (title, body, content = '', contentless_delete = 1, ` + Option + `);
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 60000)
		INSERT INTO bare (title, body) SELECT i || 'a', i || 'b ' || i || 'c ' || i || 'd' FROM n;`}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.InTx(t.Context(), "make it anew", func(tx *sql.Tx) error {
		if _, err := tx.Exec(anew.Schema); err != nil {
			return err
		}
		plan, err := sqlitedb.All(t.Context(), tx, func(rows *sql.Rows, step *string) error {
			var id, parent, unused int
			return rows.Scan(&id, &parent, &unused, step)
		}, `EXPLAIN QUERY PLAN `+old.wordsSQL())
		if err != nil {
			return err
		}
		if all := strings.Join(plan, "\n"); strings.Contains(all, "TEMP B-TREE") {
			t.Errorf("it sorts:\n%s", all)
		}
		return anew.Fill(t.Context(), tx)
	}); err != nil {
		t.Fatal(err)
	}
	if pieces := ask(t, db.Read, `SELECT count(DISTINCT segid) FROM bare_idx`); pieces[0] != "1" {
		t.Errorf("it is written in %s pieces, want 1", pieces[0])
	}
	if got := ask(t, db.Read, `SELECT rowid FROM bare WHERE bare MATCH '59999*' ORDER BY rowid`); !slices.Equal(got, []string{"59999"}) {
		t.Errorf("it finds %q", got)
	}
	for _, beginning := range []string{`"1"*`, `"12"*`} {
		if n := sqlitedbtest.Pages(t, db.Read, `SELECT rowid FROM bare WHERE bare MATCH ? ORDER BY rowid DESC LIMIT 10`, beginning); n > 12 {
			t.Errorf("the last ten with %s take %d pages, want 12 at most", beginning, n)
		}
	}
}
