package sqlitedb

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestRowsAreReadEachAndTogether(t *testing.T) {
	db := opened(t, Config{Path: filepath.Join(t.TempDir(), "a.db"), Migrations: pets()})
	names, err := List([]string{"b", `a"`})
	if err != nil {
		t.Fatal(err)
	}
	const query = `SELECT value FROM json_each(?) ORDER BY value`
	if got, err := All(t.Context(), db.Read, Column[string], query, names); err != nil || !slices.Equal(got, []string{`a"`, "b"}) {
		t.Errorf("%q, %v", got, err)
	}
	if _, err := All(t.Context(), db.Read, Column[int], query, names); err == nil {
		t.Error("a row of another kind was read")
	}
	if _, err := All(t.Context(), db.Read, Column[string], `SELECT nothing`); err == nil {
		t.Error("a query of nothing was read")
	}
}

func TestAMarkStays(t *testing.T) {
	m := Marks{opened(t, Config{Path: filepath.Join(t.TempDir(), "a.db"), Migrations: []Migration{{Schema: MarksSchema}}})}
	for range 2 {
		if err := m.Mark(t.Context(), "/work"); err != nil {
			t.Fatal(err)
		}
	}
	for what, want := range map[string]bool{"/work": true, "/home": false} {
		if got, err := m.Marked(t.Context(), what); err != nil || got != want {
			t.Errorf("%s: %v, %v, want %v", what, got, err, want)
		}
	}
}
