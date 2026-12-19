package onehtml

import (
	"iter"
	"strings"
)

// This file holds the DOM Standard's read-only queries that need no
// selector: element-only navigation, identity strings, class tokens, tree
// position and the getElementsBy* collections.

// ChildElements iterates over the element children of n in document order.
func (n Node) ChildElements() iter.Seq[Node] {
	return func(yield func(Node) bool) {
		if n.doc == nil {
			return
		}
		for c := n.rec().first; c >= 0; c = n.doc.nodes[c].next {
			if n.doc.nodes[c].kind == ElementNode && !yield(Node{n.doc, c}) {
				return
			}
		}
	}
}

// ChildElementCount returns the number of element children of n.
func (n Node) ChildElementCount() int {
	k := 0
	for range n.ChildElements() {
		k++
	}
	return k
}

// FirstElementChild returns the first child that is an element, or the zero
// Node.
func (n Node) FirstElementChild() Node {
	for c := range n.ChildElements() {
		return c
	}
	return Node{}
}

// LastElementChild returns the last child that is an element, or the zero
// Node.
func (n Node) LastElementChild() Node {
	if n.doc == nil {
		return Node{}
	}
	for c := n.rec().last; c >= 0; c = n.doc.nodes[c].prev {
		if n.doc.nodes[c].kind == ElementNode {
			return Node{n.doc, c}
		}
	}
	return Node{}
}

// NextElementSibling returns the nearest following sibling that is an
// element, or the zero Node.
func (n Node) NextElementSibling() Node {
	if n.doc == nil {
		return Node{}
	}
	for c := n.rec().next; c >= 0; c = n.doc.nodes[c].next {
		if n.doc.nodes[c].kind == ElementNode {
			return Node{n.doc, c}
		}
	}
	return Node{}
}

// PrevElementSibling returns the nearest preceding sibling that is an
// element, or the zero Node.
func (n Node) PrevElementSibling() Node {
	if n.doc == nil {
		return Node{}
	}
	for c := n.rec().prev; c >= 0; c = n.doc.nodes[c].prev {
		if n.doc.nodes[c].kind == ElementNode {
			return Node{n.doc, c}
		}
	}
	return Node{}
}

// DescendantElements iterates over the element descendants of n in document
// order. Like [Node.Descendants] it does not enter template contents.
func (n Node) DescendantElements() iter.Seq[Node] {
	return func(yield func(Node) bool) {
		for d := range n.Descendants() {
			if d.rec().kind == ElementNode && !yield(d) {
				return
			}
		}
	}
}

// TagName returns the element's tag name as the DOM's tagName reads it: the
// local name in ASCII upper case for an HTML element, and the name as stored
// for SVG and MathML elements. It is "" for other kinds of node.
func (n Node) TagName() string {
	if n.Kind() != ElementNode {
		return ""
	}
	name := n.Name()
	if n.rec().ns != HTML {
		return name
	}
	return asciiUpper(name)
}

// ID returns the value of an element's id attribute, or "" when it has none
// or n is not an element.
func (n Node) ID() string {
	v, _ := n.Get("id")
	return v
}

// ClassName returns the value of an element's class attribute, or "".
func (n Node) ClassName() string {
	v, _ := n.Get("class")
	return v
}

// isClassSpace reports the ASCII whitespace that separates tokens in a class
// attribute and in the argument of getElementsByClassName.
func isClassSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\f' || c == '\r'
}

// classTokens calls yield for each space-separated token of s, in order.
func classTokens(s string, yield func(string) bool) {
	i := 0
	for i < len(s) {
		for i < len(s) && isClassSpace(s[i]) {
			i++
		}
		j := i
		for j < len(s) && !isClassSpace(s[j]) {
			j++
		}
		if j > i && !yield(s[i:j]) {
			return
		}
		i = j
	}
}

// nextToken returns the token of s that starts at or after i and the offset
// to continue from; the token is empty when none is left.
func nextToken(s string, i int) (string, int) {
	for i < len(s) && isClassSpace(s[i]) {
		i++
	}
	j := i
	for j < len(s) && !isClassSpace(s[j]) {
		j++
	}
	return s[i:j], j
}

// Classes iterates over the distinct tokens of an element's class attribute
// in the order they first appear, as an ordered set the way the DOM's
// classList reads. Tokens are separated by ASCII whitespace; a no-break space
// belongs to the token. Case is kept.
func (n Node) Classes() iter.Seq[string] {
	return func(yield func(string) bool) {
		v, ok := n.Get("class")
		if !ok {
			return
		}
		var seen []string
		var set map[string]struct{}
		classTokens(v, func(t string) bool {
			if set != nil {
				if _, dup := set[t]; dup {
					return true
				}
				set[t] = struct{}{}
			} else {
				for _, s := range seen {
					if s == t {
						return true
					}
				}
				seen = append(seen, t)
				if len(seen) > 16 {
					set = make(map[string]struct{}, 32)
					for _, s := range seen {
						set[s] = struct{}{}
					}
				}
			}
			return yield(t)
		})
	}
}

// HasClass reports whether the element's class attribute holds the token.
// Matching is case-sensitive, except in a document in quirks mode (not
// limited-quirks), where ASCII case is folded, as selectors and
// getElementsByClassName do there.
func (n Node) HasClass(token string) bool {
	if n.Kind() != ElementNode || token == "" {
		return false
	}
	v, ok := n.Get("class")
	if !ok {
		return false
	}
	fold := n.doc.quirks == Quirks
	for t, i := nextToken(v, 0); t != ""; t, i = nextToken(v, i) {
		if t == token || fold && equalFold(t, token) {
			return true
		}
	}
	return false
}

// ElementByID returns the first element in tree order whose id attribute is
// exactly id (case-sensitive), or the zero Node. An empty id matches nothing.
// Template contents are not searched.
func (d *Document) ElementByID(id string) Node {
	if id == "" {
		return Node{}
	}
	for e := range d.Root().DescendantElements() {
		if v, ok := e.Get("id"); ok && v == id {
			return e
		}
	}
	return Node{}
}

// ElementsByTagName iterates over the element descendants of n (n itself
// excluded) with the given tag name, in tree order, as getElementsByTagName
// does: "*" matches every element; otherwise the name is folded to ASCII
// lower case for HTML elements and compared as given for SVG and MathML
// elements.
func (n Node) ElementsByTagName(name string) iter.Seq[Node] {
	return func(yield func(Node) bool) {
		lower := asciiLower(name)
		for e := range n.DescendantElements() {
			if name != "*" {
				r := e.rec()
				local := e.doc.atomString(r.name)
				if r.ns == HTML && local != lower || r.ns != HTML && local != name {
					continue
				}
			}
			if !yield(e) {
				return
			}
		}
	}
}

// ElementsByTagNameNS iterates over the element descendants of n with the
// given namespace URI and local name, as getElementsByTagNameNS does: "*" for
// either matches any. An unknown URI matches nothing. Names are compared
// exactly.
func (n Node) ElementsByTagNameNS(uri, local string) iter.Seq[Node] {
	return func(yield func(Node) bool) {
		for e := range n.DescendantElements() {
			r := e.rec()
			if uri != "*" && r.ns.URI() != uri {
				continue
			}
			if local != "*" && e.doc.atomString(r.name) != local {
				continue
			}
			if !yield(e) {
				return
			}
		}
	}
}

// ElementsByClassName iterates over the element descendants of n that have
// every token of names in their class attribute, in tree order. names is
// split at ASCII whitespace; with no tokens nothing matches. Case is folded
// in a quirks-mode document only.
func (n Node) ElementsByClassName(names string) iter.Seq[Node] {
	return func(yield func(Node) bool) {
		if n.doc == nil {
			return
		}
		fold := n.doc.quirks == Quirks
		want := map[string]struct{}{}
		classTokens(names, func(t string) bool {
			if fold {
				t = asciiLower(t)
			}
			want[t] = struct{}{}
			return true
		})
		if len(want) == 0 {
			return
		}
		// stamp records the last element each wanted token was seen on, so one
		// pass over an element's tokens counts distinct matches.
		stamp := make(map[string]int32, len(want))
		for e := range n.DescendantElements() {
			v, ok := e.Get("class")
			if !ok {
				continue
			}
			hit := 0
			for t, i := nextToken(v, 0); t != "" && hit < len(want); t, i = nextToken(v, i) {
				if fold {
					t = asciiLower(t)
				}
				if _, w := want[t]; w && stamp[t] != e.id+1 {
					stamp[t] = e.id + 1
					hit++
				}
			}
			if hit == len(want) && !yield(e) {
				return
			}
		}
	}
}

// AttributeNS returns the attribute with the given namespace and exact local
// name. Use [NoNamespace] for ordinary attributes; unlike [Node.Attribute]
// the name is not case-folded.
func (n Node) AttributeNS(ns Namespace, local string) (Attr, bool) {
	if n.Kind() != ElementNode {
		return Attr{}, false
	}
	r := n.rec()
	for i := int32(0); i < int32(r.nattr); i++ {
		a := &n.doc.attrs[r.attr+i]
		if a.ns == ns && n.doc.atomString(a.name) == local {
			return Attr{n.doc, r.attr + i}, true
		}
	}
	return Attr{}, false
}

// QualifiedName returns the attribute's name with its prefix: "xlink:href",
// "xml:lang", "xmlns:xlink", "xmlns", or the plain name.
func (a Attr) QualifiedName() string {
	if a.doc == nil {
		return ""
	}
	name := a.Name()
	switch a.rec().ns {
	case XML:
		return "xml:" + name
	case XLink:
		return "xlink:" + name
	case XMLNS:
		if name != "xmlns" {
			return "xmlns:" + name
		}
	}
	return name
}

// NameSpan returns the byte range of the attribute's name as written in the
// source. It is absent for the zero Attr and for attributes without source.
func (a Attr) NameSpan() Span {
	if a.doc == nil {
		return Span{-1, -1}
	}
	r := a.rec()
	if r.start < 0 {
		return Span{-1, -1}
	}
	text := a.doc.text
	i, end := int(r.start), int(r.end)
	if end > len(text) {
		end = len(text)
	}
	if i < end && text[i] == '=' {
		i++ // a leading "=" is part of the name (13.2.5.32)
	}
	for i < end {
		c := text[i]
		if c == '=' || c == '/' || c == '>' || isClassSpace(c) {
			break
		}
		i++
	}
	return a.doc.span(r.start, int32(i))
}

// DataSpan returns the byte range of a text, comment or processing
// instruction node's character data as written in the source, without the
// markup around it. It is absent when the data is not a verbatim slice of the
// source: a character reference was decoded, NUL replaced, or text from more
// than one place was joined. Line-break normalisation does not count; the
// range covers the break as written. It is absent for other kinds of node.
func (n Node) DataSpan() Span {
	absent := Span{-1, -1}
	k := n.Kind()
	if k != TextNode && k != CommentNode && k != ProcessingInstructionNode {
		return absent
	}
	d := n.doc
	r := n.rec()
	if r.start < 0 {
		return absent
	}
	if r.data.n > 0 && r.data.off&(poolBit|chunkBit) == 0 {
		return d.span(int32(r.data.off), int32(r.data.off+r.data.n))
	}
	data := d.strBytes(r.data)
	text := d.text
	s, e := int(r.start), int(r.end)
	if s > e || e > len(text) {
		return absent
	}
	switch k {
	case TextNode:
		if sameAfterNewlines(text[s:e], data) {
			return d.span(int32(s), int32(e))
		}
	case CommentNode:
		// A comment's data sits between its opening and closing markup: "<!--"
		// and "-->" or "--!>", or to the end of input; other bogus comments
		// have shorter delimiters. Take the first reading that reproduces the
		// data.
		for _, c := range [...][2]int{{4, 3}, {4, 4}, {4, 1}, {4, 0}, {2, 1}, {2, 0}, {1, 1}, {1, 0}} {
			if cs, ce := s+c[0], e-c[1]; cs <= ce && sameAfterNewlines(text[cs:ce], data) {
				return d.span(int32(cs), int32(ce))
			}
		}
	}
	return absent
}

// sameAfterNewlines reports whether src, with "\r\n" and "\r" read as "\n"
// (13.2.3.5), equals data.
func sameAfterNewlines(src, data []byte) bool {
	j := 0
	for i := 0; i < len(src); i++ {
		c := src[i]
		if c == '\r' {
			c = '\n'
			if i+1 < len(src) && src[i+1] == '\n' {
				i++
			}
		}
		if j >= len(data) || data[j] != c {
			return false
		}
		j++
	}
	return j == len(data)
}

// Contains reports whether o is n or one of its descendants. Template
// contents are separate trees: a template does not contain its contents.
func (n Node) Contains(o Node) bool {
	if n.doc == nil || n.doc != o.doc {
		return false
	}
	for c := o.id; c >= 0; c = n.doc.nodes[c].parent {
		if c == n.id {
			return true
		}
	}
	return false
}

// RootNode returns the topmost ancestor of n, which is n itself for a node
// with no parent. The root of a template's contents is the contents
// fragment.
func (n Node) RootNode() Node {
	if n.doc == nil {
		return Node{}
	}
	c := n.id
	for p := n.doc.nodes[c].parent; p >= 0; p = n.doc.nodes[c].parent {
		c = p
	}
	return Node{n.doc, c}
}

// IsConnected reports whether n is in a document that was parsed as a
// whole: its root is the document node. Nodes of a fragment, and template
// contents, are not connected.
func (n Node) IsConnected() bool { return n.RootNode().Kind() == DocumentNode }

// DocumentPosition is the bit set [Node.ComparePosition] returns, with the
// DOM Standard's values for the bits of compareDocumentPosition.
type DocumentPosition uint8

// The bits of a [DocumentPosition].
const (
	// PositionDisconnected: the nodes are in different trees.
	PositionDisconnected DocumentPosition = 1 << iota
	// PositionPreceding: the other node comes before this one in tree order.
	PositionPreceding
	// PositionFollowing: the other node comes after this one.
	PositionFollowing
	// PositionContains: the other node is an ancestor of this one.
	PositionContains
	// PositionContainedBy: the other node is a descendant of this one.
	PositionContainedBy
	// PositionImplementationSpecific: the order is arbitrary but consistent,
	// set with PositionDisconnected.
	PositionImplementationSpecific
)

var positionNames = [...]string{"disconnected", "preceding", "following", "contains", "contained-by", "implementation-specific"}

// Has reports whether every bit of q is set in p.
func (p DocumentPosition) Has(q DocumentPosition) bool { return p&q == q }

// String lists the set bits by name, comma separated, in bit order
// ("preceding,contains"); it is "" for no bits.
func (p DocumentPosition) String() string {
	var sb strings.Builder
	for i, name := range positionNames {
		if p&(1<<i) != 0 {
			if sb.Len() > 0 {
				sb.WriteByte(',')
			}
			sb.WriteString(name)
		}
	}
	return sb.String()
}

// ComparePosition describes where o is relative to n, as the DOM's
// compareDocumentPosition does. It is 0 for the same node. Nodes of different
// trees, or of different documents, are disconnected and
// implementation-specific; within one document that order is consistent
// (o and n swap preceding and following). Nodes of different documents, and
// the zero Node, always compare as following.
func (n Node) ComparePosition(o Node) DocumentPosition {
	const apart = PositionDisconnected | PositionImplementationSpecific
	if n.doc == nil || n.doc != o.doc {
		if n.doc == nil && o.doc == nil {
			return 0
		}
		return apart | PositionFollowing
	}
	if n.id == o.id {
		return 0
	}
	nodes := n.doc.nodes
	depth := func(c int32) (d int) {
		for p := nodes[c].parent; p >= 0; p = nodes[p].parent {
			d++
		}
		return
	}
	a, b := n.id, o.id
	da, db := depth(a), depth(b)
	// Bring both to one depth, remembering the branch each came up through.
	ca := int32(-1)
	for ; da > db; da-- {
		ca, a = a, nodes[a].parent
	}
	for ; db > da; db-- {
		b = nodes[b].parent
	}
	if a == b {
		if ca >= 0 { // n was the deeper one: o is its ancestor
			return PositionContains | PositionPreceding
		}
		return PositionContainedBy | PositionFollowing
	}
	for nodes[a].parent != nodes[b].parent {
		a, b = nodes[a].parent, nodes[b].parent
	}
	if nodes[a].parent < 0 {
		// Different roots.
		if o.id < n.id {
			return apart | PositionPreceding
		}
		return apart | PositionFollowing
	}
	// Siblings under one parent: which comes first?
	for c := nodes[a].next; c >= 0; c = nodes[c].next {
		if c == b {
			return PositionFollowing
		}
	}
	return PositionPreceding
}

// Provenance is the set of ways a node came to exist other than being
// written plainly in the source.
type Provenance uint8

// The provenance flags.
const (
	// ProvImplied: the parser inserted the element as if a start tag had been
	// written (html, head, body, tbody, an end tag's missing p or br).
	ProvImplied Provenance = 1 << iota
	// ProvCloned: the element is a copy made by the adoption agency algorithm
	// or by reconstructing the active formatting elements.
	ProvCloned
	// ProvReparented: foster parenting or the adoption agency moved the node.
	ProvReparented
	// ProvAttrsMerged: a later html or body start tag added attributes.
	ProvAttrsMerged
	// ProvSelfClosing: the start tag was written with a solidus.
	ProvSelfClosing
	// ProvMergedText: a text node joined text from tokens that were not next to
	// each other in the source.
	ProvMergedText
	// ProvSynthesized: the node was made with no source of its own and is
	// neither implied nor a formatting clone (a selectedcontent copy, or a
	// node an edit created).
	ProvSynthesized
)

var provNames = [...]string{"implied-start-tag", "cloned", "reparented", "attributes-merged", "self-closing-syntax", "merged-text", "synthesized"}

// Has reports whether every flag of q is set in p.
func (p Provenance) Has(q Provenance) bool { return p&q == q }

// String lists the set flags in kebab case, comma separated, in flag order;
// it is "" for a node written plainly.
func (p Provenance) String() string {
	var sb strings.Builder
	for i, name := range provNames {
		if p&(1<<i) != 0 {
			if sb.Len() > 0 {
				sb.WriteByte(',')
			}
			sb.WriteString(name)
		}
	}
	return sb.String()
}

// Provenance returns how n came to exist other than being written plainly;
// it is 0 for such a node and for the zero Node. [Node.Synthetic],
// [Node.Reparented] and [Node.SelfClosing] read single flags.
func (n Node) Provenance() Provenance {
	if n.doc == nil {
		return 0
	}
	r := n.rec()
	var p Provenance
	pr := n.doc.prov[n.id]
	p |= pr.flags
	// A clone is a new element, not a moved one, although the adoption agency
	// places it where it was moved to.
	if r.flags&flagReparented != 0 && p&ProvCloned == 0 {
		p |= ProvReparented
	}
	if r.flags&flagSelfClosing != 0 {
		p |= ProvSelfClosing
	}
	if r.flags&flagMergedText != 0 {
		p |= ProvMergedText
	}
	if r.flags&flagSynthetic != 0 && p&(ProvImplied|ProvCloned) == 0 {
		p |= ProvSynthesized
	}
	return p
}

// AnchorSpan returns the source range the node's existence is attributed to.
// For a node written in the source it is the start tag of an element and the
// whole construct of any other node. An implied element has the empty range at
// the start of the token that made the parser insert it; a clone has the
// range of the start tag it copies. It is absent for a node with no such
// place (a selectedcontent copy, template contents, the document).
func (n Node) AnchorSpan() Span {
	if n.doc == nil {
		return Span{-1, -1}
	}
	r := n.rec()
	if r.flags&flagSynthetic == 0 {
		if r.kind == ElementNode {
			return n.StartTagSpan()
		}
		return n.Span()
	}
	if pr, ok := n.doc.prov[n.id]; ok && pr.start >= 0 {
		return n.doc.span(pr.start, pr.end)
	}
	return Span{-1, -1}
}

// provRec is the side-table entry for a node with an origin the arena flags
// do not carry.
type provRec struct {
	flags      Provenance
	start, end int32 // source range in decoded text, or -1
}

// noteOrigin records an origin flag for n and, when s >= 0, the source range
// it is attributed to. The parser calls it for the rare nodes that need it.
func (d *Document) noteOrigin(n int32, f Provenance, s, e int32) {
	if d.prov == nil {
		d.prov = make(map[int32]provRec)
	}
	pr, ok := d.prov[n]
	if !ok {
		pr.start, pr.end = -1, -1
	}
	pr.flags |= f
	if s >= 0 {
		pr.start, pr.end = s, e
	}
	d.prov[n] = pr
}

func asciiUpper(s string) string {
	for i := 0; i < len(s); i++ {
		if 'a' <= s[i] && s[i] <= 'z' {
			b := []byte(s)
			for j := i; j < len(b); j++ {
				if 'a' <= b[j] && b[j] <= 'z' {
					b[j] -= 32
				}
			}
			return string(b)
		}
	}
	return s
}

// The flags the parser stores in the side table.
const (
	provImplied     = ProvImplied
	provCloned      = ProvCloned
	provAttrsMerged = ProvAttrsMerged
)
