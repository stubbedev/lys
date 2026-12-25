package raster

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/stubbedev/lys/lib/third_party/onerender"
	"recursiveai.org/go/oneimage"
	"recursiveai.org/go/oneimage/svg"
)

var errLayer = fmt.Errorf("%w: a shadow or layer is larger than the layer budget", ErrLimit)

// tex is a straight-alpha RGBA image the brushes sample.
type tex struct {
	w, h int
	pix  []uint8
	// lasts says that the pixels outlive the drawing.
	lasts bool
}

type imgKey struct {
	h     onerender.ImageHandle
	fx    int
	w, h2 int
}

type imgEntry struct {
	t   *tex
	svg bool
	ok  bool
}

// texture returns the pixels of an image handle at their natural size.
func (r *renderer) texture(h onerender.ImageHandle) *tex {
	k := imgKey{h: h}
	if r.images == nil {
		r.images = map[imgKey]*imgEntry{}
	}
	if e, ok := r.images[k]; ok {
		if e.ok && !e.svg {
			return e.t
		}
		return nil
	}
	e := &imgEntry{}
	r.images[k] = e
	if r.opt == nil || r.opt.Images == nil {
		return nil
	}
	w, hh, px, ok := r.opt.Images.ImagePixels(h)
	if ok && w > 0 && hh > 0 && len(px) >= w*hh*4 {
		e.t, e.ok = &tex{w: w, h: hh, pix: px}, true
		return e.t
	}
	return nil
}

// picture returns the pixels of a [PictureDrawer]'s image drawn w by h device
// pixels large, nil while there are none, and the part of them the item shows;
// false for an image of another source. The pixels behind a handle are the
// same for the whole drawing, so their texture is made once.
func (r *renderer) picture(d *onerender.ImageData, w, h float64) (*tex, onerender.Rect, bool) {
	pd, ok := r.opt.Images.(PictureDrawer)
	if !ok {
		return nil, onerender.Rect{}, false
	}
	pic, ok := pd.PictureToDraw(d, w, h)
	if !ok || pic.Pix == nil {
		return nil, onerender.Rect{}, ok
	}
	k := imgKey{h: d.Image}
	e, found := r.images[k]
	if !found {
		if r.images == nil {
			r.images = map[imgKey]*imgEntry{}
		}
		e = &imgEntry{t: &tex{w: pic.W, h: pic.H, pix: pic.Pix, lasts: true}, ok: true}
		r.images[k] = e
	}
	return e.t, pic.Src, true
}

// svgDoc parses the SVG behind a handle once.
type svgEntry struct {
	doc *svg.Document
	nw  float64
	nh  float64
	ok  bool
}

func (r *renderer) svgFor(h onerender.ImageHandle) *svgEntry {
	if r.svgs == nil {
		r.svgs = map[onerender.ImageHandle]*svgEntry{}
	}
	if e, ok := r.svgs[h]; ok {
		return e
	}
	e := &svgEntry{}
	r.svgs[h] = e
	if ss, ok := r.opt.pixelSource().(SVGSource); ok {
		if data, ok := ss.ImageSVG(h); ok {
			if d, err := svg.Parse(stripPlainDoctype(data), r.svgFontOptions(string(data))...); err == nil {
				e.doc = d
				e.nw, e.nh = d.Size()
				e.ok = e.nw > 0 && e.nh > 0
			}
		}
	}
	return e
}

func (o *Options) pixelSource() PixelSource {
	if o == nil {
		return nil
	}
	return o.Images
}

// reduce box-averages a rectangle of t down by whole factors fx and fy,
// premultiplied.
func reduce(t *tex, x0, y0, w, h, fx, fy int) *tex {
	nw, nh := (w+fx-1)/fx, (h+fy-1)/fy
	out := &tex{w: nw, h: nh, pix: make([]uint8, nw*nh*4)}
	for y := 0; y < nh; y++ {
		for x := 0; x < nw; x++ {
			var sr, sg, sb, sa, n float64
			for yy := y * fy; yy < min((y+1)*fy, h); yy++ {
				for xx := x * fx; xx < min((x+1)*fx, w); xx++ {
					p := t.pix[((y0+yy)*t.w+x0+xx)*4:]
					a := float64(p[3])
					sr += float64(float64(p[0]) * a)
					sg += float64(float64(p[1]) * a)
					sb += float64(float64(p[2]) * a)
					sa += a
					n++
				}
			}
			o := out.pix[(y*nw+x)*4:]
			if sa > 0 {
				o[0] = uint8(math.Floor(sr/sa + 0.5))
				o[1] = uint8(math.Floor(sg/sa + 0.5))
				o[2] = uint8(math.Floor(sb/sa + 0.5))
				o[3] = uint8(math.Floor(sa/n + 0.5))
			}
		}
	}
	return out
}

// imageBrush samples a texture through the mapping from layer pixels to the
// item's local space.
type imageBrush struct {
	t        *tex
	inv      m32
	dst      onerender.Rect // the destination rectangle in local space
	sx0, sy0 float64        // source rectangle in texture pixels
	sw, sh   float64
	smooth   bool
	tiled    bool
	pw, ph   float64 // tile pitch (width + gap) in local units
}

func (b *imageBrush) FillRow(x, y int, rgba []float32) {
	n := len(rgba) / 4
	for i := 0; i < n; i++ {
		px, py := float64(x+i)+0.5, float64(y)+0.5
		lx := float64(px*b.inv[0]) + float64(py*b.inv[2]) + b.inv[4]
		ly := float64(px*b.inv[1]) + float64(py*b.inv[3]) + b.inv[5]
		dx, dy := lx-b.dst.X, ly-b.dst.Y
		if b.tiled {
			dx -= float64(math.Floor(dx/b.pw) * b.pw)
			dy -= float64(math.Floor(dy/b.ph) * b.ph)
			if dx >= b.dst.W || dy >= b.dst.H {
				rgba[4*i], rgba[4*i+1], rgba[4*i+2], rgba[4*i+3] = 0, 0, 0, 0
				continue
			}
		}
		u := b.sx0 + float64(dx/b.dst.W*b.sw)
		v := b.sy0 + float64(dy/b.dst.H*b.sh)
		r, g, bl, a := b.sample(u, v)
		if a > 0 {
			rgba[4*i], rgba[4*i+1], rgba[4*i+2], rgba[4*i+3] = float32(r/a), float32(g/a), float32(bl/a), float32(a)
		} else {
			rgba[4*i], rgba[4*i+1], rgba[4*i+2], rgba[4*i+3] = 0, 0, 0, 0
		}
	}
}

// at reads a texel clamped to the source rectangle, premultiplied, 0..1.
func (b *imageBrush) at(ix, iy int) (r, g, bl, a float64) {
	x0, y0 := int(b.sx0), int(b.sy0)
	x1, y1 := x0+int(math.Round(b.sw))-1, y0+int(math.Round(b.sh))-1
	ix = min(max(ix, x0), x1)
	iy = min(max(iy, y0), y1)
	ix = min(max(ix, 0), b.t.w-1)
	iy = min(max(iy, 0), b.t.h-1)
	p := b.t.pix[(iy*b.t.w+ix)*4:]
	af := float64(p[3]) / 255
	return float64(p[0]) / 255 * af, float64(p[1]) / 255 * af, float64(p[2]) / 255 * af, af
}

func (b *imageBrush) sample(u, v float64) (r, g, bl, a float64) {
	if !b.smooth {
		// A sample exactly on a texel boundary takes the earlier texel, as
		// browsers do (observed in browsers).
		return b.at(int(math.Ceil(u-1e-6))-1, int(math.Ceil(v-1e-6))-1)
	}
	u -= 0.5
	v -= 0.5
	fu, fv := math.Floor(u), math.Floor(v)
	tu, tv := u-fu, v-fv
	ix, iy := int(fu), int(fv)
	r0, g0, b0, a0 := b.at(ix, iy)
	r1, g1, b1, a1 := b.at(ix+1, iy)
	r2, g2, b2, a2 := b.at(ix, iy+1)
	r3, g3, b3, a3 := b.at(ix+1, iy+1)
	mix := func(c0, c1, c2, c3 float64) float64 {
		top := c0 + float64((c1-c0)*tu)
		bot := c2 + float64((c3-c2)*tu)
		return top + float64((bot-top)*tv)
	}
	return mix(r0, r1, r2, r3), mix(g0, g1, g2, g3), mix(b0, b1, b2, b3), mix(a0, a1, a2, a3)
}

func (r *renderer) drawImage(i int, it *onerender.Item) {
	d := r.l.ImageOf(i)
	if r.opt == nil || r.opt.Images == nil || !(it.Rect.W > 0 && it.Rect.H > 0) {
		return
	}
	sx, sy := r.scales()
	var tl *tileSpec
	dst := it.Rect
	if d.Tiled {
		tl = &tileSpec{area: d.TileArea, gap: d.Gap}
	} else {
		dst = r.snapRect(dst)
	}
	t, src, ok := r.picture(d, dst.W*sx, dst.H*sy)
	if !ok {
		src = d.Src
		if t = r.texture(d.Image); t == nil {
			t, src = r.svgTexture(d, it.Rect, sx, sy)
		}
	}
	if t == nil {
		return
	}
	if !(src.W > 0 && src.H > 0) {
		src = onerender.Rect{W: float64(t.w), H: float64(t.h)}
	}
	r.drawTexture(t, src, dst, d.Sampling == onerender.SampleSmooth, tl)
}

// snapRect moves each edge of a local rectangle to the nearest device pixel
// edge when the current transform only scales and moves, as browsers do for
// images; a rotated or skewed image keeps its exact edges.
func (r *renderer) snapRect(rc onerender.Rect) onerender.Rect {
	m := r.st.m
	if m[1] != 0 || m[2] != 0 || !(m[0] > 0) || !(m[3] > 0) {
		return rc
	}
	sx, sy := m[0]*r.dpr, m[3]*r.dpr
	tx, ty := float64(m[4]*r.dpr), float64(m[5]*r.dpr)
	snap := func(v, s, t float64) float64 { return (math.Floor(float64(s*v)+t+0.5) - t) / s }
	x0, x1 := snap(rc.X, sx, tx), snap(rc.X+rc.W, sx, tx)
	y0, y1 := snap(rc.Y, sy, ty), snap(rc.Y+rc.H, sy, ty)
	if !(x1 > x0 && y1 > y0) {
		return rc
	}
	return onerender.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

type tileSpec struct {
	area onerender.Rect
	gap  [2]float64
}

// redKey is a part of a texture, known by where its pixels are, averaged down.
type redKey struct {
	pix          *uint8
	tw           int
	x0, y0, w, h int
	fx, fy       int
}

// Reductions are pictures averaged down for the size they are drawn at, by
// where the pixels they are made of lie: whoever holds those drops them before
// it frees or changes any. The zero value is ready to use.
type Reductions struct{ of map[redKey]*tex }

// Len is how many are kept.
func (r *Reductions) Len() int { return len(r.of) }

// Drop lets go of them all.
func (r *Reductions) Drop() { r.of = nil }

func (r *Reductions) reduce(t *tex, x0, y0, w, h, fx, fy int) *tex {
	key := redKey{&t.pix[0], t.w, x0, y0, w, h, fx, fy}
	if rt, ok := r.of[key]; ok {
		return rt
	}
	if r.of == nil {
		r.of = map[redKey]*tex{}
	}
	rt := reduce(t, x0, y0, w, h, fx, fy)
	r.of[key] = rt
	return rt
}

// drawTexture draws the source rectangle of t (texture pixels) scaled to fill
// dst (local space), edge texels repeating outside the source rectangle. A
// tile spec repeats dst across its area.
func (r *renderer) drawTexture(t *tex, src, dst onerender.Rect, smooth bool, tl *tileSpec) {
	inv, ok := r.devM().Invert()
	if !ok || !(dst.W > 0 && dst.H > 0) {
		return
	}
	sx, sy := r.scales()
	x0 := math.Max(0, math.Min(src.X, float64(t.w)))
	y0 := math.Max(0, math.Min(src.Y, float64(t.h)))
	x1 := math.Max(x0, math.Min(src.X+src.W, float64(t.w)))
	y1 := math.Max(y0, math.Min(src.Y+src.H, float64(t.h)))
	if !(x1 > x0 && y1 > y0) {
		return
	}
	br := &imageBrush{t: t, inv: inv, dst: dst, sx0: x0, sy0: y0, sw: x1 - x0, sh: y1 - y0, smooth: smooth}
	// Source texels per device pixel: average whole blocks first when many
	// of them land on one pixel.
	ex := br.sw / (dst.W * sx)
	ey := br.sh / (dst.H * sy)
	if smooth && (ex >= 2 || ey >= 2) {
		fx, fy := max(1, min(int(ex), 64)), max(1, min(int(ey), 64))
		// The blocks are aligned to the texture, not to the source
		// rectangle, so a part of an image reduces to the same texels as the
		// whole image scaled down and cropped.
		ix0, iy0 := int(math.Floor(x0))/fx*fx, int(math.Floor(y0))/fy*fy
		iw, ih := int(math.Ceil(x1))-ix0, int(math.Ceil(y1))-iy0
		kept := &r.reduced
		if t.lasts && r.opt.Reduced != nil {
			kept = r.opt.Reduced
		}
		br.t = kept.reduce(t, ix0, iy0, iw, ih, fx, fy)
		br.sx0, br.sy0 = (x0-float64(ix0))/float64(fx), (y0-float64(iy0))/float64(fy)
		br.sw, br.sh = (x1-x0)/float64(fx), (y1-y0)/float64(fy)
	}
	if tl != nil {
		br.tiled = true
		br.pw, br.ph = dst.W+tl.gap[0], dst.H+tl.gap[1]
		r.fill(rectPath(tl.area), onerender.FillNonZero, br, tl.area, nil)
		return
	}
	r.fill(rectPath(dst), onerender.FillNonZero, br, dst, nil)
}

// svgTexture renders an SVG image at the size it is shown and returns it with
// the source rectangle in its pixels.
func (r *renderer) svgTexture(d *onerender.ImageData, dst onerender.Rect, sx, sy float64) (*tex, onerender.Rect) {
	e := r.svgFor(d.Image)
	if e == nil || !e.ok {
		return nil, onerender.Rect{}
	}
	src := d.Src
	if !(src.W > 0 && src.H > 0) {
		src = onerender.Rect{W: e.nw, H: e.nh}
	}
	kx, ky := dst.W/src.W*sx, dst.H/src.H*sy
	if partial := src.W < e.nw || src.H < e.nh; partial && src.X == math.Floor(src.X) && src.Y == math.Floor(src.Y) && src.W == math.Floor(src.W) && src.H == math.Floor(src.H) && e.nw == math.Floor(e.nw) && e.nh == math.Floor(e.nh) {
		// A slice of the picture (a border-image region, say) starts on a
		// whole unit of the vector image. Rendering at a whole multiple of
		// that unit puts the slice's edges on texel boundaries, so the
		// neighbouring region does not bleed in through anti-aliasing.
		kx, ky = math.Ceil(kx), math.Ceil(ky)
	}
	w, h := int(math.Ceil(e.nw*kx)), int(math.Ceil(e.nh*ky))
	if w < 1 || h < 1 || w > 8192 || h > 8192 || w*h > r.maxLive/4 {
		return nil, onerender.Rect{}
	}
	key := imgKey{h: d.Image, w: w, h2: h, fx: -1}
	if c, ok := r.images[key]; ok && c.t != nil {
		return c.t, onerender.Rect{X: src.X * float64(w) / e.nw, Y: src.Y * float64(h) / e.nh, W: src.W * float64(w) / e.nw, H: src.H * float64(h) / e.nh}
	}
	pm, err := e.doc.Render(w, h)
	if err != nil || pm == nil {
		return nil, onerender.Rect{}
	}
	t := pixmapTex(pm)
	if t == nil {
		return nil, onerender.Rect{}
	}
	r.images[key] = &imgEntry{t: t, ok: true}
	return t, onerender.Rect{X: src.X * float64(w) / e.nw, Y: src.Y * float64(h) / e.nh, W: src.W * float64(w) / e.nw, H: src.H * float64(h) / e.nh}
}

// pixmapTex copies an 8-bit straight-alpha pixmap into a texture.
func pixmapTex(pm *oneimage.Pixmap) *tex {
	if pm == nil || pm.Pix8 == nil || pm.Format != oneimage.NRGBA8 {
		return nil
	}
	w, h := pm.Rect.Dx(), pm.Rect.Dy()
	t := &tex{w: w, h: h, pix: make([]uint8, w*h*4)}
	for y := 0; y < h; y++ {
		copy(t.pix[y*w*4:(y+1)*w*4], pm.Pix8[y*pm.Stride:y*pm.Stride+w*4])
	}
	return t
}

// imageTex converts any image to a straight-alpha texture.
func imageTex(img image.Image) *tex {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 || w*h > 1<<26 {
		return nil
	}
	if n, ok := img.(*image.NRGBA); ok {
		t := &tex{w: w, h: h, pix: make([]uint8, w*h*4)}
		for y := 0; y < h; y++ {
			copy(t.pix[y*w*4:(y+1)*w*4], n.Pix[(y+b.Min.Y-n.Rect.Min.Y)*n.Stride+(b.Min.X-n.Rect.Min.X)*4:])
		}
		return t
	}
	if pm, ok := img.(*oneimage.Pixmap); ok && pm.Format == oneimage.NRGBA8 {
		return pixmapTex(pm)
	}
	t := &tex{w: w, h: h, pix: make([]uint8, 0, w*h*4)}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			t.pix = append(t.pix, c.R, c.G, c.B, c.A)
		}
	}
	return t
}

// stripPlainDoctype removes a document type declaration that has no internal
// subset, such as the standard SVG 1.1 one: it declares no entities, so
// nothing it names can expand, and the SVG parser refuses any declaration.
// A declaration with an internal subset is left for the parser to refuse.
func stripPlainDoctype(data []byte) []byte {
	const open = "<!DOCTYPE"
	limit := min(len(data), 4096)
	for i := 0; i+len(open) <= limit; i++ {
		if data[i] != '<' || data[i+1] != '!' {
			continue
		}
		if string(data[i:i+len(open)]) != open {
			continue
		}
		for j := i + len(open); j < len(data); j++ {
			switch data[j] {
			case '[':
				return data
			case '>':
				out := make([]byte, 0, len(data))
				out = append(out, data[:i]...)
				return append(out, data[j+1:]...)
			}
		}
		return data
	}
	return data
}
