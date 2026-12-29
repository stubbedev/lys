package gtasks

import (
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/itemsync"
)

func TestNotesWithoutTheirMarkers(t *testing.T) {
	one, two := marker("one"), marker("two")
	if one == two || one != marker("one") {
		t.Fatalf("the markers %q and %q", one, two)
	}
	for _, tc := range []struct{ notes, text, markers string }{
		{"", "", ""},
		{"milk", "milk", ""},
		{"milk" + one, "milk", one},
		{one + "milk" + two + "\neggs", "milk\neggs", one + two},
		{"a" + markerEdge + "b", "a" + markerEdge + "b", ""},
		{"a" + markerEdge + "b" + one, "a" + markerEdge + "b", one},
		{"a" + strings.TrimSuffix(one, markerEdge), "a" + strings.TrimSuffix(one, markerEdge), ""},
	} {
		if text, markers := parted(tc.notes); text != tc.text || strings.Join(markers, "") != tc.markers {
			t.Errorf("%q: %q and %q, want %q and %q", tc.notes, text, markers, tc.text, tc.markers)
		}
	}
}

func FuzzAMarkerIsFoundInAnyNotes(f *testing.F) {
	f.Add("milk", "one")
	f.Add(markerEdge, "")
	f.Fuzz(func(t *testing.T, notes, name string) {
		text, _ := parted(notes)
		if strings.Contains(text, markerEdge) {
			return
		}
		m := marker(itemsync.Name(name))
		if again, markers := parted(text + m); again != text || !slices.Equal(markers, []string{m}) {
			t.Errorf("%q and %q of %q", again, markers, text+m)
		}
	})
}
