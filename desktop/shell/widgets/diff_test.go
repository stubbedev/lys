package widgets

import (
	"testing"

	"github.com/stubbedev/lys/desktop/i18n"
)

func TestDiffWords(t *testing.T) {
	w := DiffWords()
	for _, tc := range []struct{ got, want string }{
		{w.Unchanged(1), "1 unchanged line"},
		{w.Unchanged(4), "4 unchanged lines"},
		{w.Lines(7, 7), "Line 7"},
		{w.Lines(4, 14), "Lines 4–14"},
	} {
		if got := i18n.Unisolated(tc.got); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}
