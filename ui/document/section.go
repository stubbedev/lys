package document

import (
	"slices"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// SectionSpec is what a Section is made of.
type SectionSpec struct {
	// Name tells the section from the others of its document, the same
	// across an Update.
	Name string
	// Kind names its look: its plate takes the view's class with -Kind,
	// and its text the view's class with -Kind-text.
	Kind string
	// Hug makes the section as wide as its text, at the page's end, rather
	// than as wide as the page.
	Hug bool
	// Apart is how far it stands from the section before.
	Apart Apart
	// Summary, unless it has no parts, is a line that stands for the section
	// and heads it: a press on it folds the blocks away under it, or
	// unfolds them.
	Summary Line
	// Folded starts a section with a Summary folded.
	Folded bool
	Blocks []Block
}

// Apart is the space before a section.
type Apart uint8

// A section stands a block's space from the one before, right under it, or
// clear of it as another turn of a conversation does.
const (
	ApartBlock Apart = iota
	ApartNone
	ApartTurn
)

// turnSpace is how many blocks' spaces ApartTurn is.
const turnSpace = 2

// Section is blocks that stand together on a plate of their own and are
// marked as one, as a message of a conversation is. It is made ready to
// show once, off the loop, and composed into any number of documents.
type Section struct {
	name, kind string
	hug        bool
	folded     bool
	apart      Apart
	rows       []row
}

// NewSection makes s ready to show.
func NewSection(s SectionSpec) *Section {
	sec := &Section{name: s.Name, kind: s.Kind, hug: s.Hug, folded: s.Folded, apart: s.Apart, rows: Build(s.Blocks).rows}
	if len(s.Summary.Parts) > 0 {
		line := foldRow{line: s.Summary}
		if len(sec.rows) > 0 {
			sec.rows[0].spaced = true
		}
		sec.rows = slices.Insert(sec.rows, 0, row{content: line, runes: utf8.RuneCountInString(line.selectionText())})
	}
	for i := range sec.rows {
		sec.rows[i].section, sec.rows[i].nth = sec, i
	}
	if n := len(sec.rows); n > 0 {
		sec.rows[0].opens, sec.rows[0].spaced = true, s.Apart != ApartNone
		sec.rows[n-1].closes = true
	}
	return sec
}

// Compose is the document of sections, one after the other.
func Compose(sections []*Section) *Document {
	n := 0
	for _, s := range sections {
		n += len(s.rows)
	}
	d := &Document{rows: make([]row, 0, n)}
	for _, s := range sections {
		d.rows = append(d.rows, s.rows...)
	}
	if n > 0 {
		d.rows[0].spaced = false
	}
	return d
}

// before is the space above row r's content: a block's, and the padding
// of the section it opens.
func (p *page) before(r row) int {
	gap := p.m.gap(r)
	if r.opens {
		gap += p.insets[r.section.kind].Top
	}
	return gap
}

// after is the space under row r's content: the padding of the section
// it closes, folded away under it or not.
func (p *page) after(r row) int {
	if r.closes || r.opens && p.closed(r) {
		return p.insets[r.section.kind].Bottom
	}
	return 0
}

// hugShare is the most of the page's width a hugging section takes.
const hugShare = 0.8

// column is where row r's content stands across a page w wide, its
// section at its widest: how far from the page's left, and how wide.
func (p *page) column(r row, w int) (x, width int) {
	x, width = p.m.left(r), w
	if s := r.section; s != nil {
		in := p.insets[s.kind]
		width -= in.Left + in.Right
		if s.hug {
			width = min(width, int(hugShare*float64(w)))
			x += w - in.Right - width
		} else {
			x += in.Left
		}
	}
	return x, max(1, width-p.m.left(r))
}

// laidColumn is column with a hugging section at the width its text
// takes.
func (p *page) laidColumn(r row) (x, width int) {
	x, width = p.column(r, p.width)
	if r.section == nil || !r.section.hug {
		return x, width
	}
	spare := width + p.m.left(r) - p.hugWidth(r.section)
	return x + spare, max(1, width-spare)
}

// hugWidth is how wide s's content is: its longest line or widest
// picture, held to what column gives it, which code takes whole.
func (p *page) hugWidth(s *Section) int {
	if w, ok := p.hugs[s]; ok {
		return w
	}
	widest := 0
	for _, r := range s.rows {
		_, most := p.column(r, p.width)
		w := most
		switch c := r.content.(type) {
		case textRow:
			w = min(most, p.label(c.runs, c.kind, r).Measure(widget.Row, widget.Unknown).Nat)
		case pictureRow:
			if c.image == nil {
				w = min(most, p.label(c.text, pictureText{}, row{section: s}).Measure(widget.Row, widget.Unknown).Nat)
			} else {
				w, _ = p.pictureSize(c.size, most)
			}
		case galleryRow:
			w = p.across(p.gallerySizes(c, most))
		case actionsRow:
			w = min(most, p.actionsOf(c.of, s).Measure(widget.Row, widget.Unknown).Nat)
		}
		widest = max(widest, w+p.m.left(r))
	}
	p.hugged(s, widest)
	return widest
}

// hugged holds w as the width of the hugging section s.
func (p *page) hugged(s *Section, w int) {
	if p.hugs == nil {
		p.hugs = map[*Section]int{}
	}
	p.hugs[s] = w
}

// insetProbe is a plate of a kind of section, whose padding is read from
// where it lays its one child.
type insetProbe struct {
	plate *widget.Box
	inner *widget.Box
}

// probeSize is the square an insetProbe is laid out in.
const probeSize = 1 << 12

// probeInsets reads the padding of every kind of section the document
// has. One that changed leaves the rows laid out by the old to be laid out
// again.
func (p *page) probeInsets() {
	for kind, probe := range p.insetProbes {
		widget.ArrangeOwn(probe.plate, render.Rect{W: probeSize, H: probeSize})
		in := probe.inner.Bounds()
		now := render.Insets{Top: in.Y, Left: in.X, Right: probeSize - in.X - in.W, Bottom: probeSize - in.Y - in.H}
		if p.insets[kind] != now {
			p.insets[kind] = now
			p.insetsChanged = true
		}
	}
}

// probeKinds makes a probe for each kind of section in the document.
func (p *page) probeKinds() {
	for _, r := range p.rows() {
		if !r.opens {
			continue
		}
		kind := r.section.kind
		if _, ok := p.insetProbes[kind]; ok {
			continue
		}
		if p.insetProbes == nil {
			p.insetProbes, p.insets = map[string]insetProbe{}, map[string]render.Insets{}
		}
		probe := insetProbe{plate: p.sectionPlate(kind), inner: widget.NewBox(widget.Column, 0, 0)}
		probe.plate.Append(probe.inner, true)
		p.insetProbes[kind] = probe
	}
}

func (p *page) sectionPlate(kind string) *widget.Box {
	b := widget.NewBox(widget.Column, 0, 0)
	b.AddClass(p.class+"-section", p.class+"-"+kind)
	widget.SetParents(p, b)
	return b
}

// placePlates lays a plate behind each section with a row placed, and
// lets go of the others.
func (p *page) placePlates(r render.Rect) {
	p.shownPlates = p.shownPlates[:0]
	kept := map[string]*widget.Box{}
	rows := p.rows()
	for i := p.shownFrom; i < min(p.shownTo, len(rows)); i = p.next(i) {
		s := rows[i].section
		if s == nil || kept[s.name] != nil {
			continue
		}
		plate := p.plates[s.name]
		if plate == nil {
			plate = p.sectionPlate(s.kind)
			plate.SetState(widget.StateSelected, p.marked.whole(s.name))
		}
		from := i - rows[i].nth
		to := from + len(s.rows)
		in := p.insets[s.kind]
		x, w := 0, r.W
		if s.hug {
			w = p.hugWidth(s) + in.Left + in.Right
			x = r.W - w
		}
		top := p.heights.top(from) + p.m.gap(rows[from])
		widget.ArrangeOwn(plate, render.Rect{X: r.X + x, Y: p.origin + top, W: w, H: p.heights.top(to) - top})
		kept[s.name] = plate
		p.shownPlates = append(p.shownPlates, plate)
	}
	p.plates = kept
}

// sectionAt is the section standing at pt, and the index among its parts
// of the code or picture there, WholeSection for neither; "" beside
// every section.
func (p *page) sectionAt(pt widget.Point) Mark {
	for name, plate := range p.plates {
		if !plate.Bounds().Contains(pt.X, pt.Y) {
			continue
		}
		at := min(p.rowAt(pt.Y-p.origin), len(p.rows())-1)
		mark := Mark{Section: name, Part: WholeSection}
		for k, part := range p.doc.Parts(name) {
			if part.row == at && part.Kind != LinkPart && p.partHolds(part, pt) {
				mark.Part = k
			}
		}
		return mark
	}
	return Mark{}
}

// partHolds reports whether the widget that shows part stands at pt.
func (p *page) partHolds(of Part, pt widget.Point) bool {
	l := p.layouts[of.row]
	if l == nil || of.nth >= len(l.parts) {
		return false
	}
	b, ok := l.parts[of.nth].w.(interface{ Bounds() render.Rect })
	return ok && b.Bounds().Contains(pt.X, pt.Y)
}

// ClickAt tells of a click on a section clear of what it shows.
func (p *page) ClickAt(pt widget.Point) { p.clicked(pt) }

func (p *page) clicked(pt widget.Point) {
	if p.onSection == nil {
		return
	}
	if m := p.sectionAt(pt); m.Section != "" {
		p.onSection(m)
	}
}
