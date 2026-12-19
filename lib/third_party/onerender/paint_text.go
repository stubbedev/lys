package onerender

import (
	"math"

	"recursiveai.org/go/onefont"
)

// paintText paints one text fragment: text shadows, underlines and
// overlines, the glyph runs, then line-through (CSS Text Decoration 3
// section 2: underlines and overlines paint below the text, line-through
// above it).
func (q *painter) paintText(op *paintOp) {
	if f := op.f; f.Box != nil && f.Box.Style.WritingMode.Vertical() && len(f.Runs) > 0 && f.Node != NoNode {
		q.paintVerticalText(op)
		return
	}
	q.paintTextLine(op)
}

// paintTextLine paints a text fragment whose lines run left to right.
func (q *painter) paintTextLine(op *paintOp) {
	f := op.f
	if f.Box == nil || len(f.Runs) == 0 {
		return
	}
	st := f.Box.Style
	if skipVisible(st) {
		return
	}
	mst := st
	if f.textSt != nil {
		mst = f.textSt
	}
	met := q.p.fonts.resolve(mst).metrics(mst.FontSize)
	base := op.y + met.ascent
	l := q.l
	node := f.Node
	if node == NoNode {
		return
	}
	l.SetNode(node)
	selected := q.paintSelection(op, node)
	decos := q.decorationsOf(f.Box)
	for _, d := range decos {
		q.paintDecoLines(node, d, op, base, met, false)
	}
	seq := int(q.seq[node])
	q.seq[node]++
	cut, hasCut := q.ellipsisCut(f)
	if hasCut && cut.hide {
		return
	}
	emit := func(part, shadow int, col Color, dx, dy, blur float64) {
		pen := op.x + dx
		room := math.Inf(1)
		if hasCut {
			room = cut.room
		}
		skip, skipW := 0.0, 0.0
		if hasCut && cut.rtl {
			skip = cut.skip
		}
		for ri, r := range f.Runs {
			if len(r.Glyphs) == 0 {
				continue
			}
			used := 0.0
			n, lo := len(r.Glyphs), 0
			if hasCut {
				// A right-to-left line hides the characters its string covers
				// at the start of the fragment.
				for lo < len(r.Glyphs) && skip > 1e-6 {
					skip -= r.Advances[lo]
					skipW += r.Advances[lo]
					pen += r.Advances[lo]
					lo++
				}
				n = lo
				for n < len(r.Glyphs) && used+r.Advances[n] <= room+1e-6 {
					used += r.Advances[n]
					n++
				}
				if n < len(r.Glyphs) && n > lo && len(r.Clusters) == len(r.Glyphs) {
					// Whole characters are hidden for the string, never part
					// of one (CSS Overflow 4 section 3.3: a grapheme cluster).
					if m := graphemeStart(f.Text, r.Clusters, lo, n); m < n {
						for ; n > m; n-- {
							used -= r.Advances[n-1]
						}
					}
				}
				room -= used
				if n == lo {
					continue
				}
			}
			r := r
			if n < len(r.Glyphs) || lo > 0 {
				// the line ends inside this run: the ellipsis follows the glyphs kept
				t := *r
				t.Glyphs, t.Advances, t.Clusters = r.Glyphs[lo:n], r.Advances[lo:n], r.Clusters[lo:n]
				if r.OffsetX != nil {
					t.OffsetX, t.OffsetY = r.OffsetX[lo:n], r.OffsetY[lo:n]
				}
				r = &t
			}
			xs, cl := q.pool.glyphBufs(len(r.Glyphs))
			runText, runLo := f.runSource(f.Runs[ri])
			var ys []float64
			if r.OffsetY != nil {
				ys = r.OffsetY
			}
			x := 0.0
			squeeze := r.tcy > 0 && r.tcy < 1
			for i := range r.Glyphs {
				if squeeze {
					xs[i] = x / r.tcy
				} else {
					xs[i] = x
				}
				if r.OffsetX != nil {
					xs[i] += r.OffsetX[i]
				}
				x += r.Advances[i]
				cl[i] = int32(r.Clusters[i] - runLo)
			}
			sb, ss := r.Face.synthesis(st)
			drawFace := q.p.runFace(r.Face, mst)
			if r.upright && r.tcy == 0 {
				// Upright characters are turned back one by one, each about
				// the centre of its own cell along the line, and centred in
				// the cell whatever its horizontal advance (CSS Writing Modes
				// 4 section 5.1).
				cy := base + dy - float64((met.ascent-met.descent)/2)
				k := r.Face.scale(r.Size)
				for i := range r.Glyphs {
					cell := r.Advances[i]
					cell -= st.LetterSpacing
					cx := pen + xs[i] + float64(cell/2)
					w := cell
					if r.Face.Face != nil {
						if a := float64(r.Face.Face.Advance(onefont.GlyphID(r.Glyphs[i]))) * k; a > 0 {
							w = a
						}
					}
					id := 1<<22 + ((seq*8+ri)*512+i%512)*2 + shadow
					turnedG := l.PushTransform(q.uid(node, partTextTurn, id), uprightMatrix(cx, cy)) == nil
					var gy []float64
					if ys != nil {
						gy = ys[i : i+1]
					}
					l.DrawGlyphRun(q.uid(node, part, id), GlyphRunSpec{
						Face: drawFace, Size: r.Face.drawSize(r.Size), Origin: [2]float64{cx - float64(w/2), base + dy}, Color: col,
						Glyphs: r.Glyphs[i : i+1], X: []float64{0}, Y: gy, Clusters: cl[i : i+1], Text: runText, RTL: r.RTL, Blur: blur, SynthBold: sb, SynthSlant: ss,
						Bounds: Rect{cx - float64(w/2), base + dy - met.ascent, w, met.ascent + met.descent},
					})
					if turnedG {
						_ = l.PopTransform()
					}
				}
				pen += x
				continue
			}
			turned := false
			if r.upright {
				// An upright run of a vertical line is turned back about the
				// centre of its em box (CSS Writing Modes 4 section 5.1).
				turned = l.PushTransform(q.uid(node, partTextTurn, 1000+seq*8+ri+shadow*2048), uprightMatrix(pen+float64(x/2), base+dy-float64((met.ascent-met.descent)/2))) == nil
			}
			squeezed := false
			bw := x
			if squeeze {
				bw = x / r.tcy
				// A combined cell wider than one em is drawn compressed
				// along the line, about the start of the cell (CSS Writing
				// Modes 4 section 9.1.3).
				squeezed = l.PushTransform(q.uid(node, partTextTurn, 1<<20+seq*8+ri+shadow*2048), Matrix{r.tcy, 0, 0, 1, pen - float64(pen*r.tcy), 0}) == nil
			}
			l.DrawGlyphRun(q.uid(node, part, seq*8+ri+shadow*2048), GlyphRunSpec{
				Face: drawFace, Size: r.Face.drawSize(r.Size), Origin: [2]float64{pen, base + dy}, Color: col,
				Glyphs: r.Glyphs, X: xs, Y: ys, Clusters: cl, Text: runText, RTL: r.RTL, Blur: blur, SynthBold: sb, SynthSlant: ss,
				Bounds: Rect{pen, base + dy - met.ascent, bw, met.ascent + met.descent},
			})
			if squeezed {
				_ = l.PopTransform()
			}
			if turned {
				_ = l.PopTransform()
			}
			pen += x
		}
		if hasCut && cut.ell != nil {
			// The ellipsis takes its baseline and colour from the block
			// container, not from the inline box it replaces text of (CSS
			// Overflow 4 section 3.3).
			ebase, ecol, emet := base, col, met
			ells := cut.ell
			est := st
			if line, off := lineAbove(f); line != nil && line.parent != nil && line.parent.Box != nil {
				cst := line.parent.Box.Style
				est = cst
				emet = q.p.fonts.resolve(cst).metrics(cst.FontSize)
				if skipVisible(cst) {
					// The string takes the container's visibility, not that of
					// the text it replaces.
					ells = nil
				}
				if !q.vcutSet {
					// In a vertical line the fragment is painted in a turned
					// frame where the ellipsis keeps the text's own baseline.
					ebase = op.y - off + line.baseline
				}
				if shadow == 0 {
					ecol = cst.Color
					if f.hasTextColor && f.Box.Style.Color == cst.Color {
						// The first line of the block is styled by ::first-line,
						// ellipsis included.
						ecol = f.textColor
					}
				}
			}
			epen := pen
			if cut.rtl {
				// Right against the characters kept.
				epen = op.x + dx + skipW - ellWidth(cut.ell)
			}
			for k, er := range ells {
				run := er.run
				xs, cl := q.pool.glyphBufs(len(run.Glyphs))
				w := 0.0
				for i := range run.Glyphs {
					xs[i] = w
					w += run.Advances[i]
					cl[i] = int32(run.Clusters[i])
				}
				id := seq*8 + 7 + shadow*2048
				if k > 0 {
					id = 1<<26 + (seq*64+k)*4096 + shadow
				}
				l.DrawGlyphRun(q.uid(node, part, id), GlyphRunSpec{
					Face: q.p.runFace(run.Face, est), Size: run.Face.drawSize(run.Size), Origin: [2]float64{epen, ebase + dy}, Color: ecol,
					Glyphs: run.Glyphs, X: xs, Clusters: cl, Text: er.text, RTL: run.RTL, Blur: blur,
					Bounds: Rect{epen, ebase + dy - emet.ascent, w, emet.ascent + emet.descent},
				})
				epen += w
			}
		}
	}
	sh := st.Paint.TextShadow
	for i := len(sh) - 1; i >= 0; i-- {
		dx, dy := sh[i].X, sh[i].Y
		if q.vcutSet && st.WritingMode.Vertical() {
			// Shadow offsets are physical: the turned frame of a vertical line
			// takes them back through the turn (CSS Text Decoration 3 section
			// 4.2).
			if st.WritingMode.flow() == flowSLR {
				dx, dy = -dy, dx
			} else {
				dx, dy = dy, -dx
			}
		}
		emit(partTextShadow, i+1, sh[i].Color, dx, dy, sh[i].Blur)
	}
	textColor := st.Color
	if st.HasTextFill {
		// -webkit-text-fill-color paints the glyphs in place of color.
		textColor = st.TextFill
	}
	if f.hasTextColor {
		textColor = f.textColor
	}
	emit(partText, 0, textColor, 0, 0, 0)
	if q.sel.Ink.A > 0 {
		for i, sp := range selected {
			if l.PushClipRect(q.uid(node, partSelectInk, i), Rect{op.x + sp[0], op.y, sp[1] - sp[0], op.f.H}) != nil {
				continue
			}
			emit(partSelectInk, 0, q.sel.Ink, 0, 0, 0)
			_ = l.PopClip()
		}
	}
	emphLo, emphHi := 0.0, math.Inf(1)
	if hasCut {
		if cut.rtl {
			emphLo = cut.skip
		} else {
			emphHi = cut.room
		}
	}
	if st.Emph.Mark != "" && !(hasCut && cut.hide) {
		q.paintEmphasis(op, base, met, textColor, emphLo, emphHi)
	}
	for _, d := range decos {
		q.paintDecoLines(node, d, op, base, met, true)
	}
}

// sameDeco reports whether two decorations are equal; an automatic offset is
// NaN, which never equals itself, so it is compared apart.
func sameDeco(a, b *DecorationSpec) bool {
	if a.Lines == 0 || math.IsNaN(a.Offset) != math.IsNaN(b.Offset) {
		return false
	}
	x, y := *a, *b
	x.Offset, y.Offset = 0, 0
	if !math.IsNaN(a.Offset) {
		x.Offset, y.Offset = a.Offset, b.Offset
	}
	return x == y
}

type decoRef struct {
	node NodeID
	box  *Box
	spec *DecorationSpec
}

// decorationsOf collects the decorations that apply to text in a box: those
// of the box and of every ancestor up to the block container that sets them
// (text-decoration propagates to in-flow inline descendants).
func (q *painter) decorationsOf(b *Box) []decoRef {
	out := q.pool.decos[:0]
	for a := b; a != nil; a = a.Parent {
		// A text box carries a copy of its parent's decoration: the parent
		// is the decorating box and draws the line once.
		copied := a.Kind == BoxText && a.Parent != nil && a.Parent.Style != nil && a.Parent.Style.Paint.Deco.Lines != 0
		if a.Kind == BoxText && !copied && a.Style != nil {
			// Text under an anonymous box that a block inside the decorating
			// inline made carries the same copy; the decorating ancestor draws.
			for u, depth := a.Parent, 0; u != nil && depth < 4096 && !copied; u, depth = u.Parent, depth+1 {
				copied = u.Style != nil && sameDeco(&u.Style.Paint.Deco, &a.Style.Paint.Deco)
			}
		}
		if a.Style != nil && a.Style.Paint.Deco.Lines != 0 && !copied {
			// An inline box split around a block is several boxes of one
			// element: its decoration is drawn once for the text, by the
			// nearest of them.
			dup := false
			for _, o := range out {
				if o.node == a.Node && a.Node != NoNode {
					dup = true
				}
			}
			if !dup {
				out = append(out, decoRef{a.Node, a, &a.Style.Paint.Deco})
			}
		}
		// CSS Text Decoration 3 section 2: a decoration reaches the in-flow
		// block children of the decorating box too (its EXAMPLE 1); floats,
		// absolutely positioned boxes and atomic inlines are left out.
		if a.Atomic || a.OutOfFlow {
			break
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	q.pool.decos = out
	return out
}

// decoFontSize is the font size that decoration offsets and thickness
// follow for the text of box b.
func decoFontSize(b *Box) float64 {
	if b.decoSize > 0 {
		return b.decoSize
	}
	return b.Style.FontSize
}

// decoFontSizeFor is the font size the decoration of box d follows for the
// text of box b: the decorating box's own, so that the line is uniform across
// the descendants that set other sizes (CSS Text Decoration 3 section 2.2).
// The text of an initial letter keeps the size it is given.
func decoFontSizeFor(b, d *Box) float64 {
	if b.decoSize > 0 || d == nil {
		return decoFontSize(b)
	}
	if d.Kind != BoxInline {
		// A decoration that reached the text through in-flow block
		// children belongs, for its metrics, to the block that holds the
		// text's lines (section 2's EXAMPLE 1).
		cb := b.Parent
		for depth := 0; cb != nil && (cb.Kind == BoxInline || cb.Kind == BoxText) && depth < 4096; depth++ {
			cb = cb.Parent
		}
		if cb != nil && cb != d {
			return decoFontSize(cb)
		}
	}
	return decoFontSize(d)
}

// decoShift is how far the baseline of the text of f lies below the baseline
// of the box d belongs to: the baseline of its line when that box is a block
// container, its own when it is an inline box. A decoration is drawn along
// that baseline whatever vertical-align the boxes between them have (CSS 2.2
// section 16.3.1: the lines of all the descendants are at the same position).
func (q *painter) decoShift(f *Fragment, d decoRef, textAscent float64) float64 {
	if d.box == nil || f.Box == nil || f.Box.Style.WritingMode.Vertical() || d.box.Style.WritingMode.Vertical() {
		return 0
	}
	rel := textAscent
	for c, depth := f, 0; c != nil && depth < 4096; c, depth = c.parent, depth+1 {
		switch {
		case c.Kind == FragLine:
			if d.box.Style.Display.IsInlineLevel() {
				return 0
			}
			return rel - c.baseline
		case c.Kind == FragInline && c.Box == d.box:
			st := d.box.Style
			m := q.p.fonts.resolve(st).metrics(st.FontSize)
			return rel - (st.BorderWidth[EdgeTop] + st.Padding[EdgeTop].Resolve(0) + m.ascent)
		}
		rel += c.Y
	}
	return 0
}

func (q *painter) paintDecoLines(owner NodeID, d decoRef, op *paintOp, base float64, met fontMetrics, over bool) {
	s := d.spec
	if owner == NoNode {
		return
	}
	// The lines follow the decorating box's baseline; the glyphs keep theirs.
	shift := q.decoShift(op.f, d, met.ascent)
	lbase, ly := base-shift, op.y-shift
	thick := s.Thickness
	if ut := q.fromFontThickness(d, met); s.FromFont && ut > 0 {
		// from-font takes the thickness the font file recommends (CSS Text
		// Decoration 3 section 2.2); it scales with the font's size-adjust
		// and follows the design a variable font is set at.
		thick = math.Round(ut*q.dpr) / q.dpr
	} else if thick <= 0 {
		// text-decoration-thickness: auto (CSS Text Decoration 3 section 2.2)
		// is left to the UA; observed in browsers, it is a tenth of the font
		// size cut to whole device pixels, and one pixel at least.
		thick = math.Floor(decoFontSizeFor(op.f.Box, d.box)/10*q.dpr) / q.dpr
	} else {
		thick = math.Round(thick*q.dpr) / q.dpr
	}
	thick = math.Max(thick, 1/q.dpr)
	col := s.Color
	if col.A <= 0 {
		return
	}
	x0, w := op.x, op.f.W
	// text-decoration-inset moves the ends of the line of the decorating box
	// (CSS Text Decoration 4 section 2.9.1); lo and hi bound what is drawn.
	lo, hi := q.decoInset(op, d, x0, w, thick)
	if hi <= lo {
		return
	}
	// A wavy line keeps one phase along the decorating box (CSS Text
	// Decoration 4 section 3.1): the wave is measured from where that box
	// starts on its line, not from each piece of text.
	origin := q.decoOriginX(op, d)
	// The end that text-decoration-inset moved stays where the inset puts it,
	// antialiased, when the text it trims is right to left; in left-to-right
	// text it snaps to a device pixel like any box edge (both observed in
	// browsers).
	insetR := hi < x0+w && fragmentHasRTL(op.f)
	emit := func(kind uint8, a, b, top float64) {
		a, b = math.Max(a, lo), math.Min(b, hi)
		if b > a {
			q.decoLine(owner, s, kind, a, top, b-a, thick, col, a-origin, insetR && b == hi)
		}
	}
	line := func(kind uint8, top float64) {
		// A line carried to another box's baseline does not sit beside this
		// text's ink to skip it.
		if s.SkipInk == SkipInkNone || s.Wavy || kind == 3 || shift != 0 {
			emit(kind, lo, hi, top)
			return
		}
		if lo < x0 {
			emit(kind, lo, x0, top)
		}
		if hi > x0+w {
			emit(kind, x0+w, hi, top)
		}
		// Underlines and overlines leave gaps around glyph ink (CSS Text
		// Decoration 4 section 3.4).
		ext := thick
		if s.Style == BorderDouble {
			ext = 3 * thick
		}
		spans := q.inkSpans(op.f, base, top, top+ext, inkPad(thick))
		at := 0.0
		for _, sp := range spans {
			if sp[0] > at+1e-6 {
				emit(kind, x0+at, x0+math.Min(sp[0], w), top)
			}
			at = math.Max(at, sp[1])
			if at >= w {
				return
			}
		}
		emit(kind, x0+at, x0+w, top)
	}
	// In vertical text left and right set which side the underline is on, and
	// the line is aligned to that edge of the text as for under; an overline
	// that would share the side with it swaps to the other (CSS Text
	// Decoration 4 section 2.7). The side an underline takes by default
	// follows the language (the UA style sheet of that section: Japanese,
	// Korean and Mongolian right, Chinese left).
	side := decoUnderSide(d)
	// For upright text with no language that sets a side, the left of vertical
	// text is its natural under side: an underline asked for there keeps the usual place
	// beside the baseline, and an overline sent there by right takes the
	// underline's place (observed in browsers).
	naturalUnder := side != 0 && d.spec.UnderSide != 0 && decoLangSide(d) == 0 && fragmentHasUpright(op.f)
	if naturalUnder && side == 1 {
		side = 0
	}
	if side != 0 {
		belowIsLeft := op.f.Box.Style.WritingMode.flow() != flowSLR
		underBelow := (side == 1) == belowIsLeft
		off := s.Offset
		if math.IsNaN(off) {
			off = 0
		}
		// The edges are those of the em box, which sits on the central
		// baseline, not of the content area of the font the line is
		// measured with: text in another font keeps the same edges.
		em := decoFontSizeFor(op.f.Box, d.box)
		centre := lbase - float64((met.ascent-met.descent)/2)
		underEdge, overEdge := centre+float64(em/2), centre-float64(em/2)
		if !over {
			if s.Lines&DecoUnderline != 0 {
				if underBelow {
					line(1, underEdge+off)
				} else {
					line(1, overEdge-thick-off)
				}
			}
			if s.Lines&DecoOverline != 0 {
				if underBelow {
					line(2, overEdge-thick)
				} else if naturalUnder {
					line(2, math.Floor(lbase)+math.Round(decoFontSizeFor(op.f.Box, d.box)/14))
				} else {
					line(2, underEdge)
				}
			}
			return
		}
	}
	if !over {
		if s.Lines&DecoUnderline != 0 {
			if !math.IsNaN(s.Offset) {
				line(1, math.Floor(lbase)+s.Offset)
			} else if s.Under {
				// under: below the font's descent, observed in browsers to
				// leave half the line's thickness beyond it
				line(1, math.Floor(lbase)+met.descent+float64(thick/2))
			} else {
				// observed in browsers: the underline sits about size/14 below the baseline
				line(1, math.Floor(lbase)+math.Round(decoFontSizeFor(op.f.Box, d.box)/14))
			}
		}
		if s.Lines&DecoOverline != 0 {
			// observed in browsers: the overline sits just above the top of the
			// font's ascent, its whole thickness outside it
			line(2, math.Floor(ly)-thick)
		}
		return
	}
	if s.Lines&DecoLineThrough != 0 {
		line(3, math.Floor(lbase)-float64(op.f.Box.Style.FontSize*0.3)-float64(thick/2))
	}
}

// inkPad is how far a skip-ink gap reaches beyond the ink: one and a half
// thicknesses matches what browsers draw for ordinary text sizes, but the gap
// stays a small distance and does not keep growing with a very thick line
// (CSS Text Decoration 4 section 3.4; the cap is observed in browsers).
func inkPad(thick float64) float64 { return math.Min(thick*1.5, 10) }

// decoOriginX is the x at which the decorating box d starts on the line that
// holds the text of op: the start of its inline box there, or of the line for
// a block container.
func (q *painter) decoOriginX(op *paintOp, d decoRef) float64 {
	x := op.x
	for c, depth := op.f, 0; c != nil && depth < 4096; c, depth = c.parent, depth+1 {
		if c.Kind == FragLine || (c.Kind == FragInline && c.Box == d.box) {
			return x
		}
		x -= c.X
	}
	return op.x
}

// decoLine draws one piece of a decoration line. phase is the distance of x
// from the start of the decorating box on its line, which a wavy line
// continues its wave through.
func (q *painter) decoLine(owner NodeID, s *DecorationSpec, kind uint8, x, top, w, thick float64, col Color, phase float64, freeR bool) {
	l := q.l
	part := partDeco + int(kind)
	n := 0
	fill := func(r Rect) {
		l0, r0 := r.X, r.X+r.W
		r = q.snapRect(r.X, r.Y, r.W, r.H)
		// Both ends snap from their own positions, so pieces that meet at
		// one point join without a gap.
		x0, x1 := q.snap(layoutUnit(l0, q.dpr)), q.snap(layoutUnit(r0, q.dpr))
		if r0 > l0 && x1 <= x0 {
			x1 = x0 + 1/q.dpr
		}
		r.X, r.W = x0, x1-x0
		if freeR && r0 >= x+w-1e-9 && r0 <= x+w+1e-9 {
			r.W = layoutUnit(r0, q.dpr) - r.X
		}
		if r.W > 0 && r.H > 0 {
			l.FillRect(q.uid(owner, part, n), r, SolidPaint(col))
			n++
		}
	}
	switch {
	case s.Wavy:
		var pb PathBuilder
		step := math.Max(thick*2, 2)
		amp := float64(thick * 1.75) // observed in browsers: a wavy line is about 4.5 thicknesses tall
		// Start on the crest or trough the box's wave has reached at x, and
		// clip to the piece so neighbouring pieces join without a seam.
		x0 := x - math.Mod(math.Max(phase, 0), 2*step)
		pb.MoveTo(x0, top+amp)
		up := true
		cnt := 0
		for px := x0; px < x+w && cnt < 4096; px += step {
			y := top
			if !up {
				y = top + 2*amp
			}
			pb.QuadTo(px+float64(step/2), y, math.Min(px+step, x+w), top+amp)
			up = !up
			cnt++
		}
		// stroke the wave as a thin closed band
		b := pb.P
		var band PathBuilder
		band.MoveTo(b.Coords[0], b.Coords[1])
		for i := 0; i < len(b.Verbs)-1; i++ {
			c := b.Coords[2+4*i : 6+4*i]
			band.QuadTo(c[0], c[1], c[2], c[3])
		}
		if nc := len(b.Coords); nc >= 6 {
			// The band is as thick at its end as along it.
			band.LineTo(b.Coords[nc-2], b.Coords[nc-1]+thick)
		}
		for i := len(b.Verbs) - 2; i >= 0; i-- {
			c := b.Coords[2+4*i : 6+4*i]
			var sx, sy float64
			if i == 0 {
				sx, sy = b.Coords[0], b.Coords[1]
			} else {
				sx, sy = b.Coords[2+4*(i-1)+2], b.Coords[2+4*(i-1)+3]
			}
			band.QuadTo(c[0], c[1]+thick, sx, sy+thick)
		}
		band.Close()
		if x0 == x {
			l.FillPath(q.uid(owner, part, n), band.P, FillNonZero, SolidPaint(col))
			break
		}
		if l.PushClipRect(q.uid(owner, part, n+1), Rect{x, top - 1, w, 2*amp + thick + 2}) == nil {
			l.FillPath(q.uid(owner, part, n), band.P, FillNonZero, SolidPaint(col))
			l.PopClip()
		}
	case s.Style == BorderDouble:
		fill(Rect{x, top, w, thick})
		fill(Rect{x, top + 2*thick, w, thick})
	case s.Style == BorderDotted || s.Style == BorderDashed:
		on, off := thick, thick
		if s.Style == BorderDashed {
			on, off = 3*thick, thick
		}
		cnt := 0
		if s.Style == BorderDotted {
			// Dots are spread so the first starts at the line's start and the
			// last ends at its end (observed in browsers).
			n := math.Floor((w + off) / (on + off))
			if n >= 2 && n < 4096 {
				gap := (w - float64(n*on)) / (n - 1)
				for k := 0.0; k < n; k++ {
					fill(Rect{x + float64(k*(on+gap)), top, on, thick})
				}
				break
			}
		}
		for px := x; px < x+w && cnt < 4096; px += on + off {
			fill(Rect{px, top, math.Min(on, x+w-px), thick})
			cnt++
		}
	default:
		fill(Rect{x, top, w, thick})
	}
}

// lineAbove finds the line fragment holding f and how far below the line's
// top f's own top lies.
func lineAbove(f *Fragment) (*Fragment, float64) {
	off := 0.0
	for g := f; g != nil; g = g.parent {
		if g.Kind == FragLine {
			return g, off
		}
		off += g.Y
	}
	return nil, 0
}

// paintSelection fills the part of a text fragment the document selection
// covers, under the glyphs, with the selection's fill (the line's text
// rectangle, as Chrome draws it), and returns the spans it filled.
func (q *painter) paintSelection(op *paintOp, node NodeID) [][2]float64 {
	if !q.svDone {
		q.svDone = true
		q.sv = q.p.selView()
	}
	if q.sv == nil {
		return nil
	}
	spans := q.sv.spans(q.p, op.f, node)
	for i, sp := range spans {
		q.l.FillRect(q.uid(node, partSelection, i), Rect{op.x + sp[0], op.y, sp[1] - sp[0], op.f.H}, SolidPaint(q.sel.Fill))
	}
	return spans
}

// runSource returns the part of the fragment's text a shaped run stands for,
// and its byte offset in the text. A fragment that mixes fonts or directions
// has several runs over one text; each run's source text must be its own
// part, or a consumer that reads the text back (text extraction from a PDF)
// would get the whole text once per run. The part runs from the run's first
// cluster to the next cluster start of any run. A single run, or a fragment
// with so many runs that the search is not worth its cost, keeps the whole text.
func (f *Fragment) runSource(r *GlyphRun) (string, int) {
	const maxRuns = 64
	if len(f.Runs) < 2 || len(f.Runs) > maxRuns || len(r.Clusters) == 0 {
		return f.Text, 0
	}
	lo, mx := len(f.Text), 0
	for _, c := range r.Clusters {
		lo, mx = min(lo, c), max(mx, c)
	}
	hi := len(f.Text)
	for _, o := range f.Runs {
		for _, c := range o.Clusters {
			if c > mx && c < hi {
				hi = c
			}
		}
	}
	if lo < 0 || lo >= hi || hi > len(f.Text) {
		return f.Text, 0
	}
	return f.Text[lo:hi], lo
}

// paintLineBG paints the background of ::first-line behind the content of a
// first line: the span from the first to the last piece of text or inline box
// on it, at the height of their content areas (CSS Pseudo-Elements 4 section
// 3.1: the pseudo-element acts as an inline box wrapped around the line).
func (q *painter) paintLineBG(op *paintOp) {
	var u Rect
	found := false
	for _, k := range op.f.Children {
		if k.Kind != FragText && k.Kind != FragInline {
			continue
		}
		r := Rect{X: op.x + k.X, Y: op.y + op.f.firstTop, W: k.W, H: op.f.firstH}
		if !found {
			u, found = r, true
			continue
		}
		x0, y0 := math.Min(u.X, r.X), math.Min(u.Y, r.Y)
		x1, y1 := math.Max(u.X+u.W, r.X+r.W), math.Max(u.Y+u.H, r.Y+r.H)
		u = Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	}
	if !found {
		return
	}
	// An anonymous block made around inline content before a block-in-inline
	// has no element: the background belongs to the nearest one above it.
	node := NoNode
	for b := op.f.Box; b != nil; b = b.Parent {
		if b.Node != NoNode {
			node = b.Node
			break
		}
	}
	if node == NoNode {
		return
	}
	q.fillBox(node, partBackground, 1, q.snapRect(u.X, u.Y, u.W, u.H), Radii{}, SolidPaint(op.f.firstBG))
}

// decoInset returns the extent along the line, in the painter's space, of the
// decoration d on the text fragment of op, whose own extent is x0 to x0+w:
// text-decoration-inset trims or extends the start of the decorating box's
// first fragment and the end of its last (every fragment's with
// box-decoration-break: clone). The box's fragment is its stretch of an inline
// box, or the line of a block container.
func (q *painter) decoInset(op *paintOp, d decoRef, x0, w, thick float64) (lo, hi float64) {
	lo, hi = x0, x0+w
	s := d.spec
	inset := s.InsetAuto || s.InsetStart != 0 || s.InsetEnd != 0 || s.InsetStartPct != 0 || s.InsetEndPct != 0
	if d.box == nil || !inset {
		return
	}
	if op.f.Box != nil && op.f.Box.Style.WritingMode.Vertical() {
		return
	}
	// A vertical decorating box that holds a horizontal block passes its line
	// on to it; the ends of the lines there are inset by the same amount
	// (CSS Text Decoration 4 section 2.9.1), in that block's direction.
	dir := d.box.Style.Direction
	if op.f.Box != nil && d.box.Style.WritingMode.Vertical() {
		dir = op.f.Box.Style.Direction
	}
	// Find the fragment of the decorating box that holds the text, and its
	// extent along the line.
	var sx, sw float64
	first, last := true, true
	found := false
	acc := 0.0
	for cur, p, depth := op.f, op.f.parent, 0; p != nil && depth < 4096; cur, p, depth = p, p.parent, depth+1 {
		acc += cur.X
		if p.Kind == FragInline && p.Box == d.box {
			sx, sw = op.x-acc, p.W
			// The inset is measured from the box's content, not from its own
			// padding, border and margin (observed in browsers).
			if cmin, cmax := lineContentExtent(p); cmin <= cmax {
				sx, sw = sx+cmin, cmax-cmin
			}
			first, last = !p.Resumed && !earlierPiece(p, d.box), !p.Continued
			if p.edgeOwn&edgeOwnSet != 0 {
				first, last = p.edgeOwn&edgeOwnStart != 0, p.edgeOwn&edgeOwnEnd != 0
			}
			found = true
			break
		}
		if p.Kind == FragLine {
			// Reaching the line without passing the decorating box means the
			// decoration came down through a block: the line is then the
			// stretch the inset is measured on. The line's text: from its first piece to the end of its last.
			min, max := lineContentExtent(p)
			if min > max {
				return
			}
			sx, sw = op.x-acc+min, max-min
			if h := p.parent; h != nil {
				for _, sib := range h.Children {
					if sib.Kind == FragLine && sib != p {
						if sib.Y < p.Y {
							first = false
						} else {
							last = false
						}
					}
				}
			}
			found = true
			break
		}
	}
	if !found {
		return
	}
	start, end := s.InsetStart+s.InsetStartPct*sw/100, s.InsetEnd+s.InsetEndPct*sw/100
	if s.InsetAuto {
		start, end = thick, thick
	}
	// The start is the left end in left-to-right text.
	left, right, hasLeft, hasRight := start, end, first, last
	if dir == DirectionRTL {
		left, right, hasLeft, hasRight = end, start, last, first
	}
	if d.box.Style.BoxDecorationClone {
		hasLeft, hasRight = true, true
	}
	const eps = 1e-3
	if hasLeft {
		if x0 <= sx+eps {
			lo = sx + left
		} else if sx+left > lo {
			lo = sx + left
		}
	}
	if hasRight {
		if x0+w >= sx+sw-eps {
			hi = sx + sw - right
		} else if sx+sw-right < hi {
			hi = sx + sw - right
		}
	}
	return
}

// lineContentExtent returns where the content of a line, or of an inline box,
// starts and ends
// along it: the leaves under its inline boxes (text and atomic boxes), not the
// padding, border and margin of those boxes. The decoration of a block runs
// over the content only; the edges of an inline box inside it are not part of
// the block's line (observed in browsers, with text-decoration-inset).
func lineContentExtent(line *Fragment) (min, max float64) {
	min, max = math.Inf(1), math.Inf(-1)
	type item struct {
		f  *Fragment
		ox float64
	}
	stack := []item{{line, 0}}
	for n := 0; len(stack) > 0 && n < 100000; n++ {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, c := range it.f.Children {
			if c.Kind == FragInline {
				stack = append(stack, item{c, it.ox + c.X})
				continue
			}
			min, max = math.Min(min, it.ox+c.X), math.Max(max, it.ox+c.X+c.W)
		}
	}
	return min, max
}

// earlierPiece reports whether an earlier line of the block holds a piece of
// box b, so that the stretch p is not the box's first.
func earlierPiece(p *Fragment, b *Box) bool {
	ln := p
	for ln != nil && ln.Kind != FragLine {
		ln = ln.parent
	}
	if ln == nil || ln.parent == nil {
		return false
	}
	var stack []*Fragment
	for _, sib := range ln.parent.Children {
		if sib == ln {
			break
		}
		if sib.Kind == FragLine {
			stack = append(stack, sib)
		}
	}
	for n := 0; len(stack) > 0 && n < 100000; n++ {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if f.Kind == FragInline && f.Box == b {
			return true
		}
		if f.Kind == FragLine || f.Kind == FragInline {
			stack = append(stack, f.Children...)
		}
	}
	return false
}

// fromFontThickness is the underline thickness the font of the decorating box
// recommends, at the variation instance the box selects (the MVAR table moves
// it), or the text's own when the box has no variable font.
func (q *painter) fromFontThickness(d decoRef, met fontMetrics) float64 {
	if !d.spec.FromFont {
		return 0
	}
	if d.box != nil {
		st := d.box.Style
		if pf := q.p.fonts.resolve(st).primary; pf != nil && pf.Face != nil && len(pf.varAxes) > 0 {
			if in, _ := pf.instance(st); in != nil {
				return float64(in.Metrics().UnderlineThickness) * pf.scale(st.FontSize)
			}
		}
	}
	return met.underlineThick
}

// decoUnderSide returns the side of vertical text an underline is aligned to:
// 1 for left, 2 for right, 0 when the text is not vertical or no side applies
// and the underline keeps its usual place beside the baseline.
func decoUnderSide(d decoRef) int {
	// Only vertical typographic mode has a left and a right: the sideways
	// writing modes and sideways orientation use the alphabetic baseline and
	// treat both values as auto.
	if d.box == nil {
		return 0
	}
	if wm := d.box.Style.WritingMode; wm != WritingModeVerticalRl && wm != WritingModeVerticalLr || d.box.Style.TextOrientation == TextOrientationSideways {
		return 0
	}
	if d.spec.UnderSide != 0 {
		return int(d.spec.UnderSide)
	}
	return decoLangSide(d)
}

// decoLangSide is the side the language of the decorating box puts the
// underline on in vertical text: right for Japanese, Korean and Mongolian,
// left for Chinese, 0 for the rest.
func decoLangSide(d decoRef) int {
	lang := d.box.Style.Lang
	if len(lang) >= 2 && (len(lang) == 2 || lang[2] == '-') {
		switch asciiLower(lang[:2]) {
		case "ja", "ko", "mn":
			return 2
		case "zh":
			return 1
		}
	}
	return 0
}

// fragmentHasRTL reports whether the fragment holds right-to-left text: a run
// shaped right to left, or a character of a right-to-left script.
func fragmentHasRTL(f *Fragment) bool {
	for _, r := range f.Runs {
		if r.RTL {
			return true
		}
	}
	for _, c := range f.Text {
		if c >= 0x590 && c <= 0x8FF || c >= 0xFB1D && c <= 0xFDFF || c >= 0xFE70 && c <= 0xFEFF {
			return true
		}
	}
	return false
}

// fragmentHasUpright reports whether a run of the fragment stands upright in a
// vertical line.
func fragmentHasUpright(f *Fragment) bool {
	for _, r := range f.Runs {
		if r.upright {
			return true
		}
	}
	return false
}
