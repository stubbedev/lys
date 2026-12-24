package onerender

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
	"github.com/stubbedev/lys/lib/third_party/onehtml/css"
)

// Keeping the styled tree in step with a document. A load builds every node;
// an update follows a change set and touches only what the edit reached:
// structure and text where the change set says, attributes of the elements it
// names, and the styles of the elements whose computed style the cascade
// handed out anew.

// LoadDocument builds the styled tree from a parsed document: it computes
// the cascade under the page's viewport and media preferences and copies
// each element's computed style into a typed [Style]. Loading replaces the
// tree; use [Page.Update] to follow an edited document.
//
// The base address, the resolver, the media preferences (Print, DarkScheme,
// ReducedMotion) and the viewport come from the page's [Options]; do not
// repeat them as style options. opts is for the few cascade settings Options
// cannot express, and the later of two settings of one kind wins. The
// resolver is asked for each address once per loaded document, absolute
// against [Options.BaseURL]; its answer, including "not supplied", is kept
// until the next load.
//
// A page that a [Builder] drives returns [ErrOwned].
func (p *Page) LoadDocument(doc *onehtml.Document, opts ...onehtml.StyleOption) error {
	if p.owned {
		return ErrOwned
	}
	return p.loadDocument(doc, opts...)
}

func (p *Page) loadDocument(doc *onehtml.Document, opts ...onehtml.StyleOption) error {
	if doc == nil {
		return ErrNoRoot
	}
	oldForms, oldDOM, oldDoc := p.forms, p.nodeDOM, p.doc
	p.tree = newTree(p.limits, p.note)
	p.tree.hostPictures = p.opts.Pictures != nil
	p.scrollGroups = nil
	// The tree holds about a node per DOM node; making room once avoids
	// copying the arrays while they double.
	p.tree.nodes = slices.Grow(p.tree.nodes, min(doc.Len(), p.tree.lim.MaxTreeNodes))
	p.rootBox, p.boxOf, p.rebuilds = nil, nil, nil
	p.anim = nil
	p.doc = doc
	p.exch = docUsesExCh(doc)
	p.quirks = doc.QuirksMode() == onehtml.Quirks
	p.lineQuirk = doc.QuirksMode() != onehtml.NoQuirks
	p.vpUse = docViewportUse(doc)
	p.vpStale, p.cascadeW, p.cascadeH = false, p.opts.Width, p.opts.Height
	p.invDep = len(opts) > 0 || docMayInvalidate(doc)
	p.dropDep = docDropsMath(doc)
	p.dropRules = collectDroppedClips(doc)
	p.anchorDep = docUsesAnchor(doc)
	p.pseudoRules = docHasPseudoRules(doc) || doc.HasShadowRoots()
	p.fetched, p.fetchedBytes = nil, 0
	p.styleOpts = nil
	if p.opts.NoUserAgentStyles {
		p.styleOpts = append(p.styleOpts, onehtml.WithUserAgentStylesheet(false))
		if p.opts.keepFormLook {
			// Without the user-agent sheet appearance computes to none for
			// every element; a control keeps its native look unless the
			// author says otherwise.
			p.styleOpts = append(p.styleOpts, onehtml.WithUserStylesheet(formSheet), onehtml.WithUserStylesheet(`input, textarea, select, button, progress, meter { appearance: auto }`))
		}
	} else {
		p.styleOpts = append(p.styleOpts, onehtml.WithUserStylesheet(formSheet))
	}
	if p.opts.BaseURL != "" {
		p.styleOpts = append(p.styleOpts, onehtml.WithBaseURL(p.opts.BaseURL))
	}
	if p.opts.Resources != nil {
		p.styleOpts = append(p.styleOpts, onehtml.WithStylesheetResolver(p.fetch))
	}
	if css := registeredInitials(doc); css != "" {
		p.styleOpts = append(p.styleOpts, onehtml.WithUserStylesheet(css))
	}
	p.styleOpts = append(p.styleOpts, onehtml.WithFontMetrics(p.fontMetrics))
	p.userFrom = len(p.styleOpts)
	now := p.Time() // the host clock outlives a document
	p.forms = nil
	p.in().now = now
	p.styleOpts = append(p.styleOpts, opts...)
	so := append([]onehtml.StyleOption{onehtml.WithStyleContext(p.styleContext())}, p.styleOpts...)
	p.styles = doc.Style(so...)
	p.domNode = make([]NodeID, doc.Len()+1)
	p.nodeDOM = make([]int32, 1, doc.Len()+1)
	p.nodeDOM[0] = -1
	p.csOf = make([]*onehtml.ComputedStyle, doc.Len()+1)
	p.clsOf = make([]uint32, doc.Len()+1)
	p.finOf, p.finals = make([]uint32, doc.Len()+1), nil
	root := doc.DocumentElement()
	if !root.Valid() {
		return ErrNoRoot
	}
	p.collectFontFaces()
	p.syncNodes(root)
	p.tree.SetRoot(p.domNode[root.Index()])
	if oldDoc == doc {
		p.carryForms(oldForms, oldDOM)
	}
	p.laidOut = false
	return nil
}

// SetViewport changes the viewport. A document loaded from HTML is cascaded
// again under the new size where a style reads it (see [Page.ViewportState]),
// so viewport units and media queries follow it; only elements whose computed
// style differs are restyled and laid out again.
func (p *Page) SetViewport(w, h float64) {
	if math.IsNaN(w) || math.IsNaN(h) || w <= 0 || h <= 0 {
		return
	}
	if p.paged == nil && p.mediaVP != nil {
		// The media size a pagination left behind (so that pages painted
		// afterwards keep the styles they were laid out with) gives way to
		// the viewport again.
		p.mediaVP, p.vpStale, p.freshEngine = nil, true, true
	}
	w, h = clampViewport(w, p.opts.Width), clampViewport(h, p.opts.Height)
	if w == p.opts.Width && h == p.opts.Height {
		return
	}
	p.opts.Width, p.opts.Height = w, h
	if p.styles != nil && p.doc != nil {
		if p.vpUse.any() && !p.cascadeHolds() {
			p.applyViewport()
		} else {
			// Nothing the document reads of the viewport size differs, so the
			// cascade would give the same styles; it is brought up to date when
			// something does, or an edit makes the document depend on more.
			p.vpStale = true
		}
	}
	if p.rootBox != nil {
		p.rootBox.markDirty()
		if p.islandVP {
			p.markViewportIslands()
		}
	}
	p.tree.dirty = true
}

// markViewportIslands marks the boxes whose writing mode differs in flow from
// their container's. Their intrinsic widths, and the room they get along the
// container's block axis when its height is not known, come from the initial
// containing block (CSS Writing Modes 4 section 7.3), which a resize changes;
// marking them reaches the intrinsic sizes of the boxes above.
func (p *Page) markViewportIslands() {
	stack := []*Box{p.rootBox}
	for len(stack) > 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if b.Parent != nil && b.Style != nil && b.Parent.Style != nil && b.Style.WritingMode.flow() != b.Parent.Style.WritingMode.flow() {
			b.markDirty()
		}
		stack = append(stack, b.Children...)
	}
}

// styleOf returns the typed style of element n, whose styled parent is
// parent, from its computed style cs.
func (p *Page) styleOf(n onehtml.Node, cs *onehtml.ComputedStyle, parent NodeID) *Style {
	if p.invDep {
		p.noteInvalidDeclarations(n, cs)
	}
	idx := n.Index()
	cid, tmpl, own := p.classOf(n, cs)
	share := own == nil && len(p.fontScopes) == 0 && p.finalKey(n, cid, parent)
	if share {
		if f, ok := p.finals[string(p.keyBuf)]; ok {
			p.setFinal(idx, f.id)
			if styleClassVerify {
				if full := p.styleFrom(n, cs, parent, cs2copy(tmpl)); styleClassSame != nil && !styleClassSame(full, f.st) {
					panic("shared final style differs from a full computation: " + n.Name())
				}
			}
			return f.st
		}
	}
	st := own
	if st == nil {
		st = cs2copy(tmpl)
	}
	st = p.styleFrom(n, cs, parent, st)
	fid := p.nextFinal()
	if share && len(p.finals) < styleClassMax {
		if p.finals == nil {
			p.finals = map[string]finalStyle{}
		}
		p.finals[string(p.keyBuf)] = finalStyle{fid, st}
	}
	p.setFinal(idx, fid)
	return st
}

func cs2copy(t *Style) *Style {
	st := new(Style)
	*st = *t
	return st
}

// styleFrom applies the adjustments that follow the class template to st.
func (p *Page) styleFrom(n onehtml.Node, cs *onehtml.ComputedStyle, parent NodeID, st *Style) *Style {
	realParent := p.parentStyle(parent)
	// Inherited lengths are read unzoomed; the effective zoom applies at the end.
	ps := realParent.unzoomed()
	if a, ok := n.Attribute("lang"); ok {
		st.Lang = trimSpace(a.Value())
	} else if ps != nil {
		st.Lang = ps.Lang
	}
	if src, ok := cs.Source("text-autospace"); ok && !src.Initial && !src.Inherited {
		st.TextAutospace = parseTextAutospace(cs.Get("text-autospace"))
	} else if ps != nil {
		st.TextAutospace = ps.TextAutospace
	}
	if n.Name() == "br" && st.Clear == ClearNone {
		// HTML Standard, Rendering, flow content: the clear attribute of br
		// maps to the clear property.
		if a, ok := n.Attribute("clear"); ok {
			switch asciiLower(trimSpace(a.Value())) {
			case "left":
				st.Clear = ClearLeft
			case "right":
				st.Clear = ClearRight
			case "all", "both":
				st.Clear = ClearBoth
			}
		}
	}
	if n.Name() == "svg" {
		// The user agent hides the overflow of a nested svg; an author rule
		// that leaves an axis visible lets the drawing spill along it (SVG 2
		// section 8.8.2). The painter clips the other axis.
		sx, okx := cs.Source("overflow-x")
		sy, oky := cs.Source("overflow-y")
		declared := okx && !sx.Initial || oky && !sy.Initial
		if declared && (st.OverflowX == OverflowVisible || st.OverflowY == OverflowVisible) {
			st.SVGOverflowShown = true
		}
	}
	switch n.Name() {
	case "img", "embed", "object", "video":
		sx, okx := cs.Source("overflow-x")
		sy, oky := cs.Source("overflow-y")
		if okx && !sx.Initial && oky && !sy.Initial && st.OverflowX == OverflowVisible && st.OverflowY == OverflowVisible {
			st.SVGOverflowShown = true
		}
	}
	st.Emph = emphasisOf(cs, ps, st.WritingMode.Vertical())
	st.Emph.resolveAuto(st.Lang)
	if st.Display == DisplayRubyText {
		// rt { text-emphasis: none } (CSS Text Decoration 3 section 3.2).
		st.Emph = EmphasisSpec{}
	}
	if st.WritingMode.Vertical() {
		// With vertical lines the marks go to the side that left or right
		// names (right by default), whichever of over and under is written
		// (CSS Text Decoration 4 section 3.2; observed in browsers). The
		// layout's over side is the right one, except in sideways-lr where
		// the line's over side is the left.
		st.Emph.Under = st.Emph.Left
		if st.WritingMode == WritingModeSidewaysLr {
			st.Emph.Under = !st.Emph.Left
		}
	}
	fixLineHeightNumber(st, cs, ps, p.styles, n)
	if p.dropDep {
		fixMathFontSize(st, cs, ps, p.styles, n, true)
	}
	fixMonospaceSize(st, cs, ps, p.styles, n)
	if p.dropDep {
		fixMathFontSize(st, cs, ps, p.styles, n, false)
		old := st.FontSize
		fixMathDepth(st, ps, p.styles, n)
		if st.FontSize != old {
			reSizeDependents(st, cs, p.styles, n, old)
		}
	}
	fixDeclared(st, cs, ps, p.styles, n, p.fonts, p.exch, p.opts.DevicePixelRatio, p.opts.Width, p.opts.Height, p.dropDep, p.dropRules)
	if p.dropDep {
		fixDroppedSpacing(st, cs, p.styles, n)
	}
	if p.anchorDep {
		p.fixAnchor(st, cs, n)
	}
	fixGapDecorations(st, cs, p.opts.DevicePixelRatio)
	fixFlexBasis(st, cs, p.opts.Width, p.opts.Height)
	applyHints(st, n, p.styles, p.opts.DevicePixelRatio)
	if n.Name() == "html" {
		metaColorScheme(st, n)
	}
	applyNative(st, cs, n, p.styles)
	st.nat.css = st.nat.css || p.opts.HostControls && isFormControlName(n.Name())
	applyBase(st, ps, n, p.styles)
	applyOutlineAccent(st, cs, n, p.styles)
	fixRubyDisplay(st, ps, n, p.styles)
	if st.Display == DisplayRubyText && (ps == nil || ps.Display != DisplayRuby && ps.Display != DisplayRubyTextContainer && ps.Display != DisplayRubyBaseContainer) {
		// An annotation outside a ruby container, in an rtc for one, is
		// ordinary inline text (observed in browsers).
		st.Display = DisplayInline
	}
	if st.Display == DisplayRubyText && ps != nil {
		// A ruby annotation is set at half the size of its base and centred
		// over it (CSS Ruby 1 section 3.1; browsers' default sheets).
		if !authorSets(p.styles, n, propIs("font-size")) {
			old := st.FontSize
			st.FontSize = ps.FontSize / 2
			// A numeric line-height follows the annotation's own size.
			reSizeDependents(st, cs, p.styles, n, old)
		}
		if !authorSets(p.styles, n, propIs("text-align")) {
			st.TextAlign = TextAlignCenter
			if st.RubyStart {
				st.TextAlign = TextAlignStart
			}
			if st.RubyBetween {
				st.TextAlign, st.TextAlignLast = TextAlignJustify, TextAlignJustify
			}
		}
		if !authorSets(p.styles, n, propIs("line-height")) {
			// Browsers' default sheets give annotations line-height:
			// normal whatever the base's line height is.
			st.LineHeightNormal, st.LineHeightNumber, st.LineHeight = true, 0, 0
		}
	}
	if st.TabSizeIsLength && ps != nil && !authorSets(p.styles, n, propIs("tab-size")) {
		// A tab-size length computes to an absolute length where it is
		// declared and inherits as that length, not as the em it was written
		// in (CSS Text 3 section 4.2).
		st.TabSize, st.TabSizeIsLength = ps.TabSize, ps.TabSizeIsLength
	}
	fixWebkitAlign(st, cs, ps, p.styles, n)
	if st.TextAlign == TextAlignMatchParent {
		// match-parent is the parent's alignment; start and end are resolved
		// against the parent's direction, so they swap when this element's
		// direction differs (CSS Text 3 section 7.1). Resolving it here makes
		// the child restyle when the parent's alignment changes.
		st.TextAlign = TextAlignStart
		if ps != nil && ps.TextAlign != TextAlignAuto {
			st.TextAlign = ps.TextAlign
			// An inherited match-parent is the parent's computed value as it
			// stands (a logical start or end); only a declaration swaps.
			if ps.Direction != st.Direction && authorSets(p.styles, n, propIs("text-align")) {
				switch st.TextAlign {
				case TextAlignStart:
					st.TextAlign = TextAlignEnd
				case TextAlignEnd:
					st.TextAlign = TextAlignStart
				}
			}
		}
	}
	p.attachFirstStyles(st, n)
	pz := realParent.effZoom()
	if realParent == nil && p.baseZoom > 0 {
		// The root of a nested document inherits the zoom of the element that
		// embeds it (CSS Viewport zoom: the effective zoom of a frame's content).
		pz = p.baseZoom
	}
	z := float64(zoomOf(cs.Get("zoom")) * pz)
	applyZoom(st, z, p.opts.DevicePixelRatio)
	if st.firstLine != nil {
		applyZoom(st.firstLine, z, p.opts.DevicePixelRatio)
	}
	if st.firstLetter != nil {
		applyZoom(st.firstLetter, z, p.opts.DevicePixelRatio)
	}
	p.attachFirstLineAlt(st, n, cs, z)
	if p.opts.NoUserAgentStyles && n.Is("head") {
		// The document head makes no box even without the user-agent sheet
		// (HTML Standard section 15.3.1, hidden elements).
		st.Display = DisplayNone
	}
	applyContentGradient(st, p.opts.DevicePixelRatio)
	p.scopeFontFamilies(st, n)
	return st
}

// syncElementStyle gives the styled element id of DOM element n the style the
// cascade computed, unless the cascade's style is the one already applied.
func (p *Page) syncElementStyle(id NodeID, n onehtml.Node, parent NodeID) {
	cs := p.styles.ComputedStyle(n)
	if cs == nil {
		return
	}
	idx := n.Index()
	if prev := p.csOf[idx]; prev != nil && *prev == *cs {
		return
	}
	p.csOf[idx] = cs
	p.setElementStyle(id, p.styleOf(n, cs, parent), n)
}

// setElementStyle gives element id its new style and brings its generated
// pseudo-elements in line with it.
func (p *Page) setElementStyle(id NodeID, st *Style, n onehtml.Node) {
	t := p.tree
	if old := t.nodes[id].style; old != nil && old.Display != DisplayNone && st.Display == DisplayNone {
		// What a subtree generated while it showed does not exist once it has
		// no boxes, as in a first layout.
		p.clearGenerated(id)
	}
	old := t.nodes[id].style
	if !p.restyleInPaint(id, st) {
		t.SetStyle(id, st)
	}
	if st.Contain&containQuery != 0 {
		p.cqSeen = true
	}
	if cs := p.styles.ComputedStyle(n); cs != nil {
		p.animStyle(id, n, cs, st, old)
	}
	p.syncPseudos(id, n)
}

// syncNodes copies the DOM subtree at root into the styled tree, creating
// nodes for new DOM nodes and bringing existing ones in line. It walks with an
// explicit stack.
func (p *Page) syncNodes(root onehtml.Node) {
	t := p.tree
	type frame struct {
		dom    onehtml.Node
		parent NodeID
	}
	stack := []frame{{root, NoNode}}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := f.dom
		idx := n.Index()
		p.growDOM(idx)
		id := p.domNode[idx]
		// A styled node counts only while it is still bound to this document
		// node: ids of removed nodes are reused for page-made nodes.
		isNew := id == NoNode || !t.valid(id) || t.nodes[id].domIndex != int32(idx)
		switch n.Kind() {
		case onehtml.ElementNode:
			if isNew {
				id = p.newStyledElement(n, f.parent)
			} else {
				p.syncElementStyle(id, n, f.parent)
			}
		case onehtml.TextNode:
			if isNew {
				id = t.newTxt(n.Data())
				p.bind(id, n)
			} else {
				t.SetText(id, n.Data())
			}
		case onehtml.DocumentNode:
			var kids []onehtml.Node
			for c := range n.Children() {
				kids = append(kids, c)
			}
			for i := len(kids) - 1; i >= 0; i-- {
				stack = append(stack, frame{kids[i], NoNode})
			}
			continue
		default:
			continue
		}
		if n.Kind() == onehtml.ElementNode {
			kids := p.styledKids(n)
			p.reconcileChildren(id, kids)
			for i := len(kids) - 1; i >= 0; i-- {
				stack = append(stack, frame{kids[i], id})
			}
		}
	}
}

// styledKids lists the children of an element that have styled nodes.
func (p *Page) styledKids(n onehtml.Node) []onehtml.Node {
	var kids []onehtml.Node
	// The flat tree (CSS Scoping 1, section 3.1): a host shows its shadow
	// tree instead of its light children, and a slot shows what it takes.
	for c := range n.FlatChildren() {
		if c.Kind() == onehtml.ElementNode || c.Kind() == onehtml.TextNode {
			kids = append(kids, c)
		}
	}
	return kids
}

func (p *Page) growDOM(idx int) {
	for len(p.domNode) <= idx {
		p.domNode = append(p.domNode, NoNode)
	}
	for len(p.csOf) <= idx {
		p.csOf = append(p.csOf, nil)
	}
}

// newStyledElement creates the styled node of a DOM element that has none.
func (p *Page) newStyledElement(n onehtml.Node, parent NodeID) NodeID {
	t := p.tree
	var st *Style
	idx := n.Index()
	p.growDOM(idx)
	if cs := p.styles.ComputedStyle(n); cs != nil {
		st = p.styleOf(n, cs, parent)
		p.csOf[idx] = cs
	} else {
		st = NewStyle()
	}
	if st.Contain&containQuery != 0 {
		p.cqSeen = true
	}
	id := t.newElem(asciiLower(n.Name()), st)
	t.nodes[id].attrs = domAttrs(n)
	p.bind(id, n)
	if cs := p.styles.ComputedStyle(n); cs != nil {
		p.animStyle(id, n, cs, st, nil)
	}
	p.syncPseudos(id, n)
	return id
}

func (p *Page) bind(id NodeID, n onehtml.Node) {
	idx := n.Index()
	p.growDOM(idx)
	p.domNode[idx] = id
	for len(p.nodeDOM) <= int(id) {
		p.nodeDOM = append(p.nodeDOM, -1)
	}
	p.nodeDOM[id] = int32(idx)
	p.tree.nodes[id].domIndex = int32(idx)
}

// reconcileChildren makes the children of styled element id match the DOM
// children kids, reusing styled nodes bound to the same DOM nodes and creating
// the ones that are new (without their own children). It returns the nodes it
// created. Only the children that differ are moved.
func (p *Page) reconcileChildren(id NodeID, kids []onehtml.Node) (created []onehtml.Node) {
	t := p.tree
	want := make([]NodeID, 0, len(kids))
	for _, k := range kids {
		idx := k.Index()
		p.growDOM(idx)
		cid := p.domNode[idx]
		if cid == NoNode || !t.valid(cid) || t.nodes[cid].domIndex != int32(idx) {
			if k.Kind() == onehtml.ElementNode {
				cid = p.newStyledElement(k, id)
			} else {
				cid = t.newTxt(k.Data())
				p.bind(cid, k)
			}
			created = append(created, k)
		}
		want = append(want, cid)
	}
	want = p.withSynth(id, want)
	want = t.wantWithPseudos(id, want)
	cur := t.nodes[id].first
	for _, w := range want {
		if cur == w {
			cur = t.nodes[cur].next
			continue
		}
		t.InsertBefore(id, w, cur)
	}
	for cur != NoNode {
		nx := t.nodes[cur].next
		t.detach(cur)
		cur = nx
	}
	return created
}

// Update brings the styled tree to a new snapshot of the document after an
// edit: cs is the change set that produced newDoc from the loaded document.
// The cascade is brought up to date incrementally; then the styled tree
// follows the change set (children, text, attributes) and takes the new style
// of every element whose computed style changed, so [Page.Layout] relays out
// only what the edit reached. A change set that does not start at the loaded
// document loads newDoc afresh. The [Change] says what a host loop has to
// redo; it is [ChangeNone] when the edit did not reach anything that shows.
//
// A document that has shadow roots is loaded afresh instead, so styled node
// handles do not survive an edit of it.
//
// A page that a [Builder] drives returns [ErrOwned].
func (p *Page) Update(newDoc *onehtml.Document, cs *onehtml.ChangeSet) (Change, error) {
	if p.owned {
		return ChangeNone, ErrOwned
	}
	m := p.markFrame()
	err := p.update(newDoc, cs)
	return p.changeSince(m), err
}

func (p *Page) update(newDoc *onehtml.Document, cs *onehtml.ChangeSet) error {
	if p.doc == nil || p.styles == nil || cs == nil {
		return p.loadDocument(newDoc, p.userOpts()...)
	}
	if cs.Empty() && cs.New == p.doc {
		return nil
	}
	// A document with shadow roots is loaded afresh: the flat tree (slot
	// assignment, a host's shadow children) can change with any edit under a
	// host, and the change set does not name those moves.
	if newDoc.HasShadowRoots() || p.doc.HasShadowRoots() {
		return p.loadDocument(newDoc, p.userOpts()...)
	}
	ns, err := p.styles.Restyle(cs)
	if err != nil {
		return p.loadDocument(newDoc, p.userOpts()...)
	}
	root := newDoc.DocumentElement()
	if !root.Valid() {
		return ErrNoRoot
	}
	if !p.opts.NoMotion {
		ae := p.animEng()
		ae.prevStyles, ae.prevDoc = p.styles, p.doc
	}
	p.doc, p.styles = newDoc, ns
	p.finals = nil // final styles were adjusted under the old cascade
	fontsChanged := false
	if cs.Impact()&onehtml.ImpactStyleSheets != 0 {
		fontsChanged = p.refreshFontFaces()
	}
	if fontsChanged {
		// The cascade measured ex, ch, cap and ic in the old faces.
		p.styles = p.styles.WithContext(p.styleContext(), p.styleOpts...)
	}
	force := p.noteExCh(cs) || fontsChanged
	p.noteInvalidDep(cs)
	p.noteDropDep(cs)
	if p.noteViewportDep(cs) && p.vpStale && !p.cascadeHolds() {
		p.applyViewport()
	}
	// Existing elements first, so that elements the edit adds find their
	// parents already carrying the new style.
	if cs.Impact()&onehtml.ImpactStyleSheets != 0 {
		p.pseudoRules = docHasPseudoRules(p.doc) || p.doc.HasShadowRoots()
	}
	extra := p.hintTargets(cs)
	if p.pseudoRules && pseudoAffecting(cs) {
		// A rule for a pseudo-element matches through the same context as the
		// element's own, but the cascade reports only changes of the element's
		// style, so every element is asked again.
		extra = map[int]bool{}
		for idx := 1; idx < len(p.domNode); idx++ {
			extra[idx] = true
		}
	}
	p.restyleChanged(force, extra)
	p.applyChanges(cs)
	if rid := p.domNode[root.Index()]; p.tree.root != rid {
		p.tree.SetRoot(rid)
	}
	if p.anim != nil {
		p.anim.prevStyles, p.anim.prevDoc = nil, nil
	}
	p.animAdvance()
	return nil
}

// restyleForViewport brings the cascade to the current viewport size when
// SetViewport has not already (its cascade was put off). A document that
// nothing in reads the viewport has nothing to do.
func (p *Page) restyleForViewport() {
	if p.doc != nil && p.styles != nil && p.vpUse.any() && p.vpStale {
		p.applyViewport()
	}
}

// userOpts returns the style options the caller gave to LoadDocument.
func (p *Page) userOpts() []onehtml.StyleOption { return p.styleOpts[p.userFrom:] }

// noteExCh turns on the lookup of declared text for ex and ch units when an
// edit introduces them, and reports whether it did: every style then has to be
// computed again, because lengths written in those units resolve differently.
func (p *Page) noteExCh(cs *onehtml.ChangeSet) bool {
	if p.exch {
		return false
	}
	for _, ch := range cs.Changes {
		if ch.Kind&onehtml.ChangeAttributes != 0 {
			for _, a := range ch.Attrs {
				if a.HasNew && a.Name == "style" && needsDeclaredText(a.New) {
					p.exch = true
				}
			}
		}
		if ch.Kind&onehtml.ChangeText != 0 {
			if par := ch.Node.Parent(); par.Valid() && par.Is("style") && needsDeclaredText(ch.Node.Data()) {
				p.exch = true
			}
		}
		if ch.Kind&onehtml.ChangeAdded != 0 && ch.Node.Kind() == onehtml.ElementNode && subtreeUsesExCh(ch.Node) {
			p.exch = true
		}
	}
	return p.exch
}

func subtreeUsesExCh(n onehtml.Node) bool {
	for d := range n.Descendants() {
		switch {
		case d.Kind() == onehtml.ElementNode:
			if a, ok := d.Attribute("style"); ok && needsDeclaredText(a.Value()) {
				return true
			}
		case d.Kind() == onehtml.TextNode && d.Parent().Is("style") && needsDeclaredText(d.Data()):
			return true
		}
	}
	if a, ok := n.Attribute("style"); ok && needsDeclaredText(a.Value()) {
		return true
	}
	return false
}

// attrsQuiet are attributes no layout code reads; changing one does not mark
// the element dirty.
func attrQuiet(name string) bool {
	switch name {
	case "class", "id", "style", "title":
		return true
	}
	return false
}

// attrQuiet reports whether a change of the attribute needs no relayout. A
// document with generated content reads attributes through attr(), so for it
// every change counts.
func (p *Page) attrQuiet(name string) bool { return !p.pseudoRules && attrQuiet(name) }

// applyChanges follows the structure, text and attribute entries of a change
// set in the styled tree.
func (p *Page) applyChanges(cs *onehtml.ChangeSet) {
	t := p.tree
	var parents []int
	var removed []int
	for _, ch := range cs.Changes {
		if ch.InTemplate() {
			continue
		}
		n := ch.Node
		idx := n.Index()
		if ch.Kind&onehtml.ChangeRemoved != 0 {
			removed = append(removed, idx)
			continue
		}
		if ch.Kind&(onehtml.ChangeAdded|onehtml.ChangeMoved) != 0 {
			if par := n.Parent(); par.Valid() && par.Kind() == onehtml.ElementNode {
				parents = append(parents, par.Index())
			}
		}
		switch n.Kind() {
		case onehtml.ElementNode:
			if ch.Kind&onehtml.ChangeChildren != 0 {
				parents = append(parents, idx)
			}
			if ch.Kind&onehtml.ChangeAttributes != 0 {
				p.syncAttrs(n, ch)
			}
			if ch.Kind&onehtml.ChangeChildren != 0 && n.Is("textarea") {
				p.syncTextareaDefault(n)
			}
		case onehtml.TextNode:
			if par := n.Parent(); par.Valid() && par.Is("textarea") {
				p.syncTextareaDefault(par)
			}
			if ch.Kind&onehtml.ChangeText != 0 && idx < len(p.domNode) {
				if id := p.domNode[idx]; id != NoNode && t.valid(id) {
					t.SetText(id, n.Data())
				}
			}
		}
	}
	slices.Sort(parents)
	parents = slices.Compact(parents)
	for _, pi := range parents {
		if pi >= len(p.domNode) {
			continue
		}
		id := p.domNode[pi]
		if id == NoNode || !t.valid(id) || p.nodeDOM[id] < 0 {
			continue // inside a subtree that is new: its own walk builds it
		}
		pn := p.doc.NodeAt(pi)
		for _, k := range p.reconcileChildren(id, p.styledKids(pn)) {
			if k.Kind() == onehtml.ElementNode {
				p.syncNodes(k)
			}
		}
	}
	for _, idx := range removed {
		if idx < len(p.domNode) {
			if id := p.domNode[idx]; id != NoNode && t.valid(id) && t.nodes[id].parent == NoNode && id != t.root {
				p.freeStyled(id)
			}
		}
	}
}

// syncAttrs copies the attribute changes of an element to its styled node.
func (p *Page) syncAttrs(n onehtml.Node, ch onehtml.Change) {
	idx := n.Index()
	if idx >= len(p.domNode) {
		return
	}
	id := p.domNode[idx]
	if id == NoNode || !p.tree.valid(id) {
		return
	}
	for _, a := range ch.Attrs {
		if a.Namespace != onehtml.NoNamespace {
			continue
		}
		switch {
		case a.HasNew:
			p.tree.setAttr(id, a.Name, a.New, p.attrQuiet(a.Name))
		default:
			p.tree.removeAttr(id, a.Name, p.attrQuiet(a.Name))
		}
	}
}

// syncTextareaDefault copies the text of a textarea element to the hidden
// attribute that holds its default value (see domAttrs).
func (p *Page) syncTextareaDefault(n onehtml.Node) {
	if idx := n.Index(); idx < len(p.domNode) {
		if id := p.domNode[idx]; id != NoNode && p.tree.valid(id) {
			p.tree.setAttr(id, "\x00default", n.TextContent(), false)
		}
	}
}

// freeStyled releases a detached styled subtree and forgets its bindings.
func (p *Page) freeStyled(id NodeID) {
	t := p.tree
	stack := []NodeID{id}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for c := t.nodes[n].first; c != NoNode; c = t.nodes[c].next {
			stack = append(stack, c)
		}
		if di := t.nodes[n].domIndex; di >= 0 && int(di) < len(p.domNode) && p.domNode[di] == n {
			p.domNode[di] = NoNode
			p.csOf[di] = nil
		}
		if int(n) < len(p.nodeDOM) {
			p.nodeDOM[n] = -1
		}
		if p.forms != nil {
			// Control state is keyed by node id, and ids are reused: a stale
			// entry would later free the new owner's children.
			delete(p.forms.ctls, n)
		}
		if int(n) < len(p.boxOf) {
			p.boxOf[n] = nil
		}
	}
	t.Free(id)
}

// restyleChanged compares the computed style of every styled element with the
// one last applied and gives the styled node the new typed style where they
// differ (or everywhere when force is set). The cascade keeps one style
// object for equal results, so the comparison is a pointer comparison and the
// work that follows is proportional to what the edit changed.
func (p *Page) restyleChanged(force bool, extra map[int]bool) {
	changed := p.restyled[:0]
	for idx := 1; idx < len(p.domNode); idx++ {
		changed = p.noteRestyle(changed, idx, force || extra[idx])
	}
	p.applyRestyle(changed)
}

func (p *Page) restyleTouched(touched []onehtml.Node, force bool) {
	changed := p.restyled[:0]
	for _, n := range touched {
		changed = p.noteRestyle(changed, n.Index(), force)
	}
	p.applyRestyle(changed)
}

type restyle struct {
	idx   int
	depth int
	cs    *onehtml.ComputedStyle
}

func (p *Page) noteRestyle(changed []restyle, idx int, force bool) []restyle {
	t := p.tree
	if idx >= len(p.domNode) {
		return changed
	}
	id := p.domNode[idx]
	if id == NoNode || !t.valid(id) || t.nodes[id].kind != NodeElement {
		return changed
	}
	n := p.doc.NodeAt(idx)
	cs := p.styles.ComputedStyle(n)
	if cs == nil {
		return changed
	}
	if prev := p.csOf[idx]; !force && prev != nil && *prev == *cs {
		return changed
	}
	// Depth and parent are the document's: a moved element's styled parent
	// is still the old one until the children are reconciled, and its
	// inherited properties come from the new parent.
	d := 0
	for a := n.Parent(); a.Valid() && d < 100000; a = a.Parent() {
		d++
	}
	return append(changed, restyle{idx, d, cs})
}

func (p *Page) applyRestyle(changed []restyle) {
	t := p.tree
	// Parents first: a child's typed style reads its parent's.
	slices.SortStableFunc(changed, func(a, b restyle) int { return a.depth - b.depth })
	var deferred map[int]bool
	for _, c := range changed {
		id := p.domNode[c.idx]
		n := p.doc.NodeAt(c.idx)
		parent := t.nodes[id].parent
		if pn := n.Parent(); pn.Valid() && pn.Kind() == onehtml.ElementNode {
			pid := NoNode
			if pn.Index() < len(p.domNode) {
				pid = p.domNode[pn.Index()]
			}
			if pid == NoNode || !t.valid(pid) || deferred[pn.Index()] {
				// The new parent has no styled node yet, so the style the
				// element inherits is not known; the walk over the new
				// subtree that creates the parent styles this element too.
				if deferred == nil {
					deferred = map[int]bool{}
				}
				deferred[c.idx] = true
				continue
			}
			parent = pid
		}
		p.csOf[c.idx] = c.cs
		p.setElementStyle(id, p.styleOf(n, c.cs, parent), n)
	}
	clear(changed)
	p.restyled = changed[:0]
}

// hintTargets lists the elements whose typed style can change without their
// computed style changing: presentational attributes (for example cellpadding
// on a table) are read from the element, and for a table from its cells too.
func (p *Page) hintTargets(cs *onehtml.ChangeSet) map[int]bool {
	var out map[int]bool
	for _, ch := range cs.Changes {
		if ch.Kind&onehtml.ChangeAttributes == 0 || ch.Node.Kind() != onehtml.ElementNode {
			continue
		}
		quiet, lang := true, false
		for _, a := range ch.Attrs {
			if !attrQuiet(a.Name) {
				quiet = false
			}
			lang = lang || a.Name == "lang"
		}
		if quiet {
			continue
		}
		if out == nil {
			out = map[int]bool{}
		}
		out[ch.Node.Index()] = true
		// The language is inherited, so every element below follows it.
		if lang || ch.Node.Is("table") {
			for d := range ch.Node.Descendants() {
				if d.Kind() == onehtml.ElementNode {
					out[d.Index()] = true
				}
			}
		}
	}
	return out
}

// refreshFontFaces reads the document's @font-face rules again after the
// style sheets or the media environment changed. When the set of faces is
// different, every box is laid out again, because any text may change.
func (p *Page) refreshFontFaces() bool {
	old := p.fonts
	p.collectFontFaces()
	if p.fonts == old {
		return false
	}
	if p.rootBox == nil {
		return true
	}
	stack := []*Box{p.rootBox}
	for len(stack) > 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		b.dirty, b.sub = true, true
		b.intr.valid = false
		b.dropCaches()
		stack = append(stack, b.Children...)
	}
	p.tree.dirty = true
	return true
}

// viewportTargets lists the elements whose typed style reads the viewport
// outside the cascade: a flex-basis in viewport units is converted to px here.
func (p *Page) viewportTargets() map[int]bool {
	var out map[int]bool
	for idx := 1; idx < len(p.csOf); idx++ {
		if cs := p.csOf[idx]; cs != nil && strings.ContainsRune(cs.Get("flex-basis"), 'v') {
			if out == nil {
				out = map[int]bool{}
			}
			out[idx] = true
		}
	}
	return out
}

// applyViewport cascades the document again under the page's viewport.
func (p *Page) applyViewport() {
	p.vpStale, p.cascadeW, p.cascadeH = false, p.opts.Width, p.opts.Height
	p.finals = nil
	p.refreshFontFaces()
	if p.mediaVP != nil || p.freshEngine {
		p.freshEngine = false
		// With a media size of its own the cascade's engine would be reused as
		// long as that size stays put, keeping viewport units made for the
		// old viewport; build it again.
		opts := append(p.styleOpts[:len(p.styleOpts):len(p.styleOpts)], onehtml.WithStyleContext(p.styleContext()))
		p.styles = p.doc.Style(opts...)
	} else {
		p.styles = p.styles.WithContext(p.styleContext(), p.styleOpts...)
	}
	p.restyleChanged(false, p.viewportTargets())
}

// noteViewportDep records whether the edit makes the document depend on the
// viewport size, and reports whether the document does now.
func (p *Page) noteViewportDep(cs *onehtml.ChangeSet) bool {
	if p.vpUse.size {
		return true
	}
	if cs.Impact()&onehtml.ImpactStyleSheets != 0 {
		p.vpUse = docViewportUse(p.doc)
		return p.vpUse.any()
	}
	for _, ch := range cs.Changes {
		if ch.Kind&onehtml.ChangeAttributes != 0 {
			for _, a := range ch.Attrs {
				if a.HasNew && (a.Name == "style" && hasViewportUnit(a.New) || a.Name == "media") {
					p.vpUse.size = true
				}
			}
		}
		if ch.Kind&onehtml.ChangeAdded != 0 && ch.Node.Kind() == onehtml.ElementNode && subtreeViewportDependent(ch.Node) {
			p.vpUse.size = true
		}
	}
	return p.vpUse.any()
}

// viewportUse is what the styles of a document read of the viewport: its size
// itself, or only whether the conditions of some rules hold in it, each the
// chain of at-rules around them.
type viewportUse struct {
	size  bool
	media [][]string
}

// note adds what the at-rules around a rule, and the rule itself when it is
// one, read of the viewport.
func (u *viewportUse) note(rules []string) {
	var chain []string
	for _, a := range rules {
		if !strings.HasPrefix(a, "@") {
			continue // a style rule another is nested in
		}
		name, _, _ := strings.Cut(a, " ")
		switch name {
		case "@media", "@supports":
			chain = append(chain, a)
		case "@layer", "@font-face", "@keyframes", "@-webkit-keyframes", "@page", "@namespace", "@-ms-viewport":
		default:
			u.size = true
		}
	}
	reads := slices.ContainsFunc(chain, func(a string) bool { return strings.HasPrefix(a, "@media") })
	if reads && !slices.ContainsFunc(u.media, func(m []string) bool { return slices.Equal(m, chain) }) {
		u.media = append(u.media, chain)
	}
}

func (u *viewportUse) any() bool { return u.size || len(u.media) > 0 }

// ViewportState names what the styles of the loaded document read of a
// viewport of w by h: under two sizes of one state every element has the same
// computed style, so a change from one to the other only lays the page out.
func (p *Page) ViewportState(w, h float64) string {
	if p.vpUse.size {
		return strconv.FormatFloat(w, 'g', -1, 64) + "x" + strconv.FormatFloat(h, 'g', -1, 64)
	}
	return p.MediaState(w, h)
}

// MediaState names which of the document's rules under @media hold in a
// viewport of w by h.
func (p *Page) MediaState(w, h float64) string {
	env := p.mediaEnvironment(w, h)
	state := make([]byte, len(p.vpUse.media))
	for i, chain := range p.vpUse.media {
		state[i] = '0'
		if atRulesApply(chain, env) {
			state[i] = '1'
		}
	}
	return string(state)
}

// cascadeHolds reports whether the styles are those the page's own viewport
// gives, whatever size they were made for. Pages cut from the document have
// viewports of their own.
func (p *Page) cascadeHolds() bool {
	return p.paged == nil && p.mediaVP == nil && !p.freshEngine && p.ViewportState(p.opts.Width, p.opts.Height) == p.ViewportState(p.cascadeW, p.cascadeH)
}

func (p *Page) mediaEnvironment(w, h float64) css.Environment {
	env := css.Environment{Print: p.opts.Print, Width: w, Height: h, DevicePixelRatio: p.opts.DevicePixelRatio, ReducedMotion: p.opts.ReducedMotion}
	if p.opts.DarkScheme {
		env.ColorScheme = "dark"
	}
	return env
}

// docViewportUse finds what in the document can make a computed style depend
// on the size of the viewport: a media or container query, a viewport unit,
// or a linked sheet whose rules are not seen here.
func docViewportUse(doc *onehtml.Document) viewportUse {
	var use viewportUse
	for _, sh := range doc.Stylesheets() {
		for r := range sh.Rules() {
			use.note(append(slices.Clone(r.AtRules()), r.Selector()))
			for d := range r.Declarations() {
				use.size = use.size || hasViewportUnit(d.Value)
			}
		}
	}
	root := doc.DocumentElement()
	use.size = use.size || root.Valid() && subtreeViewportDependent(root)
	return use
}

func subtreeViewportDependent(root onehtml.Node) bool {
	check := func(n onehtml.Node) bool {
		if n.Kind() != onehtml.ElementNode {
			return false
		}
		if a, ok := n.Attribute("style"); ok && hasViewportUnit(a.Value()) {
			return true
		}
		if n.Is("link") || (n.Is("style") && hasAttr(n, "media")) {
			return true
		}
		return false
	}
	if check(root) {
		return true
	}
	for n := range scanNodes(root) {
		if check(n) {
			return true
		}
	}
	return false
}

// hasViewportUnit reports whether a declaration value writes a length in
// viewport units (vw, vh, vi, vb, vmin, vmax and their s, l and d variants).
func hasViewportUnit(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < '0' || c > '9' {
			continue
		}
		j := i
		for j < len(s) && (s[j] >= '0' && s[j] <= '9' || s[j] == '.') {
			j++
		}
		if j < len(s) && (s[j] == 's' || s[j] == 'l' || s[j] == 'd' || s[j] == 'S' || s[j] == 'L' || s[j] == 'D') {
			j++
		}
		if j+1 < len(s) && (s[j] == 'v' || s[j] == 'V') {
			switch s[j+1] | 0x20 {
			case 'w', 'h', 'i', 'b', 'm':
				return true
			}
		}
		i = j
	}
	return false
}

func hasAttr(n onehtml.Node, name string) bool {
	_, ok := n.Attribute(name)
	return ok
}

// pseudoAffecting reports whether an edit can change which pseudo-element
// rules match some element: anything but a change of text outside style
// sheets.
func pseudoAffecting(cs *onehtml.ChangeSet) bool {
	if cs.Impact()&onehtml.ImpactStyleSheets != 0 {
		return true
	}
	for _, ch := range cs.Changes {
		if ch.Kind&^onehtml.ChangeText != 0 {
			return true
		}
	}
	return false
}

// docHasPseudoRules reports whether any author rule styles a pseudo-element
// (::before, ::after, ::first-line and the like, in either colon syntax).
func docHasPseudoRules(doc *onehtml.Document) bool {
	for _, sh := range doc.Stylesheets() {
		for r := range sh.Rules() {
			sel := r.Selector()
			if strings.Contains(sel, "::") {
				return true
			}
			for i := 0; i < len(sel); i++ {
				if sel[i] != ':' {
					continue
				}
				rest := sel[i+1:]
				for _, k := range [...]string{"before", "after", "first-line", "first-letter", "marker"} {
					if len(rest) >= len(k) && asciiLower(rest[:len(k)]) == k {
						return true
					}
				}
			}
		}
	}
	return false
}

// noteInvalidDep records whether an edit can make a declaration invalid at
// computed-value time. Once a document can, it stays marked.
func (p *Page) noteInvalidDep(cs *onehtml.ChangeSet) {
	if p.invDep {
		return
	}
	if cs.Impact()&onehtml.ImpactStyleSheets != 0 {
		p.invDep = docMayInvalidate(p.doc)
		return
	}
	for _, ch := range cs.Changes {
		if ch.Kind&onehtml.ChangeAttributes != 0 {
			for _, a := range ch.Attrs {
				if a.HasNew && a.Name == "style" && mayHaveSubstitution(a.New) {
					p.invDep = true
				}
			}
		}
		if ch.Kind&onehtml.ChangeAdded != 0 && ch.Node.Kind() == onehtml.ElementNode && subtreeMayInvalidate(ch.Node) {
			p.invDep = true
		}
	}
}

// docMayInvalidate reports whether any declaration of the document could be
// invalid at computed-value time (CSS Custom Properties 1 section 3.1). That
// needs a var() or env() substitution or a registered custom property, so a
// document that writes neither has nothing to report and its elements skip
// the check. A linked sheet is not seen here, so a link counts as a yes.
func docMayInvalidate(doc *onehtml.Document) bool {
	for _, sh := range doc.Stylesheets() {
		for r := range sh.Rules() {
			if sel := r.Selector(); len(sel) > 0 && sel[0] == '@' && sel != "@font-face" && !hasPrefixFold(sel, "@media") && !hasPrefixFold(sel, "@supports") {
				return true
			}
			for d := range r.Declarations() {
				if mayHaveSubstitution(d.Value) {
					return true
				}
			}
		}
	}
	root := doc.DocumentElement()
	if !root.Valid() {
		return false
	}
	return subtreeMayInvalidate(root)
}

func subtreeMayInvalidate(root onehtml.Node) bool {
	check := func(n onehtml.Node) bool {
		if n.Kind() != onehtml.ElementNode {
			return false
		}
		if a, ok := n.Attribute("style"); ok && mayHaveSubstitution(a.Value()) {
			return true
		}
		return n.Is("link")
	}
	if check(root) {
		return true
	}
	for n := range scanNodes(root) {
		if check(n) {
			return true
		}
	}
	return false
}

// mayHaveSubstitution reports whether s contains "var(" or "env(" in any
// letter case.
func mayHaveSubstitution(s string) bool {
	for i := 3; i < len(s); i++ {
		if s[i] != '(' {
			continue
		}
		a, b, c := s[i-3]|0x20, s[i-2]|0x20, s[i-1]|0x20
		if a == 'v' && b == 'a' && c == 'r' || a == 'e' && b == 'n' && c == 'v' {
			return true
		}
	}
	return false
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && asciiLower(s[:len(prefix)]) == prefix
}
