package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/shell/internal/configdocs"
	"github.com/stubbedev/lys/shell/schema"
)

func TestThePagesAndTheSchemaAreWrittenAtTheModuleRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.org/m\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	below := filepath.Join(root, "shell", "schema")
	if err := os.MkdirAll(below, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := run(below); err != nil {
		t.Fatal(err)
	}
	for _, page := range []string{"index.md", "types.md", "bar.md", "modules/clock.md", "modules/custom.md"} {
		if _, err := os.Stat(filepath.Join(root, configdocs.Dir, page)); err != nil {
			t.Errorf("%s not written: %v", page, err)
		}
	}
	if written, err := os.ReadFile(filepath.Join(root, schema.File)); err != nil || string(written) != schema.JSON() {
		t.Errorf("the schema has %d bytes (%v), want the %d committed ones", len(written), err, len(schema.JSON()))
	}
}

func TestOutsideASourceTreeNothingIsWritten(t *testing.T) {
	dir := t.TempDir()
	if err := run(dir); err == nil {
		t.Error("want an error with no go.mod above the directory")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Errorf("%v left behind (%v)", entries, err)
	}
}
