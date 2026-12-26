package filebrowser

import (
	"slices"
	"strconv"
	"testing"
)

func TestRowsAtFindsThePathsInListingOrder(t *testing.T) {
	entries := []Entry{{Path: "/d/b"}, {Path: "/d/a"}, {Path: "/d/c"}}
	for _, c := range []struct {
		name  string
		paths []string
		want  []int
	}{
		{"none asked for", nil, nil},
		{"none listed", []string{"/d/x", "/e/a"}, nil},
		{"asked for in another order", []string{"/d/c", "/d/b"}, []int{0, 2}},
		{"asked for twice", []string{"/d/a", "/d/a"}, []int{1}},
	} {
		if got := rowsAt(entries, slices.Values(c.paths)); !slices.Equal(got, c.want) {
			t.Errorf("%s: rows %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRowsAtReadsEachPathOnce(t *testing.T) {
	for _, n := range []int{100, 400} {
		entries, paths := make([]Entry, n), make([]string, n)
		for i := range n {
			entries[i].Path = strconv.Itoa(i)
			paths[n-1-i] = entries[i].Path
		}
		reads := 0
		rows := rowsAt(entries, func(yield func(string) bool) {
			for _, p := range paths {
				reads++
				if !yield(p) {
					return
				}
			}
		})
		if len(rows) != n || reads != n {
			t.Errorf("selecting %d files found %d rows and read %d paths, want %d of each", n, len(rows), reads, n)
		}
	}
}
