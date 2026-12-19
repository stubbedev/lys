package raster

import (
	"image"
	"math"

	"github.com/stubbedev/lys/lib/third_party/onerender"
	"recursiveai.org/go/oneimage"
)

// projection is the state inside a 3D transform scope: the matrix from the
// scope's plane to root CSS px, with perspective. Content inside is drawn flat
// on its plane into a layer and the layer is then warped onto the page, which
// is how a plane in a flattened (not preserve-3d) context is seen.
type projection struct {
	c [16]float64
}

func mul4(a, b [16]float64) (o [16]float64) {
	for i := 0; i < 4; i++ {
		for j := 0; j < 4; j++ {
			var s float64
			for k := 0; k < 4; k++ {
				s += float64(a[i*4+k] * b[k*4+j])
			}
			o[i*4+j] = s
		}
	}
	return
}

func lift(m m32) [16]float64 {
	return [16]float64{m[0], m[1], 0, 0, m[2], m[3], 0, 0, 0, 0, 1, 0, m[4], m[5], 0, 1}
}

func (r *renderer) openProjection(i int, it *onerender.Item, f frame) bool {
	if r.st.pr != nil {
		// A projection inside a projection is flattened into its plane.
		r.push(f)
		return true
	}
	m3 := r.l.Matrix3D(i)
	c := mul4([16]float64(*m3), lift(r.st.m))
	reg := r.deviceRect(r.layerB[i])
	if reg.Empty() {
		return false
	}
	f.pr = &projection{c: c}
	if !r.openLayer(f, reg) {
		return false
	}
	r.st.m = oneimage.IdentityMatrix
	r.st.pr = f.pr
	r.devValid = false
	return true
}

// closeProjection warps the plane layer onto the layer around it.
func (r *renderer) closeProjection(f *frame) {
	r.finishLayer(f)
	ly := f.lay
	if ly == nil || f.pr == nil {
		return
	}
	c := f.pr.c
	d := r.dpr
	// Plane CSS px (x, y) to device pixels: [x y 1] * a, divided by w.
	a := [9]float64{c[0] * d, c[1] * d, c[3], c[4] * d, c[5] * d, c[7], c[12] * d, c[13] * d, c[15]}
	inv, ok := invert3(a)
	if !ok {
		return
	}
	// Where the plane's corners land.
	x0, y0 := float64(ly.x0)/d, float64(ly.y0)/d
	x1, y1 := float64(ly.x0+ly.w)/d, float64(ly.y0+ly.h)/d
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	behind := false
	for _, p := range [4][2]float64{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} {
		w := float64(p[0]*a[2]) + float64(p[1]*a[5]) + a[8]
		if !(w > 1e-9) {
			behind = true
			break
		}
		X := (float64(p[0]*a[0]) + float64(p[1]*a[3]) + a[6]) / w
		Y := (float64(p[0]*a[1]) + float64(p[1]*a[4]) + a[7]) / w
		minX, maxX = math.Min(minX, X), math.Max(maxX, X)
		minY, maxY = math.Min(minY, Y), math.Max(maxY, Y)
	}
	var box image.Rectangle
	if behind {
		box = r.st.clip.rect.Intersect(r.cur.rect())
	} else {
		const lim = 1 << 28
		cl := func(v float64) int { return int(math.Max(-lim, math.Min(lim, v))) }
		box = image.Rect(cl(math.Floor(minX)), cl(math.Floor(minY)), cl(math.Ceil(maxX)), cl(math.Ceil(maxY)))
	}
	box = box.Intersect(r.st.clip.rect).Intersect(r.cur.rect())
	if box.Empty() {
		return
	}
	for _, b := range f.backdrops {
		r.warpBackdrop(b, a)
	}
	lr := box.Sub(image.Pt(r.cur.x0, r.cur.y0))
	br := &warpBrush{ly: ly, inv: inv, ox: float64(r.cur.x0), oy: float64(r.cur.y0), a: a, dpr: d}
	r.fillDevice(rectPathPx(lr), br, lr)
}

// planeBackdrop is a backdrop filter met inside a projected plane: rect is
// the element's border box in the plane's device pixels.
type planeBackdrop struct {
	rect image.Rectangle
	ops  []onerender.FilterOp
}

// warpBackdrop applies a backdrop filter of a projected plane to what is
// behind it (Filter Effects 2 section 2): the quadrilateral the element's
// box lands on is replaced by the filtered pixels under it. a maps plane CSS
// px to device pixels.
func (r *renderer) warpBackdrop(b planeBackdrop, a [9]float64) {
	d := r.dpr
	var quad [4][2]float64
	x0, y0 := float64(b.rect.Min.X)/d, float64(b.rect.Min.Y)/d
	x1, y1 := float64(b.rect.Max.X)/d, float64(b.rect.Max.Y)/d
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i, p := range [4][2]float64{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}} {
		w := float64(p[0]*a[2]) + float64(p[1]*a[5]) + a[8]
		if !(w > 1e-9) {
			return
		}
		quad[i] = [2]float64{(float64(p[0]*a[0]) + float64(p[1]*a[3]) + a[6]) / w, (float64(p[0]*a[1]) + float64(p[1]*a[4]) + a[7]) / w}
		minX, maxX = math.Min(minX, quad[i][0]), math.Max(maxX, quad[i][0])
		minY, maxY = math.Min(minY, quad[i][1]), math.Max(maxY, quad[i][1])
	}
	const lim = 1 << 28
	if !(maxX-minX < lim && maxY-minY < lim) || math.IsNaN(minX+minY) {
		return
	}
	reg := image.Rect(int(math.Floor(minX)), int(math.Floor(minY)), int(math.Ceil(maxX)), int(math.Ceil(maxY))).Intersect(r.st.clip.rect).Intersect(r.cur.rect())
	if reg.Empty() {
		return
	}
	var out float64
	for _, o := range b.ops {
		if o.Kind == onerender.FilterBlur {
			out += float64(3 * o.A)
		}
	}
	ext := inflate(reg, int(math.Ceil(out*r.dpr))+1).Intersect(r.cur.rect())
	if ext.Dx()*ext.Dy() > r.maxLive {
		r.fail(errLayer)
		return
	}
	tmp := oneimage.NewPixmap(image.Rect(0, 0, ext.Dx(), ext.Dy()), oneimage.NRGBA8)
	for y := 0; y < ext.Dy(); y++ {
		src := r.cur.pm.Pix8[(ext.Min.Y-r.cur.y0+y)*r.cur.pm.Stride+(ext.Min.X-r.cur.x0)*4:]
		copy(tmp.Pix8[y*tmp.Stride:y*tmp.Stride+ext.Dx()*4], src[:ext.Dx()*4])
	}
	ly := &layer{pm: tmp, x0: ext.Min.X, y0: ext.Min.Y, w: ext.Dx(), h: ext.Dy()}
	r.applyFiltersEdge(ly, b.ops, true)
	rc := ext.Sub(image.Pt(r.cur.x0, r.cur.y0))
	br := &layerBrush{pm: tmp, ox: rc.Min.X, oy: rc.Min.Y, w: ly.w, h: ly.h}
	var pb oneimage.PathBuilder
	for i, q := range quad {
		x, y := q[0]-float64(r.cur.x0), q[1]-float64(r.cur.y0)
		if i == 0 {
			pb.MoveTo(x, y)
		} else {
			pb.LineTo(x, y)
		}
	}
	pb.Close()
	path, err := pb.Path()
	if err != nil {
		return
	}
	r.fillDevice(path, br, reg.Sub(image.Pt(r.cur.x0, r.cur.y0)), oneimage.WithDrawComposition(oneimage.CompSrc))
}

func invert3(m [9]float64) (o [9]float64, ok bool) {
	det := float64(m[0]*(float64(m[4]*m[8])-float64(m[5]*m[7]))) - float64(m[1]*(float64(m[3]*m[8])-float64(m[5]*m[6]))) + float64(m[2]*(float64(m[3]*m[7])-float64(m[4]*m[6])))
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return o, false
	}
	k := 1 / det
	o[0] = (float64(m[4]*m[8]) - float64(m[5]*m[7])) * k
	o[1] = (float64(m[2]*m[7]) - float64(m[1]*m[8])) * k
	o[2] = (float64(m[1]*m[5]) - float64(m[2]*m[4])) * k
	o[3] = (float64(m[5]*m[6]) - float64(m[3]*m[8])) * k
	o[4] = (float64(m[0]*m[8]) - float64(m[2]*m[6])) * k
	o[5] = (float64(m[2]*m[3]) - float64(m[0]*m[5])) * k
	o[6] = (float64(m[3]*m[7]) - float64(m[4]*m[6])) * k
	o[7] = (float64(m[1]*m[6]) - float64(m[0]*m[7])) * k
	o[8] = (float64(m[0]*m[4]) - float64(m[1]*m[3])) * k
	return o, true
}

// warpBrush samples a plane layer through the inverse of its projection.
type warpBrush struct {
	ly     *layer
	inv    [9]float64
	a      [9]float64
	ox, oy float64
	dpr    float64
}

func (b *warpBrush) FillRow(x, y int, rgba []float32) {
	n := len(rgba) / 4
	for i := 0; i < n; i++ {
		px, py := float64(x+i)+0.5+b.ox, float64(y)+0.5+b.oy
		u := float64(px*b.inv[0]) + float64(py*b.inv[3]) + b.inv[6]
		v := float64(px*b.inv[1]) + float64(py*b.inv[4]) + b.inv[7]
		w := float64(px*b.inv[2]) + float64(py*b.inv[5]) + b.inv[8]
		rgba[4*i], rgba[4*i+1], rgba[4*i+2], rgba[4*i+3] = 0, 0, 0, 0
		if !(math.Abs(w) > 1e-12) {
			continue
		}
		pu, pv := u/w, v/w
		// The point must be in front of the viewer.
		if !(float64(pu*b.a[2])+float64(pv*b.a[5])+b.a[8] > 0) {
			continue
		}
		sx, sy := float64(pu*b.dpr)-float64(b.ly.x0), float64(pv*b.dpr)-float64(b.ly.y0)
		r, g, bl, al := b.sample(sx, sy)
		if al > 0 {
			rgba[4*i], rgba[4*i+1], rgba[4*i+2], rgba[4*i+3] = float32(r/al), float32(g/al), float32(bl/al), float32(al)
		}
	}
}

func (b *warpBrush) texel(ix, iy int) (r, g, bl, a float64) {
	if ix < 0 || iy < 0 || ix >= b.ly.w || iy >= b.ly.h {
		return 0, 0, 0, 0
	}
	p := b.ly.pm.Pix8[iy*b.ly.pm.Stride+ix*4:]
	af := float64(p[3]) / 255
	return float64(p[0]) / 255 * af, float64(p[1]) / 255 * af, float64(p[2]) / 255 * af, af
}

func (b *warpBrush) sample(u, v float64) (r, g, bl, a float64) {
	u -= 0.5
	v -= 0.5
	fu, fv := math.Floor(u), math.Floor(v)
	tu, tv := u-fu, v-fv
	ix, iy := int(fu), int(fv)
	r0, g0, b0, a0 := b.texel(ix, iy)
	r1, g1, b1, a1 := b.texel(ix+1, iy)
	r2, g2, b2, a2 := b.texel(ix, iy+1)
	r3, g3, b3, a3 := b.texel(ix+1, iy+1)
	mix := func(c0, c1, c2, c3 float64) float64 {
		top := c0 + float64((c1-c0)*tu)
		bot := c2 + float64((c3-c2)*tu)
		return top + float64((bot-top)*tv)
	}
	return mix(r0, r1, r2, r3), mix(g0, g1, g2, g3), mix(b0, b1, b2, b3), mix(a0, a1, a2, a3)
}
