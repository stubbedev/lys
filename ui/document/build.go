package document

import (
	"image"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/highlight"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// Document is blocks made ready to show, off the loop: laid flat into
// the rows a View lays out one at a time (each paragraph, heading, code
// block, rule, note and table row, with the lists and quotes it stands
// in), inline text turned into styled runs, and each code block's lines
// found and its highlighter's state kept along them.
type Document struct {
	blocks []Block
	rows   []row
}

// paragraphRunes is the most runes a row of running text holds: a longer
// paragraph goes on in further rows, cut at a space, so a document of
// one long paragraph still lays out a row at a time.
const paragraphRunes = 2048

// tableMeasured is how many of a table's rows its columns' widths are
// measured over, and columnMinRunes and columnMaxRunes bound the runes
// a column is measured as wide.
const (
	tableMeasured  = 200
	columnMinRunes = 4
	columnMaxRunes = 32
)

// Build makes blocks ready to show. It reads nothing but blocks and is
// meant to run off the loop.
func Build(blocks []Block) *Document {
	d := &Document{blocks: blocks}
	f := flattener{doc: d}
	f.blocks(blocks, nil)
	return d
}

// Blocks are the blocks the document was built from.
func (d *Document) Blocks() []Block { return d.blocks }

// Rows is how many rows the document lays out as.
func (d *Document) Rows() int { return len(d.rows) }

// frame is a container a row stands in, outermost first: an item of a
// list, which indents, or a quote, which indents behind a bar. Every
// container has its own id, the same in each of its rows; item is which
// item of its list a list frame is.
type frame struct {
	kind frameKind
	id   int
	item int
}

// frameKind is what container a frame is.
type frameKind uint8

const (
	listFrame frameKind = iota
	quoteFrame
)

// row is one unit of layout: what it shows, the frames it stands in, the
// marker at its left, whether a block's space comes
// before it, and its text's runes, which its height is estimated from.
type row struct {
	content rowContent
	frames  []frame
	marker  marker
	spaced  bool
	runes   int
	// continues reports that the row carries on the line the row before
	// it started, a paragraph cut into rows, which a copy joins without a
	// newline.
	continues bool
	// section is the section the row stands in, nil for none; opens and
	// closes report its first and its last row.
	section       *Section
	opens, closes bool
	// nth is the row's place among its section's.
	nth int
}

// quoted reports whether the row stands in a quote.
func (r row) quoted() bool {
	for _, f := range r.frames {
		if f.kind == quoteFrame {
			return true
		}
	}
	return false
}

// rowContent is what a row shows: text, a code block, a rule, a table
// row, a picture or a diff. It estimates its height from its runes at content
// width cw before it is laid out, lays its widgets out into l across cw
// from x0, paints what it shows besides its widgets across area, and
// gives the text it contributes to a copy.
type rowContent interface {
	estimate(m metrics, runes int, cw float64) int
	layout(p *page, l *layout, r row, x0, cw int)
	paint(cv *render.Canvas, area render.Rect, th *widget.Theme, l *layout)
	selectionText() string
	// parts are what the row holds to act on by itself.
	parts() []Part
	// same reports whether o lays out as the content does.
	same(o rowContent) bool
}

// textRow is a row of running text: a paragraph's (or a piece of one),
// a heading's at its level, or the note's.
type textRow struct {
	runs []widget.MarkupRun
	kind textKind
}

// textKind is what a text row is: the size it sets at against the
// body's, and the classes and accessible role it gives a label, class
// the page's.
type textKind interface {
	scale() float64
	style(l *widget.RichLabel, class string)
}

type paragraphText struct{ bodySize }

type headingText struct{ level int }

type noteText struct{ bodySize }

// codeRow is a code block: its lines, and its text as written and the
// language it was said to be in.
type codeRow struct {
	text             *widget.CodeText
	source, language string
}

// ruleRow is a rule.
type ruleRow struct{}

// tableRow is one row of a table, its header's or a body row: its cells
// and the table's columns.
type tableRow struct {
	cells   [][]widget.MarkupRun
	header  bool
	columns *tableColumns
}

// tableColumns are a table's columns: how they align, and the share of
// the table's width each takes.
type tableColumns struct {
	align  []Align
	shares []float64
}

// pictureRow is a picture standing on its own: its pixels and the size
// they set at (nil and zero for one that could not be loaded, which is
// its description alone), its description as the label's runs, and that
// description's text, which names the picture to assistive technology.
type pictureRow struct {
	image       image.Image
	size        image.Point
	text        []widget.MarkupRun
	description string
	destination string
}

// sampleRow is a line set in a face and size of its own.
type sampleRow struct {
	runs []widget.MarkupRun
	face render.Font
	px   float64
	dim  bool
}

// flattener lays blocks out flat into a document's rows.
type flattener struct {
	doc *Document
	// marker is the list marker the next row takes, which only an
	// item's first row shows; containers counts the containers so far,
	// the next one's id.
	marker     marker
	containers int
}

// enter is frames with a container of kind inside them, item of it.
func (f *flattener) enter(frames []frame, kind frameKind, id, item int) []frame {
	return append(slices.Clip(frames), frame{kind: kind, id: id, item: item})
}

// newID is a new container's id.
func (f *flattener) newID() int {
	f.containers++
	return f.containers
}

// add appends r, standing in frames, spaced when its block takes space
// before it.
func (f *flattener) add(content rowContent, frames []frame, spaced bool, runes int) {
	f.doc.rows = append(f.doc.rows, row{content: content, frames: frames, marker: f.marker, spaced: spaced && len(f.doc.rows) > 0, runes: runes})
	f.marker = marker{}
}

// blocks lays bs out in frames, each spaced from what comes before.
func (f *flattener) blocks(bs []Block, frames []frame) {
	for _, b := range bs {
		f.block(b, frames, true)
	}
}

// block lays b out in frames.
func (f *flattener) block(b Block, frames []frame, spaced bool) {
	switch b := b.(type) {
	case Heading:
		f.text(b.Text, headingText{level: min(max(b.Level, 1), 6)}, widget.TextStyle{Bold: true}, frames, spaced)
	case Paragraph:
		f.text(b.Text, paragraphText{}, widget.TextStyle{}, frames, spaced)
	case Note:
		f.text(Inline{{Text: b.Text}}, noteText{}, widget.TextStyle{}, frames, spaced)
	case Quote:
		inner := f.enter(frames, quoteFrame, f.newID(), 0)
		if len(b.Blocks) == 0 {
			f.text(nil, paragraphText{}, widget.TextStyle{}, inner, spaced)
			return
		}
		f.block(b.Blocks[0], inner, spaced)
		f.blocks(b.Blocks[1:], inner)
	case List:
		f.list(b, frames, spaced)
	case Code:
		f.add(codeRow{text: widget.NewCodeText(b.Text, highlighterFor(b)), source: b.Text, language: b.Language}, frames, spaced, 0)
	case Diff:
		hl, _ := highlight.Detect(b.Path, "")
		f.add(diffRow{text: widget.NewPatchText(hl, b.Pieces), path: b.Path, pieces: b.Pieces, source: b.Patch}, frames, spaced, 0)
	case Rule:
		f.add(ruleRow{}, frames, spaced, 0)
	case Table:
		f.table(b, frames, spaced)
	case Picture:
		f.picture(b, frames, spaced)
	case Gallery:
		f.gallery(b, frames, spaced)
	case Actions:
		f.add(actionsRow{of: b}, frames, spaced, 0)
	case Sample:
		f.sample(b, frames, spaced)
	}
}

// list lays a list's items out, each in a list frame, its marker on its
// first row.
func (f *flattener) list(l List, frames []frame, spaced bool) {
	id := f.newID()
	depth := 0
	for _, fr := range frames {
		if fr.kind == listFrame {
			depth++
		}
	}
	for i, item := range l.Items {
		inner := f.enter(frames, listFrame, id, i)
		f.marker = markerOf(l, i, item.Task, depth)
		itemSpaced := spaced
		if i > 0 {
			itemSpaced = !l.Tight
		}
		if len(item.Blocks) == 0 {
			f.text(nil, paragraphText{}, widget.TextStyle{}, inner, itemSpaced)
			continue
		}
		f.block(item.Blocks[0], inner, itemSpaced)
		for _, b := range item.Blocks[1:] {
			f.block(b, inner, !l.Tight)
		}
	}
}

// markerKind is what a list item shows at its left.
type markerKind uint8

const (
	noMarker markerKind = iota
	// taskMarker is the check box of a task.
	taskMarker
	// numberMarker is the item's number.
	numberMarker
	// bulletMarker is the mark of the list's depth.
	bulletMarker
)

// marker is what one item shows at its left.
type marker struct {
	kind markerKind
	// n is the number of a numberMarker and the depth of a bulletMarker.
	n    int
	done bool
}

// markerOf is the marker of item i of l: its check box, its number counted
// from the list's start, or the bullet of its depth.
func markerOf(l List, i int, task Task, depth int) marker {
	switch {
	case task != NoTask:
		return marker{kind: taskMarker, done: task == TaskDone}
	case l.Ordered:
		return marker{kind: numberMarker, n: l.Start + i}
	}
	return marker{kind: bulletMarker, n: depth}
}

// text lays inline text out as rows of runs in base's style: a row a
// line, each newline ending one, a line past paragraphRunes cut at a
// space into rows of its own.
func (f *flattener) text(in Inline, kind textKind, base widget.TextStyle, frames []frame, spaced bool) {
	runs := markupRuns(in, base)
	for first := true; first || len(runs) > 0; first = false {
		var line []widget.MarkupRun
		line, runs = cutLine(runs)
		for cont := false; ; cont = true {
			piece, rest, n := cutRunes(line, paragraphRunes)
			f.add(textRow{runs: piece, kind: kind}, frames, spaced && first, n)
			if cont {
				f.doc.rows[len(f.doc.rows)-1].continues = true
			}
			first = false
			if len(rest) == 0 {
				break
			}
			line = rest
		}
	}
}

// markupRuns are in's runs as the label's styled runs, over base: strong
// bold, emphasis italic, struck through, code in the monospace family, a
// link underlined with its destination, an image's description italic.
func markupRuns(in Inline, base widget.TextStyle) []widget.MarkupRun {
	out := make([]widget.MarkupRun, 0, len(in))
	for _, r := range in {
		if r.Text == "" {
			continue
		}
		st := base
		if r.Style.Has(Strong) {
			st.Bold = true
		}
		if r.Style.Has(Emphasis) {
			st.Italic = true
		}
		if r.Style.Has(Strike) {
			st.Strikethrough = true
		}
		if r.Style.Has(CodeSpan) {
			st.Family = css.Monospace
		}
		switch t := r.Target.(type) {
		case Link:
			st.Underline, st.Href = true, t.Destination
		case Image:
			st.Italic = true
		}
		if st.Bold {
			st.Weight = boldWeight
		}
		out = append(out, widget.MarkupRun{Text: r.Text, Style: st})
	}
	return joined(out, func(a, b widget.MarkupRun) bool { return a.Style == b.Style }, func(r *widget.MarkupRun) *string { return &r.Text })
}

// joined is runs with each stretch of alike runs joined into one, in
// time linear in their text; it reuses runs' array.
func joined[R any](runs []R, alike func(a, b R) bool, text func(*R) *string) []R {
	out := runs[:0]
	for i := 0; i < len(runs); {
		j := i + 1
		for j < len(runs) && alike(runs[i], runs[j]) {
			j++
		}
		r := runs[i]
		if j > i+1 {
			var b strings.Builder
			for k := i; k < j; k++ {
				b.WriteString(*text(&runs[k]))
			}
			*text(&r) = b.String()
		}
		out = append(out, r)
		i = j
	}
	return out
}

// boldWeight is the weight a strong run sets at.
const boldWeight = 700

// cutLine is runs up to the first newline, and the runs after it.
func cutLine(runs []widget.MarkupRun) (line, rest []widget.MarkupRun) {
	for i, r := range runs {
		before, after, ok := strings.Cut(r.Text, "\n")
		if !ok {
			continue
		}
		line = append(runs[:i:i], widget.MarkupRun{Text: before, Style: r.Style})
		if after != "" {
			rest = append(rest, widget.MarkupRun{Text: after, Style: r.Style})
		}
		return line, append(rest, runs[i+1:]...)
	}
	return runs, nil
}

// cutRunes is runs up to about limit runes, cut at the last space before
// it when there is one, the runs after, and the runes kept. It reads no
// further into the runs than the cut.
func cutRunes(runs []widget.MarkupRun, limit int) (piece, rest []widget.MarkupRun, n int) {
	for i, r := range runs {
		at, c := prefixRunes(r.Text, limit-n)
		if at == len(r.Text) {
			n += c
			continue
		}
		if sp := strings.LastIndexByte(r.Text[:at], ' '); sp >= 0 {
			at = sp + 1
		}
		if at == 0 {
			return runs[:i:i], runs[i:], n
		}
		n += utf8.RuneCountInString(r.Text[:at])
		piece = append(runs[:i:i], widget.MarkupRun{Text: r.Text[:at], Style: r.Style})
		rest = append(rest, widget.MarkupRun{Text: r.Text[at:], Style: r.Style})
		return piece, append(rest, runs[i+1:]...), n
	}
	return runs, nil, n
}

// prefixRunes is the byte offset after the first k runes of s, len(s)
// when it holds no more, and how many runes that is.
func prefixRunes(s string, k int) (at, n int) {
	for i := range s {
		if n == k {
			return i, n
		}
		n++
	}
	return len(s), n
}

// table lays a table out as its header row and body rows, the columns
// shared, each as wide as the runes of its widest cell over the first
// tableMeasured rows within columnMinRunes and columnMaxRunes allow.
func (f *flattener) table(t Table, frames []frame, spaced bool) {
	n := len(t.Header)
	for _, r := range t.Rows {
		n = max(n, len(r))
	}
	if n == 0 {
		return
	}
	cols := &tableColumns{align: make([]Align, n), shares: make([]float64, n)}
	copy(cols.align, t.Align)
	widths := make([]int, n)
	measure := func(cells []Inline) {
		for i, c := range cells {
			widths[i] = max(widths[i], utf8.RuneCountInString(c.Text()))
		}
	}
	measure(t.Header)
	for _, r := range t.Rows[:min(len(t.Rows), tableMeasured)] {
		measure(r)
	}
	sum := 0.0
	for i, w := range widths {
		widths[i] = min(max(w, columnMinRunes), columnMaxRunes)
		sum += float64(widths[i])
	}
	for i, w := range widths {
		cols.shares[i] = float64(w) / sum
	}
	row := func(cells []Inline, header bool) (tableRow, int) {
		base := widget.TextStyle{}
		if header {
			base = widget.TextStyle{Bold: true, Weight: boldWeight}
		}
		out := tableRow{cells: make([][]widget.MarkupRun, n), header: header, columns: cols}
		most := 0
		for i, c := range cells[:min(len(cells), n)] {
			out.cells[i] = markupRuns(c, base)
			most = max(most, utf8.RuneCountInString(c.Text()))
		}
		return out, most
	}
	head, runes := row(t.Header, true)
	f.add(head, frames, spaced, runes)
	for _, r := range t.Rows {
		body, runes := row(r, false)
		f.add(body, frames, false, runes)
	}
}

// picture lays a picture out as one row: its description's runs in
// italic, as an image's description sets inline, and its pixels at the
// size their file gives them.
func (f *flattener) picture(p Picture, frames []frame, spaced bool) {
	c := pictureOf(p)
	f.add(c, frames, spaced, utf8.RuneCountInString(c.description))
}

func pictureOf(p Picture) pictureRow {
	text := markupRuns(p.Text, widget.TextStyle{Italic: true})
	size := p.Size
	if size == (image.Point{}) && p.Image != nil {
		size = p.Image.Bounds().Size()
	}
	description := runesOf(text)
	return pictureRow{image: p.Image, size: size, text: text, description: description, destination: p.Destination}
}

// gallery lays pictures out as one row, those without pixels each as one of
// its own above it.
func (f *flattener) gallery(g Gallery, frames []frame, spaced bool) {
	var row galleryRow
	for _, p := range g.Pictures {
		if p.Image == nil {
			f.picture(p, frames, spaced)
			spaced = true
			continue
		}
		row.pictures = append(row.pictures, pictureOf(p))
	}
	if len(row.pictures) > 0 {
		f.add(row, frames, spaced, 0)
	}
}

// sample lays a line of a face's specimen out as one row, in the face
// and size it is set in.
func (f *flattener) sample(s Sample, frames []frame, spaced bool) {
	runs := markupRuns(s.Text, widget.TextStyle{})
	f.add(sampleRow{runs: runs, face: s.Face, px: s.Px, dim: s.Dim}, frames, spaced, utf8.RuneCountInString(runesOf(runs)))
}

// runesOf is runs' text joined.
func runesOf(runs []widget.MarkupRun) string {
	var b strings.Builder
	for _, r := range runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

// highlighterFor is the highlighter a code block colors with: the
// language its first word names, else what its text gives away, else
// none.
func highlighterFor(c Code) widget.Highlighter {
	if fields := strings.Fields(c.Language); len(fields) > 0 {
		if h, ok := highlight.Lookup(fields[0]); ok {
			return h
		}
	}
	if h, ok := highlight.Detect("", c.Text); ok {
		return h
	}
	return nil
}
