package onehtml

import (
	"bytes"
	"errors"
	"io"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/encoding"
)

// Default limits; see [Limits].
const (
	defaultMaxInput      = 64 << 20
	defaultMaxDepth      = 4096
	defaultMaxFormat     = 1024
	defaultMaxAttrs      = 4096
	defaultMaxNodes      = 4 << 20
	defaultMaxErrors     = 1000
	defaultMaxTotalAttrs = 8 << 20
	defaultMaxRuns       = 16 << 20
)

// Limits bound what the parser accepts from untrusted input. A zero field
// selects the default; a negative field removes that limit. A limit that is
// exceeded makes the parse fail with a [*LimitError]; the check comes before
// the work it guards, so a hostile input cannot make the parser allocate past
// it (the node limit can be overshot by at most the size of the list of
// active formatting elements, which the node limit itself bounds).
type Limits struct {
	// MaxInputBytes is the largest input read, in bytes. Default 64 MiB.
	MaxInputBytes int
	// MaxDepth is the deepest nesting of open elements, html and body
	// included. Default 4096.
	MaxDepth int
	// MaxFormattingElements is the longest list of active formatting
	// elements. Default 1024.
	MaxFormattingElements int
	// MaxAttributes is the most attributes one tag may have, duplicates
	// counted. Default 4096; 65535 is the most any setting allows.
	MaxAttributes int
	// MaxTotalAttributes is the most attributes all elements of a document
	// may have together, the copies made when active formatting elements
	// are reconstructed included. Default 8,388,608.
	MaxTotalAttributes int
	// MaxOffsetRuns is the most runs the map from decoded text back to the
	// input bytes may have. Input in UTF-8 needs one run however much
	// non-ASCII text it holds; other encodings need a run for each
	// character whose width changes in decoding. Default 16,777,216.
	MaxOffsetRuns int
	// MaxNodes is the most nodes a document may have, text and template
	// contents included. Default 4,194,304.
	MaxNodes int
	// MaxErrors is the most parse errors recorded; later ones are counted in
	// [Document.ErrorCount] but not kept. Default 1000.
	MaxErrors int
}

type config struct {
	scripting     bool
	xml           bool
	transport     string
	maxInput      int
	maxDepth      int
	maxAttrs      int
	maxNodes      int
	maxErrors     int
	maxFormat     int
	maxTotalAttrs int
	maxRuns       int
	contentType   string
	defaultEnc    string
	prescan       int
	noDeclShadow  bool
}

// ParseOption configures a parse.
type ParseOption func(*config)

// WithScripting sets the parser's scripting flag, which decides how noscript
// content parses: as markup (the default, false) or as raw text (true, as in
// a browser that runs script). The library never runs script either way.
func WithScripting(enabled bool) ParseOption { return func(c *config) { c.scripting = enabled } }

// WithXML says the input is an XML document, an XHTML page for instance, that
// is read with the HTML parsing algorithm: this library has no XML parser. The
// document keeps what that algorithm gives (element names in lower case, no
// namespace prefixes, HTML error recovery), with one difference where case
// matters: attribute names keep the case they were written in, and every
// lookup of an attribute by name ([Node.Attribute], [Node.Get], attribute
// selectors, attr() in style sheets) compares it exactly, as in an XML
// document, not ignoring ASCII case as for an HTML element. Attribute values
// that HTML compares ignoring case in selectors are compared exactly too.
// [Document.XML] reports the flag. It is false by default, and fragments
// parsed for an edit take the flag of their document.
func WithXML(enabled bool) ParseOption { return func(c *config) { c.xml = enabled } }

// WithDeclarativeShadowRoots sets whether the parser attaches a shadow root
// for a <template> that has a shadowrootmode attribute (HTML Standard,
// 13.2.6.4.4, "in head", the template start tag). It is true by default, as
// for a page a browser navigates to. With false the template is an ordinary
// template element, as when the markup is parsed for innerHTML. A template
// attaches only when its parent, the current node, is an HTML element that
// can host a shadow root (article, aside, blockquote, body, div, footer,
// h1 to h6, header, main, nav, p, section, span, or a valid custom element
// name) and has no shadow root yet, and the mode is "open" or "closed"
// (ASCII case-insensitive). Anything else leaves an ordinary template. In
// fragment parsing the template directly under the context never attaches.
func WithDeclarativeShadowRoots(enabled bool) ParseOption {
	return func(c *config) { c.noDeclShadow = !enabled }
}

// WithEncoding names the encoding the transport layer declared (the charset
// of a Content-Type header), by any label of the Encoding Standard. It is
// certain: a <meta> cannot change it, though a byte order mark still wins. It
// also ranks above the charset of [WithContentType].
// An unknown label is ignored. Fragment parsing always reads UTF-8 and
// ignores this option.
func WithEncoding(label string) ParseOption { return func(c *config) { c.transport = label } }

// WithContentType gives the transport's Content-Type header. A charset
// parameter that names a known encoding is certain, as [WithEncoding]'s label
// is, but ranks below it: the header is used only when no usable
// [WithEncoding] label is given. Parameter names and encoding labels are
// matched ignoring ASCII case, and the value may be quoted. A header with no
// charset, or an unknown one, is ignored.
func WithContentType(header string) ParseOption { return func(c *config) { c.contentType = header } }

// WithDefaultEncoding names the encoding used when nothing decides: no byte
// order mark, no transport charset and no <meta> in the prescan. The default
// is windows-1252, as the standard recommends for unlabelled content; a
// <meta> met later while parsing still replaces it. An unknown label is
// ignored. Fragment parsing ignores it.
func WithDefaultEncoding(label string) ParseOption { return func(c *config) { c.defaultEnc = label } }

// WithPrescanLimit sets how many bytes the <meta> prescan reads. The default
// is 1024, the standard's number; a value of zero or less selects it. A
// <meta> beyond the limit is still honoured when the parser meets it, which
// restarts the parse with that encoding.
func WithPrescanLimit(n int) ParseOption { return func(c *config) { c.prescan = n } }

// WithLimits replaces the limits; see [Limits] for the defaults.
func WithLimits(l Limits) ParseOption {
	return func(c *config) {
		c.maxInput, c.maxDepth, c.maxAttrs, c.maxNodes, c.maxErrors =
			l.MaxInputBytes, l.MaxDepth, l.MaxAttributes, l.MaxNodes, l.MaxErrors
		c.maxFormat, c.maxTotalAttrs, c.maxRuns = l.MaxFormattingElements, l.MaxTotalAttributes, l.MaxOffsetRuns
	}
}

func newConfig(opts []ParseOption) *config {
	c := &config{}
	for _, o := range opts {
		if o != nil {
			o(c)
		}
	}
	def := func(v *int, d int) {
		switch {
		case *v == 0:
			*v = d
		case *v < 0:
			*v = -1
		}
	}
	def(&c.maxInput, defaultMaxInput)
	def(&c.maxDepth, defaultMaxDepth)
	def(&c.maxAttrs, defaultMaxAttrs)
	def(&c.maxNodes, defaultMaxNodes)
	def(&c.maxErrors, defaultMaxErrors)
	def(&c.maxFormat, defaultMaxFormat)
	def(&c.maxTotalAttrs, defaultMaxTotalAttrs)
	def(&c.maxRuns, defaultMaxRuns)
	if c.maxAttrs > 65535 || c.maxAttrs < 0 {
		c.maxAttrs = 65535
	}
	return c
}

// FragmentContext is the context element of the fragment parsing algorithm:
// the element the markup is parsed as if it were the content of.
type FragmentContext struct {
	// Namespace of the context element: HTML, SVG or MathML.
	Namespace Namespace
	// Name is the context element's local name, for example "div" or "td".
	Name string
	// InsideForm says the context element is, or is inside, a form element:
	// a form start tag in the fragment is then ignored, as the standard says
	// for the form element pointer.
	InsideForm bool
	// IntegrationPoint says the context element, a MathML annotation-xml, is
	// an HTML integration point (its encoding attribute is text/html or
	// application/xhtml+xml). SVG foreignObject, desc and title are integration
	// points by name and need no flag.
	IntegrationPoint bool
	// QuirksMode is the quirks mode of the context element's document; the
	// zero value is [NoQuirks].
	QuirksMode QuirksMode
}

var errNilReader = errors.New("onehtml: nil reader")

// Parse reads all of r and parses it as an HTML document, as a browser
// does: the encoding is found from a byte order mark, the options or a
// <meta> declaration, and the tree is built by the HTML standard's parsing
// algorithm, whose error recovery accepts any input. Parse errors are
// recorded in [Document.Errors] and never fail the parse. Parse fails only
// when r is nil, reading r fails or the input exceeds a [Limits] limit.
func Parse(r io.Reader, opts ...ParseOption) (*Document, error) {
	if r == nil {
		return nil, errNilReader
	}
	cfg := newConfig(opts)
	src, err := readAll(r, cfg.maxInput)
	if err != nil {
		return nil, err
	}
	return parseBytes(src, cfg, nil)
}

// ParseBytes is like [Parse] for input already in memory. The document keeps
// b; the caller must not modify it afterwards.
func ParseBytes(b []byte, opts ...ParseOption) (*Document, error) {
	cfg := newConfig(opts)
	if cfg.maxInput >= 0 && len(b) > cfg.maxInput {
		return nil, &LimitError{LimitInputSize, cfg.maxInput}
	}
	return parseBytes(b, cfg, nil)
}

// ParseFragment reads all of r as UTF-8 markup and parses it as the HTML
// fragment parsing algorithm does for the given context element. The
// returned document's root is a fragment node whose children are the parsed
// nodes.
func ParseFragment(r io.Reader, ctx FragmentContext, opts ...ParseOption) (*Document, error) {
	if r == nil {
		return nil, errNilReader
	}
	cfg := newConfig(opts)
	src, err := readAll(r, cfg.maxInput)
	if err != nil {
		return nil, err
	}
	return parseBytes(src, cfg, &ctx)
}

// ParseFragmentBytes is like [ParseFragment] for input already in memory.
func ParseFragmentBytes(b []byte, ctx FragmentContext, opts ...ParseOption) (*Document, error) {
	cfg := newConfig(opts)
	if cfg.maxInput >= 0 && len(b) > cfg.maxInput {
		return nil, &LimitError{LimitInputSize, cfg.maxInput}
	}
	return parseBytes(b, cfg, &ctx)
}

func readAll(r io.Reader, max int) ([]byte, error) {
	if max < 0 {
		return io.ReadAll(r)
	}
	b, err := io.ReadAll(io.LimitReader(r, int64(max)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > max {
		return nil, &LimitError{LimitInputSize, max}
	}
	return b, nil
}

func parseBytes(src []byte, cfg *config, frag *FragmentContext) (doc *Document, err error) {
	// A panic here is a bug in this package, never a property of the input.
	// It is reported as an [*InternalError] rather than crashing the caller,
	// so that it is visible and cannot be mistaken for a parse result.
	defer func() {
		if r := recover(); r != nil {
			doc, err = nil, &InternalError{Value: r}
		}
	}()
	var enc encoding.Encoding
	var conf encoding.Confidence
	if frag != nil {
		enc, conf = encoding.Utf8, encoding.Certain
	} else {
		enc, conf, _ = encoding.SniffWith(src, encoding.SniffOptions{
			Override: cfg.transport, ContentType: cfg.contentType, Default: cfg.defaultEnc, PrescanLimit: cfg.prescan})
	}
	for {
		var p *parser
		doc, p, err = newDocParser(src, cfg, enc, frag)
		if err != nil {
			return nil, err
		}
		p.tentative = conf == encoding.Tentative && frag == nil
		p.run()
		if p.limit != nil {
			return nil, p.limit
		}
		if p.wantEnc {
			enc, conf = p.restart, encoding.Certain
			continue
		}
		p.finish()
		if p.nroots > 0 {
			doc.slots = &slotCell{}
		}
		doc.updateSelectedContent()
		return doc, nil
	}
}

func newDocParser(src []byte, cfg *config, enc encoding.Encoding, frag *FragmentContext) (*Document, *parser, error) {
	text, omap, over := encoding.DecodeLimit(enc, src, cfg.maxRuns)
	if over {
		return nil, nil, &LimitError{LimitOffsetRuns, cfg.maxRuns}
	}
	d := &Document{source: src, text: text, omap: omap, enc: enc, scripting: cfg.scripting, xml: cfg.xml, declShadowOff: cfg.noDeclShadow, lin: &lineage{}}
	// Size the arena from the number of tags: real markup has about 1.4 nodes
	// per "<" (elements, and the text between them). Growing by doubling
	// would copy the arena and allocate twice what it holds. The estimate is
	// bounded by the input length and the node limit, so hostile input
	// cannot make the up-front allocation larger than the work allows.
	est := bytes.Count(text, []byte{'<'})
	est += est / 2
	est = min(est, len(text)/4)
	if cfg.maxNodes >= 0 {
		est = min(est, cfg.maxNodes)
	}
	d.nodes = make([]node, 0, 16+est)
	d.newNode(DocumentNode)
	p := &parser{doc: d, cfg: cfg, head: -1, form: -1, ctx: -1, framesetOK: true, curEnc: enc}
	p.errs.max = cfg.maxErrors
	p.tk = newTokenizer(text, &p.errs)
	p.tk.maxAttrs = cfg.maxAttrs
	p.tk.keepAttrCase = cfg.xml
	if frag != nil {
		d.fragment = true
		p.initFragment(frag)
	}
	return d, p, nil
}

// initFragment sets up the parser for the fragment case (13.4).
func (p *parser) initFragment(f *FragmentContext) {
	d := p.doc
	ns := f.Namespace
	if ns != SVG && ns != MathML {
		ns = HTML
	}
	name := d.internString(foldName(f.Name, ns))
	ctx := d.newNode(ElementNode)
	d.nodes[ctx].ns, d.nodes[ctx].name = ns, name
	d.nodes[ctx].flags |= flagSynthetic
	if ns == HTML && name == atom.Template {
		c := d.newNode(FragmentNode)
		d.nodes[ctx].aux = c
	}
	if ns == MathML && name == atom.AnnotationXml && f.IntegrationPoint {
		// The parser decides integration points from the element's encoding
		// attribute, so give the synthetic context the one that makes it so.
		first := int32(len(d.attrs))
		d.attrs = append(d.attrs, attrRec{name: d.internString("encoding"), hasVal: true,
			value: d.materialise([]byte("text/html")), start: -1, end: -1, vstart: -1, vend: -1})
		d.nodes[ctx].attr, d.nodes[ctx].nattr = first, 1
	}
	if f.QuirksMode == Quirks || f.QuirksMode == LimitedQuirks {
		d.quirks = f.QuirksMode
	}
	p.ctx = ctx
	if ns == HTML {
		switch name {
		case atom.Title, atom.Textarea:
			p.tk.state = stRCDATA
		case atom.Style, atom.Xmp, atom.Iframe, atom.Noembed, atom.Noframes:
			p.tk.state = stRAWTEXT
		case atom.Script:
			p.tk.state = stScriptData
		case atom.Noscript:
			if p.cfg.scripting {
				p.tk.state = stRAWTEXT
			}
		case atom.Plaintext:
			p.tk.state = stPLAINTEXT
		case atom.Form:
			p.form = ctx
		}
	}
	if f.InsideForm && p.form < 0 {
		p.form = ctx
	}
	root := d.newNode(ElementNode)
	d.nodes[root].ns, d.nodes[root].name = HTML, atom.Html
	d.nodes[root].flags |= flagSynthetic
	d.appendChild(0, root)
	p.stack = append(p.stack, root)
	p.markOpen(root)
	if ns == HTML && name == atom.Template {
		p.tmplModes = append(p.tmplModes, imInTemplate)
	}
	p.resetMode()
}

// foldName lower-cases an HTML context name, as the parser would have.
func foldName(s string, ns Namespace) string {
	if ns != HTML {
		return s
	}
	b := []byte(s)
	for i, c := range b {
		b[i] = lowerASCII(c)
	}
	return string(b)
}

// run is the parser's main loop: it pulls tokens from the tokenizer and feeds
// the tree builder until the end of input or a stop.
func (p *parser) run() {
	tk := p.tk
	for !p.stopped {
		if len(p.stack) > 0 {
			tk.allowCDATA = p.doc.nodes[p.adjustedCurrent()].ns != HTML
		}
		tk.next()
		if tk.limit != nil {
			p.limit = tk.limit
			return
		}
		tok := &tk.tok
		p.tok = tok
		skip := p.skipLF
		p.skipLF = false
		switch tok.kind {
		case tokChars:
			p.chars(skip)
		case tokEOF:
			p.kind = tokEOF
			p.tag = 0
			p.feed()
			p.stopped = true
		default:
			p.kind = tok.kind
			p.tag = 0
			if tok.kind == tokStart || tok.kind == tokEnd {
				p.tag = atom.Lookup(tok.name)
			}
			p.feed()
		}
		if p.cfg.maxNodes >= 0 && len(p.doc.nodes) > p.cfg.maxNodes && p.limit == nil {
			p.limit = &LimitError{LimitNodes, p.cfg.maxNodes}
			p.stopped = true
		}
	}
}

// chars feeds a character token to the tree builder in runs of one class:
// white space, NUL or anything else.
func (p *parser) chars(skipLF bool) {
	tok := p.tok
	data := tok.data
	start := tok.start
	if skipLF && len(data) > 0 && data[0] == '\n' {
		data = data[1:]
		if tok.raw {
			start++
		}
	}
	// "in body" (and foreign content) treats white space and other characters
	// alike, except that other characters clear the frameset-ok flag: a text
	// token with no NUL is one run, however many words it holds. Feeding it
	// word by word costs a trip through the tree builder for each.
	if p.mode == imInBody && len(data) > 0 && bytes.IndexByte(data, 0) < 0 {
		cls := clsSpace
		for _, c := range data {
			if !isWS(c) {
				cls = clsOther
				break
			}
		}
		p.kind = tokChars
		p.tag = 0
		p.cdata = data
		p.cclass = cls
		p.craw = tok.raw
		if tok.raw {
			p.cstart, p.cend = start, start+len(data)
		} else {
			p.cstart, p.cend = tok.start, tok.end
		}
		p.feed()
		return
	}
	for len(data) > 0 && !p.stopped {
		var cls charClass
		n := 1
		switch c := data[0]; {
		case c == 0:
			cls = clsNUL
			for n < len(data) && data[n] == 0 {
				n++
			}
		case isWS(c):
			cls = clsSpace
			for n < len(data) && isWS(data[n]) {
				n++
			}
		default:
			cls = clsOther
			for n < len(data) && data[n] != 0 && !isWS(data[n]) {
				n++
			}
		}
		p.kind = tokChars
		p.tag = 0
		p.cdata = data[:n]
		p.cclass = cls
		p.craw = tok.raw
		if tok.raw {
			p.cstart, p.cend = start, start+n
			start += n
		} else {
			p.cstart, p.cend = tok.start, tok.end
		}
		p.feed()
		data = data[n:]
	}
}

// finish closes what is still open at the end of input and fills in the
// document's final state.
func (p *parser) finish() {
	d := p.doc
	p.kind = tokEOF
	for len(p.stack) > 0 {
		p.pop()
	}
	if d.fragment {
		// The fragment's nodes are the children of the root html element.
		root := p.rootHTML()
		if root >= 0 {
			d.detach(root)
			for c := d.nodes[root].first; c >= 0; {
				nx := d.nodes[c].next
				d.detach(c)
				d.appendChild(0, c)
				c = nx
			}
		}
		d.nodes[0].kind = FragmentNode
	}
	// Merge the input stream preprocessing errors with the parser's, in
	// input order.
	pre := inputStreamErrors(d.text, p.cfg.maxErrors)
	errs := mergeErrors(p.errs.list, pre)
	count := p.errs.count + len(pre)
	if p.cfg.maxErrors >= 0 && len(errs) > p.cfg.maxErrors {
		errs = errs[:p.cfg.maxErrors]
	}
	for i := range errs {
		errs[i].Offset = d.omap.Source(errs[i].TextOffset)
	}
	d.errors, d.errCount = errs, count
}

func (p *parser) rootHTML() int32 {
	d := p.doc
	for c := d.nodes[0].first; c >= 0; c = d.nodes[c].next {
		if d.nodes[c].kind == ElementNode {
			return c
		}
	}
	return -1
}

// mergeErrors interleaves the stream errors into the parser's by offset,
// keeping the parser's order; stream errors at the same offset come first.
func mergeErrors(main, pre []ParseError) []ParseError {
	if len(pre) == 0 {
		return main
	}
	out := make([]ParseError, 0, len(main)+len(pre))
	i, j := 0, 0
	for i < len(main) || j < len(pre) {
		if j < len(pre) && (i >= len(main) || pre[j].TextOffset <= main[i].TextOffset) {
			out = append(out, pre[j])
			j++
		} else {
			out = append(out, main[i])
			i++
		}
	}
	return out
}

// inputStreamErrors reports the errors of "preprocessing the input stream"
// (13.2.3.5): surrogates, noncharacters and control characters other than
// white space and NUL. At most max are returned (all when max is negative).
func inputStreamErrors(text []byte, max int) []ParseError {
	var out []ParseError
	add := func(code string, off int) bool {
		if max >= 0 && len(out) >= max {
			return false
		}
		out = append(out, ParseError{Code: code, TextOffset: off})
		return true
	}
	n := len(text)
	for i := 0; i < n; i++ {
		c := text[i]
		switch {
		case c >= 0x20 && c < 0x7F:
		case c < 0x20:
			if c != 0 && c != '\t' && c != '\n' && c != '\f' && c != '\r' {
				if !add("control-character-in-input-stream", i) {
					return out
				}
			}
		case c == 0x7F:
			if !add("control-character-in-input-stream", i) {
				return out
			}
		case c == 0xC2 && i+1 < n && text[i+1] >= 0x80 && text[i+1] <= 0x9F:
			if !add("control-character-in-input-stream", i) {
				return out
			}
			i++
		case c == 0xED && i+2 < n && text[i+1] >= 0xA0 && text[i+1] <= 0xBF:
			// A lone surrogate, which only a caller of the tokenizer can supply.
			if !add("surrogate-in-input-stream", i) {
				return out
			}
			i += 2
		case c == 0xEF && i+2 < n && ((text[i+1] == 0xB7 && text[i+2] >= 0x90 && text[i+2] <= 0xAF) ||
			(text[i+1] == 0xBF && (text[i+2] == 0xBE || text[i+2] == 0xBF))):
			if !add("noncharacter-in-input-stream", i) {
				return out
			}
			i += 2
		case c >= 0xF0 && c <= 0xF4 && i+3 < n && text[i+2] == 0xBF && (text[i+3] == 0xBE || text[i+3] == 0xBF) && text[i+1]&0x0F == 0x0F:
			if !add("noncharacter-in-input-stream", i) {
				return out
			}
			i += 3
		}
	}
	return out
}

// Errors returns the parse errors recorded, in input order, up to the
// [Limits.MaxErrors] limit.
func (d *Document) Errors() []ParseError {
	if d == nil {
		return nil
	}
	return d.errors
}

// ErrorCount returns the number of parse errors found, including those past
// the limit that were not kept.
func (d *Document) ErrorCount() int {
	if d == nil {
		return 0
	}
	return d.errCount
}
