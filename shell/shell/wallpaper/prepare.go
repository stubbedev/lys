package wallpaper

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"math"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/offheap"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// target is the device-pixel box a wallpaper is prepared for and the
// output's device scale (device px per logical px); the zero target is
// an output whose size is not reported yet.
type target struct {
	w, h  int
	scale float64
}

// reported is whether the output's size is known.
func (t target) reported() bool { return t.w > 0 && t.h > 0 }

// fitPolicy is how a fit lands on a monitor: placed in its box by
// place, at its natural size instead while that fits when natural is
// set, and drawn by shown when the image could not be prepared for the
// box (its size is unknown), the closest live equivalent.
type fitPolicy struct {
	place   render.ImageScale
	natural bool
	shown   widget.ImageScale
}

// fitPolicies follow GTK's ContentFit: Fill is Cover, Fit is Contain,
// Stretch is Fill, and Center is ScaleDown with the natural size in
// logical pixels.
var fitPolicies = map[wallpapermode.FitMode]fitPolicy{
	wallpapermode.FitFill:    {place: render.ImageCover, shown: widget.ImageCover},
	wallpapermode.FitFit:     {place: render.ImageFit, shown: widget.ImageFit},
	wallpapermode.FitStretch: {place: render.ImageStretch, shown: widget.ImageStretch},
	wallpapermode.FitCenter:  {place: render.ImageFit, natural: true, shown: widget.ImageScaleDown},
}

func policyOf(fit wallpapermode.FitMode) fitPolicy {
	p, ok := fitPolicies[fit]
	if !ok {
		panic("wallpaper: unknown fit mode " + string(fit))
	}
	return p
}

// plan is where a wallpaper of bounds b lands on its monitor: the
// source rect and the size it is resampled to, so the surface blits it
// 1:1 instead of rescaling a multi-megapixel source on the frame path.
// It is shown with ImageScaleDown, which draws it at its natural size
// once it fits the box; the fit's policy places it (fitPolicies).
func plan(b image.Rectangle, fit wallpapermode.FitMode, box target) (image.Rectangle, image.Point) {
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 || !box.reported() {
		return b, b.Size()
	}
	p := policyOf(fit)
	if p.natural {
		nw := int(math.Round(float64(sw) * box.scale))
		nh := int(math.Round(float64(sh) * box.scale))
		if nw <= box.w && nh <= box.h {
			return b, image.Pt(nw, nh)
		}
	}
	src, dst := render.PlaceImage(sw, sh, box.w, box.h, p.place, render.ImageCentered)
	return src.Add(b.Min), image.Pt(dst.W, dst.H)
}

// rasterize makes the raster img is shown as on a monitor of box (the
// whole image, drawn by the fit's widget policy, while the output's
// size is not reported) in mem: resampled from
// img's rows straight into it, or converted as it is when no resample
// is needed, with no image-sized copy on the Go heap.
func rasterize(mem *memory.Shared, img image.Image, fit wallpapermode.FitMode, box target) (*raster, error) {
	b := img.Bounds()
	src, size, scale := b, b.Size(), policyOf(fit).shown
	if box.reported() {
		src, size = plan(b, fit, box)
		scale = widget.ImageScaleDown
	}
	dst, pix, err := offheap.NewRGBA(mem, size.X, size.Y)
	if err != nil {
		return nil, err
	}
	if src == b && size == b.Size() {
		draw.Draw(dst, dst.Rect, img, b.Min, draw.Src)
	} else if err := render.ResampleTo(dst, img, src); err != nil {
		return nil, errors.Join(fmt.Errorf("wallpaper: resample %v to %dx%d: %w", src, size.X, size.Y, err), offheap.Free(mem, pix))
	}
	return &raster{image: render.NewStillImage(dst), scale: scale, pix: pix}, nil
}
