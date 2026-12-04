package widget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// A row a lazy column holds back is the column's child from the first
// layout, and links nothing below it until the reach builds it: holding
// a row costs no walk of its subtree (#577).
func TestAHeldRowLinksItsOwnAndNoChild(t *testing.T) {
	p := newLazyPage(t, 400, true, true)
	held := p.rows[399]
	if !heldBack(held) {
		t.Fatal("the last row is not held back at the first layout")
	}
	if got := parentOf(held); got != Widget(p.col) {
		t.Errorf("the held row's parent is %T, want the column that holds it", got)
	}
	if kid := held.child[0].w; parentOf(kid) != nil {
		t.Errorf("the held row's %T has a parent before the row is built, want none", kid)
	}
	if kid := p.rows[0].child[0].w; parentOf(kid) != Widget(p.rows[0]) {
		t.Errorf("a row laid out kept no parent on its %T, want its row", kid)
	}
	p.settle(t, 100)
	if kid := held.child[0].w; parentOf(kid) != Widget(held) {
		t.Errorf("the built row's %T has parent %T, want the row", kid, parentOf(kid))
	}
}

// A style change above a held row reaches the row that builds after it:
// the first cascade it computes carries the change, and one it does not
// match leaves it as it was (#577).
func TestAStyleChangeAboveAHeldRowReachesItWhenItBuilds(t *testing.T) {
	loadCSS(t, `.page label { color: #cccccc; } .page.hot label { color: #ff0000; }`)
	for _, tc := range []struct {
		name string
		hot  bool
		want render.Color
	}{
		{name: "a class it matches", hot: true, want: render.RGB(0xff, 0x00, 0x00)},
		{name: "a class it does not", want: render.RGB(0xcc, 0xcc, 0xcc)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newLazyPage(t, 400, true, true)
			p.col.AddClass("page")
			p.layout()
			held := p.rows[399]
			if !heldBack(held) {
				t.Fatal("the last row is not held back at the first layout")
			}
			if tc.hot {
				p.col.AddClass("hot")
			} else {
				p.col.AddClass("cool")
			}
			p.layout()
			label := held.child[0].w
			if parentOf(label) != nil || RestyleCount(label) != 0 {
				t.Errorf("the held row's label linked or computed a style before it built")
			}
			p.settle(t, 100)
			if got := nodeOf(label).style(label).Color; got != tc.want {
				t.Errorf("the row built after the change shows %08x, want %08x", uint32(got), uint32(tc.want))
			}
		})
	}
}
