package raster

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/stubbedev/lys/lib/third_party/onerender"
	"recursiveai.org/go/oneimage"
)

type m32 = oneimage.Matrix3x2

// layer is a transparent or opaque pixel buffer covering the device
// rectangle [x0, x0+w) x [y0, y0+h) of the surface. Drawing coordinates handed
// to oneimage are relative to the layer's corner.
type layer struct {
	pm     *oneimage.Pixmap
	x0, y0 int
	w, h   int
}

func (ly *layer) rect() image.Rectangle { return image.Rect(ly.x0, ly.y0, ly.x0+ly.w, ly.y0+ly.h) }

// crop returns a view of the layer limited to rc (surface coordinates): the
// same pixels, but nothing drawn through it can land outside rc. Cropping is
// how an integer clip rectangle is applied, so it costs no anti-aliasing and
// changes no coverage.
func (ly *layer) crop(rc image.Rectangle) *layer {
	rc = rc.Intersect(ly.rect())
	if rc.Eq(ly.rect()) {
		return ly
	}
	if rc.Empty() {
		return &layer{pm: ly.pm.SubImage(image.Rect(0, 0, 0, 0)).(*oneimage.Pixmap), x0: rc.Min.X, y0: rc.Min.Y}
	}
	sub := ly.pm.SubImage(rc.Sub(image.Pt(ly.x0, ly.y0)).Add(ly.pm.Rect.Min)).(*oneimage.Pixmap)
	return &layer{pm: sub, x0: rc.Min.X, y0: rc.Min.Y, w: rc.Dx(), h: rc.Dy()}
}

// clipState is the clip in force: an integer device rectangle (surface
// coordinates) and, when a clip is not a rectangle on pixel edges, its
// shape already cut by the rectangle.
type clipState struct {
	rect image.Rectangle
	path *oneimage.Path
}

// state is what a scope changes for the items inside it.
type state struct {
	m    m32 // local space to root CSS px
	clip clipState
	pr   *projection
}

// frame is one open scope.
type frame struct {
	kind  onerender.ItemKind
	idx   int
	saved state
	// parent is the layer to return to; lay is the layer this scope
	// opened (nil for scopes that draw in place).
	parent *layer
	lay    *layer
	// pixels charged against the layer budget.
	cost int

	opacity float64
	blend   onerender.BlendMode
	// mask: acc is the combined coverage of the layers so far over region.
	acc    []float32
	region image.Rectangle
	// folded counts the layers combined into acc: the bottom layer has none
	// below it to compose with (CSS Masking 1 section 6.2).
	folded int
	// mask layer being drawn.
	mode onerender.MaskMode
	comp onerender.MaskComposite
	// filter
	ops []onerender.FilterOp
	// 3D transform scope: backdrops are the backdrop filters drawn inside it,
	// which are applied to what is behind the plane when it is warped on.
	pr        *projection
	backdrops []planeBackdrop
}

type renderer struct {
	ctx   context.Context // nil never cancels
	l     *onerender.DisplayList
	opt   *Options
	dpr   float64
	view  image.Rectangle // device region being drawn
	surf  *layer
	cur   *layer
	st    state
	stack []frame

	bounds []onerender.Rect // union of descendants' root bounds per push item
	layerB []onerender.Rect // union of descendants' layer bounds per push item
	// blenders[i] counts the items before i that read what is beneath them
	// (blend modes, backdrop filters); an isolated group needs its own
	// layer only when one of them sits inside it.
	blenders []int32
	// anyBlend is set when a group has a blend mode.
	anyBlend bool

	dev      m32 // local space to the current layer's pixels
	devValid bool

	live     int
	maxLive  int
	glyphs   map[glyphKey]*glyphOutline
	bitmaps  map[glyphKey]*bitmapGlyph
	faceBM   map[*onerender.FontFace]*bitmapFace
	reduced  map[redKey]*tex
	svgs     map[onerender.ImageHandle]*svgEntry
	svgItems map[svgItemKey]*tex
	images   map[imgKey]*imgEntry
	clipLoc  *oneimage.Path
	clipLocK *layer
	clipLocP *oneimage.Path
	err      error
}

// drawList is the shared implementation of Render, Draw and DrawRegion.
func drawList(ctx context.Context, img *image.NRGBA, view image.Rectangle, l *onerender.DisplayList, opts *Options) (err error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if l == nil {
		return nil
	}
	if l.OpenDepth() != 0 {
		return fmt.Errorf("%w: %d scopes are still open", ErrList, l.OpenDepth())
	}
	if l.RequiredMinor() > onerender.DisplayListMinor {
		return fmt.Errorf("%w: needs format 1.%d", ErrList, l.RequiredMinor())
	}
	if img.Rect.Min != (image.Point{}) {
		return fmt.Errorf("%w: the surface must start at (0, 0)", onerender.ErrInvalidArgument)
	}
	pm := &oneimage.Pixmap{Rect: img.Rect, Format: oneimage.NRGBA8, Stride: img.Stride, Pix8: img.Pix}
	r := &renderer{ctx: ctx, l: l, opt: opts, dpr: opts.dpr(), view: view, maxLive: opts.maxLayer()}
	r.surf = &layer{pm: pm, w: img.Rect.Dx(), h: img.Rect.Dy()}
	r.cur = r.surf.crop(view)
	r.st = state{m: oneimage.IdentityMatrix, clip: clipState{rect: view}}
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("%w: %v", ErrInternal, p)
		}
	}()
	r.prepare()
	if r.anyBlend {
		// Compositing 1 section 3.1: the page is an isolated group, so a
		// blend mode sees a transparent backdrop, not the colour the
		// surface was cleared to. Draw into a clear layer and lay it over
		// the surface. The layer holds 8-bit straight colour, which rounds
		// partly covered pixels differently from drawing onto the surface,
		// so only the pixels a blend can reach come from the layer; the
		// rest are drawn directly.
		blendArea := r.blendArea()
		var init []uint8
		if !blendArea.Eq(view) {
			init = append([]uint8(nil), img.Pix...)
		}
		if ly, cost := r.newLayer(view); ly != nil {
			r.setLayer(ly)
			r.run()
			r.live -= cost
			r.setLayer(r.surf.crop(view))
			r.st = state{m: oneimage.IdentityMatrix, clip: clipState{rect: view}}
			r.composite(ly, 1, onerender.BlendNormal)
		}
		if r.err != nil || init == nil || blendArea.Empty() {
			if init != nil && r.err == nil {
				copy(img.Pix, init)
				return r.direct(img, pm, view, l, opts)
			}
			return r.err
		}
		saved := make([]uint8, 0, blendArea.Dy()*blendArea.Dx()*4)
		for y := blendArea.Min.Y; y < blendArea.Max.Y; y++ {
			o := img.PixOffset(blendArea.Min.X, y)
			saved = append(saved, img.Pix[o:o+blendArea.Dx()*4]...)
		}
		copy(img.Pix, init)
		if err := r.direct(img, pm, view, l, opts); err != nil {
			return err
		}
		for i, y := 0, blendArea.Min.Y; y < blendArea.Max.Y; i, y = i+1, y+1 {
			o := img.PixOffset(blendArea.Min.X, y)
			copy(img.Pix[o:o+blendArea.Dx()*4], saved[i*blendArea.Dx()*4:])
		}
		return nil
	}
	r.run()
	return r.err
}

// direct draws the list onto the surface without the page group.
func (r *renderer) direct(img *image.NRGBA, pm *oneimage.Pixmap, view image.Rectangle, l *onerender.DisplayList, opts *Options) error {
	d := &renderer{ctx: r.ctx, l: l, opt: opts, dpr: opts.dpr(), view: view, maxLive: opts.maxLayer()}
	d.surf = &layer{pm: pm, w: img.Rect.Dx(), h: img.Rect.Dy()}
	d.cur = d.surf.crop(view)
	d.st = state{m: oneimage.IdentityMatrix, clip: clipState{rect: view}}
	d.prepare()
	d.anyBlend = false
	d.run()
	return d.err
}

// blendArea is the device rectangle of the pixels a blend mode can change:
// the union of the extents of the blending groups, grown a little for edge
// coverage, within the view.
func (r *renderer) blendArea() image.Rectangle {
	var u image.Rectangle
	for i, it := range r.l.Items() {
		if it.Kind == onerender.ItemPushGroup && it.Blend != onerender.BlendNormal {
			rc := r.deviceRect(r.bounds[i])
			if rc.Empty() {
				continue
			}
			u = u.Union(rc.Inset(-2))
		}
	}
	return u.Intersect(r.view)
}

// prepare computes the extent of every scope from its items.
func (r *renderer) prepare() {
	items := r.l.Items()
	r.bounds = make([]onerender.Rect, len(items))
	r.layerB = make([]onerender.Rect, len(items))
	r.blenders = make([]int32, len(items)+1)
	for i := range items {
		it := &items[i]
		r.blenders[i+1] = r.blenders[i]
		if (it.Kind == onerender.ItemPushGroup && it.Blend != onerender.BlendNormal) || it.Kind == onerender.ItemBackdropFilter {
			r.blenders[i+1]++
			if it.Kind == onerender.ItemPushGroup {
				r.anyBlend = true
			}
		}
		switch {
		case it.Kind.IsPush():
			if it.Kind == onerender.ItemPushFilter {
				r.bounds[i] = unionR(r.bounds[i], it.Root)
				r.layerB[i] = unionR(r.layerB[i], it.Layer)
			}
		case it.Kind.IsPop():
			if p := int(it.Match); p >= 0 && p < len(items) {
				if q := int(items[p].Parent); q >= 0 {
					r.bounds[q] = unionR(r.bounds[q], r.bounds[p])
					r.layerB[q] = unionR(r.layerB[q], r.layerB[p])
				}
			}
		default:
			if q := int(it.Parent); q >= 0 {
				r.bounds[q] = unionR(r.bounds[q], it.Root)
				r.layerB[q] = unionR(r.layerB[q], it.Layer)
			}
		}
	}
}

func unionR(a, b onerender.Rect) onerender.Rect {
	if !(a.W > 0 && a.H > 0) {
		return b
	}
	if !(b.W > 0 && b.H > 0) {
		return a
	}
	x0, y0 := math.Min(a.X, b.X), math.Min(a.Y, b.Y)
	x1, y1 := math.Max(a.X+a.W, b.X+b.W), math.Max(a.Y+a.H, b.Y+b.H)
	return onerender.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// deviceRect converts a root-space rectangle to the device pixels it can
// touch, one pixel wider on each side for anti-aliasing.
func (r *renderer) deviceRect(b onerender.Rect) image.Rectangle {
	if !(b.W > 0 && b.H > 0) {
		return image.Rectangle{}
	}
	const lim = 1 << 28
	f := func(v float64) int {
		if !(v > -lim) {
			return -lim
		}
		if v > lim {
			return lim
		}
		return int(math.Floor(v))
	}
	c := func(v float64) int {
		if !(v > -lim) {
			return -lim
		}
		if v > lim {
			return lim
		}
		return int(math.Ceil(v))
	}
	return image.Rect(f(b.X*r.dpr), f(b.Y*r.dpr), c((b.X+b.W)*r.dpr), c((b.Y+b.H)*r.dpr))
}

func (r *renderer) fail(err error) {
	if r.err == nil {
		r.err = err
	}
}

// sync recomputes the matrix from local space to the current layer.
func (r *renderer) sync() {
	r.dev = r.st.m.Mul(oneimage.ScaleMatrix(r.dpr, r.dpr)).Mul(oneimage.TranslationMatrix(float64(-r.cur.x0), float64(-r.cur.y0)))
	r.devValid = true
}

func (r *renderer) devM() m32 {
	if !r.devValid {
		r.sync()
	}
	return r.dev
}

// localBounds returns the device-pixel bounds (surface coordinates) of a
// local rectangle under the current matrix.
func (r *renderer) localBounds(b onerender.Rect) image.Rectangle {
	if r.st.pr != nil {
		return r.cur.rect()
	}
	return r.matrixBounds(b)
}

// matrixBounds is localBounds ignoring any projection: the device pixels of b
// under the current matrix, in the coordinates of the layer being drawn.
func (r *renderer) matrixBounds(b onerender.Rect) image.Rectangle {
	m := r.st.m
	x0, y0 := math.Inf(1), math.Inf(1)
	x1, y1 := math.Inf(-1), math.Inf(-1)
	for _, c := range [4][2]float64{{b.X, b.Y}, {b.X + b.W, b.Y}, {b.X, b.Y + b.H}, {b.X + b.W, b.Y + b.H}} {
		x := float64(c[0]*m[0]) + float64(c[1]*m[2]) + m[4]
		y := float64(c[0]*m[1]) + float64(c[1]*m[3]) + m[5]
		x0, x1 = math.Min(x0, x), math.Max(x1, x)
		y0, y1 = math.Min(y0, y), math.Max(y1, y)
	}
	return r.deviceRect(onerender.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0})
}

func rectPathPx(rc image.Rectangle) oneimage.Path {
	p, _ := oneimage.RectPath(float64(rc.Min.X), float64(rc.Min.Y), float64(rc.Dx()), float64(rc.Dy()))
	return p
}

// clipFor returns the clip options for drawing something whose device
// bounds are b, and false when the clip hides all of it.
func (r *renderer) clipFor(b image.Rectangle, extra *oneimage.Path) ([]oneimage.DrawOption, bool) {
	c := r.st.clip
	vis := b.Intersect(c.rect).Intersect(r.cur.rect())
	if vis.Empty() {
		return nil, false
	}
	var clip *oneimage.Path
	if c.path != nil {
		p := r.localClipPath()
		clip = &p
	}
	if extra != nil {
		if clip == nil {
			clip = extra
		} else if q, err := clip.Intersect(*extra); err == nil {
			clip = &q
		}
	}
	if clip == nil {
		return nil, true
	}
	return []oneimage.DrawOption{oneimage.WithClipPath(*clip, oneimage.FillNonZero)}, true
}

func (r *renderer) localClipPath() oneimage.Path {
	if r.clipLocP == r.st.clip.path && r.clipLocK == r.cur && r.clipLoc != nil {
		return *r.clipLoc
	}
	p := r.st.clip.path.Translate(float64(-r.cur.x0), float64(-r.cur.y0))
	r.clipLoc, r.clipLocK, r.clipLocP = &p, r.cur, r.st.clip.path
	return p
}

// fill paints brush where the local-space path p covers, inside the clip.
// bounds is a rectangle in local space that contains the path. extra is an
// additional clip in layer pixels (nil for none).
func (r *renderer) fill(p oneimage.Path, rule onerender.FillRule, brush oneimage.Brush, bounds onerender.Rect, extra *oneimage.Path, opts ...oneimage.DrawOption) {
	if r.err != nil {
		return
	}
	db := r.localBounds(bounds)
	co, ok := r.clipFor(db.Inset(-1), extra)
	if !ok {
		return
	}
	o := append(co, opts...)
	o = append(o, oneimage.WithTransform(r.devM()))
	if rule == onerender.FillEvenOdd {
		o = append(o, oneimage.WithFillRule(oneimage.FillEvenOdd))
	}
	if err := r.cur.pm.FillPath(brush, p, o...); err != nil {
		r.fail(fmt.Errorf("%w: fill: %v", ErrLimit, err))
	}
}

// fillDevice paints brush where a path given in layer pixels covers.
func (r *renderer) fillDevice(p oneimage.Path, brush oneimage.Brush, db image.Rectangle, opts ...oneimage.DrawOption) {
	if r.err != nil {
		return
	}
	co, ok := r.clipFor(db.Add(image.Pt(r.cur.x0, r.cur.y0)).Inset(-1), nil)
	if !ok {
		return
	}
	o := append(co, opts...)
	if err := r.cur.pm.FillPath(brush, p, o...); err != nil {
		r.fail(fmt.Errorf("%w: fill: %v", ErrLimit, err))
	}
}

func toNRGBA(c onerender.Color) color.NRGBA {
	q := func(v float32) uint8 {
		if !(v > 0) {
			return 0
		}
		if v >= 1 {
			return 255
		}
		return uint8(math.Floor(float64(float64(v)*255) + 0.5))
	}
	return color.NRGBA{q(c.R), q(c.G), q(c.B), q(c.A)}
}

// newLayer opens a transparent layer over the device rectangle rc, which
// must already be cut to what can show.
func (r *renderer) newLayer(rc image.Rectangle) (*layer, int) {
	n := rc.Dx() * rc.Dy()
	if rc.Empty() || len(r.stack) >= 4096 {
		return nil, 0
	}
	if r.live+n > r.maxLive || r.layerDepth() >= MaxLayerDepth {
		r.fail(fmt.Errorf("%w: layers need more than %d pixels or %d levels", ErrLimit, r.maxLive, MaxLayerDepth))
		return nil, 0
	}
	r.live += n
	pm := oneimage.NewPixmap(image.Rect(0, 0, rc.Dx(), rc.Dy()), oneimage.NRGBA8)
	return &layer{pm: pm, x0: rc.Min.X, y0: rc.Min.Y, w: rc.Dx(), h: rc.Dy()}, n
}

func (r *renderer) layerDepth() int {
	n := 0
	for i := range r.stack {
		if r.stack[i].lay != nil {
			n++
		}
	}
	return n
}

func (r *renderer) setLayer(ly *layer) {
	r.cur = ly
	r.devValid = false
}

func (r *renderer) setState(s state) {
	r.st = s
	r.devValid = false
}
