package onehtml

import (
	"iter"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/atom"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/encoding"
)

// Stylesheet is a parsed stylesheet: either one linked from a page, whose bytes
// the caller supplied ([ParseStylesheet]), or the text of a <style> element
// ([Document.Stylesheets]). It is immutable and keeps the original bytes and
// the exact source range of every rule and declaration, so edits can change
// only what they touch. Edit it through [Rewrite] with the stylesheet edits
// ([SetDeclaration], [InsertRule…], [RemoveRule], [ReplaceRule]).
type Stylesheet struct {
	name  string
	sheet *css.Sheet
	text  string // decoded text of the sheet itself
	base  int    // offset of text within owner's decoded text; 0 for a linked sheet
	src   []byte // bytes the offsets map into: the sheet's bytes, or the document's
	omap  *encoding.OffsetMap
	enc   encoding.Encoding
	owner *Document // the document an inline sheet belongs to
	rules []sheetRule
	// outer is the source range of the whole stylesheet in the owner's decoded
	// text, and where an empty one would put its text.
	elem int32 // the <style> element of an inline sheet
	attr bool  // the declarations of a style attribute, not a stylesheet
}

type sheetRule struct {
	node    int32
	parent  int32 // index in rules of the enclosing rule, or -1
	selText string
	atRules []string
	index   int
	decls   []int32 // declaration nodes, in order
}

// StylesheetOption configures [ParseStylesheet].
type StylesheetOption func(*sheetConfig)

type sheetConfig struct {
	name, charset, env string
}

// WithSheetName sets the name the edit format uses for the sheet, usually the
// URL it was linked by.
func WithSheetName(name string) StylesheetOption { return func(c *sheetConfig) { c.name = name } }

// WithSheetCharset gives the charset of the Content-Type the sheet was served
// with. It takes precedence over a @charset rule, as the CSS Syntax standard
// orders the sources of an encoding.
func WithSheetCharset(label string) StylesheetOption {
	return func(c *sheetConfig) { c.charset = label }
}

// WithSheetEnvironmentCharset gives the encoding of the document that links
// the sheet. It is the last resort before UTF-8, used when neither a byte order
// mark, the Content-Type charset nor a @charset rule decides (CSS Syntax 3.2).
func WithSheetEnvironmentCharset(label string) StylesheetOption {
	return func(c *sheetConfig) { c.env = label }
}

// ParseStylesheet decodes and parses the bytes of a stylesheet. The encoding
// comes from a byte order mark, the Content-Type charset ([WithSheetCharset]),
// a @charset rule, the encoding of the linking document
// ([WithSheetEnvironmentCharset]), then UTF-8 (CSS Syntax 3.2). Malformed CSS never fails; the
// only error is a limit.
func ParseStylesheet(b []byte, opts ...StylesheetOption) (*Stylesheet, error) {
	var cfg sheetConfig
	for _, o := range opts {
		if o != nil {
			o(&cfg)
		}
	}
	name, _ := css.DetermineEncoding(b, cfg.charset, cfg.env, css.StdEncodings)
	enc, ok := encoding.ForLabel(name)
	if !ok {
		enc = encoding.Utf8
	}
	text, omap := encoding.Decode(enc, b)
	if e, n := encoding.BOM(b); n > 0 {
		enc = e
	}
	s := &Stylesheet{name: cfg.name, text: string(text), src: b, omap: omap, enc: enc}
	if err := s.parse(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Stylesheet) parse() error {
	sh, err := css.ParseStylesheet(s.text, nil)
	if err != nil {
		return err
	}
	s.sheet = sh
	s.rules = s.rules[:0]
	counts := map[string]int{}
	// Pre-order over rules with an explicit stack (so nesting depth never
	// becomes recursion): children are pushed in reverse, so they pop in order.
	type item struct{ node, parent int32 }
	var stack []item
	push := func(container int, parent int32) {
		var kids []int32
		for c := range sh.Children(container) {
			kids = append(kids, int32(c))
		}
		for i := len(kids) - 1; i >= 0; i-- {
			stack = append(stack, item{kids[i], parent})
		}
	}
	push(css.Root, -1)
	for len(stack) > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		c := int(it.node)
		n := &sh.Nodes[c]
		if n.Kind != css.NodeQualifiedRule && n.Kind != css.NodeAtRule {
			continue
		}
		if n.Kind == css.NodeAtRule && it.parent < 0 && css.EqualFold(sh.NodeName(c), "charset") {
			continue
		}
		r := sheetRule{node: it.node, parent: it.parent, selText: s.selectorText(c)}
		if it.parent >= 0 {
			pr := &s.rules[it.parent]
			r.atRules = append(append([]string(nil), pr.atRules...), pr.selText)
		}
		key := strings.Join(r.atRules, "\x00") + "\x01" + r.selText
		r.index = counts[key]
		counts[key]++
		for d := range sh.Children(c) {
			if sh.Nodes[d].Kind == css.NodeDeclaration {
				r.decls = append(r.decls, int32(d))
			}
		}
		s.rules = append(s.rules, r)
		if n.Block != css.None {
			push(c, int32(len(s.rules)-1))
		}
	}
	return nil
}

// selectorText is the prelude with runs of white space collapsed to one
// space; for an at-rule "@name prelude" with the name lower-cased.
func (s *Stylesheet) selectorText(n int) string {
	sh := s.sheet
	lo, hi := sh.Prelude(n)
	lo, hi = sh.TrimWS(lo, hi)
	var p string
	if hi > lo {
		sp := sh.SpanOf(lo, hi)
		p = collapseCSSSpace(sh.Src[sp.Start:sp.End])
	}
	if sh.Nodes[n].Kind == css.NodeAtRule {
		name := "@" + css.ASCIILower(sh.NodeName(n))
		if p == "" {
			return name
		}
		return name + " " + p
	}
	return p
}

func collapseCSSSpace(s string) string {
	var b []byte
	pending := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' {
			pending = len(b) > 0
			continue
		}
		if pending {
			b = append(b, ' ')
			pending = false
		}
		b = append(b, c)
	}
	return string(b)
}

// Name returns the sheet's name in the edit format: the URL it was given, or
// "inline:<n>" for the n-th <style> element of a document.
func (s *Stylesheet) Name() string {
	if s == nil {
		return ""
	}
	return s.name
}

// Bytes returns the bytes the sheet was parsed from; for an inline sheet, the
// bytes of the whole document. The caller must not modify them.
func (s *Stylesheet) Bytes() []byte {
	if s == nil {
		return nil
	}
	return s.src
}

// Encoding returns the standard name of the sheet's encoding.
func (s *Stylesheet) Encoding() string {
	if s == nil || s.sheet == nil {
		return ""
	}
	return s.enc.Name()
}

// Text returns the decoded text of the sheet.
func (s *Stylesheet) Text() string {
	if s == nil {
		return ""
	}
	return s.text
}

// Rule is a handle to a rule of a [Stylesheet]: a style rule or an at-rule,
// nested ones included.
type Rule struct {
	s *Stylesheet
	i int
}

// Valid reports whether r refers to a rule.
func (r Rule) Valid() bool { return r.s != nil && r.i >= 0 && r.i < len(r.s.rules) }

// Rules lists every rule of the sheet in source order, rules inside at-rules
// and nested style rules included. A @charset rule is not a rule.
func (s *Stylesheet) Rules() iter.Seq[Rule] {
	return func(yield func(Rule) bool) {
		if s == nil {
			return
		}
		for i := range s.rules {
			if !yield(Rule{s, i}) {
				return
			}
		}
	}
}

// Selector returns the rule's prelude with white space runs collapsed to one
// space, or "@name prelude" for an at-rule, the name lower-cased.
func (r Rule) Selector() string {
	if !r.Valid() {
		return ""
	}
	return r.s.rules[r.i].selText
}

// AtRules returns the selectors of the rules that enclose r, outermost first.
func (r Rule) AtRules() []string {
	if !r.Valid() {
		return nil
	}
	return r.s.rules[r.i].atRules
}

// Index returns the position of r among the sheet's rules that have the same
// Selector and AtRules.
func (r Rule) Index() int {
	if !r.Valid() {
		return -1
	}
	return r.s.rules[r.i].index
}

// Sheet returns the stylesheet the rule belongs to.
func (r Rule) Sheet() *Stylesheet { return r.s }

// Span returns the byte range of the rule in the bytes of [Stylesheet.Bytes].
func (r Rule) Span() Span {
	if !r.Valid() {
		return Span{-1, -1}
	}
	n := &r.s.sheet.Nodes[r.s.rules[r.i].node]
	return Span{r.s.srcOff(int(n.Start)), r.s.srcOff(int(n.End))}
}

// Declaration is one declaration of a rule.
type Declaration struct {
	// Name is as written (not case-folded), Value the source text of the
	// value without surrounding white space or !important.
	Name, Value string
	Important   bool
}

// Declarations iterates over the rule's own declarations in source order.
func (r Rule) Declarations() iter.Seq[Declaration] {
	return func(yield func(Declaration) bool) {
		if !r.Valid() {
			return
		}
		for _, d := range r.s.rules[r.i].decls {
			if !yield(r.s.declaration(d)) {
				return
			}
		}
	}
}

func (s *Stylesheet) declaration(d int32) Declaration {
	sh := s.sheet
	return Declaration{Name: sh.NodeName(int(d)), Value: sh.ValueText(int(d)), Important: sh.Nodes[d].Flags&css.NodeImportant != 0}
}

// srcOff maps an offset in the sheet's text to a byte offset in Bytes.
func (s *Stylesheet) srcOff(t int) int { return s.omap.Source(s.base + t) }

// declsHash is the fingerprint of a rule's declarations: the SHA-256 of
// "name:value;\n" for each declaration in order, the name lower-cased unless it
// is a custom property, the value's white space collapsed, and "!important"
// appended after the value for an important one.
func (s *Stylesheet) declsHash(ri int) string {
	var b []byte
	for _, d := range s.rules[ri].decls {
		n := s.sheet.NodeName(int(d))
		if s.sheet.Nodes[d].Flags&css.NodeCustom == 0 {
			n = css.ASCIILower(n)
		}
		b = append(b, n...)
		b = append(b, ':')
		b = append(b, collapseCSSSpace(s.sheet.ValueText(int(d)))...)
		if s.sheet.Nodes[d].Flags&css.NodeImportant != 0 {
			b = append(b, "!important"...)
		}
		b = append(b, ';', '\n')
	}
	return sha256Tag(b)
}

// Target returns the durable target of a rule, or nil for the zero Rule.
func (r Rule) Target() *Target {
	if !r.Valid() {
		return nil
	}
	return &Target{Kind: "rule", Sheet: r.s.name, Selector: r.Selector(), AtRules: append([]string{}, r.AtRules()...),
		Index: r.Index(), HasIndex: true,
		Fingerprint: &Fingerprint{Declarations: r.s.declsHash(r.i), has: fpDecl}}
}

// Stylesheets returns the <style> elements of the document as stylesheets
// named "inline:0", "inline:1", … in tree order. Elements of other namespaces
// and the contents of template elements are left out, as are style elements
// the parser made up (they have no source text).
func (d *Document) Stylesheets() []*Stylesheet {
	return d.sheetsOf(d.Root(), "inline:")
}

// sheetsOf reads the <style> elements below root, naming the sheets prefix0,
// prefix1, and so on.
func (d *Document) sheetsOf(root Node, prefix string) []*Stylesheet {
	var out []*Stylesheet
	for n := range root.Descendants() {
		if n.Kind() != ElementNode || n.rec().ns != HTML || n.rec().name != atom.Style {
			continue
		}
		r := n.rec()
		if r.openEnd < 0 {
			continue
		}
		lo, hi := r.openEnd, r.openEnd
		if r.closeStart >= 0 {
			hi = r.closeStart
		} else if r.end >= 0 {
			hi = r.end
		}
		if hi < lo {
			hi = lo
		}
		s := &Stylesheet{name: prefix + itoa(len(out)), text: string(d.text[lo:hi]), base: int(lo), src: d.source, omap: d.omap, enc: d.enc, owner: d, elem: n.id}
		if err := s.parse(); err != nil {
			continue
		}
		out = append(out, s)
	}
	return out
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
