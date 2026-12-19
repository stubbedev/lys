package iwa

import (
	"fmt"
)

// Kind is the application a document is of.
type Kind uint8

// The applications: Pages, Numbers and Keynote.
const (
	Pages Kind = iota + 1
	Numbers
	Keynote
)

func (k Kind) String() string {
	switch k {
	case Pages:
		return "Pages"
	case Numbers:
		return "Numbers"
	case Keynote:
		return "Keynote"
	}
	return fmt.Sprintf("kind %d", k)
}

// Document is what a document's objects say, as far as it is shown: a
// Pages document's page and body text, a Numbers document's sheets of
// tables, a Keynote document's slide size and slides.
type Document struct {
	Kind      Kind
	Page      Page
	Body      []Paragraph
	Sheets    []Sheet
	SlideSize Size
	Slides    []Slide
}

// Page is a page's size and margins, in points.
type Page struct {
	Size                     Size
	Left, Right, Top, Bottom float32
}

// Size is a width and a height, in points.
type Size struct{ W, H float32 }

// Rect is a frame: its top left corner and its size, in points, the
// degrees it is turned clockwise about its centre, and whether it is
// flipped across.
type Rect struct {
	X, Y float32
	Size
	Angle float32
	FlipH bool
}

// Paragraph is a paragraph of text: its style, its runs of characters
// in their own, and, in a list, its level (from 1, 0 for none) and the
// label its level gives it ("" for none): a bullet or its number.
type Paragraph struct {
	Style ParagraphStyle
	Runs  []Run
	Level int
	Label string
}

// Align is how a paragraph's lines are aligned.
type Align uint8

// The alignments, as iWork numbers them.
const (
	AlignLeft Align = iota
	AlignRight
	AlignCenter
	AlignJustify
	AlignNatural
)

// ParagraphStyle is what a paragraph's style says of its layout: its
// alignment, its space before and after and its indents, in points.
type ParagraphStyle struct {
	Align                                Align
	SpaceBefore, SpaceAfter              float32
	FirstIndent, LeftIndent, RightIndent float32
}

// Run is characters of one style.
type Run struct {
	Text  string
	Style CharStyle
}

// CharStyle is what a character style says: bold, italic, underlined,
// struck through, its size in points (0 for the default), its font
// ("" for the default) and its colour (nil for the default).
type CharStyle struct {
	Bold, Italic, Underline, Strike bool
	Size                            float32
	Font                            string
	Color                           *Color
}

// Color is a colour's red, green and blue, each 0 to 1.
type Color struct{ R, G, B float32 }

// Sheet is a Numbers sheet: its name and its tables.
type Sheet struct {
	Name   string
	Tables []Table
}

// Table is a table: its name, its rows and columns, the cells that hold
// something, the widths of its columns and heights of its rows in
// points (0 for the default), and its merged ranges, none overlapping
// another.
type Table struct {
	Name       string
	Rows, Cols int
	Cells      []Cell
	ColWidths  []float32
	RowHeights []float32
	Merges     []Merge
}

// Merge is a range of a table's cells shown as one, its first: its
// first row and column and the rows and columns it spans, two cells or
// more, within the table. The cells it covers past its first are not
// shown.
type Merge struct {
	Row, Col, Rows, Cols int
}

// Cell is a cell of a table: where it is, the text it shows, formatted
// as its format says, whether it holds a number (a number, a date, a
// duration or a truth value), which aligns right, and its style.
type Cell struct {
	Row, Col int
	Text     string
	Numeric  bool
	Style    CellStyle
}

// CellStyle is how a cell shows: its fill (nil for none), its vertical
// alignment, its borders top, right, bottom and left (nil for none),
// its text's characters and, where its style says (Aligned), its text's
// alignment.
type CellStyle struct {
	Fill    *Color
	VAlign  VAlign
	Border  [4]*Stroke
	Text    CharStyle
	Align   Align
	Aligned bool
}

// VAlign is where a cell's text sits.
type VAlign uint8

// The vertical alignments, as iWork numbers them.
const (
	VAlignTop VAlign = iota
	VAlignMiddle
	VAlignBottom
)

// Stroke is a line: its colour and its width in points.
type Stroke struct {
	Color Color
	Width float32
}

// Slide is a Keynote slide: its shapes, its pictures and its text
// boxes, each in the order they are drawn.
type Slide struct {
	Shapes   []Shape
	Pictures []Picture
	Boxes    []Box
}

// Shape is a shape a slide draws: its frame, its geometry over it, its
// fill and its line (nil for none).
type Shape struct {
	Frame    Rect
	Geometry Geometry
	Fill     *Color
	Stroke   *Stroke
}

// GeometryKind is the outline a shape has.
type GeometryKind uint8

// The outlines: its frame's rectangle, a rectangle of rounded corners
// (of Radius points), a regular polygon and a star (of Points points, a
// star's inner points at Inner of its radius), an arrow pointing right
// or both ways, and a path of its own.
const (
	GeomRect GeometryKind = iota
	GeomRoundRect
	GeomPolygon
	GeomStar
	GeomArrow
	GeomDoubleArrow
	GeomPath
)

// Geometry is a shape's outline over its frame.
type Geometry struct {
	Kind   GeometryKind
	Radius float32
	Points int
	Inner  float32
	Path   []PathCmd
}

// PathCmd is a command of a path, in points over its frame: a move to,
// a line to (a point each), a cubic curve to (two control points and
// its end), or a close (none).
type PathCmd struct {
	Op  byte
	Pts []float32
}

// Box is a frame of text.
type Box struct {
	Frame      Rect
	Paragraphs []Paragraph
}

// Picture is a picture a slide shows: its frame, and its file's bytes
// and name.
type Picture struct {
	Frame Rect
	Data  []byte
	Name  string
}

// The objects a document's root, object 1, is of each application:
// Pages' document, and the document Numbers and Keynote share a type of.
const (
	typeNumbersOrKeynote = 1
	typeKeynoteShow      = 2
	typePagesDocument    = 10000
)

// Read reads a document from its objects: a Pages document's body text
// and page, a Numbers document's sheets and tables, a Keynote
// document's slides. A document of no kind the package knows is
// ErrUnsupported; one whose messages are not well formed, ErrInvalid.
func Read(s *Store) (*Document, error) {
	root, ok := s.object(1)
	if !ok {
		return nil, fmt.Errorf("%w: no document object", ErrUnsupported)
	}
	d := &docReading{s: s, styles: map[uint64]resolvedStyle{}}
	var doc *Document
	switch root.Type {
	case typePagesDocument:
		doc = d.pages(Msg(root.Data))
	case typeNumbersOrKeynote:
		if show, ok := d.ref(Msg(root.Data), 2); ok {
			if m, ok := s.object(show); ok && m.Type == typeKeynoteShow {
				doc = d.keynote(Msg(m.Data))
				break
			}
		}
		doc = d.numbers(Msg(root.Data))
	default:
		return nil, fmt.Errorf("%w: a document of type %d", ErrUnsupported, root.Type)
	}
	if d.err != nil {
		return nil, fmt.Errorf("iwa: reading the %v document: %w", doc.Kind, d.err)
	}
	return doc, nil
}

// docReading is a document being read: its store, the styles resolved,
// and the first message that was not well formed.
type docReading struct {
	reading
	s      *Store
	styles map[uint64]resolvedStyle
	depth  int
}

// pages reads a Pages document: its page's size and margins and its
// body's text.
func (d *docReading) pages(m Msg) *Document {
	doc := &Document{Kind: Pages}
	p := &doc.Page
	for n, dst := range map[int]*float32{30: &p.Size.W, 31: &p.Size.H, 32: &p.Left, 33: &p.Right, 34: &p.Top, 35: &p.Bottom} {
		if v, ok := d.float(m, n); ok && v >= 0 {
			*dst = v
		}
	}
	if text, ok := d.ref(m, 4); ok {
		doc.Body = d.text(text)
	}
	return doc
}
