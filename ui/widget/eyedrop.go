package widget

import (
	"image"

	"github.com/stubbedev/lys/lib/render"
)

// ScreenPick displays one captured screen and reports the pixel color
// under clicks - the eyedropper's view (#84). The capture arrives as a
// plain image (the app's capture pipeline grabbed it off the loop),
// paints scaled to fit, and a click maps back to the exact source
// pixel, so colors are picked from what the screen really showed. The
// cursor is a crosshair; the picked color lands in OnPick exactly once
// per click.
type ScreenPick struct {
	node
	img    image.Image
	placed screenPlacement
	// scaled is the image resampled for the last fit, from source rect
	// scaledSrc; a new fit resamples into a new raster.
	scaled    render.StillImage
	scaledSrc image.Rectangle
	// OnPick receives the clicked pixel's color.
	OnPick func(render.Color)
}

// screenPlacement is where the last Paint drew the capture: its source
// rect src into the device rect dst, on a canvas of num device pixels per
// denom logical ones.
type screenPlacement struct {
	src        image.Rectangle
	dst        render.Rect
	num, denom int
}

// NewScreenPick returns a pick view over img, handed over read-only.
func NewScreenPick(img image.Image) *ScreenPick {
	s := &ScreenPick{img: heldImage(img)}
	s.cursorName = "crosshair"
	return s
}

// Measure is the image's pictureRequest: the dialog scales it down to
// fit.
func (s *ScreenPick) Measure(axis Axis, forSize int) Sizes {
	if sz, ok := s.measureHit(axis, forSize); ok {
		return sz
	}
	b := s.img.Bounds()
	return s.measureStore(axis, forSize, pictureRequest(Size{W: b.Dx(), H: b.Dy()}, axis, forSize))
}

// Arrange records the rect; the drawn fit is computed in Paint from
// the mapped device rect, the same math every image draw uses.
func (s *ScreenPick) Arrange(r render.Rect) { s.node.Arrange(r) }

// Paint draws the image scaled to fit, letterboxed inside the bounds.
func (s *ScreenPick) Paint(cv *render.Canvas) {
	b := s.img.Bounds()
	box := cv.MapBox(s.bounds)
	placedSrc, dst := render.PlaceImage(b.Dx(), b.Dy(), box.W, box.H, ImageFit, render.ImageCentered)
	if dst.Empty() {
		s.placed = screenPlacement{}
		return
	}
	src := placedSrc.Add(b.Min)
	dw, dh := dst.W, dst.H
	fit := render.Rect{X: box.X + dst.X, Y: box.Y + dst.Y, W: dw, H: dh}
	num, denom := cv.DeviceScale()
	s.placed = screenPlacement{src: src, dst: fit, num: num, denom: denom}
	if sub, ok := s.img.(interface {
		SubImage(r image.Rectangle) image.Image
	}); ok && src.Dx() == dw && src.Dy() == dh {
		cv.DrawImageDevice(sub.SubImage(src), fit.X, fit.Y)
		return
	}
	if s.scaled.RGBA == nil || s.scaledSrc != src || s.scaled.Rect.Dx() != dw || s.scaled.Rect.Dy() != dh {
		s.scaled, s.scaledSrc = render.NewStillImage(render.Resample(s.img, src, dw, dh)), src
	}
	cv.DrawImageDevice(s.scaled, fit.X, fit.Y)
}

// HitTest resolves inside the bounds.
func (s *ScreenPick) HitTest(p Point) Widget {
	if s.bounds.Contains(p.X, p.Y) {
		return s
	}
	return nil
}

// ClickAt picks the source pixel under the centre of the logical pixel
// at p, where the last Paint drew it, and hands its color to OnPick.
// Points in the letterbox clamp to the nearest edge pixel; before the
// capture is drawn nothing is under a click.
func (s *ScreenPick) ClickAt(p Point) {
	pl := s.placed
	if pl.dst.Empty() {
		return
	}
	x := pl.src.Min.X + pickAxis(p.X, pl.dst.X, pl.dst.W, pl.src.Dx(), pl.num, pl.denom)
	y := pl.src.Min.Y + pickAxis(p.Y, pl.dst.Y, pl.dst.H, pl.src.Dy(), pl.num, pl.denom)
	r, g, bl, a := s.img.At(x, y).RGBA()
	col := render.RGBA(uint8(r>>8&0xff), uint8(g>>8&0xff), uint8(bl>>8&0xff), uint8(a>>8&0xff))
	if s.OnPick != nil {
		s.OnPick(col)
	}
}

// pickAxis maps the centre of logical pixel at, on a canvas of num device
// pixels per denom logical ones, into the source span of n pixels drawn
// across the device span of size from origin, clamped to the span.
func pickAxis(at, origin, size, n, num, denom int) int {
	halves := (2*at+1)*num - 2*denom*origin
	if halves < 0 {
		return 0
	}
	return min(halves*n/(2*denom*size), n-1)
}
