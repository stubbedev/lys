package raster

import (
	"image"
	"image/color"
	"math"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/third_party/onerender"
	"github.com/stubbedev/lys/lib/third_party/typesetting/harfbuzz"
	"recursiveai.org/go/onefont"
	"recursiveai.org/go/oneimage"
)

type glyphKey struct {
	face *onerender.FontFace
	g    uint16
}

// glyphOutline is a glyph's outline in font units, y up.
type glyphOutline struct {
	segs []onefont.PathSegment
}

func (r *renderer) outlineOf(f *onerender.FontFace, g uint16) *glyphOutline {
	k := glyphKey{f, g}
	if o, ok := r.glyphs[k]; ok {
		return o
	}
	if r.glyphs == nil {
		r.glyphs = map[glyphKey]*glyphOutline{}
	}
	var p onefont.Path
	o := &glyphOutline{}
	if err := f.OutlineFont().Outline(onefont.GlyphID(g), &p); err == nil {
		o.segs = append(o.segs, p.Segments...)
	}
	r.glyphs[k] = o
	return o
}

// drawRun draws a glyph run: outlines filled non-zero, or colour bitmaps where
// the face has them. A run with Blur above zero is a text shadow.
func (r *renderer) drawRun(i int, it *onerender.Item) {
	rd := r.l.RunOf(i)
	if rd.Face == nil || rd.Face.Face == nil || !(rd.Size > 0) {
		return
	}
	if tf, ok := r.lysTypeface(rd); ok {
		r.drawLysRun(i, it, rd, tf)
		return
	}
	ids, xs, ys, cls := r.l.GlyphsOf(i)
	if len(ids) == 0 {
		return
	}
	upem := float64(rd.Face.Face.UnitsPerEm())
	if upem <= 0 {
		return
	}
	s := rd.Size / upem
	c := toNRGBA(rd.Color)
	bm := r.bitmapsOf(rd.Face)
	var b oneimage.PathBuilder
	any := false
	slant := rd.SynthSlant
	for gi, g := range ids {
		if !drawnGlyph(rd.Text, cls, gi, g) {
			continue
		}
		ctl := controlGlyph(rd.Text, cls, gi)
		px, py := rd.Origin[0]+xs[gi], rd.Origin[1]+ys[gi]
		if bm != nil {
			if bg := bm.glyph(r, g); bg != nil {
				r.drawBitmapGlyph(bg, px, py, rd.Size, rd.SynthSlant)
				continue
			}
		}
		if rd.Blur == 0 && rd.Face != nil {
			if layers := rd.Face.ColorLayers(g); layers != nil {
				r.drawColorGlyph(rd, layers, px, py, s, it.Rect)
				continue
			}
		}
		o := r.outlineOf(rd.Face, g)
		if len(o.segs) == 0 {
			if ctl {
				// The face has no shape for it (a blank glyph, or none): draw
				// a plain hollow box so the character still shows.
				hollowBox(&b, px, py, rd.Size)
				any = true
			}
			continue
		}
		any = true
		// A face synthesised as italic leans right about the baseline: the
		// point at height y moves right by slant*y.
		pt := func(q onefont.Point) (float64, float64) {
			return px + float64((float64(q.X)+float64(slant*float64(q.Y)))*s), py - float64(float64(q.Y)*s)
		}
		for _, sg := range o.segs {
			p := sg.Pts
			switch sg.Kind {
			case onefont.PathMove:
				b.MoveTo(pt(p[0]))
			case onefont.PathLine:
				b.LineTo(pt(p[0]))
			case onefont.PathQuad:
				x1, y1 := pt(p[0])
				x2, y2 := pt(p[1])
				b.QuadTo(x1, y1, x2, y2)
			case onefont.PathCubic:
				x1, y1 := pt(p[0])
				x2, y2 := pt(p[1])
				x3, y3 := pt(p[2])
				b.CubicTo(x1, y1, x2, y2, x3, y3)
			case onefont.PathClose:
				b.Close()
			}
		}
	}
	if !any || c.A == 0 {
		return
	}
	path, err := b.Path()
	if err != nil {
		return
	}
	if rd.SynthBold {
		path = embolden(path, rd.Size)
	}
	if rd.Blur > 0 {
		r.blurredPath(path, it.Rect, rd.Blur, c)
		return
	}
	r.fill(path, onerender.FillNonZero, oneimage.SolidBrush(c), it.Rect, nil)
}

// blurredPath draws a shape blurred by a Gaussian of deviation blur/2 CSS px.
func (r *renderer) blurredPath(p oneimage.Path, bounds onerender.Rect, blur float64, c color.NRGBA) {
	sx, sy := r.scales()
	sigx, sigy := blur/2*sx, blur/2*sy
	mx, my := int(math.Ceil(3*sigx))+1, int(math.Ceil(3*sigy))+1
	vis := r.st.clip.rect.Intersect(r.cur.rect())
	painted := vis.Intersect(inflate(r.localBounds(bounds), 0))
	if painted.Empty() {
		return
	}
	reg := image.Rect(painted.Min.X-mx, painted.Min.Y-my, painted.Max.X+mx, painted.Max.Y+my)
	if reg.Dx()*reg.Dy() > r.maxLive {
		r.fail(errLayer)
		return
	}
	plane := r.coverage(p, onerender.FillNonZero, reg)
	blurPlane(plane, reg.Dx(), reg.Dy(), 1, sigx, sigy, false)
	r.paintMask(plane, reg, c)
}

// embolden fattens the outlines of a glyph run set in a face synthesised as
// bold: every outline grows evenly all round, by a total of a twenty-fourth of
// the font size at 9px and below, shrinking to a thirty-second at 36px and
// above (calibrated against Chrome's output).
func embolden(p oneimage.Path, size float64) oneimage.Path {
	g, err := p.Offset(boldGrowth(size)/2, oneimage.JoinMiter)
	if err != nil {
		return p
	}
	return g
}

// boldGrowth is the total a synthesised bold adds to the width of a stroke at
// a font size.
func boldGrowth(size float64) float64 {
	t := math.Min(1, math.Max(0, (size-9)/27))
	return size * (1.0/24 + float64(t*(1.0/32-1.0/24)))
}

// controlGlyph reports whether glyph gi of a run stands for a control
// character, which is drawn with the face's missing-glyph shape so that it
// stays visible (CSS Text 3 section 4.1.3 asks for control characters other
// than segment breaks, tabs and spaces to be rendered), as is U+FFFD. Other
// missing glyphs draw the face's shape for them alone (drawnGlyph).
func controlGlyph(text string, cls []int32, gi int) bool {
	r, ok := glyphRune(text, cls, gi)
	return ok && (r < 0x20 && !shifts(r) || r >= 0x7f && r < 0xa0 || r == utf8.RuneError)
}

// drawnGlyph reports whether g, glyph gi of a run, is drawn: every glyph
// the face has, and its missing-glyph shape for a character that shows. A
// tab, a line break, a space and a default ignorable character the face
// lacks show as nothing (CSS Text 3 section 4.2, UAX 44).
func drawnGlyph(text string, cls []int32, gi int, g uint16) bool {
	if g != 0 {
		return true
	}
	r, ok := glyphRune(text, cls, gi)
	return !ok || !shifts(r) && !unicode.Is(unicode.Z, r) && !harfbuzz.IsDefaultIgnorable(r)
}

// shifts reports whether r only moves what follows it: a tab or a break.
func shifts(r rune) bool { return r == '\t' || r == '\n' || r == '\f' || r == '\r' }

// glyphRune is the first character of the cluster glyph gi of a run stands
// for.
func glyphRune(text string, cls []int32, gi int) (rune, bool) {
	if gi >= len(cls) || cls[gi] < 0 || int(cls[gi]) >= len(text) {
		return 0, false
	}
	r, _ := utf8.DecodeRuneInString(text[cls[gi]:])
	return r, true
}

// hollowBox adds a box outline of about half an em wide and seven tenths of
// an em high, standing on the baseline at (x, y); the inner edge runs the
// other way round so that a non-zero fill leaves it hollow.
func hollowBox(b *oneimage.PathBuilder, x, y, size float64) {
	x0, x1, top := x+float64(0.06*size), x+float64(0.44*size), y-float64(0.7*size)
	t := float64(0.05 * size)
	b.MoveTo(x0, y)
	b.LineTo(x0, top)
	b.LineTo(x1, top)
	b.LineTo(x1, y)
	b.Close()
	b.MoveTo(x0+t, y-t)
	b.LineTo(x1-t, y-t)
	b.LineTo(x1-t, top+t)
	b.LineTo(x0+t, top+t)
	b.Close()
}
