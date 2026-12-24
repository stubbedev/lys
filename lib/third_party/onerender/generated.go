package onerender

import "strconv"

// genState records what the generated-content pass last made inside a
// pseudo-element node, so it can update text in place and rebuild only when
// the shape of the content changes.
type genState struct {
	sig string
	set bool
}

// maxGeneratedBytes bounds the text one pseudo-element generates.
const maxGeneratedBytes = 1 << 16

// counterInst is one counter of the CSS counters set (CSS Lists 3 section
// 4.4). creator is the parent of the element that made it: a counter is in
// scope for that element's later siblings and everything below them.
type counterInst struct {
	name     string
	val      int
	creator  NodeID
	reversed bool
}

type genFrame struct {
	id      NodeID
	cur     NodeID
	base    int // counters in scope before the element's own
	ownEnd  int
	started bool
	// contained marks an element with style containment: the counters and
	// quote depth its subtree changes are not seen outside it. savedBarrier
	// and savedQuote are what to restore when the subtree ends.
	contained    bool
	savedBarrier int
	savedQuote   int
}

// resolveGenerated runs the generated-content pass: it makes sure list items
// have markers, and fills every pseudo-element with the text, images and
// markers its content value and the document's counters and quotes give. It
// walks the styled tree once in document order with an explicit stack.
func (p *Page) resolveGenerated() {
	t := p.tree
	if !t.valid(t.root) {
		return
	}
	var insts []counterInst
	quoteDepth := 0
	// Counters below the barrier belong to the outside of a style containment
	// subtree: counter-reset, counter-increment and counter-set inside the
	// subtree do not find them and make fresh counters instead (CSS
	// Containment 2 section 4).
	p.genBarrier = 0
	p.genBtnLast = NoNode
	p.genScanBudget = 1 << 22
	defer func() { p.genBarrier = 0 }()
	maxDepth := p.limits.MaxBoxDepth
	stack := make([]genFrame, 0, 32)
	stack = append(stack, genFrame{id: t.root, cur: NoNode})
	enter := func(f *genFrame) bool {
		id := f.id
		n := &t.nodes[id]
		st := n.style
		if st == nil || st.Display == DisplayNone {
			return false
		}
		// An element with display: contents makes no box, so counters its
		// children create belong to the nearest ancestor that does.
		parent := n.parent
		for k := 0; k < maxDepth && parent != NoNode && t.nodes[parent].style != nil && t.nodes[parent].style.Display == DisplayContents; k++ {
			parent = t.nodes[parent].parent
		}
		if n.pseudo == PseudoNone || n.pseudo == PseudoBefore || n.pseudo == PseudoAfter {
			p.syncMarker(id)
		}
		if n.pseudo == PseudoNone {
			if n.tag == "img" {
				p.syncImageFallback(id)
			}
		}
		f.base = len(insts)
		if st.Display != DisplayContents {
			insts = p.applyCounters(insts, id, st, parent)
		}
		if n.pseudo != PseudoNone {
			insts, quoteDepth = p.fillPseudo(id, insts, parent, quoteDepth)
		}
		if ps := p.paged; ps != nil && ps.wanted[id] {
			ps.counterAt[id] = append(ps.counterAt[id][:0], insts...)
		}
		f.ownEnd = len(insts)
		if st.Contain&ContainStyle != 0 && st.Display != DisplayContents && n.pseudo == PseudoNone {
			f.contained = true
			f.savedBarrier, f.savedQuote = p.genBarrier, quoteDepth
			p.genBarrier = len(insts)
		}
		return true
	}
	rf := &stack[0]
	if !enter(rf) {
		return
	}
	rf.started = true
	rf.cur = t.nodes[t.root].first
	for len(stack) > 0 {
		f := &stack[len(stack)-1]
		if f.cur == NoNode {
			if f.contained {
				p.genBarrier, quoteDepth = f.savedBarrier, f.savedQuote
			}
			if t.nodes[f.id].style.Display != DisplayContents {
				insts = insts[:f.ownEnd]
			}
			if fn := &t.nodes[f.id]; fn.pseudo != PseudoMarker {
				// A counter a ::marker makes stays in scope for the rest of
				// its list item, shadowed or not, and ends with the item.
				switch {
				case f.id == p.genBtnLast:
					// The last scroll button of an element leaves what the
					// element would have left (below).
					insts = dropShadowedCounters(insts, p.genBtnBase, p.genBarrier)
					p.genBtnLast = NoNode
				case fn.pseudo.isScrollButton() && p.genBtnLast != NoNode:
					// More buttons follow.
				case fn.kind == NodeElement && fn.pseudo == PseudoNone && p.lastScrollButton(f.id) != NoNode:
					// The scroll buttons of an element come after it as
					// siblings but, as for ::after, see the counters it
					// made even where an enclosing counter of the same name
					// shadows them; only then do those leave its scope.
					p.genBtnLast, p.genBtnBase = p.lastScrollButton(f.id), f.base
				default:
					insts = dropShadowedCounters(insts, f.base, p.genBarrier)
				}
			}
			stack = stack[:len(stack)-1]
			continue
		}
		cid := f.cur
		f.cur = t.nodes[cid].next
		cn := &t.nodes[cid]
		if cn.kind != NodeElement || len(stack) >= maxDepth {
			continue
		}
		nf := genFrame{id: cid}
		if !enter(&nf) {
			continue
		}
		nf.cur = t.nodes[cid].first
		stack = append(stack, nf)
	}
}

// dropShadowedCounters takes from the counters an element leaves to its next
// sibling those it made that an enclosing scope's counter of the same name
// already covers: a later sibling inherits the previous sibling's counters
// only under names it does not have yet (CSS Lists 3 section 4.4.1).
// base counts the counters in scope before the element; those below lo are
// outside a style containment subtree and cover nothing inside it.
func dropShadowedCounters(insts []counterInst, base, lo int) []counterInst {
	n := len(insts) - base
	if n <= 0 || base == 0 || n*base > 1<<20 {
		return insts
	}
	w := base
	for i := base; i < len(insts); i++ {
		dup := false
		for j := lo; j < base; j++ {
			if insts[j].name == insts[i].name {
				dup = true
				break
			}
		}
		if !dup {
			insts[w] = insts[i]
			w++
		}
	}
	return insts[:w]
}

// syncMarker gives a list item its ::marker node and takes it from a box
// that is not a list item.
func (p *Page) syncMarker(id NodeID) {
	t := p.tree
	n := &t.nodes[id]
	has := n.pm != NoNode && t.valid(n.pm)
	isItem := n.style.isListItem()
	switch {
	case isItem && !has:
		ms := NewStyle()
		ms.InheritFrom(n.style)
		ms.Collapse, ms.NoWrap = WhiteSpaceCollapsePreserve, !markerWraps(ms)
		t.SetPseudo(id, PseudoMarker, ms)
	case !isItem && has:
		t.SetPseudo(id, PseudoMarker, nil)
	}
}

// applyCounters runs counter-reset, counter-increment and counter-set of an
// element, then the implicit list-item increment (CSS Lists 3 sections 4.4
// and 4.5).
func (p *Page) applyCounters(insts []counterInst, id NodeID, st *Style, parent NodeID) []counterInst {
	t := p.tree
	n := &t.nodes[id]
	isItem := st.isListItem()
	resets := parseCounterOps(st.CounterReset)
	if n.pseudo == PseudoNone && n.tag == "ol" && st.CounterResetUA {
		for i := range resets {
			if resets[i].name == "list-item" && !resets[i].reversed && !resets[i].hasVal {
				resets[i] = p.olReset(id)
			}
		}
	}
	incs := parseCounterOps(st.CounterIncrement)
	sets := parseCounterOps(st.CounterSet)
	if len(resets) == 0 && len(incs) == 0 && len(sets) == 0 && !isItem {
		return insts
	}
	for _, r := range resets {
		v := 0
		if r.hasVal {
			v = r.val
		} else if r.reversed {
			j := counterFindFrom(insts, r.name, p.genBarrier)
			v = p.reversedStart(id, r.name, j >= 0 && insts[j].creator != parent)
		}
		insts = counterReset(insts, r.name, v, parent, r.reversed, p.genBarrier)
	}
	itemIncd := false
	for _, in := range incs {
		by := 1
		if in.hasVal {
			by = in.val
		}
		i := counterFindFrom(insts, in.name, p.genBarrier)
		if i < 0 {
			insts = counterReset(insts, in.name, 0, parent, false, p.genBarrier)
			i = len(insts) - 1
		}
		if in.name == "list-item" {
			itemIncd = true
			if !in.hasVal && insts[i].reversed {
				by = -1
			}
		}
		insts[i].val = addCounter(insts[i].val, by)
	}
	if isItem && !itemIncd {
		i := counterFindFrom(insts, "list-item", p.genBarrier)
		if i < 0 {
			insts = counterReset(insts, "list-item", 0, parent, false, p.genBarrier)
			i = len(insts) - 1
		}
		by := 1
		if insts[i].reversed {
			by = -1
		}
		insts[i].val = addCounter(insts[i].val, by)
	}
	for _, s := range sets {
		i := counterFindFrom(insts, s.name, p.genBarrier)
		if i < 0 {
			insts = counterReset(insts, s.name, 0, parent, false, p.genBarrier)
			i = len(insts) - 1
		}
		insts[i].val = s.val
	}
	if isItem && n.pseudo == PseudoNone && n.tag == "li" && len(sets) == 0 {
		// The value attribute numbers this item (HTML Standard section
		// 15.3.8, the li element's rendering hint). It stands for a
		// counter-set declaration below the author's, so any author
		// counter-set replaces it.
		if v, ok := t.Attr(id, "value"); ok {
			if iv, err := strconv.Atoi(trimSpace(v)); err == nil {
				if i := counterFindFrom(insts, "list-item", p.genBarrier); i >= 0 {
					insts[i].val = clampInt(iv)
				}
			}
		}
	}
	return insts
}

// olReset makes the list-item reset of an ol from its start and reversed
// attributes (HTML Standard section 15.3.8): the counter starts one before
// the first value, or one after the last when the list counts down.
func (p *Page) olReset(id NodeID) counterOp {
	t := p.tree
	start, hasStart := 1, false
	if v, ok := t.Attr(id, "start"); ok {
		if iv, err := strconv.Atoi(trimSpace(v)); err == nil {
			start, hasStart = clampInt(iv), true
		}
	}
	_, rev := t.Attr(id, "reversed")
	if !rev {
		return counterOp{name: "list-item", val: start - 1, hasVal: true}
	}
	if !hasStart {
		// No start: the counter has no initial value and is worked out from
		// the items that follow (CSS Lists 3 section 4.4.2).
		return counterOp{name: "list-item", reversed: true}
	}
	return counterOp{name: "list-item", val: start + 1, hasVal: true, reversed: true}
}

func counterFind(insts []counterInst, name string) int { return counterFindFrom(insts, name, 0) }

// counterFindFrom finds the innermost counter of a name among those at index
// lo or above, the ones a style containment subtree can see for changes.
func counterFindFrom(insts []counterInst, name string, lo int) int {
	for i := len(insts) - 1; i >= lo; i-- {
		if insts[i].name == name {
			return i
		}
	}
	return -1
}

// counterReset instantiates a counter on an element whose parent is parent;
// a counter of that name made by an earlier sibling is replaced.
func counterReset(insts []counterInst, name string, v int, parent NodeID, reversed bool, lo int) []counterInst {
	if i := counterFindFrom(insts, name, lo); i >= 0 && insts[i].creator == parent {
		insts = append(insts[:i], insts[i+1:]...)
	}
	if len(insts) >= 1<<16 {
		return insts
	}
	return append(insts, counterInst{name: name, val: clampInt(v), creator: parent, reversed: reversed})
}

// fillPseudo makes the children of a pseudo-element node from its content.
func (p *Page) fillPseudo(id NodeID, insts []counterInst, parent NodeID, quoteDepth int) ([]counterInst, int) {
	t := p.tree
	n := &t.nodes[id]
	st := n.style
	owner := n.owner
	var parts []genPart
	switch n.pseudo {
	case PseudoScrollMarkerGroup:
		// A group holds the markers the page puts there, no content of its own.
		return insts, quoteDepth
	case PseudoMarker:
		parts, insts = p.markerParts(id, owner, st, insts, parent)
	default:
		items, ok := parseContent(st.Content)
		if !ok {
			parts = nil
		} else {
			parts, insts, quoteDepth = p.contentParts(items, owner, st, insts, parent, quoteDepth)
		}
	}
	p.setGenChildren(id, parts)
	return insts, quoteDepth
}

// genPart is a text run or an image of generated content.
type genPart struct {
	text  string
	image string
	// gradient is a gradient used as a marker image: a box of the font's size
	// painted with it.
	gradient string
	// leader marks a leader (CSS Generated Content for Paged Media 3 section
	// 3): an inline box whose width is chosen by the page layer so that it
	// fills its line; text is its pattern and key names it.
	leader bool
	key    leaderKey
}

func (p *Page) contentParts(items []contentItem, owner NodeID, st *Style, insts []counterInst, parent NodeID, quoteDepth int) ([]genPart, []counterInst, int) {
	t := p.tree
	var parts []genPart
	var b []byte
	flush := func() {
		if len(b) > 0 || len(parts) == 0 {
			parts = append(parts, genPart{text: string(b)})
		}
		b = b[:0]
	}
	started := false
	add := func(s string) {
		if len(b)+len(s) <= maxGeneratedBytes {
			b = append(b, s...)
		}
	}
	var pairs []quotePair
	var qNone bool
	qLoaded := false
	loadQuotes := func() {
		if qLoaded {
			return
		}
		qLoaded = true
		var auto bool
		pairs, qNone, auto = parseQuotes(st.Quotes)
		if auto {
			// quotes: auto follows the language of the parent, so a q with its
			// own lang still takes its marks from the surrounding text
			// (observed behaviour).
			langFrom := owner
			if pr := t.nodes[owner].parent; pr != NoNode && t.valid(pr) {
				langFrom = pr
			}
			pairs = defaultQuotes(p.langOf(langFrom))
		}
	}
	for _, it := range items {
		switch it.kind {
		case contentString:
			add(it.s)
		case contentAttr:
			// attr() on a pseudo-element reads the originating element
			// (CSS Values 5 section 7.1), also for the ::marker of ::before.
			src := owner
			for k := 0; k < 2 && t.nodes[src].pseudo != PseudoNone && t.valid(t.nodes[src].owner); k++ {
				src = t.nodes[src].owner
			}
			if v, ok := t.Attr(src, it.s); ok {
				add(v)
			} else if it.fb != "" {
				add(it.fb)
			}
		case contentCounter, contentCounters:
			i := counterFind(insts, it.s)
			if i < 0 {
				insts = counterReset(insts, it.s, 0, parent, false, 0)
				i = len(insts) - 1
			}
			if it.kind == contentCounter {
				txt, _ := p.cstyles.textFor(insts[i].val, it.style, orientOf(st))
				add(txt)
				break
			}
			first := true
			for k := range insts {
				if insts[k].name != it.s {
					continue
				}
				if !first {
					add(it.sep)
				}
				first = false
				txt, _ := p.cstyles.textFor(insts[k].val, it.style, orientOf(st))
				add(txt)
			}
		case contentOpenQuote, contentNoOpenQuote:
			if it.kind == contentOpenQuote {
				loadQuotes()
				if !qNone && len(pairs) > 0 {
					add(pairs[min(quoteDepth, len(pairs)-1)].open)
				}
			}
			quoteDepth++
		case contentCloseQuote, contentNoCloseQuote:
			if quoteDepth > 0 {
				quoteDepth--
				if it.kind == contentCloseQuote {
					loadQuotes()
					if !qNone && len(pairs) > 0 {
						add(pairs[min(quoteDepth, len(pairs)-1)].close)
					}
				}
			}
		case contentURL:
			if started || len(b) > 0 {
				flush()
			}
			u, _ := contentImage(it, p.opts.DevicePixelRatio)
			parts = append(parts, genPart{image: u})
		case contentTargetCounter, contentTargetCounters, contentTargetText:
			add(p.targetText(owner, it))
		case contentLeader:
			flush()
			parts = append(parts, genPart{leader: true, text: it.s, key: leaderKey{owner, len(parts)}})
		}
		started = true
	}
	if len(b) > 0 || len(parts) == 0 {
		flush()
	}
	return parts, insts, quoteDepth
}

// langOf returns the language of an element: the nearest lang attribute.
func (p *Page) langOf(id NodeID) string {
	t := p.tree
	for a := id; a != NoNode && t.valid(a); a = t.nodes[a].parent {
		if v, ok := t.Attr(a, "lang"); ok {
			return v
		}
	}
	return "en"
}

// markerParts makes the content of a list item's marker (CSS Lists 3
// section 3.1): ::marker's own content when it has some, else the counter
// in the item's list-style-type followed by its suffix, or the string given
// as the type. Symbol types make no text: the marker box is sized for the
// shape instead.
func (p *Page) markerParts(id, owner NodeID, st *Style, insts []counterInst, parent NodeID) ([]genPart, []counterInst) {
	if items, ok := parseContent(st.Content); ok {
		parts, insts, _ := p.contentParts(items, owner, st, insts, parent, 0)
		return parts, insts
	}
	if trimSpace(st.Content) == "none" {
		return nil, insts
	}
	typ := p.tree.nodes[owner].style.ListStyleType
	// list-style-image replaces the counter or symbol (CSS Lists 3 section
	// 3.1); an image that is not a url() falls back to the type.
	if u, ok := p.markerImageURL(p.tree.nodes[owner].style); ok {
		return []genPart{{image: u}}, insts
	}
	if isGradientImage(p.tree.nodes[owner].style.ListStyleImage) {
		return []genPart{{gradient: trimSpace(p.tree.nodes[owner].style.ListStyleImage)}}, insts
	}
	if typ == "none" {
		return nil, insts
	}
	if len(typ) > 0 && (typ[0] == '"' || typ[0] == '\'') {
		s, _, _ := readCSSString(typ)
		if s == "" {
			return nil, insts
		}
		return []genPart{{text: s}}, insts
	}
	if isSymbolStyle(typ) {
		return nil, insts
	}
	i := counterFind(insts, "list-item")
	val := 0
	if i >= 0 {
		val = insts[i].val
	}
	txt, ok := p.cstyles.marker(val, typ, orientOf(st))
	if !ok {
		return nil, insts
	}
	return []genPart{{text: txt}}, insts
}

// markerImageURL returns the url of the image that replaces a list item's
// marker. An image that cannot be loaded does not: the marker is drawn as if
// list-style-image were none (CSS Lists 3 section 3.1).
func (p *Page) markerImageURL(ist *Style) (string, bool) {
	items, ok := parseContent(ist.ListStyleImage)
	if !ok || len(items) != 1 || items[0].kind != contentURL {
		return "", false
	}
	if h, _, loaded := p.imageNamed(items[0].s, false); !loaded {
		p.imgs.shownWithout = p.imgs.shownWithout || p.pictureBehind(h) != nil
		return "", false
	}
	return items[0].s, true
}

// setGenChildren makes the children of a pseudo-element node match parts,
// updating text in place when the shape is unchanged.
func (p *Page) setGenChildren(id NodeID, parts []genPart) {
	t := p.tree
	n := &t.nodes[id]
	sig := make([]byte, 0, len(parts))
	for _, g := range parts {
		switch {
		case g.image != "":
			sig = append(sig, 'i')
		case g.gradient != "":
			sig = append(sig, 'g')
		case g.leader:
			sig = append(sig, 'l')
		default:
			sig = append(sig, 't')
		}
	}
	// A ::before or ::after that is a list item keeps its ::marker as the
	// first child, apart from the generated parts.
	first := func() NodeID {
		if c := n.first; c != NoNode && c == n.pm {
			return t.nodes[c].next
		}
		return n.first
	}
	if n.gen.set && string(sig) == n.gen.sig {
		c := first()
		for _, g := range parts {
			if c == NoNode {
				break
			}
			switch {
			case g.image != "":
				t.SetAttr(c, "src", g.image)
			case g.gradient != "":
				t.SetStyle(c, gradientMarkerStyle(n.style, g.gradient))
			case g.leader:
				t.SetStyle(c, p.leaderStyle(n.style, g.key))
			default:
				t.SetText(c, g.text)
			}
			c = t.nodes[c].next
		}
		return
	}
	for c := first(); c != NoNode; {
		nx := t.nodes[c].next
		t.Remove(c)
		t.Free(c)
		c = nx
	}
	for _, g := range parts {
		if g.leader {
			lc := t.newElem("span", p.leaderStyle(n.style, g.key))
			t.SetAttr(lc, "data-leader", strconv.Itoa(int(g.key.owner))+"."+strconv.Itoa(g.key.index))
			t.AppendChild(lc, t.newTxt(g.text))
			t.AppendChild(id, lc)
		} else if g.gradient != "" {
			t.AppendChild(id, t.NewElement("span", gradientMarkerStyle(n.style, g.gradient)))
		} else if g.image != "" {
			st := NewStyle()
			st.InheritFrom(n.style)
			ic := t.newElem("img", st)
			t.SetAttr(ic, "src", g.image)
			t.AppendChild(id, ic)
		} else {
			t.AppendChild(id, t.newTxt(g.text))
		}
	}
	n.gen.sig, n.gen.set = string(sig), true
}

// clearGenerated removes the generated content of every pseudo-element in
// the subtree of id.
func (p *Page) clearGenerated(id NodeID) {
	t := p.tree
	stack := []NodeID{id}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if t.nodes[cur].pseudo != PseudoNone {
			p.setGenChildren(cur, nil)
			continue
		}
		for c := t.nodes[cur].first; c != NoNode; c = t.nodes[c].next {
			if t.nodes[c].kind == NodeElement {
				stack = append(stack, c)
			}
		}
	}
}

// isGradientImage reports whether a list-style-image value is a gradient.
func isGradientImage(v string) bool {
	v = trimSpace(v)
	if v == "" || v == "none" {
		return false
	}
	_, ok := parseGradient(v, Color{})
	return ok
}

// gradientMarkerStyle is the style of the box that stands for a gradient used
// as a marker image. A gradient has no size of its own, so the box is one em
// square (the default size browsers give an image marker without one).
func gradientMarkerStyle(parent *Style, grad string) *Style {
	st := NewStyle()
	st.InheritFrom(parent)
	st.Display = DisplayInlineBlock
	st.Width, st.Height = PxLength(parent.FontSize), PxLength(parent.FontSize)
	st.BoxSizing = BoxSizingContent
	st.Paint.Layers = []BgLayer{{
		Image:   parseImageValue(grad, parent.Color),
		RepeatX: RepeatRepeat, RepeatY: RepeatRepeat,
		Clip: areaOf("border-box"), Origin: areaOf("padding-box"),
	}}
	return st
}

// addCounter adds an increment to a counter value. A sum outside the 32-bit
// range leaves the value as it was rather than wrapping or saturating; browsers agree
// on this, and the web-platform tests expect it.
func addCounter(v, by int) int {
	const lim = 1<<31 - 1
	if s := v + by; s <= lim && s >= -lim {
		return s
	}
	return v
}
