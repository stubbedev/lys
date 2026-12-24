package raster

import (
	"image"
	"math"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/onerender"
	"github.com/stubbedev/lys/lib/third_party/typesetting/font"
	"recursiveai.org/go/oneimage"
)

func (r *renderer) lysTypeface(rd *onerender.RunData) (*render.Typeface, bool) {
	m := r.devM()
	if rd.Blur != 0 || rd.Face.Repaletted() || r.st.pr != nil || m[1] != 0 || m[2] != 0 || m[0] != m[3] || !(m[0] > 0) {
		return nil, false
	}
	if rd.SynthSlant != 0 && rd.SynthSlant != render.SyntheticSlant {
		return nil, false
	}
	tf, err := rd.Face.Typeface()
	if err != nil {
		if r.opt.Diagnose != nil {
			r.opt.Diagnose(onerender.Diagnostic{Kind: onerender.DiagUnsupported, Message: "glyphs drawn from outlines: " + err.Error()})
		}
		return nil, false
	}
	if rd.SynthSlant != 0 {
		tf = tf.Oblique()
	}
	return tf, true
}

func (r *renderer) drawLysRun(i int, it *onerender.Item, rd *onerender.RunData, tf *render.Typeface) {
	c := toNRGBA(rd.Color)
	if c.A == 0 {
		return
	}
	col := render.RGBA(c.R, c.G, c.B, c.A)
	ids, xs, ys, cls := r.l.GlyphsOf(i)
	m := r.devM()
	scale := float64(rd.Size*m[0]) / float64(rd.Face.Face.UnitsPerEm())
	t := r.glyphTarget(it.Rect)
	if t.box.Empty() {
		return
	}
	bold := 0
	if rd.SynthBold {
		bold = max(1, int(math.Round(boldGrowth(rd.Size)*m[0])))
	}
	for gi, g := range ids {
		if !drawnGlyph(rd.Text, cls, gi, g) {
			continue
		}
		px, py := rd.Origin[0]+xs[gi], rd.Origin[1]
		if ys != nil {
			py += ys[gi]
		}
		pen := render.GlyphPen{Face: tf, GID: font.GID(g), Scale: scale, X: float64(px*m[0]) + m[4], Y: math.Round(float64(py*m[3]) + m[5])}
		raster := render.GlyphRasterOf(pen, col)
		if mask, at, ok := raster.Mask(); ok {
			w, _ := mask.Size()
			t.coverage(mask.Pix(), w, at, col, bold)
			continue
		}
		if img, at, ok := raster.Color(); ok {
			t.colors(img.RGBA, at)
		}
	}
}

type glyphTarget struct {
	pm   *oneimage.Pixmap
	box  image.Rectangle
	clip []float32
}

func (r *renderer) glyphTarget(bounds onerender.Rect) glyphTarget {
	origin := image.Pt(r.cur.x0, r.cur.y0)
	box := r.localBounds(bounds).Intersect(r.st.clip.rect).Intersect(r.cur.rect()).Sub(origin)
	t := glyphTarget{pm: r.cur.pm, box: box}
	if r.st.clip.path == nil || box.Empty() {
		return t
	}
	pm := oneimage.NewPixmap(image.Rect(0, 0, box.Dx(), box.Dy()), oneimage.GrayF32)
	if err := pm.FillPath(oneimage.SolidBrush(opaqueWhite), r.localClipPath().Translate(float64(-box.Min.X), float64(-box.Min.Y))); err != nil {
		r.fail(err)
		return glyphTarget{}
	}
	t.clip = pm.PixF
	return t
}

func (t *glyphTarget) cover(m uint8, x, y int) uint8 {
	if t.clip == nil {
		return m
	}
	k := t.clip[(y-t.box.Min.Y)*t.box.Dx()+x-t.box.Min.X]
	return uint8(math.Round(float64(float32(m) * k)))
}

func (t *glyphTarget) blend(x, y int, src render.Color) {
	o := y*t.pm.Stride + x*4
	p := t.pm.Pix8[o : o+4 : o+4]
	out := src.Over(render.RGBA(p[0], p[1], p[2], p[3])).Straight()
	copy(p, out[:])
}

func (t *glyphTarget) coverage(mask []uint8, w int, at render.Rect, col render.Color, bold int) {
	area := image.Rect(at.X, at.Y, at.X+at.W+bold, at.Y+at.H).Intersect(t.box)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		row := mask[(y-at.Y)*w : (y-at.Y+1)*w]
		for x := area.Min.X; x < area.Max.X; x++ {
			if m := t.cover(smeared(row, x-at.X, bold), x, y); m != 0 {
				t.blend(x, y, col.Scale(m))
			}
		}
	}
}

func smeared(row []uint8, x, bold int) uint8 {
	var m uint8
	for i := max(0, x-bold); i <= min(x, len(row)-1); i++ {
		m = max(m, row[i])
	}
	return m
}

func (t *glyphTarget) colors(img *image.RGBA, at render.Rect) {
	area := image.Rect(at.X, at.Y, at.X+at.W, at.Y+at.H).Intersect(t.box)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			o := img.PixOffset(img.Rect.Min.X+x-at.X, img.Rect.Min.Y+y-at.Y)
			p := img.Pix[o : o+4 : o+4]
			src := render.Color(uint32(p[3])<<24 | uint32(p[0])<<16 | uint32(p[1])<<8 | uint32(p[2]))
			if m := t.cover(0xff, x, y); m != 0 && src != 0 {
				t.blend(x, y, src.Scale(m))
			}
		}
	}
}
