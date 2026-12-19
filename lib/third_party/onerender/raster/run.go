package raster

import (
	"image"
	"image/color"
	"math"

	"github.com/stubbedev/lys/lib/third_party/onerender"
	"recursiveai.org/go/oneimage"
)

// run walks the list once, front to back in paint order, with an explicit
// stack of open scopes.
func (r *renderer) run() {
	items := r.l.Items()
	for i := 0; i < len(items) && r.err == nil; i++ {
		if r.ctx != nil && i&63 == 0 {
			if err := r.ctx.Err(); err != nil {
				r.fail(err)
				break
			}
		}
		it := &items[i]
		switch k := it.Kind; {
		case k.IsPush():
			if !r.open(i, it) {
				if m := int(it.Match); m > i {
					i = m
				}
			}
		case k.IsPop():
			r.close(i, it)
		default:
			if !(it.Root.W > 0 && it.Root.H > 0) || r.st.clip.rect.Empty() {
				continue
			}
			if k != onerender.ItemBackdropFilter && r.st.pr == nil && r.deviceRect(it.Root).Intersect(r.st.clip.rect).Intersect(r.cur.rect()).Empty() {
				continue
			}
			r.leaf(i, it)
		}
	}
	// Scopes left open by a stopped run give back their layers.
	r.stack = r.stack[:0]
}

func (r *renderer) leaf(i int, it *onerender.Item) {
	switch it.Kind {
	case onerender.ItemFillRect, onerender.ItemFillRoundedRect, onerender.ItemFillPath:
		r.drawFill(i, it)
	case onerender.ItemBorder:
		r.drawBorder(i, it)
	case onerender.ItemBoxShadow:
		r.drawShadow(i, it)
	case onerender.ItemImage:
		r.drawImage(i, it)
	case onerender.ItemGlyphRun:
		r.drawRun(i, it)
	case onerender.ItemSVG:
		r.drawSVG(i, it)
	case onerender.ItemBackdropFilter:
		r.drawBackdrop(i, it)
	}
}

func (r *renderer) push(f frame) { r.stack = append(r.stack, f) }

// open starts a scope; false means nothing inside can show, so the caller
// skips to the matching pop.
func (r *renderer) open(i int, it *onerender.Item) bool {
	f := frame{kind: it.Kind, idx: i, saved: r.st, parent: r.cur}
	switch it.Kind {
	case onerender.ItemBeginTag, onerender.ItemPushHost:
		r.push(f)
		return true
	case onerender.ItemPushClipRect, onerender.ItemPushClipRRect, onerender.ItemPushClipPath:
		if r.st.pr == nil && r.deviceRect(r.bounds[i]).Intersect(r.st.clip.rect).Empty() {
			return false
		}
		r.push(f)
		r.applyClip(i, it)
		return true
	case onerender.ItemPushTransform:
		r.push(f)
		r.st.m = oneimage.Matrix3x2(it.Matrix).Mul(r.st.m)
		r.devValid = false
		return true
	case onerender.ItemPushTransform3D:
		return r.openProjection(i, it, f)
	case onerender.ItemPushGroup:
		if r.st.pr == nil && r.deviceRect(r.bounds[i]).Intersect(r.st.clip.rect).Empty() {
			return false
		}
		f.opacity, f.blend = it.Opacity, it.Blend
		if it.Opacity >= 1 && it.Blend == onerender.BlendNormal && !r.blendsInside(i, it) {
			r.push(f)
			return true
		}
		return r.openLayer(f, r.groupRegion(i))
	case onerender.ItemPushFilter:
		ops := r.l.FilterOf(i)
		f.ops = ops
		return r.openLayer(f, r.filterRegion(i, ops))
	case onerender.ItemPushMask:
		reg := r.groupRegion(i)
		if !r.openLayer(f, reg) {
			return false
		}
		top := &r.stack[len(r.stack)-1]
		top.region = reg
		top.acc = make([]float32, reg.Dx()*reg.Dy())
		return true
	case onerender.ItemPushMaskLayer:
		if len(r.stack) == 0 || r.stack[len(r.stack)-1].kind != onerender.ItemPushMask {
			return false
		}
		mf := &r.stack[len(r.stack)-1]
		f.mode, f.comp = it.Mode, it.Composite
		f.parent = mf.lay
		return r.openLayerIn(f, mf.region, mf.lay)
	}
	return false
}

// blendsInside reports whether a blending item sits inside the scope opened at
// i. Compositing 1 section 3.1: an isolated group blends its contents against
// a transparent backdrop, not against what the page painted before it.
func (r *renderer) blendsInside(i int, it *onerender.Item) bool {
	m := int(it.Match)
	if m <= i || m >= len(r.blenders) {
		return false
	}
	return r.blenders[m] > r.blenders[i+1]
}

func (r *renderer) groupRegion(i int) image.Rectangle {
	if r.st.pr != nil {
		return r.deviceRect(r.layerB[i]).Intersect(r.st.clip.rect).Intersect(r.cur.rect())
	}
	return r.deviceRect(r.bounds[i]).Intersect(r.st.clip.rect).Intersect(r.cur.rect())
}

// openLayer pushes a frame with a fresh layer over reg; false when the layer
// would be empty or a limit stopped it.
func (r *renderer) openLayer(f frame, reg image.Rectangle) bool {
	return r.openLayerIn(f, reg, r.cur)
}

func (r *renderer) openLayerIn(f frame, reg image.Rectangle, parent *layer) bool {
	if reg.Empty() {
		return false
	}
	ly, cost := r.newLayer(reg)
	if ly == nil {
		return false
	}
	f.lay, f.cost, f.parent = ly, cost, parent
	r.push(f)
	r.setLayer(ly)
	// The enclosing clip applies once, when the layer is composited.
	r.st.clip = clipState{rect: reg}
	return true
}

func (r *renderer) close(i int, it *onerender.Item) {
	if len(r.stack) == 0 {
		return
	}
	f := r.stack[len(r.stack)-1]
	r.stack = r.stack[:len(r.stack)-1]
	switch f.kind {
	case onerender.ItemPushGroup:
		if f.lay != nil {
			r.finishLayer(&f)
			r.composite(f.lay, f.opacity, f.blend)
		}
	case onerender.ItemPushFilter:
		r.finishLayer(&f)
		r.applyFilters(f.lay, f.ops)
		r.composite(f.lay, 1, onerender.BlendNormal)
	case onerender.ItemPushMask:
		r.finishLayer(&f)
		r.applyMask(f.lay, f.acc, f.region)
		r.composite(f.lay, 1, onerender.BlendNormal)
	case onerender.ItemPushMaskLayer:
		r.finishLayer(&f)
		if len(r.stack) > 0 {
			mf := &r.stack[len(r.stack)-1]
			comp := f.comp
			if mf.folded == 0 {
				comp = onerender.MaskCompositeAdd
			}
			mf.folded++
			combineMask(mf.acc, mf.region, f.lay, f.mode, comp)
		}
	case onerender.ItemPushTransform3D:
		if f.lay != nil {
			r.closeProjection(&f)
		} else {
			r.setState(f.saved)
			r.setLayer(f.parent)
		}
	default:
		r.setState(f.saved)
		r.setLayer(f.parent)
	}
}

// finishLayer returns to the layer and state around a scope.
func (r *renderer) finishLayer(f *frame) {
	r.live -= f.cost
	r.setState(f.saved)
	r.setLayer(f.parent)
}

// applyClip narrows the clip by the shape of a clip push.
func (r *renderer) applyClip(i int, it *onerender.Item) {
	var p oneimage.Path
	var err error
	rule := oneimage.FillNonZero
	switch it.Kind {
	case onerender.ItemPushClipRect:
		if rc, ok := r.pixelAligned(it.Rect); ok {
			r.intersectRect(rc)
			return
		}
		p, err = oneimage.RectPath(it.Rect.X, it.Rect.Y, it.Rect.W, it.Rect.H)
	case onerender.ItemPushClipRRect:
		if it.Radii.IsZero() {
			if rc, ok := r.pixelAligned(it.Rect); ok {
				r.intersectRect(rc)
				return
			}
			p, err = oneimage.RectPath(it.Rect.X, it.Rect.Y, it.Rect.W, it.Rect.H)
		} else {
			p = rrectPath(it.Rect, it.Radii)
		}
	default:
		p = convertPath(r.l.PathOf(i))
		if it.Rule == onerender.FillEvenOdd {
			rule = oneimage.FillEvenOdd
		}
	}
	if err != nil || !(it.Kind == onerender.ItemPushClipPath || (it.Rect.W > 0 && it.Rect.H > 0)) {
		r.st.clip.rect = image.Rectangle{}
		return
	}
	// To surface device pixels.
	m := r.st.m.Mul(oneimage.ScaleMatrix(r.dpr, r.dpr))
	dp := p.Transform(m)
	if rule == oneimage.FillEvenOdd {
		if q, e := dp.Resolve(oneimage.FillEvenOdd); e == nil {
			dp = q
		}
	}
	b, ok := dp.Bounds()
	if !ok {
		r.st.clip.rect = image.Rectangle{}
		return
	}
	bb := image.Rect(int(math.Floor(b.Min.X)), int(math.Floor(b.Min.Y)), int(math.Ceil(b.Max.X)), int(math.Ceil(b.Max.Y)))
	nr := r.st.clip.rect.Intersect(bb)
	if nr.Empty() || dp.IsEmpty() {
		r.st.clip.rect = image.Rectangle{}
		return
	}
	if cur := r.st.clip; cur.path != nil {
		q, e := cur.path.Intersect(dp)
		if e != nil {
			return
		}
		dp = q
	}
	r.st.clip = clipState{rect: nr, path: &dp}
	r.setLayer(r.cur.crop(nr))
}

func (r *renderer) intersectRect(rc image.Rectangle) {
	c := r.st.clip
	c.rect = c.rect.Intersect(rc)
	if c.rect.Empty() {
		c.rect = image.Rectangle{}
		c.path = nil
	}
	r.st.clip = c
	r.setLayer(r.cur.crop(c.rect))
}

// pixelAligned reports whether a local rectangle lands exactly on device
// pixel edges under the current matrix, and returns it.
func (r *renderer) pixelAligned(rc onerender.Rect) (image.Rectangle, bool) {
	m := r.st.m
	if m[1] != 0 || m[2] != 0 {
		return image.Rectangle{}, false
	}
	x0, y0 := (float64(m[0]*rc.X)+m[4])*r.dpr, (float64(m[3]*rc.Y)+m[5])*r.dpr
	x1, y1 := (float64(m[0]*(rc.X+rc.W))+m[4])*r.dpr, (float64(m[3]*(rc.Y+rc.H))+m[5])*r.dpr
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	const eps = 1e-6
	in := func(v float64) (int, bool) {
		n := math.Floor(v + 0.5)
		return int(n), math.Abs(v-n) < eps && math.Abs(n) < 1<<28
	}
	a, ok1 := in(x0)
	b, ok2 := in(y0)
	c, ok3 := in(x1)
	d, ok4 := in(y1)
	if !(ok1 && ok2 && ok3 && ok4) {
		return image.Rectangle{}, false
	}
	return image.Rect(a, b, c, d), true
}

// composite draws a layer onto the current layer with opacity and blend mode,
// inside the clip in force.
func (r *renderer) composite(ly *layer, opacity float64, blend onerender.BlendMode) {
	if ly == nil || r.err != nil {
		return
	}
	rc := ly.rect().Sub(image.Pt(r.cur.x0, r.cur.y0))
	br := &layerBrush{pm: ly.pm, ox: rc.Min.X, oy: rc.Min.Y, w: ly.w, h: ly.h}
	o := []oneimage.DrawOption{}
	if opacity < 1 {
		o = append(o, oneimage.WithDrawOpacity(opacity))
	}
	if blend == onerender.BlendPlusLighter {
		o = append(o, oneimage.WithDrawComposition(oneimage.CompPlus))
	} else if blend != onerender.BlendNormal {
		o = append(o, oneimage.WithDrawBlend(blendMode(blend)))
	}
	var edge []edgePixel
	if blend != onerender.BlendNormal && blend != onerender.BlendPlusLighter && r.st.clip.path != nil {
		edge = r.hardenClipEdge(rc)
	}
	r.fillDevice(rectPathPx(rc), br, rc, o...)
	r.restoreEdge(edge)
}

// edgePixel is a backdrop pixel whose alpha was raised for one blend.
type edgePixel struct {
	off   int
	alpha uint8
}

// hardenClipEdge handles a blend under an anti-aliased clip. The backdrop
// there often ends at the very edge the clip follows (an overflow clip over
// its own box), so its partial alpha and the clip's coverage describe the
// same sliver of the pixel. Applied independently they cover it twice and
// the blended source shows through as a seam. Backdrop pixels whose alpha
// matches the clip coverage are made opaque for the blend, so the clip
// coverage applies once, and get their alpha back afterwards.
//
// The slack of 24/255 is a measured allowance for the rounding of two
// coverage computations of one edge, not a derived bound. Applying the clip
// once at the composite instead (blending in a copy of the backdrop and
// replacing the backdrop through the clip in proportion to its coverage) was
// tried and does not hold: the blended layer was itself drawn under the same
// clip, so its own alpha along the edge counts a third time, and an edge pixel
// ends up too opaque (236 pixels of mix-blend-mode-rotated-clip differ by up
// to 48). A principled form needs the layer to know which clips it was drawn
// under, which the renderer does not track.
func (r *renderer) hardenClipEdge(rc image.Rectangle) []edgePixel {
	reg := rc.Add(image.Pt(r.cur.x0, r.cur.y0)).Intersect(r.st.clip.rect).Intersect(r.cur.rect())
	if reg.Empty() {
		return nil
	}
	cov := oneimage.NewPixmap(image.Rect(0, 0, reg.Dx(), reg.Dy()), oneimage.NRGBA8)
	p := r.st.clip.path.Translate(float64(-reg.Min.X), float64(-reg.Min.Y))
	if cov.FillPath(oneimage.SolidBrush(color.NRGBA{0, 0, 0, 255}), p) != nil {
		return nil
	}
	const slack = 24
	var out []edgePixel
	pix := r.cur.pm.Pix8
	for y := 0; y < reg.Dy(); y++ {
		crow := cov.Pix8[y*cov.Stride:]
		base := (reg.Min.Y-r.cur.y0+y)*r.cur.pm.Stride + (reg.Min.X-r.cur.x0)*4
		for x := 0; x < reg.Dx(); x++ {
			c, i := int(crow[4*x+3]), base+4*x+3
			b := int(pix[i])
			if b == 0 || b == 255 || c == 0 || c == 255 || b-c > slack || c-b > slack {
				continue
			}
			out = append(out, edgePixel{i, uint8(b)})
			pix[i] = 255
		}
	}
	return out
}

func (r *renderer) restoreEdge(e []edgePixel) {
	pix := r.cur.pm.Pix8
	for _, p := range e {
		pix[p.off] = p.alpha
	}
}

func blendMode(b onerender.BlendMode) oneimage.BlendMode {
	switch b {
	case onerender.BlendMultiply:
		return oneimage.BlendMultiply
	case onerender.BlendScreen:
		return oneimage.BlendScreen
	case onerender.BlendOverlay:
		return oneimage.BlendOverlay
	case onerender.BlendDarken:
		return oneimage.BlendDarken
	case onerender.BlendLighten:
		return oneimage.BlendLighten
	case onerender.BlendColorDodge:
		return oneimage.BlendColorDodge
	case onerender.BlendColorBurn:
		return oneimage.BlendColorBurn
	case onerender.BlendHardLight:
		return oneimage.BlendHardLight
	case onerender.BlendSoftLight:
		return oneimage.BlendSoftLight
	case onerender.BlendDifference:
		return oneimage.BlendDifference
	case onerender.BlendExclusion:
		return oneimage.BlendExclusion
	case onerender.BlendHue:
		return oneimage.BlendHue
	case onerender.BlendSaturation:
		return oneimage.BlendSaturation
	case onerender.BlendColor:
		return oneimage.BlendColor
	case onerender.BlendLuminosity:
		return oneimage.BlendLuminosity
	}
	return oneimage.BlendNormal
}

// layerBrush reads a layer's pixels as a brush; pixels outside it are
// transparent.
type layerBrush struct {
	pm     *oneimage.Pixmap
	ox, oy int
	w, h   int
}

func (b *layerBrush) FillRow(x, y int, rgba []float32) {
	n := len(rgba) / 4
	ly := y - b.oy
	if ly < 0 || ly >= b.h {
		clear(rgba)
		return
	}
	row := b.pm.Pix8[ly*b.pm.Stride:]
	for i := 0; i < n; i++ {
		lx := x + i - b.ox
		if lx < 0 || lx >= b.w {
			rgba[4*i], rgba[4*i+1], rgba[4*i+2], rgba[4*i+3] = 0, 0, 0, 0
			continue
		}
		p := row[4*lx : 4*lx+4]
		const k = 1.0 / 255
		rgba[4*i], rgba[4*i+1], rgba[4*i+2], rgba[4*i+3] = float32(p[0])*k, float32(p[1])*k, float32(p[2])*k, float32(p[3])*k
	}
}
