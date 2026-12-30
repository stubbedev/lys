package history

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/sqlitedb/sqlitedbtest"
	"github.com/stubbedev/lys/notes/notesapi"
)

func opened(t *testing.T) *History {
	t.Helper()
	h, err := Open(t.Context(), filepath.Join(t.TempDir(), "versions.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = h.Close() })
	return h
}

var start = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// texts are the versions of a note, the last first.
func texts(t *testing.T, h *History, id notesapi.ID) []string {
	t.Helper()
	all, err := h.Versions(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, len(all))
	for i, v := range all {
		text, err := h.Text(t.Context(), id, v.ID)
		if err != nil || uint64(len(text)) != v.Bytes {
			t.Fatalf("version %+v holds %q, %v", v, text, err)
		}
		out[i] = string(text)
	}
	return out
}

func TestKeep(t *testing.T) {
	h := opened(t)
	for _, k := range []struct {
		text  string
		after time.Duration
		apart time.Duration
	}{
		{"one\xff\r\n", 0, time.Minute},
		{"too soon", 59 * time.Second, time.Minute},
		{"from elsewhere", 59 * time.Second, 0},
		{"from elsewhere", time.Hour, 0},
		{"", 2 * time.Hour, time.Minute},
	} {
		if err := h.Keep(t.Context(), "a.md", Text{Text: []byte(k.text), Written: start.Add(k.after - time.Hour)}, start.Add(k.after), k.apart); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Keep(t.Context(), "b.md", Text{Written: start}, start, time.Minute); err != nil {
		t.Fatal(err)
	}
	if got, want := texts(t, h, "a.md"), []string{"", "from elsewhere", "one\xff\r\n"}; !slices.Equal(got, want) {
		t.Errorf("the versions are %q, want %q", got, want)
	}
	if err := h.Move(t.Context(), "a.md", "in/a.md"); err != nil {
		t.Fatal(err)
	}
	if was, is := texts(t, h, "a.md"), texts(t, h, "in/a.md"); len(was) != 0 || len(is) != 3 {
		t.Errorf("moved, there are %q and %q", was, is)
	}
}

func TestAVersionTellsWhenItWasWrittenAndWhatItChanged(t *testing.T) {
	h := opened(t)
	for i, k := range []struct {
		text    string
		written time.Duration
	}{{"Bring the tent\n", 0}, {"Bring the big tent\n", time.Hour}, {"Bring the big tent.\n", 100 * time.Hour}} {
		if err := h.Keep(t.Context(), "a.md", Text{[]byte(k.text), start.Add(k.written)}, start.Add(time.Duration(i+1)*time.Hour), 0); err != nil {
			t.Fatal(err)
		}
	}
	all, err := h.Versions(t.Context(), "a.md")
	if err != nil {
		t.Fatal(err)
	}
	type told struct {
		written time.Duration
		changed int64
	}
	var got []told
	for _, v := range all {
		got = append(got, told{time.Unix(0, v.Written).Sub(start), v.Changed})
	}
	if want := []told{{3 * time.Hour, 0}, {time.Hour, 1}, {0, 0}}; !slices.Equal(got, want) {
		t.Errorf("the versions tell %v, want %v", got, want)
	}
}

func TestAVersionOfAnotherNoteIsNone(t *testing.T) {
	h := opened(t)
	if err := h.Keep(t.Context(), "a.md", Text{[]byte("x"), start}, start, 0); err != nil {
		t.Fatal(err)
	}
	all, err := h.Versions(t.Context(), "a.md")
	if err != nil || len(all) != 1 {
		t.Fatalf("%+v, %v", all, err)
	}
	if _, err := h.Text(t.Context(), "b.md", all[0].ID); !errors.Is(err, notesapi.ErrNoSuchVersion) {
		t.Errorf("of another note: %v", err)
	}
	if _, err := h.Text(t.Context(), "a.md", all[0].ID+1); !errors.Is(err, notesapi.ErrNoSuchVersion) {
		t.Errorf("of none: %v", err)
	}
}

func TestSurplus(t *testing.T) {
	const minute, day = time.Minute, 24 * time.Hour
	now := start.Add(365 * day)
	for name, tc := range map[string]struct {
		old  []time.Duration
		want []int64
	}{
		"none":                    {nil, nil},
		"today's stay":            {[]time.Duration{minute, 2 * minute, 23 * time.Hour}, nil},
		"one an hour":             {[]time.Duration{2 * day, 2*day + 10*minute, 2*day + 50*minute, 2*day + 70*minute}, []int64{2, 0}},
		"one a day":               {[]time.Duration{10 * day, 10*day + 20*time.Hour, 11 * day}, []int64{1}},
		"one a week":              {[]time.Duration{100 * day, 103 * day, 107 * day}, []int64{1}},
		"the oldest always stays": {[]time.Duration{300 * day}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			var all []notesapi.Version
			for i, old := range tc.old {
				all = append(all, notesapi.Version{ID: int64(i), At: now.Add(-old).UnixNano()})
			}
			if got := surplus(all, now); !slices.Equal(got, tc.want) {
				t.Errorf("too many are %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAYearOfVersionsIsBounded(t *testing.T) {
	var all []notesapi.Version
	for hour := range 365 * 24 {
		at := start.Add(time.Duration(hour) * time.Hour)
		all = slices.Insert(all, 0, notesapi.Version{ID: int64(hour), At: at.UnixNano()})
		gone := surplus(slices.Clone(all), at)
		all = slices.DeleteFunc(all, func(v notesapi.Version) bool { return slices.Contains(gone, v.ID) })
	}
	if len(all) > 24+6*24+90+53 || len(all) < 200 {
		t.Errorf("a year keeps %d versions", len(all))
	}
}

func TestEveryQueryUsesItsIndex(t *testing.T) {
	h := opened(t)
	for i := range 300 {
		if err := h.Keep(t.Context(), notesapi.ID(fmt.Sprintf("%d.md", i%100)), Text{[]byte{byte(i), byte(i >> 8)}, start}, start.Add(time.Duration(i)*time.Minute), 0); err != nil {
			t.Fatal(err)
		}
	}
	for query, tt := range map[string]struct {
		args []any
		uses string
	}{
		lastSQL: {[]any{"", "3.md"}, "SEARCH versions USING INDEX versions_by_note (home=? AND note=?)"},
		listSQL: {[]any{"", "3.md"}, "SEARCH versions USING INDEX versions_by_note (home=? AND note=?)"},
		timeSQL: {[]any{"", "3.md"}, "SEARCH versions USING COVERING INDEX versions_by_note (home=? AND note=?)"},
		textSQL: {[]any{7, "", "3.md"}, "SEARCH versions USING INTEGER PRIMARY KEY (rowid=?)"},
		dropSQL: {[]any{"[7]"}, "SEARCH versions USING INTEGER PRIMARY KEY (rowid=?)"},
		moveSQL: {[]any{"a.md", "", "3.md"}, "SEARCH versions USING INDEX versions_by_note (home=? AND note=?)"},
		homeSQL: {[]any{"/b", ""}, "SEARCH versions USING INDEX versions_by_note (home=?)"},
	} {
		plan := sqlitedbtest.Plan(t, h.db.Read, query, tt.args...)
		if !strings.Contains(plan, tt.uses) || strings.Contains(plan, "TEMP B-TREE") {
			t.Errorf("%s\n%s\nwant %s", query, plan, tt.uses)
		}
	}
}

func TestTheNotesOfAnotherFolderHaveVersionsOfTheirOwn(t *testing.T) {
	usual := opened(t)
	other := usual.In("/other")
	for h, text := range map[*History]string{usual: "usual", other: "other"} {
		if err := h.Keep(t.Context(), "a.md", Text{Text: []byte(text), Written: start}, start, 0); err != nil {
			t.Fatal(err)
		}
	}
	if got := texts(t, usual, "a.md"); !slices.Equal(got, []string{"usual"}) {
		t.Errorf("the usual folder has %q", got)
	}
	theirs, err := other.Versions(t.Context(), "a.md")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := usual.Text(t.Context(), "a.md", theirs[0].ID); !errors.Is(err, notesapi.ErrNoSuchVersion) {
		t.Errorf("a version of another folder reads: %v", err)
	}
	move := Moving{Source: "/other", Target: "/moved", Dir: "/other"}
	if err := usual.Begin(t.Context(), move); err != nil {
		t.Fatal(err)
	}
	if got, begun, err := usual.Begun(t.Context()); err != nil || !begun || got != move {
		t.Errorf("%+v began, %v, %v", got, begun, err)
	}
	if err := usual.End(t.Context(), move); err != nil {
		t.Fatal(err)
	}
	if _, begun, err := usual.Begun(t.Context()); err != nil || begun {
		t.Errorf("a move that ended goes on: %v", err)
	}
	if was, is := texts(t, other, "a.md"), texts(t, usual.In("/moved"), "a.md"); len(was) != 0 || !slices.Equal(is, []string{"other"}) {
		t.Errorf("moved, there are %q and %q", was, is)
	}
}
