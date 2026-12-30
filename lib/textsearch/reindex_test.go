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
		CREATE TRIGGER kept_gone AFTER DELETE ON kept BEGIN DELETE FROM bare WHERE rowid = OLD.id; END;`}, {Schema: Reindex("bare", "title", "body")}}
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
	if left := ask(t, db.Read, `SELECT name FROM sqlite_schema WHERE name LIKE 'indexed%'`); len(left) > 0 {
		t.Errorf("it leaves %q", left)
	}
	if made := ask(t, db.Read, `SELECT sql FROM sqlite_schema WHERE name = 'bare'`); len(made) != 1 || !strings.Contains(made[0], `prefix = '1'`) {
		t.Errorf("it is made with %q", made)
	}
	run(db, `DELETE FROM kept WHERE id = 1`)
	if left := ask(t, db.Read, `SELECT rowid FROM bare WHERE bare MATCH 'tea'`); !slices.Equal(left, []string{"2"}) {
		t.Errorf("after a deletion it finds %q", left)
	}
}
