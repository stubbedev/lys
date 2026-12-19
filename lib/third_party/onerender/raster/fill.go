package raster

import (
	"math"
	"sort"

	"github.com/stubbedev/lys/lib/third_party/onerender"
	"recursiveai.org/go/oneimage"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

const kappa = 0.5522847498307936

// rrectPath builds the rounded rectangle with elliptical corners. radii are
// (rx, ry) for the top-left, top-right, bottom-right and bottom-left corners.
func rrectPath(rc onerender.Rect, ra onerender.Radii) oneimage.Path {
	var b oneimage.PathBuilder
	x, y, w, h := rc.X, rc.Y, rc.W, rc.H
	tlx, tly, trx, try := ra[0], ra[1], ra[2], ra[3]
	brx, bry, blx, bly := ra[4], ra[5], ra[6], ra[7]
	b.MoveTo(x+tlx, y)
	b.LineTo(x+w-trx, y)
	if trx > 0 && try > 0 {
		b.CubicTo(x+w-trx+float64(kappa*trx), y, x+w, y+try-float64(kappa*try), x+w, y+try)
	}
	b.LineTo(x+w, y+h-bry)
	if brx > 0 && bry > 0 {
		b.CubicTo(x+w, y+h-bry+float64(kappa*bry), x+w-brx+float64(kappa*brx), y+h, x+w-brx, y+h)
	}
	b.LineTo(x+blx, y+h)
	if blx > 0 && bly > 0 {
		b.CubicTo(x+blx-float64(kappa*blx), y+h, x, y+h-bly+float64(kappa*bly), x, y+h-bly)
	}
	b.LineTo(x, y+tly)
	if tlx > 0 && tly > 0 {
		b.CubicTo(x, y+tly-float64(kappa*tly), x+tlx-float64(kappa*tlx), y, x+tlx, y)
	}
	b.Close()
	p, err := b.Path()
	if err != nil {
		return oneimage.Path{}
	}
	return p
}

// convertPath turns a display-list path into a oneimage path.
func convertPath(p onerender.Path) oneimage.Path {
	var b oneimage.PathBuilder
	ci := 0
	for _, v := range p.Verbs {
		c := p.Coords
		switch v {
		case onerender.VerbMove:
			b.MoveTo(c[ci], c[ci+1])
		case onerender.VerbLine:
			b.LineTo(c[ci], c[ci+1])
		case onerender.VerbQuad:
			b.QuadTo(c[ci], c[ci+1], c[ci+2], c[ci+3])
		case onerender.VerbCubic:
			b.CubicTo(c[ci], c[ci+1], c[ci+2], c[ci+3], c[ci+4], c[ci+5])
		case onerender.VerbClose:
			b.Close()
		}
		ci += v.Coords()
	}
	out, err := b.Path()
	if err != nil {
		return oneimage.Path{}
	}
	return out
}

func rectPath(rc onerender.Rect) oneimage.Path {
	p, err := oneimage.RectPath(rc.X, rc.Y, rc.W, rc.H)
	if err != nil {
		return oneimage.Path{}
	}
	return p
}

func (r *renderer) drawFill(i int, it *onerender.Item) {
	solid := it.Paint.Kind == onerender.PaintSolid
	if solid && it.Kind == onerender.ItemFillRect && r.fillSolidRect(it.Rect, toNRGBA(it.Paint.Color)) {
		return
	}
	br := r.paintBrush(it.Paint)
	if br == nil {
		return
	}
	switch it.Kind {
	case onerender.ItemFillRect:
		r.fill(rectPath(it.Rect), onerender.FillNonZero, br, it.Rect, nil)
	case onerender.ItemFillRoundedRect:
		rc, ra := it.Rect, it.Radii
		if d := it.Bleed; d > 0 && rc.W > 2*d && rc.H > 2*d {
			// An opaque border covers the edge, so the fill stops short of it.
			rc = onerender.Rect{X: rc.X + d, Y: rc.Y + d, W: rc.W - 2*d, H: rc.H - 2*d}
			for k := 0; k < 8; k += 2 {
				if rx, ry := ra[k]-d, ra[k+1]-d; rx > 0 && ry > 0 {
					ra[k], ra[k+1] = rx, ry
				} else {
					ra[k], ra[k+1] = 0, 0
				}
			}
		}
		if ra.IsZero() {
			if solid && r.fillSolidRect(rc, toNRGBA(it.Paint.Color)) {
				return
			}
			r.fill(rectPath(rc), onerender.FillNonZero, br, rc, nil)
		} else {
			r.fill(rrectPath(rc, ra), onerender.FillNonZero, br, rc, nil)
		}
	default:
		p := r.l.PathOf(i)
		r.fill(convertPath(p), it.Rule, br, p.Bounds(), nil)
	}
}

// paintBrush returns the brush for a paint, in the current layer's pixels.
func (r *renderer) paintBrush(p onerender.Paint) oneimage.Brush {
	if p.Kind == onerender.PaintSolid {
		if !(p.Color.A > 0) {
			return nil
		}
		return oneimage.SolidBrush(toNRGBA(p.Color))
	}
	g, stops := r.l.GradientOf(p.Gradient)
	inv, ok := r.devM().Invert()
	if !ok {
		return nil
	}
	return newGradientBrushInv(g, stops, inv)
}

// gradientBrush evaluates a CSS gradient per pixel centre in double
// precision, interpolating premultiplied colours.
type gradientBrush struct {
	kind       onerender.PaintKind
	inv        m32
	from, to   [2]float64
	angle      float64
	repeating  bool
	off        []float64
	pm         [][4]float64 // premultiplied r, g, b and alpha
	degenerate bool
	last       [4]float64
}

func newGradientBrush(g *onerender.Gradient, st []onerender.GradientStop) *gradientBrush {
	b := &gradientBrush{kind: g.Kind, inv: oneimage.Matrix3x2{}, from: g.From, to: g.To, angle: g.Angle, repeating: g.Repeating}
	b.off = make([]float64, len(st))
	b.pm = make([][4]float64, len(st))
	for i, s := range st {
		b.off[i] = s.Offset
		a := float64(s.Color.A)
		b.pm[i] = [4]float64{float64(s.Color.R) * a, float64(s.Color.G) * a, float64(s.Color.B) * a, a}
	}
	b.last = b.pm[len(b.pm)-1]
	switch g.Kind {
	case onerender.PaintLinear:
		dx, dy := g.To[0]-g.From[0], g.To[1]-g.From[1]
		b.degenerate = float64(dx*dx)+float64(dy*dy) == 0
	case onerender.PaintRadial:
		b.degenerate = g.To[0] == 0 || g.To[1] == 0
	}
	return b
}

func (b *gradientBrush) FillRow(x, y int, rgba []float32) {
	n := len(rgba) / 4
	for i := 0; i < n; i++ {
		px, py := float64(x+i)+0.5, float64(y)+0.5
		lx := float64(px*b.inv[0]) + float64(py*b.inv[2]) + b.inv[4]
		ly := float64(px*b.inv[1]) + float64(py*b.inv[3]) + b.inv[5]
		c := b.color(lx, ly)
		a := c[3]
		if a > 0 {
			rgba[4*i], rgba[4*i+1], rgba[4*i+2], rgba[4*i+3] = float32(c[0]/a), float32(c[1]/a), float32(c[2]/a), float32(a)
		} else {
			rgba[4*i], rgba[4*i+1], rgba[4*i+2], rgba[4*i+3] = 0, 0, 0, 0
		}
	}
}

func (b *gradientBrush) color(x, y float64) [4]float64 {
	if b.degenerate {
		if b.repeating && b.kind == onerender.PaintRadial {
			return b.average()
		}
		return b.last
	}
	var t float64
	switch b.kind {
	case onerender.PaintLinear:
		dx, dy := b.to[0]-b.from[0], b.to[1]-b.from[1]
		t = (float64((x-b.from[0])*dx) + float64((y-b.from[1])*dy)) / (float64(dx*dx) + float64(dy*dy))
	case onerender.PaintRadial:
		u, v := (x-b.from[0])/b.to[0], (y-b.from[1])/b.to[1]
		t = math.Sqrt(float64(u*u) + float64(v*v))
	default:
		a := gomath.Atan2(x-b.from[0], -(y-b.from[1])) - b.angle
		t = a / (2 * math.Pi)
		t -= math.Floor(t)
	}
	first, last := b.off[0], b.off[len(b.off)-1]
	if b.repeating {
		span := last - first
		if !(span > 0) {
			return b.average()
		}
		q := (t - first) / span
		q -= math.Floor(q)
		t = first + float64(q*span)
	}
	return b.at(t)
}

func (b *gradientBrush) at(t float64) [4]float64 {
	n := len(b.off)
	if !(t >= b.off[0]) {
		return b.pm[0]
	}
	if t >= b.off[n-1] {
		return b.pm[n-1]
	}
	j := sort.Search(n, func(k int) bool { return b.off[k] > t })
	o0, o1 := b.off[j-1], b.off[j]
	f := (t - o0) / (o1 - o0)
	a, c := b.pm[j-1], b.pm[j]
	return [4]float64{a[0] + float64((c[0]-a[0])*f), a[1] + float64((c[1]-a[1])*f), a[2] + float64((c[2]-a[2])*f), a[3] + float64((c[3]-a[3])*f)}
}

func (b *gradientBrush) average() [4]float64 {
	var s [4]float64
	for _, c := range b.pm {
		for k := range s {
			s[k] += c[k]
		}
	}
	for k := range s {
		s[k] /= float64(len(b.pm))
	}
	return s
}

// init of the brush's inverse matrix happens through setInv so the
// constructor stays free of the renderer.
func newGradientBrushInv(g *onerender.Gradient, st []onerender.GradientStop, inv m32) *gradientBrush {
	b := newGradientBrush(g, st)
	b.inv = inv
	return b
}
