package onerender

// hasInlineBoxFragment reports whether an inline element's style gives it a
// box fragment of its own on each line. An inline box with no border,
// padding, margin, background, shadow, outline or offset has none: browsers
// report its rectangles from the items inside it instead, one per piece of
// text, per line break, per word-break opportunity, per hyphen and per run of
// bidirectional reordering (CSSOM View getClientRects; observed in browsers).
func hasInlineBoxFragment(st *Style) bool {
	if st == nil {
		return true
	}
	for i := 0; i < 4; i++ {
		if st.BorderWidth[i] > 0 && st.BorderStyle[i] != BorderNone {
			return true
		}
		if st.Padding[i].Px != 0 || st.Padding[i].Pct != 0 || st.Margin[i].Px != 0 || st.Margin[i].Pct != 0 {
			return true
		}
	}
	pt := &st.Paint
	if st.BackgroundColor.A > 0 || len(pt.BoxShadow) > 0 || pt.Outline.Width > 0 || pt.Outline.Auto ||
		st.Position != PositionStatic || st.Opacity != 1 && st.Opacity != 0 || st.Transform != "" ||
		len(pt.Filter) > 0 || pt.Clip != nil || len(pt.Masks) > 0 || pt.BorderImage != nil {
		return true
	}
	for i := range pt.Layers {
		if !pt.Layers[i].Image.IsNone() {
			return true
		}
	}
	return false
}

// itemRects appends the rectangles of the items inside a culled inline
// element's line pieces: text fragments, line breaks, and the pieces of
// nested inline boxes that have a box fragment of their own. The walk is
// iterative and visits each fragment once.
func (p *Page) itemRects(out []Rect, frs []fragRect) []Rect {
	type ent struct {
		f      *Fragment
		ox, oy float64
	}
	var stack []ent
	for _, fr := range frs {
		if fr.text || fr.f.Kind != FragInline {
			continue
		}
		s := p.shifted(fr)
		// Children are placed relative to the piece's border box.
		stack = append(stack[:0], ent{fr.f, s.X, s.Y})
		// Depth-first in child order; the stack holds the pending siblings.
		for len(stack) > 0 {
			e := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			f := e.f
			isRoot := f == fr.f
			switch {
			case f.Kind == FragText:
				out = append(out, Rect{e.ox + f.X, e.oy + f.Y, f.W, f.H})
				continue
			case !isRoot && f.Kind == FragInline && len(f.Children) == 0:
				out = append(out, Rect{e.ox + f.X, e.oy + f.Y, f.W, f.H})
				continue
			case !isRoot && f.Kind == FragInline && f.Box != nil && hasInlineBoxFragment(f.Box.Style):
				out = append(out, Rect{e.ox + f.X, e.oy + f.Y, f.W, f.H})
				continue
			case !isRoot && f.Kind != FragInline:
				out = append(out, Rect{e.ox + f.X, e.oy + f.Y, f.W, f.H})
				continue
			}
			cx, cy := e.ox, e.oy
			if !isRoot {
				cx, cy = e.ox+f.X, e.oy+f.Y
			}
			for i := len(f.Children) - 1; i >= 0; i-- {
				stack = append(stack, ent{f.Children[i], cx, cy})
			}
		}
	}
	return out
}

// culledInline reports whether the fragments of an element are all line
// pieces of an inline box that has no box fragment of its own.
func culledInline(frs []fragRect) bool {
	if len(frs) == 0 {
		return false
	}
	for _, fr := range frs {
		f := fr.f
		if fr.text || f.Kind != FragInline || f.Box == nil || hasInlineBoxFragment(f.Box.Style) {
			return false
		}
	}
	return true
}
