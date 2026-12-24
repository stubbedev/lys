// Package richtext is formatted text as a rich text editor edits it:
// a document of blocks (paragraphs, headings, bulleted and numbered list
// items, each in as many quotes as it lies in), each a line of runs of text
// in one style (bold, italic, underlined, linked), or a picture on a line of
// its own. A Doc is an immutable value:
// every edit returns a new one, sharing the blocks it left alone, so an
// editor keeps its history as the documents it went through. It reads
// and writes HTML and plain text.
package richtext

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/urischeme"
)

// Marks are the styles a run of text combines.
type Marks uint8

// The marks a run combines.
const (
	Bold Marks = 1 << iota
	Italic
	Underline
)

// Has reports whether m holds every mark of o.
func (m Marks) Has(o Marks) bool { return m&o == o }

// Link is where a run of text links to: an http, https or mailto
// address. The zero Link is no link.
type Link struct{ url string }

// ErrLink is a link refused: not a web or mail address.
var ErrLink = errors.New("not a web or mail address")

var linkSchemes = []string{"http", "https", "mailto"}

// ParseLink reads s as a link: an http, https or mailto URL, a bare
// mail address (a mailto link), or a bare host and path (an https
// link).
func ParseLink(s string) (Link, error) {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsFunc(s, unicode.IsSpace) || strings.ContainsFunc(s, unicode.IsControl) {
		return Link{}, fmt.Errorf("the link %q: %w", s, ErrLink)
	}
	if u, err := url.Parse(s); err == nil && u.Scheme != "" {
		scheme := strings.ToLower(u.Scheme)
		switch {
		case !slices.Contains(linkSchemes, scheme):
			return Link{}, fmt.Errorf("the link %q: the scheme %q: %w", s, u.Scheme, ErrLink)
		case scheme == "mailto" && u.Opaque == "":
			return Link{}, fmt.Errorf("the link %q: no address: %w", s, ErrLink)
		case scheme != "mailto" && u.Host == "":
			return Link{}, fmt.Errorf("the link %q: no host: %w", s, ErrLink)
		}
		u.Scheme = scheme
		return Link{url: u.String()}, nil
	}
	if a, err := mail.ParseAddress(s); err == nil && a.Address == s {
		return Link{url: urischeme.Mailto + s}, nil
	}
	host, _, _ := strings.Cut(s, "/")
	if !strings.Contains(host, ".") || strings.ContainsAny(host, "@:") {
		return Link{}, fmt.Errorf("the link %q: %w", s, ErrLink)
	}
	return ParseLink(urischeme.HTTPS + s)
}

// String is the link's address, "" for none.
func (l Link) String() string { return l.url }

// IsZero reports no link.
func (l Link) IsZero() bool { return l.url == "" }

// shown is the link as a person reads it: a mail address without its
// scheme.
func (l Link) shown() string {
	if addr, ok := strings.CutPrefix(l.url, urischeme.Mailto); ok {
		return addr
	}
	return l.url
}

// Style is how a run of text sets: its marks and its link.
type Style struct {
	Marks Marks
	Link  Link
}

// Span is a run of text in one style, or a picture. Its text holds no
// line break; a picture's is its one rune.
type Span struct {
	Text    string
	Style   Style
	Picture Picture
}

// Kind is what a block is.
type Kind uint8

// The kinds of block.
const (
	Paragraph Kind = iota
	Heading
	Bullet
	Numbered
)

// Kinds are every kind of block, in the order a toolbar offers them.
var Kinds = [...]Kind{Paragraph, Heading, Bullet, Numbered}

// next is the kind of the block a line break in a block of kind k
// starts: a heading's is a paragraph, a list's another item.
func (k Kind) next() Kind {
	if k == Heading {
		return Paragraph
	}
	return k
}

// Block is a line of a document: its kind, how many quotes it lies in, one
// in the other, and its runs.
type Block struct {
	Kind   Kind
	Quotes int
	Spans  []Span
}

// with is b with other runs.
func (b Block) with(spans []Span) Block {
	b.Spans = spans
	return b
}

// Equal reports whether b and o are the same line.
func (b Block) Equal(o Block) bool {
	return b.Kind == o.Kind && b.Quotes == o.Quotes && slices.Equal(b.Spans, o.Spans)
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
type Doc struct{ blocks []Block }

// New is the document of blocks, normalised: a span's line breaks
// split its block, empty runs go, neighbouring runs of one style join,
// a picture stands in a paragraph of its own, and no blocks are one
// empty paragraph.
func New(blocks ...Block) Doc {
	out := make([]Block, 0, len(blocks))
	for _, b := range blocks {
		cur := b.with(nil)
		for _, sp := range b.Spans {
			if !sp.Picture.IsZero() {
				cur.Spans = append(cur.Spans, sp)
				continue
			}
			for i, line := range strings.Split(strings.ReplaceAll(sp.Text, "\r\n", "\n"), "\n") {
				if i > 0 {
					out = append(out, normal(cur)...)
					cur = b.with(nil)
				}
				cur.Spans = append(cur.Spans, Span{Text: strings.ReplaceAll(line, "\r", ""), Style: sp.Style})
			}
		}
		out = append(out, normal(cur)...)
	}
	return Doc{blocks: out}
}

// normal is b with its runs joined where they share a style and its
// empty runs gone, split into blocks around each picture it holds: the
// text before and after a picture keeps b's kind, the picture stands
// in a paragraph in the same quotes. A block of no text is one empty block.
func normal(b Block) []Block {
	var out []Block
	spans := make([]Span, 0, len(b.Spans))
	for _, sp := range b.Spans {
		switch {
		case !sp.Picture.IsZero():
			if len(spans) > 0 {
				out = append(out, b.with(spans))
				spans = nil
			}
			picture := PictureBlock(sp.Picture)
			picture.Quotes = b.Quotes
			out = append(out, picture)
		case sp.Text == "":
		case len(spans) > 0 && spans[len(spans)-1].Style == sp.Style:
			spans[len(spans)-1].Text += sp.Text
		default:
			spans = append(spans, Span{Text: sp.Text, Style: sp.Style})
		}
	}
	if len(spans) > 0 || len(out) == 0 {
		out = append(out, b.with(spans))
	}
	return out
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
		if b.Kind != Paragraph || b.Quotes > 0 {
			return true
		}
		for _, sp := range b.Spans {
			if sp.Style != (Style{}) || !sp.Picture.IsZero() {
				return true
			}
		}
	}
	return false
}

// Equal reports whether d and o hold the same blocks.
func (d Doc) Equal(o Doc) bool {
	return slices.EqualFunc(d.all(), o.all(), Block.Equal)
}
