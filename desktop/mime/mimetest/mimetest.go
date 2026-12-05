// Package mimetest holds a shared-mime-info data directory for tests,
// with the real glob table of shared-mime-info 2.5.1.
package mimetest

import (
	_ "embed"
	"os"
	"path/filepath"
	"testing"
)

//go:embed globs2
var globs2 string

// Dir is a data directory holding mime/globs2, shared-mime-info's, and
// each of files under mime/ by its relative path.
func Dir(t testing.TB, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	write := func(rel, body string) {
		path := filepath.Join(dir, "mime", rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("globs2", globs2)
	for rel, body := range files {
		write(rel, body)
	}
	return dir
}
