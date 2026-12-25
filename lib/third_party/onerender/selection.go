package onerender

import (
	"iter"
	"math"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

// Document text selection (HTML Standard section 6.7 and the Selection API;
// CSS UI 4 section 6.2 for user-select). A selection runs from an anchor to a
// focus, each a position in a text node. Text controls keep their own
// selection ([Page.SetSelectionRange]); the two never exist together: the
// selection moves into a control when one takes a press or the focus, and
// leaves the document's text.

// TextPosition is a point in the document's text: a text node and a UTF-16
// offset into its data.
type TextPosition struct {
	Node   NodeID
	Offset int
}

// docSelection is the page's selection of document text.
type docSelection struct {
	anchor, focus TextPosition
	// dragging is true from a primary press on text until the button comes up.
	dragging bool
}

// selItem is one stop of the document-order list a selection is read from: a
// selectable text node, or a line break.
type selItem struct {
	id NodeID
	br bool
}

// userSelectOf returns the used user-select of a node: its own value, or its
// parent's while it is auto (CSS UI 4 section 6.2).
func (p *Page) userSelectOf(id NodeID) UserSelect {
	t := p.tree
	for n, depth := id, 0; n != NoNode && t.valid(n) && depth < 4096; n, depth = t.nodes[n].parent, depth+1 {
		if st := t.nodes[n].style; st != nil && st.UserSelect != UserSelectAuto {
			return st.UserSelect
		}
	}
	return UserSelectAuto
}

// selectableItems lists, in document order, the text nodes that show text and
// may be selected, and the line breaks between them. The subtrees of hidden
// elements, form controls and the page's own parts are skipped, and so are
// text nodes under user-select: none. The lists stand until the next layout.
func (p *Page) selectableItems() ([]selItem, map[NodeID]int) {
	if c := p.selectable; c != nil && c.layouts == p.layouts && !p.layoutPending() {
		return c.items, c.order
	}
	items, order := p.listSelectable()
	p.selectable = &selectableList{layouts: p.layouts, items: items, order: order, segs: map[segKey][]int32{}, texts: map[NodeID]*selectableText{}}
	return items, order
}

// selectableList is what selectableItems listed after a layout, and the
// source maps of the text fragments the selection was read through since, with
// what was found of the text nodes a selection began or ended in and of where
// the lines lie.
type selectableList struct {
	layouts int
	items   []selItem
	order   map[NodeID]int
	segs    map[segKey][]int32
	texts   map[NodeID]*selectableText
	lines   *selectableLines
}

// selectableText is a text node a selection begins or ends in: how long it is,
// in UTF-16 units, and its fragments.
type selectableText struct {
	units  int
	pieces []textPiece
}

// textPiece is a fragment of a text node, which shows the characters of its
// data from from to to. upTo is the furthest to of the pieces before it and its
// own, and since the least from of its own and those after.
type textPiece struct {
	fr          fragRect
	from, to    int
	upTo, since int
}

// textOf is what a selection needs to know of a text node, found once for a
// layout.
func (p *Page) textOf(id NodeID) *selectableText {
	p.selectableItems()
	if t := p.selectable.texts[id]; t != nil {
		return t
	}
	frags := p.fragIndex()[id]
	t := &selectableText{units: utf16Len(p.tree.Text(id)), pieces: make([]textPiece, len(frags))}
	upTo := 0
	for i, fr := range frags {
		from, to := 0, 0
		if f := fr.f; f.Box != nil && f.Box.Style != nil && f.Text != "" {
			_, last := utf8.DecodeLastRuneInString(f.Text)
			if m := p.sourceMap(f); f.psOff < len(m) {
				from, to = int(m[f.psOff]), int(m[min(f.psOff+len(f.Text)-last, len(m)-1)])+1
			}
		}
		upTo = max(upTo, to)
		t.pieces[i] = textPiece{fr: fr, from: from, to: to, upTo: upTo}
	}
	since := math.MaxInt
	for i := range slices.Backward(t.pieces) {
		since = min(since, t.pieces[i].from)
		t.pieces[i].since = since
	}
	p.selectable.texts[id] = t
	return t
}

// within are the pieces of a text less those at either end that show nothing of
// its data from lo to hi.
func (t *selectableText) within(lo, hi int) []textPiece {
	ps := t.pieces[sort.Search(len(t.pieces), func(i int) bool { return t.pieces[i].upTo > lo }):]
	return ps[:sort.Search(len(ps), func(i int) bool { return ps[i].since >= hi })]
}

func (p *Page) sourceMap(f *Fragment) []int32 { return sourceMapIn(p.segMemo(), f) }

func sourceMapIn(memo map[segKey][]int32, f *Fragment) []int32 {
	k := segKey{f.Box, f.psFlags}
	if m, ok := memo[k]; ok {
		return m
	}
	m := textSourceMap(f.Box.Text, f.Box.Style, f.psFlags)
	if len(memo) >= 4096 {
		clear(memo)
	}
	memo[k] = m
	return m
}

func (p *Page) segMemo() map[segKey][]int32 {
	p.selectableItems()
	return p.selectable.segs
}

func (p *Page) listSelectable() ([]selItem, map[NodeID]int) {
	t := p.tree
	var items []selItem
	order := map[NodeID]int{}
	root := t.root
	if !t.valid(root) {
		return nil, order
	}
	frags := p.fragIndex()
	n := root
	for n != NoNode {
		descend := true
		nd := &t.nodes[n]
		switch {
		case nd.removed || nd.synth:
			descend = false
		case nd.kind == NodeText:
			if int(n) < len(frags) && len(frags[n]) > 0 && nd.pseudo == PseudoNone && p.userSelectOf(nd.parent) != UserSelectNone {
				order[n] = len(items)
				items = append(items, selItem{id: n})
			}
			descend = false
		case nd.kind == NodeElement:
			if nd.style != nil && nd.style.Display == DisplayNone || p.control(n) != nil {
				descend = false
			} else if nd.tag == "br" && nd.pseudo == PseudoNone {
				order[n] = len(items)
				items = append(items, selItem{id: n, br: true})
			}
		}
		if descend && nd.first != NoNode {
			n = nd.first
			continue
		}
		for n != NoNode && n != root && t.nodes[n].next == NoNode {
			n = t.nodes[n].parent
		}
		if n == NoNode || n == root {
			break
		}
		n = t.nodes[n].next
	}
	return items, order
}

// selectionBounds returns the selection's start and end in document order and their
// item indexes; ok is false when a boundary is no longer a selectable node.
func (p *Page) selectionBounds(order map[NodeID]int) (start, end TextPosition, si, ei int, ok bool) {
	if p.sel == nil {
		return
	}
	return p.inOrder(order, p.sel.anchor, p.sel.focus)
}

// inOrder is selectionBounds of a selection from a to f.
func (p *Page) inOrder(order map[NodeID]int, a, f TextPosition) (start, end TextPosition, si, ei int, ok bool) {
	ia, okA := order[a.Node]
	ifo, okF := order[f.Node]
	if !okA || !okF {
		return
	}
	if ia > ifo || ia == ifo && a.Offset > f.Offset {
		a, f, ia, ifo = f, a, ifo, ia
	}
	a.Offset = min(max(a.Offset, 0), p.textOf(a.Node).units)
	f.Offset = min(max(f.Offset, 0), p.textOf(f.Node).units)
	return a, f, ia, ifo, true
}

// Selection returns the anchor and focus of the document's text selection. ok
// is false when the document has none, or when the selected text is gone. A
// collapsed selection (a click that placed a caret in text, anchor equal to
// focus) still reports ok.
func (p *Page) Selection() (anchor, focus TextPosition, ok bool) {
	if p.sel == nil {
		return TextPosition{}, TextPosition{}, false
	}
	p.Layout()
	_, order := p.selectableItems()
	if _, _, _, _, good := p.selectionBounds(order); !good {
		p.sel = nil
		return TextPosition{}, TextPosition{}, false
	}
	return p.sel.anchor, p.sel.focus, true
}

// SetSelection selects the text from anchor to focus, as Selection.setBaseAndExtent
// does. A position names a text node that shows text; offsets are UTF-16
// units into its data and are clamped. It returns false, and leaves the
// selection as it was, when either node is not selectable text (hidden, in a
// form control, or under user-select: none). A change fires selectionchange
// at the document. Any selection in a text control is cleared.
func (p *Page) SetSelection(anchor, focus TextPosition) bool {
	p.Layout()
	_, order := p.selectableItems()
	for _, tp := range []TextPosition{anchor, focus} {
		if i, ok := order[tp.Node]; !ok || p.tree.Kind(tp.Node) != NodeText || i < 0 {
			return false
		}
	}
	p.setDocSelection(anchor, focus, false)
	return true
}

// setDocSelection stores a selection, collapsing a control's own, and fires
// selectionchange when it changed.
func (p *Page) setDocSelection(a, f TextPosition, dragging bool) {
	prev := p.sel
	changed := prev == nil || prev.anchor != a || prev.focus != f
	p.sel = &docSelection{anchor: a, focus: f, dragging: dragging}
	if changed {
		p.dispatchTrusted(NodeDocument, "selectionchange", false, false, nil)
	}
}

// ClearSelection removes the document's text selection.
func (p *Page) ClearSelection() {
	if p.sel == nil {
		return
	}
	p.sel = nil
	p.dispatchTrusted(NodeDocument, "selectionchange", false, false, nil)
}

// selectAllText selects all the text of the document.
func (p *Page) selectAllText() {
	p.Layout()
	items, _ := p.selectableItems()
	var first, last NodeID = NoNode, NoNode
	for _, it := range items {
		if !it.br {
			if first == NoNode {
				first = it.id
			}
			last = it.id
		}
	}
	if first == NoNode {
		p.ClearSelection()
		return
	}
	p.setDocSelection(TextPosition{first, 0}, TextPosition{last, utf16Len(p.tree.Text(last))}, false)
}

// SelectNodeContents selects all the text inside an element, as
// Range.selectNodeContents followed by addRange does. It returns false when
// the element holds no selectable text.
func (p *Page) SelectNodeContents(id NodeID) bool {
	p.Layout()
	items, _ := p.selectableItems()
	var first, last NodeID = NoNode, NoNode
	for _, it := range items {
		if it.br || !p.within(it.id, id) {
			continue
		}
		if first == NoNode {
			first = it.id
		}
		last = it.id
	}
	if first == NoNode {
		return false
	}
	p.setDocSelection(TextPosition{first, 0}, TextPosition{last, utf16Len(p.tree.Text(last))}, false)
	return true
}

// within reports whether node is anc or a descendant of it.
func (p *Page) within(node, anc NodeID) bool {
	t := p.tree
	for n, d := node, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		if n == anc {
			return true
		}
	}
	return false
}

// SelectedText returns the text of the selection as a browser copies it:
// collapsed white space, a space where a line wrapped, a line break where
// a block ends or <br> stands, a blank line between paragraphs and a tab
// between table cells. Text hidden by visibility is left out. It is empty
// when nothing is selected.
func (p *Page) SelectedText() string {
	if p.sel == nil {
		return ""
	}
	p.Layout()
	v := p.selView()
	if v == nil {
		return ""
	}
	var out strings.Builder
	var prev *selSeg
	for i := v.si; i <= v.ei; i++ {
		it := v.items[i]
		if it.br {
			if prev != nil || out.Len() > 0 {
				out.WriteByte('\n')
			}
			prev = nil
			continue
		}
		lo, hi := v.of(it.id)
		for _, fr := range p.fragIndex()[it.id] {
			f := fr.f
			if f.Box == nil || f.Box.Style == nil || f.Box.Style.Visible != VisibilityVisible {
				continue
			}
			b0, b1, d0, d1 := p.fragSegment(f, lo, hi, v.memo)
			if b0 >= b1 {
				continue
			}
			cur := &selSeg{node: it.id, frag: f, dEnd: d1, block: p.blockOf(it.id)}
			if prev != nil {
				p.writeSeparator(&out, prev, cur, d0)
			}
			out.WriteString(f.Text[b0:b1])
			prev = cur
		}
	}
	return out.String()
}

// selSeg is the last piece of text written while reading a selection.
type selSeg struct {
	node  NodeID
	frag  *Fragment
	dEnd  int // data offset where the piece ends
	block NodeID
}

type segKey struct {
	box   *Box
	flags uint8
}

// fragSegment finds the part of a text fragment whose characters lie in the
// UTF-16 data range [lo, hi) of its text node: the byte range in f.Text and
// the data offsets of its two ends.
func (p *Page) fragSegment(f *Fragment, lo, hi int, memo map[segKey][]int32) (b0, b1, d0, d1 int) {
	if f.Box == nil || f.Box.Style == nil {
		return 0, 0, 0, 0
	}
	m := sourceMapIn(memo, f)
	b0, b1 = -1, -1
	for j, r := range f.Text {
		i := f.psOff + j
		if i >= len(m) {
			break
		}
		off := int(m[i])
		if off >= lo && off < hi {
			if b0 < 0 {
				b0, d0 = j, off
			}
			b1 = j + len(string(r))
			if i2 := f.psOff + b1; i2 < len(m) {
				d1 = int(m[i2])
			} else {
				d1 = off + 1
			}
		}
	}
	if b0 < 0 {
		return 0, 0, 0, 0
	}
	return b0, b1, d0, d1
}

// blockOf returns the nearest ancestor of a node that makes a block-level
// box: text in different blocks is separated by line breaks.
func (p *Page) blockOf(id NodeID) NodeID {
	t := p.tree
	for n, d := t.nodes[id].parent, 0; n != NoNode && t.valid(n) && d < 1<<16; n, d = t.nodes[n].parent, d+1 {
		st := t.nodes[n].style
		if st != nil && st.Display != DisplayContents && !st.Display.IsInlineLevel() {
			return n
		}
	}
	return NoNode
}

// writeSeparator writes what a copy puts between two pieces of text: a tab
// between table cells, line breaks between blocks, and at a wrapped line the
// white space the wrap consumed.
func (p *Page) writeSeparator(out *strings.Builder, prev, cur *selSeg, d0 int) {
	t := p.tree
	if prev.block != cur.block {
		want := 1
		pb, cb := &t.nodes[prev.block], &t.nodes[cur.block]
		if prev.block != NoNode && cur.block != NoNode {
			if pb.style != nil && cb.style != nil && pb.style.Display == DisplayTableCell && cb.style.Display == DisplayTableCell && pb.parent == cb.parent {
				out.WriteByte('\t')
				return
			}
			if pb.tag == "p" || cb.tag == "p" {
				want = 2
			}
		}
		s := out.String()
		have := 0
		for i := len(s) - 1; i >= 0 && s[i] == '\n' && have < want; i-- {
			have++
		}
		for ; have < want; have++ {
			out.WriteByte('\n')
		}
		return
	}
	if lineOfFragment(prev.frag) == lineOfFragment(cur.frag) {
		return
	}
	// The pieces are on different lines of one block: white space between
	// them in the source was consumed by the wrap, or is a preserved break.
	pd, cd := t.Text(prev.node), t.Text(cur.node)
	var gap strings.Builder
	if prev.node == cur.node {
		if d0 > prev.dEnd {
			bs, be := byteOffset(pd, prev.dEnd), byteOffset(pd, d0)
			gap.WriteString(pd[bs:be])
		}
	} else {
		bs := byteOffset(pd, prev.dEnd)
		for i := bs; i < len(pd) && isSelSpace(pd[i]); i++ {
			gap.WriteByte(pd[i])
		}
		be := byteOffset(cd, d0)
		i := be
		for i > 0 && isSelSpace(cd[i-1]) {
			i--
		}
		gap.WriteString(cd[i:be])
	}
	g := gap.String()
	if g == "" {
		return
	}
	if strings.ContainsRune(g, '\n') && (preservesBreaks(prev.frag) || preservesBreaks(cur.frag)) {
		out.WriteByte('\n')
		return
	}
	out.WriteByte(' ')
}

func isSelSpace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f' }

func preservesBreaks(f *Fragment) bool {
	if f == nil || f.Box == nil || f.Box.Style == nil {
		return false
	}
	switch f.Box.Style.Collapse {
	case WhiteSpaceCollapsePreserve, WhiteSpaceCollapsePreserveBreaks, WhiteSpaceCollapseBreakSpaces:
		return true
	}
	return false
}

func lineOfFragment(f *Fragment) *Fragment {
	l, _ := lineAbove(f)
	return l
}

// SelectionRects returns the rectangles the selection covers, in viewport
// px at the current scroll offsets: one per run of selected glyphs on a
// line. They are what the page paints as the selection highlight.
func (p *Page) SelectionRects() []Rect {
	if p.sel == nil {
		return nil
	}
	return slices.Collect(p.RangeRects(p.sel.anchor, p.sel.focus))
}

// RangeRects are the rectangles a selection from one position to another
// covers, in either order, as [Page.SelectionRects] has them of the one the page
// holds. Where a selection's focus moves, those from the old to the new are all
// that change. They hold until the page next changes.
func (p *Page) RangeRects(from, to TextPosition) iter.Seq[Rect] {
	return func(yield func(Rect) bool) {
		if !p.laidOut {
			return
		}
		v, ok := p.viewOf(from, to, nil)
		if !ok {
			return
		}
		for i := v.si; i <= v.ei; i++ {
			if it := v.items[i]; !it.br && !v.rects(p, it.id, yield) {
				return
			}
		}
	}
}

// rects yields the rectangles the selection covers of a text node, until yield
// says to stop.
func (v *selView) rects(p *Page, id NodeID, yield func(Rect) bool) bool {
	of := func(fr fragRect) bool {
		r := p.shifted(fr)
		p.selected++
		for _, sp := range v.spans(p, fr.f, id) {
			if !yield(Rect{r.X + sp[0], r.Y, sp[1] - sp[0], r.H}) {
				return false
			}
		}
		return true
	}
	if lo, hi := v.of(id); lo > 0 || hi < math.MaxInt {
		for _, piece := range p.textOf(id).within(lo, hi) {
			if !of(piece.fr) {
				return false
			}
		}
		return true
	}
	for _, fr := range p.fragIndex()[id] {
		if !of(fr) {
			return false
		}
	}
	return true
}

// selView is a selection resolved against the current layout, for painting.
type selView struct {
	items      []selItem
	order      map[NodeID]int
	start, end TextPosition
	si, ei     int
	memo       map[segKey][]int32
	spanned    [][2]float64
}

// selView resolves the selection; nil when there is none or it is collapsed.
// The view is the page's own, valid until the next call.
func (p *Page) selView() *selView {
	if p.sel == nil || !p.laidOut {
		return nil
	}
	v, ok := p.viewOf(p.sel.anchor, p.sel.focus, p.view.spanned[:0])
	if !ok {
		return nil
	}
	p.view = v
	return &p.view
}

// viewOf resolves a selection from one position to another, which puts its
// spans in spanned; false when it is collapsed or cannot be.
func (p *Page) viewOf(from, to TextPosition, spanned [][2]float64) (selView, bool) {
	items, order := p.selectableItems()
	start, end, si, ei, ok := p.inOrder(order, from, to)
	if !ok || start == end {
		return selView{}, false
	}
	return selView{items: items, order: order, start: start, end: end, si: si, ei: ei, memo: p.selectable.segs, spanned: spanned}, true
}

// of is the part of a text node's data the selection covers, which has a node
// between its ends whole.
func (v *selView) of(node NodeID) (lo, hi int) {
	lo, hi = 0, math.MaxInt
	if node == v.start.Node {
		lo = v.start.Offset
	}
	if node == v.end.Node {
		hi = v.end.Offset
	}
	return lo, hi
}

// spans returns the horizontal extents, from the fragment's left edge, of the
// glyphs of a text fragment that the selection covers, valid until the next
// call.
func (v *selView) spans(p *Page, f *Fragment, node NodeID) [][2]float64 {
	idx, ok := v.order[node]
	if !ok || idx < v.si || idx > v.ei {
		return nil
	}
	b0, b1 := 0, len(f.Text)
	if f.Box == nil || f.Box.Style == nil {
		return nil
	}
	if lo, hi := v.of(node); lo > 0 || hi < math.MaxInt {
		b0, b1, _, _ = p.fragSegment(f, lo, hi, v.memo)
	}
	if b0 >= b1 {
		return nil
	}
	out := v.spanned[:0]
	x := 0.0
	for _, r := range f.Runs {
		for i, adv := range r.Advances {
			c0 := int(r.Clusters[i])
			if c0 >= b0 && c0 < b1 {
				if n := len(out); n > 0 && math.Abs(out[n-1][1]-x) < 1e-6 {
					out[n-1][1] = x + adv
				} else {
					out = append(out, [2]float64{x, x + adv})
				}
			}
			x += adv
		}
	}
	v.spanned = out
	return out
}
