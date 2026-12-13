package render

import (
	"bytes"
	"fmt"
	"testing"
)

func extentShadows() []BoxShadow {
	return []BoxShadow{
		{Y: 8, Blur: 32, Color: RGB(0, 0, 0)},
		{X: -3, Y: 2, Blur: 6, Spread: 4, Color: RGB(0, 0, 0)},
		{X: 12, Y: -5, Blur: 3, Color: RGB(0, 0, 0)},
		{Spread: 2, Color: RGB(0, 0, 0)},
		{X: -1, Y: 1, Color: RGB(0, 0, 0)},
		{X: 1, Y: -1, Blur: 1, Color: RGB(0, 0, 0)},
		{X: 2, Y: 3, Blur: 10, Spread: -3, Inset: true, Color: RGB(0, 0, 0)},
	}
}

var extentScales = []int{120, 150, 180, 210, 240, 360}

const extentW, extentH = 420, 360

func extentCanvas(num int) *Canvas {
	w, h := extentW*num/120, extentH*num/120
	return NewScaled(make([]byte, Stride(w)*h), Stride(w), w, h, DeviceScale{Num: num, Denom: 120})
}

func declaredInk(c *Canvas, r Rect, s BoxShadow) Rect {
	return c.MapRect(s.Extent().Grow(r))
}

func inkIn(c *Canvas, r Rect) bool {
	r = r.Intersect(c.Rect())
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if pxAt(c.data, c.stride, x, y) != 0 {
				return true
			}
		}
	}
	return false
}

func blank(c *Canvas) bool { return !inkIn(c, c.Rect()) }

type sideBand struct {
	side  string
	r     Rect
	grown int
}

// bands are the four device strips of the given thickness just outside
// d (outside true) or just inside it, each with its side and how far
// ext grows the box there.
func bands(d Rect, ext Insets, thick int, outside bool) [4]sideBand {
	if outside {
		return [4]sideBand{
			{"top", Rect{X: d.X - thick, Y: d.Y - thick, W: d.W + 2*thick, H: thick}, ext.Top},
			{"bottom", Rect{X: d.X - thick, Y: d.Y + d.H, W: d.W + 2*thick, H: thick}, ext.Bottom},
			{"left", Rect{X: d.X - thick, Y: d.Y, W: thick, H: d.H}, ext.Left},
			{"right", Rect{X: d.X + d.W, Y: d.Y, W: thick, H: d.H}, ext.Right},
		}
	}
	return [4]sideBand{
		{"top", Rect{X: d.X, Y: d.Y, W: d.W, H: thick}, ext.Top},
		{"bottom", Rect{X: d.X, Y: d.Y + d.H - thick, W: d.W, H: thick}, ext.Bottom},
		{"left", Rect{X: d.X, Y: d.Y, W: thick, H: d.H}, ext.Left},
		{"right", Rect{X: d.X + d.W - thick, Y: d.Y, W: thick, H: d.H}, ext.Right},
	}
}

// A box shadow clipped to a region just outside the Extent it declares
// paints nothing there, for outer and inset shadows, offsets, spreads,
// blurs and radii at integer and fractional scales; and the Extent is the
// shadow's, not a margin around it: an outer shadow paints within a few
// pixels inside every side its Extent grows.
func TestABoxShadowPaintsNothingPastItsExtent(t *testing.T) {
	for _, num := range extentScales {
		c := extentCanvas(num)
		for _, box := range []Rect{{X: 100, Y: 90, W: 200, H: 150}, {X: 101, Y: 91, W: 201, H: 151}} {
			for _, radii := range []Corners{{}, UniformCorners(12)} {
				for _, s := range extentShadows() {
					name := fmt.Sprintf("%d/120 %v %+v r%d", num, box, s, radii.TopLeft)
					declared := declaredInk(c, box, s)
					for _, b := range bands(declared, s.Extent(), 16, true) {
						c.ClearDevice(c.Rect(), 0)
						prev := c.PushClipDevice(b.r)
						c.BoxShadow(box, radii, s)
						c.PopClip(prev)
						if !blank(c) {
							t.Errorf("%s: painted %s of its declared ink %v", name, b.side, declared)
						}
					}
					c.ClearDevice(c.Rect(), 0)
					c.BoxShadow(box, radii, s)
					for _, b := range bands(declared, s.Extent(), 8*num/120, false) {
						if b.grown > 0 && !inkIn(c, b.r) {
							t.Errorf("%s: no ink within %v, just inside its declared %s", name, b.r, b.side)
						}
					}
				}
			}
		}
	}
}

// Hiding a shadowed box repaints its declared ink and leaves nothing
// behind; moving it repaints the old and new ink clipped to each and
// ends exactly as painting the moved box whole.
func TestADamagedBoxShadowRepaintsAsWhole(t *testing.T) {
	from, to := Rect{X: 100, Y: 90, W: 200, H: 150}, Rect{X: 137, Y: 61, W: 200, H: 150}
	radii := UniformCorners(12)
	for _, num := range extentScales {
		got, want := extentCanvas(num), extentCanvas(num)
		for _, s := range extentShadows() {
			name := fmt.Sprintf("%d/120 %+v", num, s)
			got.ClearDevice(got.Rect(), 0)
			got.BoxShadow(from, radii, s)
			got.ClearDevice(declaredInk(got, from, s), 0)
			if !blank(got) {
				t.Errorf("%s: hiding the box left shadow behind", name)
			}

			got.ClearDevice(got.Rect(), 0)
			got.BoxShadow(from, radii, s)
			for _, d := range []Rect{declaredInk(got, from, s), declaredInk(got, to, s)} {
				got.ClearDevice(d, 0)
				prev := got.PushClipDevice(d)
				got.BoxShadow(to, radii, s)
				got.PopClip(prev)
			}
			want.ClearDevice(want.Rect(), 0)
			want.BoxShadow(to, radii, s)
			if !bytes.Equal(got.data, want.data) {
				t.Errorf("%s: the damage-clipped move differs from painting the moved box whole", name)
			}
		}
	}
}
