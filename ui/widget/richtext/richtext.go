// Package richtext is formatted text as a block editor edits it: a
// document of blocks (paragraphs, headings, list items and tasks, code,
// tables, rules, each in as many quotes and list items as it lies in),
// each a line of runs of text in one style (bold, italic, linked and so
// on), or a picture on a line of its own. A Doc is an immutable value:
// every edit returns a new one, sharing the blocks it left alone, so an
// editor keeps its history as the documents it went through. It reads
// and writes Markdown, HTML and plain text; a document read from Markdown
// is written back byte for byte but for the blocks an edit changed.
package richtext

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Marks are the styles a run of text combines.
type Marks uint8

// The marks a run combines.
const (
	Bold Marks = 1 << iota
	Italic
	Underline
	Strike
	Monospace

	allMarks = Bold | Italic | Underline | Strike | Monospace
)

// Has reports whether m holds every mark of o.
func (m Marks) Has(o Marks) bool { return m&o == o }

// Style is how a run of text sets: its marks and its link, and between two
// documents compared what became of it.
type Style struct {
	Marks  Marks
	Link   Link
	Change Change
}

// LineBreak is the rune of a line break inside a block, as Shift+Enter
// makes: a new line, not a new block. Code, Table and Source blocks break
// their lines with a newline instead.
const LineBreak = '\u2028'

// Span is a run of text in one style, a picture or a thing. Its text holds
// no newline outside the blocks of many lines; a picture's and a thing's
// is its one rune.
type Span struct {
	Text    string
	Style   Style
	Picture Picture
	Thing   Thing
}

// object reports whether the span is a thing rather than text, which
// stands on a line of its own.
func (s Span) object() bool { return s.Thing != NoThing || !s.Picture.IsZero() }

// Kind is what a block is.
type Kind uint8

// The kinds of block. A Table's text is its cells, each separated from
// the next by a tab and each row from the next by a newline, the first
// row its header. A Source block is Markdown the document holds no form
// for (HTML, a link's definition, a file's front matter), shown and
// edited as it is written. A Fold is a line that hides what stands in it, one
// Depth deeper, as an item of a list holds it. A Callout is the head of a quote
// and Contents a list of the headings, which the document writes itself.
const (
	Paragraph Kind = iota
	Heading1
	Heading2
	Heading3
	Heading4
	Heading5
	Heading6
	Bullet
	Numbered
	Task
	Code
	Table
	Rule
	Source
	Fold
	Callout
	Contents
)

// HeadingLevels is how many levels of heading there are.
const HeadingLevels = int(Heading6-Heading1) + 1

// HeadingOf is the heading of level, from 1 to HeadingLevels, clamped.
func HeadingOf(level int) Kind { return Heading1 + Kind(min(max(level, 1), HeadingLevels)-1) }

// Level is the level of a heading, 0 for any other kind.
func (k Kind) Level() int {
	if k < Heading1 || k > Heading6 {
		return 0
	}
	return int(k-Heading1) + 1
}

// Item reports whether k is an item of a list.
func (k Kind) Item() bool { return k == Bullet || k == Numbered || k == Task }

// Holds reports whether blocks can stand in one of kind k.
func (k Kind) Holds() bool { return k.Item() || k == Fold }

// lines reports whether a block of kind k holds lines of text rather than
// one, broken by newlines.
func (k Kind) lines() bool { return k == Code || k == Table || k == Source }

// verbatim reports whether a block of kind k holds bare text, without
// styles.
func (k Kind) verbatim() bool { return k == Code || k == Source }

// next is the kind of the block a line break in a block of kind k
// starts: a heading's is a paragraph, a list's another item.
func (k Kind) next() Kind {
	if k.Item() {
		return k
	}
	return Paragraph
}

// Align is how a table's column sets its cells.
type Align uint8

// The alignments of a column.
const (
	AlignNone Align = iota
	AlignLeft
	AlignCenter
	AlignRight
)

// Block is a line of a document: its kind, how many quotes it lies in, one
// in the other, how many list items, and its runs.
type Block struct {
	Kind   Kind
	Quotes int
	// Depth is how many list items the block stands in, itself not
	// counted: 0 for an item of an outermost list.
	Depth int
	// Done reports a Task done.
	Done bool
	// Open reports a Fold open.
	Open bool
	// Start is the number the first item of a Numbered list has, 0 for one.
	Start int
	// Language is what follows a Code block's opening fence: the name of
	// its language first.
	Language string
	// Columns are the alignments of a Table's columns.
	Columns []Align
	Spans   []Span

	// written is how the Markdown the block was read from writes it, nil
	// for a block an edit made.
	written *written
}

// with is b with other runs.
func (b Block) with(spans []Span) Block {
	b.Spans = spans
	return b
}

// fresh is b as an edit makes it, written nowhere yet.
func (b Block) fresh() Block {
	b.written = nil
	return b
}

// as is b as a block of kind k, what only its old kind has gone.
func (b Block) as(k Kind) Block {
	if b.Kind == k {
		return b
	}
	spans := b.Spans
	if k == Fold {
		spans = flatText(spans)
	}
	return Block{Kind: k, Quotes: b.Quotes, Depth: b.Depth, Open: k == Fold, Spans: spans, written: b.written}
}

// Equal reports whether b and o are the same line.
func (b Block) Equal(o Block) bool {
	return b.Kind == o.Kind && b.Quotes == o.Quotes && b.Depth == o.Depth && b.Done == o.Done && b.Open == o.Open && b.Start == o.Start &&
		b.Language == o.Language && slices.Equal(b.Columns, o.Columns) && slices.Equal(b.Spans, o.Spans)
}

// Text is the block's text, its runs joined.
func (b Block) Text() string {
	var s strings.Builder
	for _, sp := range b.Spans {
		s.WriteString(sp.Text)
	}
	return s.String()
}

// Len is the block's length in runes.
func (b Block) Len() int {
	n := 0
	for _, sp := range b.Spans {
		n += utf8.RuneCountInString(sp.Text)
	}
	return n
}

// Pos is a place in a document: before the rune Offset of its Block.
type Pos struct {
	Block, Offset int
}

// Before reports whether p comes before q.
func (p Pos) Before(q Pos) bool {
	return p.Block < q.Block || p.Block == q.Block && p.Offset < q.Offset
}

// Order is p and q in document order.
func Order(p, q Pos) (Pos, Pos) {
	if q.Before(p) {
		return q, p
	}
	return p, q
}

// Doc is a document: at least one block. The zero Doc is one empty
// paragraph.
type Doc struct {
	blocks []Block
	// file is the Markdown file the document was read from, nil for none.
	file *file
}

// of is a document of blocks in d's file.
func (d Doc) of(blocks []Block) Doc { return Doc{blocks: blocks, file: d.file} }

// New is the document of blocks, normalised: a span's newlines split a
// block of one line, empty runs go, neighbouring runs of one style join,
// a picture and a thing stand in a block of their own, a table's rows have
// a cell a column, a block stands in no more list items than the ones
// before it make, and no blocks are one empty paragraph.
func New(blocks ...Block) Doc {
	out := make([]Block, 0, len(blocks))
	for _, b := range blocks {
		if b.Kind.lines() {
			out = append(out, normal(b)...)
			continue
		}
		cur := b.with(nil)
		for _, sp := range b.Spans {
			if sp.object() {
				cur.Spans = append(cur.Spans, sp)
				continue
			}
			for i, line := range strings.Split(strings.ReplaceAll(sp.Text, "\r\n", "\n"), "\n") {
				if i > 0 {
					out = append(out, normal(cur)...)
					cur = b.fresh().with(nil)
				}
				cur.Spans = append(cur.Spans, Span{Text: strings.ReplaceAll(line, "\r", ""), Style: sp.Style})
			}
		}
		out = append(out, normal(cur)...)
	}
	return Doc{blocks: nested(out)}
}

// nested is blocks with the depth of each held to what the blocks before
// it make: one more than an item's it stands in at most, and none past a
// change of quotes. It changes blocks in place.
func nested(blocks []Block) []Block {
	most := 0
	for i := range blocks {
		b := &blocks[i]
		if b.Kind == Callout {
			b.Quotes = max(b.Quotes, 1)
		}
		if i > 0 && b.Quotes != blocks[i-1].Quotes {
			most = 0
		}
		if b.Depth = min(b.Depth, most); b.Kind.Holds() {
			most = b.Depth + 1
		} else {
			most = b.Depth
		}
	}
	return blocks
}

// normal is b with its runs joined where they share a style and its
// empty runs gone, split into blocks around each picture and rule it
// holds: the text before and after keeps b's kind, the picture stands in
// a paragraph in the same quotes and list items. A block of no text is one
// empty block.
func normal(b Block) []Block {
	switch b.Kind {
	case Code, Source:
		return []Block{b.with(verbatim(b.Spans))}
	case Table:
		return []Block{b.squared()}
	case Fold:
		b.Spans = flatText(b.Spans)
		return []Block{b}
	case Rule, Callout, Contents:
		b = b.as(Paragraph)
	}
	var out []Block
	spans := make([]Span, 0, len(b.Spans))
	flush := func(next Block) {
		if len(spans) > 0 {
			out = append(out, b.with(spans))
			b, spans = b.fresh(), nil
		}
		next.Quotes, next.Depth, next.written = b.Quotes, b.Depth, b.written
		b = b.fresh()
		out = append(out, next)
	}
	for _, sp := range b.Spans {
		switch {
		case sp.Thing != NoThing:
			flush(sp.Thing.block())
		case !sp.Picture.IsZero():
			flush(PictureBlock(sp.Picture))
		default:
			spans = joined(spans, sp)
		}
	}
	if len(spans) > 0 || len(out) == 0 {
		out = append(out, b.with(spans))
	}
	return out
}

// joined is spans with the run sp after them, joined with the last where
// they share a style.
func joined(spans []Span, sp Span) []Span {
	n := len(spans)
	switch {
	case sp.Text == "":
	case n > 0 && spans[n-1].Style == sp.Style:
		spans[n-1].Text += sp.Text
	default:
		spans = append(spans, Span{Text: sp.Text, Style: sp.Style})
	}
	return spans
}

// verbatim is the text of spans as one run without a style.
func verbatim(spans []Span) []Span {
	text := Block{Spans: spans}.Text()
	if text == "" {
		return nil
	}
	return []Span{{Text: text}}
}

// place is the place rune at of the text blocks hold, read as one line,
// stands at among them: at the end of a block rather than at the start
// of the next.
func place(blocks []Block, at int) Pos {
	for i, b := range blocks {
		n := b.Len()
		if at <= n || i == len(blocks)-1 {
			return Pos{Block: i, Offset: min(at, n)}
		}
		at -= n
	}
	return Pos{}
}

// FromPlain is plain text as a document: a paragraph a line.
func FromPlain(s string) Doc { return New(Block{Spans: []Span{{Text: s}}}) }

// Len is how many blocks the document holds.
func (d Doc) Len() int { return max(len(d.blocks), 1) }

// Block is block i. Its runs are the document's: read, never written.
func (d Doc) Block(i int) Block {
	if len(d.blocks) == 0 {
		return Block{}
	}
	return d.blocks[i]
}

// all is the blocks, one empty paragraph for the zero Doc.
func (d Doc) all() []Block {
	if len(d.blocks) == 0 {
		return []Block{{}}
	}
	return d.blocks
}

// End is the place after the document's last rune.
func (d Doc) End() Pos {
	last := d.Len() - 1
	return Pos{Block: last, Offset: d.Block(last).Len()}
}

// Clamp is p moved into the document.
func (d Doc) Clamp(p Pos) Pos {
	p.Block = min(max(p.Block, 0), d.Len()-1)
	p.Offset = min(max(p.Offset, 0), d.Block(p.Block).Len())
	return p
}

// Text is the document's text: its blocks' joined by line breaks.
func (d Doc) Text() string {
	lines := make([]string, d.Len())
	for i, b := range d.all() {
		lines[i] = b.Text()
	}
	return strings.Join(lines, "\n")
}

// Offset is p as a rune offset into Text.
func (d Doc) Offset(p Pos) int {
	p = d.Clamp(p)
	n := 0
	for i := range p.Block {
		n += d.Block(i).Len() + 1
	}
	return n + p.Offset
}

// PosAt is the place at rune offset o into Text, clamped into the
// document.
func (d Doc) PosAt(o int) Pos {
	for i, b := range d.all() {
		n := b.Len()
		if o <= n {
			return Pos{Block: i, Offset: max(o, 0)}
		}
		o -= n + 1
	}
	return d.End()
}

// Formatted reports whether the document holds anything plain text
// cannot: a mark, a link, a picture, a quote, or a block other than a
// paragraph.
func (d Doc) Formatted() bool {
	for _, b := range d.all() {
		if b.Kind != Paragraph || b.Quotes > 0 || b.Depth > 0 {
			return true
		}
		for _, sp := range b.Spans {
			if sp.Style != (Style{}) || sp.object() {
				return true
			}
		}
	}
	return false
}

// Equal reports whether d and o hold the same blocks, wherever they were
// read from.
func (d Doc) Equal(o Doc) bool {
	return slices.EqualFunc(d.all(), o.all(), Block.Equal)
}
