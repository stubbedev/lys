package raster

import (
	"image"
	"math"

	"github.com/stubbedev/lys/lib/third_party/onerender"
	"recursiveai.org/go/oneimage"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// toPlane reads a layer as premultiplied float RGBA.
func toPlane(ly *layer) []float32 {
	w, h := ly.w, ly.h
	p := make([]float32, w*h*4)
	for y := 0; y < h; y++ {
		row := ly.pm.Pix8[y*ly.pm.Stride:]
		for x := 0; x < w; x++ {
			a := float32(row[4*x+3]) / 255
			o := (y*w + x) * 4
			p[o], p[o+1], p[o+2], p[o+3] = float32(row[4*x])/255*a, float32(row[4*x+1])/255*a, float32(row[4*x+2])/255*a, a
		}
	}
	return p
}

// fromPlane writes a premultiplied float plane back as straight 8-bit pixels.
func fromPlane(ly *layer, p []float32) {
	w, h := ly.w, ly.h
	q := func(v float32) uint8 {
		if !(v > 0) {
			return 0
		}
		if v >= 1 {
			return 255
		}
		return uint8(math.Floor(float64(float64(v)*255) + 0.5))
	}
	for y := 0; y < h; y++ {
		row := ly.pm.Pix8[y*ly.pm.Stride:]
		for x := 0; x < w; x++ {
			o := (y*w + x) * 4
			a := p[o+3]
			if !(a > 0) {
				row[4*x], row[4*x+1], row[4*x+2], row[4*x+3] = 0, 0, 0, 0
				continue
			}
			if a > 1 {
				a = 1
			}
			row[4*x], row[4*x+1], row[4*x+2], row[4*x+3] = q(p[o]/a), q(p[o+1]/a), q(p[o+2]/a), q(a)
		}
	}
}

func clamp01(v float64) float64 {
	if !(v > 0) {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// applyFilters runs a filter chain (Filter Effects 1 section 5) over a layer.
func (r *renderer) applyFilters(ly *layer, ops []onerender.FilterOp) {
	r.applyFiltersEdge(ly, ops, false)
}

func (r *renderer) applyFiltersEdge(ly *layer, ops []onerender.FilterOp, clamp bool) {
	if ly == nil || len(ops) == 0 {
		return
	}
	w, h := ly.w, ly.h
	p := toPlane(ly)
	sx, sy := r.scales()
	m := r.st.m
	for _, op := range ops {
		switch op.Kind {
		case onerender.FilterSVG:
			fromPlane(ly, p)
			r.applySVGFilter(ly, op)
			p = toPlane(ly)
		case onerender.FilterBlur:
			blurPlane(p, w, h, 4, op.A*sx, op.A*sy, clamp)
		case onerender.FilterDropShadow:
			dx := math.Floor(float64((float64(op.A*m[0])+float64(op.B*m[2]))*r.dpr) + 0.5)
			dy := math.Floor(float64((float64(op.A*m[1])+float64(op.B*m[3]))*r.dpr) + 0.5)
			sh := make([]float32, w*h*4)
			c := op.Color
			for y := 0; y < h; y++ {
				for x := 0; x < w; x++ {
					ox, oy := x-int(dx), y-int(dy)
					if ox < 0 || oy < 0 || ox >= w || oy >= h {
						continue
					}
					a := p[(oy*w+ox)*4+3] * c.A
					o := (y*w + x) * 4
					sh[o], sh[o+1], sh[o+2], sh[o+3] = c.R*a, c.G*a, c.B*a, a
				}
			}
			blurPlane(sh, w, h, 4, op.C*sx, op.C*sy, false)
			for k := 0; k < w*h; k++ {
				o := k * 4
				ia := 1 - p[o+3]
				p[o], p[o+1], p[o+2], p[o+3] = p[o]+float32(sh[o]*ia), p[o+1]+float32(sh[o+1]*ia), p[o+2]+float32(sh[o+2]*ia), p[o+3]+float32(sh[o+3]*ia)
			}
		default:
			colorFilter(p, op)
		}
	}
	fromPlane(ly, p)
}

// colorFilter applies one colour function to a premultiplied plane.
func colorFilter(p []float32, op onerender.FilterOp) {
	a := op.A
	var mx [9]float64
	haveMx := false
	switch op.Kind {
	case onerender.FilterGrayscale:
		a = 1 - clamp01(a)
		mx = [9]float64{0.2126 + float64(0.7874*a), 0.7152 - float64(0.7152*a), 0.0722 - float64(0.0722*a),
			0.2126 - float64(0.2126*a), 0.7152 + float64(0.2848*a), 0.0722 - float64(0.0722*a),
			0.2126 - float64(0.2126*a), 0.7152 - float64(0.7152*a), 0.0722 + float64(0.9278*a)}
		haveMx = true
	case onerender.FilterSepia:
		a = 1 - clamp01(a)
		mx = [9]float64{0.393 + float64(0.607*a), 0.769 - float64(0.769*a), 0.189 - float64(0.189*a),
			0.349 - float64(0.349*a), 0.686 + float64(0.314*a), 0.168 - float64(0.168*a),
			0.272 - float64(0.272*a), 0.534 - float64(0.534*a), 0.131 + float64(0.869*a)}
		haveMx = true
	case onerender.FilterSaturate:
		s := math.Max(0, a)
		mx = [9]float64{0.213 + float64(0.787*s), 0.715 - float64(0.715*s), 0.072 - float64(0.072*s),
			0.213 - float64(0.213*s), 0.715 + float64(0.285*s), 0.072 - float64(0.072*s),
			0.213 - float64(0.213*s), 0.715 - float64(0.715*s), 0.072 + float64(0.928*s)}
		haveMx = true
	case onerender.FilterHueRotate:
		sn, cs := gomath.Sincos(a)
		mx = [9]float64{0.213 + float64(cs*0.787) - float64(sn*0.213), 0.715 - float64(cs*0.715) - float64(sn*0.715), 0.072 - float64(cs*0.072) + float64(sn*0.928),
			0.213 - float64(cs*0.213) + float64(sn*0.143), 0.715 + float64(cs*0.285) + float64(sn*0.140), 0.072 - float64(cs*0.072) - float64(sn*0.283),
			0.213 - float64(cs*0.213) - float64(sn*0.787), 0.715 - float64(cs*0.715) + float64(sn*0.715), 0.072 + float64(cs*0.928) + float64(sn*0.072)}
		haveMx = true
	}
	n := len(p) / 4
	for k := 0; k < n; k++ {
		o := k * 4
		al := float64(p[o+3])
		if al <= 0 && op.Kind != onerender.FilterBrightness && op.Kind != onerender.FilterContrast && op.Kind != onerender.FilterInvert {
			continue
		}
		var r, g, b float64
		if al > 0 {
			r, g, b = float64(p[o])/al, float64(p[o+1])/al, float64(p[o+2])/al
		}
		switch {
		case haveMx:
			r, g, b = clamp01(float64(mx[0]*r)+float64(mx[1]*g)+float64(mx[2]*b)), clamp01(float64(mx[3]*r)+float64(mx[4]*g)+float64(mx[5]*b)), clamp01(float64(mx[6]*r)+float64(mx[7]*g)+float64(mx[8]*b))
		case op.Kind == onerender.FilterBrightness:
			r, g, b = clamp01(r*a), clamp01(g*a), clamp01(b*a)
		case op.Kind == onerender.FilterContrast:
			f := func(c float64) float64 { return clamp01(float64(c*a) + (float64(-0.5*a) + 0.5)) }
			r, g, b = f(r), f(g), f(b)
		case op.Kind == onerender.FilterInvert:
			t := clamp01(a)
			f := func(c float64) float64 { return float64(c*(1-t)) + float64((1-c)*t) }
			r, g, b = f(r), f(g), f(b)
		case op.Kind == onerender.FilterOpacity:
			al *= clamp01(a)
		}
		if al <= 0 {
			p[o], p[o+1], p[o+2], p[o+3] = 0, 0, 0, 0
			continue
		}
		p[o], p[o+1], p[o+2], p[o+3] = float32(r*al), float32(g*al), float32(b*al), float32(al)
	}
}

// filterRegion is the device area a filter layer covers: what the scope can
// paint, widened by the chain's reach.
func (r *renderer) filterRegion(i int, ops []onerender.FilterOp) image.Rectangle {
	var out float64
	for _, o := range ops {
		switch o.Kind {
		case onerender.FilterBlur:
			out += float64(3 * o.A)
		case onerender.FilterDropShadow:
			out += float64(3*o.C) + math.Max(math.Abs(o.A), math.Abs(o.B))
		}
	}
	reach := int(math.Ceil(out*r.dpr)) + 2
	reg := r.deviceRect(r.layerB[i])
	if r.st.pr != nil {
		return reg.Intersect(inflate(r.st.clip.rect, reach))
	}
	lim := inflate(r.st.clip.rect, reach).Intersect(inflate(r.view, reach))
	return reg.Intersect(lim)
}

// applyMask multiplies a layer's alpha by the combined mask coverage.
func (r *renderer) applyMask(ly *layer, acc []float32, reg image.Rectangle) {
	if ly == nil || len(acc) < ly.w*ly.h {
		return
	}
	for y := 0; y < ly.h; y++ {
		row := ly.pm.Pix8[y*ly.pm.Stride:]
		for x := 0; x < ly.w; x++ {
			a := float64(float64(row[4*x+3]) * float64(acc[y*ly.w+x]))
			row[4*x+3] = uint8(math.Floor(a + 0.5))
		}
	}
}

// combineMask folds one mask layer into the coverage so far (CSS Masking 1
// section 6.2): coverage c of the new layer over acc below it.
func combineMask(acc []float32, reg image.Rectangle, ly *layer, mode onerender.MaskMode, comp onerender.MaskComposite) {
	if ly == nil || len(acc) < ly.w*ly.h {
		return
	}
	for y := 0; y < ly.h; y++ {
		row := ly.pm.Pix8[y*ly.pm.Stride:]
		for x := 0; x < ly.w; x++ {
			a := float64(row[4*x+3]) / 255
			c := a
			if mode == onerender.MaskLuminance {
				lum := (float64(0.2126*float64(row[4*x])) + float64(0.7152*float64(row[4*x+1])) + float64(0.0722*float64(row[4*x+2]))) / 255
				c = lum * a
			}
			b := float64(acc[y*ly.w+x])
			var v float64
			switch comp {
			case onerender.MaskCompositeAdd:
				v = c + float64(b*(1-c))
			case onerender.MaskCompositeSubtract:
				v = c * (1 - b)
			case onerender.MaskCompositeIntersect:
				v = c * b
			default:
				v = float64(c*(1-b)) + float64(b*(1-c))
			}
			acc[y*ly.w+x] = float32(v)
		}
	}
}

// drawBackdrop replaces the pixels behind a rounded rectangle with the
// filtered pixels (Filter Effects 2 section 2).
func (r *renderer) drawBackdrop(i int, it *onerender.Item) {
	ops := r.l.FilterOf(i)
	if len(ops) == 0 {
		return
	}
	if r.st.pr != nil {
		// Inside a projected plane there is no backdrop yet: the pixels behind
		// the element are on the layer the plane is warped onto, so the
		// filter waits for the warp.
		for k := len(r.stack) - 1; k >= 0; k-- {
			if r.stack[k].pr == r.st.pr {
				r.stack[k].backdrops = append(r.stack[k].backdrops, planeBackdrop{rect: r.matrixBounds(it.Rect), ops: ops})
				break
			}
		}
		return
	}
	src := r.backdropSource(it.Node)
	reg := r.localBounds(it.Rect).Intersect(r.st.clip.rect).Intersect(r.cur.rect()).Intersect(src.rect())
	if reg.Empty() {
		return
	}
	var out float64
	for _, o := range ops {
		if o.Kind == onerender.FilterBlur {
			out += float64(3 * o.A)
		}
	}
	ext := reg // the backdrop image is the pixels inside the border box alone (Filter Effects 2 section 2)
	_ = out
	if ext.Dx()*ext.Dy() > r.maxLive {
		r.fail(errLayer)
		return
	}
	tmp := oneimage.NewPixmap(image.Rect(0, 0, ext.Dx(), ext.Dy()), oneimage.NRGBA8)
	for y := 0; y < ext.Dy(); y++ {
		row := src.pm.Pix8[(ext.Min.Y-src.y0+y)*src.pm.Stride+(ext.Min.X-src.x0)*4:]
		copy(tmp.Pix8[y*tmp.Stride:y*tmp.Stride+ext.Dx()*4], row[:ext.Dx()*4])
	}
	ly := &layer{pm: tmp, x0: ext.Min.X, y0: ext.Min.Y, w: ext.Dx(), h: ext.Dy()}
	r.applyFiltersEdge(ly, ops, true)
	rc := ext.Sub(image.Pt(r.cur.x0, r.cur.y0))
	br := &layerBrush{pm: tmp, ox: rc.Min.X, oy: rc.Min.Y, w: ly.w, h: ly.h}
	var shape oneimage.Path
	if it.Radii.IsZero() {
		shape = rectPath(it.Rect)
	} else {
		shape = rrectPath(it.Rect, it.Radii)
	}
	// Filter Effects 2 section 2: the filtered backdrop is composited over the
	// original with source-over, so a filter that lowers alpha lets the
	// unfiltered backdrop show through.
	r.fill(shape, onerender.FillNonZero, br, it.Rect, nil)
}

// backdropSource is the layer a backdrop filter reads its backdrop from: the
// current one, unless the element's own group or filter opened it, which
// makes the element a backdrop root for what it contains but not for its own
// backdrop filter (Filter Effects 2 section 3.1), and so does its mask; that reads the layer
// beneath the element.
func (r *renderer) backdropSource(node onerender.NodeID) *layer {
	src := r.cur
	for k := len(r.stack) - 1; k >= 0; k-- {
		f := &r.stack[k]
		if f.lay == nil {
			continue
		}
		if (f.kind != onerender.ItemPushGroup && f.kind != onerender.ItemPushFilter && f.kind != onerender.ItemPushMask) || r.l.Item(f.idx).Node != node {
			break
		}
		if f.parent != nil {
			src = f.parent
		}
	}
	return src
}
