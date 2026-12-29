package notesapi

import (
	"slices"
	"testing"
)

func TestAnAddressLeadsBackToItsNote(t *testing.T) {
	for _, tc := range []struct {
		from, to ID
		want     string
	}{
		{"a.md", "b.md", "b.md"},
		{"a.md", "work/b.md", "work/b.md"},
		{"work/a.md", "b.md", "../b.md"},
		{"work/a.md", "work/b c.md", "b%20c.md"},
		{"work/2026/a.md", "work/b.md", "../b.md"},
		{"work/2026/a.md", "home/2026/12:30 (x).md", "../../home/2026/12%3A30%20%28x%29.md"},
		{"work/a.md", "workshop/b.md", "../workshop/b.md"},
		{"work/a.md", "work.md", "../work.md"},
	} {
		got := tc.to.Address(tc.from.Folder())
		if back, ok := tc.from.Beside(got); got != tc.want || !ok || ID(back) != tc.to {
			t.Errorf("%s links to %s as %s, which leads to %s; want %s", tc.from, tc.to, got, back, tc.want)
		}
	}
}

func TestWhatANoteIsKnownBy(t *testing.T) {
	for _, tc := range []struct {
		entry Entry
		want  []string
	}{
		{Entry{ID: "work/The Plan.md", Title: "the  plan"}, []string{"the plan"}},
		{Entry{ID: "20261215.markdown", Title: "ÉTÉ à Nice"}, []string{"20261215", "été à nice"}},
		{Entry{ID: "a.md"}, []string{"a"}},
	} {
		if got := tc.entry.Names(); !slices.Equal(got, tc.want) {
			t.Errorf("%+v is known by %q, want %q", tc.entry, got, tc.want)
		}
	}
}
