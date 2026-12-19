package raster

import (
	"github.com/stubbedev/lys/lib/third_party/onerender"
	"recursiveai.org/go/onefont"
	"recursiveai.org/go/oneimage"
)

// drawColorGlyph fills the layers of a colour glyph bottom to top, each with
// its palette colour (the run's colour for the foreground entry).
func (r *renderer) drawColorGlyph(rd *onerender.RunData, layers []onerender.ColorLayer, px, py, s float64, bounds onerender.Rect) {
	slant := rd.SynthSlant
	for _, ly := range layers {
		c := toNRGBA(rd.Color)
		if !ly.Foreground {
			pc, ok := rd.Face.PaletteColor(ly.Index)
			if !ok {
				continue
			}
			pc.A *= rd.Color.A
			c = toNRGBA(pc)
		}
		if c.A == 0 {
			continue
		}
		o := r.outlineOf(rd.Face, ly.Glyph)
		if len(o.segs) == 0 {
			continue
		}
		var b oneimage.PathBuilder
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
		path, err := b.Path()
		if err != nil {
			continue
		}
		if rd.SynthBold {
			path = embolden(path, rd.Size)
		}
		r.fill(path, onerender.FillNonZero, oneimage.SolidBrush(c), bounds, nil)
	}
}
