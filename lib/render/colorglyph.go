package render

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"math"

	"github.com/stubbedev/lys/lib/lru"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
)

// Color glyphs: COLR (v0 layers and the v1 paint graph, colr.go) and
// OT-SVG documents paint their own colors - they win over the text
// color, which reaches them only where the font asks for it (COLR's
// foreground palette entry, an SVG's currentColor). They take
// precedence over a glyph's monochrome fallback outline, and render
// into the same atlas budget as bitmap strikes, keyed by face, glyph,
// scale, subpixel pen bucket, and, for a glyph that paints it, text
// color.

// colorKind says which color source a glyph has.
type colorKind uint8

const (
	colorNone colorKind = iota + 1
	colorCOLR
	colorSVG
)

// colorSource is a glyph's color source, whether it paints the text color
// anywhere, and the rect its rendering paints within, in font units with y
// up; the rect is empty for a glyph whose color rendering has no bounds.
type colorSource struct {
	kind       colorKind
	foreground bool
	ink        Rect
}

// colorKey pins one rendered color glyph; fg is zero for a glyph that
// never paints the text color.
type colorKey struct {
	face   cacheID
	gid    font.GID
	scale  float64
	fx, fy uint8
	fg     Color
}

// colorRaster is a rendered color glyph, a still with an identity a GPU
// renderer keeps its texture by, and its origin relative to the integer
// pen.
type colorRaster struct {
	img    StillImage
	ox, oy int
}

var colorGlyphs = lru.New[colorKey, *colorRaster](glyphCacheBudget)

// colorOf memoizes which color source gid has, so the common
// monochrome glyph costs one map lookup per draw.
func (t *Typeface) colorOf(gid font.GID) colorSource {
	if k, ok := t.colors[gid]; ok {
		return k
	}
	k := colorSource{kind: colorNone}
	if g, ok := t.face.GlyphDataColor(gid); ok {
		k = colorSource{kind: colorCOLR, foreground: g.Paint != nil && colrPaintsForeground(t, g.Paint)}
		if g.Paint != nil {
			k.ink = colrInk(t, gid, g.Paint)
		}
	} else if g, ok := t.face.GlyphDataSVG(gid); ok {
		k = colorSource{kind: colorSVG, foreground: bytes.Contains(g.Source, []byte("currentColor")), ink: svgInk(t, g, gid)}
	}
	if t.colors == nil {
		t.colors = map[font.GID]colorSource{}
	}
	t.colors[gid] = k
	return k
}

// colorRasterOf is p's rendered color glyph, cached; nil when it has no
// color source (or it failed to render), leaving the monochrome paths.
func colorRasterOf(p GlyphPen, col Color) *colorRaster {
	src := p.Face.colorOf(p.GID)
	if src.kind == colorNone {
		return nil
	}
	if !src.foreground {
		col = 0
	}
	frac := GlyphPen{Face: p.Face, GID: p.GID, Scale: p.Scale, X: p.X - math.Floor(p.X), Y: p.Y - math.Floor(p.Y)}
	key := colorKey{face: p.Face.cache.id, gid: p.GID, scale: p.Scale, fx: subpixelBucket(frac.X), fy: subpixelBucket(frac.Y), fg: col}
	return colorGlyphs.Fetch(key, func() (*colorRaster, int) {
		var img *image.RGBA
		var ox, oy int
		var good bool
		if src.kind == colorCOLR {
			img, ox, oy, good = renderCOLR(frac, col)
		} else {
			img, ox, oy, good = renderSVGGlyph(frac, col)
		}
		if !good {
			return nil, negativeEntryCost
		}
		return &colorRaster{img: NewStillImage(img), ox: ox, oy: oy}, len(img.Pix)
	})
}

// bounds is the device rect r covers with its pen at (penX, penY).
func (r *colorRaster) bounds(penX, penY float64) Rect {
	b := r.img.Bounds()
	return Rect{X: int(math.Floor(penX)) + r.ox, Y: int(math.Floor(penY)) + r.oy, W: b.Dx(), H: b.Dy()}
}

// renderSVGGlyph renders gid's OT-SVG document. SVG user space has its
// origin at the glyph origin with y down; the viewBox sets the scale
// (its width spans the em), as FreeType's and HarfBuzz's SVG paths
// read it. The rendered region is the em box widened to the fallback
// outline's ink. currentColor paints in the text color. A document
// shared by several glyphs is cut down to this glyph's element and the
// definitions (svgGlyphElement).
func renderSVGGlyph(p GlyphPen, fg Color) (*image.RGBA, int, int, bool) {
	t, gid, scale, fx, fy := p.Face, p.GID, p.Scale, p.X, p.Y
	g, ok := t.face.GlyphDataSVG(gid)
	if !ok {
		return nil, 0, 0, false
	}
	src := svgGlyphElement(g.Source, gid)
	if bytes.Contains(src, []byte("currentColor")) {
		src = bytes.ReplaceAll(src, []byte("currentColor"), []byte(hexColor(fg)))
	}
	icon, err := parseSVG(src)
	if err != nil {
		return nil, 0, 0, false
	}
	k := 1.0 // font units per user unit
	if g.ViewBox.Width > 0 {
		k = t.upem / float64(g.ViewBox.Width)
	}
	base := Affine{A: scale, D: -scale, E: fx, F: fy}
	box := base.MapBounds(t.colorOf(gid).ink)
	if box.W <= 0 || box.H <= 0 || box.W > 4096 || box.H > 4096 {
		return nil, 0, 0, false
	}
	// The device box in user units: device x = fx + ux*k*scale, device
	// y = fy + uy*k*scale (user y down, like the device).
	u := k * scale
	img := rasterSVG(icon, (float64(box.X)-fx)/u, (float64(box.Y)-fy)/u, float64(box.W)/u, float64(box.H)/u, box.W, box.H)
	return img, box.X, box.Y, true
}

// svgInk is the font-unit region gid's OT-SVG document renders in: the em
// and the advance across (padded), ascender to descender, and whatever the
// fallback outline inks.
func svgInk(t *Typeface, g font.GlyphSVG, gid font.GID) Rect {
	x0, x1 := 0.0, t.upem
	y0, y1 := -0.25*t.upem, t.upem
	if ext, ok := t.face.FontHExtents(); ok {
		y0, y1 = float64(ext.Descender), float64(ext.Ascender)
	}
	x1 = math.Max(x1, float64(t.face.HorizontalAdvance(gid)))
	for _, seg := range g.Outline.Segments {
		for _, a := range seg.Args {
			x0, x1 = math.Min(x0, float64(a.X)), math.Max(x1, float64(a.X))
			y0, y1 = math.Min(y0, float64(a.Y)), math.Max(y1, float64(a.Y))
		}
	}
	pad := float64(0.1 * (x1 - x0))
	x0, x1 = x0-pad, x1+pad
	return Rect{X: int(math.Floor(x0)), Y: int(math.Floor(y0)), W: int(math.Ceil(x1-x0)) + 1, H: int(math.Ceil(y1-y0)) + 1}
}

// svgGlyphElement cuts a shared OT-SVG document down to glyph gid: the
// root element, its <defs>, and the top-level element with id
// "glyph<gid>" (the spec's addressing), byte for byte. A document
// without that element at the top level returns whole.
func svgGlyphElement(doc []byte, gid font.GID) []byte {
	want := fmt.Sprintf("glyph%d", gid)
	d := xml.NewDecoder(bytes.NewReader(doc))
	var out bytes.Buffer
	depth, found := 0, false
	var keepFrom int64 = -1
	for {
		start := d.InputOffset()
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			switch depth {
			case 1:
				out.Write(doc[:d.InputOffset()]) // through the root tag
			case 2:
				id := ""
				for _, a := range t.Attr {
					if a.Name.Local == "id" {
						id = a.Value
					}
				}
				if t.Name.Local == "defs" || id == want {
					keepFrom = start
					found = found || id == want
				}
			}
		case xml.EndElement:
			if depth == 2 && keepFrom >= 0 {
				out.Write(doc[keepFrom:d.InputOffset()])
				keepFrom = -1
			}
			depth--
		}
	}
	if !found {
		return doc
	}
	out.WriteString("</svg>")
	return out.Bytes()
}

// hexColor is c (premultiplied) as an opaque-or-alpha SVG hex color.
func hexColor(c Color) string {
	a := c.A()
	if a == 0 {
		return "#00000000"
	}
	un := func(v uint8) uint8 { return uint8(min(255, (uint32(v)*255+uint32(a)/2)/uint32(a))) }
	return fmt.Sprintf("#%02x%02x%02x%02x", un(c.R()), un(c.G()), un(c.B()), a)
}
