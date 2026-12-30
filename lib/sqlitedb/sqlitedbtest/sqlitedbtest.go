// Package sqlitedbtest reads the plans of queries, for the tests that hold
// each to its index, counts the pages one looks at, unpacks the databases that
// former versions wrote, and counts how often a schema was changed, for those
// that hold a migration to being run once.
package sqlitedbtest

import (
	"compress/gzip"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"modernc.org/sqlite"

	"github.com/stubbedev/lys/lib/sqlitedb"
)

// Plan is what SQLite says it does for query, a line for each step.
func Plan(t testing.TB, db *sql.DB, query string, args ...any) string {
	t.Helper()
	rows, err := db.Query(`EXPLAIN QUERY PLAN `+query, args...)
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

// Pages is how many pages of its database SQLite looks at for query, those it
// holds in memory too.
func Pages(t testing.TB, db *sql.DB, query string, args ...any) int {
	t.Helper()
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	looked := func() int {
		all := 0
		if err := conn.Raw(func(driver any) error {
			status, counts := driver.(sqlite.DBStatus)
			if !counts {
				return fmt.Errorf("the connection %T counts no pages", driver)
			}
			for _, op := range []sqlite.DBStatusOp{sqlite.DBStatusCacheHit, sqlite.DBStatusCacheMiss} {
				n, _, err := status.Status(op, false)
				if err != nil {
					return err
				}
				all += n
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		return all
	}
	before := looked()
	if err := sqlitedb.Each(t.Context(), conn, func(*sql.Rows) error { return nil }, query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return looked() - before
}

// Former is the path of a copy of the database that version wrote, which the
// test may change. It is kept as testdata/VERSION.db.gz.
func Former(t testing.TB, version string) string {
	t.Helper()
	packed, err := os.Open(filepath.Join("testdata", version+".db.gz")) //nolint:gosec // the test names its own testdata
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = packed.Close() }()
	r, err := gzip.NewReader(packed)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "former.db")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// SchemaChanges counts the changes there ever were to the schema of db.
func SchemaChanges(t testing.TB, db *sql.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`PRAGMA schema_version`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Before are the steps before the first whose schema has said in it.
func Before(t testing.TB, steps []sqlitedb.Migration, said string) []sqlitedb.Migration {
	t.Helper()
	at := slices.IndexFunc(steps, func(m sqlitedb.Migration) bool { return strings.Contains(m.Schema, said) })
	if at < 0 {
		t.Fatalf("no step says %q", said)
	}
	return steps[:at]
}
