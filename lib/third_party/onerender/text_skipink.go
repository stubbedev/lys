package onerender

import (
	"math"
	"sort"

	"recursiveai.org/go/onefont"
)

// inkKey names one glyph of one face.
type inkKey struct {
	face *FontFace
	gid  uint16
}

// glyphInk is a glyph outline flattened to polylines in font units, y up,
// with its vertical extent so most glyphs are rejected without a scan.
type glyphInk struct {
	contours   [][]onefont.Point
	ymin, ymax float32
}

// inkSink flattens an outline as it is drawn.
type inkSink struct {
	g   *glyphInk
	cur []onefont.Point
}

func (s *inkSink) end() {
	if len(s.cur) > 1 {
		s.g.contours = append(s.g.contours, s.cur)
	}
	s.cur = nil
}
func (s *inkSink) add(x, y float32) {
	s.cur = append(s.cur, onefont.Point{X: x, Y: y})
	if y < s.g.ymin {
		s.g.ymin = y
	}
	if y > s.g.ymax {
		s.g.ymax = y
	}
}
func (s *inkSink) MoveTo(x, y float32) { s.end(); s.add(x, y) }
func (s *inkSink) LineTo(x, y float32) { s.add(x, y) }
func (s *inkSink) Close()              { s.end() }
func (s *inkSink) QuadTo(cx, cy, x, y float32) {
	p := s.cur[len(s.cur)-1]
	const n = 6
	for i := 1; i <= n; i++ {
		t := float32(i) / n
		u := 1 - t
		s.add(float32(u*u*p.X)+float32(2*u*t*cx)+float32(t*t*x), float32(u*u*p.Y)+float32(2*u*t*cy)+float32(t*t*y))
	}
}
func (s *inkSink) CubicTo(c1x, c1y, c2x, c2y, x, y float32) {
	p := s.cur[len(s.cur)-1]
	const n = 8
	for i := 1; i <= n; i++ {
		t := float32(float32(i) / n)
		u := 1 - t
		s.add(float32(u*u*u*p.X)+float32(3*u*u*t*c1x)+float32(3*u*t*t*c2x)+float32(t*t*t*x), float32(u*u*u*p.Y)+float32(3*u*u*t*c1y)+float32(3*u*t*t*c2y)+float32(t*t*t*y))
	}
}

// inkOf returns the flattened outline of a glyph, kept for the page's life.
func (q *painter) inkOf(f *FontFace, gid uint16) *glyphInk {
	k := inkKey{f, gid}
	if g, ok := q.p.ink[k]; ok {
		return g
	}
	if q.p.ink == nil {
		q.p.ink = make(map[inkKey]*glyphInk)
	}
	g := &glyphInk{ymin: math.MaxFloat32, ymax: -math.MaxFloat32}
	if f.Face != nil {
		s := &inkSink{g: g}
		_ = f.OutlineFont().Outline(onefont.GlyphID(gid), s)
		s.end()
	}
	q.p.ink[k] = g
	return g
}

// maxInkSpans bounds the gaps one decoration line cuts.
const maxInkSpans = 4096

// inkSpans returns the stretches of x, relative to the start of the text
// fragment, where glyph ink reaches into the band between the page-space y
// values top and bottom (CSS Text Decoration 4 section 3.4, text-decoration-
// skip-ink: an underline or overline leaves gaps where it would cross the
// ink of the glyphs). Each stretch is widened by pad on both sides. The
// spans come sorted and merged. Upright runs are not scanned: their glyphs
// are turned back inside their cells, which uprightInkSpans accounts for.
func (q *painter) inkSpans(f *Fragment, base, top, bottom, pad float64) [][2]float64 {
	var spans [][2]float64
	x0 := 0.0
	for _, r := range f.Runs {
		if r.Face != nil && r.upright && r.tcy == 0 && f.Box != nil {
			spans = q.uprightInkSpans(spans, f, r, x0, base, top, bottom, pad)
		}
		if r.Face == nil || r.upright || r.tcy > 0 {
			for _, a := range r.Advances {
				x0 += a
			}
			continue
		}
		k := r.Face.scale(r.Size)
		pen := x0
		for i, gid := range r.Glyphs {
			gx := pen
			if r.OffsetX != nil {
				gx += r.OffsetX[i]
			}
			by := base
			if r.OffsetY != nil {
				by += r.OffsetY[i]
			}
			pen += r.Advances[i]
			if len(spans) >= maxInkSpans {
				continue
			}
			g := q.inkOf(r.Face, gid)
			// the band in font units, y up
			ylo, yhi := float32((by-bottom)/k), float32((by-top)/k)
			if g.ymax < ylo || g.ymin > yhi {
				continue
			}
			for _, c := range g.contours {
				lo, hi := float32(math.MaxFloat32), float32(-math.MaxFloat32)
				prev := c[len(c)-1]
				for _, p := range c {
					a, b := prev, p
					prev = p
					if a.Y > b.Y {
						a, b = b, a
					}
					if b.Y < ylo || a.Y > yhi {
						continue
					}
					// clip the segment to the band
					ax, bx := a.X, b.X
					if b.Y != a.Y {
						if a.Y < ylo {
							ax = a.X + (b.X-a.X)*(ylo-a.Y)/(b.Y-a.Y)
						}
						if b.Y > yhi {
							bx = a.X + (b.X-a.X)*(yhi-a.Y)/(b.Y-a.Y)
						}
					}
					lo, hi = min(lo, ax, bx), max(hi, ax, bx)
				}
				if lo <= hi {
					spans = append(spans, [2]float64{gx + float64(float64(lo)*k) - pad, gx + float64(float64(hi)*k) + pad})
				}
			}
		}
		x0 = pen
	}
	if len(spans) < 2 {
		return spans
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })
	out := spans[:1]
	for _, s := range spans[1:] {
		if last := &out[len(out)-1]; s[0] <= last[1] {
			last[1] = math.Max(last[1], s[1])
		} else {
			out = append(out, s)
		}
	}
	return out
}

// uprightInkSpans adds to spans the stretches where the ink of the upright
// glyphs of run r, drawn turned back about the centre of their cells in a
// vertical line, reaches into the band between top and bottom. The line is
// drawn along the turned frame, so a glyph's outline x runs against the
// frame's y and its y against the frame's x: the band cuts the outline across
// x, and the spans are where its y lies.
func (q *painter) uprightInkSpans(spans [][2]float64, f *Fragment, r *GlyphRun, x0, base, top, bottom, pad float64) [][2]float64 {
	st := f.Box.Style
	mst := st
	if f.textSt != nil {
		mst = f.textSt
	}
	met := q.p.fonts.resolve(mst).metrics(mst.FontSize)
	h := float64((met.ascent - met.descent) / 2) // the cell's centre above the baseline
	cy := base - h
	k := r.Face.scale(r.Size)
	pen := x0
	for i, gid := range r.Glyphs {
		cell := r.Advances[i] - st.LetterSpacing
		cx := pen + float64(cell/2)
		pen += r.Advances[i]
		if len(spans) >= maxInkSpans || k <= 0 {
			continue
		}
		w := cell
		if r.Face.Face != nil {
			if a := float64(r.Face.Face.Advance(onefont.GlyphID(gid))) * k; a > 0 {
				w = a
			}
		}
		g := q.inkOf(r.Face, gid)
		// the band across the outline's x, in font units
		xlo, xhi := float32((float64(w/2)+cy-bottom)/k), float32((float64(w/2)+cy-top)/k)
		for _, c := range g.contours {
			lo, hi := float32(math.MaxFloat32), float32(-math.MaxFloat32)
			prev := c[len(c)-1]
			for _, p := range c {
				a, b := prev, p
				prev = p
				if a.X > b.X {
					a, b = b, a
				}
				if b.X < xlo || a.X > xhi {
					continue
				}
				ay, by := a.Y, b.Y
				if b.X != a.X {
					if a.X < xlo {
						ay = a.Y + (b.Y-a.Y)*(xlo-a.X)/(b.X-a.X)
					}
					if b.X > xhi {
						by = a.Y + (b.Y-a.Y)*(xhi-a.X)/(b.X-a.X)
					}
				}
				lo, hi = min(lo, ay, by), max(hi, ay, by)
			}
			if lo <= hi {
				// the glyph's y runs against the line: up is toward its start
				spans = append(spans, [2]float64{cx + h - float64(float64(hi)*k) - pad, cx + h - float64(float64(lo)*k) + pad})
			}
		}
	}
	return spans
}
