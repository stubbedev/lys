package preview

import (
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/render"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/desktop/i18n"
)

// What a table sets: how many of its rows its columns' widths are
// measured over, and the fewest and most characters a column is wide.
const (
	tableMeasured   = 200
	columnMinChars  = 4
	columnMaxChars  = 32
	charWidthPerPx  = 0.6
	columnPaddingPx = 16
)

// specimenSizes are the sizes a font's sample line shows at.
var specimenSizes = [...]float64{48, 32, 24, 16, 12}

// specimenLines are the lines a font's specimen sets under its sample
// line, at specimenLinePx.
var specimenLines = [...]string{"ABCDEFGHIJKLMNOPQRSTUVWXYZ", "abcdefghijklmnopqrstuvwxyz", "0123456789 .,:;!?&@#%()[]{}"}

// specimenLinePx is the size of a specimen's lines, specimenStylePx
// that of a style's sample line where a font holds several styles.
const (
	specimenLinePx  = 20
	specimenStylePx = 32
)

// fontSpecimen is what a font's specimen shows: its styles, and whether
// the file holds more than those (more).
type fontSpecimen struct {
	styles []fontStyle
	more   bool
}

// fontStyle is one style of a font, a face or a named instance, and its
// family and style name.
type fontStyle struct {
	name string
	face *render.Typeface
}

// specimenBlocks is a font's specimen as blocks of a document, which
// lays out only those near the view. A font of one style shows its
// family's name in font at px, the desktop language's sample line at
// specimenSizes, then specimenLines, all set in the face. A font of
// several shows each style's name in font at px, the sample line at
// specimenStylePx and specimenLines, set in that style, and says so
// when it leaves styles out.
func specimenBlocks(font render.Font, px float64, spec fontSpecimen) []uidoc.Block {
	sample := i18n.T("preview-font-sample")
	lines := func(blocks []uidoc.Block, face *render.Typeface) []uidoc.Block {
		for _, line := range specimenLines {
			blocks = append(blocks, uidoc.Sample{Face: face, Px: specimenLinePx, Text: uidoc.Inline{{Text: line}}})
		}
		return blocks
	}
	heading := func(text string) uidoc.Block {
		return uidoc.Sample{Face: font, Px: px, Dim: true, Text: uidoc.Inline{{Text: text}}}
	}
	if len(spec.styles) == 1 && !spec.more {
		face := spec.styles[0].face
		blocks := make([]uidoc.Block, 0, 1+len(specimenSizes)+len(specimenLines))
		blocks = append(blocks, heading(face.Family()))
		for _, size := range specimenSizes {
			blocks = append(blocks, uidoc.Sample{Face: face, Px: size, Text: uidoc.Inline{{Text: sample}}})
		}
		return lines(blocks, face)
	}
	blocks := make([]uidoc.Block, 0, len(spec.styles)*(2+len(specimenLines))+1)
	for _, s := range spec.styles {
		blocks = append(blocks, heading(s.name), uidoc.Sample{Face: s.face, Px: specimenStylePx, Text: uidoc.Inline{{Text: sample}}})
		blocks = lines(blocks, s.face)
	}
	if spec.more {
		blocks = append(blocks, heading(i18n.T("preview-font-styles-more", i18n.Str("shown", i18n.Shell().Integer(int64(len(spec.styles)))))))
	}
	return blocks
}

// newTable is a table of t's rows in font at px, each column as wide as
// the widest of its first tableMeasured cells within columnMinChars and
// columnMaxChars, the last taking the width left; expand is the column
// that takes it instead, -1 for the last. Its list lays out the rows
// near the view alone, so a table of the head of a file opens as a short
// one does.
func newTable(font render.Font, px float64, t table, expand int) *widget.ColumnView[[]string] {
	if expand < 0 {
		expand = len(t.header) - 1
	}
	cols := make([]widget.TableColumn[[]string], len(t.header))
	for i, title := range t.header {
		chars := utf8.RuneCountInString(title)
		for _, row := range t.rows[:min(len(t.rows), tableMeasured)] {
			if i < len(row) {
				chars = max(chars, utf8.RuneCountInString(row[i]))
			}
		}
		chars = min(max(chars, columnMinChars), columnMaxChars)
		cols[i] = widget.TableColumn[[]string]{
			Title: title, Width: int(float64(chars)*px*charWidthPerPx) + columnPaddingPx, Expand: i == expand,
			Cell: func(row []string) widget.Widget {
				cell := ""
				if i < len(row) {
					cell = row[i]
				}
				l := widget.NewLabel(font, px, cell, 0)
				l.SetEllipsize(widget.EllipsizeEnd)
				l.SetMaxWidthChars(columnMaxChars)
				return l
			},
		}
	}
	v := widget.NewColumnView(font, px, widget.SliceModel[[]string](t.rows), cols)
	v.AddClass("preview-table")
	return v
}
