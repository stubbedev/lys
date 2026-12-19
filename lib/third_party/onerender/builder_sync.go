package onerender

import (
	"context"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml"
)

// shadow is the document the builder keeps for the engine's cascade: the
// styled tree is the same one a parsed document gives, so a declaration, an
// inherited property, a custom property or a var() resolves exactly as it
// does in a style attribute. The builder owns the document; its nodes are
// created through the editor and never parsed from text.
type shadow struct {
	doc       *onehtml.Document
	ed        *onehtml.Editor
	loaded    bool // the page shows doc
	reset     bool // start a new document at the next flush
	rootDirty bool
	touched   []int32 // nodes whose control state or natural size needs applying after the page has the document
}

func (s *shadow) drop(int32) {}

// refreshControlHost marks the control that draws idx's text or options as
// changed: a text field's value, a drop-down's options and a range's
// fraction live in attributes and synthesized children, not in nodes of their
// own.
func (b *Builder) refreshControlHost(idx int32) {
	a := idx
	for i := 0; a > 0 && i < 4; i++ {
		x := &b.nodes[a]
		switch x.ctl.Kind {
		case ControlTextField, ControlPassword, ControlSelectMenu:
			b.markKids(a)
			b.markAttrs(a)
			return
		case ControlOption, ControlSelectPopup:
		default:
			return
		}
		a = x.parent
	}
}

// Flush brings the page up to date with the tree and lays it out: the edits
// made since the last flush are applied to the document the cascade reads,
// only the nodes they touch are restyled, and only what changed is laid out
// again. After a flush [Builder.NodeID] and the page's geometry queries
// answer for the current tree. The error is the first the document refused
// (a limit of the editor); the page is still laid out as far as it could be
// brought up to date. The [Change] says what a host loop has to redo.
func (b *Builder) Flush() (Change, error) { return b.FlushContext(context.Background()) }

// FlushContext is [Builder.Flush] that stops laying out when ctx is done and
// returns the context's error. The edits are applied to the document before
// layout starts, so after a cancel the builder is consistent and the next
// flush finishes the layout. A nil ctx never cancels.
func (b *Builder) FlushContext(ctx context.Context) (Change, error) {
	m := b.page.markFrame()
	err := b.flush(ctx)
	return b.page.changeSince(m), err
}

func (b *Builder) flush(ctx context.Context) error {
	s := &b.shadow
	var first error
	keep := func(err error) {
		if err != nil && first == nil {
			first = err
		}
	}
	if s.reset || s.ed == nil {
		if err := b.startDocument(); err != nil {
			return err
		}
	}
	if b.root < 0 {
		// An empty tree shows nothing.
		if s.loaded {
			*b.page = *NewPage(b.page.opts)
			b.page.owned = true
			s.loaded = false
		}
		b.queue = b.queue[:0]
		return nil
	}
	ed := s.ed
	queue := b.queue
	b.queue = nil
	s.touched = s.touched[:0]
	for _, idx := range queue {
		x := &b.nodes[idx]
		x.queued = false
		if !x.live {
			continue
		}
		if x.dirty || x.dom < 0 {
			keep(b.syncOwn(idx))
		}
		if x.ctl.Kind != ControlNone || x.hasNatural {
			s.touched = append(s.touched, idx)
		}
	}
	if b.moved {
		keep(b.detachMoved(queue))
		b.moved = false
	}
	for _, idx := range queue {
		if x := &b.nodes[idx]; x.live && x.kidsDirt {
			keep(b.syncKids(idx))
		}
	}
	if s.rootDirty {
		keep(b.attachRoot())
	}
	cs := ed.Commit()
	switch {
	case !s.loaded:
		keep(b.page.loadDocument(ed.Document()))
		s.loaded = true
	case !cs.Empty():
		keep(b.page.update(ed.Document(), cs))
	}
	b.applyPageState()
	if err := b.page.LayoutContext(ctx); err != nil {
		keep(err)
	}
	return first
}

// startDocument begins a fresh shadow document and marks every live node as
// not yet in it.
//
// The input is a constant and the parse runs with every limit lifted, so it
// cannot fail; the error is returned only so that no path can panic.
func (b *Builder) startDocument() error {
	s := &b.shadow
	doc, err := onehtml.ParseBytes([]byte("<!DOCTYPE html>"), onehtml.WithLimits(onehtml.Limits{
		MaxInputBytes: -1, MaxDepth: -1, MaxFormattingElements: -1, MaxAttributes: -1,
		MaxTotalAttributes: -1, MaxOffsetRuns: -1, MaxNodes: -1, MaxErrors: -1,
	}))
	if err != nil {
		return err
	}
	s.doc = doc
	s.ed = doc.Edit(onehtml.WithEditorLimits(onehtml.EditorLimits{MaxNodes: -1, MaxDepth: b.page.limits.MaxTreeDepth + 8}))
	s.reset, s.loaded, s.rootDirty = false, false, true
	b.queue = b.queue[:0]
	for i := 1; i < len(b.nodes); i++ {
		x := &b.nodes[i]
		if !x.live {
			continue
		}
		x.dom, x.applied, x.synth, x.queued = -1, nil, nil, false
		x.dirty, x.kidsDirt = true, true
		b.queueNode(int32(i))
	}
	return nil
}

func (b *Builder) domNode(idx int32) onehtml.Node {
	if idx < 0 {
		return onehtml.Node{}
	}
	return b.shadow.ed.Pending().NodeAt(int(idx))
}

// ensureDom creates the document node of a builder node if it has none.
func (b *Builder) ensureDom(idx int32) error {
	x := &b.nodes[idx]
	if x.dom >= 0 {
		return nil
	}
	ed := b.shadow.ed
	var n onehtml.Node
	var err error
	if x.isText {
		n, err = ed.CreateText(x.text)
	} else {
		n, err = ed.CreateElement(x.tag, onehtml.HTML)
	}
	if err != nil {
		return err
	}
	x.dom = int32(n.Index())
	return nil
}

// hasDom reports whether the node is a node of the document (a part such as a
// range's thumb or a select's popup is drawn inside its control instead).
func (b *Builder) hasDom(idx int32) bool {
	switch b.nodes[idx].ctl.Kind {
	case ControlRangeThumb, ControlSelectPopup:
		return false
	}
	return true
}

// syncOwn brings a node's attributes (and text) in the document up to date.
func (b *Builder) syncOwn(idx int32) error {
	x := &b.nodes[idx]
	x.dirty = false
	if !b.hasDom(idx) {
		return nil
	}
	if err := b.ensureDom(idx); err != nil {
		return err
	}
	ed := b.shadow.ed
	n := b.domNode(x.dom)
	if x.isText {
		if n.Data() != x.text {
			return ed.ReplaceText(n, x.text)
		}
		return nil
	}
	want := b.attrsOf(idx)
	var first error
	have := x.applied
	for _, w := range want {
		same := false
		for _, h := range have {
			if h.name == w.name {
				same = h.value == w.value
				break
			}
		}
		if !same {
			if err := ed.SetAttribute(n, w.name, w.value); err != nil && first == nil {
				first = err
			}
		}
	}
	for _, h := range have {
		found := false
		for _, w := range want {
			if w.name == h.name {
				found = true
				break
			}
		}
		if !found {
			if err := ed.RemoveAttribute(n, h.name); err != nil && first == nil {
				first = err
			}
		}
	}
	x.applied = want
	return first
}

var styleStateOrder = [3]int{0, 1, 2} // focus, hover, active: active wins

// attrsOf lists the attributes the document element of a builder element
// carries: its style (declaration, then the declared styles of the states it
// is in, active last), and what its control, spans and source add.
func (b *Builder) attrsOf(idx int32) []declProp {
	x := &b.nodes[idx]
	var out []declProp
	var sb strings.Builder
	x.decl.write(&sb)
	states := [3]NodeStates{StateFocus, StateHover, StateActive}
	for _, i := range styleStateOrder {
		if x.states&states[i] != 0 && x.stateStyle[i] != nil && x.stateStyle[i].Len() > 0 {
			if sb.Len() > 0 {
				sb.WriteByte(';')
			}
			x.stateStyle[i].write(&sb)
		}
	}
	if _, ok := x.decl.HostScope(); ok {
		if sb.Len() > 0 {
			sb.WriteByte(';')
		}
		sb.WriteString("isolation:isolate")
	}
	if sb.Len() > 0 {
		out = append(out, declProp{"style", sb.String()})
	}
	out = b.controlAttrs(idx, out)
	if x.hasSpans {
		if x.tag == "col" || x.tag == "colgroup" {
			out = append(out, declProp{"span", strconv.Itoa(int(x.spanCols))})
		} else {
			out = append(out, declProp{"colspan", strconv.Itoa(int(x.spanCols))}, declProp{"rowspan", strconv.Itoa(int(x.spanRows))})
		}
	}
	if x.hasSrc && x.tag == "img" {
		out = append(out, declProp{"src", x.src})
	}
	return out
}

func fractionText(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }

// controlAttrs adds the attributes that make an element the control it is
// declared to be (HTML Standard section 4.10).
func (b *Builder) controlAttrs(idx int32, out []declProp) []declProp {
	x := &b.nodes[idx]
	c := x.ctl
	if c.Kind == ControlNone {
		return out
	}
	add := func(name, value string) { out = append(out, declProp{name, value}) }
	switch c.Kind {
	case ControlTextField:
		add("type", "text")
	case ControlPassword:
		add("type", "password")
	case ControlCheckbox:
		add("type", "checkbox")
	case ControlRadio:
		add("type", "radio")
	case ControlButtonInput:
		add("type", "button")
	case ControlRange:
		add("type", "range")
		add("min", "0")
		add("max", "1")
		add("step", "any")
		add("value", fractionText(c.Fraction))
	case ControlProgress:
		add("max", "1")
		add("value", fractionText(c.Fraction))
	case ControlMeter:
		add("min", "0")
		add("max", "1")
		add("value", fractionText(c.Fraction))
		if c.States&(ControlMeterSuboptimum|ControlMeterBad) != 0 {
			// With the optimum in the high region, a value between the
			// bounds is suboptimum and a lower one worse (HTML Standard,
			// the meter element).
			add("low", "0.25")
			add("high", "0.75")
			add("optimum", "0.9")
		}
	case ControlSelectList:
		add("multiple", "")
		add("size", "3")
	}
	if c.Kind == ControlTextField || c.Kind == ControlPassword {
		add("value", b.textOf(idx))
	}
	if c.MaxLength > 0 && (c.Kind == ControlTextField || c.Kind == ControlPassword || c.Kind == ControlTextarea) {
		add("maxlength", strconv.Itoa(c.MaxLength))
	}
	if c.States&ControlChecked != 0 {
		add("checked", "")
	}
	if c.States&ControlDisabled != 0 {
		add("disabled", "")
	}
	if c.States&ControlReadOnly != 0 {
		add("readonly", "")
	}
	return out
}

// textOf joins the text children of a node.
func (b *Builder) textOf(idx int32) string {
	var sb strings.Builder
	for _, k := range b.nodes[idx].kids {
		if b.nodes[k].isText {
			sb.WriteString(b.nodes[k].text)
		}
	}
	return sb.String()
}

// docKids lists, in order, the document nodes the children of idx stand for.
func (b *Builder) docKids(idx int32) ([]int32, error) {
	x := &b.nodes[idx]
	var out []int32
	switch x.ctl.Kind {
	case ControlTextField, ControlPassword, ControlRange, ControlCheckbox, ControlRadio, ControlButtonInput, ControlProgress, ControlMeter:
		// The control draws its own content; its text is its value.
		if x.ctl.Kind != ControlProgress && x.ctl.Kind != ControlMeter {
			return nil, nil
		}
	case ControlSelectMenu:
		return b.selectOptions(idx)
	}
	for _, k := range x.kids {
		if !b.hasDom(k) {
			continue
		}
		if err := b.ensureDom(k); err != nil {
			return out, err
		}
		out = append(out, b.nodes[k].dom)
	}
	return out, nil
}

// selectOptions makes the option elements of a drop-down. A drop-down built
// from parts has its label as text and a popup child that holds option nodes;
// markup has the options inside the select, the one that reads as the label
// selected. A drop-down with only text shows that text as its one option.
func (b *Builder) selectOptions(idx int32) ([]int32, error) {
	x := &b.nodes[idx]
	ed := b.shadow.ed
	for _, d := range x.synth {
		if n := b.domNode(d); n.Valid() {
			_ = ed.Remove(n)
		}
	}
	x.synth = x.synth[:0]
	label := b.textOf(idx)
	var popup int32 = -1
	var live []int32
	for _, k := range x.kids {
		if b.nodes[k].ctl.Kind == ControlSelectPopup {
			popup = k
		} else if b.nodes[k].isText {
			continue
		} else if b.hasDom(k) {
			live = append(live, k)
		}
	}
	mk := func(texts string, selected bool) (int32, error) {
		o, err := ed.CreateElement("option", onehtml.HTML)
		if err != nil {
			return -1, err
		}
		_ = ed.SetAttribute(o, "style", "display:block")
		if selected {
			_ = ed.SetAttribute(o, "selected", "")
		}
		t, err := ed.CreateText(texts)
		if err != nil {
			return -1, err
		}
		if err := ed.AppendChild(o, t); err != nil {
			return -1, err
		}
		return int32(o.Index()), nil
	}
	var out []int32
	add := func(texts string, selected bool) error {
		d, err := mk(texts, selected)
		if err != nil {
			return err
		}
		x.synth = append(x.synth, d)
		out = append(out, d)
		return nil
	}
	switch {
	case popup >= 0:
		for _, o := range b.nodes[popup].kids {
			if b.nodes[o].ctl.Kind != ControlOption {
				continue
			}
			txt := b.textOf(o)
			if err := add(txt, txt == label); err != nil {
				return out, err
			}
		}
	case len(live) > 0:
		// options given as children of the select itself
		var first error
		for _, k := range live {
			if err := b.ensureDom(k); err != nil && first == nil {
				first = err
				continue
			}
			out = append(out, b.nodes[k].dom)
		}
		return out, first
	case label != "":
		if err := add(label, true); err != nil {
			return out, err
		}
	}
	return out, nil
}

// syncKids makes the document children of a node the list the tree gives.
func (b *Builder) syncKids(idx int32) error {
	x := &b.nodes[idx]
	x.kidsDirt = false
	if x.isText || !b.hasDom(idx) {
		return nil
	}
	if err := b.ensureDom(idx); err != nil {
		return err
	}
	want, err := b.docKids(idx)
	ed := b.shadow.ed
	parent := b.domNode(x.dom)
	var cur []int32
	for c := range parent.Children() {
		cur = append(cur, int32(c.Index()))
	}
	for i, w := range want {
		if i < len(cur) && cur[i] == w {
			continue
		}
		wn := b.domNode(w)
		if i < len(cur) {
			if e := ed.InsertBefore(parent, wn, b.domNode(cur[i])); e != nil && err == nil {
				err = e
			}
		} else if e := ed.AppendChild(parent, wn); e != nil && err == nil {
			err = e
		}
		// follow the move in the local list
		cur = removeInt32(cur, w)
		if i > len(cur) {
			i = len(cur)
		}
		cur = append(cur, 0)
		copy(cur[i+1:], cur[i:])
		cur[i] = w
	}
	for _, c := range cur[min(len(want), len(cur)):] {
		if e := ed.RemoveChild(parent, b.domNode(c)); e != nil && err == nil {
			err = e
		}
	}
	return err
}

// detachMoved takes out of the document every child that no longer belongs
// to the parent it is under, before any child list is rebuilt. Moves can
// swap the places of a node and its descendant; rebuilding the lists one at a
// time would at some point put a node inside itself, which the document
// refuses.
func (b *Builder) detachMoved(queue []int32) error {
	owner := make(map[int32]int32, len(b.nodes))
	for i := range b.nodes {
		if x := &b.nodes[i]; x.live && x.dom >= 0 {
			owner[x.dom] = int32(i)
		}
	}
	ed := b.shadow.ed
	var first error
	for _, idx := range queue {
		x := &b.nodes[idx]
		if !x.live || !x.kidsDirt || x.dom < 0 || !b.hasDom(idx) {
			continue
		}
		parent := b.domNode(x.dom)
		var out []onehtml.Node
		for c := range parent.Children() {
			if k, ok := owner[int32(c.Index())]; ok && b.nodes[k].parent != idx {
				out = append(out, c)
			}
		}
		for _, c := range out {
			if err := ed.RemoveChild(parent, c); err != nil && first == nil {
				first = err
			}
		}
	}
	return first
}

// attachRoot makes the root builder node the document element.
func (b *Builder) attachRoot() error {
	s := &b.shadow
	s.rootDirty = false
	if b.root < 0 {
		return nil
	}
	if err := b.ensureDom(b.root); err != nil {
		return err
	}
	ed := s.ed
	docNode := ed.Pending().Root()
	if cur := ed.Pending().DocumentElement(); cur.Valid() {
		if int32(cur.Index()) == b.nodes[b.root].dom {
			return nil
		}
		if err := ed.RemoveChild(docNode, cur); err != nil {
			return err
		}
	}
	return ed.AppendChild(docNode, b.domNode(b.nodes[b.root].dom))
}

// NodeID returns the page's styled node for n; valid after [Builder.Flush].
// Text nodes and elements have one; a part such as a range's thumb or a
// select's popup, drawn inside its control, has none (NoNode).
func (b *Builder) NodeID(n BuildNode) NodeID {
	x := b.get(n)
	if x == nil || x.dom < 0 || !b.shadow.loaded || b.shadow.ed.HasPending() {
		return NoNode
	}
	return b.page.NodeOf(b.shadow.ed.Document().NodeAt(int(x.dom)))
}

// applyPageState gives the page the control states and natural sizes the
// tree declares: an indeterminate checkbox, a pressed button and an open
// drop-down are states of the page, not attributes.
func (b *Builder) applyPageState() {
	p := b.page
	s := &b.shadow
	for _, idx := range s.touched {
		x := &b.nodes[idx]
		if !x.live {
			continue
		}
		id := b.NodeID(b.handle(idx))
		if id == NoNode {
			continue
		}
		if x.hasNatural && p.tree.nodes[id].tag == "img" {
			nd := &p.tree.nodes[id]
			if nd.natW != x.natW || nd.natH != x.natH || !nd.hasNat {
				nd.natW, nd.natH, nd.hasNat = x.natW, x.natH, true
				nd.img = nil
				p.tree.markDirty(id)
			}
		} else if p.tree.nodes[id].hasNat && !x.hasNatural {
			nd := &p.tree.nodes[id]
			nd.hasNat, nd.img = false, nil
			p.tree.markDirty(id)
		}
		c := x.ctl
		if c.Kind == ControlCheckbox {
			p.SetIndeterminate(id, c.States&ControlIndeterminate != 0)
		}
		in := p.in()
		if c.States&ControlPressed != 0 {
			in.active = id
		} else if in.active == id {
			in.active = NoNode
		}
		if c.States&ControlOpen != 0 && c.Kind == ControlSelectMenu && c.States&ControlDisabled == 0 {
			in.open = id
			if cc := p.control(id); cc != nil {
				in.hi = max(cc.selIndex, 0)
			}
		} else if in.open == id {
			in.open = NoNode
		}
	}
}
