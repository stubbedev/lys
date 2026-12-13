// Package loupe is the frozen frame the color picker and the region
// overlay paint behind everything, and the magnified pixel grid they
// show near the pointer over it: the color picker's card and the region
// overlay's magnifier.
package loupe

import (
	"image"
	"image/color"
	"math"

	"github.com/stubbedev/lys/lib/render"
)

// Grid geometry.
const (
	// Zoom is the size of one magnified source pixel.
	Zoom = 11
	// Radius is the grid's radius in source pixels: the grid is
	// 2*Radius+1 square.
	Radius = 8
	// Size is the grid's edge in logical pixels.
	Size = (2*Radius + 1) * Zoom
	// Offset is how far a card sits from the cursor, on each axis.
	Offset = 24.0
)

// The centre pixel's box: white, ringed in black so it reads on any
// color.
var (
	crossWhite = render.RGBA(255, 255, 255, 242)
	crossBlack = render.RGBA(0, 0, 0, 230)
)

// Frame is a frozen frame as a surface keeps it: its pixels, and the
// same still image held once as the image a canvas draws, so painting
// it allocates nothing.
type Frame struct {
	render.StillImage
	drawn image.Image
}

// NewFrame is still as a Frame.
func NewFrame(still render.StillImage) Frame { return Frame{StillImage: still, drawn: still} }

// Draw paints the frame over the logical box: one frame pixel per
// device pixel when the frame has the box's device size, the output's
// usual case, else scaled into it as it is drawn. The frame is drawn
// from its own pixels, never from a resampled copy, so the surface
// holds no raster beyond the capture.
func (f Frame) Draw(cv *render.Canvas, box render.Rect) {
	dev := cv.MapRect(box)
	if b := f.Bounds(); b.Dx() == dev.W && b.Dy() == dev.H {
		cv.DrawImageDevice(f.drawn, dev.X, dev.Y)
		return
	}
	cv.DrawImageCover(f.drawn, box, render.Corners{})
}

// Cursor is a point in a surface's logical pixels.
type Cursor struct{ X, Y float64 }

// Under is the frame pixel under c on a surface of logical size: the
// point scaled to the frame's physical resolution, truncated and
// clamped.
func (f Frame) Under(logical image.Point, c Cursor) image.Point {
	b := f.Bounds()
	sx := float64(b.Dx()) / float64(max(logical.X, 1))
	sy := float64(b.Dy()) / float64(max(logical.Y, 1))
	return image.Pt(clampIndex(int(c.X*sx), b.Dx()-1), clampIndex(int(c.Y*sy), b.Dy()-1))
}

// Pixel reads img at frame coordinates.
func Pixel(img *image.RGBA, x, y int) color.RGBA {
	return img.RGBAAt(img.Bounds().Min.X+x, img.Bounds().Min.Y+y)
}

// clampIndex clamps v into [0, hi].
func clampIndex(v, hi int) int { return min(max(v, 0), hi) }

// Place is the top-left of a card of size near the cursor c in box:
// Offset below and right of it, flipped to the other side on an axis
// where it would leave the box.
func Place(box render.Rect, c Cursor, size image.Point) image.Point {
	px, py := c.X+Offset, c.Y+Offset
	if px+float64(size.X) > float64(box.W) {
		px = c.X - Offset - float64(size.X)
	}
	if py+float64(size.Y) > float64(box.H) {
		py = c.Y - Offset - float64(size.Y)
	}
	return image.Pt(box.X+int(math.Max(px, 0)), box.Y+int(math.Max(py, 0)))
}

// DrawGrid paints the grid of the frame's pixels around the frame pixel
// center with its top-left at at, the centre pixel boxed.
func (f Frame) DrawGrid(cv *render.Canvas, center, at image.Point) {
	img := f.RGBA
	b := img.Bounds()
	centerX, centerY, x0, y0 := center.X, center.Y, at.X, at.Y
	for gy := -Radius; gy <= Radius; gy++ {
		for gx := -Radius; gx <= Radius; gx++ {
			c := Pixel(img, clampIndex(centerX+gx, b.Dx()-1), clampIndex(centerY+gy, b.Dy()-1))
			cv.FillRect(render.Rect{X: x0 + (gx+Radius)*Zoom, Y: y0 + (gy+Radius)*Zoom, W: Zoom, H: Zoom}, render.RGB(c.R, c.G, c.B))
		}
	}
	cx0, cy0 := x0+Radius*Zoom, y0+Radius*Zoom
	cv.BorderRect(render.Rect{X: cx0 - 1, Y: cy0 - 1, W: Zoom + 2, H: Zoom + 2}, 2, crossWhite)
	cv.BorderRect(render.Rect{X: cx0 - 2, Y: cy0 - 2, W: Zoom + 4, H: Zoom + 4}, 1, crossBlack)
}
