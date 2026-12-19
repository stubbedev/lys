package onerender

import (
	"fmt"
	"math"

	"recursiveai.org/go/onefont"
)

// ---- more leaf items ----

// DrawBorder adds a border ring: r is the border box, radii the outer radii
// (limited on entry) and sides run top, right, bottom, left.
func (l *DisplayList) DrawBorder(id ItemID, r Rect, radii Radii, sides [4]BorderSide) error {
	if err := l.precheck(id, false); err != nil {
		return err
	}
	if !okRect(r) || !radiiOK(radii) {
		return l.errf("%w: border", ErrListRange)
	}
	for _, s := range sides {
		if !okCoord(s.Width) || s.Width < 0 {
			return l.errf("%w: border width", ErrListRange)
		}
	}
	radii = radii.Limit(r.W, r.H)
	h := newHasher(ItemBorder)
	h.rect(r)
	h.radii(radii)
	for _, s := range sides {
		h.u64(uint64(s.Style))
		h.f(s.Width)
		h.col(s.Color)
	}
	l.borders = append(l.borders, BorderData{Sides: sides})
	return l.leaf(Item{Kind: ItemBorder, ID: id, Rect: r, Radii: radii, aux: int32(len(l.borders) - 1)}, r, uint64(h))
}

// DrawShadow adds a box shadow; see [ShadowData].
func (l *DisplayList) DrawShadow(id ItemID, r Rect, radii Radii, s ShadowData) error {
	if err := l.precheck(id, false); err != nil {
		return err
	}
	if !okRect(r) || !radiiOK(radii) || !okCoord(s.Offset[0]) || !okCoord(s.Offset[1]) || !okCoord(s.Blur) || !okCoord(s.Spread) {
		return l.errf("%w: shadow", ErrListRange)
	}
	if s.Blur < 0 {
		s.Blur = 0
	}
	radii = radii.Limit(r.W, r.H)
	s.Color = clampColor(s.Color)
	h := newHasher(ItemBoxShadow)
	h.rect(r)
	h.radii(radii)
	h.col(s.Color)
	h.f(s.Offset[0])
	h.f(s.Offset[1])
	h.f(s.Blur)
	h.f(s.Spread)
	if s.Inset {
		h.u64(1)
	}
	local := r
	if !s.Inset {
		g := math.Max(s.Spread, 0) + float64(1.5*s.Blur)
		local = Rect{r.X + s.Offset[0] - g, r.Y + s.Offset[1] - g, r.W + 2*g, r.H + 2*g}
	}
	l.shadows = append(l.shadows, s)
	return l.leaf(Item{Kind: ItemBoxShadow, ID: id, Rect: r, Radii: radii, aux: int32(len(l.shadows) - 1)}, local, uint64(h))
}

// DrawImage adds part of a host-resolved image scaled to fill dst. An empty
// src means the whole image.
func (l *DisplayList) DrawImage(id ItemID, d ImageData, dst Rect) error {
	if l.hbias != 0 && d.Image > 0 {
		d.Image += l.hbias
	}
	if err := l.precheck(id, false); err != nil {
		return err
	}
	if !okRect(dst) || !okRect(d.Src) || !okRect(d.TileArea) || !okCoord(d.Gap[0]) || !okCoord(d.Gap[1]) {
		return l.errf("%w: image", ErrListRange)
	}
	h := newHasher(ItemImage)
	h.u64(uint64(uint32(d.Image)))
	if d.Host != 0 {
		h.u64(d.Host)
	}
	h.rect(dst)
	h.rect(d.Src)
	h.u64(uint64(d.Sampling))
	local := dst
	if d.Tiled {
		h.u64(1)
		h.rect(d.TileArea)
		h.f(d.Gap[0])
		h.f(d.Gap[1])
		local = d.TileArea
		if l.minor < 1 {
			l.minor = 1
		}
	}
	l.images = append(l.images, d)
	return l.leaf(Item{Kind: ItemImage, ID: id, Rect: dst, aux: int32(len(l.images) - 1)}, local, uint64(h))
}

// svgKey is FNV-1a 64 over the markup's UTF-16 code units (low byte first),
// then the four channels of the clamped colour as little-endian IEEE 754
// single-precision bits.
func svgKey(markup string, c Color) uint64 {
	h := uint64(fnvOff)
	mix := func(b byte) { h = (h ^ uint64(b)) * fnvPrime }
	for _, r := range markup {
		if r >= 0x10000 {
			r -= 0x10000
			hi, lo := 0xD800+(r>>10), 0xDC00+(r&0x3ff)
			mix(byte(hi))
			mix(byte(hi >> 8))
			mix(byte(lo))
			mix(byte(lo >> 8))
			continue
		}
		mix(byte(r))
		mix(byte(r >> 8))
	}
	c = clampColor(c)
	for _, v := range [...]float32{c.R, c.G, c.B, c.A} {
		b := math.Float32bits(v)
		mix(byte(b))
		mix(byte(b >> 8))
		mix(byte(b >> 16))
		mix(byte(b >> 24))
	}
	return h
}

// DrawSVG adds inline SVG markup drawn into r with currentColor c.
func (l *DisplayList) DrawSVG(id ItemID, r Rect, c Color, markup string) error {
	if err := l.precheck(id, false); err != nil {
		return err
	}
	if !okRect(r) {
		return l.errf("%w: svg", ErrListRange)
	}
	if len(markup) > maxSVGMarkup {
		return l.errf("%w: svg markup", ErrLimit)
	}
	c = clampColor(c)
	key := svgKey(markup, c)
	h := newHasher(ItemSVG)
	h.rect(r)
	h.u64(key)
	l.svgs = append(l.svgs, SVGData{Markup: markup, Color: c, Key: key})
	return l.leaf(Item{Kind: ItemSVG, ID: id, Rect: r, aux: int32(len(l.svgs) - 1)}, r, uint64(h))
}

// FaceKey returns a 64-bit key of a face that is the same in every list and
// process for the same font: it hashes the names, metrics and variation
// state. A glyph atlas keys on (FaceKey, size times device pixel ratio, glyph
// id).
func FaceKey(f *FontFace) uint64 {
	if f == nil {
		return 0
	}
	if f.keySet {
		return f.key
	}
	h := newHasher(0)
	h.str(f.Family)
	h.u64(uint64(f.Weight))
	if f.Italic {
		h.u64(1)
	}
	h.f(f.Stretch)
	h.f(f.upem)
	if f.Face != nil {
		h.str(f.Face.Family())
		h.u64(uint64(f.Face.NumGlyphs()))
	}
	if in, ok := f.inst.(*onefont.Instance); ok {
		for _, c := range in.Coords() {
			h.u64(uint64(uint16(c)))
		}
	}
	for _, c := range f.palette {
		h.col(c)
	}
	f.key, f.keySet = uint64(h), true
	return f.key
}

// GlyphRunSpec describes a glyph run to add; see [RunData].
type GlyphRunSpec struct {
	Face   *FontFace
	Size   float64
	Origin [2]float64
	Color  Color
	// Glyphs, X (pen x offsets from Origin), Y (offsets from the baseline,
	// nil for all zero) and Clusters (byte indexes into Text, nil for 0, 1,
	// 2, ...) are copied into the list.
	Glyphs   []uint16
	X, Y     []float64
	Clusters []int32
	Text     string
	RTL      bool
	Blur     float64
	// SynthBold and SynthSlant are the face synthesis of [RunData].
	SynthBold  bool
	SynthSlant float64
	// Bounds is a conservative bound of the ink; when empty the list derives
	// one from the pen positions and the size.
	Bounds Rect
}

// DrawGlyphRun adds a run of glyphs.
func (l *DisplayList) DrawGlyphRun(id ItemID, s GlyphRunSpec) error {
	if err := l.precheck(id, false); err != nil {
		return err
	}
	n := len(s.Glyphs)
	if len(s.X) != n || (s.Y != nil && len(s.Y) != n) || (s.Clusters != nil && len(s.Clusters) != n) {
		return l.errf("%w: glyph arrays differ in length", ErrListStructure)
	}
	if len(l.glyphs)+n > ListMaxGlyphs || l.textUnits+len(s.Text) > ListMaxText {
		return l.errf("%w: glyphs or text", ErrLimit)
	}
	if !okCoord(s.Size) || !okCoord(s.Origin[0]) || !okCoord(s.Origin[1]) || !okCoord(s.Blur) || !okCoord(s.SynthSlant) || !okRect(s.Bounds) {
		return l.errf("%w: glyph run", ErrListRange)
	}
	for i := 0; i < n; i++ {
		if !okCoord(s.X[i]) || (s.Y != nil && !okCoord(s.Y[i])) {
			return l.errf("%w: glyph position", ErrListRange)
		}
	}
	fi := int32(-1)
	if s.Face != nil {
		for i, f := range l.faces {
			if f == s.Face {
				fi = int32(i)
				break
			}
		}
		if fi < 0 {
			if len(l.faces) >= ListMaxFaces {
				return l.errf("%w: faces", ErrLimit)
			}
			l.faces = append(l.faces, s.Face)
			fi = int32(len(l.faces) - 1)
		}
	}
	if s.Blur < 0 {
		s.Blur = 0
	}
	s.Color = clampColor(s.Color)
	first := int32(len(l.glyphs))
	for i := 0; i < n; i++ {
		l.glyphs = append(l.glyphs, s.Glyphs[i])
		l.gx = append(l.gx, s.X[i])
		y := 0.0
		if s.Y != nil {
			y = s.Y[i]
		}
		l.gy = append(l.gy, y)
		c := int32(i)
		if s.Clusters != nil {
			c = s.Clusters[i]
		}
		l.clusters = append(l.clusters, c)
	}
	l.textUnits += len(s.Text)
	l.runs = append(l.runs, RunData{Face: s.Face, FaceIndex: fi, Size: s.Size, Origin: s.Origin, Color: s.Color, Text: s.Text, RTL: s.RTL, Blur: s.Blur, SynthBold: s.SynthBold, SynthSlant: s.SynthSlant, first: first, n: int32(n)})
	local := s.Bounds
	if !(local.W > 0 && local.H > 0) && n > 0 {
		x0, x1 := math.Inf(1), math.Inf(-1)
		for _, x := range s.X {
			x0, x1 = math.Min(x0, x), math.Max(x1, x)
		}
		g := float64(s.Size / 4)
		local = Rect{s.Origin[0] + x0 - g, s.Origin[1] - s.Size, x1 - x0 + s.Size + 2*g, 1.5 * s.Size}
	}
	if s.SynthBold || s.SynthSlant != 0 {
		// Synthesis leans the ink by up to a slant of the size and fattens it.
		g := s.Size/12 + float64(math.Abs(s.SynthSlant)*s.Size)
		local = Rect{local.X - g, local.Y - s.Size/12, local.W + 2*g, local.H + s.Size/6}
	}
	if s.Blur > 0 {
		g := float64(1.5 * s.Blur)
		local = Rect{local.X - g, local.Y - g, local.W + 2*g, local.H + 2*g}
		if l.minor < 1 {
			l.minor = 1
		}
	}
	h := newHasher(ItemGlyphRun)
	h.u64(FaceKey(s.Face))
	h.f(s.Size)
	h.f(s.Origin[0])
	h.f(s.Origin[1])
	h.col(s.Color)
	h.f(s.Blur)
	if s.SynthBold {
		h.u64(2)
	}
	h.f(s.SynthSlant)
	if s.RTL {
		h.u64(1)
	}
	h.str(s.Text)
	for i := 0; i < n; i++ {
		h.u64(uint64(s.Glyphs[i]))
		h.f(l.gx[int(first)+i])
		h.f(l.gy[int(first)+i])
		h.u64(uint64(uint32(l.clusters[int(first)+i])))
	}
	return l.leaf(Item{Kind: ItemGlyphRun, ID: id, Rect: local, aux: int32(len(l.runs) - 1)}, local, uint64(h))
}

func (l *DisplayList) filterCheck(ops []FilterOp) error {
	if len(ops) == 0 {
		return l.errf("%w: a filter chain has at least one operation", ErrListStructure)
	}
	if len(ops) > ListMaxFilterOps {
		return l.errf("%w: a filter chain has at most %d operations", ErrLimit, ListMaxFilterOps)
	}
	for _, o := range ops {
		if !okCoord(o.A) || !okCoord(o.B) || !okCoord(o.C) || o.Kind > FilterSVG || !okRect(o.Box) || !okRect(o.Region) {
			return l.errf("%w: filter operation", ErrListRange)
		}
		if (o.Kind == FilterBlur && o.A > ListMaxBlur) || o.C > ListMaxBlur {
			return l.errf("%w: blur radius above %d", ErrLimit, ListMaxBlur)
		}
	}
	return nil
}

func filterHash(h *hasher, ops []FilterOp) {
	for _, o := range ops {
		h.u64(uint64(o.Kind))
		h.f(o.A)
		h.f(o.B)
		h.f(o.C)
		h.col(o.Color)
		if o.Kind == FilterSVG {
			h.str(o.Ref)
			h.str(o.Defs)
			h.rect(o.Box)
			h.rect(o.Region)
		}
	}
}

func (l *DisplayList) addFilter(ops []FilterOp) int32 {
	l.ranges = append(l.ranges, [2]int32{int32(len(l.filters)), int32(len(ops))})
	l.filters = append(l.filters, ops...)
	return int32(len(l.ranges) - 1)
}

// DrawBackdropFilter adds a backdrop filter: the pixels already painted inside
// the rounded rectangle are replaced by their filtered version.
func (l *DisplayList) DrawBackdropFilter(id ItemID, r Rect, radii Radii, ops []FilterOp) error {
	if err := l.precheck(id, false); err != nil {
		return err
	}
	if !okRect(r) || !radiiOK(radii) {
		return l.errf("%w: backdrop", ErrListRange)
	}
	if err := l.filterCheck(ops); err != nil {
		return err
	}
	radii = radii.Limit(r.W, r.H)
	h := newHasher(ItemBackdropFilter)
	h.rect(r)
	h.radii(radii)
	filterHash(&h, ops)
	aux := l.addFilter(ops)
	return l.leaf(Item{Kind: ItemBackdropFilter, ID: id, Rect: r, Radii: radii, aux: aux}, r, uint64(h))
}

// ---- scopes ----

// scopeFor derives the state inside the push item it from the state around
// it. The item's Content must be set.
func (l *DisplayList) scopeFor(st scope, idx int32, it *Item) scope {
	ns := st
	ns.idx, ns.kind = idx, it.Kind
	h := newHasher(it.Kind)
	switch it.Kind {
	case ItemBeginTag:
		return ns // tags are not part of the context
	}
	h.u64(st.ctx)
	h.u64(it.Content)
	ns.ctx = uint64(h)
	switch it.Kind {
	case ItemPushClipRect, ItemPushClipRRect, ItemPushClipPath:
		var b Rect
		if st.proj >= 0 {
			b = project3D(&l.mats3[st.proj], st.m, it.Local)
		} else {
			b = st.m.bounds(it.Local)
		}
		if !(it.Local.W > 0 && it.Local.H > 0) {
			b = Rect{}
		}
		if st.hasClip {
			b = intersectRect(b, st.clip)
		}
		ns.clip, ns.hasClip = b, true
	case ItemPushTransform:
		ns.m = st.m.mul(affine(it.Matrix))
		ns.layerM = st.layerM.mul(affine(it.Matrix))
	case ItemPushTransform3D:
		ns.proj = it.aux + 1
		ns.m = identityAffine
		ns.layerM = st.layerM
	case ItemPushFilter:
		for _, o := range l.FilterOf(int(idx)) {
			ns.outset += o.outset()
		}
	}
	return ns
}

func (l *DisplayList) pushItem(it Item, local Rect, content uint64) error {
	st := l.state()
	it.Content = content
	if it.Kind == ItemPushMaskLayer {
		t := l.top()
		if t == nil || t.kind != ItemPushMask {
			return l.errf("%w: a mask layer belongs directly inside a mask", ErrListStructure)
		}
		if t.layers >= ListMaxMaskLayers {
			return l.errf("%w: more than %d mask layers in one mask", ErrLimit, ListMaxMaskLayers)
		}
		t.layers++
	}
	idx := int32(len(l.items))
	// A filter scope can paint outside its content, so it keeps its own
	// bounds.
	l.append(it, st, local, it.Kind == ItemPushFilter && local.W > 0 && local.H > 0)
	l.stack = append(l.stack, l.scopeFor(st, idx, &l.items[idx]))
	return nil
}

func (l *DisplayList) pop(kind ItemKind) error {
	// Tags only name structure, so a pop of another scope closes the tags
	// still open inside it.
	if kind != ItemEndTag {
		for t := l.top(); t != nil && t.kind == ItemBeginTag; t = l.top() {
			if err := l.pop(ItemEndTag); err != nil {
				return err
			}
		}
	}
	t := l.top()
	if t == nil || PopOf(t.kind) != kind {
		return fmt.Errorf("%w: pop of kind %d", ErrListMismatch, kind)
	}
	if len(l.items) >= ListMaxItems {
		return l.errf("%w: %d items", ErrLimit, len(l.items))
	}
	pi := t.idx
	l.stack = l.stack[:len(l.stack)-1]
	st := l.state()
	it := Item{Kind: kind, Parent: st.idx, Match: pi, Node: l.node}
	l.items = append(l.items, it)
	l.items[pi].Match = int32(len(l.items) - 1)
	return nil
}

func (l *DisplayList) clipItem(kind ItemKind, id ItemID, r Rect, radii Radii, rule FillRule, aux int32, content uint64, local Rect) error {
	return l.pushItem(Item{Kind: kind, ID: id, Rect: r, Radii: radii, Rule: rule, aux: aux}, local, content)
}

// PushClipRect cuts everything up to the matching PopClip to the rectangle,
// intersected with every enclosing clip; edges are anti-aliased. An empty
// rectangle clips everything.
func (l *DisplayList) PushClipRect(id ItemID, r Rect) error {
	if err := l.precheck(id, true); err != nil {
		return err
	}
	if !okRect(r) {
		return l.errf("%w: clip", ErrListRange)
	}
	h := newHasher(ItemPushClipRect)
	h.rect(r)
	return l.clipItem(ItemPushClipRect, id, r, Radii{}, 0, 0, uint64(h), r)
}

// PushClipRoundedRect clips to a rounded rectangle; the radii are limited on
// entry.
func (l *DisplayList) PushClipRoundedRect(id ItemID, r Rect, radii Radii) error {
	if err := l.precheck(id, true); err != nil {
		return err
	}
	if !okRect(r) || !radiiOK(radii) {
		return l.errf("%w: clip", ErrListRange)
	}
	radii = radii.Limit(r.W, r.H)
	h := newHasher(ItemPushClipRRect)
	h.rect(r)
	h.radii(radii)
	return l.clipItem(ItemPushClipRRect, id, r, radii, 0, 0, uint64(h), r)
}

// PushClipPath clips to a path filled by the rule.
func (l *DisplayList) PushClipPath(id ItemID, p Path, rule FillRule) error {
	if err := l.precheck(id, true); err != nil {
		return err
	}
	aux, err := l.addPath(p)
	if err != nil {
		return err
	}
	b := p.Bounds()
	h := newHasher(ItemPushClipPath)
	pathHash(&h, p, rule)
	return l.clipItem(ItemPushClipPath, id, b, Radii{}, rule, aux, uint64(h), b)
}

// PopClip closes the innermost clip.
func (l *DisplayList) PopClip() error { return l.pop(ItemPopClip) }

// PushTransform multiplies the current transform by m for everything up to
// the matching PopTransform. A matrix that cannot be inverted flattens its
// content away.
func (l *DisplayList) PushTransform(id ItemID, m Matrix) error {
	if err := l.precheck(id, true); err != nil {
		return err
	}
	if !matrixOK(m) {
		return l.errf("%w: matrix", ErrListRange)
	}
	h := newHasher(ItemPushTransform)
	h.mat(m)
	return l.pushItem(Item{Kind: ItemPushTransform, ID: id, Matrix: m}, Rect{}, uint64(h))
}

// PushTransform3D pushes a 4x4 matrix. Without perspective (M14 and M24 zero)
// it stores the ordinary 2D transform of the plane, divided by M44, which must
// then be positive; with perspective the whole matrix is kept and the content,
// drawn flat in its own plane, is projected: w = x*M14 + y*M24 + M44 and
// x' = (x*M11 + y*M21 + M41)/w. A point with w <= 0 is behind the viewer and
// is not drawn. Inside a projection a further perspective is flattened to its
// affine part. Close it with PopTransform.
func (l *DisplayList) PushTransform3D(id ItemID, m Matrix3D) error {
	if err := l.precheck(id, true); err != nil {
		return err
	}
	for _, v := range m {
		if !okCoord(v) {
			return l.errf("%w: matrix", ErrListRange)
		}
	}
	if m[3] == 0 && m[7] == 0 || l.state().proj >= 0 {
		w := m[15]
		if !(w > 0) {
			return l.errf("%w: M44 of a flat 3D matrix must be positive", ErrListRange)
		}
		return l.PushTransform(id, Matrix{m[0] / w, m[1] / w, m[4] / w, m[5] / w, m[12] / w, m[13] / w})
	}
	st := l.state()
	l.mats3 = append(l.mats3, m, mul3D(m, liftAffine(st.m)))
	aux := int32(len(l.mats3) - 2)
	h := newHasher(ItemPushTransform3D)
	for _, v := range m {
		h.f(v)
	}
	return l.pushItem(Item{Kind: ItemPushTransform3D, ID: id, aux: aux}, Rect{}, uint64(h))
}

func liftAffine(m affine) Matrix3D {
	return Matrix3D{m[0], m[1], 0, 0, m[2], m[3], 0, 0, 0, 0, 1, 0, m[4], m[5], 0, 1}
}

// mul3D applies a first and then b (row vectors).
func mul3D(a, b Matrix3D) Matrix3D {
	var o Matrix3D
	for r := 0; r < 4; r++ {
		for c := 0; c < 4; c++ {
			s := 0.0
			for k := 0; k < 4; k++ {
				s += float64(a[4*r+k] * b[4*k+c])
			}
			o[4*r+c] = s
		}
	}
	return o
}

// PopTransform closes the innermost transform (2D or 3D).
func (l *DisplayList) PopTransform() error { return l.pop(ItemPopTransform) }

// PushGroup opens an isolated group (Compositing and Blending 1 sections 3
// and 4): the content is painted into a transparent layer and composited when
// the group ends with the blend mode and opacity (0 to 1, clamped). Use it for
// opacity below 1, mix-blend-mode and isolation: isolate.
func (l *DisplayList) PushGroup(id ItemID, opacity float64, blend BlendMode) error {
	if err := l.precheck(id, true); err != nil {
		return err
	}
	if math.IsNaN(opacity) || blend >= blendCount {
		return l.errf("%w: group", ErrListRange)
	}
	opacity = math.Min(math.Max(opacity, 0), 1)
	h := newHasher(ItemPushGroup)
	h.f(opacity)
	h.u64(uint64(blend))
	return l.pushItem(Item{Kind: ItemPushGroup, ID: id, Opacity: opacity, Blend: blend}, Rect{}, uint64(h))
}

// PopGroup closes the innermost group.
func (l *DisplayList) PopGroup() error { return l.pop(ItemPopGroup) }

// BeginTag opens a structure scope; see [TagData].
func (l *DisplayList) BeginTag(id ItemID, t TagData) error {
	if err := l.precheck(id, true); err != nil {
		return err
	}
	n := 0
	for _, s := range [3]string{t.Alt, t.Link, t.Lang} {
		if s != "" {
			n++
		}
	}
	if l.strings+n > ListMaxStrings {
		return l.errf("%w: more than %d tag strings", ErrLimit, ListMaxStrings)
	}
	l.strings += n
	h := newHasher(ItemBeginTag)
	h.str(string(t.Role))
	h.str(t.Alt)
	h.str(t.Link)
	h.str(t.Lang)
	if t.ColSpan > 1 {
		h.u64(uint64(t.ColSpan))
	}
	if t.RowSpan > 1 {
		h.u64(uint64(t.RowSpan))
	}
	l.tags = append(l.tags, t)
	return l.pushItem(Item{Kind: ItemBeginTag, ID: id, aux: int32(len(l.tags) - 1)}, Rect{}, uint64(h))
}

// EndTag closes the innermost tag.
func (l *DisplayList) EndTag() error { return l.pop(ItemEndTag) }

// PushFilter opens a filter scope: the content is painted into a layer, the
// chain (1 to 32 operations) is applied in order and the result composited;
// enclosing clips apply to the result.
func (l *DisplayList) PushFilter(id ItemID, ops []FilterOp) error {
	if err := l.precheck(id, true); err != nil {
		return err
	}
	if err := l.filterCheck(ops); err != nil {
		return err
	}
	h := newHasher(ItemPushFilter)
	filterHash(&h, ops)
	aux := l.addFilter(ops)
	var local Rect
	for _, o := range ops {
		if o.Kind == FilterSVG {
			// The filter region can paint where the content does not.
			local = unionRect(local, o.Region)
		}
	}
	return l.pushItem(Item{Kind: ItemPushFilter, ID: id, aux: aux}, local, uint64(h))
}

// PopFilter closes the innermost filter.
func (l *DisplayList) PopFilter() error { return l.pop(ItemPopFilter) }

// PushMask opens a mask scope. Directly inside it come zero to 16 mask layers,
// bottom layer first, each painted into a transparent layer; the items after
// the layers are the masked content, multiplied by the combined coverage. A
// mask with no layers hides its content.
func (l *DisplayList) PushMask(id ItemID) error {
	if err := l.precheck(id, true); err != nil {
		return err
	}
	return l.pushItem(Item{Kind: ItemPushMask, ID: id}, Rect{}, uint64(newHasher(ItemPushMask)))
}

// PopMask closes the innermost mask.
func (l *DisplayList) PopMask() error { return l.pop(ItemPopMask) }

// PushMaskLayer opens one mask layer; it is valid only directly inside a mask.
func (l *DisplayList) PushMaskLayer(id ItemID, mode MaskMode, comp MaskComposite) error {
	if err := l.precheck(id, true); err != nil {
		return err
	}
	if mode > MaskLuminance || comp > MaskCompositeExclude {
		return l.errf("%w: mask layer", ErrListStructure)
	}
	h := newHasher(ItemPushMaskLayer)
	h.u64(uint64(mode))
	h.u64(uint64(comp))
	return l.pushItem(Item{Kind: ItemPushMaskLayer, ID: id, Mode: mode, Composite: comp}, Rect{}, uint64(h))
}

// PopMaskLayer closes the innermost mask layer.
func (l *DisplayList) PopMaskLayer() error { return l.pop(ItemPopMaskLayer) }

// PushHost opens a host scope: it names a pass with an integer the host chose
// and draws nothing of its own. Its value joins the context hash of everything
// inside, so changing only the number damages exactly what is inside. A list
// with a host scope needs format 1.3.
func (l *DisplayList) PushHost(id ItemID, value int32) error {
	if err := l.precheck(id, true); err != nil {
		return err
	}
	h := newHasher(ItemPushHost)
	h.u64(uint64(uint32(value)))
	return l.pushItem(Item{Kind: ItemPushHost, ID: id, Host: value}, Rect{}, uint64(h))
}

// PopHost closes the innermost host scope.
func (l *DisplayList) PopHost() error { return l.pop(ItemPopHost) }

// ---- patching and re-derivation ----

// rederive recomputes the derived fields (bounds, contexts, hashes of
// pushes) of items from..to inclusive after a payload of the push at from
// changed, starting from the state around it. It allocates nothing once the
// list's stack has grown.
func (l *DisplayList) rederive(from, to int) {
	save := l.stack
	l.stack = l.tmp[:0]
	var chain [ListMaxScopeDepth + 1]int32
	n := 0
	for p := l.items[from].Parent; p >= 0 && n < len(chain); p = l.items[p].Parent {
		chain[n] = p
		n++
	}
	st := scope{idx: -1, m: identityAffine, proj: -1, layerM: identityAffine}
	for k := n - 1; k >= 0; k-- {
		st = l.scopeFor(st, chain[k], &l.items[chain[k]])
		l.stack = append(l.stack, st)
	}
	for i := from; i <= to; i++ {
		it := &l.items[i]
		cur := l.state()
		switch {
		case it.Kind.IsPush():
			it.Context = cur.ctx
			if it.Kind == ItemPushTransform3D {
				a := it.aux
				l.mats3[a+1] = mul3D(l.mats3[a], liftAffine(cur.m))
			}
			l.stack = append(l.stack, l.scopeFor(cur, int32(i), it))
		case it.Kind.IsPop():
			l.stack = l.stack[:len(l.stack)-1]
		default:
			it.Context = cur.ctx
			it.Root, it.Layer = l.rootBounds(it.Local, &cur)
		}
	}
	l.tmp = l.stack[:0]
	l.stack = save
}

// CloseScopes pops every open scope, innermost first, so a list built by a
// program that stopped part way is valid. It returns the first error a pop
// gives (the list is full).
func (l *DisplayList) CloseScopes() error {
	for t := l.top(); t != nil; t = l.top() {
		if err := l.pop(PopOf(t.kind)); err != nil {
			return err
		}
	}
	return nil
}
