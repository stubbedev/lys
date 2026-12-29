package widget

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

func TestEachBlockComesFromWhereItWas(t *testing.T) {
	for _, tc := range []struct {
		from, to, n int
		want        []int
	}{
		{0, 2, 1, []int{1, 2, 0, 3, 4}},
		{3, 0, 2, []int{3, 4, 0, 1, 2}},
		{1, 1, 2, []int{0, 1, 2, 3, 4}},
	} {
		got := make([]int, 5)
		for i := range got {
			got[i] = cameFrom(i, tc.from, tc.to, tc.n)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%d blocks moved from %d to %d come from %v, want %v", tc.n, tc.from, tc.to, got, tc.want)
		}
	}
}

func TestABlockThatMovesSlidesAndTypingStopsIt(t *testing.T) {
	e, r, _ := handled(t, "one\n\ntwo\n\nthree\n")
	first, second := e.places[0].Bounds(), e.places[1].Bounds()
	putCaret(t, e, "one", true)
	e.TakeKey(xkb.KeyDown, ModCtrl|ModShift)
	if got := e.places[1]; got.block.Text() != "one" || got.motion() == nil || got.toOrigin(got.motion().cur) != first {
		t.Errorf("the block that moved does not begin at %v", first)
	}
	if got := e.places[0].motion(); got == nil || e.places[0].toOrigin(got.cur) != second {
		t.Errorf("the block it changed with does not begin at %v", second)
	}
	r.Type('!')
	for i, p := range e.places {
		if p.motion() != nil || p.LayoutMotion() != LayoutMotionNone {
			t.Errorf("block %d still moves while one types", i)
		}
	}
}

func TestAFoldThatOpensGrowsFromItsLine(t *testing.T) {
	e, _, _ := handled(t, "<details>\n<summary>more</summary>\n\ninside\n\n</details>\n\nend\n")
	head := e.places[0].Bounds()
	e.toggleFold(0)
	in := e.places[1]
	if in.motion() == nil || in.toOrigin(in.motion().cur) != (render.Rect{X: head.X, Y: head.Y + head.H, W: head.W}) {
		t.Error("what it hid does not grow from its line")
	}
	if e.doc.Block(0).Kind != richtext.Fold || e.places[2].motion() == nil {
		t.Error("what stands under it does not make room")
	}
}
