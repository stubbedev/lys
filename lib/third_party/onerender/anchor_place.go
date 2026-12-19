package onerender

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

func isSide(s string) bool {
	_, ok := sideEdge[s]
	return ok
}

func parseFloat(s string) (float64, bool) {
	f, err := strconv.ParseFloat(s, 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

func formatNum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// Placing an absolutely positioned box that references anchors: the
// containing block shrinks to the position-area, anchor functions become
// lengths, the alignments follow the area, and a box that overflows tries
// its position-try fallbacks (CSS Anchor Positioning 1).

// optVal is one property of a position option: a length, or the text of a
// value that holds anchor functions.
type optVal struct {
	l   Length
	raw string
}

// optSet is the accepted @position-try properties of one position option.
type optSet struct {
	v      [apAlignSelf]optVal
	self   [2]Alignment // align-self, justify-self
	area   areaSpec
	ops    []uint8 // flips to apply to the area once its tracks are known
	anchor posAnchor
}

// anchorPlace carries what placing a box in a position option adds to the
// ordinary absolute placement.
type anchorPlace struct {
	// orig is the containing block before position-area changed it.
	orig Rect
	// clampX and clampY keep the margin box inside orig along that axis
	// (the scroll safety limit of the default alignment, CSS Box Alignment
	// 3 section 4.4).
	clampX, clampY bool
	// scrollX and scrollY say which sides of orig the clamp holds when the
	// containing block scrolls: content cannot scroll past its start edges,
	// so only those are limits (0 both sides, 1 the low side, 2 the high side).
	scrollX, scrollY uint8
	// startHiX and startHiY say that the start side of the containing
	// block's writing mode is the high side (right or bottom) on that axis:
	// a box too big to fit falls back to start alignment there.
	startHiX, startHiY bool
	// cx and cy are the centre the box takes along an axis in anchor-center
	// alignment.
	cx, cy     float64
	hasX, hasY bool
	// The results: the inset-modified containing block and the margin box.
	imcb, mbox Rect
	// invalid says an anchor reference found no anchor.
	invalid bool
	// zero is set when the containing block had a negative size, which a
	// box cannot be inside.
	zero bool
}

func baseOpt(st *Style, fr WritingMode) optSet {
	as := st.anchor
	var o optSet
	for i := apTop; i <= apLeft; i++ {
		o.v[i].l = st.Inset[i]
	}
	o.v[apWidth].l, o.v[apHeight].l = st.Width, st.Height
	o.v[apMinW].l, o.v[apMinH].l = st.MinWidth, st.MinHeight
	o.v[apMaxW].l, o.v[apMaxH].l = st.MaxWidth, st.MaxHeight
	for e := EdgeTop; e <= EdgeLeft; e++ {
		o.v[apMarginT+anchorProp(e)].l = st.Margin[e]
	}
	o.self = [2]Alignment{st.Grid.AlignSelf, st.Grid.JustifySelf}
	if as == nil {
		return o
	}
	for i := apTop; i < apAlignSelf; i++ {
		if as.decl[i] != "" {
			o.v[frameProp(fr, i)] = optVal{raw: frameRaw(as.decl[i], fr)}
		}
	}
	if as.decl[apAlignSelf] != "" {
		o.self[0] = parseAlignment(asciiLower(as.decl[apAlignSelf]))
	}
	if as.decl[apJustifySelf] != "" {
		o.self[1] = parseAlignment(asciiLower(as.decl[apJustifySelf]))
	}
	o.area, o.anchor = as.area, as.pos
	return o
}

// overlay applies the declarations of a @position-try rule.
func (o *optSet) overlay(ds []tryDecl, st *Style, u unitCtx, fr WritingMode) {
	rtl, mode := st.Direction == DirectionRTL, st.WritingMode
	for _, d := range ds {
		val := trimSpace(d.value)
		if strings.HasSuffix(asciiLower(val), "!important") {
			continue // !important makes the property invalid there
		}
		for i := anchorProp(0); i < nAnchorProps; i++ {
			v, ok := declValueFor(d.name, val, anchorPropNames[i], rtl, mode)
			if !ok && d.name == "place-self" && (i == apAlignSelf || i == apJustifySelf) {
				f := splitTokens(val)
				switch {
				case len(f) == 0:
				case i == apAlignSelf || len(f) == 1:
					v, ok = f[0], true
				default:
					v, ok = f[1], true
				}
			}
			if !ok {
				continue
			}
			v = trimSpace(v)
			fi := frameProp(fr, i)
			switch {
			case i < apAlignSelf:
				if lv := asciiLower(v); lv == "unset" || lv == "initial" {
					// The property takes its initial value, whatever the base
					// style said (CSS Anchor Positioning 1 section 6.4).
					switch {
					case fi == apMaxW || fi == apMaxH:
						o.v[fi] = optVal{l: Length{Kind: LengthNone}}
					case fi >= apMarginT || fi == apMinW || fi == apMinH:
						o.v[fi] = optVal{l: PxLength(0)}
					default:
						o.v[fi] = optVal{l: Length{}}
					}
				} else if hasAnchorFn(v) {
					o.v[fi] = optVal{raw: frameRaw(v, fr)}
				} else if l, ok := ParseLength(pxify(v, u, true)); ok {
					o.v[fi] = optVal{l: l}
				}
			case i == apAlignSelf:
				o.self[0] = parseAlignment(asciiLower(v))
			case i == apJustifySelf:
				o.self[1] = parseAlignment(asciiLower(v))
			case i == apArea:
				o.area, o.ops = parsePositionArea(v), nil
			case i == apAnchor:
				o.anchor = parsePositionAnchor(v)
			}
		}
	}
}

// edgeMap maps each physical edge to the one a flip moves it to.
type edgeMap [4]Edge

func tacticMap(t uint8, m WritingMode, d Direction, fr WritingMode) edgeMap {
	id := edgeMap{EdgeTop, EdgeRight, EdgeBottom, EdgeLeft}
	swap := func(a, b Edge) { id[a], id[b] = b, a }
	bs, be := blockEdges(m)
	is, ie := inlineEdges(m)
	if d == DirectionRTL {
		is, ie = ie, is
	}
	switch t {
	case tacX:
		swap(frameEdge(fr, EdgeLeft), frameEdge(fr, EdgeRight))
	case tacY:
		swap(frameEdge(fr, EdgeTop), frameEdge(fr, EdgeBottom))
	case tacBlock:
		swap(bs, be)
	case tacInline:
		swap(is, ie)
	case tacStart:
		swap(bs, is)
		swap(be, ie)
	}
	return id
}

func edgeAxisX(e Edge) bool { return e == EdgeLeft || e == EdgeRight }

func oppositeEdge(e Edge) Edge { return (e + 2) % 4 }

var sideEdge = map[string]Edge{"top": EdgeTop, "right": EdgeRight, "bottom": EdgeBottom, "left": EdgeLeft}
var edgeSide = [4]string{"top", "right", "bottom", "left"}

// flipAlign mirrors an alignment across an axis.
func flipAlign(a Alignment) Alignment {
	switch a.Kind {
	case AlignStart:
		a.Kind = AlignEnd
	case AlignEnd:
		a.Kind = AlignStart
	case AlignSelfStart:
		a.Kind = AlignSelfEnd
	case AlignSelfEnd:
		a.Kind = AlignSelfStart
	case AlignFlexStart:
		a.Kind = AlignFlexEnd
	case AlignFlexEnd:
		a.Kind = AlignFlexStart
	case AlignLeft:
		a.Kind = AlignRight
	case AlignRight:
		a.Kind = AlignLeft
	case AlignFlowStart:
		a.Kind = AlignFlowEnd
	case AlignFlowEnd:
		a.Kind = AlignFlowStart
	}
	return a
}

// rewriteFn rewrites the anchor functions of a value for a property that moved
// from one edge to another (CSS Anchor Positioning 1 section 6.5.2).
func rewriteFn(raw string, from, to Edge, m edgeMap, swapAxes bool) string {
	var out strings.Builder
	pos := 0
	for n := 0; n < 64; n++ {
		st, open, size, ok := anchorFnAt(raw, pos)
		if !ok {
			break
		}
		end := anchorParenEnd(raw, open)
		if end < 0 {
			break
		}
		out.WriteString(raw[pos:st])
		out.WriteString(raw[st:open])
		args := raw[open:end]
		first, rest := args, ""
		if i := strings.IndexByte(args, ','); i >= 0 {
			first, rest = args[:i], args[i:]
		}
		ws := splitTokens(strings.TrimSpace(first))
		for i, w := range ws {
			lw := asciiLower(w)
			if isDashedIdent(w) {
				continue
			}
			if size {
				if swapAxes {
					switch lw {
					case "width":
						ws[i] = "height"
					case "height":
						ws[i] = "width"
					case "block":
						ws[i] = "inline"
					case "inline":
						ws[i] = "block"
					case "self-block":
						ws[i] = "self-inline"
					case "self-inline":
						ws[i] = "self-block"
					}
				}
				continue
			}
			opposing := !swapAxes && to == oppositeEdge(from)
			switch {
			case isSide(lw):
				ws[i] = edgeSide[m[sideEdge[lw]]]
			case opposing && lw == "start":
				ws[i] = "end"
			case opposing && lw == "end":
				ws[i] = "start"
			case opposing && lw == "self-start":
				ws[i] = "self-end"
			case opposing && lw == "self-end":
				ws[i] = "self-start"
			case opposing && strings.HasSuffix(lw, "%"):
				if f, ok := parseFloat(lw[:len(lw)-1]); ok {
					ws[i] = formatNum(100-f) + "%"
				}
			}
		}
		out.WriteString(strings.Join(ws, " "))
		out.WriteString(rest)
		out.WriteString(")")
		pos = end + 1
	}
	out.WriteString(raw[pos:])
	return out.String()
}

// flip applies one try tactic to a position option.
func (o *optSet) flip(t uint8, cbMode WritingMode, cbDir Direction, fr WritingMode) {
	m := tacticMap(t, cbMode, cbDir, fr)
	old := *o
	swapAxes := edgeAxisX(m[EdgeTop])
	val := func(src optVal, from, to Edge) optVal {
		if src.raw != "" {
			src.raw = rewriteFn(src.raw, from, to, m, swapAxes)
		}
		return src
	}
	for e := EdgeTop; e <= EdgeLeft; e++ {
		o.v[m[e]] = val(old.v[e], e, m[e])
		o.v[apMarginT+anchorProp(m[e])] = val(old.v[apMarginT+anchorProp(e)], e, m[e])
	}
	if swapAxes {
		for _, p := range [...][2]anchorProp{{apWidth, apHeight}, {apMinW, apMinH}, {apMaxW, apMaxH}} {
			o.v[p[0]], o.v[p[1]] = val(old.v[p[1]], EdgeTop, EdgeLeft), val(old.v[p[0]], EdgeLeft, EdgeTop)
		}
		o.self[0], o.self[1] = old.self[1], old.self[0]
	} else {
		// Opposing sides along an axis: the alignment of that axis mirrors.
		if m[EdgeTop] != EdgeTop {
			o.self[0] = flipAlign(old.self[0])
		}
		if m[EdgeLeft] != EdgeLeft {
			o.self[1] = flipAlign(old.self[1])
		}
	}
	o.ops = append(append([]uint8(nil), old.ops...), t)
}

// anchorTracks applies the flips of an option to the tracks of its area.
func flipTracks(t areaTracks, ops []uint8, cbMode WritingMode, cbDir Direction, fr WritingMode) areaTracks {
	for _, op := range ops {
		m := tacticMap(op, cbMode, cbDir, fr)
		mir := func(a, b int) (int, int) { return 3 - b, 3 - a }
		switch {
		case m[EdgeLeft] == EdgeRight:
			t.x0, t.x1 = mir(t.x0, t.x1)
		case m[EdgeTop] == EdgeBottom:
			t.y0, t.y1 = mir(t.y0, t.y1)
		}
		switch op {
		case tacStart:
			// Swap the block and inline tracks through the start-relative
			// ranges.
			bs, _ := blockEdges(cbMode)
			bAxisX := edgeAxisX(bs)
			var bl, bh, il, ih int
			bLow, iLow := blockLow(cbMode), inlineLow(cbMode, cbDir)
			if bAxisX {
				bl, bh, il, ih = t.x0, t.x1, t.y0, t.y1
			} else {
				bl, bh, il, ih = t.y0, t.y1, t.x0, t.x1
			}
			if !bLow {
				bl, bh = 3-bh, 3-bl
			}
			if !iLow {
				il, ih = 3-ih, 3-il
			}
			// Now start-relative; swap and convert back.
			bl, bh, il, ih = il, ih, bl, bh
			if !bLow {
				bl, bh = 3-bh, 3-bl
			}
			if !iLow {
				il, ih = 3-ih, 3-il
			}
			if bAxisX {
				t.x0, t.x1, t.y0, t.y1 = bl, bh, il, ih
			} else {
				t.y0, t.y1, t.x0, t.x1 = bl, bh, il, ih
			}
		}
	}
	return t
}

// imcbOf returns the inset-modified containing block: the containing block
// less its insets, an auto inset counting as zero.
func imcbOf(st *Style, cb Rect) Rect {
	in := func(l Length, basis float64) float64 {
		if l.IsAuto() {
			return 0
		}
		return l.Resolve(basis)
	}
	l, r := in(st.Inset[EdgeLeft], cb.W), in(st.Inset[EdgeRight], cb.W)
	t, b := in(st.Inset[EdgeTop], cb.H), in(st.Inset[EdgeBottom], cb.H)
	return Rect{cb.X + l, cb.Y + t, cb.W - l - r, cb.H - t - b}
}

// prepared is a position option made concrete: the style to lay out with
// and the containing block.
type prepared struct {
	eff  *Style
	cb   Rect
	ap   *anchorPlace
	imcb Rect
}

// prepare turns a position option into a style and a containing block.
func (e *anchorEnv) prepare(o optSet, orig Rect) prepared {
	base := e.own
	eff := new(Style)
	*eff = *base
	ac := new(anchorStyle)
	*ac = *base.anchor
	eff.anchor = ac
	e.pos, e.defDone, e.def, e.look = o.anchor, false, nil, nil
	e.invalid = false
	cb := orig
	e.cb = orig
	ap := &anchorPlace{orig: orig}
	var tr areaTracks
	areaOn := false
	if o.area.set {
		if d := e.defaultAnchor(); d != nil {
			tr = flipTracks(o.area.tracks(e.cbMode, e.cbDir, e.ownMode, base.Direction, e.fr), o.ops, e.cbMode, e.cbDir, e.fr)
			xs := [4]float64{math.Min(orig.X, d.x0), d.x0, d.x1, math.Max(orig.X+orig.W, d.x1)}
			ys := [4]float64{math.Min(orig.Y, d.y0), d.y0, d.y1, math.Max(orig.Y+orig.H, d.y1)}
			cb = Rect{xs[tr.x0], ys[tr.y0], math.Max(0, xs[tr.x1]-xs[tr.x0]), math.Max(0, ys[tr.y1]-ys[tr.y0])}
			areaOn = true
		}
	}
	e.cb = cb
	for i := apTop; i < apAlignSelf; i++ {
		v := o.v[i]
		l := v.l
		if v.raw != "" {
			var ok bool
			if l, ok = e.evalLength(i, v.raw); !ok {
				l = initialAnchorLength(i)
			}
		}
		switch {
		case i <= apLeft:
			eff.Inset[i] = l
		case i == apWidth:
			eff.Width = l
		case i == apHeight:
			eff.Height = l
		case i == apMinW:
			eff.MinWidth = l
		case i == apMinH:
			eff.MinHeight = l
		case i == apMaxW:
			eff.MaxWidth = l
		case i == apMaxH:
			eff.MaxHeight = l
		default:
			eff.Margin[Edge(i-apMarginT)] = l
		}
	}
	ac.area, ac.pos = o.area, o.anchor
	if !areaOn {
		ac.area = areaSpec{}
	}
	eff.Grid.AlignSelf, eff.Grid.JustifySelf = o.self[0], o.self[1]
	// Alignment, per axis: x is justify-self over left and right, y is
	// align-self over top and bottom.
	axis := func(self *Alignment, e0, e1 Edge, lo, hi int, center *float64, has *bool, clamp *bool, scroll *uint8, c0, c1 float64) {
		k := self.Kind
		auto0, auto1 := eff.Inset[e0].IsAuto(), eff.Inset[e1].IsAuto()
		anchorCenter := k == AlignAnchorCenter
		if areaOn && (k == AlignNormal || k == AlignAuto) {
			explicitUnsafe := self.Unsafe
			if self.Safe {
				// Explicit safe keeps the box inside the whole containing
				// block, not just its unscrollable sides.
				*scroll = 0
			}
			switch {
			case auto0 != auto1:
				if auto1 {
					*self = Alignment{Kind: AlignLeft, Unsafe: true}
				} else {
					*self = Alignment{Kind: AlignRight, Unsafe: true}
				}
			case lo == 1 && hi == 2:
				*self = Alignment{Kind: AlignCenter}
			case lo == 0 && hi == 3:
				*self = Alignment{Kind: AlignAnchorCenter}
				anchorCenter = true
			case lo == 0:
				*self = Alignment{Kind: AlignRight}
			default:
				*self = Alignment{Kind: AlignLeft}
			}
			// An explicit unsafe keyword keeps the alignment as given even
			// when the box overflows (CSS Box Alignment 3 section 4.4).
			self.Unsafe = self.Unsafe || explicitUnsafe
			if self.Kind != AlignAnchorCenter && !self.Unsafe {
				*clamp = true
			}
		}
		if self.Kind == AlignAnchorCenter {
			anchorCenter = true
		}
		if anchorCenter {
			d := e.defaultAnchor()
			if d == nil {
				e.invalid = true
				*self = Alignment{Kind: AlignCenter, Safe: self.Safe, Unsafe: self.Unsafe}
				return
			}
			*center, *has = (c0+c1)/2, true
			if !self.Unsafe {
				*clamp = true
			}
		}
		if areaOn || anchorCenter && *has {
			if auto0 {
				eff.Inset[e0] = PxLength(0)
			}
			if auto1 {
				eff.Inset[e1] = PxLength(0)
			}
			if eff.Margin[e0].IsAuto() {
				eff.Margin[e0] = PxLength(0)
			}
			if eff.Margin[e1].IsAuto() {
				eff.Margin[e1] = PxLength(0)
			}
		}
	}
	ap.scrollX, ap.scrollY = e.scrollX, e.scrollY
	inlineHi, blockHi := e.cbDir == DirectionRTL, e.cbMode == WritingModeVerticalRl
	ap.startHiX, ap.startHiY = inlineHi, blockHi
	if e.cbMode.Vertical() {
		ap.startHiX, ap.startHiY = blockHi, inlineHi
	}
	d := e.defaultAnchor()
	var dx0, dx1, dy0, dy1 float64
	if d != nil {
		dx0, dx1, dy0, dy1 = d.x0, d.x1, d.y0, d.y1
	}
	axis(&eff.Grid.JustifySelf, EdgeLeft, EdgeRight, tr.x0, tr.x1, &ap.cx, &ap.hasX, &ap.clampX, &ap.scrollX, dx0, dx1)
	axis(&eff.Grid.AlignSelf, EdgeTop, EdgeBottom, tr.y0, tr.y1, &ap.cy, &ap.hasY, &ap.clampY, &ap.scrollY, dy0, dy1)
	if !areaOn {
		// Without a region, the tracks only matter to the alignment above.
		ap.clampX, ap.clampY = ap.clampX && ap.hasX, ap.clampY && ap.hasY
	}
	eff.Flex.AlignSelf, eff.Flex.JustifySelf = eff.Grid.AlignSelf, eff.Grid.JustifySelf
	ap.invalid = e.invalid || o.area.set && !areaOn
	return prepared{eff: eff, cb: cb, ap: ap, imcb: imcbOf(eff, cb)}
}

func initialAnchorLength(i anchorProp) Length {
	switch {
	case i >= apMarginT:
		return PxLength(0)
	case i == apMaxW || i == apMaxH:
		return Length{Kind: LengthNone}
	}
	return Length{}
}

// placeAnchored places a box that uses anchor positioning.
func (c *layoutCtx) placeAnchored(pd pendingPos, cbFrag *Fragment, cb Rect, cbDir Direction) {
	b := pd.box
	base := b.Style
	cbMode := WritingModeHorizontalTb
	if cbFrag.Box != nil && cbFrag.Box.Style != nil {
		cbMode = cbFrag.Box.Style.WritingMode
	}
	// Inside a vertical frame the boxes are in the frame's logical
	// coordinates, where every mode of that flow reads as horizontal-tb; only
	// the physical keywords of the style still name physical sides.
	fr, ownMode := c.frame, base.WritingMode
	if fr.Vertical() {
		if cbMode.flow() == fr.flow() {
			cbMode = WritingModeHorizontalTb
		}
		if ownMode.flow() == fr.flow() {
			ownMode = WritingModeHorizontalTb
		}
	} else {
		fr = WritingModeHorizontalTb
	}
	// A box in a grid area has the area as its original containing block
	// (CSS Grid 2 section 9.4); position-area lines are laid out in it.
	if ga, _, _, _, ok := c.absGridArea(pd, cbFrag); ok {
		cb = areaRect(ga, cbFrag, cb)
	}
	e := &anchorEnv{c: c, b: b, own: base, cbFrag: cbFrag, cbMode: cbMode, cbDir: cbDir, fr: fr, ownMode: ownMode, idx: c.anchorsOf(cbFrag), u: base.anchor.u}
	e.scrollX, e.scrollY = c.scrollSafety(cbFrag, base, cbMode, cbDir)
	baseOpt0 := baseOpt(base, fr)
	opts := []optSet{baseOpt0}
	for _, t := range base.anchor.tries {
		o := baseOpt0
		o.ops = nil
		if t.name != "" {
			ds, ok := c.p.anchorTries(t.name)
			if !ok {
				continue
			}
			o.overlay(ds, base, base.anchor.u, fr)
		}
		if t.hasArea {
			o.area, o.ops = t.area, nil
		}
		for _, tac := range t.tactics {
			o.flip(tac, cbMode, cbDir, fr)
		}
		opts = append(opts, o)
		if len(opts) > 16 {
			break
		}
	}
	type cand struct {
		o optSet
		p prepared
		i int
	}
	cands := make([]cand, len(opts))
	for i, o := range opts {
		cands[i] = cand{o: o, i: i}
		if len(opts) > 1 {
			cands[i].p = e.prepare(o, cb)
		}
	}
	if base.anchor.order != toNormal && len(cands) > 1 {
		size := func(p prepared) float64 {
			switch base.anchor.order {
			case toMostWidth:
				return p.imcb.W
			case toMostHeight:
				return p.imcb.H
			case toMostBlock:
				if cbMode.Vertical() {
					return p.imcb.W
				}
				return p.imcb.H
			}
			if cbMode.Vertical() {
				return p.imcb.H
			}
			return p.imcb.W
		}
		sort.SliceStable(cands, func(i, j int) bool { return size(cands[i].p) > size(cands[j].p) })
	}
	chosen := 0
	if len(cands) > 1 {
		chosen = -1
		for k, cd := range cands {
			f, ap := c.placeWith(pd, cbFrag, cd.p, cbDir, e, true)
			fits := f != nil && !ap.zero && ap.mbox.X >= ap.imcb.X-0.01 && ap.mbox.Y >= ap.imcb.Y-0.01 &&
				ap.mbox.X+ap.mbox.W <= ap.imcb.X+ap.imcb.W+0.01 && ap.mbox.Y+ap.mbox.H <= ap.imcb.Y+ap.imcb.H+0.01
			if fits {
				chosen = k
				break
			}
		}
		if chosen < 0 {
			for k, cd := range cands {
				if cd.i == 0 {
					chosen = k
				}
			}
		}
	}
	cd := cands[chosen]
	if len(opts) == 1 {
		cd.p = e.prepare(cd.o, cb)
	}
	f, ap := c.placeWith(pd, cbFrag, cd.p, cbDir, e, false)
	if f != nil && ap != nil {
		// position-visibility (section 6): hide the box when the option in
		// use overflows its inset-modified containing block, or when an
		// anchor it refers to is missing.
		fits := !ap.zero && ap.mbox.X >= ap.imcb.X-0.01 && ap.mbox.Y >= ap.imcb.Y-0.01 &&
			ap.mbox.X+ap.mbox.W <= ap.imcb.X+ap.imcb.W+0.01 && ap.mbox.Y+ap.mbox.H <= ap.imcb.Y+ap.imcb.H+0.01
		vis := base.anchor.vis
		f.anchorHidden = vis&pvNoOverflow != 0 && !fits || vis&pvAnchorValid != 0 && ap.invalid
	}
}

// placeWith lays the box out in a prepared option and returns its fragment;
// with trial set the fragment is not added to the containing block.
func (c *layoutCtx) placeWith(pd pendingPos, cbFrag *Fragment, p prepared, cbDir Direction, e *anchorEnv, trial bool) (*Fragment, *anchorPlace) {
	b := pd.box
	old := b.Style
	b.Style = p.eff
	b.dropCaches()
	pd.ap = p.ap
	f := c.placeAbsAt(pd, cbFrag, p.cb, cbDir, trial)
	b.Style = old
	if f == nil {
		return nil, p.ap
	}
	b.dropCaches()
	return f, p.ap
}

// anchorTries finds a @position-try rule by name.
func (p *Page) anchorTries(name string) ([]tryDecl, bool) {
	if p.styles == nil {
		return nil, false
	}
	r, ok := p.styles.PositionTry(name)
	if !ok {
		return nil, false
	}
	ds := make([]tryDecl, 0, len(r.Declarations))
	for _, d := range r.Declarations {
		ds = append(ds, tryDecl{d.Property, d.Value})
	}
	return ds, true
}

// finishAnchored applies what anchoring adds after the ordinary placement:
// centring on the anchor and the scroll safety limit, and records the margin
// box and the inset-modified containing block. x and y are the border box
// origin; the edges are the used margins.
func (ap *anchorPlace) finish(x, y float64, f *Fragment, ml, mr, mt, mb float64, st *Style, cb Rect) (float64, float64) {
	imcb := imcbOf(st, cb)
	ap.zero = imcb.W < 0 || imcb.H < 0
	ap.imcb = Rect{imcb.X, imcb.Y, math.Max(imcb.W, 0), math.Max(imcb.H, 0)}
	fit := func(pos, size, lo, hi float64, startHi bool) float64 {
		if size > hi-lo {
			if startHi {
				return hi - size
			}
			return lo
		}
		return math.Min(math.Max(pos, lo), hi-size)
	}
	mw, mh := f.W+ml+mr, f.H+mt+mb
	if ap.hasX {
		x = ap.cx - float64(mw/2) + ml
	}
	if ap.hasY {
		y = ap.cy - float64(mh/2) + mt
	}
	// fitSide limits one side only: a scrolling containing block lets the
	// box overflow towards the end of its scrollable area.
	fitSide := func(pos, size, lo, hi float64, side uint8, startHi bool) float64 {
		switch side {
		case 1:
			return math.Max(pos, lo)
		case 2:
			return math.Min(pos, hi-size)
		}
		return fit(pos, size, lo, hi, startHi)
	}
	// A box centred on its anchor is kept inside the inset-modified
	// containing block, the alignment container of an absolutely positioned
	// box (CSS Box Alignment 3 section 4.4); a box too big for it, and
	// other alignments, keep to the containing block itself.
	if ap.clampX {
		lo, hi := ap.orig.X, ap.orig.X+ap.orig.W
		if ap.hasX && mw <= ap.imcb.W || ap.imcb.X < lo-0.01 || ap.imcb.X+ap.imcb.W > hi+0.01 {
			// An area that reaches beyond the containing block, beside an
			// anchor that is outside it, is the box's own alignment
			// container (observed in browsers).
			lo, hi = ap.imcb.X, ap.imcb.X+ap.imcb.W
		}
		x = fitSide(x-ml, mw, lo, hi, ap.scrollX, ap.startHiX) + ml
	}
	if ap.clampY {
		lo, hi := ap.orig.Y, ap.orig.Y+ap.orig.H
		if ap.hasY && mh <= ap.imcb.H || ap.imcb.Y < lo-0.01 || ap.imcb.Y+ap.imcb.H > hi+0.01 {
			lo, hi = ap.imcb.Y, ap.imcb.Y+ap.imcb.H
		}
		y = fitSide(y-mt, mh, lo, hi, ap.scrollY, ap.startHiY) + mt
	}
	ap.mbox = Rect{x - ml, y - mt, mw, mh}
	return x, y
}

// scrollSafety says which sides of the containing block the scroll safety
// limit holds (CSS Box Alignment 3 section 4.4): a root or scroll container
// can scroll towards its end sides only, so a box may overflow there but not
// past the start sides. Boxes in the root's own area add scrollable overflow
// themselves, so for them the root always scrolls; a fixed box does not, so
// the viewport scrolls under it only when the page content is larger than the
// viewport in that axis. The result is per axis, x then y: 0 both sides, 1
// the low side, 2 the high side.
func (c *layoutCtx) scrollSafety(cbFrag *Fragment, st *Style, mode WritingMode, dir Direction) (x, y uint8) {
	if cbFrag == nil {
		return 0, 0
	}
	isRoot := cbFrag.Box != nil && cbFrag.Box == c.p.rootBox
	scrollsX, scrollsY := isRoot, isRoot
	if isRoot && st.Position == PositionFixed {
		right, bottom := cbFrag.W, cbFrag.H
		for _, ch := range cbFrag.Children {
			right, bottom = math.Max(right, ch.X+ch.W), math.Max(bottom, ch.Y+ch.H)
		}
		scrollsX, scrollsY = right > c.vw+0.01, bottom > c.vh+0.01
	}
	if cb := cbFrag.Box; cb != nil && cb.Style != nil {
		scrollsX = scrollsX || cb.Style.OverflowX != OverflowVisible
		scrollsY = scrollsY || cb.Style.OverflowY != OverflowVisible
	}
	// Start side of the inline axis, then of the block axis.
	inline, block := uint8(1), uint8(1)
	if dir == DirectionRTL {
		inline = 2
	}
	if mode == WritingModeVerticalRl {
		block = 2
	}
	sx, sy := inline, block
	if mode.Vertical() {
		sx, sy = block, inline
	}
	if !scrollsX {
		sx = 0
	}
	if !scrollsY {
		sy = 0
	}
	return sx, sy
}
