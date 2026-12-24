package main

import (
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/ops"
	"github.com/stubbedev/lys/mcp"
	"github.com/stubbedev/lys/mcp/toollist"
)

func TestCommittedFilesAreCurrent(t *testing.T) {
	if err := run([]string{"-check"}); err != nil {
		t.Error(err)
	}
}

func TestTheListOfToolsReadsBackAsTheGroupsServed(t *testing.T) {
	want := toolNames(mcp.NounGroups(ops.Nouns(dial.New()), os.Getenv))
	if got := toollist.Groups(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestStaleFilesAreFoundAndWritten(t *testing.T) {
	root := t.TempDir()
	page := func(name string) string { return path.Join(referenceDir, name) }
	want := map[string][]byte{page("a.md"): []byte("a"), page("b.md"): []byte("b"), page("empty.md"): {}, tools: []byte("tools")}
	stale := func(names ...string) {
		t.Helper()
		got, err := staleFiles(root, want)
		if err != nil || !slices.Equal(got, names) {
			t.Fatalf("got %q, %v; want %q", got, err, names)
		}
	}
	update := func() {
		t.Helper()
		found, err := staleFiles(root, want)
		if err != nil {
			t.Fatal(err)
		}
		if err := write(root, want, found); err != nil {
			t.Fatal(err)
		}
		stale()
	}
	stale(slices.Sorted(maps.Keys(want))...)
	update()
	beside := filepath.Join(root, path.Dir(tools), "index.md")
	if err := os.WriteFile(beside, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	stale()
	want[page("a.md")] = []byte("changed")
	delete(want, page("b.md"))
	want[page("c.md")] = []byte("new")
	want[tools] = []byte("more tools")
	stale(page("a.md"), page("b.md"), page("c.md"), tools)
	update()
	if _, err := os.Stat(filepath.Join(root, page("b.md"))); !os.IsNotExist(err) {
		t.Errorf("the page of a noun that is gone: %v", err)
	}
	if _, err := os.Stat(beside); err != nil {
		t.Errorf("a page written by hand: %v", err)
	}
}

func TestRefusesOtherArguments(t *testing.T) {
	for _, args := range [][]string{{"-chekc"}, {"docs"}} {
		if run(args) == nil {
			t.Errorf("%q is taken", args)
		}
	}
}
