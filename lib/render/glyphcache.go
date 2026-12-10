package render

// The glyph atlas: a process-wide cache of rasterized glyphs, keyed by
// (face, scale, glyph ID, subpixel bucket). Without it every Draw
// re-traces every outline through the rasterizer - a repainted label
// re-rasterizes its whole alphabet per frame - and every embedded
// bitmap strike re-scales through CatmullRom. Rasters are stored as
// 8bpp coverage masks and tinted at blit time, so one cached mask
// serves every text color; blits go through Canvas.blend like every
// other primitive, keeping the PushAlpha and premultiplied discipline
// by construction.

import (
	"image"
	"math"
	"slices"
	"sync"

	"golang.org/x/image/draw"

	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/lru"
	"github.com/stubbedev/lys/lib/render/internal/autofit"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	ot "github.com/stubbedev/lys/lib/third_party/typesetting/font/opentype"
	"github.com/stubbedev/lys/lib/third_party/vector"
)

// glyphKey pins one rasterized outline. scale is the device pixels per
// font unit the glyph rasterized at (the product of logical size and
// device scale); fx, fy are the quarter-pixel buckets of the fractional
// pen offset the mask was rendered with. A strike bitmap's pixels are a
// pure function of (face, glyph, scaled size) - the strike choice is
// itself a function of the face and glyph - so the bitmap cache keys on
// those three.
type glyphKey struct {
	face  cacheID
	scale float64
	gid   font.GID
	fx    uint8
	fy    uint8
}

type bitmapKey struct {
	face cacheID
	gid  font.GID
	w, h int
}

// GlyphMask is one cached 8bpp coverage mask, immutable once made: a
// GPU renderer keys its atlas by its ID. ox, oy locate the mask's origin
// relative to the glyph's integer pen position: the blit's target
// pixel is (penX + ox, penY + oy).
type GlyphMask struct {
	identity
	glyphCoverage
}

// glyphCoverage is an 8bpp mask, w bytes per row, and its origin off the
// integer pen.
type glyphCoverage struct {
	mask   []uint8
	w, h   int
	ox, oy int
}

// Pix is the mask's coverage, Size's width bytes per row.
func (g *GlyphMask) Pix() []uint8 { return g.mask }

// Size is the mask's size in device pixels.
func (g *GlyphMask) Size() (w, h int) { return g.w, g.h }

// GlyphRaster is the raster a glyph draws from at its pen, resolved
// when it is recorded, and the device point its top-left lands on: a
// coverage mask the text color tints (an outline, a black-and-white
// bitmap strike), or a color raster (COLR, OT-SVG, a color bitmap
// strike) that paints its own colors; neither for a blank glyph.
type GlyphRaster struct {
	mask  *GlyphMask
	color StillImage
	x, y  int32
}

// placed is r with its top-left at the device point at.
func (r GlyphRaster) placed(at Rect) GlyphRaster {
	r.x, r.y = intconv.Must[int32](at.X), intconv.Must[int32](at.Y)
	return r
}

// outlineGlyphRaster is the outline mask g with its pen at (penX, penY).
func outlineGlyphRaster(g *GlyphMask, penX, penY float64) GlyphRaster {
	return GlyphRaster{mask: g}.placed(g.bounds(penX, penY))
}

// GlyphRasterOf is what gid draws from with its pen at (penX, penY) in
// col: its color rendering when it has one, else its outline's coverage,
// else its bitmap strike.
func GlyphRasterOf(t *Typeface, gid font.GID, scale, penX, penY float64, col Color) GlyphRaster {
	if r := colorRasterOf(t, gid, scale, penX, penY, col); r != nil {
		return GlyphRaster{color: r.img}.placed(r.bounds(penX, penY))
	}
	if g, ok := cachedOutlineRaster(t, gid, scale, penX, penY); ok {
		return outlineGlyphRaster(g, penX, penY)
	}
	if r, ok := bitmapStrikeRaster(t, gid, scale, penX, penY); ok {
		return r
	}
	return GlyphRaster{}
}

// at is the device rect a w x h raster covers from r's top-left.
func (r GlyphRaster) at(w, h int) Rect { return Rect{X: int(r.x), Y: int(r.y), W: w, H: h} }

// Mask is the coverage the text color is tinted through and the device
// rect it covers; false for a glyph without one.
func (r GlyphRaster) Mask() (*GlyphMask, Rect, bool) {
	if r.mask == nil {
		return nil, Rect{}, false
	}
	return r.mask, r.at(r.mask.w, r.mask.h), true
}

// Color is the raster that paints its own colors and the device rect it
// covers; false for a glyph without one.
func (r GlyphRaster) Color() (StillImage, Rect, bool) {
	if r.color.RGBA == nil {
		return StillImage{}, Rect{}, false
	}
	b := r.color.Rect
	return r.color, r.at(b.Dx(), b.Dy()), true
}

// bounds is the device rect r covers; false for a glyph without a
// raster.
func (r GlyphRaster) bounds() (Rect, bool) {
	if _, at, ok := r.Mask(); ok {
		return at, true
	}
	_, at, ok := r.Color()
	return at, ok
}

// bounds is the device rect the raster covers with its pen at
// (penX, penY): the integer pen plus the raster's origin offset.
func (g *GlyphMask) bounds(penX, penY float64) Rect {
	return Rect{X: int(math.Floor(penX)) + g.ox, Y: int(math.Floor(penY)) + g.oy, W: g.w, H: g.h}
}

var (
	glyphs = lru.New[glyphKey, *GlyphMask](glyphCacheBudget)
	// bitmapStrikes caches embedded bitmap strikes scaled to device
	// size, unplaced: the color-emoji PNGs as color rasters, the
	// black-and-white strikes as coverage masks. The scale is the
	// expensive half (CatmullRom over a PNG-sized source).
	bitmapStrikes = lru.New[bitmapKey, GlyphRaster](glyphCacheBudget)
)

// subpixelBucket quantizes the fractional part of a pen coordinate:
// four buckets in [0,1).
func subpixelBucket(frac float64) uint8 {
	b := int(frac * subpixelBuckets)
	if b >= subpixelBuckets {
		b = subpixelBuckets - 1
	}
	return uint8(b)
}

func penBucket(pen float64) uint8 { return subpixelBucket(pen - math.Floor(pen)) }

// bucketOffset is the fractional pen offset a bucket's mask is
// rasterized at: the bucket's lower edge. The mask is a pure function
// of its key, so a cached glyph looks the same whichever pen in the
// bucket happened to fill it first.
func bucketOffset(b uint8) float64 { return float64(b) / subpixelBuckets }

// cachedOutlineRaster returns the atlas entry for the outline glyph,
// rasterizing it into the cache on a miss. ok is false when the face
// has no outline segments for gid (a space, or a bitmap-only glyph);
// that negative is cached too, so blank glyphs stop re-parsing their
// empty outlines per draw.
func cachedOutlineRaster(t *Typeface, gid font.GID, scale, penX, penY float64) (*GlyphMask, bool) {
	key := glyphKey{
		face:  t.cache.id,
		scale: scale,
		gid:   gid,
		fx:    penBucket(penX),
		fy:    penBucket(penY),
	}
	g := glyphs.Fetch(key, func() (*GlyphMask, int) { return rasterOutline(t, gid, scale, key) })
	return g, g != nil
}

func rasterOutline(t *Typeface, gid font.GID, scale float64, key glyphKey) (*GlyphMask, int) {
	sc := takeGlyphScratch()
	defer glyphScratches.Put(sc)
	if !sc.loadOutline(t.face, gid) {
		return nil, negativeEntryCost
	}
	outline := sc.outline
	m := Affine{A: scale, C: scale * t.slant, D: -scale, E: bucketOffset(key.fx), F: bucketOffset(key.fy)}
	var hintedX, isHinted bool
	sc.hinted, hintedX, isHinted = t.hints.autofit(t.face).Hint(sc.hinted[:0], uint32(gid), outline, int64(math.Round(scale*t.upem*64)))
	hinted := sc.hinted
	c := sc.raster(devicePoint{m.E, m.F}, func(path pathBuilder) {
		outlinePath(outline, func(i int) devicePoint {
			p := outline.Points[i]
			if !isHinted {
				x, y := m.Apply(float64(p.X), float64(p.Y))
				return devicePoint{x, y}
			}
			y := m.F - float64(float64(hinted[i].Y)/64)
			if hintedX {
				return devicePoint{float64(float64(hinted[i].X)/64) + float64(t.slant*(m.F-y)) + m.E, y}
			}
			x, _ := m.Apply(float64(p.X), (m.F-y)/scale)
			return devicePoint{x, y}
		}, path)
	})
	c.mask = slices.Clone(c.mask)
	return &GlyphMask{glyphCoverage: c}, len(c.mask)
}

// rasterXform is outline's coverage under m, in sc's buffer until its
// next raster.
func (sc *glyphScratch) rasterXform(outline font.GlyphOutline, m Affine) glyphCoverage {
	place := func(p ot.SegmentPoint) devicePoint {
		x, y := m.Apply(float64(p.X), float64(p.Y))
		return devicePoint{x, y}
	}
	return sc.raster(place(ot.SegmentPoint{}), func(path pathBuilder) {
		for _, seg := range outline.Segments {
			args := seg.ArgsSlice()
			switch seg.Op {
			case ot.SegmentOpMoveTo:
				path.moveTo(place(args[0]))
			case ot.SegmentOpLineTo:
				path.lineTo(place(args[0]))
			case ot.SegmentOpQuadTo:
				path.quadTo(place(args[0]), place(args[1]))
			case ot.SegmentOpCubeTo:
				path.cubeTo(place(args[0]), place(args[1]), place(args[2]))
			}
		}
	})
}

type recordedPath struct {
	ops []ot.SegmentOp
	pts []devicePoint
}

func (r *recordedPath) moveTo(p devicePoint) {
	r.ops, r.pts = append(r.ops, ot.SegmentOpMoveTo), append(r.pts, p)
}

func (r *recordedPath) lineTo(p devicePoint) {
	r.ops, r.pts = append(r.ops, ot.SegmentOpLineTo), append(r.pts, p)
}

func (r *recordedPath) quadTo(c, p devicePoint) {
	r.ops, r.pts = append(r.ops, ot.SegmentOpQuadTo), append(r.pts, c, p)
}

func (r *recordedPath) cubeTo(c1, c2, p devicePoint) {
	r.ops, r.pts = append(r.ops, ot.SegmentOpCubeTo), append(r.pts, c1, c2, p)
}

type glyphScratch struct {
	contours []font.ContourPoint
	outline  autofit.Outline
	hinted   []autofit.Point
	path     recordedPath
	z        vector.Rasterizer
	mask     image.Alpha
}

var glyphScratches sync.Pool

func takeGlyphScratch() *glyphScratch {
	if sc, ok := glyphScratches.Get().(*glyphScratch); ok {
		return sc
	}
	return &glyphScratch{}
}

// raster is the coverage trace draws, in sc's buffer until its next
// raster.
func (sc *glyphScratch) raster(origin devicePoint, trace func(pathBuilder)) glyphCoverage {
	sc.path.ops, sc.path.pts = sc.path.ops[:0], sc.path.pts[:0]
	trace(&sc.path)
	minX, minY, maxX, maxY := origin.x, origin.y, origin.x, origin.y
	for _, p := range sc.path.pts {
		minX, minY = math.Min(minX, p.x), math.Min(minY, p.y)
		maxX, maxY = math.Max(maxX, p.x), math.Max(maxY, p.y)
	}
	ox := int(math.Floor(minX)) - 1
	oy := int(math.Floor(minY)) - 1
	w := int(math.Ceil(maxX)) + 1 - ox
	h := int(math.Ceil(maxY)) + 1 - oy
	if w <= 0 || h <= 0 {
		return glyphCoverage{}
	}
	z := &sc.z
	z.Reset(w, h)
	pts := sc.path.pts
	next := func() (float32, float32) {
		p := pts[0]
		pts = pts[1:]
		return float32(p.x) - float32(ox), float32(p.y) - float32(oy)
	}
	for _, op := range sc.path.ops {
		switch op {
		case ot.SegmentOpMoveTo:
			z.MoveTo(next())
		case ot.SegmentOpLineTo:
			z.LineTo(next())
		case ot.SegmentOpQuadTo:
			cx, cy := next()
			ex, ey := next()
			z.QuadTo(cx, cy, ex, ey)
		case ot.SegmentOpCubeTo:
			c1x, c1y := next()
			c2x, c2y := next()
			ex, ey := next()
			z.CubeTo(c1x, c1y, c2x, c2y, ex, ey)
		}
	}
	pix := slices.Grow(sc.mask.Pix[:0], w*h)[:w*h]
	clear(pix)
	sc.mask = image.Alpha{Pix: pix, Stride: w, Rect: image.Rect(0, 0, w, h)}
	z.DrawOp = draw.Src
	z.Draw(&sc.mask, sc.mask.Rect, image.Opaque, image.Point{})
	return glyphCoverage{mask: pix, w: w, h: h, ox: ox, oy: oy}
}

// cachedBitmapStrike is gid's embedded bitmap strike scaled to the
// device size w x h, unplaced: a coverage mask for a black-and-white
// strike (mono), else a color raster; decoded and scaled on a miss,
// false when the strike's data does not decode. The cache stores only
// the scaled result: the PNG-sized source is decoded for the scale and
// dropped.
func cachedBitmapStrike(t *Typeface, gid font.GID, w, h int, mono bool) (GlyphRaster, bool) {
	r := bitmapStrikes.Fetch(bitmapKey{face: t.cache.id, gid: gid, w: w, h: h}, func() (GlyphRaster, int) {
		src := bitmapPixels(t.face, gid)
		if src == nil {
			return GlyphRaster{}, negativeEntryCost
		}
		scaled := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.CatmullRom.Scale(scaled, scaled.Bounds(), src, src.Bounds(), draw.Over, nil)
		if !mono {
			return GlyphRaster{color: NewStillImage(scaled)}, len(scaled.Pix)
		}
		mask := make([]uint8, w*h)
		for i := range mask {
			mask[i] = scaled.Pix[i*4+3]
		}
		return GlyphRaster{mask: &GlyphMask{mask: mask, w: w, h: h}}, len(mask)
	})
	_, ok := r.bounds()
	return r, ok
}
