package onehtml

import (
	"iter"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/encoding"
)

// NodeKind is the kind of a [Node].
type NodeKind uint8

// The kinds of node a parsed document holds.
const (
	// InvalidNode is the kind of the zero Node.
	InvalidNode NodeKind = iota
	// DocumentNode is the root of a document parsed as a whole.
	DocumentNode
	// FragmentNode is the root of a parsed fragment, and the contents of a
	// template element.
	FragmentNode
	// DoctypeNode is a document type declaration.
	DoctypeNode
	// ElementNode is an element.
	ElementNode
	// TextNode is a run of character data.
	TextNode
	// CommentNode is a comment.
	CommentNode
	// ProcessingInstructionNode is a processing instruction, "<?target data?>".
	ProcessingInstructionNode
	// ShadowRootNode is the root of a shadow tree. It has no parent: its link
	// to the rest of the document is its host ([Node.Host]). It is not a child
	// of anything, so walks over the light tree never enter it.
	ShadowRootNode
)

var kindNames = [...]string{"invalid", "document", "fragment", "doctype", "element", "text", "comment", "processing-instruction", "shadow-root"}

// String returns the lower-case name of the kind.
func (k NodeKind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "invalid"
}

// Namespace identifies an element's or attribute's namespace.
type Namespace uint8

// Namespaces. The first three are element namespaces; the others occur on
// attributes the parser adjusts for foreign content.
const (
	// NoNamespace is the namespace of ordinary attributes.
	NoNamespace Namespace = iota
	// HTML is the HTML namespace.
	HTML
	// SVG is the SVG namespace.
	SVG
	// MathML is the MathML namespace.
	MathML
	// XLink is the namespace of xlink: attributes.
	XLink
	// XML is the namespace of xml: attributes.
	XML
	// XMLNS is the namespace of xmlns attributes.
	XMLNS
)

var nsURIs = [...]string{
	"",
	"http://www.w3.org/1999/xhtml",
	"http://www.w3.org/2000/svg",
	"http://www.w3.org/1998/Math/MathML",
	"http://www.w3.org/1999/xlink",
	"http://www.w3.org/XML/1998/namespace",
	"http://www.w3.org/2000/xmlns/",
}

var nsNames = [...]string{"", "html", "svg", "math", "xlink", "xml", "xmlns"}

// URI returns the namespace's URI, or "" for [NoNamespace].
func (n Namespace) URI() string {
	if int(n) < len(nsURIs) {
		return nsURIs[n]
	}
	return ""
}

// String returns the short name: "html", "svg", "math", "xlink", "xml" or
// "xmlns", and "" for [NoNamespace].
func (n Namespace) String() string {
	if int(n) < len(nsNames) {
		return nsNames[n]
	}
	return ""
}

// QuirksMode is a document's compatibility mode, set by its doctype.
type QuirksMode uint8

// The compatibility modes.
const (
	// NoQuirks is standards mode.
	NoQuirks QuirksMode = iota
	// LimitedQuirks is limited-quirks ("almost standards") mode.
	LimitedQuirks
	// Quirks is quirks mode.
	Quirks
)

// String returns "no-quirks", "limited-quirks" or "quirks".
func (q QuirksMode) String() string {
	switch q {
	case LimitedQuirks:
		return "limited-quirks"
	case Quirks:
		return "quirks"
	}
	return "no-quirks"
}

// Span is a half-open byte range [Start, End) of the original input bytes. A
// Span with Start < 0 is absent: the parser made the thing it describes
// without source text for it (an implied <tbody>, for example).
type Span struct{ Start, End int }

// Valid reports whether the span refers to source text.
func (s Span) Valid() bool { return s.Start >= 0 }

// Len returns the length of the span, or 0 when it is absent.
func (s Span) Len() int {
	if s.Start < 0 {
		return 0
	}
	return s.End - s.Start
}

// strRef locates a string either in the decoded source text or in the
// document's pool of materialised text.
type strRef struct {
	off uint32 // flag bits below select the store; otherwise an offset into the decoded text
	n   uint32
}

const (
	poolBit  = 1 << 31 // off is an offset into the document's pool
	chunkBit = 1 << 30 // off is an index into the document's chunks
	refMask  = chunkBit - 1
)

// node flags
const (
	flagSynthetic   uint8 = 1 << iota // made by the parser with no tag in the source
	flagReparented                    // moved by foster parenting or the adoption agency algorithm
	flagSelfClosing                   // the start tag ended with a solidus
	flagHasEndTag                     // an end tag in the source closed the element
	flagOpen                          // on the parser\'s stack of open elements
	flagEdited                        // attributes or text changed by an edit
	flagMoved                         // placed where it is by an edit
	flagMergedText                    // a text node that took in text from a non-adjacent token
)

// node is one record of the arena; Node handles refer to records by index.
type node struct {
	parent, first, last, next, prev int32
	// Source offsets into the decoded text: the start of the node, the end of
	// its start tag, the start of its end tag, and the end of the node. All are
	// -1 for nodes made without source.
	start, openEnd, closeStart, end int32
	data                            strRef // text, comment data
	name                            atom.Atom
	aux                             int32 // template: content fragment; doctype: index in doctypes
	attr                            int32 // index of the first attribute in the document's attrs
	nattr                           uint16
	kind                            NodeKind
	ns                              Namespace
	flags                           uint8
}

// attrRec is an attribute of an element.
type attrRec struct {
	name   atom.Atom
	ns     Namespace
	quote  uint8 // 0 unquoted or no value, '"' or '\''
	hasVal bool
	value  strRef
	// Offsets into the decoded text: the whole attribute, and its value
	// without quotes. -1 when absent.
	start, end, vstart, vend int32
}

type doctypeRec struct {
	name, public, system strRef
	hasPublic, hasSystem bool
	forceQuirks          bool
}

// Document is a parsed HTML document or fragment. It owns the original bytes,
// the decoded text and a flat arena of node records, and is safe for
// concurrent reads.
//
// Make one with [Parse], [ParseBytes] or the fragment forms, or get one from
// [Document.Apply] or [Editor.Commit]. The zero Document and a nil *Document
// are not documents: they have no nodes, every method answers with an empty
// value (the zero Node, no errors, no source) and every edit is refused.
type Document struct {
	source []byte // the original bytes
	text   []byte // source decoded to UTF-8
	omap   *encoding.OffsetMap
	pool   []byte   // materialised text: character references, newline normalisation, case folding
	chunks [][]byte // text nodes that grew while parsing, one growing slice each

	nodes    []node
	attrs    []attrRec
	doctypes []doctypeRec

	dynNames []string
	dynIndex map[string]atom.Atom

	quirks    QuirksMode
	enc       encoding.Encoding
	scripting bool
	xml       bool
	fragment  bool
	errors    []ParseError
	errCount  int

	// prov holds the origin of the few nodes the parser made without a tag of
	// their own (implied elements, clones) or changed afterwards. It is written
	// during the parse only, so snapshots share it.
	prov map[int32]provRec

	// declShadowOff records that the parse did not attach declarative shadow
	// roots, so a re-parse of an edit's output does the same.
	declShadowOff bool
	// slots holds the slot assignment of a document that has shadow roots; it
	// is nil for one without, and fresh for every snapshot an edit makes.
	slots *slotCell

	lin *lineage // shared by every snapshot derived from one parse
	gen int      // number of commits since the parse
}

// Node is a handle to a node of a [Document]. Handles are small values;
// compare them with ==. The zero Node is invalid and every method on it
// returns the zero value of its result.
type Node struct {
	doc *Document
	id  int32
}

func (d *Document) h(id int32) Node {
	if id < 0 {
		return Node{}
	}
	return Node{d, id}
}

func (n Node) rec() *node { return &n.doc.nodes[n.id] }

// Index returns the node's position in its document's arena. Snapshots made
// by successive commits keep a surviving node's index and never reuse the
// index of a removed one, so it can key side tables across a chain of
// snapshots; it is not an index among siblings. It is -1 for the zero Node.
func (n Node) Index() int {
	if n.doc == nil {
		return -1
	}
	return int(n.id)
}

// Valid reports whether n refers to a node.
func (n Node) Valid() bool { return n.doc != nil }

// Document returns the document that owns n.
func (n Node) Document() *Document { return n.doc }

// Kind returns the kind of the node.
func (n Node) Kind() NodeKind {
	if n.doc == nil {
		return InvalidNode
	}
	return n.rec().kind
}

// IsElement reports whether n is an element.
func (n Node) IsElement() bool { return n.Kind() == ElementNode }

// Name returns an element's local name: lower-case for HTML elements, and as
// the standard's adjusted case for SVG and MathML ("foreignObject"). It is
// the empty string for other kinds of node.
func (n Node) Name() string {
	if n.Kind() != ElementNode {
		return ""
	}
	return n.doc.atomString(n.rec().name)
}

// Namespace returns an element's namespace. It is [NoNamespace] for other
// kinds of node.
func (n Node) Namespace() Namespace {
	if n.Kind() != ElementNode {
		return NoNamespace
	}
	return n.rec().ns
}

// Is reports whether n is an HTML element with the given lower-case name.
func (n Node) Is(name string) bool {
	return n.Kind() == ElementNode && n.rec().ns == HTML && n.doc.atomString(n.rec().name) == name
}

// Parent returns the parent, or the zero Node for a root.
func (n Node) Parent() Node {
	if n.doc == nil {
		return Node{}
	}
	return n.doc.h(n.rec().parent)
}

// FirstChild returns the first child, or the zero Node.
func (n Node) FirstChild() Node {
	if n.doc == nil {
		return Node{}
	}
	return n.doc.h(n.rec().first)
}

// LastChild returns the last child, or the zero Node.
func (n Node) LastChild() Node {
	if n.doc == nil {
		return Node{}
	}
	return n.doc.h(n.rec().last)
}

// NextSibling returns the next sibling, or the zero Node.
func (n Node) NextSibling() Node {
	if n.doc == nil {
		return Node{}
	}
	return n.doc.h(n.rec().next)
}

// PrevSibling returns the previous sibling, or the zero Node.
func (n Node) PrevSibling() Node {
	if n.doc == nil {
		return Node{}
	}
	return n.doc.h(n.rec().prev)
}

// Children iterates over the children in document order. A template
// element's children are those of its contents; see [Node.TemplateContent].
func (n Node) Children() iter.Seq[Node] {
	return func(yield func(Node) bool) {
		if n.doc == nil {
			return
		}
		for c := n.rec().first; c >= 0; c = n.doc.nodes[c].next {
			if !yield(Node{n.doc, c}) {
				return
			}
		}
	}
}

// Descendants iterates over all descendants, depth first in document order,
// without recursion. It does not enter template contents.
func (n Node) Descendants() iter.Seq[Node] {
	return func(yield func(Node) bool) {
		if n.doc == nil {
			return
		}
		nodes := n.doc.nodes
		c := nodes[n.id].first
		for c >= 0 {
			if !yield(Node{n.doc, c}) {
				return
			}
			if f := nodes[c].first; f >= 0 {
				c = f
				continue
			}
			for c >= 0 && c != n.id && nodes[c].next < 0 {
				c = nodes[c].parent
			}
			if c < 0 || c == n.id {
				return
			}
			c = nodes[c].next
		}
	}
}

// Ancestors iterates from the parent up to the root.
func (n Node) Ancestors() iter.Seq[Node] {
	return func(yield func(Node) bool) {
		if n.doc == nil {
			return
		}
		for p := n.rec().parent; p >= 0; p = n.doc.nodes[p].parent {
			if !yield(Node{n.doc, p}) {
				return
			}
		}
	}
}

// TemplateContent returns the contents fragment of a template element. The
// result is invalid for any other node.
func (n Node) TemplateContent() Node {
	if n.Kind() != ElementNode {
		return Node{}
	}
	r := n.rec()
	if r.ns != HTML || r.name != atom.Template || r.aux <= 0 || n.doc.nodes[r.aux].kind == ShadowRootNode {
		return Node{}
	}
	return n.doc.h(r.aux)
}

// Data returns the character data of a text or comment node, or the data of a
// processing instruction, and "" for other kinds.
func (n Node) Data() string {
	if k := n.Kind(); k != TextNode && k != CommentNode && k != ProcessingInstructionNode {
		return ""
	}
	return n.doc.str(n.rec().data)
}

// TextContent returns the concatenated data of all text descendants of an
// element, document or fragment, and the data of a text or comment node.
func (n Node) TextContent() string {
	switch n.Kind() {
	case TextNode, CommentNode, ProcessingInstructionNode:
		return n.Data()
	case InvalidNode, DoctypeNode:
		return ""
	}
	var sb strings.Builder
	for d := range n.Descendants() {
		if d.Kind() == TextNode {
			sb.Write(n.doc.strBytes(d.rec().data))
		}
	}
	return sb.String()
}

// PITarget returns the target of a processing instruction, and "" for other
// kinds of node.
func (n Node) PITarget() string {
	if n.Kind() != ProcessingInstructionNode {
		return ""
	}
	return n.doc.atomString(n.rec().name)
}

// DoctypeInfo describes a doctype node.
type DoctypeInfo struct {
	Name                 string
	PublicID, SystemID   string
	HasPublic, HasSystem bool
	ForceQuirks          bool
}

// Doctype returns the name and identifiers of a doctype node, and false for
// any other kind of node.
func (n Node) Doctype() (DoctypeInfo, bool) {
	if n.Kind() != DoctypeNode {
		return DoctypeInfo{}, false
	}
	r := n.doc.doctypes[n.rec().aux]
	return DoctypeInfo{
		Name:     n.doc.str(r.name),
		PublicID: n.doc.str(r.public), SystemID: n.doc.str(r.system),
		HasPublic: r.hasPublic, HasSystem: r.hasSystem, ForceQuirks: r.forceQuirks,
	}, true
}

// Span returns the node's byte range in the original input: for an element,
// from the start tag to the end of the end tag (or to where parsing closed
// it). It is absent for nodes the parser made without source.
func (n Node) Span() Span {
	if n.doc == nil {
		return Span{-1, -1}
	}
	r := n.rec()
	return n.doc.span(r.start, r.end)
}

// StartTagSpan returns the byte range of an element's start tag.
func (n Node) StartTagSpan() Span {
	if n.Kind() != ElementNode {
		return Span{-1, -1}
	}
	r := n.rec()
	return n.doc.span(r.start, r.openEnd)
}

// EndTagSpan returns the byte range of an element's end tag. It is absent
// when the element has none in the source (void elements, implied closes).
func (n Node) EndTagSpan() Span {
	if n.Kind() != ElementNode || n.rec().closeStart < 0 {
		return Span{-1, -1}
	}
	r := n.rec()
	return n.doc.span(r.closeStart, r.end)
}

// Synthetic reports whether the parser created the node with no tag of its
// own in the source: an implied html, head, body or tbody, or an element
// recreated by the adoption agency algorithm.
func (n Node) Synthetic() bool { return n.doc != nil && n.rec().flags&flagSynthetic != 0 }

// Reparented reports whether foster parenting or the adoption agency
// algorithm moved the node away from where the source puts it.
func (n Node) Reparented() bool { return n.doc != nil && n.rec().flags&flagReparented != 0 }

// SelfClosing reports whether an element's start tag ended with a solidus.
func (n Node) SelfClosing() bool { return n.doc != nil && n.rec().flags&flagSelfClosing != 0 }

// Attr is a handle to an attribute of an element.
type Attr struct {
	doc *Document
	idx int32
}

func (a Attr) rec() *attrRec { return &a.doc.attrs[a.idx] }

// Valid reports whether a refers to an attribute; the zero Attr is invalid and
// every method of it answers with an empty value.
func (a Attr) Valid() bool { return a.doc != nil }

// Name returns the attribute's local name, lower-case for HTML attributes.
func (a Attr) Name() string {
	if a.doc == nil {
		return ""
	}
	return a.doc.atomString(a.rec().name)
}

// Namespace returns the attribute's namespace: [NoNamespace], or [XLink],
// [XML] or [XMLNS] for the foreign attributes the standard adjusts.
func (a Attr) Namespace() Namespace {
	if a.doc == nil {
		return NoNamespace
	}
	return a.rec().ns
}

// Value returns the attribute's value with character references decoded.
func (a Attr) Value() string {
	if a.doc == nil {
		return ""
	}
	return a.doc.str(a.rec().value)
}

// HasValue reports whether the source gave the attribute a value (as
// opposed to a bare name).
func (a Attr) HasValue() bool { return a.doc != nil && a.rec().hasVal }

// Quote returns the quote character that delimited the value in the source,
// '"' or '\”, or 0.
func (a Attr) Quote() byte {
	if a.doc == nil {
		return 0
	}
	return a.rec().quote &^ attrEdited
}

// Edited reports whether an edit gave the attribute a new value; the spans
// still describe the value in the source.
func (a Attr) Edited() bool { return a.doc != nil && a.rec().quote&attrEdited != 0 }

// Span returns the byte range of the whole attribute, name through the
// closing quote. It is absent for the zero Attr.
func (a Attr) Span() Span {
	if a.doc == nil {
		return Span{-1, -1}
	}
	r := a.rec()
	return a.doc.span(r.start, r.end)
}

// ValueSpan returns the byte range of the value without its quotes. It is
// absent for the zero Attr.
func (a Attr) ValueSpan() Span {
	if a.doc == nil {
		return Span{-1, -1}
	}
	r := a.rec()
	return a.doc.span(r.vstart, r.vend)
}

// AttrCount returns the number of attributes of an element.
func (n Node) AttrCount() int {
	if n.Kind() != ElementNode {
		return 0
	}
	return int(n.rec().nattr)
}

// Attrs iterates over an element's attributes in source order.
func (n Node) Attrs() iter.Seq[Attr] {
	return func(yield func(Attr) bool) {
		if n.Kind() != ElementNode {
			return
		}
		r := n.rec()
		for i := int32(0); i < int32(r.nattr); i++ {
			if !yield(Attr{n.doc, r.attr + i}) {
				return
			}
		}
	}
}

// Attribute returns the attribute with the given name and no namespace.
// For an HTML element the name is compared ASCII case-insensitively, unless
// the document was parsed with [WithXML].
func (n Node) Attribute(name string) (Attr, bool) {
	if n.Kind() != ElementNode {
		return Attr{}, false
	}
	r := n.rec()
	fold := r.ns == HTML && !n.doc.xml
	for i := int32(0); i < int32(r.nattr); i++ {
		a := &n.doc.attrs[r.attr+i]
		if a.ns == NoNamespace {
			an := n.doc.atomString(a.name)
			if an == name || (fold && equalFold(an, name)) {
				return Attr{n.doc, r.attr + i}, true
			}
		}
	}
	return Attr{}, false
}

// Get returns the value of the named attribute, and whether it is present.
func (n Node) Get(name string) (string, bool) {
	a, ok := n.Attribute(name)
	if !ok {
		return "", false
	}
	return a.Value(), true
}

// Has reports whether the element has the named attribute.
func (n Node) Has(name string) bool { _, ok := n.Attribute(name); return ok }

// equalFold compares two strings ignoring ASCII case only.
func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if x != y {
			if 'A' <= x && x <= 'Z' {
				x += 32
			}
			if 'A' <= y && y <= 'Z' {
				y += 32
			}
			if x != y {
				return false
			}
		}
	}
	return true
}

// empty reports whether d is nil or a zero Document, which has no nodes.
func (d *Document) empty() bool { return d == nil || len(d.nodes) == 0 }

// Root returns the document node, or for a fragment the fragment root. It is
// the zero Node for a nil or zero Document.
func (d *Document) Root() Node {
	if d.empty() {
		return Node{}
	}
	return Node{d, 0}
}

// IsFragment reports whether the document came from fragment parsing.
func (d *Document) IsFragment() bool { return d != nil && d.fragment }

// Len returns the number of nodes, template contents included.
func (d *Document) Len() int {
	if d == nil {
		return 0
	}
	return len(d.nodes)
}

// QuirksMode returns the compatibility mode the doctype selected.
func (d *Document) QuirksMode() QuirksMode {
	if d == nil {
		return NoQuirks
	}
	return d.quirks
}

// Encoding returns the standard name of the encoding the bytes were decoded
// with, for example "UTF-8" or "windows-1252".
func (d *Document) Encoding() string {
	if d.empty() {
		return ""
	}
	return d.enc.Name()
}

// XML reports whether the document was parsed with [WithXML]: attribute names
// keep their case and are compared exactly.
func (d *Document) XML() bool { return d != nil && d.xml }

// Scripting reports the scripting flag the document was parsed with.
func (d *Document) Scripting() bool { return d != nil && d.scripting }

// Source returns the original input bytes. The caller must not modify them.
func (d *Document) Source() []byte {
	if d == nil {
		return nil
	}
	return d.source
}

// Text returns the input decoded to UTF-8, which is where the parser read
// its text from. It equals [Document.Source] for UTF-8 input without a byte
// order mark or invalid sequences. The caller must not modify it.
func (d *Document) Text() []byte {
	if d == nil {
		return nil
	}
	return d.text
}

// SourceOffset maps an offset in [Document.Text] to an offset in
// [Document.Source].
func (d *Document) SourceOffset(textOffset int) int {
	if d.empty() {
		return 0
	}
	return d.omap.Source(textOffset)
}

// DocumentElement returns the html element child of the document root.
func (d *Document) DocumentElement() Node {
	for c := range d.Root().Children() {
		if c.Kind() == ElementNode {
			return c
		}
	}
	return Node{}
}

// Head returns the head element of a document, or the zero Node.
func (d *Document) Head() Node { return d.htmlChild(atom.Head) }

// Body returns the body element of a document (a frameset also counts), or
// the zero Node.
func (d *Document) Body() Node {
	if b := d.htmlChild(atom.Body); b.Valid() {
		return b
	}
	return d.htmlChild(atom.Frameset)
}

func (d *Document) htmlChild(a atom.Atom) Node {
	root := d.DocumentElement()
	for c := range root.Children() {
		if c.Kind() == ElementNode && c.rec().ns == HTML && c.rec().name == a {
			return c
		}
	}
	return Node{}
}

// Doctype returns the document's doctype node, or the zero Node.
func (d *Document) Doctype() Node {
	for c := range d.Root().Children() {
		if c.Kind() == DoctypeNode {
			return c
		}
	}
	return Node{}
}

// Nodes iterates over every node under the root (not template contents), in
// document order.
func (d *Document) Nodes() iter.Seq[Node] { return d.Root().Descendants() }

func (d *Document) span(s, e int32) Span {
	if s < 0 {
		return Span{-1, -1}
	}
	return Span{d.omap.Source(int(s)), d.omap.Source(int(e))}
}

// --- strings and names ---

func (d *Document) strBytes(r strRef) []byte {
	switch {
	case r.off&poolBit != 0:
		o := r.off &^ poolBit
		return d.pool[o : o+r.n]
	case r.off&chunkBit != 0:
		return d.chunks[r.off&refMask][:r.n]
	}
	return d.text[r.off : r.off+r.n]
}

func (d *Document) str(r strRef) string { return string(d.strBytes(r)) }

// materialise copies b into the pool and returns its reference.
func (d *Document) materialise(b []byte) strRef {
	o := len(d.pool)
	d.pool = append(d.pool, b...)
	return strRef{uint32(o) | poolBit, uint32(len(b))}
}

// srcRef references decoded text [s, e) directly.
func srcRef(s, e int) strRef { return strRef{uint32(s), uint32(e - s)} }

// appendStr appends b to the string r. A string that continues the source
// text stays a reference to it; any other grows in a chunk of its own, so that
// repeated appends cost amortised constant time however the text nodes
// interleave.
func (d *Document) appendStr(r strRef, b []byte, srcStart, srcEnd int) strRef {
	if len(b) == 0 {
		return r
	}
	if r.off&(poolBit|chunkBit) == 0 && srcStart >= 0 && int(r.off+r.n) == srcStart && srcEnd-srcStart == len(b) {
		r.n += uint32(len(b))
		return r
	}
	if r.off&chunkBit != 0 {
		i := r.off & refMask
		d.chunks[i] = append(d.chunks[i], b...)
		r.n += uint32(len(b))
		return r
	}
	old := d.strBytes(r)
	c := make([]byte, 0, 2*(len(old)+len(b)))
	c = append(c, old...)
	c = append(c, b...)
	d.chunks = append(d.chunks, c)
	return strRef{uint32(len(d.chunks)-1) | chunkBit, uint32(len(c))}
}

func (d *Document) atomString(a atom.Atom) string {
	if a < atom.Count {
		return a.String()
	}
	return d.dynNames[a-atom.Count]
}

// intern returns the atom for name, adding a dynamic atom if needed.
func (d *Document) intern(name []byte) atom.Atom {
	if a := atom.Lookup(name); a != 0 {
		return a
	}
	if a, ok := d.dynIndex[string(name)]; ok {
		return a
	}
	return d.addDyn(string(name))
}

func (d *Document) internString(name string) atom.Atom {
	if a := atom.LookupString(name); a != 0 {
		return a
	}
	if a, ok := d.dynIndex[name]; ok {
		return a
	}
	return d.addDyn(name)
}

func (d *Document) addDyn(s string) atom.Atom {
	if d.dynIndex == nil {
		d.dynIndex = make(map[string]atom.Atom)
	}
	a := atom.Count + atom.Atom(len(d.dynNames))
	d.dynNames = append(d.dynNames, s)
	d.dynIndex[s] = a
	return a
}

// --- arena construction (used by the parser) ---

func (d *Document) newNode(kind NodeKind) int32 {
	d.nodes = append(d.nodes, node{
		parent: -1, first: -1, last: -1, next: -1, prev: -1,
		start: -1, openEnd: -1, closeStart: -1, end: -1, kind: kind, aux: -1, attr: -1,
	})
	return int32(len(d.nodes) - 1)
}

// appendChild makes child the last child of parent.
func (d *Document) appendChild(parent, child int32) {
	p := &d.nodes[parent]
	c := &d.nodes[child]
	c.parent = parent
	c.prev = p.last
	c.next = -1
	if p.last >= 0 {
		d.nodes[p.last].next = child
	} else {
		p.first = child
	}
	p.last = child
}

// insertBefore inserts child under parent before ref; ref < 0 appends.
func (d *Document) insertBefore(parent, child, ref int32) {
	if ref < 0 {
		d.appendChild(parent, child)
		return
	}
	c := &d.nodes[child]
	r := &d.nodes[ref]
	c.parent = parent
	c.next = ref
	c.prev = r.prev
	if r.prev >= 0 {
		d.nodes[r.prev].next = child
	} else {
		d.nodes[parent].first = child
	}
	r.prev = child
}

// detach removes n from its parent.
func (d *Document) detach(n int32) {
	c := &d.nodes[n]
	if c.parent < 0 {
		return
	}
	p := &d.nodes[c.parent]
	if c.prev >= 0 {
		d.nodes[c.prev].next = c.next
	} else {
		p.first = c.next
	}
	if c.next >= 0 {
		d.nodes[c.next].prev = c.prev
	} else {
		p.last = c.prev
	}
	c.parent, c.prev, c.next = -1, -1, -1
}
