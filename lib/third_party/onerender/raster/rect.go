package raster

import (
	"image/color"
	"math"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/onerender"
	"recursiveai.org/go/oneimage"
)

func (r *renderer) fillSolidRect(rc onerender.Rect, c color.NRGBA) bool {
	m := r.devM()
	pm := r.cur.pm
	if r.st.pr != nil || r.st.clip.path != nil || m[1] != 0 || m[2] != 0 || !(m[0] > 0) || !(m[3] > 0) || pm.Format != oneimage.NRGBA8 {
		return false
	}
	if r.err != nil || c.A == 0 || !(rc.W > 0 && rc.H > 0) {
		return true
	}
	w, h := float64(pm.Rect.Dx()), float64(pm.Rect.Dy())
	x0, x1 := math.Max(float64(m[0]*rc.X)+m[4], 0), math.Min(float64(m[0]*(rc.X+rc.W))+m[4], w)
	y0, y1 := math.Max(float64(m[3]*rc.Y)+m[5], 0), math.Min(float64(m[3]*(rc.Y+rc.H))+m[5], h)
	if !(x0 < x1 && y0 < y1) {
		return true
	}
	col := render.RGBA(c.R, c.G, c.B, c.A)
	inX0, inX1 := int(math.Ceil(x0)), int(math.Floor(x1))
	for y := int(y0); float64(y) < y1; y++ {
		cy := span(float64(y), y0, y1)
		row := pm.Pix8[y*pm.Stride:]
		for x := int(x0); float64(x) < x1; x++ {
			if x == inX0 && inX0 < inX1 {
				cover(row[4*inX0:4*inX1], col, coverage(cy))
				x = inX1 - 1
				continue
			}
			cover(row[4*x:4*x+4], col, coverage(cy*span(float64(x), x0, x1)))
		}
	}
	return true
}

func coverage(v float64) uint8 { return uint8(math.Round(v * 255)) }

func cover(px []byte, col render.Color, k uint8) {
	if k == 0 {
		return
	}
	src := col.Scale(k)
	if src.A() == 255 {
		out := src.Straight()
		copy(px, out[:])
		for n := 4; n < len(px); n *= 2 {
			copy(px[n:], px[:n])
		}
		return
	}
	var in, out [4]byte
	for i := 0; i < len(px); i += 4 {
		p := px[i : i+4 : i+4]
		if i == 0 || [4]byte(p) != in {
			in = [4]byte(p)
			out = src.Over(render.RGBA(p[0], p[1], p[2], p[3])).Straight()
		}
		copy(p, out[:])
	}
}

func span(at, from, to float64) float64 {
	return math.Min(at+1, to) - math.Max(at, from)
}

func rectOf(pts [][2]float64) (onerender.Rect, bool) {
	if len(pts) != 4 {
		return onerender.Rect{}, false
	}
	x0, y0 := math.Min(pts[0][0], pts[2][0]), math.Min(pts[0][1], pts[2][1])
	x1, y1 := math.Max(pts[0][0], pts[2][0]), math.Max(pts[0][1], pts[2][1])
	for i, p := range pts {
		q := pts[(i+1)%4]
		if p[0] != q[0] && p[1] != q[1] {
			return onerender.Rect{}, false
		}
		if (p[0] != x0 && p[0] != x1) || (p[1] != y0 && p[1] != y1) {
			return onerender.Rect{}, false
		}
	}
	return onerender.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, true
}
