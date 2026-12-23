package richtext

import (
	"fmt"
	stdhtml "html"
	"net/url"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/urischeme"
)

// container is the element a run of blocks of one kind stands in, and
// the element each of them is.
type container struct {
	group, item string
}

var containers = [...]container{
	Paragraph: {item: "div"},
	Heading:   {item: "h2"},
	Quote:     {group: "blockquote", item: "div"},
	Bullet:    {group: "ul", item: "li"},
	Numbered:  {group: "ol", item: "li"},
}

// markTags are the elements each mark sets its text in, outermost
// first.
var markTags = [...]struct {
	mark Marks
	tag  string
}{{Bold, "b"}, {Italic, "i"}, {Underline, "u"}}

// HTML is the document as HTML: a div a paragraph, an h2 a heading,
// quoted lines in a blockquote and list items in a ul or ol, each run in
// the b, i and u its marks set it in and the a its link makes it, and a
// picture an img naming its cid: URL in a div of its own. It
// holds no other markup, so it is safe as it is, and runs of spaces
// keep their width.
func (d Doc) HTML() string {
	var s strings.Builder
	s.WriteString("<html><body>")
	open := ""
	for _, b := range d.all() {
		c := containers[b.Kind]
		if c.group != open {
			if open != "" {
				s.WriteString("</" + open + ">")
			}
			if c.group != "" {
				s.WriteString("<" + c.group + ">")
			}
			open = c.group
		}
		s.WriteString("<" + c.item + ">")
		writeInline(&s, b)
		s.WriteString("</" + c.item + ">")
	}
	if open != "" {
		s.WriteString("</" + open + ">")
	}
	s.WriteString("</body></html>")
	return s.String()
}

// writeInline writes b's runs, a line break for none, or the picture
// it shows, as wide as the text at most.
func writeInline(s *strings.Builder, b Block) {
	if p, ok := b.Picture(); ok {
		s.WriteString(`<img src="` + stdhtml.EscapeString(p.URL()) + `" alt="` + stdhtml.EscapeString(p.name) + `" style="max-width:100%">`)
		return
	}
	if len(b.Spans) == 0 {
		s.WriteString("<br>")
		return
	}
	text := []rune(b.Text())
	at := 0
	for _, group := range linked(b.Spans) {
		if l := group[0].Style.Link; !l.IsZero() {
			s.WriteString(`<a href="` + stdhtml.EscapeString(l.String()) + `">`)
		}
		for _, sp := range group {
			for _, t := range markTags {
				if sp.Style.Marks.Has(t.mark) {
					s.WriteString("<" + t.tag + ">")
				}
			}
			n := len([]rune(sp.Text))
			writeText(s, text, at, at+n)
			at += n
			for i := len(markTags) - 1; i >= 0; i-- {
				if sp.Style.Marks.Has(markTags[i].mark) {
					s.WriteString("</" + markTags[i].tag + ">")
				}
			}
		}
		if !group[0].Style.Link.IsZero() {
			s.WriteString("</a>")
		}
	}
}

// noBreakSpace is the space HTML never folds.
const noBreakSpace = '\u00a0'

// tabSpaces is how many spaces a tab keeps the width of.
const tabSpaces = 4

// writeText writes runes from to to of line, escaped, each space HTML
// would fold away (at the line's start or end, or after another) as a
// no-break space.
func writeText(s *strings.Builder, line []rune, from, to int) {
	for i := from; i < to; i++ {
		switch r := line[i]; {
		case r == '\t':
			s.WriteString(strings.Repeat("&nbsp;", tabSpaces))
		case r == ' ' && (i == 0 || i == len(line)-1 || line[i-1] == ' '):
			s.WriteString("&nbsp;")
		default:
			s.WriteString(stdhtml.EscapeString(string(r)))
		}
	}
}

// ParseHTML reads HTML as a document, keeping what a document holds:
// its blocks (a div or p a paragraph, h1 to h6 a heading, a blockquote's
// lines quoted, a ul's or ol's items list items, a br a line break),
// the bold, italic, underlined and linked runs of their text, and the
// pictures an img names by a cid: URL, by its alt text; every other
// element gives its text, and what holds no text (scripts, styles,
// other pictures) gives nothing.
func ParseHTML(s string) (Doc, error) {
	root, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return Doc{}, fmt.Errorf("read the HTML: %w", err)
	}
	r := htmlReader{}
	r.walk(root, scope{})
	r.endLine()
	return New(r.blocks...), nil
}

// scope is what an element's text sets in: its style, the kind of
// block it is in, whether it keeps its spaces, and the list it is in.
type scope struct {
	style Style
	kind  Kind
	pre   bool
	list  atom.Atom
}

// htmlReader gathers the blocks of a document as an HTML tree's walk
// finds them.
type htmlReader struct {
	blocks []Block
	line   []Span
	kind   Kind
	space  bool
	gap    bool
	// spaceStyle is the style of the folded space pending while space.
	spaceStyle Style
}

var skipped = map[atom.Atom]bool{
	atom.Head: true, atom.Script: true, atom.Style: true, atom.Title: true, atom.Template: true,
	atom.Noscript: true, atom.Img: true, atom.Svg: true, atom.Math: true, atom.Iframe: true, atom.Object: true,
}

var blockElements = map[atom.Atom]bool{
	atom.Div: true, atom.P: true, atom.Li: true, atom.Ul: true, atom.Ol: true, atom.Blockquote: true,
	atom.Pre: true, atom.Table: true, atom.Tr: true, atom.Section: true, atom.Article: true,
	atom.Header: true, atom.Footer: true, atom.Address: true, atom.Center: true, atom.Dd: true,
	atom.Dt: true, atom.Dl: true, atom.Hr: true, atom.Figure: true, atom.Nav: true, atom.Aside: true, atom.Main: true,
	atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
}

var headings = map[atom.Atom]bool{atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true}

var elementMarks = map[atom.Atom]Marks{
	atom.B: Bold, atom.Strong: Bold, atom.I: Italic, atom.Em: Italic, atom.Cite: Italic,
	atom.U: Underline, atom.Ins: Underline,
}

func (r *htmlReader) walk(n *html.Node, sc scope) {
	switch n.Type {
	case html.TextNode:
		r.text(n.Data, sc)
		return
	case html.ElementNode:
	case html.DocumentNode:
	default:
		return
	}
	if n.DataAtom == atom.Img {
		r.picture(n, sc)
		return
	}
	if skipped[n.DataAtom] {
		return
	}
	sc = r.enter(n, sc)
	block := blockElements[n.DataAtom]
	if block {
		r.endLine()
	}
	switch n.DataAtom {
	case atom.Br:
		r.breakLine(sc.kind)
		return
	case atom.Td, atom.Th:
		r.space = len(r.line) > 0
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		r.walk(c, sc)
	}
	if block {
		r.endLine()
	}
	if n.DataAtom == atom.P {
		r.gap = true
	}
}

// enter is the scope inside element n, in sc.
func (r *htmlReader) enter(n *html.Node, sc scope) scope {
	sc.style.Marks |= elementMarks[n.DataAtom]
	switch a := n.DataAtom; {
	case a == atom.A:
		if l, err := ParseLink(attr(n, "href")); err == nil {
			sc.style.Link = l
		}
	case a == atom.Ul || a == atom.Ol:
		sc.list = a
	case a == atom.Li:
		sc.kind = Bullet
		if sc.list == atom.Ol {
			sc.kind = Numbered
		}
	case a == atom.Blockquote && sc.kind == Paragraph:
		sc.kind = Quote
	case headings[a] && sc.kind != Bullet && sc.kind != Numbered:
		sc.kind = Heading
	case a == atom.Pre:
		sc.pre = true
	}
	sc.style.Marks |= cssMarks(attr(n, "style"))
	return sc
}

// attr is n's attribute key, "" for none.
func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Namespace == "" && a.Key == key {
			return a.Val
		}
	}
	return ""
}

// cssMarks are the marks an inline style sets.
func cssMarks(style string) Marks {
	var m Marks
	for decl := range strings.SplitSeq(style, ";") {
		prop, val, ok := strings.Cut(decl, ":")
		if !ok {
			continue
		}
		prop, val = strings.ToLower(strings.TrimSpace(prop)), strings.ToLower(strings.TrimSpace(val))
		switch {
		case prop == "font-weight" && (val == "bold" || val == "bolder" || len(val) == 3 && val >= "600" && val <= "900"):
			m |= Bold
		case prop == "font-style" && (val == "italic" || val == "oblique"):
			m |= Italic
		case (prop == "text-decoration" || prop == "text-decoration-line") && strings.Contains(val, "underline"):
			m |= Underline
		}
	}
	return m
}

// text adds s to the line, its runs of spaces folded as HTML folds them
// outside a pre.
func (r *htmlReader) text(s string, sc scope) {
	var b strings.Builder
	flush := func() {
		if b.Len() > 0 {
			r.add(b.String(), sc)
			b.Reset()
		}
	}
	for _, c := range s {
		switch {
		case sc.pre && c == '\n':
			flush()
			r.breakLine(sc.kind)
		case sc.pre:
			b.WriteRune(c)
		case c == noBreakSpace:
			r.spaceBefore(&b, sc.style)
			b.WriteByte(' ')
		case unicode.IsSpace(c):
			if !r.space && (len(r.line) > 0 || b.Len() > 0) {
				r.space, r.spaceStyle = true, sc.style
			}
		default:
			r.spaceBefore(&b, sc.style)
			b.WriteRune(c)
		}
	}
	flush()
}

// spaceBefore writes the space folded before what comes next, in the
// style of the text it was written in: in b, the text in style, when it
// was written there.
func (r *htmlReader) spaceBefore(b *strings.Builder, style Style) {
	if !r.space {
		return
	}
	r.space = false
	if b.Len() > 0 || r.spaceStyle == style {
		b.WriteByte(' ')
		return
	}
	r.line = append(r.line, Span{Text: " ", Style: r.spaceStyle})
}

// picture puts the picture img names by a cid: URL on the line; an img
// naming none gives nothing.
func (r *htmlReader) picture(img *html.Node, sc scope) {
	src := strings.TrimSpace(attr(img, "src"))
	if len(src) < len(urischeme.CID) || !strings.EqualFold(src[:len(urischeme.CID)], urischeme.CID) {
		return
	}
	id, err := url.PathUnescape(src[len(urischeme.CID):])
	if err != nil {
		return
	}
	p, err := NewPicture(id, attr(img, "alt"))
	if err != nil {
		return
	}
	if len(r.line) == 0 {
		r.kind = sc.kind
	}
	r.space = false
	r.line = append(r.line, Span{Picture: p})
}

// add puts text in sc's style on the line.
func (r *htmlReader) add(text string, sc scope) {
	if len(r.line) == 0 {
		r.kind = sc.kind
	}
	r.line = append(r.line, Span{Text: text, Style: sc.style})
}

// emit ends the line as a block of kind k, after the empty line a
// paragraph before it leaves.
func (r *htmlReader) emit(k Kind) {
	if r.gap && len(r.blocks) > 0 {
		r.blocks = append(r.blocks, Block{})
	}
	r.gap = false
	r.blocks = append(r.blocks, Block{Kind: k, Spans: r.line})
	r.line, r.space = nil, false
}

// endLine ends a line holding text.
func (r *htmlReader) endLine() {
	if len(r.line) > 0 {
		r.emit(r.kind)
	}
	r.space = false
}

// breakLine ends the line, empty or not, as a line break does.
func (r *htmlReader) breakLine(k Kind) {
	if len(r.line) > 0 {
		k = r.kind
	}
	r.emit(k)
}
