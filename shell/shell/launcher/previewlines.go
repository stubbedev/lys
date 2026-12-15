package launcher

import (
	"strconv"

	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	engine "github.com/stubbedev/lys/shell/service/launcher"
)

// matchedLines shows the lines of a document that matched a search,
// each numbered and what matched marked in the accent. Its rows are
// pooled: showing other lines rebinds them, growing the pool only past
// the most lines any row had.
type matchedLines struct {
	box    *widget.Box
	font   render.Font
	rows   []matchedRow
	mark   accentMark
	markup []byte
}

// matchedRow is one line: its number and its text.
type matchedRow struct {
	box  *widget.Box
	num  *widget.Label
	text *widget.RichLabel
}

// newMatchedLines is an empty view of matched lines in font.
func newMatchedLines(font render.Font, px func(int) int) *matchedLines {
	m := &matchedLines{box: widget.NewBox(widget.Column, px(4), 0), font: font}
	m.box.AddClass("launcher-preview-lines")
	m.box.SetVisible(false)
	return m
}

// show binds lines, hiding the view for none, and reports whether it
// shows any.
func (m *matchedLines) show(lines []engine.PreviewLine) bool {
	for len(m.rows) < len(lines) {
		face := widget.TextFace{Font: m.font, Px: launcherview.SmallPx()}
		r := matchedRow{box: widget.NewBox(widget.Row, 8, 0)}
		r.num = widget.NewLabel(face, "", 0)
		r.num.AddClass("code-view-gutter", css.DimLabel)
		r.num.SetAlignment(render.AlignEnd)
		r.text = widget.NewRichLabel(face, "", 0)
		r.text.AddClass(widgets.CodeLineClass)
		r.text.SetWrap(true)
		r.box.AppendAligned(r.num, false, widget.AlignStart)
		r.box.Append(r.text, true)
		m.box.Append(r.box, false)
		m.rows = append(m.rows, r)
	}
	for i, r := range m.rows {
		r.box.SetVisible(i < len(lines))
		if i >= len(lines) {
			continue
		}
		r.num.SetText(strconv.Itoa(lines[i].Number))
		m.markup = appendMarkedMarkup(m.markup[:0], lines[i], m.mark.open())
		r.text.SetMarkup(string(m.markup))
	}
	m.box.SetVisible(len(lines) > 0)
	return len(lines) > 0
}

// appendMarkedMarkup is line's text in lys-ui markup, each of its marks
// opened with open; a mark out of the text's bounds or overlapping the
// one before it is left unmarked.
func appendMarkedMarkup(dst []byte, line engine.PreviewLine, open string) []byte {
	at := 0
	for _, mk := range line.Marks {
		if mk.From < at || mk.To <= mk.From || mk.To > len(line.Text) {
			continue
		}
		dst = launcherview.AppendEscaped(dst, line.Text[at:mk.From])
		dst = append(dst, open...)
		dst = launcherview.AppendEscaped(dst, line.Text[mk.From:mk.To])
		dst = append(dst, "</span>"...)
		at = mk.To
	}
	return launcherview.AppendEscaped(dst, line.Text[at:])
}
