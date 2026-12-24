package body

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/urischeme"
	"github.com/stubbedev/lys/mail/mailapi"
)

// lineKind is how a line of plain text is set.
type lineKind uint8

const (
	// proseLine is text, in the font of the page.
	proseLine lineKind = iota
	// fixedLine is one whose columns or drawing need letters of one width.
	fixedLine
	// signatureLine is one of the sender's signature.
	signatureLine
)

// textBlock is lines of plain text set alike in as many quotes: a paragraph
// with the empty lines after it, or part of a long one.
type textBlock struct {
	quotes int
	kind   lineKind
	lines  []string
}

// blockLines is the most lines of one block, for a log without an empty line
// to be laid out in parts.
const blockLines = 64

// textBlocks is text, its lines ended by "\n", as the blocks it shows as.
func textBlocks(text string) []textBlock {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	quotes := make([]int, len(lines))
	for i, line := range lines {
		quotes[i], lines[i] = unquoted(line)
	}
	var out []textBlock
	for from := 0; from < len(lines); {
		to := from + 1
		for to < len(lines) && quotes[to] == quotes[from] {
			to++
		}
		out = appendBlocks(out, lines[from:to], quotes[from])
		from = to
	}
	return out
}

// maxQuotes is the most quotes a line is shown in; what is deeper keeps its
// marks.
const maxQuotes = 20

// unquoted is how many quotes line lies in and what it says there: "> > a"
// as ">> a".
func unquoted(line string) (int, string) {
	quotes, rest := 0, line
	for quotes < maxQuotes {
		next, ok := strings.CutPrefix(rest, ">")
		if !ok {
			next, ok = strings.CutPrefix(rest, " >")
			ok = ok && quotes > 0
		}
		if !ok {
			break
		}
		quotes, rest = quotes+1, next
	}
	if quotes > 0 {
		rest = strings.TrimPrefix(rest, " ")
	}
	return quotes, rest
}

func appendBlocks(out []textBlock, lines []string, quotes int) []textBlock {
	kinds := kindsOf(lines)
	b := textBlock{quotes: quotes, kind: kinds[0]}
	flush := func() {
		if len(b.lines) > 0 {
			out = append(out, b)
		}
		b.lines = nil
	}
	for i, line := range lines {
		blank := strings.TrimSpace(line) == ""
		ends := i > 0 && strings.TrimSpace(lines[i-1]) == "" && !blank
		if ends || kinds[i] != b.kind || len(b.lines) == blockLines {
			flush()
			b.kind = kinds[i]
		}
		b.lines = append(b.lines, line)
	}
	flush()
	return out
}

// kindsOf is how each of lines is set: from a signature mark on all as the
// signature, from the head of a diff on all as the diff, and the lines of a
// paragraph that has a drawing or columns fixed.
func kindsOf(lines []string) []lineKind {
	kinds := make([]lineKind, len(lines))
	diff := false
	for from := 0; from < len(lines); {
		if startsSignature(lines, from) {
			for i := from; i < len(lines); i++ {
				kinds[i] = signatureLine
			}
			return kinds
		}
		to := from + 1
		for to < len(lines) && !startsSignature(lines, to) && (strings.TrimSpace(lines[to]) == "" || strings.TrimSpace(lines[to-1]) != "") {
			to++
		}
		diff = diff || startsDiff(lines[from:to])
		if diff || drawn(lines[from:to]) || inColumns(lines[from:to]) {
			for i := from; i < to; i++ {
				kinds[i] = fixedLine
			}
		}
		from = to
	}
	return kinds
}

// maxSignature is the most lines a signature has below a mark that lost its
// space.
const maxSignature = 12

// startsSignature reports whether the signature of lines begins at the line i.
func startsSignature(lines []string, i int) bool {
	return lines[i] == mailapi.SignatureMark || i > 0 && len(lines)-i <= maxSignature && lines[i] == strings.TrimSpace(mailapi.SignatureMark)
}

var diffHead = regexp.MustCompile(`^(?:diff --git |Index: |@@ -\d+(?:,\d+)? \+\d+(?:,\d+)? @@)`)

func startsDiff(lines []string) bool {
	for i, line := range lines {
		if diffHead.MatchString(line) || i > 0 && strings.HasPrefix(line, "+++ ") && strings.HasPrefix(lines[i-1], "--- ") {
			return true
		}
	}
	return false
}

// drawn reports whether lines hold box drawing characters or block elements.
func drawn(lines []string) bool {
	for _, line := range lines {
		if strings.ContainsFunc(line, func(r rune) bool { return r >= 0x2500 && r <= 0x259f }) {
			return true
		}
	}
	return false
}

// inColumns reports whether two lines after one another have text that
// begins at the same column behind a gap, or bars at two columns the same.
func inColumns(lines []string) bool {
	var before columns
	for _, line := range lines {
		now := columnsOf(line)
		if common(before.texts, now.texts) >= 1 || common(before.bars, now.bars) >= 2 {
			return true
		}
		before = now
	}
	return false
}

// columns are where things stand in a line, in order: what begins behind a
// gap of two spaces or more or a tab, but for one behind the end of a
// sentence, and the bars.
type columns struct{ texts, bars []int }

func columnsOf(line string) columns {
	var out columns
	column, gap := 0, 0
	last := rune(0)
	for _, r := range line {
		switch r {
		case '\t':
			gap += 2
		case ' ':
			gap++
		default:
			if gap >= 2 && last != 0 && !strings.ContainsRune(".?!:", last) {
				out.texts = append(out.texts, column)
			}
			if r == '|' {
				out.bars = append(out.bars, column)
			}
			last, gap = r, 0
		}
		column++
	}
	return out
}

// common is how many numbers a and b, both in order, share.
func common(a, b []int) int {
	n := 0
	for len(a) > 0 && len(b) > 0 {
		switch {
		case a[0] < b[0]:
			a = a[1:]
		case a[0] > b[0]:
			b = b[1:]
		default:
			n, a, b = n+1, a[1:], b[1:]
		}
	}
	return n
}

// unflowed is text of format=flowed with the lines its sender's program broke
// joined again, and the spaces it stuffed taken out (RFC 3676 section 4);
// joined says the space at a broken line's end was put there too (DelSp).
func unflowed(text string, delSp bool) string {
	var out strings.Builder
	out.Grow(len(text))
	open, depth := false, 0
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		rest := strings.TrimLeft(line, ">")
		quotes := len(line) - len(rest)
		rest = strings.TrimPrefix(rest, " ")
		mark := rest == mailapi.SignatureMark
		if open && (mark || quotes != depth) {
			out.WriteString("\r\n")
			open = false
		}
		if !open && quotes > 0 {
			out.WriteString(strings.Repeat(">", quotes))
			if rest != "" {
				out.WriteByte(' ')
			}
		}
		if !open && quotes == 0 && strings.HasPrefix(rest, ">") {
			out.WriteByte(' ')
		}
		open, depth = !mark && strings.HasSuffix(rest, " "), quotes
		if open && delSp {
			rest = rest[:len(rest)-1]
		}
		out.WriteString(rest)
		if !open {
			out.WriteString("\r\n")
		}
	}
	return out.String()
}

// address finds a web or mail address in text.
var address = regexp.MustCompile(`(?i)\b(?:https?://|mailto:|www\.)[^\s<>"\x{ab}\x{bb}\x{201c}\x{201d}]+|\b[a-z0-9][a-z0-9._%+-]*@[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}\b`)

// linkedText are the nodes that show text, each address in it a link.
func linkedText(text string) []*html.Node {
	var out []*html.Node
	add := func(s string) {
		if s != "" {
			out = append(out, &html.Node{Type: html.TextNode, Data: s})
		}
	}
	at := 0
	for _, m := range address.FindAllStringIndex(text, -1) {
		said := withoutPunctuation(text[m[0]:m[1]])
		href, ok := hrefOf(said)
		if !ok {
			continue
		}
		add(text[at:m[0]])
		a := element(atom.A, html.Attribute{Key: "href", Val: href})
		a.AppendChild(&html.Node{Type: html.TextNode, Data: said})
		out = append(out, a)
		at = m[0] + len(said)
	}
	add(text[at:])
	return out
}

// hrefOf is the address said names, false for a beginning with nothing
// behind it.
func hrefOf(said string) (string, bool) {
	low := strings.ToLower(said)
	for _, begin := range []string{urischeme.HTTP, urischeme.HTTPS, urischeme.Mailto, bareHost} {
		if rest, ok := strings.CutPrefix(low, begin); ok {
			if begin == bareHost {
				said = urischeme.HTTPS + said
			}
			return said, rest != ""
		}
	}
	return urischeme.Mailto + said, true
}

// withoutPunctuation is an address without what ends the sentence it stands
// in: punctuation, and a bracket opened before it.
func withoutPunctuation(s string) string {
	unopened := map[rune]int{}
	for _, pair := range []string{"()", "[]", "{}"} {
		closing, _ := utf8.DecodeLastRuneInString(pair)
		unopened[closing] = strings.Count(s, pair[1:]) - strings.Count(s, pair[:1])
	}
	for s != "" {
		r, n := utf8.DecodeLastRuneInString(s)
		left, closes := unopened[r]
		if closes && left <= 0 || !closes && !strings.ContainsRune(".,;:!?'*_~\u2019\u2026", r) {
			break
		}
		if closes {
			unopened[r]--
		}
		s = s[:len(s)-n]
	}
	return s
}

// The styles of the blocks of plain text, each broken as its sender broke it
// and a long word broken too. None has a colour, so the look it is shown in
// gives them theirs.
const (
	wrapStyle      = "white-space:pre-wrap;overflow-wrap:anywhere"
	fixedStyle     = wrapStyle + ";font-family:monospace"
	signatureStyle = wrapStyle + ";opacity:.7"
	quoteStyle     = "margin:0;padding-left:.75em;border-left:3px solid rgba(128,128,128,.5)"
)

var lineStyles = [...]string{proseLine: wrapStyle, fixedLine: fixedStyle, signatureLine: signatureStyle}

// textNode is text on a page, less its control characters, which a page
// would show as boxes; a form feed and a lone carriage return break the line.
func textNode(text []byte, margin string) *html.Node {
	clean := strings.Map(func(r rune) rune {
		switch {
		case r == '\t' || r == '\n':
			return r
		case r == '\r' || r == '\f':
			return '\n'
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, strings.ReplaceAll(string(text), "\r\n", "\n"))
	root := element(atom.Div, html.Attribute{Key: "style", Val: margin})
	within, quotes := root, 0
	for _, b := range textBlocks(clean) {
		for ; quotes > b.quotes; quotes-- {
			within = within.Parent
		}
		for ; quotes < b.quotes; quotes++ {
			quote := element(atom.Blockquote, html.Attribute{Key: "type", Val: cited}, html.Attribute{Key: "style", Val: quoteStyle})
			within.AppendChild(quote)
			within = quote
		}
		within.AppendChild(b.node())
	}
	return root
}

// node is the block on a page. A line break at its end shows nothing there,
// so an empty last line has two.
func (b textBlock) node() *html.Node {
	n := element(atom.Div, html.Attribute{Key: "style", Val: lineStyles[b.kind]})
	text := strings.Join(b.lines, "\n")
	if b.lines[len(b.lines)-1] == "" {
		text += "\n"
	}
	for _, c := range linkedText(text) {
		n.AppendChild(c)
	}
	return n
}
