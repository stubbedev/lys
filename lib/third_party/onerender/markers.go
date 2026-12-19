package onerender

import "math"

// markerStyle derives the style a list item's marker box lays out with
// (CSS Lists 3 section 3). outside says whether the box sits outside the
// item's content box; ok is false when the marker is an ordinary inline
// box that needs no change.
func (p *Page) markerStyle(item *Box, mn *node) (ms *Style, outside, ok bool) {
	ist := item.Style
	if !ist.isListItem() {
		return nil, false, false
	}
	c := *mn.style
	ms = &c
	// text-indent neither applies to ::marker nor inherits into it (CSS Lists
	// 3 section 3.1.2).
	ms.TextIndent, ms.TextIndentHanging, ms.TextIndentEachLine = Length{}, false, false
	// An outside marker's lines align to the end whatever the item says:
	// text-align neither applies to ::marker nor inherits into it (CSS Lists 3
	// section 3.1.2; observed in browsers).
	ms.TextAlign, ms.TextAlignLast = TextAlignEnd, TextAlignEnd
	// ::marker isolates its text from the item's content for the bidi
	// algorithm (CSS Lists 3 section 3.1, the user agent style sheet).
	if ms.Bidi == UnicodeBidiNormal && !ms.BidiDeclared {
		ms.Bidi = UnicodeBidiIsolate
	}
	// An inline list item has no block to hang the marker outside of.
	outside = ist.ListStylePosition == ListStylePositionOutside && (ist.Display == DisplayListItem || ist.InlineBlockItem)
	content := trimSpace(c.Content)
	typ := ist.ListStyleType
	isImg := false
	if _, ok := p.markerImageURL(ist); ok {
		isImg = true
	} else if isGradientImage(ist.ListStyleImage) {
		isImg = true
	}
	// A list-style-type of none leaves the marker to the image, when there is
	// one (CSS Lists 3 section 3.1: the image replaces the counter style).
	if content == "none" || (content == "normal" || content == "") && !isImg && (typ == "none" || typ == "\"\"" || typ == "''") {
		ms.Display = DisplayNone
		return ms, false, true
	}
	if isImg && (content == "normal" || content == "") {
		// As observed in browsers, an image marker keeps 7 px between the
		// image and the item's content.
		ms.Padding[EdgeRight] = PxLength(7)
		if outside {
			ms.Display = DisplayBlock
			ms.Position, ms.Float = PositionStatic, FloatNone
			return ms, true, true
		}
		return ms, false, true
	}
	symbol := (content == "normal" || content == "") && isSymbolStyle(typ)
	if symbol {
		// As observed in browsers, a symbol marker is a box one ascent plus
		// eight px wide; the shape is drawn inside it.
		w := p.fonts.resolve(ms).metrics(ms.FontSize).ascent + 8
		ms.Width, ms.Height = PxLength(w), PxLength(0)
		ms.BoxSizing = BoxSizingContent
		if !outside {
			ms.Display = DisplayInlineBlock
			return ms, false, true
		}
	}
	if outside {
		ms.Display = blockLevelMarker(ms.Display)
		if ms.Display == DisplayFlex && ms.Flex.JustifyContent == (Alignment{}) {
			// The marker's text sits at the end of its box, and a flex marker
			// puts its items there too (observed in browsers).
			ms.Flex.JustifyContent = parseAlignment("flex-end")
		}
		ms.Position, ms.Float = PositionStatic, FloatNone
		return ms, true, true
	}
	return ms, false, true
}

// layoutMarkerBox lays out the box of an outside marker, apart from its
// position; nil when the item has none to show.
func (c *layoutCtx) layoutMarkerBox(item *Box) *Fragment {
	m := item.marker
	if m == nil || m.Style.Display == DisplayNone {
		return nil
	}
	// The marker is a box of its own: floats of the list item still waiting for
	// a top edge are not its to place.
	fq := c.fq
	c.fq = nil
	mb := c.p.fpool.getBFC()
	out := c.layoutBlock(m, flowIn{bfc: mb, cbW: 1e6, cbH: 0, shrink: true, dir: item.Style.Direction})
	c.p.fpool.putBFC(mb)
	c.fq = fq
	return out.frag
}

// placeOutsideMarker puts a laid out marker box before the start edge of the
// item's content.
func (c *layoutCtx) placeOutsideMarker(item *Box, f *Fragment, contentX, contentW, indent, top, baseY float64, haveBase bool) *Fragment {
	if f == nil {
		return nil
	}
	if item.Style.Direction == DirectionRTL {
		f.absX = contentX + contentW - indent
	} else {
		f.absX = contentX + indent - f.W
	}
	if haveBase && f.hasBase {
		f.absY = baseY - f.baseline
	} else {
		f.absY = top
	}
	return f
}

// blockLevelMarker is the display an outside marker takes: its own when that
// is block-level (a grid or flex marker keeps its layout), the block-level
// counterpart of an inline-level one, and a block otherwise.
func blockLevelMarker(d Display) Display {
	switch d {
	case DisplayBlock, DisplayFlowRoot, DisplayListItem, DisplayFlex, DisplayGrid, DisplayTable:
		return d
	case DisplayInlineFlex:
		return DisplayFlex
	case DisplayInlineGrid:
		return DisplayGrid
	case DisplayInlineTable:
		return DisplayTable
	}
	return DisplayBlock
}

// markerWraps reports whether a marker whose style sheet gives it no
// white-space may wrap: it stays in one piece, as preserved text, unless
// line-break, word-break, overflow-wrap or hyphens ask for breaks inside it
// (CSS Pseudo-Elements 4 section 4.1).
func markerWraps(s *Style) bool {
	return s.LineBreakAnywhere || s.WordBreak != WordBreakNormal || s.OverflowWrap != OverflowWrapNormal || s.Hyphens != HyphensManual
}

// markerLineExtent returns the ascent and descent, with leading, of the marker
// of a list item whose first line holds it: its own font, line height and
// content make the line taller when they are larger than the item's. mf is the
// laid out box of an outside marker, nil for an inside one.
func (c *layoutCtx) markerLineExtent(item *Box, mf *Fragment) (a, d float64) {
	m := item.marker
	if m == nil && len(item.Children) > 0 {
		// An inside marker is the first inline box of the item.
		if k := item.Children[0]; k.Node != NoNode && c.p.tree.nodes[k.Node].pseudo == PseudoMarker {
			m = k
		}
	}
	if m == nil || m.Style.Display == DisplayNone {
		return 0, 0
	}
	if item.Style.WritingMode.Vertical() {
		// Vertical lines are measured from the central or flipped baseline, not
		// the alphabetic one these extents are taken from: the marker, an
		// ordinary inline box there, sizes the line by itself.
		return 0, 0
	}
	fm := c.metricsFor(m.Style)
	a, d = leadingAD(fm, lineHeightOf(m.Style, fm))
	if mf != nil && mf.hasBase {
		// A marker that holds more than text, an image, reaches as far as it
		// does from its baseline.
		a, d = math.Max(a, mf.baseline), math.Max(d, mf.H-mf.baseline)
	}
	return a, d
}
