package onerender

import (
	"image/color"
	"math"
	"strconv"

	"recursiveai.org/go/oneimage"

	"github.com/stubbedev/lys/lib/third_party/gomath"
)

// ---- images the painter refers to ----

type pageImage struct {
	url string
	// w and h are the natural size when the image has both dimensions, else 0;
	// for a fitted SVG they are the concrete size it is drawn at.
	w, h float64
	// nat is everything the image says about its own size.
	nat naturalDims
	// fit marks an SVG entry drawn at a concrete object size of w by h that
	// differs from its natural one (CSS Images 3 section 5.3).
	fit bool
	// stretch marks a fitted entry whose viewBox has the shape of its size.
	stretch bool
	data    []byte
	mime    string
	px      []byte
	pw      int
	ph      int
	tried   bool
	// loaded says the image could be read.
	loaded bool
	// stored keeps the pixels as stored, ignoring the Exif orientation.
	stored bool
	// svg marks an SVG document.
	svg bool
	// host is what the host's image source answered, when it did.
	host *hostImageInfo
	// pic is what the host's picture source answered, when it did.
	pic Picture
}

type imageTable struct {
	byURL map[string]ImageHandle
	list  []pageImage
	// shownWithout says that a marker or a mask is left out for want of its
	// image, a picture that is to come.
	shownWithout bool
}

const maxPageImages = 4096

// maxFitSide is the longest side, in CSS px, at which a vector image is laid
// out afresh for the size it is shown at; past it the picture is scaled.
const maxFitSide = 4096

// imageNamed returns the handle and natural dimensions of the image a url
// names, resolving it through the host's resolver (data: URLs decode in
// place). The handle is stable for a url for the life of the page. ok is
// false when the image cannot be read.
func (p *Page) imageNamed(url string, stored bool) (h ImageHandle, nat naturalDims, ok bool) {
	key := url
	if stored {
		key += "\x00stored"
	}
	if hd, found := p.imgs.byURL[key]; found {
		im := &p.imgs.list[hd-1]
		return hd, im.nat, im.loaded
	}
	if p.imgs.byURL == nil {
		p.imgs.byURL = map[string]ImageHandle{}
	}
	if len(p.imgs.list) >= maxPageImages {
		return 0, naturalDims{}, false
	}
	im := pageImage{url: url, stored: stored}
	if hi, found := p.hostImage(url); found {
		im.nat, im.host, im.loaded = rasterNatural(hi.w, hi.h), hi, true
	} else if data, mime, found := p.vector(url); found {
		im.nat, im.data, im.mime, im.svg, im.loaded = svgNatural(data), data, mime, true, true
	} else if p.opts.Pictures != nil {
		if pic, found := p.picture(url, stored); found {
			im.take(pic)
		} else {
			p.noteUnreadableImage(url)
		}
	} else if data, mime, found := p.resource(url); found {
		if nat, good := imageNatural(data, mime, stored); good {
			im.nat, im.data, im.mime, im.loaded = nat, data, mime, true
			im.svg = mime == "image/svg+xml" || svgLike(data)
		} else {
			p.noteUnreadableImage(url)
		}
	} else {
		p.noteMissing(url)
	}
	if im.nat.complete() {
		im.w, im.h = im.nat.w, im.nat.h
	}
	p.imgs.list = append(p.imgs.list, im)
	hd := ImageHandle(len(p.imgs.list))
	p.imgs.byURL[key] = hd
	return hd, im.nat, im.loaded
}

// imageFitted returns the handle of an SVG image drawn at the concrete object
// size w by h, with the size sw by sh its source rectangles are measured in;
// ok is false when the image keeps its own handle and natural size. A vector
// image is laid out afresh at that size, so its preserveAspectRatio places the
// picture and an image with no natural size (or only one dimension, or only
// a ratio) fills the size it was given (CSS Images 3 section 5.3). An image
// whose natural size already has that shape keeps its handle, as does any
// raster image; one with only a viewBox of the right shape is scaled from the
// viewBox size.
func (p *Page) imageFitted(h ImageHandle, w, hgt float64) (hd ImageHandle, sw, sh float64, ok bool) {
	if h < 1 || int(h) > len(p.imgs.list) || !p.imgs.list[h-1].svg || !(w > 0 && hgt > 0) {
		return h, 0, 0, false
	}
	base := p.imgs.list[h-1]
	// Rounding a box to device pixels moves its shape by up to a pixel, which
	// is not a different shape.
	same := func(nw, nh float64) bool { return math.Abs(w*nh/nw-hgt) <= 1 }
	if base.nat.complete() && same(base.nat.w, base.nat.h) {
		return h, 0, 0, false
	}
	// The shape of the viewBox is the shape of the size: nothing to place, so
	// the picture fills the (device pixel rounded) rendering exactly.
	stretch := base.nat.vbW > 0 && same(base.nat.vbW, base.nat.vbH)
	// Too big to render afresh: scale the picture the vector document draws
	// at its own size when it fills the shape, else render it smaller, in the
	// same shape, and let the source rectangles scale it up.
	if m := math.Max(w, hgt); m > maxFitSide {
		if stretch {
			nat := base.nat
			switch {
			case nat.hasW:
				return h, nat.w, nat.w * nat.vbH / nat.vbW, true
			case nat.hasH:
				return h, nat.h * nat.vbW / nat.vbH, nat.h, true
			}
			return h, nat.vbW, nat.vbH, true
		}
		w, hgt = w*maxFitSide/m, hgt*maxFitSide/m
	}
	key := base.url + "\x00fit" + strconv.FormatFloat(w, 'g', -1, 64) + "x" + strconv.FormatFloat(hgt, 'g', -1, 64)
	if base.stored {
		key += "\x00stored"
	}
	if stretch {
		key += "\x00s"
	}
	if hd, found := p.imgs.byURL[key]; found {
		return hd, w, hgt, true
	}
	if len(p.imgs.list) >= maxPageImages {
		return h, 0, 0, false
	}
	base.w, base.h, base.fit, base.stretch = w, hgt, true, stretch
	p.imgs.list = append(p.imgs.list, base)
	hd = ImageHandle(len(p.imgs.list))
	p.imgs.byURL[key] = hd
	return hd, w, hgt, true
}

// ImagePixels decodes the image behind a handle of the last paint to
// straight-alpha RGBA, 4 bytes per pixel, row by row. ok is false when the
// image could not be decoded (SVG images are not rasterized here, and a
// [PictureSource]'s come from [Page.PictureToDraw]). The result is cached.
func (p *Page) ImagePixels(h ImageHandle) (w, hgt int, rgba []byte, ok bool) {
	if h > 0xffff {
		// An image of a nested document.
		if np, nh := p.frameHandle(h); np != p {
			return np.ImagePixels(nh)
		}
		return 0, 0, nil, false
	}
	if h < 1 || int(h) > len(p.imgs.list) {
		return 0, 0, nil, false
	}
	im := &p.imgs.list[h-1]
	if !im.tried {
		im.tried = true
		if im.host != nil {
			im.pw, im.ph, im.px = im.host.pixels()
		} else if len(im.data) > 0 && im.mime != "image/svg+xml" && !svgLike(im.data) {
			if dec, err := oneimage.DecodeBytes(im.data, oneimage.WithAutoOrient(!im.stored)); err == nil && len(dec.Frames) > 0 && dec.Frames[0].Image != nil {
				b := dec.Frames[0].Image.Bounds()
				if b.Dx() > 0 && b.Dy() > 0 && b.Dx()*b.Dy() <= 1<<26 {
					im.pw, im.ph = b.Dx(), b.Dy()
					im.px = make([]byte, 0, im.pw*im.ph*4)
					for y := b.Min.Y; y < b.Max.Y; y++ {
						for x := b.Min.X; x < b.Max.X; x++ {
							c := color.NRGBAModel.Convert(dec.Frames[0].Image.At(x, y)).(color.NRGBA)
							im.px = append(im.px, c.R, c.G, c.B, c.A)
						}
					}
				}
			}
		}
	}
	return im.pw, im.ph, im.px, im.px != nil
}

// ---- gradients ----

func lerpPM(a, b Color, t float64) Color {
	pa, pb := float64(a.A), float64(b.A)
	mix := func(x, y float32) float64 {
		return float64(float64(x)*pa) + float64((float64(float64(y)*pb)-float64(float64(x)*pa))*t)
	}
	al := pa + float64((pb-pa)*t)
	if al <= 0 {
		return Color{}
	}
	return Color{float32(mix(a.R, b.R) / al), float32(mix(a.G, b.G) / al), float32(mix(a.B, b.B) / al), float32(al)}
}

// resolveStops applies the colour-stop fix-up of CSS Images 3 section 3.4.3
// and expands transition hints; basis is the length a stop position is
// measured against (1 when positions are turns).
func resolveStops(sp []StopSpec, basis float64) []GradientStop {
	n := len(sp)
	type e struct {
		t    float64
		has  bool
		hint bool
		c    Color
	}
	es := make([]e, 0, n)
	for _, s := range sp {
		v := e{c: s.Color, hint: s.Hint}
		if s.HasPos {
			v.has = true
			if basis != 0 {
				v.t = s.Pos.Resolve(basis) / basis
			}
		}
		es = append(es, v)
	}
	// colour stops only, with hints attached to the stop before them
	var cs []e
	var hints []float64
	var hasHint []bool
	for _, v := range es {
		if v.hint {
			if len(cs) > 0 {
				for len(hints) < len(cs) {
					hints = append(hints, 0)
					hasHint = append(hasHint, false)
				}
				hints[len(cs)-1], hasHint[len(cs)-1] = v.t, true
			}
			continue
		}
		cs = append(cs, v)
	}
	for len(hints) < len(cs) {
		hints = append(hints, 0)
		hasHint = append(hasHint, false)
	}
	if len(cs) == 0 {
		return nil
	}
	if !cs[0].has {
		cs[0].t, cs[0].has = 0, true
	}
	if !cs[len(cs)-1].has {
		cs[len(cs)-1].t, cs[len(cs)-1].has = 1, true
	}
	prev := math.Inf(-1)
	for i := range cs {
		if cs[i].has {
			if cs[i].t < prev {
				cs[i].t = prev
			}
			prev = cs[i].t
		}
	}
	for i := 0; i < len(cs); {
		if cs[i].has {
			i++
			continue
		}
		j := i
		for !cs[j].has {
			j++
		}
		a, b := cs[i-1].t, cs[j].t
		for k := i; k < j; k++ {
			cs[k].t = a + (b-a)*float64(k-i+1)/float64(j-i+1)
		}
		i = j
	}
	out := make([]GradientStop, 0, len(cs)+11)
	for i, v := range cs {
		out = append(out, GradientStop{Offset: v.t, Color: v.c})
		if hasHint[i] && i+1 < len(cs) {
			a, b := v, cs[i+1]
			h := math.Min(math.Max(hints[i], a.t), b.t)
			if b.t > a.t {
				p := (h - a.t) / (b.t - a.t)
				if p > 0 && p < 1 {
					ex := gomath.Log(0.5) / gomath.Log(p)
					// The curve is approximated by eleven chords, which is how
					// browsers draw it (observed in browsers).
					for k := 1; k <= 11; k++ {
						f := float64(k) / 12
						out = append(out, GradientStop{Offset: a.t + float64((b.t-a.t)*f), Color: lerpPM(a.c, b.c, gomath.Pow(f, ex))})
					}
				}
			}
		}
	}
	return out
}

// resolveGradient turns a parsed gradient into a list gradient for the box it
// paints (CSS Images 3 sections 3.1 to 3.4 and CSS Images 4 section 3.3).
func resolveGradient(g *GradientSpec, box Rect) (Gradient, []GradientStop, bool) {
	var gd Gradient
	gd.Kind, gd.Repeating = g.Kind, g.Repeating
	cx, cy := box.X+float64(box.W/2), box.Y+float64(box.H/2)
	switch g.Kind {
	case PaintLinear:
		a := g.Angle
		if g.ToSet {
			switch {
			case g.ToX == 0 && g.ToY < 0:
				a = 0
			case g.ToX > 0 && g.ToY == 0:
				a = math.Pi / 2
			case g.ToX == 0 && g.ToY > 0:
				a = math.Pi
			case g.ToX < 0 && g.ToY == 0:
				a = 3 * math.Pi / 2
			default:
				a = gomath.Atan2(float64(g.ToX)*box.H, float64(-g.ToY)*box.W)
			}
		}
		s, c := gomath.Sincos(a)
		length := math.Abs(box.W*s) + math.Abs(box.H*c)
		dx, dy := s, -c
		gd.From = [2]float64{cx - float64(dx*length/2), cy - float64(dy*length/2)}
		gd.To = [2]float64{cx + float64(dx*length/2), cy + float64(dy*length/2)}
		return gd, interpolateStops(resolveStops(g.Stops, length), g.Interp, g.Hue), len(g.Stops) > 0
	case PaintRadial:
		px, py := box.X+g.PosX.Resolve(box.W), box.Y+g.PosY.Resolve(box.H)
		l, r, t, b := math.Abs(px-box.X), math.Abs(box.X+box.W-px), math.Abs(py-box.Y), math.Abs(box.Y+box.H-py)
		var rx, ry float64
		switch g.SizeKw {
		case ExtentExplicit:
			rx = g.RX.Resolve(box.W)
			ry = rx
			if !g.Circle {
				ry = g.RY.Resolve(box.H)
			}
		case ExtentClosestSide, ExtentFarthestSide:
			f := math.Min
			if g.SizeKw == ExtentFarthestSide {
				f = math.Max
			}
			rx, ry = f(l, r), f(t, b)
			if g.Circle {
				rx = f(rx, ry)
				ry = rx
			}
		default:
			f := math.Min
			if g.SizeKw == ExtentFarthestCorner {
				f = math.Max
			}
			if g.Circle {
				rx = math.Sqrt(float64(f(l, r)*f(l, r)) + float64(f(t, b)*f(t, b)))
				ry = rx
			} else {
				rx, ry = f(l, r)*math.Sqrt2, f(t, b)*math.Sqrt2
			}
		}
		gd.From = [2]float64{px, py}
		gd.To = [2]float64{math.Max(rx, 0), math.Max(ry, 0)}
		return gd, interpolateStops(resolveStops(g.Stops, rx), g.Interp, g.Hue), len(g.Stops) > 0
	default:
		gd.From = [2]float64{box.X + g.PosX.Resolve(box.W), box.Y + g.PosY.Resolve(box.H)}
		gd.Angle = g.From
		return gd, interpolateStops(resolveStops(g.Stops, 1), g.Interp, g.Hue), len(g.Stops) > 0
	}
}

// ---- border-image ----

func (q *painter) paintBorderImage(node NodeID, st *Style, g *boxGeom, bi *BorderImageSpec) bool {
	l := q.l
	l.SetNode(node)
	// outset
	var out [4]float64
	for i := 0; i < 4; i++ {
		if bi.OutsetNum[i] {
			out[i] = bi.Outset[i].Px * g.bw[i]
		} else {
			out[i] = bi.Outset[i].Px
		}
	}
	area := Rect{g.bb.X - out[EdgeLeft], g.bb.Y - out[EdgeTop], g.bb.W + out[EdgeLeft] + out[EdgeRight], g.bb.H + out[EdgeTop] + out[EdgeBottom]}
	var (
		h      ImageHandle
		iw, ih float64
		gpaint Paint
		isGrad = bi.Source.Gradient != nil
	)
	if isGrad {
		// A gradient is an image the size of the border image area, so its
		// slices are cut and scaled like any other image's (CSS Backgrounds 3
		// section 6.1).
		var ok bool
		iw, ih = area.W, area.H
		gpaint, ok = q.gradientPaint(bi.Source.Gradient, Rect{0, 0, iw, ih}, st)
		if !ok || !(iw > 0 && ih > 0) {
			return false
		}
	} else {
		bh, nat, ok := q.p.imageNamed(bi.Source.URL, st.ImageOrientationNone)
		if !ok || nat.empty {
			return false
		}
		// An image with no natural size is as big as the border image area
		// (CSS Backgrounds 3 section 6.1, CSS Images 3 section 5.3).
		h = bh
		iw, ih = nat.defaultSize(area.W, area.H)
		if !(iw > 0 && ih > 0) {
			return false
		}
		if fh, sw, sh, fitted := q.p.imageFitted(bh, iw, ih); fitted {
			h, iw, ih = fh, sw, sh
		}
	}
	var sl [4]float64
	for i := 0; i < 4; i++ {
		lim := iw
		if Edge(i) == EdgeTop || Edge(i) == EdgeBottom {
			lim = ih
		}
		if bi.Slice[i].Kind == LengthPercent {
			sl[i] = bi.Slice[i].Pct * lim / 100
		} else {
			sl[i] = bi.Slice[i].Px
		}
		sl[i] = math.Min(math.Max(sl[i], 0), lim)
	}
	var w [4]float64
	for i := 0; i < 4; i++ {
		basis := area.W
		if Edge(i) == EdgeTop || Edge(i) == EdgeBottom {
			basis = area.H
		}
		switch {
		case !bi.HasWidthSpec():
			w[i] = g.bw[i]
		case bi.WidthNum[i]:
			w[i] = bi.Width[i].Px * g.bw[i]
		case bi.Width[i].IsAuto():
			w[i] = sl[i]
		default:
			w[i] = bi.Width[i].Resolve(basis)
		}
	}
	f := 1.0
	if s := w[EdgeLeft] + w[EdgeRight]; s > area.W && s > 0 {
		f = math.Min(f, area.W/s)
	}
	if s := w[EdgeTop] + w[EdgeBottom]; s > area.H && s > 0 {
		f = math.Min(f, area.H/s)
	}
	for i := range w {
		w[i] *= f
	}
	smooth := SampleSmooth
	if st.Paint.Pixelated {
		smooth = SamplePixelated
	}
	n := 0
	draw := func(src, dst Rect) {
		if src.W > 0 && src.H > 0 && dst.W > 0 && dst.H > 0 {
			if isGrad {
				// Map the slice onto its destination, clipped to the slice.
				sx, sy := dst.W/src.W, dst.H/src.H
				m := Matrix{sx, 0, 0, sy, dst.X - float64(src.X*sx), dst.Y - float64(src.Y*sy)}
				if l.PushTransform(q.uid(node, partBorderImg, 1000+n*4), m) != nil {
					return
				}
				pushed := l.PushClipRect(q.uid(node, partBorderImg, 1001+n*4), src) == nil
				l.FillRect(q.uid(node, partBorderImg, 1002+n*4), Rect{0, 0, iw, ih}, gpaint)
				if pushed {
					l.PopClip()
				}
				l.PopTransform()
				n++
				return
			}
			l.DrawImage(q.uid(node, partBorderImg, n), ImageData{Image: h, Host: q.p.hostHandle(h), Src: src, Sampling: smooth}, dst)
			n++
		}
	}
	// edge draws one edge image stretched, repeated, rounded or spaced.
	edge := func(src, dst Rect, horiz bool, mode BorderImageRepeat) {
		if !(src.W > 0 && src.H > 0 && dst.W > 0 && dst.H > 0) {
			return
		}
		if mode == BorderImageRepeatStretch || isGrad {
			draw(src, dst)
			return
		}
		var tw, th float64
		if horiz {
			th = dst.H
			tw = src.W * dst.H / src.H
		} else {
			tw = dst.W
			th = src.H * dst.W / src.W
		}
		span, tile := dst.W, tw
		if !horiz {
			span, tile = dst.H, th
		}
		gap := 0.0
		start := 0.0
		switch mode {
		case BorderImageRepeatRound:
			k := math.Max(1, math.Round(span/tile))
			if horiz {
				tw = span / k
			} else {
				th = span / k
			}
		case BorderImageRepeatSpace:
			k := math.Floor(span / tile)
			if k < 1 {
				// CSS Backgrounds 3 section 6.5: with room for no whole
				// image nothing is drawn.
				return
			}
			// The extra space goes around the tiles as well as between
			// them: k tiles leave k+1 equal spaces.
			gap = (span - float64(k*tile)) / (k + 1)
			start = gap
			if k < 2 {
				r := Rect{dst.X, dst.Y, tw, th}
				if horiz {
					r.X += start
				} else {
					r.Y += start
				}
				l.DrawImage(q.uid(node, partBorderImg, n), ImageData{Image: h, Host: q.p.hostHandle(h), Src: src, Sampling: smooth}, r)
				n++
				return
			}
		default:
			start = float64((span - tile) / 2)
			start -= float64(math.Ceil(start/tile) * tile)
		}
		first := Rect{dst.X, dst.Y, tw, th}
		var gp [2]float64
		if horiz {
			first.X += start
			gp[0] = gap
		} else {
			first.Y += start
			gp[1] = gap
		}
		l.DrawImage(q.uid(node, partBorderImg, n), ImageData{Image: h, Host: q.p.hostHandle(h), Src: src, Sampling: smooth, Tiled: true, TileArea: dst, Gap: gp}, first)
		n++
	}
	mx, my := iw-sl[EdgeLeft]-sl[EdgeRight], ih-sl[EdgeTop]-sl[EdgeBottom]
	ax, ay := area.X, area.Y
	cw, ch := area.W-w[EdgeLeft]-w[EdgeRight], area.H-w[EdgeTop]-w[EdgeBottom]
	draw(Rect{0, 0, sl[EdgeLeft], sl[EdgeTop]}, Rect{ax, ay, w[EdgeLeft], w[EdgeTop]})
	draw(Rect{iw - sl[EdgeRight], 0, sl[EdgeRight], sl[EdgeTop]}, Rect{ax + area.W - w[EdgeRight], ay, w[EdgeRight], w[EdgeTop]})
	draw(Rect{0, ih - sl[EdgeBottom], sl[EdgeLeft], sl[EdgeBottom]}, Rect{ax, ay + area.H - w[EdgeBottom], w[EdgeLeft], w[EdgeBottom]})
	draw(Rect{iw - sl[EdgeRight], ih - sl[EdgeBottom], sl[EdgeRight], sl[EdgeBottom]}, Rect{ax + area.W - w[EdgeRight], ay + area.H - w[EdgeBottom], w[EdgeRight], w[EdgeBottom]})
	edge(Rect{sl[EdgeLeft], 0, mx, sl[EdgeTop]}, Rect{ax + w[EdgeLeft], ay, cw, w[EdgeTop]}, true, bi.RepeatX)
	edge(Rect{sl[EdgeLeft], ih - sl[EdgeBottom], mx, sl[EdgeBottom]}, Rect{ax + w[EdgeLeft], ay + area.H - w[EdgeBottom], cw, w[EdgeBottom]}, true, bi.RepeatX)
	edge(Rect{0, sl[EdgeTop], sl[EdgeLeft], my}, Rect{ax, ay + w[EdgeTop], w[EdgeLeft], ch}, false, bi.RepeatY)
	edge(Rect{iw - sl[EdgeRight], sl[EdgeTop], sl[EdgeRight], my}, Rect{ax + area.W - w[EdgeRight], ay + w[EdgeTop], w[EdgeRight], ch}, false, bi.RepeatY)
	if bi.SliceFill {
		draw(Rect{sl[EdgeLeft], sl[EdgeTop], mx, my}, Rect{ax + w[EdgeLeft], ay + w[EdgeTop], cw, ch})
	}
	return true
}

// HasWidthSpec reports whether border-image-width was given other than as
// the initial 1.
func (b *BorderImageSpec) HasWidthSpec() bool {
	for i := range b.Width {
		if !b.WidthNum[i] || b.Width[i].Px != 1 {
			return true
		}
	}
	return false
}

// ---- masks and clip-path ----

func (q *painter) openMask(f *Fragment, st *Style, x, y float64) bool {
	l := q.l
	if l.PushMask(q.uid(f.Node, partMask, 0)) != nil {
		return false
	}
	g := q.geomOf(f, x, y)
	ms := st.Paint.Masks
	for i := len(ms) - 1; i >= 0; i-- {
		m := &ms[i]
		mode := m.Mode
		if m.ModeAuto {
			mode = MaskAlpha
		}
		if l.PushMaskLayer(q.uid(f.Node, partMask, 1+i), mode, m.Composite) != nil {
			continue
		}
		if !m.Image.IsNone() {
			ly := BgLayer{Image: m.Image, SizeW: m.SizeW, SizeH: m.SizeH, SizeKw: m.SizeKw, PosX: m.PosX, PosY: m.PosY, RepeatX: m.RepeatX, RepeatY: m.RepeatY, Clip: m.Clip, Origin: m.Origin, NoClip: m.NoClip}
			q.paintLayer(f.Node, st, &g, &ly, 150+i, false)
		}
		l.PopMaskLayer()
	}
	return true
}

// cssClipScope returns the clip scope of the clip property of a box, nested in
// parent, or nil when the box has none. CSS Masking 1 section 5.2: the clip
// property clips the element and its descendants, and unlike clip-path it
// makes no stacking context, so a descendant with a z-index above a sibling of
// the element still paints above it.
func (q *painter) cssClipScope(parent *scopeNode, f *Fragment, x, y float64) *scopeNode {
	if f.Box == nil || f.Box.Style == nil {
		return nil
	}
	st := f.Box.Style
	c := st.Paint.Clip
	if c == nil || clipPathStacks(st.ClipPath) || c.Kind != ClipShapePolygon || f == q.rootFrag() {
		return nil
	}
	g := q.geomOf(f, x, y)
	var pb PathBuilder
	if !clipShapePath(&pb, c, q.borderShapeRef(c.Box, st, &g)) {
		return nil
	}
	n := &scopeNode{parent: parent, kind: scopeClip, node: f.Node, plane: NoNode, shape: &pb.P}
	n.r = pb.P.Bounds()
	if q.p3 != nil {
		n.plane = q.planeNode
	}
	n.depth = 1
	if parent != nil {
		n.depth = parent.depth + 1
	}
	return n
}

func (q *painter) pushClipShape(f *Fragment, st *Style, x, y float64) bool {
	c := st.Paint.Clip
	g := q.geomOf(f, x, y)
	if f.Kind == FragInline {
		// An inline box has no content box of its own in the fragment: it is
		// the border box inside its borders and padding (CSS Box 4 section
		// 3, as for the box a background is positioned against).
		for i := 0; i < 4; i++ {
			g.bw[i] = borderUsed(st, Edge(i))
		}
		g.pb = Rect{g.bb.X + g.bw[EdgeLeft], g.bb.Y + g.bw[EdgeTop], math.Max(0, g.bb.W-g.bw[EdgeLeft]-g.bw[EdgeRight]), math.Max(0, g.bb.H-g.bw[EdgeTop]-g.bw[EdgeBottom])}
		pad := func(e Edge) float64 {
			if l := st.Padding[e]; l.Kind == LengthPx {
				return l.Px
			}
			return 0
		}
		g.cb = Rect{g.pb.X + pad(EdgeLeft), g.pb.Y + pad(EdgeTop), math.Max(0, g.pb.W-pad(EdgeLeft)-pad(EdgeRight)), math.Max(0, g.pb.H-pad(EdgeTop)-pad(EdgeBottom))}
		g.rb = outerRadii(st, f.W, f.H)
	}
	// CSS Masking 1 section 5.1: the reference box is the one named; the
	// margin box of an element reaches out by its margins.
	ref := q.borderShapeRef(c.Box, st, &g)
	l := q.l
	id := q.uid(f.Node, partClip, 200)
	W, H := ref.W, ref.H
	switch c.Kind {
	case ClipShapeInset:
		t, r, b, lf := c.Args[0].Resolve(H), c.Args[1].Resolve(W), c.Args[2].Resolve(H), c.Args[3].Resolve(W)
		rect := Rect{ref.X + lf, ref.Y + t, W - lf - r, H - t - b}
		var rad Radii
		for i := 0; i < 4; i++ {
			// Percentages of the corner radii are of the reference box, not of
			// the inset rectangle (CSS Shapes 1 section 3.1.1).
			rad[2*i], rad[2*i+1] = c.Round[2*i].Resolve(W), c.Round[2*i+1].Resolve(H)
		}
		rad = rad.Limit(rect.W, rect.H)
		if rad.IsZero() {
			return l.PushClipRect(id, rect) == nil
		}
		return l.PushClipRoundedRect(id, rect, rad) == nil
	case ClipShapeCircle, ClipShapeEllipse:
		cx, cy, rx, ry := clipEllipse(c, ref)
		rect := Rect{cx - rx, cy - ry, 2 * rx, 2 * ry}
		return l.PushClipRoundedRect(id, rect, Radii{rx, ry, rx, ry, rx, ry, rx, ry}) == nil
	case ClipShapePolygon:
		var pb PathBuilder
		if !clipShapePath(&pb, c, ref) {
			return false
		}
		rule := FillNonZero
		if c.EvenOdd {
			rule = FillEvenOdd
		}
		return l.PushClipPath(id, pb.P, rule) == nil
	case ClipShapeShape:
		var pb PathBuilder
		if !shapeFunctionPath(&pb, c.PathData, ref) {
			return false
		}
		rule := FillNonZero
		if c.EvenOdd {
			rule = FillEvenOdd
		}
		return l.PushClipPath(id, pb.P, rule) == nil
	case ClipShapePath:
		var pb PathBuilder
		if !parseSVGPath(c.PathData, ref.X, ref.Y, &pb) {
			return false
		}
		rule := FillNonZero
		if c.EvenOdd {
			rule = FillEvenOdd
		}
		return l.PushClipPath(id, pb.P, rule) == nil
	case ClipShapeBox:
		if g.rb.IsZero() {
			return l.PushClipRect(id, ref) == nil
		}
		rb := g.rb
		if c.Box == AreaMargin {
			// The margin edge curves like the border edge, pushed out by the
			// margins: each radius grows by the margin on its sides (CSS
			// Borders 4 section 3.9, as for outline offsets).
			m := func(e Edge) float64 { return marginPx(st, e) }
			sides := [4][2]Edge{{EdgeLeft, EdgeTop}, {EdgeRight, EdgeTop}, {EdgeRight, EdgeBottom}, {EdgeLeft, EdgeBottom}}
			for i, sd := range sides {
				if rb[2*i] > 0 && rb[2*i+1] > 0 {
					rb[2*i] += m(sd[0])
					rb[2*i+1] += m(sd[1])
				}
			}
			rb = rb.Limit(ref.W, ref.H)
		}
		return l.PushClipRoundedRect(id, ref, rb) == nil
	case ClipShapeURL:
		p, ok := q.svgClipPath(c.Ref, g.bb, st.effZoom())
		if !ok {
			// A reference that does not resolve clips nothing (CSS Masking 1
			// section 5.1: an invalid reference is ignored).
			return false
		}
		return l.PushClipPath(id, p.path, p.rule) == nil
	}
	return false
}

// clipEllipse resolves the centre and radii of a circle() or ellipse() shape
// against its reference box (CSS Shapes 1 section 3.1).
func clipEllipse(c *ClipShape, ref Rect) (cx, cy, rx, ry float64) {
	W, H := ref.W, ref.H
	cx, cy = ref.X+c.PosX.Resolve(W), ref.Y+c.PosY.Resolve(H)
	dl, dr, dt, db := math.Abs(cx-ref.X), math.Abs(ref.X+W-cx), math.Abs(cy-ref.Y), math.Abs(ref.Y+H-cy)
	// The corner keywords reach the nearest or the farthest corner of the
	// reference box (CSS Masking 1 section 5.1.2, as for radial gradients).
	corners := [4]float64{gomath.Hypot(dl, dt), gomath.Hypot(dr, dt), gomath.Hypot(dl, db), gomath.Hypot(dr, db)}
	near, far := math.Min(math.Min(corners[0], corners[1]), math.Min(corners[2], corners[3])), math.Max(math.Max(corners[0], corners[1]), math.Max(corners[2], corners[3]))
	side := func(kw RadialExtent, a, b float64, ln Length, basis float64) float64 {
		switch kw {
		case ExtentClosestCorner:
			return near
		case ExtentFarthestCorner:
			return far
		case ExtentClosestSide:
			return math.Min(a, b)
		case ExtentFarthestSide:
			return math.Max(a, b)
		}
		return ln.Resolve(basis)
	}
	if c.Kind == ClipShapeCircle {
		basis := math.Sqrt((float64(W*W) + float64(H*H)) / 2)
		switch c.RKw {
		case ExtentClosestSide:
			rx = math.Min(math.Min(dl, dr), math.Min(dt, db))
		case ExtentFarthestSide:
			rx = math.Max(math.Max(dl, dr), math.Max(dt, db))
		case ExtentClosestCorner:
			rx = near
		case ExtentFarthestCorner:
			rx = far
		default:
			rx = c.Args[0].Resolve(basis)
		}
		ry = rx
	} else {
		rx, ry = side(c.RKw, dl, dr, c.Args[0], W), side(c.RKwY, dt, db, c.Args[1], H)
	}
	return cx, cy, rx, ry
}

// parseSVGPath reads the path data of path() (absolute and relative M L H V
// C Q Z) into a builder, offset by (ox, oy). It stops at the first error.
func parseSVGPath(d string, ox, oy float64, pb *PathBuilder) bool {
	i := 0
	num := func() (float64, bool) {
		for i < len(d) && (d[i] == ' ' || d[i] == ',' || d[i] == '\n' || d[i] == '\t') {
			i++
		}
		j := i
		for j < len(d) && (d[j] >= '0' && d[j] <= '9' || d[j] == '.' || d[j] == '-' || d[j] == '+' || d[j] == 'e' && j > i) {
			if (d[j] == '-' || d[j] == '+') && j > i && d[j-1] != 'e' {
				break
			}
			j++
		}
		v, err := strconv.ParseFloat(d[i:j], 64)
		if err != nil {
			return 0, false
		}
		i = j
		return v, true
	}
	var cx, cy, sx, sy float64
	// lx, ly is the last control point of a curve and last its kind (1
	// quadratic, 2 cubic), which the smooth commands reflect.
	var lx, ly float64
	last := 0
	var cmd byte
	started := false
	for steps := 0; steps < 100000; steps++ {
		for i < len(d) && (d[i] == ' ' || d[i] == ',' || d[i] == '\n' || d[i] == '\t') {
			i++
		}
		if i >= len(d) {
			break
		}
		if c := d[i]; c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' {
			cmd = c
			i++
			if c == 'Z' || c == 'z' {
				if started {
					pb.Close()
					cx, cy = sx, sy
					started = false
				}
				continue
			}
		} else if cmd == 0 {
			return false
		}
		rel := cmd >= 'a'
		var v [7]float64
		var cnt int
		switch cmd | 0x20 {
		case 'm', 'l', 't':
			cnt = 2
		case 'h', 'v':
			cnt = 1
		case 'q', 's':
			cnt = 4
		case 'c':
			cnt = 6
		case 'a':
			cnt = 7
		default:
			return false
		}
		for k := 0; k < cnt; k++ {
			x, ok := num()
			if !ok {
				return false
			}
			v[k] = x
		}
		bx, by := 0.0, 0.0
		if rel {
			bx, by = cx, cy
		}
		kind := 0
		switch cmd | 0x20 {
		case 'm':
			cx, cy = bx+v[0], by+v[1]
			sx, sy = cx, cy
			pb.MoveTo(ox+cx, oy+cy)
			started = true
			cmd = map[bool]byte{true: 'l', false: 'L'}[rel]
		case 'l':
			cx, cy = bx+v[0], by+v[1]
			pb.LineTo(ox+cx, oy+cy)
		case 'h':
			cx = bx + v[0]
			pb.LineTo(ox+cx, oy+cy)
		case 'v':
			cy = by + v[0]
			pb.LineTo(ox+cx, oy+cy)
		case 'q':
			pb.QuadTo(ox+bx+v[0], oy+by+v[1], ox+bx+v[2], oy+by+v[3])
			lx, ly, kind = bx+v[0], by+v[1], 1
			cx, cy = bx+v[2], by+v[3]
		case 't':
			// The control point is the last one mirrored through the current
			// point, or the current point itself after anything but a quadratic.
			qx, qy := cx, cy
			if last == 1 {
				qx, qy = 2*cx-lx, 2*cy-ly
			}
			pb.QuadTo(ox+qx, oy+qy, ox+bx+v[0], oy+by+v[1])
			lx, ly, kind = qx, qy, 1
			cx, cy = bx+v[0], by+v[1]
		case 'c':
			pb.CubicTo(ox+bx+v[0], oy+by+v[1], ox+bx+v[2], oy+by+v[3], ox+bx+v[4], oy+by+v[5])
			lx, ly, kind = bx+v[2], by+v[3], 2
			cx, cy = bx+v[4], by+v[5]
		case 's':
			c1x, c1y := cx, cy
			if last == 2 {
				c1x, c1y = 2*cx-lx, 2*cy-ly
			}
			pb.CubicTo(ox+c1x, oy+c1y, ox+bx+v[0], oy+by+v[1], ox+bx+v[2], oy+by+v[3])
			lx, ly, kind = bx+v[0], by+v[1], 2
			cx, cy = bx+v[2], by+v[3]
		case 'a':
			// SVG 1.1 appendix F.6: the flags are 0 or 1 and an endpoint equal
			// to the start leaves the arc out.
			ex, ey := bx+v[5], by+v[6]
			arcToCubics(pb, ox+cx, oy+cy, ox+ex, oy+ey, v[0], v[1], v[2], v[3] != 0, v[4] != 0)
			cx, cy = ex, ey
		}
		last = kind
	}
	return len(pb.P.Verbs) > 0
}

// ---- scrollbars ----

// paintScrollbars paints classic scrollbars: a track and a thumb for each bar
// the box shows (CSS Scrollbars 1).
func (q *painter) paintScrollbars(op *paintOp) {
	f := op.f
	sd := f.scr
	if sd == nil || sd.bars == (barSet{}) {
		return
	}
	st := f.Box.Style
	if skipVisible(st) {
		// Scrollbars belong to the box and are hidden with it, while
		// visible descendants still draw (CSS 2.2 section 11.2).
		return
	}
	thick := barThickness(st, q.p.opts.Scrollbars)
	if thick <= 0 {
		return
	}
	// Chrome's classic bar: a light track, a rounded thumb and stepped arrow
	// buttons at both ends (observed in browsers; dark scheme in brackets:
	// track #fcfcfc [#2c2c2c], thumb and arrows #8b8b8b [#9f9f9f]).
	track, thumb := rgb8(0xfc, 0xfc, 0xfc), rgb8(0x8b, 0x8b, 0x8b)
	if usedDarkScheme(st.ColorScheme, q.p.opts.DarkScheme) {
		track, thumb = rgb8(0x2c, 0x2c, 0x2c), rgb8(0x9f, 0x9f, 0x9f)
	}
	if st.Paint.ScrollbarColorSet {
		thumb, track = st.Paint.ScrollbarColor[0], st.Paint.ScrollbarColor[1]
	}
	thin := thick < classicBarWidth
	ox, oy := q.p.scrollOf(f.Node, sd)
	x, y := op.x, op.y
	pw, ph := sd.cw, sd.ch
	if f == q.rootFrag() {
		x, y = 0, 0
	}
	l := q.l
	l.SetNode(f.Node)
	// One bar along an axis: pos0 is where the bar starts across and along, n
	// its length, client the scrollport length, span the content length and
	// frac how far it is scrolled (0 to 1).
	bar := func(vertical bool, bx, by, n, client, span, frac float64, id int) {
		if vertical {
			l.FillRect(q.uid(f.Node, partScroll, id), q.snapRect(bx, by, thick, n), SolidPaint(track))
		} else {
			l.FillRect(q.uid(f.Node, partScroll, id), q.snapRect(bx, by, n, thick), SolidPaint(track))
		}
		q.scrollArrows(f.Node, vertical, bx, by, n, thick, thin, thumb, id+10)
		inset, minThumb, girth := thick+3, 17.0, thick-6
		if thin {
			inset, minThumb, girth = thick+2, 11, thick-4
		}
		trackLen := n - 2*inset
		if trackLen <= 0 || span <= client {
			return
		}
		tl := math.Min(math.Max(math.Floor(trackLen*client/span+0.5), minThumb), trackLen)
		off := math.Floor(frac * (trackLen - tl))
		w := float64((thick - girth) / 2)
		var r Rect
		if vertical {
			r = q.snapRect(bx+w, by+inset+off, girth, tl)
		} else {
			r = q.snapRect(bx+inset+off, by+w, tl, girth)
		}
		rad := math.Min(r.W, r.H) / 2
		l.FillRoundedRect(q.uid(f.Node, partScroll, id+1), r, Radii{rad, rad, rad, rad, rad, rad, rad, rad}, SolidPaint(thumb))
	}
	fracOf := func(o, lo, hi float64) float64 {
		if hi > lo {
			return math.Min(math.Max((o-lo)/(hi-lo), 0), 1)
		}
		return 0
	}
	if sd.bars.v {
		bar(true, x+sd.cx+pw, y+sd.cy, ph, ph, math.Max(sd.sh, 1), fracOf(oy, sd.loY, sd.hiY), 0)
	}
	if sd.bars.h {
		bar(false, x+sd.cx, y+sd.cy+ph, pw, pw, math.Max(sd.sw, 1), fracOf(ox, sd.loX, sd.hiX), 2)
	}
	if sd.bars.v && sd.bars.h {
		l.FillRect(q.uid(f.Node, partScroll, 4), q.snapRect(x+sd.cx+pw, y+sd.cy+ph, thick, thick), SolidPaint(track))
	}
}

// scrollArrows draws the two stepped arrows of a bar's end buttons: rows of
// 1, 3, 5, 7 and 9 px (2, 4 and 6 for a thin bar) pointing along the bar.
func (q *painter) scrollArrows(node NodeID, vertical bool, bx, by, n, thick float64, thin bool, col Color, id int) {
	steps, first, step := 5, 1.0, 2.0
	// The offsets of each arrow from its button's start edge, as drawn by
	// Chrome on Linux (up/left, then down/right).
	offA, offB := 6.0, 3.0
	if !vertical {
		offA, offB = 5, 4
	}
	if thin {
		steps, first, step = 3, 2, 2
		offA, offB = 3, 2
	}
	var pb PathBuilder
	for k := 0; k < 2; k++ {
		pb.Reset()
		start := 0.0 // the button's start along the bar
		if k == 1 {
			start = n - thick
		}
		for r := 0; r < steps; r++ {
			size := first + float64(step*float64(r))
			if k == 1 {
				size = first + float64(step*float64(steps-1-r))
			}
			off := offA
			if k == 1 {
				off = offB
			}
			along := start + off + float64(r)
			across := (thick - size) / 2
			if thin {
				across = math.Floor(across)
			} else {
				across = math.Floor(across)
			}
			var rc Rect
			if vertical {
				rc = Rect{bx + across, by + along, size, 1}
			} else {
				rc = Rect{bx + along, by + across, 1, size}
			}
			pb.MoveTo(rc.X, rc.Y)
			pb.LineTo(rc.X+rc.W, rc.Y)
			pb.LineTo(rc.X+rc.W, rc.Y+rc.H)
			pb.LineTo(rc.X, rc.Y+rc.H)
			pb.Close()
		}
		q.l.SetNode(node)
		q.l.FillPath(q.uid(node, partScroll, id+k), pb.P, FillNonZero, SolidPaint(col))
	}
}

// ImageSVG returns the markup of the image behind a handle when it is an SVG
// document, for a rasterizer that draws it at the size it is shown.
func (p *Page) ImageSVG(h ImageHandle) (markup []byte, ok bool) {
	if h > 0xffff {
		if np, nh := p.frameHandle(h); np != p {
			return np.ImageSVG(nh)
		}
		return nil, false
	}
	if h < 1 || int(h) > len(p.imgs.list) {
		return nil, false
	}
	im := &p.imgs.list[h-1]
	if len(im.data) > 0 && (im.mime == "image/svg+xml" || svgLike(im.data)) {
		data := im.data
		if im.fit {
			data = svgAtSize(data, im.w, im.h, im.nat, im.stretch)
		}
		return svgForDrawing(data), true
	}
	return nil, false
}

// svgForDrawing prepares an svg document for a rasterizer that renders the
// SVG elements and nothing else: a background colour in the root's style
// attribute becomes a rectangle behind the content, since the style of the
// root paints the whole image in browsers.
func svgForDrawing(data []byte) []byte {
	const scan = 1 << 16
	head := data
	if len(head) > scan {
		head = head[:scan]
	}
	s := string(head)
	i := indexOf(s, "<svg")
	if i < 0 {
		return data
	}
	j := i
	for j < len(s) && s[j] != '>' {
		j++
	}
	if j >= len(s) || s[j-1] == '/' {
		return data
	}
	bg, ok := svgRootBackground(s[i:j])
	if !ok {
		return data
	}
	rect := `<rect width="100%" height="100%" fill="` + bg + `"/>`
	out := make([]byte, 0, len(data)+len(rect))
	out = append(out, data[:j+1]...)
	out = append(out, rect...)
	return append(out, data[j+1:]...)
}

// svgRootBackground reads a plain colour from the background or
// background-color declaration of the style attribute in a root tag.
func svgRootBackground(tag string) (string, bool) {
	k := indexOf(tag, "style=")
	if k < 0 || k+6 >= len(tag) {
		return "", false
	}
	q := tag[k+6]
	if q != '"' && q != '\'' {
		return "", false
	}
	rest := tag[k+7:]
	end := indexOf(rest, string(q))
	if end < 0 {
		return "", false
	}
	col := ""
	for _, d := range paintSplit(rest[:end], ';') {
		c := indexOf(d, ":")
		if c < 0 {
			continue
		}
		name := asciiLower(trimSpace(d[:c]))
		if name == "background" || name == "background-color" {
			col = trimSpace(d[c+1:])
		}
	}
	if col == "" || len(col) > 40 {
		return "", false
	}
	for i := 0; i < len(col); i++ {
		b := col[i]
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '#' || b == '(' || b == ')' || b == ',' || b == '.' || b == '%' || b == ' ') {
			return "", false
		}
	}
	return col, true
}

// marginPx is the margin on one side when it is a length in px, else 0.
func marginPx(st *Style, e Edge) float64 {
	if l := st.Margin[e]; l.Kind == LengthPx {
		return l.Px
	}
	return 0
}

// SVGFonts returns the font files the page's fonts were read from, for a
// rasterizer that draws the text of inline SVG: that text is drawn by the SVG
// renderer, which reads font files itself. The slices must not be changed.
func (p *Page) SVGFonts() [][]byte {
	if p.opts.Fonts == nil {
		return nil
	}
	return p.opts.Fonts.sourceFiles()
}
