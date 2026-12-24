package body

import (
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/htmlnode"
	"github.com/stubbedev/lys/lib/urischeme"
)

// textUse is what the text of an HTML message is read for.
type textUse uint8

const (
	// toRead is text in place of the page: what the page shows, and where
	// its links go.
	toRead textUse = iota
	// toPreview is text for a line of a list, with what a message hides for
	// that line to say.
	toPreview
)

// gapped are the elements an empty line stands around, and lined the others
// that begin a line of their own.
var (
	gapped = map[atom.Atom]bool{
		atom.P: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
		atom.Blockquote: true, atom.Pre: true, atom.Ul: true, atom.Ol: true, atom.Dl: true, atom.Hr: true, atom.Figure: true,
	}
	lined = map[atom.Atom]bool{
		atom.Div: true, atom.Li: true, atom.Table: true, atom.Tr: true, atom.Caption: true, atom.Section: true, atom.Article: true, atom.Header: true,
		atom.Footer: true, atom.Address: true, atom.Center: true, atom.Dt: true, atom.Dd: true, atom.Form: true,
		atom.Fieldset: true, atom.Legend: true, atom.Figcaption: true, atom.Nav: true, atom.Aside: true, atom.Main: true,
	}
)

// indent is how far each list moves the items of one within it in.
const indent = "  "

// textWriter writes an HTML tree as plain text of up to about limit bytes:
// white space folded as CSS folds it, quotes behind ">" and the items of a
// list behind a dash or their number.
type textWriter struct {
	use   textUse
	limit int
	out   strings.Builder
	// quotes is how many quotes what is written lies in, and quoted how many
	// the line before did; items are the lists it lies in, each by the
	// number of its next item, 0 for one without numbers.
	quotes, quoted int
	items          []int
	// marker stands before the next line, the first of an item.
	marker string
	pre    bool
	// breaks are the lines to end before what comes next, space whether a
	// space goes before it on the same line, and begun whether that line
	// has text.
	breaks int
	space  bool
	begun  bool
}

func htmlText(doc []byte, use textUse, limit int) (string, error) {
	root, err := parseHTML(doc)
	if err != nil {
		return "", err
	}
	w := textWriter{use: use, limit: limit}
	w.children(root)
	return string(clip([]byte(w.out.String()), limit)), nil
}

func (w *textWriter) children(n *html.Node) {
	for c := n.FirstChild; c != nil && w.out.Len() < w.limit; c = c.NextSibling {
		switch c.Type {
		case html.TextNode:
			w.text(c.Data)
		case html.ElementNode:
			w.element(c)
		}
	}
}

func (w *textWriter) element(n *html.Node) {
	if hidden[n.DataAtom] || w.use == toRead && htmlnode.Hides(n) {
		return
	}
	lines := 0
	switch {
	case gapped[n.DataAtom] && len(w.items) == 0:
		lines = 2
	case gapped[n.DataAtom], lined[n.DataAtom]:
		lines = 1
	}
	w.end(lines)
	switch n.DataAtom {
	case atom.Br:
		w.lineBreak()
	case atom.Hr:
		w.word("---")
	case atom.Img:
		w.text(htmlnode.Attribute(n, "alt"))
	case atom.Td, atom.Th:
		w.space = w.space || w.begun
		w.children(n)
	case atom.A:
		w.link(n)
	case atom.Blockquote:
		w.quotes++
		w.children(n)
		w.end(lines)
		w.quotes--
	case atom.Ul, atom.Ol:
		w.list(n)
	case atom.Li:
		w.item()
		w.children(n)
		w.marker = ""
	case atom.Pre:
		was := w.pre
		w.pre = true
		w.children(n)
		w.pre = was
	default:
		w.children(n)
	}
	w.end(lines)
}

func (w *textWriter) list(n *html.Node) {
	number := 0
	if n.DataAtom == atom.Ol {
		number = 1
		if start, err := strconv.Atoi(htmlnode.Attribute(n, "start")); err == nil && start > 0 {
			number = start
		}
	}
	w.items = append(w.items, number)
	w.children(n)
	w.items = w.items[:len(w.items)-1]
}

func (w *textWriter) item() {
	w.marker = "- "
	if at := len(w.items) - 1; at >= 0 && w.items[at] > 0 {
		w.marker = strconv.Itoa(w.items[at]) + ". "
		w.items[at]++
	}
}

// link writes what a link says and, behind it, where it goes unless it says
// that itself.
func (w *textWriter) link(n *html.Node) {
	before := w.out.Len()
	w.children(n)
	href := strings.TrimSpace(htmlnode.Attribute(n, "href"))
	if w.use != toRead || w.out.Len() == before || !hasPrefixFold(href, []string{urischeme.HTTP, urischeme.HTTPS, urischeme.Mailto, urischeme.Tel}) {
		return
	}
	said := w.out.String()[before:]
	if strings.Contains(said, bareAddress(href)) {
		return
	}
	w.space = true
	w.word("<" + href + ">")
}

// bareAddress is href as one would write it: without its scheme and a slash
// at its end.
func bareAddress(href string) string {
	_, rest, _ := strings.Cut(href, ":")
	return strings.TrimSuffix(strings.TrimPrefix(rest, "//"), "/")
}

// end has at least lines lines end before what comes next, none before the
// first.
func (w *textWriter) end(lines int) {
	if lines == 0 {
		return
	}
	w.space = false
	if w.out.Len() > 0 {
		w.breaks = max(w.breaks, lines)
	}
	if w.breaks > 0 {
		w.begun = false
	}
}

// lineBreak ends the line, empty or not.
func (w *textWriter) lineBreak() {
	w.space = false
	if w.out.Len() > 0 {
		w.breaks++
		w.begun = false
	}
}

func (w *textWriter) text(s string) {
	if w.pre {
		for i, line := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
			if i > 0 {
				w.lineBreak()
			}
			w.word(line)
		}
		return
	}
	for s != "" {
		at := strings.IndexFunc(s, foldable)
		if at != 0 {
			if at < 0 {
				at = len(s)
			}
			w.word(s[:at])
			s = s[at:]
			continue
		}
		w.space = w.space || w.begun
		s = strings.TrimLeftFunc(s, foldable)
	}
}

// foldable is the white space HTML folds: not a no-break space, and none of
// the wide ones.
func foldable(r rune) bool { return r < unicode.MaxASCII && unicode.IsSpace(r) }

// word writes s, on the line it is on or a new one behind the marks of the
// quotes and the list it lies in.
func (w *textWriter) word(s string) {
	if s == "" {
		return
	}
	for range min(w.breaks, maxBreaks) - 1 {
		w.out.WriteString("\n" + strings.Repeat(">", min(w.quotes, w.quoted)))
	}
	if w.breaks > 0 {
		w.out.WriteByte('\n')
	}
	switch {
	case !w.begun:
		w.out.WriteString(w.margin())
	case w.space:
		w.out.WriteByte(' ')
	}
	w.breaks, w.space, w.begun, w.quoted = 0, false, true, w.quotes
	w.out.WriteString(s)
}

// maxBreaks is the most lines that end at once: past two empty ones in a
// row, which is what a message without a shape of its own is full of, they
// say no more.
const maxBreaks = 3

func (w *textWriter) margin() string {
	var b strings.Builder
	if w.quotes > 0 {
		b.WriteString(strings.Repeat(">", w.quotes) + " ")
	}
	if len(w.items) > 0 {
		b.WriteString(strings.Repeat(indent, len(w.items)-1))
		if w.marker == "" {
			b.WriteString(indent)
		}
	}
	b.WriteString(w.marker)
	w.marker = ""
	return b.String()
}
