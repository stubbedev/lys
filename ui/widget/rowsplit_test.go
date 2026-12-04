package widget

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// picture is a leaf whose width follows the height it is given, as an
// Image's does, and which records the heights it was asked for a width
// at.
type picture struct {
	node
	nat     Size
	widthAt []int
}

func (p *picture) Measure(axis Axis, forSize int) Sizes {
	if axis == Row {
		p.widthAt = append(p.widthAt, forSize)
	}
	return pictureRequest(p.nat, axis, forSize)
}

func (p *picture) Paint(*render.Canvas) {}

func (p *picture) HitTest(at Point) Widget { return p.HitLeaf(p, at) }

// definite is the heights of hs a width was asked at: every one but
// Unknown.
func definite(hs []int) []int {
	return slices.DeleteFunc(slices.Clone(hs), func(h int) bool { return h == Unknown })
}

// pictureRow is a row of a 40x20 and a 30x10 picture, measured for a
// 200 wide window, its children's asks cleared.
func pictureRow(t *testing.T) (*Box, *picture, *picture) {
	t.Helper()
	tall, short := &picture{nat: Size{W: 40, H: 20}}, &picture{nat: Size{W: 30, H: 10}}
	row := NewBox(Row, 0, 0)
	row.Append(tall, false)
	row.Append(short, false)
	if got := SizeWithin(row, Size{W: 200, H: 200}); got != (Size{W: 70, H: 20}) {
		t.Fatalf("the row measures %v, want 70x20", got)
	}
	tall.widthAt, short.widthAt = nil, nil
	return row, tall, short
}

// A row arranged at the height it measured to keeps the widths that
// height was measured from: no child is asked for a width at the row's
// height, which every child of a settings row was, a measure each that
// no cache held (#577).
func TestARowAtItsHeightAsksNoWidthAtIt(t *testing.T) {
	row, tall, short := pictureRow(t)
	row.Arrange(render.Rect{W: 200, H: 20})
	for _, p := range []*picture{tall, short} {
		if asked := definite(p.widthAt); len(asked) > 0 {
			t.Errorf("the %v picture was asked for its width at heights %v, want none in a row at its own height", p.nat, asked)
		}
	}
	if tall.bounds.W != 40 || short.bounds.W != 30 {
		t.Errorf("the pictures are %d and %d wide, want their natural 40 and 30", tall.bounds.W, short.bounds.W)
	}
}

// A row squeezed or stretched to another height than it measured to
// asks its children for their widths at that height: a picture squeezed
// to half its height takes half its width.
func TestARowAtAnotherHeightAsksWidthsAtIt(t *testing.T) {
	for _, tc := range []struct {
		name    string
		h       int
		tallW   int
		shortAt int
	}{
		{"squeezed", 10, 20, 10},
		{"stretched", 40, 40, 40},
	} {
		row, tall, short := pictureRow(t)
		row.Arrange(render.Rect{W: 200, H: tc.h})
		if !slices.Contains(tall.widthAt, tc.h) || !slices.Contains(short.widthAt, tc.shortAt) {
			t.Errorf("%s to %d: the pictures were asked for widths at %v and %v, want at %d", tc.name, tc.h, tall.widthAt, short.widthAt, tc.h)
		}
		if tall.bounds.W != tc.tallW {
			t.Errorf("%s to %d: the 40x20 picture is %d wide, want %d", tc.name, tc.h, tall.bounds.W, tc.tallW)
		}
	}
}
