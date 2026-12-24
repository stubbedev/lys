package wmipc

import "testing"

func TestRectsOverlapWhereTheyHaveAPartInCommon(t *testing.T) {
	r := Rect{X: 10, Y: 10, Width: 10, Height: 10}
	for _, tc := range []struct {
		other Rect
		want  bool
	}{
		{r, true},
		{Rect{Width: 100, Height: 100}, true},
		{Rect{X: 12, Y: 12, Width: 2, Height: 2}, true},
		{Rect{X: 19, Y: 19, Width: 5, Height: 5}, true},
		{Rect{X: 20, Y: 10, Width: 5, Height: 5}, false},
		{Rect{X: 10, Y: 5, Width: 5, Height: 5}, false},
		{Rect{X: 12, Y: 12}, false},
	} {
		if got, back := r.Overlaps(tc.other), tc.other.Overlaps(r); got != tc.want || back != tc.want {
			t.Errorf("%+v and %+v overlap: %t and %t, want %t", r, tc.other, got, back, tc.want)
		}
	}
}
