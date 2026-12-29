package document

import (
	"slices"
	"unicode/utf8"

	"github.com/stubbedev/lys/ui/widget"
)

// PartKind is what a Part of a section is.
type PartKind uint8

// A part is a block of code, a picture that has its pixels, or a link.
const (
	CodePart PartKind = iota
	PicturePart
	LinkPart
)

// Part is something in a section to act on by itself: a block of code
// (its Text and Language), a picture (its Destination, and its
// description as Text) or a link (its Destination and Text).
type Part struct {
	Kind        PartKind
	Text        string
	Language    string
	Destination string
	row         int
	span        span
	// nth is which of the widgets of its row a picture is.
	nth int
}

// Parts are the parts of the section named, in reading order.
func (d *Document) Parts(section string) []Part {
	var out []Part
	from, to := d.sectionRows(section)
	for i := from; i < to; i++ {
		for _, p := range d.rows[i].content.parts() {
			p.row = i
			out = append(out, p)
		}
	}
	return out
}

// PartMarks are marks on every part of every section, in reading order.
func (d *Document) PartMarks() []Mark {
	if d == nil {
		return nil
	}
	var out []Mark
	part := 0
	for _, r := range d.rows {
		if r.opens {
			part = 0
		}
		if r.section == nil {
			continue
		}
		for range r.content.parts() {
			out = append(out, Mark{Section: r.section.name, Part: part})
			part++
		}
	}
	return out
}

// sectionRows are the rows of the section named, from the first to one
// past the last; the same twice for a section the document has not.
func (d *Document) sectionRows(name string) (from, to int) {
	if d == nil {
		return 0, 0
	}
	in := func(r row) bool { return r.section != nil && r.section.name == name }
	from = slices.IndexFunc(d.rows, in)
	if from < 0 {
		return 0, 0
	}
	to = from
	for to < len(d.rows) && in(d.rows[to]) {
		to++
	}
	return from, to
}

func (c textRow) parts() []Part { return linkParts(c.runs, 0) }

func (c codeRow) parts() []Part {
	return []Part{{Kind: CodePart, Text: c.source, Language: c.language}}
}

func (ruleRow) parts() []Part { return nil }

func (c pictureRow) parts() []Part {
	if c.image == nil {
		return linkParts(c.text, 0)
	}
	return []Part{{Kind: PicturePart, Text: c.description, Destination: c.destination}}
}

func (c galleryRow) parts() []Part {
	out := make([]Part, len(c.pictures))
	for i, one := range c.pictures {
		out[i] = Part{Kind: PicturePart, Text: one.description, Destination: one.destination, nth: i}
	}
	return out
}

func (sampleRow) parts() []Part { return nil }

func (c tableRow) parts() []Part {
	var out []Part
	for i, sp := range c.cellSpans() {
		out = append(out, linkParts(c.cells[i], sp.start)...)
	}
	return out
}

// linkParts are the links in runs, whose text starts at rune at of its
// row; runs of one link next to each other, as bold text in it makes,
// are one part.
func linkParts(runs []widget.MarkupRun, at int) []Part {
	var out []Part
	linked := false
	for _, r := range runs {
		end := at + utf8.RuneCountInString(r.Text)
		switch href := r.Style.Href; {
		case href == "":
			linked = false
		case linked && out[len(out)-1].Destination == href:
			last := &out[len(out)-1]
			last.Text += r.Text
			last.span.end = end
		default:
			out = append(out, Part{Kind: LinkPart, Text: r.Text, Destination: href, span: span{at, end}})
			linked = true
		}
		at = end
	}
	return out
}

// Mark is what a view shows marked: a section, or one of its Parts.
type Mark struct {
	Section string
	// Part is the index among the section's Parts, WholeSection for none.
	Part int
}

// WholeSection is the Part of a Mark on a section itself.
const WholeSection = -1

// markedPart is the mark resolved against the document: the section
// ("" for none), and the part when there is one.
type markedPart struct {
	section string
	on      bool
	part    Part
}

// setMark shows m marked, the zero Mark nothing.
func (p *page) setMark(m Mark) {
	p.mark = m
	p.resolveMark()
	p.selectionChanged()
	for name, plate := range p.plates {
		plate.SetState(widget.StateSelected, p.marked.whole(name))
	}
}

// whole reports the section named marked itself, not one of its parts.
func (m markedPart) whole(name string) bool { return !m.on && name == m.section }

func (p *page) resolveMark() {
	p.marked = markedPart{}
	if p.mark.Section == "" {
		return
	}
	p.marked.section = p.mark.Section
	if p.mark.Part < 0 {
		return
	}
	if parts := p.doc.Parts(p.mark.Section); p.mark.Part < len(parts) {
		p.marked.on, p.marked.part = true, parts[p.mark.Part]
	}
}

// marks reports whether the mark is on row i's part of kind.
func (p *page) marks(i int, kind PartKind) bool {
	return p.marked.on && p.marked.part.row == i && p.marked.part.Kind == kind
}
