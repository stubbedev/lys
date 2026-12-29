package web

import (
	"bytes"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/htmlnode"
)

// unread are the elements whose content is no text of the page.
var unread = []atom.Atom{
	atom.Script, atom.Style, atom.Noscript, atom.Template, atom.Svg, atom.Iframe, atom.Object, atom.Canvas, atom.Head,
	atom.Button, atom.Input, atom.Select, atom.Textarea,
}

// around are the elements that hold what stands around the text of a page.
var around = []atom.Atom{atom.Nav, atom.Footer, atom.Aside}

// inline are the elements that stand within a line. Every other begins a
// block of its own.
var inline = []atom.Atom{
	0, atom.A, atom.Abbr, atom.B, atom.Bdi, atom.Bdo, atom.Br, atom.Cite, atom.Code, atom.Data, atom.Del, atom.Dfn, atom.Em, atom.Font, atom.I, atom.Img, atom.Ins,
	atom.Kbd, atom.Label, atom.Mark, atom.Q, atom.S, atom.Samp, atom.Small, atom.Span, atom.Strong, atom.Sub, atom.Sup, atom.Time, atom.Tt, atom.U, atom.Var, atom.Wbr,
}

const (
	// maxNested is how deep lists and quotes are told apart.
	maxNested = 8
	// leastMain is how much text the main part of a page must hold to stand
	// for all of it.
	leastMain = 200
)

// writer writes a page as Markdown, or with plain as its text alone.
type writer struct {
	base  *url.URL
	plain bool
	// whole is a page that is written with what stands around its text.
	whole bool
}

// written is the text of a page: that of its main part when it says which one
// that is. What the page hides is left out.
func written(page *html.Node, base *url.URL, plain bool) string {
	w := writer{base: base, plain: plain}
	if at := find(page, atom.Base); at != nil {
		if u, err := base.Parse(htmlnode.Attribute(at, "href")); err == nil {
			w.base = u
		}
	}
	title := ""
	if at := find(page, atom.Title); at != nil {
		title = w.line(at)
	}
	body := ""
	for _, a := range []atom.Atom{atom.Main, atom.Article} {
		if at := find(page, a); at != nil && len(body) < leastMain {
			body = w.join(at)
		}
	}
	if len(body) < leastMain {
		body = w.join(page)
	}
	if strings.TrimSpace(body) == "" {
		w.whole = true
		body = w.join(page)
	}
	if title != "" && !strings.Contains(beginning(body), title) {
		body = w.heading(1) + title + "\n\n" + body
	}
	return strings.TrimSpace(body)
}

func beginning(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}

func find(n *html.Node, a atom.Atom) *html.Node {
	for d := range n.Descendants() {
		if d.Type == html.ElementNode && d.DataAtom == a {
			return d
		}
	}
	return nil
}

func (w writer) skips(n *html.Node) bool {
	return n.Type == html.CommentNode || n.Type == html.DoctypeNode ||
		n.Type == html.ElementNode && (slices.Contains(unread, n.DataAtom) || !w.whole && slices.Contains(around, n.DataAtom) || htmlnode.Hides(n))
}

func (w writer) join(n *html.Node) string { return strings.Join(w.blocks(nil, n, 0), "\n\n") }

func (w writer) heading(level int) string {
	if w.plain {
		return ""
	}
	return strings.Repeat("#", level) + " "
}

// blocks appends the blocks that n holds to out.
func (w writer) blocks(out []string, n *html.Node, nested int) []string {
	var line spaced
	flush := func() {
		if text := line.end(); text != "" {
			out = append(out, text)
		}
	}
	for c := range n.ChildNodes() {
		switch {
		case w.skips(c):
		case c.Type == html.TextNode || c.Type == html.ElementNode && slices.Contains(inline, c.DataAtom) && !holdsBlock(c):
			w.inline(&line, c)
		default:
			flush()
			out = w.block(out, c, nested)
		}
	}
	flush()
	return out
}

// holdsBlock reports an element of a line that a block was put in, as whole
// cards are often links. It looks no deeper than one element.
func holdsBlock(n *html.Node) bool {
	for c := range n.ChildNodes() {
		if c.Type == html.ElementNode && !slices.Contains(inline, c.DataAtom) && !slices.Contains(unread, c.DataAtom) {
			return true
		}
	}
	return false
}

func (w writer) block(out []string, n *html.Node, nested int) []string {
	switch n.DataAtom {
	case atom.H1, atom.H2, atom.H3, atom.H4, atom.H5, atom.H6:
		if text := w.line(n); text != "" {
			out = append(out, w.heading(int(n.Data[1]-'0'))+text)
		}
		return out
	case atom.Pre:
		return append(out, w.code(n))
	case atom.Hr:
		if w.plain {
			return out
		}
		return append(out, "---")
	case atom.Table:
		return w.table(out, n, nested)
	case atom.Ul, atom.Ol:
		if nested < maxNested {
			return append(out, w.list(n, nested))
		}
	case atom.Blockquote:
		if nested < maxNested && !w.plain {
			return append(out, indented(strings.Join(w.blocks(nil, n, nested+1), "\n\n"), "> ", "> "))
		}
	}
	return w.blocks(out, n, nested)
}

func (w writer) line(n *html.Node) string {
	var line spaced
	for c := range n.ChildNodes() {
		if !w.skips(c) {
			w.inline(&line, c)
		}
	}
	return strings.ReplaceAll(line.end(), "\n", " ")
}

const fence = "```"

func (w writer) code(n *html.Node) string {
	var text strings.Builder
	language := ""
	for d := range n.Descendants() {
		switch {
		case d.Type == html.TextNode:
			text.WriteString(d.Data)
		case d.DataAtom == atom.Br:
			text.WriteByte('\n')
		case d.DataAtom == atom.Code:
			for class := range strings.FieldsSeq(htmlnode.Attribute(d, "class")) {
				if name, ok := strings.CutPrefix(class, "language-"); ok {
					language = name
				}
			}
		}
	}
	code := strings.Trim(text.String(), "\n")
	if w.plain {
		return code
	}
	marks := fence
	for strings.Contains(code, marks) {
		marks += "`"
	}
	return marks + language + "\n" + code + "\n" + marks
}

func (w writer) list(n *html.Node, nested int) string {
	var items []string
	number := 1
	if from, err := strconv.Atoi(htmlnode.Attribute(n, "start")); err == nil {
		number = from
	}
	for c := range n.ChildNodes() {
		if w.skips(c) || c.Type != html.ElementNode {
			continue
		}
		mark := "- "
		if n.DataAtom == atom.Ol {
			mark = strconv.Itoa(number) + ". "
			number++
		}
		items = append(items, indented(strings.Join(w.blocks(nil, c, nested+1), "\n"), mark, strings.Repeat(" ", len(mark))))
	}
	return strings.Join(items, "\n")
}

// indented puts first before the first line of text and rest before each
// other.
func indented(text, first, rest string) string {
	return first + strings.ReplaceAll(text, "\n", "\n"+rest)
}

// table writes a table by its rows. One that holds another lays a page out,
// and is written as what it holds.
func (w writer) table(out []string, n *html.Node, nested int) []string {
	if find(n, atom.Table) != nil {
		return w.blocks(out, n, nested)
	}
	var rows []string
	for d := range n.Descendants() {
		if d.DataAtom != atom.Tr || w.skips(d) {
			continue
		}
		var cells []string
		for c := range d.ChildNodes() {
			if (c.DataAtom == atom.Td || c.DataAtom == atom.Th) && !w.skips(c) {
				cells = append(cells, strings.ReplaceAll(strings.Join(strings.Fields(strings.Join(w.blocks(nil, c, maxNested), " ")), " "), "|", `\|`))
			}
		}
		if len(cells) == 0 {
			continue
		}
		rows = append(rows, "| "+strings.Join(cells, " | ")+" |")
		if len(rows) == 1 {
			rows = append(rows, strings.Repeat("| --- ", len(cells))+"|")
		}
	}
	if len(rows) == 0 {
		return out
	}
	return append(out, strings.Join(rows, "\n"))
}

// marks are what stands around the text of an element of a line.
var marks = map[atom.Atom]string{
	atom.B: "**", atom.Strong: "**", atom.I: "*", atom.Em: "*", atom.Code: "`", atom.Kbd: "`", atom.Samp: "`", atom.Tt: "`", atom.Del: "~~", atom.S: "~~",
}

func (w writer) inline(line *spaced, n *html.Node) {
	switch {
	case w.skips(n):
		return
	case n.Type == html.TextNode:
		line.text(n.Data)
		return
	case n.DataAtom == atom.Br:
		line.breaks()
		return
	case n.DataAtom == atom.Img:
		if alt := strings.TrimSpace(htmlnode.Attribute(n, "alt")); alt != "" {
			line.text("[picture: " + alt + "]")
		}
		return
	}
	before, after := marks[n.DataAtom], marks[n.DataAtom]
	if n.DataAtom == atom.A {
		if to := w.link(n); to != "" {
			before, after = "[", "]("+to+")"
		}
	}
	if w.plain {
		before, after = "", ""
	}
	line.within(before, after, func() {
		for c := range n.ChildNodes() {
			w.inline(line, c)
		}
	})
}

// link is where a link leads, "" for a place in the page itself or one that is
// no address.
func (w writer) link(n *html.Node) string {
	href := strings.TrimSpace(htmlnode.Attribute(n, "href"))
	if href == "" || href[0] == '#' {
		return ""
	}
	to, err := w.base.Parse(href)
	if err != nil || !isWeb(to) {
		return ""
	}
	return strings.NewReplacer("(", "%28", ")", "%29", " ", "%20").Replace(to.String())
}

// spaced is a line that is written with single spaces between its words.
type spaced struct {
	out bytes.Buffer
	// gap is white space that is written before the next word.
	gap bool
	// begun is where the text of the innermost mark begins, before which no
	// white space is written.
	begun int
}

func (s *spaced) fill() {
	if s.gap && s.out.Len() > s.begun && !bytes.HasSuffix(s.out.Bytes(), []byte{'\n'}) {
		s.out.WriteByte(' ')
	}
	s.gap = false
}

func (s *spaced) text(text string) {
	for _, r := range text {
		if unicode.IsSpace(r) {
			s.gap = true
			continue
		}
		s.fill()
		s.out.WriteRune(r)
	}
}

func (s *spaced) breaks() {
	s.gap = false
	if s.out.Len() > 0 {
		s.out.WriteByte('\n')
	}
}

// within writes what do does between before and after, and neither when it
// writes nothing.
func (s *spaced) within(before, after string, do func()) {
	if before == "" {
		do()
		return
	}
	start, gap := s.out.Len(), s.gap
	s.fill()
	s.out.WriteString(before)
	outer, held := s.begun, s.out.Len()
	s.begun = held
	do()
	s.begun = outer
	if s.out.Len() == held {
		s.out.Truncate(start)
		s.gap = gap || s.gap
		return
	}
	s.out.WriteString(after)
}

func (s *spaced) end() string {
	text := strings.TrimSpace(s.out.String())
	s.out.Reset()
	s.gap = false
	return text
}
