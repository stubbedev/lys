package preview

import (
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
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
				l := widget.NewLabel(widget.TextFace{Font: font, Px: px}, cell, 0)
				l.SetEllipsize(widget.EllipsizeEnd)
				l.SetMaxWidthChars(columnMaxChars)
				return l
			},
		}
	}
	v := widget.NewColumnView(widget.TextFace{Font: font, Px: px}, widget.SliceModel[[]string](t.rows), cols)
	v.AddClass("preview-table")
	return v
}
