// Package raster draws an onerender display list into pixels on the CPU.
//
// It turns the retained list a [onerender.Page] paints into an [image.NRGBA]
// without any layout, style or font knowledge of its own: shapes, gradients,
// borders, shadows, glyph runs, images, SVG, clips, transforms, opacity and
// blend groups, filters, masks and backdrop filters all come from the items.
// Path filling, gradients and compositing go through oneimage. Glyphs are
// drawn as lys draws the text of its widgets, through lib/render's typeface of
// the face the list refers to: hinted, on quarter pixel pens, from its glyph
// cache; a run lys has no drawing for (a blurred shadow, a transform beyond a
// scale and a move, a slant other than an italic's, a palette of
// font-palette) is filled from the face's outlines.
//
// # Coordinates and pixels
//
// The list is in CSS px; the rasterizer multiplies by [Options.DevicePixelRatio]
// and draws exactly what the list says: it snaps nothing, because the painter
// has already put every box edge on the device pixel grid. Edges that do not
// fall on the grid are anti-aliased by exact area coverage. Blending happens on
// encoded sRGB values, and the result is straight (non-premultiplied) alpha
// with rows from the top. The same list, options and images give the same
// bytes on every platform.
//
// # Entry points
//
//   - [Render] makes a new image;
//   - [Draw] paints onto an image you already have;
//   - [DrawRegion] redraws one rectangle of an image, and gives there the
//     pixels a full render gives;
//   - [EncodePNG] writes an image as a PNG file.
//
// The package draws display lists and nothing else: it reads no HTML and
// links no fonts. The one-call render of HTML and CSS is in
// [recursiveai.org/go/onerender/render].
//
// # Concurrency
//
// Render, Draw and DrawRegion never change the list. Calls may run at the
// same time on different surfaces from lists whose glyph runs share no font
// set, and give the bytes a serial call gives: a lib/render typeface is not
// safe for concurrent use. The list must not be changed or
// cleared during a call, and a surface must not be shared between calls. The
// [Options.Images] source must be safe for concurrent use for that to hold:
// a [*onerender.Page] is not, because it decodes an image on first use, so a
// host that draws tiles in parallel from a page's list first calls
// ImagePixels for each handle, or supplies its own source. Options values are
// copied on entry.
//
// # Untrusted input
//
// Lists, images and options are untrusted. A surface is at most
// [MaxDimension] pixels wide or high and [MaxPixels] pixels in all; live
// layers (groups, filters, masks) are bounded by [Options.MaxLayerPixels].
// Errors wrap [ErrLimit] or [ErrList]; no input panics ([ErrInternal] reports
// a recovered bug).
package raster

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"

	"github.com/stubbedev/lys/lib/third_party/onerender"
	"recursiveai.org/go/oneimage"
)

// Limits of one rendering.
const (
	// MaxDimension is the largest width or height of a surface in device
	// pixels.
	MaxDimension = 16384
	// MaxPixels is the most pixels a surface may have.
	MaxPixels = 64 << 20
	// DefaultMaxLayerPixels is the default for [Options.MaxLayerPixels]: the
	// pixels of all layers open at once (groups, filters and masks).
	DefaultMaxLayerPixels = 128 << 20
	// MaxLayerDepth is how many layers may be open at once.
	MaxLayerDepth = 32
)

// Errors of the package; every error returned wraps one of them, or is the
// context's error when the caller cancelled.
var (
	// ErrLimit means a size or layer limit stopped the rendering. It is
	// [onerender.ErrLimit], the one value every limit error of the module
	// matches.
	ErrLimit = onerender.ErrLimit
	// ErrList means the display list cannot be drawn: it has an open scope,
	// or needs a newer format than this package reads.
	ErrList = errors.New("raster: display list cannot be drawn")
	// ErrInternal means the rasterizer failed on a list it should have
	// drawn: a bug in this package, not a bad input. The picture is
	// unusable; please report the list that caused it.
	ErrInternal = errors.New("raster: internal error")
)

// PixelSource gives the rasterizer the pixels behind the [onerender.ImageHandle]s
// of a list. A [*onerender.Page] is one. It answers for handles, as opposed to
// the address-based hook [onerender.Options].ImageSource that a page asks while
// it loads a document.
//
// A source may also implement [SVGSource] to have SVG images drawn at the
// size they are shown.
type PixelSource interface {
	// ImagePixels returns straight-alpha RGBA, four bytes per pixel, rows top
	// to bottom. ok is false when the handle has no decodable pixels.
	ImagePixels(h onerender.ImageHandle) (w, hgt int, rgba []byte, ok bool)
}

// PictureDrawer is a [PixelSource] that has the pixels of some of its images,
// those of an [onerender.PictureSource], for the size they are drawn at.
type PictureDrawer interface {
	PixelSource
	// PictureToDraw is the picture an image item shows w by h device pixels
	// large, its pixels nil while there are none; false for an image that
	// ImagePixels or ImageSVG has.
	PictureToDraw(d *onerender.ImageData, w, h float64) (onerender.DrawnPicture, bool)
}

// SVGSource is a [PixelSource] that can also hand out SVG documents.
type SVGSource interface {
	PixelSource
	// ImageSVG returns the markup of an image that is an SVG document.
	ImageSVG(h onerender.ImageHandle) (markup []byte, ok bool)
}

// SVGFontSource is a [PixelSource] that can give the font files inline SVG
// text is drawn with; a [*onerender.Page] does. A source without it draws SVG
// shapes only: text in an SVG has no font to use.
type SVGFontSource interface {
	// SVGFonts returns font files, the preferred first.
	SVGFonts() [][]byte
}

// EncodePNG writes any image to w as a PNG file through oneimage. It is a
// convenience for programs that do not import oneimage and has no options;
// see oneimage.EncodePNG to set compression.
func EncodePNG(w io.Writer, img image.Image) error {
	return oneimage.EncodePNG(w, img, nil)
}

// Options configure a rendering. They are passed by value and the zero value
// is the default: scale 1 on opaque white without images.
type Options struct {
	// DevicePixelRatio is device pixels per CSS px (default 1).
	DevicePixelRatio float64
	// Background is what the surface is cleared to before drawing (default
	// opaque white). Use color.Transparent for a transparent surface.
	Background color.Color
	// Images supplies the pixels behind image items; nil draws no images.
	Images PixelSource
	// Reduced, when set, keeps the pictures of a [PictureDrawer] that were
	// averaged down from one drawing to the next. It belongs to one drawing
	// at a time.
	Reduced *Reductions
	// MaxLayerPixels bounds the pixels of all open layers (default
	// [DefaultMaxLayerPixels]).
	MaxLayerPixels int
	// Diagnose, when set, hears about content the rasterizer could not draw
	// and skipped: an inline SVG document that does not parse or render. It
	// is called once per such item size, from the rendering goroutine, and
	// never changes the pixels.
	Diagnose func(onerender.Diagnostic)
}

// Size returns the width and height in device pixels of a surface for a
// viewport of w by h CSS px: each is ceil(w*DevicePixelRatio), the size
// [render.HTML] gives its image. A negative or NaN dimension gives 0, and a
// result past [MaxDimension] is clamped to MaxDimension+1, so that
// [Render] answers it with [ErrLimit] and nothing overflows.
func (o Options) Size(w, h float64) (int, int) {
	dpr := o.dpr()
	px := func(v float64) int {
		v = math.Ceil(float64(v * dpr))
		if !(v > 0) {
			return 0
		}
		if v > MaxDimension {
			return MaxDimension + 1
		}
		return int(v)
	}
	return px(w), px(h)
}

func (o *Options) dpr() float64 {
	if o == nil || !(o.DevicePixelRatio > 0) || math.IsInf(o.DevicePixelRatio, 0) {
		return 1
	}
	return o.DevicePixelRatio
}

func (o *Options) background() color.NRGBA {
	if o == nil || o.Background == nil {
		return color.NRGBA{255, 255, 255, 255}
	}
	return color.NRGBAModel.Convert(o.Background).(color.NRGBA)
}

func (o *Options) maxLayer() int {
	if o == nil || o.MaxLayerPixels <= 0 {
		return DefaultMaxLayerPixels
	}
	return o.MaxLayerPixels
}

func checkSize(w, h int) error {
	if w < 1 || h < 1 {
		return fmt.Errorf("%w: surface %dx%d is empty", ErrLimit, w, h)
	}
	if w > MaxDimension || h > MaxDimension || int64(w)*int64(h) > MaxPixels {
		return fmt.Errorf("%w: surface %dx%d is past %d px a side or %d pixels", ErrLimit, w, h, MaxDimension, MaxPixels)
	}
	return nil
}

// Render draws l onto a new width by height image (device pixels) cleared to
// the background. The zero Options draws at the defaults. A list with an open scope is
// refused with [ErrList].
func Render(l *onerender.DisplayList, width, height int, opts Options) (*image.NRGBA, error) {
	return RenderContext(context.Background(), l, width, height, opts)
}

// RenderContext is [Render] that stops when ctx is done and returns the
// context's error with no image. The context is checked every few dozen items,
// so a huge list or a large filter stops soon after the cancel. A nil ctx
// never cancels.
func RenderContext(ctx context.Context, l *onerender.DisplayList, width, height int, opts Options) (*image.NRGBA, error) {
	if err := checkSize(width, height); err != nil {
		return nil, err
	}
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	bg := opts.background()
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = bg.R, bg.G, bg.B, bg.A
	}
	if err := drawList(ctx, img, img.Bounds(), l, &opts); err != nil {
		return nil, err
	}
	return img, nil
}

// Draw paints l over the pixels dst already holds, which stay where the list
// paints nothing. dst must start at (0, 0), or the error matches
// [onerender.ErrInvalidArgument]; so does a nil dst.
//
// An [*image.NRGBA] is drawn in place. Any other draw.Image (an
// [*image.RGBA] from a window system, a pooled buffer, a paletted image) goes
// through a temporary NRGBA copy of the surface that is written back with
// [draw.Src], which costs a copy of the surface each way; premultiplied and
// paletted surfaces round the colours they cannot hold.
func Draw(dst draw.Image, l *onerender.DisplayList, opts Options) error {
	return DrawContext(context.Background(), dst, l, opts)
}

// DrawContext is [Draw] that stops when ctx is done and returns the context's
// error; dst then holds a partly drawn picture. A nil ctx never cancels.
func DrawContext(ctx context.Context, dst draw.Image, l *onerender.DisplayList, opts Options) error {
	return drawOnto(ctx, dst, nil, l, &opts)
}

// drawOnto is the shared body of Draw and DrawRegion; region is nil for the
// whole surface.
func drawOnto(ctx context.Context, dst draw.Image, region *image.Rectangle, l *onerender.DisplayList, opts *Options) error {
	if dst == nil {
		return fmt.Errorf("%w: no surface", onerender.ErrInvalidArgument)
	}
	if n, ok := dst.(*image.NRGBA); ok {
		if n == nil {
			return fmt.Errorf("%w: no surface", onerender.ErrInvalidArgument)
		}
		return drawNRGBA(ctx, n, region, l, opts)
	}
	b := dst.Bounds()
	if b.Min != (image.Point{}) {
		return fmt.Errorf("%w: the surface must start at (0, 0), not %v", onerender.ErrInvalidArgument, b.Min)
	}
	if err := checkSize(b.Dx(), b.Dy()); err != nil {
		return err
	}
	tmp := image.NewNRGBA(b)
	draw.Draw(tmp, b, dst, b.Min, draw.Src)
	if err := drawNRGBA(ctx, tmp, region, l, opts); err != nil {
		return err
	}
	view := b
	if region != nil {
		view = region.Intersect(b)
	}
	if !view.Empty() {
		draw.Draw(dst, view, tmp, view.Min, draw.Src)
	}
	return nil
}

func drawNRGBA(ctx context.Context, dst *image.NRGBA, region *image.Rectangle, l *onerender.DisplayList, opts *Options) error {
	if dst.Rect.Min != (image.Point{}) {
		return fmt.Errorf("%w: the surface must start at (0, 0), not %v", onerender.ErrInvalidArgument, dst.Rect.Min)
	}
	if err := checkSize(dst.Rect.Dx(), dst.Rect.Dy()); err != nil {
		return err
	}
	if region == nil {
		return drawList(ctx, dst, dst.Bounds(), l, opts)
	}
	view := region.Intersect(dst.Bounds())
	if view.Empty() {
		return nil
	}
	bg := opts.background()
	for y := view.Min.Y; y < view.Max.Y; y++ {
		o := dst.PixOffset(view.Min.X, y)
		for x := view.Min.X; x < view.Max.X; x++ {
			dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = bg.R, bg.G, bg.B, bg.A
			o += 4
		}
	}
	return drawList(ctx, dst, view, l, opts)
}

// DrawRegion clears the part of dst inside region (device pixels, clamped to
// the image) to the background and draws every item that touches it, clipped
// to it. The pixels of the region equal those of a full [Render]; the rest of
// dst is untouched. It is how a host redraws damage. The surface rules are
// those of [Draw].
func DrawRegion(dst draw.Image, region image.Rectangle, l *onerender.DisplayList, opts Options) error {
	return DrawRegionContext(context.Background(), dst, region, l, opts)
}

// DrawRegionContext is [DrawRegion] that stops when ctx is done and returns
// the context's error; the region then holds a partly drawn picture. A nil ctx
// never cancels.
func DrawRegionContext(ctx context.Context, dst draw.Image, region image.Rectangle, l *onerender.DisplayList, opts Options) error {
	return drawOnto(ctx, dst, &region, l, &opts)
}
