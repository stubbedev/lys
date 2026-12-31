package bar

import (
	"slices"
	"testing"
)

// A row stands as long as its key is listed; keys that repeat each have
// their own.
func TestKeyedRowsHoldARowPerKey(t *testing.T) {
	built := 0
	rows := keyedRows[byte, string, int]{
		key:   func(s string) byte { return s[0] },
		build: func(string) int { built++; return built },
	}
	for _, step := range []struct {
		name   string
		values []string
		want   []int
	}{
		{"new keys", []string{"a1", "b1"}, []int{1, 2}},
		{"the same keys, moved and changed", []string{"b2", "a2"}, []int{2, 1}},
		{"a key twice", []string{"a1", "a1", "b1"}, []int{1, 3, 2}},
		{"one dropped", []string{"a1"}, []int{1}},
		{"and back", []string{"a1", "b1"}, []int{1, 4}},
		{"none", nil, []int{}},
	} {
		if got := rows.hold(step.values); !slices.Equal(got, step.want) {
			t.Errorf("%s: rows %v, want %v", step.name, got, step.want)
		}
	}
	if len(rows.held) != 0 {
		t.Errorf("%d rows are held of an empty list", len(rows.held))
	}
}
