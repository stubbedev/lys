package sqlitedb

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/livedb"
)

func pets(more ...Migration) []Migration {
	return append([]Migration{{Schema: `CREATE TABLE pets (id INTEGER PRIMARY KEY, name TEXT NOT NULL, owner INTEGER REFERENCES pets (id)) STRICT;`}}, more...)
}

func opened(t *testing.T, cfg Config) *DB {
	t.Helper()
	db, err := Open(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func number(t *testing.T, db *sql.DB, query string) (n int) {
	t.Helper()
	if err := db.QueryRowContext(t.Context(), query).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

func TestADatabaseIsOpenedAsItIsPromised(t *testing.T) {
	for _, tc := range []struct {
		survives    Durability
		synchronous int
	}{{Crash, 1}, {PowerCut, 2}} {
		path := filepath.Join(t.TempDir(), "a dir", "50% of ?x=1#é.db")
		db := opened(t, Config{Path: path, Migrations: pets(), Survives: tc.survives})
		if _, err := livedb.Open(path); !errors.Is(err, livedb.ErrLive) {
			t.Errorf("another reader may open the file: %v", err)
		}
		if got := number(t, db.Write, `PRAGMA synchronous`); got != tc.synchronous {
			t.Errorf("synchronous is %d, want %d", got, tc.synchronous)
		}
		if _, err := db.Write.ExecContext(t.Context(), `INSERT INTO pets (name, owner) VALUES ('a', 7)`); err == nil {
			t.Error("a foreign key that leads nowhere was stored")
		}
		if _, err := db.Read.ExecContext(t.Context(), `INSERT INTO pets (name) VALUES ('a')`); err == nil {
			t.Error("a reader wrote")
		}
		if err := db.InTx(t.Context(), "add a pet", func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(t.Context(), `INSERT INTO pets (name) VALUES ('a')`); err != nil {
				return err
			}
			if n := number(t, db.Read, `SELECT count(*) FROM pets`); n != 0 {
				t.Errorf("a reader sees %d pets before they are committed", n)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if n := number(t, db.Read, `SELECT count(*) FROM pets`); n != 1 {
			t.Errorf("%d pets", n)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		f, err := livedb.Open(path)
		if err != nil {
			t.Fatalf("the file is held once the database is closed: %v", err)
		}
		_ = f.Close()
	}
}

func TestATransactionThatFailsLeavesNothing(t *testing.T) {
	db := opened(t, Config{Path: filepath.Join(t.TempDir(), "x.db"), Migrations: pets()})
	broken := errors.New("broken")
	err := db.InTx(t.Context(), "add a pet", func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), `INSERT INTO pets (name) VALUES ('a')`)
		return errors.Join(err, broken)
	})
	if !errors.Is(err, broken) || !strings.HasPrefix(err.Error(), "add a pet: ") || number(t, db.Read, `SELECT count(*) FROM pets`) != 0 {
		t.Fatal(err)
	}
}

func TestASchemaIsBroughtUpToDateStepByStep(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.db")
	open := func(steps []Migration) error {
		db, err := Open(t.Context(), Config{Path: path, Migrations: steps})
		if err != nil {
			return err
		}
		return db.Close()
	}
	if err := open(pets()); err != nil {
		t.Fatal(err)
	}
	broken := errors.New("broken")
	add := Migration{Schema: `ALTER TABLE pets ADD COLUMN age INTEGER NOT NULL DEFAULT 0;`}
	fill := func(err error) Migration {
		return Migration{Schema: `INSERT INTO pets (name) VALUES ('schema');`, Fill: func(ctx context.Context, tx *sql.Tx) error {
			_, failed := tx.ExecContext(ctx, `INSERT INTO pets (name, age) VALUES ('fill', 3)`)
			return errors.Join(failed, err)
		}}
	}
	if err := open(pets(add, fill(broken))); !errors.Is(err, broken) || !strings.Contains(err.Error(), "schema version 3") {
		t.Fatalf("a step that fails: %v", err)
	}
	for range 2 {
		if err := open(pets(add, fill(nil))); err != nil {
			t.Fatal(err)
		}
	}
	db := opened(t, Config{Path: path, Migrations: pets(add, fill(nil))})
	if n := number(t, db.Read, `SELECT count(*) * 10 + sum(age) FROM pets`); n != 23 {
		t.Errorf("the steps ran otherwise than once each: %d", n)
	}
	if err := open(pets()); err == nil {
		t.Error("a database of a later version was opened")
	}
	if n := number(t, db.Read, `PRAGMA user_version`); n != 3 {
		t.Errorf("the version is %d", n)
	}
}
