package launcher

import (
	"testing"

	"github.com/stubbedev/lys/desktop/launchermatch"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestTheCharactersThatMatchAreMarked(t *testing.T) {
	const open = "<b>"
	for _, c := range []struct{ query, title, want string }{
		{"नट", "my नोट", "my <b>नोट</span>"},
		{"ट", "my नोट", "my नो<b>ट</span>"},
		{"क", "a😀क", "a😀<b>क</span>"},
		{"x", "my नोट", "my नोट"},
	} {
		at := launchermatch.NewFuzzyQuery(c.query).AppendTextPositions(nil, c.title)
		if got := string(appendHighlightMarkup(nil, c.title, at, open)); got != c.want {
			t.Errorf("%q in %q marks %v: %q, want %q", c.query, c.title, at, got, c.want)
		}
	}
}

func TestMarkingInHeldMemoryAllocatesNothing(t *testing.T) {
	held := make([]byte, 0, 256)
	at := []int{0, 3}
	if n := testbuild.AllocsPerRun(100, func() { appendHighlightMarkup(held, "my नोट & more", at, "<b>") }); n != 0 {
		t.Errorf("marking costs %v allocations", n)
	}
}
