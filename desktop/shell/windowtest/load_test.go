package windowtest

import "testing"

func TestAStepIsHeldToItsCostliestRun(t *testing.T) {
	quiet, dear := Load{Allocs: 10, Bytes: 100, Painted: 5, Asked: 1}, Load{Allocs: 90, Bytes: 80, Painted: 5, Asked: 1}
	disturbed := Load{Allocs: 5000, Bytes: 5000, Painted: 5000, Asked: 50}
	for name, tc := range map[string]struct {
		runs [][]Load
		want Load
	}{
		"what falls in one round does not count": {[][]Load{{disturbed, quiet, quiet}, {quiet, disturbed, quiet}}, quiet},
		"what one run always takes counts":       {[][]Load{{quiet, quiet, quiet}, {dear, dear, dear}, {quiet, quiet, quiet}}, Load{Allocs: 90, Bytes: 100, Painted: 5, Asked: 1}},
	} {
		if got := costliest(tc.runs); got != tc.want {
			t.Errorf("%s: %s, want %s", name, got, tc.want)
		}
	}
}
