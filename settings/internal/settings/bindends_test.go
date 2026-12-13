package settings

import (
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
)

// asideEnds are the right edges of the chords of the shown cards of l.
func asideEnds(l *cardList) []int {
	var out []int
	for _, cd := range l.cards {
		if cd.root == nil || !shown(cd.root) {
			continue
		}
		if keys := cd.aside.(*bindAside).keys; shown(keys) {
			b := keys.Bounds()
			out = append(out, b.X+b.W)
		}
	}
	return out
}

// Keyboard Shortcuts ended its chords at three x: the binds' cards held a
// reset slot after the chord, a mode's cards did not, and the chord
// entering a mode stood in a header that ended past the cards' inset.
// Every chord on the page ends at one x, the reset standing ahead of the
// chord as a row's stands ahead of its control.
func TestEveryChordOfKeyboardShortcutsEndsAtOneX(t *testing.T) {
	win := laidOutPage(t, "", wmBindsID, windowWidth)
	tb := treetest.First[*shortcutTable](t, win.page)
	if len(tb.group) == 0 {
		t.Fatal("the default binds define no mode")
	}
	main := asideEnds(tb.main)
	if len(main) == 0 {
		t.Fatal("no bind card shows a chord")
	}
	want := main[0]
	check := func(what string, ends []int) {
		t.Helper()
		for _, end := range ends {
			if end != want {
				t.Errorf("%s ends a chord at x=%d, the first bind's at %d", what, end, want)
			}
		}
	}
	check("a bind", main)
	for _, g := range tb.group {
		modes := asideEnds(g.list)
		if len(modes) == 0 {
			t.Fatalf("the mode %s shows no chord", g.name)
		}
		check("a mode's bind", modes)
		rec := g.enter.recorder.Bounds()
		check("the chord entering "+g.name, []int{rec.X + rec.W})
	}
	if reset := tb.main.cards[0].reset; reset.Button == nil {
		t.Fatal("the binds' cards have no reset")
	} else if keys := tb.main.cards[0].aside.(*bindAside).keys.Bounds(); reset.Bounds().X > keys.X {
		t.Errorf("the reset at x=%d stands after the chord at %d", reset.Bounds().X, keys.X)
	}
}
