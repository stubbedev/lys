package loupe

import (
	"image"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

func gradient() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 120, 80))
	for y := range 80 {
		for x := range 120 {
			img.SetRGBA(x, y, color.RGBA{uint8(x * 2), uint8(y * 3), 7, 255})
		}
	}
	return img
}

func frame() Frame { return NewFrame(render.NewStillImage(gradient())) }

func TestUnder(t *testing.T) {
	f, logical := frame(), image.Pt(60, 40)
	if p := f.Under(logical, Cursor{10.6, 5.2}); p != image.Pt(21, 10) {
		t.Errorf("scaled sample = %v", p)
	}
	if p := f.Under(logical, Cursor{-5, 900}); p != image.Pt(0, 79) {
		t.Errorf("clamped sample = %v", p)
	}
}

// A card sits below and right of the cursor, and flips to the other
// side on an axis where it would leave the box.
func TestPlace(t *testing.T) {
	box := render.Rect{X: 100, Y: 50, W: 400, H: 300}
	if p := Place(box, Cursor{10, 10}, image.Pt(80, 60)); p != image.Pt(100+34, 50+34) {
		t.Errorf("placed at %v", p)
	}
	if p := Place(box, Cursor{390, 290}, image.Pt(80, 60)); p != image.Pt(100+390-24-80, 50+290-24-60) {
		t.Errorf("flipped to %v", p)
	}
}

// The grid shows the frame's pixels around the centre, one Zoom square
// each, with the centre pixel boxed.
func TestDrawGrid(t *testing.T) {
	const w, h = Size + 10, Size + 10
	data := make([]byte, render.Stride(w)*h)
	cv := render.New(data, render.Stride(w), w, h)
	f := frame()
	img := f.RGBA
	f.DrawGrid(cv, image.Pt(40, 30), image.Point{})
	at := func(x, y int) render.Color { return render.ColorFromBytes(data[y*render.Stride(w)+x*4:]) }
	corner := img.RGBAAt(40-Radius, 30-Radius)
	if got := at(Zoom/2, Zoom/2); got != render.RGB(corner.R, corner.G, corner.B) {
		t.Errorf("top-left cell = %#x, want %v", uint32(got), corner)
	}
	above := img.RGBAAt(40, 30-1)
	if got := at(Radius*Zoom+Zoom/2, Radius*Zoom-1); got == render.RGB(above.R, above.G, above.B) {
		t.Errorf("no box around the centre pixel: %#x", uint32(got))
	}
}
