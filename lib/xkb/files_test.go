package xkb

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

type mapFiles fstest.MapFS

func (m mapFiles) name(path string) string { return strings.TrimPrefix(path, "/") }

func (m mapFiles) Stat(path string) (fs.FileInfo, error) {
	return fs.Stat(fstest.MapFS(m), m.name(path))
}

func (m mapFiles) ReadDir(path string) ([]fs.DirEntry, error) {
	return fs.ReadDir(fstest.MapFS(m), m.name(path))
}

func (m mapFiles) ReadFile(path string) ([]byte, error) {
	return fs.ReadFile(fstest.MapFS(m), m.name(path))
}

func TestAContextReadsOnlyTheFilesItIsGiven(t *testing.T) {
	files := mapFiles{
		"xkb/keycodes/mine": {Data: []byte("xkb_keycodes \"mine\" { <A> = 38; };\n")},
		"compose/mine":      {Data: []byte("<a> <b> : \"x\"\n")},
	}
	c := NewContextFlags(func(string) string { return "" }, files, ContextNoDefaultIncludes)
	c.SetLogLevel(LogCritical)
	if !c.AppendIncludePath("/xkb") {
		t.Error("an include directory the files hold was refused")
	}
	if c.AppendIncludePath(t.TempDir()) {
		t.Error("an include directory only the system's filesystem holds was accepted")
	}
	table, err := c.NewComposeTableFromFile("/compose/mine", "C")
	if err != nil {
		t.Fatalf("a Compose file the files hold: %v", err)
	}
	n := 0
	for e := range table.Entries() {
		n++
		if e.UTF8 != "x" {
			t.Errorf("entry produces %q, want x", e.UTF8)
		}
	}
	if n != 1 {
		t.Errorf("%d Compose entries, want 1", n)
	}
	if _, err := c.NewComposeTableFromFile("/compose/missing", "C"); err == nil {
		t.Error("a Compose file the files do not hold was read")
	}
}
