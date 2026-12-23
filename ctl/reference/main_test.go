package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCommittedPagesAreCurrent(t *testing.T) {
	if err := run([]string{"-check"}); err != nil {
		t.Error(err)
	}
}

func TestStalePagesAreFoundAndWritten(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "reference")
	want := map[string][]byte{"a.md": []byte("a"), "b.md": []byte("b"), "empty.md": {}}
	stale := func(names ...string) {
		t.Helper()
		got, err := stalePages(dir, want)
		if err != nil || !slices.Equal(got, names) {
			t.Fatalf("got %q, %v; want %q", got, err, names)
		}
	}
	update := func() {
		t.Helper()
		found, err := stalePages(dir, want)
		if err != nil {
			t.Fatal(err)
		}
		if err := write(dir, want, found); err != nil {
			t.Fatal(err)
		}
		stale()
	}
	stale(slices.Sorted(maps.Keys(want))...)
	update()
	want["a.md"] = []byte("changed")
	delete(want, "b.md")
	want["c.md"] = []byte("new")
	stale("a.md", "b.md", "c.md")
	update()
	if _, err := os.Stat(filepath.Join(dir, "b.md")); !os.IsNotExist(err) {
		t.Errorf("the page of a noun that is gone: %v", err)
	}
}

func TestRefusesOtherArguments(t *testing.T) {
	for _, args := range [][]string{{"-chekc"}, {"docs"}} {
		if run(args) == nil {
			t.Errorf("%q is taken", args)
		}
	}
}
