package richtext

import (
	"fmt"
	stdhtml "html"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/htmlnode"
	"github.com/stubbedev/lys/lib/urischeme"
)

// container is the element a list stands in, "" for none, and the element
// each block is.
type container struct {
	group, item string
}

// containerOf is what blocks of kind k stand in and are.
func containerOf(k Kind) container {
	switch k {
	case Bullet, Task:
		return container{group: "ul", item: "li"}
	case Numbered:
		return container{group: "ol", item: "li"}
	case Code, Source:
		return container{item: "pre"}
	case Table:
		return container{item: "table"}
	}
	if level := k.Level(); level > 0 {
		return container{item: "h" + strconv.Itoa(level)}
	}
	return container{item: "div"}
}

// markTags are the elements each mark sets its text in, outermost
// first.
var markTags = [...]struct {
	mark Marks
	tag  string
}{{Bold, "b"}, {Italic, "i"}, {Underline, "u"}, {Strike, "s"}, {Monospace, "code"}}

// languageClass is how an element of code names its language.
const languageClass = "language-"

// The boxes of a task that is open and one that is done, where a page has
// no form for them.
const (
	openBox = "\u2610"
	doneBox = "\u2611"
)

// quoteTag opens a quote: marked as one that cites a message, which mail
// readers fold and colour by, with the bar beside it that they draw.
const quoteTag = `<blockquote type="cite" style="margin:0 0 0 0.8ex;border-left:1px solid #ccc;padding-left:1ex">`

// HTML is the document as HTML: a div a paragraph, an h1 to h6 a heading,
// list items in a ul or ol, one list in the item it stands in, and quoted
// blocks in a blockquote a quote, each run in the elements its marks set it
// in and the a its link makes it, and a picture an img naming its cid: URL
// in a div of its own. It holds no other markup, so it is safe as it is,
// and runs of spaces keep their width.
func (d Doc) HTML() string { return d.page("") }

// pageStyle is how a page of its own looks: lines no longer than are read, and
// tables with their cells apart.
const pageStyle = "body{max-width:45em;margin:2em auto;padding:0 1em;font-family:sans-serif;line-height:1.5}" +
	"pre{overflow:auto}table{border-collapse:collapse}th,td{border:1px solid #ccc;padding:.3em .6em}"

// Page is the document as HTML, as a file of its own called title.
func (d Doc) Page(title string) string {
	return "<!DOCTYPE html>\n" + d.page(`<head><meta charset="utf-8"><title>`+stdhtml.EscapeString(title)+"</title><style>"+pageStyle+"</style></head>")
}

func (d Doc) page(head string) string {
	w := htmlWriter{}
	w.s.WriteString("<html>" + head + "<body>")
	headings := map[int]bool{}
	if slices.ContainsFunc(d.all(), func(b Block) bool { return b.Kind == Contents }) {
		w.headings = d.Headings()
		for _, h := range w.headings {
			headings[h.Block] = true
		}
	}
	for i, b := range d.all() {
		w.id = ""
		if headings[i] {
			w.id = headingID(i)
		}
		w.block(b)
	}
	w.within(0, 0)
	w.s.WriteString("</body></html>")
	return w.s.String()
}

// htmlWriter writes blocks in the quotes and lists they stand in.
type htmlWriter struct {
	s      strings.Builder
	quotes int
	// lists are what is open that holds blocks: lists, an item open in each,
	// and folds.
	lists []openGroup
	// headings are those a contents list has, and id what the next block is
	// found by, "" for nothing.
	headings []Headed
	id       string
}

// openGroup is the element of a list or a fold, and what ends it.
type openGroup struct{ group, end string }

// headingID is what a page finds the heading block i is by.
func headingID(i int) string { return "h" + strconv.Itoa(i) }

// contents lists the headings, each a link to it.
func (w *htmlWriter) contents() {
	w.s.WriteString("<ul>")
	for _, h := range w.headings {
		w.s.WriteString(`<li style="margin-left:` + strconv.Itoa(h.Under) + `em"><a href="#` + headingID(h.Block) + `">` + stdhtml.EscapeString(h.Text) + "</a></li>")
	}
	w.s.WriteString("</ul>")
}

// within leaves the lists past depth, and goes in or out to quotes quotes.
func (w *htmlWriter) within(quotes, depth int) {
	if quotes != w.quotes {
		depth = 0
	}
	for len(w.lists) > depth {
		w.s.WriteString(w.lists[len(w.lists)-1].end)
		w.lists = w.lists[:len(w.lists)-1]
	}
	for ; w.quotes > quotes; w.quotes-- {
		w.s.WriteString("</blockquote>")
	}
	for ; w.quotes < quotes; w.quotes++ {
		w.s.WriteString(quoteTag)
	}
}

func (w *htmlWriter) block(b Block) {
	c := containerOf(b.Kind)
	if b.Kind == Fold {
		w.within(b.Quotes, b.Depth)
		tag := foldTag
		if b.Open {
			tag = openFoldTag
		}
		w.s.WriteString(tag + summaryTag + stdhtml.EscapeString(b.Text()) + summaryEnd)
		w.lists = append(w.lists, openGroup{end: foldEnd})
		return
	}
	if c.group == "" {
		w.within(b.Quotes, b.Depth)
		w.content(b, c.item)
		return
	}
	w.within(b.Quotes, b.Depth+1)
	if n := len(w.lists); n > b.Depth && w.lists[n-1].group != c.group {
		w.within(b.Quotes, b.Depth)
	}
	if len(w.lists) > b.Depth {
		w.s.WriteString("</li><li>")
	} else {
		w.lists = append(w.lists, openGroup{group: c.group, end: "</li></" + c.group + ">"})
		w.s.WriteString("<" + c.group)
		if b.Kind == Numbered && b.Start > 0 {
			w.s.WriteString(` start="` + strconv.Itoa(b.Start) + `"`)
		}
		w.s.WriteString("><li>")
	}
	if b.Kind == Task {
		box := openBox
		if b.Done {
			box = doneBox
		}
		w.s.WriteString(box + " ")
	}
	writeInline(&w.s, b)
}

// content writes a block that is no list item as the element item.
func (w *htmlWriter) content(b Block, item string) {
	switch b.Kind {
	case Rule:
		w.s.WriteString("<hr>")
	case Contents:
		w.contents()
	case Callout:
		w.s.WriteString("<p><b>" + b.Thing().plain() + "</b></p>")
	case Code, Source:
		w.s.WriteString("<pre><code")
		if name, _, _ := strings.Cut(b.Language, " "); name != "" {
			w.s.WriteString(` class="` + languageClass + stdhtml.EscapeString(name) + `"`)
		}
		w.s.WriteString(">\n" + stdhtml.EscapeString(b.Text()) + "</code></pre>")
	case Table:
		w.table(b)
	default:
		w.s.WriteString("<" + item)
		if w.id != "" {
			w.s.WriteString(` id="` + w.id + `"`)
		}
		w.s.WriteString(">")
		writeInline(&w.s, b)
		w.s.WriteString("</" + item + ">")
	}
}

// alignNames are the alignments as a stylesheet names them.
var alignNames = [...]string{AlignNone: "", AlignLeft: "left", AlignCenter: "center", AlignRight: "right"}

func (w *htmlWriter) table(b Block) {
	w.s.WriteString("<table>")
	for i, row := range b.grid() {
		cell := "td"
		if i == 0 {
			cell = "th"
		}
		w.s.WriteString("<tr>")
		for j, spans := range row {
			w.s.WriteString("<" + cell)
			if a := b.Columns[j]; a != AlignNone {
				w.s.WriteString(` style="text-align:` + alignNames[a] + `"`)
			}
			w.s.WriteString(">")
			if len(spans) > 0 {
				writeInline(&w.s, Block{Spans: spans})
			}
			w.s.WriteString("</" + cell + ">")
		}
		w.s.WriteString("</tr>")
	}
	w.s.WriteString("</table>")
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
		l := group[0].Style.Link
		if l.web() {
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
		if l.web() {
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
		case r == LineBreak:
			s.WriteString("<br>")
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
// its blocks (a div or p a paragraph, h1 to h6 a heading, a ul's or ol's
// items list items, one list in the other, a br a line break, hr a rule,
// code in a pre code, a table with a row of headers a table, each in the
// blockquotes it lies in, a details a fold), the marked and linked runs of their text, and
// the pictures an img names by a cid: URL, by its alt text; every other
// element gives its text, and what holds no text (scripts, styles, other
// pictures) or hides itself gives nothing.
func ParseHTML(s string) (Doc, error) {
	root, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return Doc{}, fmt.Errorf("read the HTML: %w", err)
	}
	r := htmlReader{}
	r.walk(root, scope{})
	r.endLine()
	var numbers numbering
	for i := range r.blocks {
		b := r.blocks[i].asTask()
		if first := len(numbers.at) <= b.Depth || numbers.at[b.Depth] == 0; !first && b.Quotes == numbers.quotes {
			b.Start = 0
		}
		numbers.next(b)
		r.blocks[i] = b
	}
	return New(r.blocks...), nil
}

// asTask is b as a task where it is a bullet whose text starts with a box.
func (b Block) asTask() Block {
	if b.Kind != Bullet || len(b.Spans) == 0 {
		return b
	}
	for _, box := range [...]string{openBox, doneBox} {
		if text, ok := strings.CutPrefix(b.Spans[0].Text, box); ok {
			b.Kind, b.Done = Task, box == doneBox
			b.Spans = slices.Concat([]Span{{Text: strings.TrimLeft(text, " "), Style: b.Spans[0].Style}}, b.Spans[1:])
		}
	}
	return b
}

// scope is what an element's text sets in: its style, the kind of
// block it is in and in how many quotes, whether it keeps its spaces, and
// the list it is in.
type scope struct {
	style  Style
	kind   Kind
	quotes int
	// lists are how many lists it is in, list the innermost, and start the
	// number that list starts at.
	lists int
	start int
	pre   bool
	list  atom.Atom
	// begun reports that the list item it is in has its line: what follows
	// stands in the item.
	begun *bool
}

// block is an empty block of sc.
func (sc scope) block() Block {
	b := Block{Kind: sc.kind, Quotes: sc.quotes, Depth: sc.lists}
	if !sc.kind.Item() {
		return b
	}
	if *sc.begun {
		b.Kind = Paragraph
		return b
	}
	*sc.begun = true
	b.Depth, b.Start = b.Depth-1, sc.start
	return b
}

// htmlReader gathers the blocks of a document as an HTML tree's walk
// finds them.
type htmlReader struct {
	blocks []Block
	line   Block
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
	atom.Details: true,
	atom.H1:      true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
}

var headings = map[atom.Atom]int{atom.H1: 1, atom.H2: 2, atom.H3: 3, atom.H4: 4, atom.H5: 5, atom.H6: 6}

var elementMarks = map[atom.Atom]Marks{
	atom.B: Bold, atom.Strong: Bold, atom.I: Italic, atom.Em: Italic, atom.Cite: Italic,
	atom.U: Underline, atom.Ins: Underline,
	atom.S: Strike, atom.Strike: Strike, atom.Del: Strike,
	atom.Code: Monospace, atom.Tt: Monospace, atom.Kbd: Monospace, atom.Samp: Monospace,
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
	if n.Type == html.ElementNode && htmlnode.Hides(n) {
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
		r.breakLine(sc)
		return
	case atom.Input:
		if strings.EqualFold(htmlnode.Attribute(n, "type"), "checkbox") {
			box := openBox
			if slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == "checked" }) {
				box = doneBox
			}
			r.add(box+" ", sc)
		}
		return
	case atom.Hr:
		r.whole(RuleBlock(), sc)
		return
	case atom.Pre:
		if code := onlyChild(n); code != nil && code.DataAtom == atom.Code {
			b := bareBlock(Code, []string{strings.TrimSuffix(strings.TrimPrefix(textOf(code), "\n"), "\n")})
			b.Language = codeLanguage(code)
			r.whole(b, sc)
			return
		}
	case atom.Details:
		r.fold(n, sc)
		return
	case atom.Table:
		if b, ok := dataTable(n, sc); ok {
			r.whole(b, sc)
			return
		}
	case atom.Td, atom.Th:
		r.space = len(r.line.Spans) > 0
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		r.walk(c, sc)
	}
	if block {
		r.endLine()
	}
	if n.DataAtom == atom.Li && !*sc.begun {
		r.emit(sc.block())
	}
	if n.DataAtom == atom.P {
		r.gap = true
	}
}

// fold reads the details n: its summary a fold, and the rest what stands in it.
func (r *htmlReader) fold(n *html.Node, sc scope) {
	head := Block{Kind: Fold, Open: slices.ContainsFunc(n.Attr, func(a html.Attribute) bool { return a.Key == "open" })}
	for c := range n.ChildNodes() {
		if c.DataAtom == atom.Summary {
			head.Spans = joined(nil, Span{Text: strings.Join(strings.Fields(textOf(c)), " ")})
		}
	}
	r.whole(head, sc)
	sc.kind, sc.list = Paragraph, 0
	sc.lists++
	for c := range n.ChildNodes() {
		if c.DataAtom != atom.Summary {
			r.walk(c, sc)
		}
	}
	r.endLine()
}

// enter is the scope inside element n, in sc.
func (r *htmlReader) enter(n *html.Node, sc scope) scope {
	sc.style.Marks |= elementMarks[n.DataAtom]
	switch a := n.DataAtom; {
	case a == atom.A:
		if l, err := ParseLink(htmlnode.Attribute(n, "href")); err == nil {
			sc.style.Link = l
		}
	case a == atom.Ul || a == atom.Ol:
		sc.list, sc.kind, sc.start = a, Paragraph, 0
		sc.lists++
		if n, err := strconv.Atoi(htmlnode.Attribute(n, "start")); err == nil && a == atom.Ol && n > 1 {
			sc.start = n
		}
	case a == atom.Li:
		sc.kind, sc.lists, sc.begun = Bullet, max(sc.lists, 1), new(bool)
		if sc.list == atom.Ol {
			sc.kind = Numbered
		}
	case a == atom.Blockquote:
		sc.kind, sc.list, sc.lists = Paragraph, 0, 0
		sc.quotes++
	case headings[a] > 0 && !sc.kind.Item():
		sc.kind = HeadingOf(headings[a])
	case a == atom.Pre:
		sc.pre = true
	}
	sc.style.Marks |= cssMarks(htmlnode.Attribute(n, "style"))
	return sc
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
		case (prop == "text-decoration" || prop == "text-decoration-line") && strings.Contains(val, "line-through"):
			m |= Strike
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
			r.breakLine(sc)
		case sc.pre:
			b.WriteRune(c)
		case c == noBreakSpace:
			r.spaceBefore(&b, sc.style)
			b.WriteByte(' ')
		case unicode.IsSpace(c):
			if !r.space && (len(r.line.Spans) > 0 || b.Len() > 0) {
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
	r.line.Spans = append(r.line.Spans, Span{Text: " ", Style: r.spaceStyle})
}

// picture puts the picture img names by a cid: URL on the line; an img
// naming none gives nothing.
func (r *htmlReader) picture(img *html.Node, sc scope) {
	src := strings.TrimSpace(htmlnode.Attribute(img, "src"))
	if len(src) < len(urischeme.CID) || !strings.EqualFold(src[:len(urischeme.CID)], urischeme.CID) {
		return
	}
	id, err := url.PathUnescape(src[len(urischeme.CID):])
	if err != nil {
		return
	}
	p, err := NewPicture(id, htmlnode.Attribute(img, "alt"))
	if err != nil {
		return
	}
	r.space = false
	r.put(Span{Picture: p}, sc)
}

// add puts text in sc's style on the line.
func (r *htmlReader) add(text string, sc scope) { r.put(Span{Text: text, Style: sc.style}, sc) }

// put puts sp on the line, which is a block of sc where sp begins it.
func (r *htmlReader) put(sp Span, sc scope) {
	if len(r.line.Spans) == 0 {
		r.line = sc.block()
	}
	r.line.Spans = append(r.line.Spans, sp)
}

// emit ends the line as block b, after the empty line a paragraph before it
// leaves, which lies in the quotes both do.
func (r *htmlReader) emit(b Block) {
	listed := func(b Block) bool { return b.Kind.Item() || b.Depth > 0 }
	if n := len(r.blocks); r.gap && n > 0 && (!listed(b) || !listed(r.blocks[n-1])) {
		r.blocks = append(r.blocks, Block{Quotes: min(r.blocks[n-1].Quotes, b.Quotes)})
	}
	r.gap = false
	r.blocks = append(r.blocks, b)
	r.line, r.space = Block{}, false
}

// endLine ends a line holding text.
func (r *htmlReader) endLine() {
	if len(r.line.Spans) > 0 {
		r.emit(r.line)
	}
	r.space = false
}

// breakLine ends the line, empty or not, as a line break does.
func (r *htmlReader) breakLine(sc scope) {
	if len(r.line.Spans) > 0 {
		r.emit(r.line)
		return
	}
	r.emit(sc.block())
}

// whole adds b, a block of an element read whole, where sc stands.
func (r *htmlReader) whole(b Block, sc scope) {
	b.Quotes, b.Depth = sc.quotes, sc.lists
	r.emit(b)
}

// onlyChild is the one element n holds, nil where it holds more than that
// and white space.
func onlyChild(n *html.Node) *html.Node {
	var only *html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch {
		case c.Type == html.TextNode && strings.TrimSpace(c.Data) == "", c.Type == html.CommentNode:
		case c.Type == html.ElementNode && only == nil:
			only = c
		default:
			return nil
		}
	}
	return only
}

// textOf is the text in n as it stands.
func textOf(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	var s strings.Builder
	for c := range n.ChildNodes() {
		s.WriteString(textOf(c))
	}
	return s.String()
}

// codeLanguage is the language the class of an element of code names.
func codeLanguage(n *html.Node) string {
	for class := range strings.FieldsSeq(htmlnode.Attribute(n, "class")) {
		if name, ok := strings.CutPrefix(class, languageClass); ok {
			return name
		}
	}
	return ""
}

// dataTable reads a table that sets out data: its first row all headers,
// every row as long and no cell holding a block. A page lays itself out in
// any other, whose text reads as text.
func dataTable(n *html.Node, sc scope) (Block, bool) {
	var rows [][][]Span
	var columns []Align
	for row := range n.Descendants() {
		if row.DataAtom != atom.Tr {
			if row.Type == html.ElementNode && blockElements[row.DataAtom] {
				return Block{}, false
			}
			continue
		}
		var cells [][]Span
		for cell := range row.ChildNodes() {
			if cell.DataAtom != atom.Th && cell.DataAtom != atom.Td {
				continue
			}
			if len(rows) == 0 {
				if cell.DataAtom != atom.Th {
					return Block{}, false
				}
				columns = append(columns, cellAlign(cell))
			}
			r := htmlReader{}
			for c := range cell.ChildNodes() {
				r.walk(c, scope{style: sc.style})
			}
			r.endLine()
			cells = append(cells, flat(r.blocks))
		}
		if len(cells) == 0 || len(cells) != len(columns) {
			return Block{}, false
		}
		rows = append(rows, cells)
	}
	if len(rows) == 0 {
		return Block{}, false
	}
	return Block{Kind: Table, Columns: columns}.gridded(rows), true
}

// cellAlign is how the style of a cell sets its text.
func cellAlign(n *html.Node) Align {
	for decl := range strings.SplitSeq(htmlnode.Attribute(n, "style"), ";") {
		if prop, val, ok := strings.Cut(decl, ":"); ok && strings.EqualFold(strings.TrimSpace(prop), "text-align") {
			name := strings.ToLower(strings.TrimSpace(val))
			for _, a := range [...]Align{AlignLeft, AlignCenter, AlignRight} {
				if alignNames[a] == name {
					return a
				}
			}
		}
	}
	return AlignNone
}
