package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/settingslocale"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestACurrentSchemaIsComparedWithoutRewriting(t *testing.T) {
	current := GenerateSchema(settingslocale.English)
	dir := t.TempDir()
	if err := EnsureSchemaCurrent(dir, current); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(SchemaPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	ensure := func() {
		if err := EnsureSchemaCurrent(dir, current); err != nil {
			t.Fatal(err)
		}
	}
	ensure()
	if testbuild.AllocBudgetsHold {
		allocated := testbuild.Allocated(ensure)
		if allocated.Mallocs > 16 || allocated.Bytes > 4<<10 {
			t.Errorf("checking a current schema allocated %d objects and %d bytes, want at most 16 and 4 KiB", allocated.Mallocs, allocated.Bytes)
		}
	}
	after, err := os.Stat(SchemaPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) {
		t.Error("a current schema.json was rewritten")
	}
}

func TestAStaleOrMissingSchemaIsWrittenOnce(t *testing.T) {
	current := GenerateSchema(settingslocale.English)
	for name, stale := range map[string]*string{
		"missing":                     nil,
		"a prefix of it":              new(current[:len(current)/2]),
		"it and more":                 new(current + " "),
		"another version":             new(`{"$id":"lys-shell-config-0.0.1"}`),
		"a half-written earlier file": new(`{"$id"`),
		"empty":                       new(""),
	} {
		dir := t.TempDir()
		path := SchemaPath(dir)
		if stale != nil {
			if err := os.WriteFile(path, []byte(*stale), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := EnsureSchemaCurrent(dir, current); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		written, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := EnsureSchemaCurrent(dir, current); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Clean(path))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != current {
			t.Errorf("%s: schema.json holds %d bytes, not the %d of the schema", name, len(got), len(current))
		}
		if again, err := os.Stat(path); err != nil || !os.SameFile(written, again) {
			t.Errorf("%s: the schema was written again on the second check (%v)", name, err)
		}
	}
}

func TestEnsureSchemaCurrentNamesTheFileItCannotWrite(t *testing.T) {
	dir := t.TempDir()
	blocked := filepath.Join(dir, "file")
	if err := os.WriteFile(blocked, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := EnsureSchemaCurrent(blocked, GenerateSchema(settingslocale.English)); err == nil {
		t.Fatal("a config dir that is a file gave no error")
	}
}
