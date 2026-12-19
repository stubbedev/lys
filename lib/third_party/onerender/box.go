package onerender

// styleEq reports whether two computed styles hold the same values.
func styleEq(a, b *Style) bool { return a == b || a != nil && b != nil && eqStyle(a, b) }

// BoxKind is the kind of a box of the box tree.
type BoxKind uint8

// The box kinds.
const (
	// BoxBlock is a block container (block-level or, when Atomic, an
	// inline-level box laid out as a unit).
	BoxBlock BoxKind = iota
	// BoxInline is an inline box; its children are inline-level boxes.
	BoxInline
	// BoxText is a run of text of one text node.
	BoxText
	// BoxReplaced is a replaced element such as an image.
	BoxReplaced
	// BoxBreak is a forced line break (br).
	BoxBreak
)

// Box is a node of the box tree. Boxes persist between layouts; only boxes
// whose styled node or descendants changed are laid out again. Fields are
// read-only for callers: the engine does not detect a write. A *Box is valid
// until the next [Page.Layout] or [Page.Update].
type Box struct {
	// runIns are the run-in boxes merged into this block when its children
	// were last built.
	runIns []NodeID
	// rubyCol marks the anonymous inline-block that holds one base and its
	// annotations inside a ruby container.
	rubyCol bool
	// rtLevel is the annotation level of a ruby annotation box: the order, in
	// the ruby container, of the text container it belongs to.
	rtLevel int
	// rtImproper marks an annotation written straight in a ruby base container:
	// it pairs with a base of its own, not with the text before it.
	rtImproper bool
	tmemo      *cellMemo // the last layout of a table cell
	// gridUsed holds the sizes of the tracks of a grid container from its
	// last layout (columns, then rows), for the used value of
	// grid-template-columns and -rows.
	gridUsed *[2][]float64
	// gridEnd is how far the tracks of a grid container reach from the start of
	// its content box in each axis; they are part of its scrollable overflow.
	gridEnd [2]float64
	// gridSpan is the distance from the first track's start to the last's end.
	gridSpan [2]float64
	// gridLast is the run of the last layout of a grid container, which
	// resolves the grid areas of the positioned boxes it contains.
	gridLast *gridRun
	// gapGeo is where the gutters of a container with gap decorations lie, from
	// its last layout.
	gapGeo *gapGeom
	// tmodel is the grid model of a table box, kept while no box it was
	// built from has changed.
	tmodel *tblModel
	// ver counts the changes marked on the box itself; a cached structure
	// that read the box is stale when it differs.
	ver uint64
	// kver counts the times its children were made again.
	kver uint64
	// Kind is what the box is.
	Kind BoxKind
	// Node is the styled node the box was made for; anonymous boxes have
	// NoNode.
	Node NodeID
	// Style is the computed style the box lays out with.
	Style *Style
	// phys holds the computed style while Style is a view of it in a logical
	// frame (see writing_mode.go); nil at rest.
	phys *Style
	// Parent and Children link the box tree.
	Parent   *Box
	Children []*Box
	// Text is the source text of a BoxText.
	Text string

	// Anonymous marks boxes no element made. Atomic marks inline-level boxes
	// laid out as a unit (inline-block). OutOfFlow marks floats and
	// absolutely positioned boxes. Continuation marks the second and later
	// pieces of an inline box split around a block.
	Anonymous, Atomic, OutOfFlow, Continuation bool

	built      bool
	dirty, sub bool
	intr       intrinsicCache
	// pctDesc is set once an intrinsic size under this box has used a
	// definite height through a percentage, which makes the cached intrinsic
	// sizes of the whole subtree depend on this box's own height.
	pctDesc bool
	// iintr is the intrinsic width of a box that has its own frame, as its
	// container sees it; intr is the one in the box's own frame.
	iintr    islandCache
	cache    *layoutCache // made by the first layout of the box as a unit
	cache2   *layoutCache // the layout before cache
	pmk      uint32       // the fragment sweep that last visited the box
	replaced *replacedInfo
	// replacedV is the natural size of a replaced box as a vertical frame sees
	// it, made from replacedVSrc.
	replacedV    *replacedInfo
	replacedVSrc *replacedInfo
	// replacedC is the natural size of a replaced box with size containment,
	// made from replacedCSrc.
	replacedC    *replacedInfo
	replacedCSrc *replacedInfo
	// replacedA is a broken image's size with the ratio its attributes give,
	// made from replacedASrc.
	replacedA    *replacedInfo
	replacedASrc *replacedInfo
	// replacedZ is the natural size zoomed by replacedZk, made from replacedZSrc.
	replacedZ    *replacedInfo
	replacedZSrc *replacedInfo
	replacedZk   float64
	queued       bool
	splitAfter   bool   // an inline box continued after a block it contains
	control      bool   // a form control, which a grid stretches in its area like a non-replaced box
	fieldset     bool   // the box of a fieldset element, which makes its own formatting context
	bars         barSet // the scrollbars the box showed in its last layout
	ovProp       bool   // its overflow moved to the viewport
	// marker is the outside ::marker box of a list item; it sits outside the
	// content box and takes no part in the flow.
	marker *Box
	// summaryMarker marks the disclosure marker of the default summary of a
	// details element, which has no ::marker node of its own.
	summaryMarker bool
	// around lists the inline elements this block sits inside of: each
	// reports a rectangle for the anonymous block that holds it (CSS 2.2
	// section 9.2.1.1).
	around []NodeID
	bordOv *[4]float64 // used border widths of a table cell in a collapsing table (top, right, bottom, left)
	// collB holds the winning borders of a cell in a collapsing table;
	// collapsedTable marks the table box itself. Painting reads them.
	collB          *collBorders
	collapsedTable bool
	tblBP          float64 // border and padding of a table box across, from its last intrinsic measure
	// repeats marks the thead and tfoot elements, whose row groups repeat on
	// every page a table spans.
	repeats bool
	// initialLetter marks the float made for an initial letter, which may
	// sit higher than floats before it (CSS Inline 3 section 5.4).
	initialLetter bool
	// decoSize, when set on the text of an initial letter, is the font size
	// that places and sizes its text decoration: the letter's own used size
	// is derived from the lines it spans, so the decoration follows the
	// text beside it instead.
	decoSize float64
}

// dropCaches marks the cached layouts of the box stale.
func (b *Box) dropCaches() {
	if b.cache != nil {
		b.cache.valid = false
	}
	if b.cache2 != nil {
		b.cache2.valid = false
	}
}

func (b *Box) markDirty() {
	b.ver++
	b.markDirtyFlags()
}

// markKids marks a box whose children were made again; a structure that read
// only the box's own style or attributes is still good.
func (b *Box) markKids() {
	b.kver++
	b.markDirtyFlags()
}

func (b *Box) markDirtyFlags() {
	b.dirty = true
	b.intr.valid = false
	b.iintr.valid = false
	b.dropCaches()
	if b.pctDesc {
		b.dropIntrinsicBelow()
	}
	for p := b.Parent; p != nil; p = p.Parent {
		// Stop at an ancestor that is already marked and whose mark has not been
		// consumed by a layout. Inline boxes are never laid out as a unit, so
		// their mark is never consumed and cannot be trusted to mean that the
		// boxes above are marked too.
		if p.sub && !p.intr.valid && p.Kind != BoxInline {
			break
		}
		p.sub = true
		p.intr.valid = false
		p.iintr.valid = false
	}
}

// dropIntrinsicBelow forgets the cached intrinsic sizes of every box under b.
func (b *Box) dropIntrinsicBelow() {
	stack := append(make([]*Box, 0, 16), b.Children...)
	for len(stack) > 0 {
		d := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		d.intr.valid = false
		d.iintr.valid = false
		stack = append(stack, d.Children...)
	}
}

// clean reports whether nothing below or at the box changed since it was
// last laid out.
func (b *Box) clean() bool { return !b.dirty && !b.sub }

// islandCache is an intrinsic width of a box with its own frame. It also
// records the viewport and the container's flow it was measured in: the room such a box gets along its
// container's block axis can be the initial containing block's.
type islandCache struct {
	intrinsicCache
	vw, vh float64
	// fl is the flow of the container's frame the width is measured in.
	fl physicalFlow
}

type intrinsicCache struct {
	valid    bool
	min, max float64
	// rawMin and rawMax are the widths before a preferred aspect ratio
	// adjusted them; they are set only for a box that has one.
	rawMin, rawMax float64
}

type replacedInfo struct {
	w, h   float64 // natural size in CSS px; 0 when unknown
	ratio  float64 // natural aspect ratio, 0 when none
	hasW   bool
	hasH   bool
	broken bool
	// pctW is the percentage of the containing block's width an embedded
	// SVG document's width asks for when it has no absolute one.
	pctW float64
}

// ensureBoxes brings the box tree in line with the styled tree.
func (p *Page) ensureBoxes() {
	t := p.tree
	t.refreshRootPseudos()
	// Only an element can be the root; a text node set as root lays out nothing.
	if !t.valid(t.root) || t.nodes[t.root].kind != NodeElement {
		p.rootBox = nil
		return
	}
	if p.rootBox == nil || p.rootBox.Node != t.root {
		p.boxOf = growBoxOf(p.boxOf, len(t.nodes))
		p.rootBox = p.newElementBox(t.root)
		p.rootBox.Style = p.rootStyle()
		p.rebuilds = p.rebuilds[:0]
		p.queueRebuild(p.rootBox)
	}
	p.boxOf = growBoxOf(p.boxOf, len(t.nodes))

	// Walk the dirty parts of the styled tree and decide what to rebuild.
	if t.nodes[t.root].flags != 0 {
		stack := []NodeID{t.root}
		for len(stack) > 0 {
			id := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			n := &t.nodes[id]
			f := n.flags
			if f&(dirtyStyle|dirtyChildren|dirtyText|dirtyAttrs|dirtyNew) != 0 {
				p.noteDirty(id, f)
			}
			if f&dirtySub != 0 || f&dirtyChildren != 0 || f&dirtyNew != 0 {
				for c := n.first; c != NoNode; c = t.nodes[c].next {
					if t.nodes[c].flags != 0 {
						stack = append(stack, c)
					}
				}
			}
			n.flags = 0
		}
	}
	// Rebuild containers, outermost first so reused children are fresh.
	for i := 0; i < len(p.rebuilds); i++ {
		b := p.rebuilds[i]
		b.queued = false
		if b.Node != NoNode && (!t.valid(b.Node) || p.boxOf[b.Node] != b && b != p.rootBox) {
			continue // dropped by an earlier rebuild
		}
		p.buildChildren(b)
	}
	p.rebuilds = p.rebuilds[:0]
	t.dirty = false
}

func growBoxOf(s []*Box, n int) []*Box {
	if len(s) >= n {
		return s
	}
	out := make([]*Box, n, n+n/2+8)
	copy(out, s)
	return out
}

func (p *Page) rootStyle() *Style {
	st := p.tree.nodes[p.tree.root].style
	if st == nil {
		st = NewStyle()
	}
	c := *st
	// The root element always makes a block box (CSS 2.2 section 9.2.4).
	switch c.Display {
	case DisplayNone, DisplayContents:
	default:
		if c.Display.IsInlineLevel() || c.Display == DisplayInline {
			c.Display = DisplayBlock
		}
	}
	c.Float, c.Position = FloatNone, PositionStatic
	// The principal writing mode is the first body child's, not the root's
	// own: only the used values of the root change, so what inherits from its
	// computed values is untouched (CSS Writing Modes 4 section 8).
	// Size, layout, paint or style containment on the root or on the body
	// stops the propagation (CSS Containment 2, the contain property).
	const stops = ContainSize | ContainLayout | ContainPaint | ContainStyle
	if bn := p.rootBodyChild(); bn != NoNode && st.Contain&stops == 0 {
		if bs := p.tree.nodes[bn].style; bs != nil && bs.Contain&stops == 0 {
			c.WritingMode, c.Direction, c.TextOrientation = bs.WritingMode, bs.Direction, bs.TextOrientation
		}
	}
	return &c
}

// rootBodyChild returns the first body element child of the root element, or
// NoNode.
func (p *Page) rootBodyChild() NodeID {
	t := p.tree
	for c := t.FirstChild(t.root); c != NoNode; c = t.NextSibling(c) {
		if t.Kind(c) == NodeElement && t.Tag(c) == "body" {
			return c
		}
	}
	return NoNode
}

// noteDirty records what a dirty styled node needs: an in-place restyle of
// its box, or the rebuild of the block container that owns its box.
func (p *Page) noteDirty(id NodeID, f uint8) {
	t := p.tree
	n := &t.nodes[id]
	if n.kind == NodeText || f&(dirtyText|dirtyChildren|dirtyNew) != 0 && n.kind == NodeText {
		if f == dirtyText && p.setBoxText(id) {
			return
		}
		p.rebuildOwner(id)
		return
	}
	if n.pseudo == PseudoMarker {
		// The marker box is derived from the list item's style, so any change
		// rebuilds the item's children.
		p.rebuildOwner(id)
		return
	}
	box := p.boxOf[id]
	if f&dirtyChildren != 0 || f&dirtyNew != 0 && box == nil {
		if box != nil && box.Kind == BoxBlock {
			p.queueRebuild(box)
		} else {
			p.rebuildOwner(id)
		}
	}
	if f&(dirtyStyle|dirtyAttrs) != 0 {
		if n.tag == "body" && id != t.root && t.Parent(id) == t.root {
			// The root takes its writing mode and direction from the body.
			defer p.noteDirty(t.root, dirtyStyle)
		}
		if box != nil && id == t.root {
			ns := p.rootStyle()
			if !styleEq(box.Style, ns) {
				if box.built && (box.Style.IsGridContainer() != ns.IsGridContainer() || box.Style.IsFlexContainer() != ns.IsFlexContainer()) {
					// The children of a grid or flex container are blockified items.
					p.queueRebuild(box)
				}
				box.Style = ns
				box.markDirty()
				if box.built && hasInheritingChildren(box) {
					p.queueRebuild(box)
				}
			}
			return
		}
		if box == nil || !boxStyleOK(box, n.style) {
			p.rebuildOwner(id)
			return
		}
		if !styleEq(box.Style, n.style) {
			if box.Kind == BoxBlock && (box.Style.IsGridContainer() != n.style.IsGridContainer() || box.Style.IsFlexContainer() != n.style.IsFlexContainer()) {
				// The children of a grid or flex container are blockified items.
				p.queueRebuild(box)
			}
			oldStyle := box.Style
			box.Style = n.style
			box.markDirty()
			if orthogonalLimitChanged(oldStyle, n.style) {
				p.markIslandsBelow(box)
			}
			// Text boxes and anonymous boxes below take their style from this
			// one (CSS 2.2 section 9.2.1.1, and section 6.2 for inheritance),
			// so they are made again.
			if box.Kind == BoxBlock && box.built && hasInheritingChildren(box) {
				p.queueRebuild(box)
			}
		}
		if f&dirtyAttrs != 0 {
			if n.tag == "img" || n.tag == "svg" || n.tag == "audio" {
				p.rebuildOwner(id)
			}
			box.replaced = nil
			box.markDirty()
		}
	}
}

// hasInheritingChildren reports whether a block container has children whose
// style is derived from its own: text, inline and anonymous boxes.
func hasInheritingChildren(b *Box) bool {
	for _, c := range b.Children {
		if c.Anonymous || c.Kind == BoxText || c.Kind == BoxInline {
			return true
		}
	}
	return false
}

// boxStyleOK reports whether a style change leaves the kind of box the same.
func boxStyleOK(b *Box, st *Style) bool {
	if st == nil {
		return false
	}
	k, atomic, oof := kindFor(st)
	if b.Parent != nil && b.Parent.Style != nil && b.Parent.Style.IsGridContainer() {
		k, atomic, oof = gridItemKind(st)
		if b.Kind == BoxReplaced {
			k = BoxReplaced
		}
	} else if b.Parent != nil && b.Parent.Style != nil && b.Parent.Style.IsFlexContainer() {
		k, atomic, oof = flexItemKind(st)
	}
	return k != BoxInline && b.Kind == k && b.Atomic == atomic && b.OutOfFlow == oof && st.Display != DisplayNone && st.Display != DisplayContents &&
		tableClass(b.Style.Display) == tableClass(st.Display)
}

func kindFor(st *Style) (BoxKind, bool, bool) {
	oof := st.Position == PositionAbsolute || st.Position == PositionFixed || st.Float != FloatNone
	switch st.Display {
	case DisplayInline:
		if oof {
			return BoxBlock, false, true
		}
		return BoxInline, false, false
	case DisplayInlineListItem:
		// An inline list item is an inline box with a marker inside it, not
		// an atomic box (CSS Display 3 section 2.7, list-item).
		if oof {
			return BoxBlock, false, true
		}
		return BoxInline, false, false
	case DisplayInlineBlock, DisplayInlineFlex, DisplayInlineGrid, DisplayInlineTable, DisplayRuby:
		if oof {
			return BoxBlock, false, true
		}
		return BoxBlock, true, false
	}
	return BoxBlock, false, oof
}

// flexItemKind is kindFor for a child of a flex container: items are
// blockified and never float (CSS Flexible Box Layout 1 section 4).
func flexItemKind(st *Style) (BoxKind, bool, bool) {
	return BoxBlock, false, st.Position == PositionAbsolute || st.Position == PositionFixed
}

func (p *Page) queueRebuild(b *Box) {
	if b.queued {
		return
	}
	b.queued = true
	p.rebuilds = append(p.rebuilds, b)
}

// rebuildOwner queues the rebuild of the block container whose child list
// holds the boxes of node id.
func (p *Page) rebuildOwner(id NodeID) {
	t := p.tree
	for a := id; a != NoNode; a = t.nodes[a].parent {
		if h, ok := p.runInHostOf[a]; ok && p.boxOf[a] == nil {
			// A run-in box lives in the block it merged into.
			if b := p.boxOf[h]; b != nil && b.Kind == BoxBlock {
				p.queueRebuild(b)
			}
		}
		if a == id {
			continue
		}
		if b := p.boxOf[a]; b != nil && b.Kind == BoxBlock {
			p.queueRebuild(b)
			return
		}
	}
	if p.rootBox != nil {
		p.queueRebuild(p.rootBox)
	}
}

// setBoxText gives the box of a text node its new text when the edit cannot
// change which boxes exist: the text was and stays visible, so the owner's
// children need no rebuild. It reports whether it did.
func (p *Page) setBoxText(id NodeID) bool {
	t := p.tree
	text := t.nodes[id].text
	if text == "" || isBlankText(text) {
		return false
	}
	var owner *Box
	for a := t.nodes[id].parent; a != NoNode; a = t.nodes[a].parent {
		if b := p.boxOf[a]; b != nil && b.Kind == BoxBlock {
			owner = b
			break
		}
	}
	if owner == nil || !owner.built || owner.queued {
		return false
	}
	// The text box sits among the owner's inline-level boxes, inside inline
	// boxes and the anonymous blocks that hold runs of them.
	st := append(p.fpool.boxes[:0], owner)
	var found *Box
	for len(st) > 0 && found == nil {
		b := st[len(st)-1]
		st = st[:len(st)-1]
		for _, c := range b.Children {
			switch {
			case c.Kind == BoxText && c.Node == id:
				found = c
			case c.Kind == BoxInline || c.Anonymous && c.Kind == BoxBlock:
				st = append(st, c)
			}
		}
	}
	p.fpool.boxes = st[:0]
	if found == nil {
		return false
	}
	found.Text = text
	found.markDirty()
	return true
}

// brBreaks reports whether a br makes a forced line break. One that has been
// given generated content is an ordinary inline box that holds it: HTML
// Standard section 15.3.1 makes br a line break through a display value of its
// own, which the author's display: inline replaces.
func (p *Page) brBreaks(id NodeID, st *Style) bool {
	n := &p.tree.nodes[id]
	return n.tag == "br" && st.Display == DisplayInline && n.pb == NoNode && n.pa == NoNode
}

func (p *Page) newElementBox(id NodeID) *Box {
	st := p.tree.nodes[id].style
	kind, atomic, oof := kindFor(st)
	b := &Box{Kind: kind, Node: id, Style: st, Atomic: atomic, OutOfFlow: oof}
	if kind == BoxInline {
		b.Kind = BoxInline
	}
	if p.brBreaks(id, st) {
		b.Kind = BoxBreak
	}
	if tag := p.tree.nodes[id].tag; tag == "thead" || tag == "tfoot" {
		b.repeats = true
	}
	p.boxOf[id] = b
	return b
}

// anonStyle derives the style of an anonymous box: the inherited properties
// of the parent, initial values for the rest.
func anonStyle(parent *Style, display Display) *Style {
	s := NewStyle()
	s.InheritFrom(parent)
	s.Display = display
	s.TextAlign = parent.TextAlign
	return s
}

func isBlankText(s string) bool {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', '\t', '\n', '\r', '\f':
		default:
			return false
		}
	}
	return true
}

// buildChildren regenerates the children of a block container from the
// styled tree (CSS 2.2 sections 9.2.1.1 and 9.2.2.1: anonymous block and
// inline boxes; section 9.2.1.1 also splits inline boxes around blocks).
func (p *Page) buildChildren(a *Box) {
	t := p.tree
	a.marker = nil
	if a == p.rootBox && a.Node != NoNode {
		// A root whose content is an image is that image: its children make
		// no boxes, though its background still reaches the canvas (CSS
		// Generated Content 3 section 2).
		if p.isReplacedNode(a.Node) && a.Style.Display != DisplayNone {
			a.Kind, a.built, a.Children = BoxReplaced, true, nil
			return
		}
		if a.Kind == BoxReplaced {
			a.Kind, _, _ = kindFor(a.Style)
		}
	}
	if a.Style != nil && a.Style.ContentHidden && a.Style.Contain&ContainSize != 0 && a.Style.Display != DisplayInline {
		// content-visibility: hidden skips the contents: nothing below the
		// element is laid out, painted or hit (CSS Containment 2 section 4.1).
		a.Children = nil
		return
	}
	var out []*Box
	var run []*Box
	var open []*Box
	var openNodes []NodeID
	maxBoxes := p.limits.MaxBoxes

	// anonT is the anonymous inline-table collecting table parts met directly
	// inside an inline box (CSS 2.2 section 17.2.1); held is the blank text
	// seen since its last part, dropped if another part follows.
	var anonT *Box
	var held []*Box

	appendLeaf := func(b *Box) {
		if len(open) > 0 {
			o := open[len(open)-1]
			b.Parent = o
			o.Children = append(o.Children, b)
		} else {
			run = append(run, b)
		}
	}
	tableOwner := tableParentKind(a.Style.Display) != DisplayBlock
	flush := func() {
		// Blank text alone between blocks makes no box.
		if len(run) == 0 {
			return
		}
		nonBlank := false
		for _, r := range run {
			if r.OutOfFlow {
				continue
			}
			// Inside a table part, white space alone makes no box even where
			// white-space preserves it (CSS 2.2 section 17.2.1, observed in
			// browsers). The same holds in a flex container: a run of text that
			// is only white space is not rendered whatever white-space says (CSS
			// Flexbox 1 section 4).
			if r.Kind == BoxText && isBlankText(r.Text) && (tableOwner || a.Style.IsFlexContainer() || r.Style.Collapse != WhiteSpaceCollapsePreserve && r.Style.Collapse != WhiteSpaceCollapseBreakSpaces) {
				continue
			}
			nonBlank = true
		}
		if !nonBlank {
			for _, r := range run {
				if r.OutOfFlow {
					r.Parent = a
					out = append(out, r)
				}
			}
		} else {
			ast := anonStyle(a.Style, DisplayBlock)
			// The inline content around a block child is still content of the
			// block, so its override and plaintext paragraphs carry on into the
			// anonymous block (CSS Writing Modes 4 section 2.4.1).
			switch a.Style.Bidi {
			case UnicodeBidiOverride, UnicodeBidiIsolateOverride:
				ast.Bidi = UnicodeBidiOverride
			case UnicodeBidiPlaintext:
				ast.Bidi = UnicodeBidiPlaintext
			}
			anon := &Box{Kind: BoxBlock, Anonymous: true, Style: ast, Parent: a, Children: run, built: true}
			for _, r := range run {
				r.Parent = anon
			}
			out = append(out, anon)
		}
		run = nil
	}

	type frame struct {
		id  NodeID
		cur NodeID
		// kind: 0 contents/transparent, 1 inline element
		inline bool
		// list, when isList, holds run-in boxes merged into this container,
		// taken one by one as if they were its first children.
		list   []NodeID
		isList bool
		// lvl is the annotation level of the ruby text container the frame
		// stands for, 0 outside one.
		lvl int
	}
	// rubyLvls counts the annotation levels met in a ruby container, and
	// rubyDirect is the level of the run of annotations written straight in
	// it (CSS Ruby 1 section 2.4: they make an anonymous text container).
	var rubyLvls, rubyDirect int
	annot := 0 // 1 once known to have annotations, -1 once known to have none
	annotated := func() bool {
		if annot == 0 {
			annot = -1
			if rubyAnnotated(p, a) {
				annot = 1
			}
		}
		return annot > 0
	}
	var stack []frame
	stack = append(stack, frame{id: a.Node, cur: NoNode})
	endAnon := func() {
		if anonT == nil {
			return
		}
		anonT.Children = p.fixTableChildren(anonT, anonT.Children)
		anonT = nil
		for _, h := range held {
			appendLeaf(h)
		}
		held = nil
	}
	if a.Node == NoNode {
		// anonymous owners are never rebuilt
		return
	}
	if a.Style != nil && a.Style.IsGridContainer() {
		p.buildGridChildren(a)
		return
	}
	if p.lacksSummary(a.Node) {
		// A details element without a summary child shows a default one
		// (HTML Standard section 15.5.4).
		st := anonStyle(a.Style, DisplayListItem)
		st.ListStyleType = "disclosure-closed"
		if p.hasAttr(a.Node, "open") {
			st.ListStyleType = "disclosure-open"
		}
		// A summary's marker sits inside, at the start of its first line.
		st.ListStylePosition = ListStylePositionInside
		tb := &Box{Kind: BoxText, Node: a.Node, Style: anonStyle(st, DisplayInline), Text: "Details"}
		blk := &Box{Kind: BoxBlock, Anonymous: true, Style: st, Parent: a, Children: []*Box{tb}, built: true}
		tb.Parent = blk
		// Its marker comes from the same rules as the ::marker of a summary
		// element, so the two cannot drift apart.
		mst := anonStyle(st, DisplayInline)
		if ms, outside, ok := p.markerStyle(blk, &node{style: mst}); ok && !outside && ms.Display != DisplayNone {
			mk := &Box{Kind: BoxBlock, Atomic: true, Node: a.Node, Style: ms, Parent: blk, built: true, summaryMarker: true}
			blk.Children = []*Box{mk, tb}
		}
		out = append(out, blk)
	}
	stack[0].cur = t.nodes[a.Node].first
	depthLimit := p.limits.MaxBoxDepth
	count := 0
	flexParent := a.Style != nil && a.Style.IsFlexContainer()

	// Run-in boxes that merge into this block come first, after its marker.
	var runIns []NodeID
	if p.runInSeen && a.Style != nil && a.Node != NoNode && p.runInHost(a.Node) {
		runIns = p.pendingRunIns(a.Node)
		if len(runIns) > 0 && p.runInTarget(stack[0].cur) != NoNode {
			// The first content is a block of its own: the run-ins go on into it.
			runIns = nil
		}
	}

	for len(stack) > 0 {
		f := &stack[len(stack)-1]
		if len(runIns) > 0 && len(stack) == 1 && (f.cur == NoNode || t.nodes[f.cur].pseudo != PseudoMarker) {
			stack = append(stack, frame{id: a.Node, cur: NoNode, list: runIns, isList: true})
			runIns = nil
			continue
		}
		var cid NodeID
		switch {
		case f.isList:
			if len(f.list) == 0 {
				stack = stack[:len(stack)-1]
				continue
			}
			cid = f.list[0]
			f.list = f.list[1:]
			if p.runInHostOf == nil {
				p.runInHostOf = map[NodeID]NodeID{}
			}
			p.runInHostOf[cid] = a.Node
		case f.cur == NoNode:
			endAnon()
			if f.inline {
				open = open[:len(open)-1]
				openNodes = openNodes[:len(openNodes)-1]
			}
			stack = stack[:len(stack)-1]
			continue
		default:
			cid = f.cur
			f.cur = t.nodes[cid].next
		}
		cn := &t.nodes[cid]
		if p.hiddenByDetails(f.id, cid) {
			continue
		}
		count++
		if maxBoxes > 0 && count > maxBoxes {
			p.limitHit("boxes")
			break
		}
		if anonT != nil && !(cn.kind == NodeText && isBlankText(cn.text) || cn.kind == NodeElement && cn.style != nil && isTableInternal(cn.style.Display)) {
			endAnon()
		}
		if cn.kind == NodeText {
			if cn.text == "" {
				continue
			}
			if t.nodes[f.id].tag == "select" && !cn.synth {
				// Author text directly inside a select is no option and shows
				// nowhere (HTML Standard section 15.5.8, the select
				// element).
				continue
			}
			if isBlankText(cn.text) && betweenRubyBoxes(t, cid) && t.nodes[p.styleOwner(cid)].style.Collapse == WhiteSpaceCollapseCollapse {
				// White space between the elements of ruby markup is discarded
				// (CSS Ruby 1 section 2.5).
				continue
			}
			st := t.nodes[p.styleOwner(cid)].style
			tb := &Box{Kind: BoxText, Node: cid, Style: st, Text: cn.text}
			if anonT != nil {
				held = append(held, tb)
				continue
			}
			appendLeaf(tb)
			continue
		}
		st := cn.style
		if st == nil {
			continue
		}
		if (st.Display == DisplayRubyBase || st.Display == DisplayRubyBaseContainer || st.Display == DisplayRubyTextContainer) && !annotated() {
			// Bases pair with annotations; with none in the container they are
			// ordinary inline content of its one base (CSS Ruby 1 section 2.2).
			c := *st
			c.Display = DisplayInline
			st = &c
		}
		if cn.altMode && st.Display == DisplayInline {
			// A broken image showing its alternative text is an atomic box
			// of its own size, whatever width and height say.
			c := *st
			c.Display, c.Width, c.Height = DisplayInlineBlock, Length{}, Length{}
			st = &c
		}
		if p.runInSeen && st.Display == DisplayTableCaption && f.inline && f.id != NoNode && t.nodes[f.id].style != nil && t.nodes[f.id].style.RunIn {
			// A caption has no table to belong to inside a run-in box, which
			// runs in as inline content, so it is read as inline too.
			c := *st
			c.Display = DisplayInline
			st = &c
		}
		if cn.pseudo == PseudoMarker {
			item := a
			if f.inline && len(open) > 0 {
				// The marker of an inline list item belongs to that inline box.
				item = open[len(open)-1]
			}
			if ms, outside, ok := p.markerStyle(item, cn); ok {
				if outside {
					a.marker = &Box{Kind: BoxBlock, Node: cid, Style: ms, Parent: a}
					p.boxOf[cid] = a.marker
					p.queueRebuild(a.marker)
					continue
				}
				st = ms
			}
		}
		switch st.Display {
		case DisplayNone:
			p.dropBoxes(cid)
			continue
		case DisplayContents:
			p.dropBoxes(cid)
			if !unboxedByContents(cn.tag) && len(stack) < depthLimit {
				stack = append(stack, frame{id: cid, cur: cn.first})
			}
			continue
		}
		if (st.Display == DisplayRubyBaseContainer || st.Display == DisplayRubyTextContainer) && a.Style != nil && a.Style.Display == DisplayRuby && f.id == a.Node {
			// The internal containers make no box of their own here: their
			// bases and annotations pair up in the ruby container's columns
			// (CSS Ruby 1 section 4).
			p.dropBoxes(cid)
			fr := frame{id: cid, cur: cn.first}
			if st.Display == DisplayRubyTextContainer && len(stack) < depthLimit {
				rubyLvls++
				rubyDirect = 0
				fr.lvl = rubyLvls
			}
			if len(stack) < depthLimit {
				stack = append(stack, fr)
			}
			continue
		}
		if st.RunIn {
			p.runInSeen = true
			if !f.isList && f.id == a.Node && len(open) == 0 && p.isRunIn(cid) {
				if p.runInTarget(cn.next) != NoNode {
					// It merges into the block that follows (section 5): that
					// block's own build puts it first.
					p.dropBoxes(cid)
					continue
				}
				// Otherwise it starts an anonymous block of its own.
				flush()
			}
		}
		if st.rubySpan && cn.first == NoNode {
			// A text container with nothing in it makes no annotation.
			p.dropBoxes(cid)
			continue
		}
		kind, atomic, oof := kindFor(st)
		if flexParent {
			if cn.tag == "br" && (st.Display == DisplayInline || st.Display == DisplayBlock) {
				// A line break makes no flex item of its own: it breaks the
				// line of the anonymous item that holds the text around it,
				// and does nothing when no text precedes it (observed in
				// browsers).
				if len(run) > 0 {
					b := &Box{Kind: BoxBreak, Node: cid, Style: st}
					p.boxOf[cid] = b
					appendLeaf(b)
				}
				continue
			}
			kind, atomic, oof = flexItemKind(st)
		} else if p.brBreaks(cid, st) {
			kind = BoxBreak
		}
		if cn.tag == "embed" && !p.embeddedImage(cid) && !p.hasFrameDoc(cid) && !p.embedFramed(cid) || cn.tag == "audio" && !p.hasAttr(cid, "controls") {
			p.dropBoxes(cid)
			continue
		}
		if kind == BoxInline && !p.isReplacedNode(cid) {
			b := &Box{Kind: BoxInline, Node: cid, Style: st}
			p.boxOf[cid] = nil
			appendLeaf(b)
			open = append(open, b)
			openNodes = append(openNodes, cid)
			if len(stack) < depthLimit {
				stack = append(stack, frame{id: cid, cur: cn.first, inline: true})
			} else {
				stack[len(stack)-1].cur = NoNode
				stack = append(stack, frame{id: cid, cur: NoNode, inline: true})
			}
			continue
		}
		// Block-level, atomic, replaced, break or out-of-flow.
		b := p.boxOf[cid]
		if b == nil || b.Kind != kind || b.Atomic != atomic || b.OutOfFlow != oof || b.Anonymous {
			b = &Box{Kind: kind, Node: cid, Style: st, Atomic: atomic, OutOfFlow: oof}
			if tag := t.nodes[cid].tag; tag == "thead" || tag == "tfoot" {
				b.repeats = true
			}
			p.boxOf[cid] = b
		} else {
			b.Style = st
			b.markDirty()
		}
		b.fieldset = cn.tag == "fieldset"
		if st.Display == DisplayRubyText {
			switch {
			case st.rubySpan:
				rubyLvls++
				rubyDirect = 0
				b.rtLevel = rubyLvls
			case f.lvl > 0:
				b.rtLevel = f.lvl
			case f.id != a.Node && t.nodes[f.id].style != nil && t.nodes[f.id].style.Display == DisplayRubyBaseContainer:
				b.rtLevel, b.rtImproper = 1, true
			default:
				if rubyDirect == 0 {
					rubyLvls++
					rubyDirect = rubyLvls
				}
				b.rtLevel = rubyDirect
			}
		}
		if p.isReplacedNode(cid) && st.Display != DisplayNone {
			b.Kind = BoxReplaced
			b.built = true
			b.Children = nil
		}
		b.Continuation = false
		b.Parent = nil
		if p.runInSeen && kind == BoxBlock && !atomic && !oof && p.runInHost(cid) {
			// The run-in boxes that merge into a block are part of its
			// children: a change in them makes it build them again.
			if pr := p.pendingRunIns(cid); !sameNodeIDs(pr, b.runIns) {
				b.runIns = pr
				p.queueRebuild(b)
			}
		}
		blockLevel := !atomic && kind != BoxInline && kind != BoxBreak && !oof && b.Kind != BoxReplaced ||
			!atomic && !oof && b.Kind == BoxReplaced && st.IsBlockLevel() || flexParent
		b.around = nil
		if blockLevel && len(open) > 0 && !flexParent && isTableInternal(tableDisplay(b)) {
			// A table part directly inside an inline box does not split it:
			// the parts gather in an anonymous inline-table (CSS 2.2 section
			// 17.2.1).
			if anonT == nil {
				ost := t.nodes[openNodes[len(openNodes)-1]].style
				anonT = &Box{Kind: BoxBlock, Anonymous: true, Atomic: true, Style: anonStyle(ost, DisplayInlineTable), built: true}
				appendLeaf(anonT)
			}
			held = nil
			b.Parent = anonT
			anonT.Children = append(anonT.Children, b)
			if !b.built {
				p.queueRebuildIfNeeded(b)
			}
			continue
		}
		if blockLevel {
			// Close open inline boxes, flush the run, emit the block, reopen.
			if len(open) > 0 {
				saved := append([]NodeID(nil), openNodes...)
				b.around = saved
				for _, ob := range open {
					ob.splitAfter = true
				}
				open = open[:0]
				openNodes = openNodes[:0]
				flush()
				b.Parent = a
				out = append(out, b)
				// reopen as continuations
				for _, oid := range saved {
					ob := &Box{Kind: BoxInline, Node: oid, Style: t.nodes[oid].style, Continuation: true}
					appendLeaf(ob)
					open = append(open, ob)
					openNodes = append(openNodes, oid)
				}
				// the stack frames for those inline boxes still close them
				// by popping `open`, which now holds the continuations.
			} else {
				flush()
				b.Parent = a
				out = append(out, b)
			}
			if !b.built {
				p.queueRebuildIfNeeded(b)
			}
			continue
		}
		appendLeaf(b)
		if b.Kind == BoxBlock && !b.built {
			p.queueRebuildIfNeeded(b)
		}
	}
	endAnon()
	// Whatever inline boxes remain open simply end here.
	tableParent := tableParentKind(a.Style.Display) != DisplayBlock
	if len(out) == 0 && !flexParent && !tableParent {
		a.Children = run
		for _, r := range run {
			r.Parent = a
		}
	} else {
		flush()
		a.Children = out
	}
	if a.Style != nil && a.Style.Display == DisplayRuby {
		a.Children = rubyColumns(a, a.Children, func(k *Box) bool {
			if k.Node != NoNode {
				// Nothing but out-of-flow boxes and blank text shows.
				for c := t.nodes[k.Node].first; c != NoNode; c = t.nodes[c].next {
					cn := &t.nodes[c]
					if cn.kind == NodeText {
						if !isBlankText(cn.text) {
							return false
						}
					} else if cn.style == nil || !cn.style.IsOutOfFlow() {
						return false
					}
				}
				return true
			}
			return len(k.Children) == 0
		}, func(k *Box) string { return p.boxText(k) }, func(k *Box) []*Box {
			// A dropped annotation box still holds the boxes it generated out
			// of flow; build them now and give up the box itself.
			if k.Node == NoNode {
				return appendOutOfFlow(nil, k.Children, 0)
			}
			p.buildChildren(k)
			p.dropBoxes(k.Node)
			return appendOutOfFlow(nil, k.Children, 0)
		})
	}
	if needsTableFix(a, a.Children) {
		a.Children = p.fixTableChildren(a, a.Children)
	}
	a.built = true
	a.markKids()
}

// styleOwner returns the nearest element ancestor id of a text node.
func (p *Page) styleOwner(id NodeID) NodeID {
	t := p.tree
	for a := t.nodes[id].parent; a != NoNode; a = t.nodes[a].parent {
		if t.nodes[a].kind == NodeElement && t.nodes[a].style != nil {
			return a
		}
	}
	return t.root
}

func (p *Page) queueRebuildIfNeeded(b *Box) {
	if b.Kind == BoxBlock && b.Node != NoNode {
		p.queueRebuild(b)
	}
}

// dropBoxes forgets the principal box of a node that makes none now.
func (p *Page) dropBoxes(id NodeID) {
	if int(id) < len(p.boxOf) {
		p.boxOf[id] = nil
	}
}

// hiddenByDetails reports whether a child of a closed details element is
// not rendered: only the first summary child shows (HTML Standard section
// 15.5.4, the details and summary elements).
func (p *Page) hiddenByDetails(parent, child NodeID) bool {
	t := p.tree
	pn := &t.nodes[parent]
	if pn.tag != "details" || pn.pseudo != PseudoNone || p.hasAttr(parent, "open") {
		return false
	}
	if t.nodes[child].pseudo != PseudoNone {
		return false
	}
	for k := pn.first; k != NoNode; k = t.nodes[k].next {
		if t.nodes[k].kind == NodeElement && t.nodes[k].tag == "summary" {
			return k != child
		}
	}
	return true
}

// lacksSummary reports whether id is a details element with no summary
// child, which renders a default "Details" summary.
func (p *Page) lacksSummary(id NodeID) bool {
	t := p.tree
	pn := &t.nodes[id]
	if pn.kind != NodeElement || pn.tag != "details" || pn.pseudo != PseudoNone {
		return false
	}
	for k := pn.first; k != NoNode; k = t.nodes[k].next {
		if t.nodes[k].kind == NodeElement && t.nodes[k].tag == "summary" {
			return false
		}
	}
	return true
}

// rubyColumns groups the children of a ruby container into columns, each an
// atomic box holding one base with the annotations paired with it: the
// annotations placed over the base come first, then the base, then those
// placed under it (CSS Ruby 1 section 2: a ruby segment pairs the bases of a
// base container with the annotations of each annotation container, one by
// one in order). A base is a ruby base element, or a run of text; a segment
// ends where a base follows annotations. An annotation container that holds
// text only is one annotation over (or under) all the bases of the segment,
// which a column around a nested ruby of the segment makes. A container with
// no annotation keeps its children as they are.
func rubyColumns(a *Box, kids []*Box, empty func(*Box) bool, text func(*Box) string, outOfFlow func(*Box) []*Box) []*Box {
	isRT := func(k *Box) bool {
		return k.Kind == BoxBlock && !k.Anonymous && k.Style != nil && k.Style.Display == DisplayRubyText
	}
	// An annotation written straight in a base container annotates an empty
	// base of a ruby of its own, set after the text before it.
	var kept []*Box
	for _, k := range kids {
		if !isRT(k) || !k.rtImproper {
			kept = append(kept, k)
			continue
		}
		inner := &Box{Kind: BoxBlock, Atomic: true, Anonymous: true, Style: anonStyle(a.Style, DisplayRuby), built: true}
		var col *Box
		if a.Style.RubyUnder {
			col = &Box{Kind: BoxBlock, Atomic: true, Anonymous: true, Style: anonStyle(a.Style, DisplayInlineBlock), Parent: inner, rubyCol: true, built: true, Children: []*Box{emptyRubyBase(a), k}}
		} else {
			col = &Box{Kind: BoxBlock, Atomic: true, Anonymous: true, Style: anonStyle(a.Style, DisplayInlineBlock), Parent: inner, rubyCol: true, built: true, Children: []*Box{k, emptyRubyBase(a)}}
		}
		for _, c := range col.Children {
			c.Parent = col
		}
		inner.Children = []*Box{col}
		if n := len(kept); n > 0 && kept[n-1].Anonymous && kept[n-1].Kind == BoxBlock && !kept[n-1].Atomic {
			last := kept[n-1]
			last.Children = append(last.Children, inner)
			inner.Parent = last
		} else {
			base := &Box{Kind: BoxBlock, Anonymous: true, Style: anonStyle(a.Style, DisplayBlock), Parent: a, Children: []*Box{inner}, built: true}
			inner.Parent = base
			kept = append(kept, base)
		}
	}
	kids = kept
	any := false
	for _, k := range kids {
		if isRT(k) {
			any = true
			break
		}
	}
	if !any {
		return kids
	}
	type level struct {
		lvl  int
		list []*Box
		span bool
	}
	var out []*Box
	var bases []*Box
	var levels []level
	// floats holds the out-of-flow boxes met since the last base; they go
	// into the next base, or the last one when none follows.
	var floats []*Box
	makeCol := func(parts ...*Box) *Box {
		col := &Box{Kind: BoxBlock, Atomic: true, Anonymous: true, Style: anonStyle(a.Style, DisplayInlineBlock), Parent: a, rubyCol: true, built: true}
		col.Children = append(col.Children, parts...)
		for _, k := range col.Children {
			k.Parent = col
		}
		return col
	}
	align := func(k *Box) {
		// A base narrower than its annotation is centred, or starts at the
		// column's start with ruby-align: start (browsers treat space-around
		// and space-between like center).
		if k.Style == nil || !k.Anonymous && k.Style.Display != DisplayRubyBase {
			return
		}
		c := *k.Style
		c.TextAlign = TextAlignCenter
		if c.RubyStart {
			c.TextAlign = TextAlignStart
		}
		if c.RubyBetween {
			// space-between spreads the content over the column, the last line
			// too (CSS Ruby 1 section 4.4).
			c.TextAlign, c.TextAlignLast = TextAlignJustify, TextAlignJustify
		}
		k.Style = &c
	}
	flush := func() {
		defer func() { bases, levels = nil, nil }()
		if len(bases) == 0 && len(levels) == 0 {
			out = append(out, floats...)
			floats = nil
			return
		}
		// A level whose annotations are all empty takes no room, so it
		// leaves the others where they would be without it.
		keep := levels[:0:0]
		for _, l := range levels {
			full := false
			for _, k := range l.list {
				if !empty(k) {
					full = true
				}
			}
			if full {
				keep = append(keep, l)
			} else {
				// What a dropped level generated out of flow (an absolutely
				// positioned pseudo-element) still belongs to the ruby.
				for _, k := range l.list {
					floats = append(floats, outOfFlow(k)...)
				}
			}
		}
		levels = keep
		if len(floats) > 0 {
			if len(bases) == 0 {
				bases = append(bases, emptyRubyBase(a))
			}
			last := bases[len(bases)-1]
			last.Children = append(last.Children, floats...)
			for _, f := range floats {
				f.Parent = last
			}
			floats = nil
		}
		n := len(bases)
		for _, l := range levels {
			if !l.span && len(l.list) > n {
				n = len(l.list)
			}
		}
		var cols []*Box
		for i := 0; i < n; i++ {
			var base *Box
			if i < len(bases) {
				base = bases[i]
				align(base)
			} else {
				// Annotations pair with bases one by one: one without a base
				// of its own gets an empty one (observed in browsers).
				base = emptyRubyBase(a)
			}
			var overs, unders []*Box
			for li := len(levels) - 1; li >= 0; li-- {
				l := levels[li]
				if l.span || i >= len(l.list) {
					continue
				}
				if i < len(bases) && sameText(text(l.list[i]), text(bases[i])) {
					// An annotation with the text of its base is hidden but still
					// takes its place in the pairing (section 2.4, auto-hiding).
					continue
				}
				// The first level lies nearest the base. Only the container's
				// ruby-position counts: an annotation's own value is ignored
				// (observed in browsers).
				if a.Style.RubyUnder {
					unders = append([]*Box{l.list[i]}, unders...)
				} else {
					overs = append(overs, l.list[i])
				}
			}
			parts := append(append(overs, base), unders...)
			cols = append(cols, makeCol(parts...))
		}
		for _, l := range levels {
			if !l.span || len(cols) == 0 {
				continue
			}
			inner := &Box{Kind: BoxBlock, Atomic: true, Anonymous: true, Style: anonStyle(a.Style, DisplayRuby), Parent: nil, built: true}
			inner.Children = cols
			for _, k := range cols {
				k.Parent = inner
			}
			base := &Box{Kind: BoxBlock, Anonymous: true, Style: anonStyle(a.Style, DisplayBlock), Children: []*Box{inner}, built: true}
			inner.Parent = base
			align(base)
			parts := []*Box{base}
			if a.Style.RubyUnder {
				parts = append(parts, l.list...)
			} else {
				parts = append(append([]*Box(nil), l.list...), base)
			}
			cols = []*Box{makeCol(parts...)}
		}
		out = append(out, cols...)
	}
	for _, k := range kids {
		switch {
		case k.OutOfFlow:
			floats = append(floats, k)
		case isRT(k):
			li := -1
			for j := range levels {
				if levels[j].lvl == k.rtLevel {
					li = j
				}
			}
			if li < 0 {
				// Levels keep the order of the text containers.
				levels = append(levels, level{lvl: k.rtLevel, span: k.Style.rubySpan})
				li = len(levels) - 1
				for li > 0 && levels[li-1].lvl > levels[li].lvl {
					levels[li-1], levels[li] = levels[li], levels[li-1]
					li--
				}
			}
			levels[li].list = append(levels[li].list, k)
		default:
			if len(levels) > 0 {
				flush()
			}
			bases = append(bases, k)
		}
	}
	flush()
	return out
}

// emptyRubyBase makes the base of a column whose annotation has none: a line
// holding only a zero-width space, so the column has the height and baseline
// a base would give it.
func emptyRubyBase(a *Box) *Box {
	b := &Box{Kind: BoxBlock, Anonymous: true, Style: anonStyle(a.Style, DisplayBlock), built: true}
	t := &Box{Kind: BoxText, Style: anonStyle(a.Style, DisplayInline), Text: "\u200b", Parent: b}
	b.Children = []*Box{t}
	return b
}

func sameNodeIDs(a, b []NodeID) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// sameText reports whether two box texts are equal and not empty.
func sameText(a, b string) bool { return a != "" && a == b }

// boxText returns the text content of a ruby base or annotation, before any
// white space collapsing or text transformation, in at most a bounded number
// of nodes (CSS Ruby 1 section 2.4: the comparison for auto-hiding reads the
// textContent of the boxes).
func (p *Page) boxText(b *Box) string {
	t := p.tree
	var sb []byte
	budget := 256
	if b.Node != NoNode && !b.Anonymous {
		var walk func(id NodeID)
		walk = func(id NodeID) {
			for c := t.nodes[id].first; c != NoNode && budget > 0; c = t.nodes[c].next {
				budget--
				if t.nodes[c].kind == NodeText {
					sb = append(sb, t.nodes[c].text...)
				} else if t.nodes[c].kind == NodeElement && budget > 0 {
					walk(c)
				}
			}
		}
		walk(b.Node)
		return string(sb)
	}
	var walk func(k *Box)
	walk = func(k *Box) {
		for _, c := range k.Children {
			budget--
			if budget <= 0 {
				return
			}
			if c.Kind == BoxText {
				sb = append(sb, c.Text...)
			} else {
				walk(c)
			}
		}
	}
	walk(b)
	return string(sb)
}

// appendOutOfFlow adds the out-of-flow boxes among kids, and among the kids of
// the anonymous and inline boxes around them, to dst.
func appendOutOfFlow(dst, kids []*Box, depth int) []*Box {
	for _, k := range kids {
		if k.OutOfFlow {
			dst = append(dst, k)
		} else if depth < 8 && (k.Kind == BoxInline || k.Anonymous) {
			dst = appendOutOfFlow(dst, k.Children, depth+1)
		}
	}
	return dst
}
