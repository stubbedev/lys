package filebrowser

import (
	"cmp"
	"slices"
	"testing"
)

func TestWithoutAtDropsWhatItIsTold(t *testing.T) {
	for _, c := range []struct {
		gone, want []int
		moved      int
	}{
		{nil, []int{0, 1, 2, 3, 4}, 0},
		{[]int{4}, []int{0, 1, 2, 3}, 0},
		{[]int{0}, []int{1, 2, 3, 4}, 4},
		{[]int{1, 2}, []int{0, 3, 4}, 2},
		{[]int{0, 2, 4}, []int{1, 3}, 2},
		{[]int{0, 1, 2, 3, 4}, []int{}, 0},
	} {
		if got, moved := withoutAt([]int{0, 1, 2, 3, 4}, c.gone); !slices.Equal(got, c.want) || moved != c.moved {
			t.Errorf("without %v: %v, %d moved; want %v, %d", c.gone, got, moved, c.want, c.moved)
		}
	}
}

func TestMergeSortedPutsTheBatchAfterItsEquals(t *testing.T) {
	type item struct{ key, from int }
	byKey := func(a, b item) int { return cmp.Compare(a.key, b.key) }
	for _, c := range []struct {
		name              string
		list, batch, want []item
		moved             int
	}{
		{"nothing", nil, nil, []item{}, 0},
		{"into nothing", nil, []item{{1, 1}, {2, 1}}, []item{{1, 1}, {2, 1}}, 0},
		{"nothing into it", []item{{1, 0}}, nil, []item{{1, 0}}, 0},
		{"after it all", []item{{1, 0}}, []item{{2, 1}}, []item{{1, 0}, {2, 1}}, 0},
		{"among it", []item{{1, 0}, {3, 0}, {3, 0}, {5, 0}}, []item{{0, 1}, {3, 1}, {4, 1}}, []item{{0, 1}, {1, 0}, {3, 0}, {3, 0}, {3, 1}, {4, 1}, {5, 0}}, 4},
	} {
		if got, moved := mergeSorted(c.list, c.batch, byKey); !slices.Equal(got, c.want) || moved != c.moved {
			t.Errorf("%s: %v, %d moved; want %v, %d", c.name, got, moved, c.want, c.moved)
		}
	}
}
