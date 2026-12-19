package raster

import (
	"image"
	"image/color"
	"math"

	"github.com/stubbedev/lys/lib/third_party/onerender"
	"recursiveai.org/go/oneimage"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// scales returns the device pixels per local unit along x and y.
func (r *renderer) scales() (float64, float64) {
	m := r.st.m
	return gomath.Hypot(m[0], m[1]) * r.dpr, gomath.Hypot(m[2], m[3]) * r.dpr
}

// coverage renders the local-space path as float coverage over the device
// rectangle reg of the surface.
func (r *renderer) coverage(p oneimage.Path, rule onerender.FillRule, reg image.Rectangle) []float32 {
	w, h := reg.Dx(), reg.Dy()
	pm := oneimage.NewPixmap(image.Rect(0, 0, w, h), oneimage.GrayF32)
	m := r.st.m.Mul(oneimage.ScaleMatrix(r.dpr, r.dpr)).Mul(oneimage.TranslationMatrix(float64(-reg.Min.X), float64(-reg.Min.Y)))
	o := []oneimage.DrawOption{oneimage.WithTransform(m)}
	if rule == onerender.FillEvenOdd {
		o = append(o, oneimage.WithFillRule(oneimage.FillEvenOdd))
	}
	if err := pm.FillPath(oneimage.SolidBrush(opaqueWhite), p, o...); err != nil {
		r.fail(err)
	}
	return pm.PixF
}

var opaqueWhite = color.NRGBA{255, 255, 255, 255}

// maskBrush paints colour through a coverage plane over the device rectangle
// reg (layer pixels), scaled by gain.
type maskBrush struct {
	plane []float32
	reg   image.Rectangle
	c     [4]float32
}

func newMaskBrush(plane []float32, reg image.Rectangle, c color.NRGBA) *maskBrush {
	return &maskBrush{plane: plane, reg: reg, c: [4]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255, float32(c.A) / 255}}
}

func (b *maskBrush) FillRow(x, y int, rgba []float32) {
	n := len(rgba) / 4
	w := b.reg.Dx()
	for i := 0; i < n; i++ {
		px, py := x+i-b.reg.Min.X, y-b.reg.Min.Y
		var v float32
		if px >= 0 && px < w && py >= 0 && py < b.reg.Dy() {
			v = b.plane[py*w+px]
		}
		rgba[4*i], rgba[4*i+1], rgba[4*i+2], rgba[4*i+3] = b.c[0], b.c[1], b.c[2], b.c[3]*v
	}
}

func inflate(rc image.Rectangle, n int) image.Rectangle { return rc.Inset(-n) }

// drawShadow paints a box shadow (CSS Backgrounds 3 section 7).
func (r *renderer) drawShadow(i int, it *onerender.Item) {
	s := r.l.ShadowOf(i)
	c := toNRGBA(s.Color)
	if c.A == 0 {
		return
	}
	sx, sy := r.scales()
	sigx, sigy := s.Blur/2*sx, s.Blur/2*sy
	if !(sigx > 0) {
		sigx = 0
	}
	if !(sigy > 0) {
		sigy = 0
	}
	mx, my := int(math.Ceil(3*sigx))+1, int(math.Ceil(3*sigy))+1
	grow := func(ra onerender.Radii, d float64) onerender.Radii {
		var o onerender.Radii
		for k := 0; k < 8; k += 2 {
			if ra[k] > 0 && ra[k+1] > 0 {
				o[k], o[k+1] = math.Max(0, ra[k]+d), math.Max(0, ra[k+1]+d)
			}
		}
		return o
	}
	shape := func(rc onerender.Rect, ra onerender.Radii) oneimage.Path {
		if ra.IsZero() {
			return rectPath(rc)
		}
		return rrectPath(rc, ra)
	}
	vis := r.st.clip.rect.Intersect(r.cur.rect())
	if !s.Inset {
		sr := onerender.Rect{X: it.Rect.X + s.Offset[0] - s.Spread, Y: it.Rect.Y + s.Offset[1] - s.Spread, W: it.Rect.W + 2*s.Spread, H: it.Rect.H + 2*s.Spread}
		if !(sr.W > 0 && sr.H > 0) {
			return
		}
		sb := r.localBounds(sr)
		reg := inflate(sb, 0).Intersect(inflate(vis, 0).Inset(-0))
		// The plane covers the visible part of the blurred shadow plus the
		// margin the blur reads from.
		src := sb.Intersect(inflate(vis, max(mx, my)))
		_ = reg
		pr := inflate(src, max(mx, my)).Intersect(inflate(sb, max(mx, my)))
		if pr.Empty() {
			return
		}
		if pr.Dx()*pr.Dy() > r.maxLive {
			r.fail(errLayer)
			return
		}
		plane := r.coverage(shape(sr, grow(it.Radii, s.Spread)), onerender.FillNonZero, pr)
		blurPlane(plane, pr.Dx(), pr.Dy(), 1, sigx, sigy, false)
		// Not inside the border box.
		cut := r.coverage(shape(it.Rect, it.Radii), onerender.FillNonZero, pr)
		for k := range plane {
			plane[k] *= 1 - cut[k]
		}
		r.paintMask(plane, pr, c)
		return
	}
	// Inset: the part of the padding box outside the shifted, shrunk hole.
	pb := r.localBounds(it.Rect)
	pr := inflate(pb.Intersect(inflate(vis, 0)), max(mx, my))
	if pb.Empty() || pr.Empty() {
		return
	}
	if pr.Dx()*pr.Dy() > r.maxLive {
		r.fail(errLayer)
		return
	}
	w, h := pr.Dx(), pr.Dy()
	plane := make([]float32, w*h)
	for k := range plane {
		plane[k] = 1
	}
	hole := onerender.Rect{X: it.Rect.X + s.Offset[0] + s.Spread, Y: it.Rect.Y + s.Offset[1] + s.Spread, W: it.Rect.W - 2*s.Spread, H: it.Rect.H - 2*s.Spread}
	if hole.W > 0 && hole.H > 0 {
		cov := r.coverage(shape(hole, grow(it.Radii, -s.Spread)), onerender.FillNonZero, pr)
		for k := range plane {
			plane[k] = 1 - cov[k]
		}
	}
	blurPlane(plane, w, h, 1, sigx, sigy, true)
	clipc := r.coverage(shape(it.Rect, it.Radii), onerender.FillNonZero, pr)
	for k := range plane {
		plane[k] *= clipc[k]
	}
	r.paintMask(plane, pr, c)
}

// paintMask fills the device rectangle pr (surface coordinates) with colour
// through the plane, inside the clip.
func (r *renderer) paintMask(plane []float32, pr image.Rectangle, c color.NRGBA) {
	lr := pr.Sub(image.Pt(r.cur.x0, r.cur.y0))
	r.fillDevice(rectPathPx(lr), newMaskBrush(plane, lr, c), lr)
}
