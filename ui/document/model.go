// Package document shows a long flowing document - headings,
// paragraphs, lists, quotes, rules, code blocks and tables - in one
// scrolling view whose cost follows what the window shows, not the
// document's length. The model here knows nothing of any markup
// language: a caller maps its source onto Blocks (the desktop preview
// maps Markdown) and Build makes them ready to show, off the loop.
package document

import (
	"image"

	"github.com/stubbedev/lys/lib/diff"
	"github.com/stubbedev/lys/lib/render"
)

// Block is one block of a document: a Heading, a Paragraph, a Quote, a
// List, a Code block, a Diff, a Rule, a Table, a Picture, a Sample or a Note.
type Block interface{ block() }

// Heading is a heading of Level 1 (the largest) to 6.
type Heading struct {
	Level int
	Text  Inline
}

// Paragraph is a paragraph of running text.
type Paragraph struct {
	Text Inline
}

// Sample is a line of text set in a face and size of its own, as a
// font's specimen sets one line at several sizes of the face it shows;
// Dim sets it dim.
type Sample struct {
	Face render.Font
	Px   float64
	Text Inline
	Dim  bool
}

// Quote is a block quotation holding blocks of its own.
type Quote struct {
	Blocks []Block
}

// List is a bulleted list, or a numbered one counting from Start;
// a Tight list sets its items without space between them.
type List struct {
	Ordered bool
	Start   int
	Tight   bool
	Items   []Item
}

// Item is one item of a List: its blocks, and its check box, if a task
// list's.
type Item struct {
	Task   Task
	Blocks []Block
}

// Task is a list item's check box.
type Task uint8

// An item has no check box, an open one, or a checked one.
const (
	NoTask Task = iota
	TaskOpen
	TaskDone
)

// Code is a block of code: its text as written and the language it is
// in, "" for none named.
type Code struct {
	Text     string
	Language string
}

// Diff is how a file changed, a plate of lines for each of its Pieces; Path
// names the file, whose language colors them.
type Diff struct {
	Path   string
	Pieces []diff.Piece
	// Patch is what the pieces were read from, which is copied as a block of
	// code is, "" for nothing to copy.
	Patch string
}

// Rule is a thematic break, a line across the page.
type Rule struct{}

// Table is a table: its columns' alignments, its header row's cells and
// its rows of cells. A row may hold fewer cells than there are columns.
type Table struct {
	Align  []Align
	Header []Inline
	Rows   [][]Inline
}

// Align is how a table column sets its cells.
type Align uint8

// A column's cells sit at its start, centered, or at its end.
const (
	AlignStart Align = iota
	AlignCenter
	AlignEnd
)

// Picture is a picture standing on its own in the document: its
// description, which is its alt text, where it is, and its pixels,
// which the caller decodes. Size is the size the pixels set at, as
// their file records their orientation. A Picture without pixels is
// its description alone, which is what a picture that cannot be
// loaded shows.
type Picture struct {
	Destination string
	Text        Inline
	Image       image.Image
	Size        image.Point
}

// Gallery is pictures side by side, each no larger than it would be alone and
// all smaller where they do not fit.
type Gallery struct{ Pictures []Picture }

// Note is a dim line after the document's last block, as a preview's
// saying only the head of a file shows.
type Note struct {
	Text string
}

func (Heading) block()   {}
func (Gallery) block()   {}
func (Paragraph) block() {}
func (Quote) block()     {}
func (List) block()      {}
func (Code) block()      {}
func (Diff) block()      {}
func (Rule) block()      {}
func (Table) block()     {}
func (Picture) block()   {}
func (Sample) block()    {}
func (Note) block()      {}

// Inline is a run of styled text, its runs in reading order.
type Inline []Run

// Run is a stretch of text in one style, linked or an image's
// description when its Target says so. A newline in Text breaks the
// line there.
type Run struct {
	Text   string
	Style  Style
	Target Target
}

// Style is how a run's text sets: any of strong, emphasized, struck
// through and code.
type Style uint8

// The styles a run combines.
const (
	Strong Style = 1 << iota
	Emphasis
	Strike
	CodeSpan
)

// Has reports whether s holds every style of o.
func (s Style) Has(o Style) bool { return s&o == o }

// Target is what a run stands for beyond its text: a Link or an Image;
// nil for plain text.
type Target interface{ target() }

// Link is a run that links to Destination.
type Link struct {
	Destination string
}

// Image is a run that is an image's description, the image at
// Destination.
type Image struct {
	Destination string
}

func (Link) target()  {}
func (Image) target() {}

// Text is the inline content's text, its runs joined.
func (in Inline) Text() string {
	n := 0
	for _, r := range in {
		n += len(r.Text)
	}
	b := make([]byte, 0, n)
	for _, r := range in {
		b = append(b, r.Text...)
	}
	return string(b)
}

// Joined is in with each stretch of runs of one style and target joined
// into one run, in time linear in their text. It reuses in's array.
func (in Inline) Joined() Inline {
	return joined(in, func(a, b Run) bool { return a.Style == b.Style && a.Target == b.Target }, func(r *Run) *string { return &r.Text })
}
