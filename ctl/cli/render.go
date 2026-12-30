package cli

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
)

const (
	columnGap = "  "
	// narrowest is how far a column shrinks to make a table fit.
	narrowest = 8

	activeMark = "●"

	// The plain form separates by tabs and marks each row of a table that
	// has an active one, so a line has the same fields whatever it holds.
	plainGap      = "\t"
	plainActive   = "*"
	plainInactive = "-"
)

// answer is a result as it is printed.
type answer struct {
	text []byte
	// notices tell a person of a result with nothing in it, and of what goes on
	// beside it.
	notices []string
}

func (s Screen) json(data any, stream bool) (answer, error) {
	var options []json.Options
	if s.Terminal && !stream {
		options = append(options, jsontext.WithIndent("  "))
	}
	text, err := op.JSON(data, options...)
	if err != nil {
		return answer{}, err
	}
	return answer{text: append(text, '\n')}, nil
}

// cell is a value as it is shown: in words, and clean.
type cell struct {
	text   string
	tone   op.Tone
	number bool
}

func cellOf(v op.Value, words *i18n.Loader) cell {
	return cell{text: op.Clean(v.Words(words)), tone: v.Tone, number: v.Number}
}

func cellsOf(values []op.Value, words *i18n.Loader) []cell {
	cells := make([]cell, len(values))
	for i, v := range values {
		cells[i] = cellOf(v, words)
	}
	return cells
}

func labelsOf(labels []locale.Key, words *i18n.Loader) []string {
	out := make([]string, len(labels))
	for i, label := range labels {
		out[i] = label.In(words)
	}
	return out
}

func (s Screen) document(d op.Document, words *i18n.Loader) answer {
	var out bytes.Buffer
	var a answer
	for i, block := range d {
		if i > 0 && s.Terminal {
			out.WriteByte('\n')
		}
		switch b := block.(type) {
		case op.Table:
			if len(b.Rows) == 0 {
				a.notices = append(a.notices, locale.In(b.Empty, words))
				continue
			}
			s.table(&out, b, words)
		case op.Record:
			s.record(&out, b, words)
		case op.Line:
			s.line(&out, b, words)
		case op.Prose:
			prose(&out, b)
		case op.Aside:
			a.notices = append(a.notices, locale.In(b.Said, words))
		case op.Raw:
			out.Write(b)
			if s.Terminal && !bytes.HasSuffix(b, []byte{'\n'}) {
				out.WriteByte('\n')
			}
		}
	}
	a.text = out.Bytes()
	return a
}

// prose writes text line by line. Its tabs stay, as they are the shape of what
// is code in it.
func prose(out *bytes.Buffer, text op.Prose) {
	for line := range strings.Lines(string(text)) {
		for i, field := range strings.Split(strings.TrimRight(line, "\r\n"), "\t") {
			if i > 0 {
				out.WriteByte('\t')
			}
			out.WriteString(op.Clean(field))
		}
		out.WriteByte('\n')
	}
}

func (s Screen) line(out *bytes.Buffer, l op.Line, words *i18n.Loader) {
	first := true
	for _, v := range l {
		c := cellOf(v, words)
		if c.text == "" {
			continue
		}
		if !first {
			out.WriteString(s.gap())
		}
		first = false
		out.WriteString(s.paint(toneStyles[c.tone], c.text))
	}
	out.WriteByte('\n')
}

func (s Screen) gap() string {
	if s.Terminal {
		return columnGap
	}
	return plainGap
}

func (s Screen) record(out *bytes.Buffer, r op.Record, words *i18n.Loader) {
	labels, values := labelsOf(r.Labels, words), cellsOf(r.Values, words)
	width := 0
	for i, label := range labels {
		if values[i].text != "" {
			width = max(width, cells(label))
		}
	}
	for i, label := range labels {
		v := values[i]
		switch {
		case !s.Terminal:
			out.WriteString(label + plainGap + v.text + "\n")
		case v.text != "":
			out.WriteString(s.pad(muted, label, width, false) + columnGap + s.paint(toneStyles[v.tone], v.text) + "\n")
		}
	}
}

func (s Screen) table(out *bytes.Buffer, t op.Table, words *i18n.Loader) {
	rows := make([][]cell, len(t.Rows))
	for i, row := range t.Rows {
		rows[i] = cellsOf(row.Cells, words)
	}
	if !s.Terminal {
		plainTable(out, t, rows)
		return
	}
	labels := labelsOf(t.Labels, words)
	widths := make([]int, len(labels))
	for i, label := range labels {
		widths[i] = cells(label)
	}
	for _, row := range rows {
		for column, c := range row {
			widths[column] = max(widths[column], cells(c.text))
		}
	}
	mark := ""
	if t.Marked {
		mark = "  "
	}
	shrink(widths, s.Width-len(mark)-len(columnGap)*(len(widths)-1))
	header := make([]cell, len(labels))
	for i, label := range labels {
		header[i] = cell{text: label, number: rows[0][i].number}
	}
	out.WriteString(mark)
	s.row(out, header, widths, func(cell) style { return heading })
	for i, row := range rows {
		if t.Marked && t.Rows[i].Active {
			out.WriteString(s.paint(accent, activeMark) + " ")
		} else {
			out.WriteString(mark)
		}
		s.row(out, row, widths, func(c cell) style {
			if t.Rows[i].Active && c.tone == op.Plain {
				return accent
			}
			return toneStyles[c.tone]
		})
	}
}

func (s Screen) row(out *bytes.Buffer, row []cell, widths []int, as func(cell) style) {
	last := len(row) - 1
	for last > 0 && row[last].text == "" {
		last--
	}
	for i, v := range row[:last+1] {
		text := fit(v.text, widths[i])
		switch {
		case i < last:
			out.WriteString(s.pad(as(v), text, widths[i], v.number) + columnGap)
		case v.number:
			out.WriteString(s.pad(as(v), text, widths[i], true))
		default:
			out.WriteString(s.paint(as(v), text))
		}
	}
	out.WriteByte('\n')
}

// shrink narrows the widest columns until all fit in width.
func shrink(widths []int, width int) {
	excess := -width
	for _, w := range widths {
		excess += w
	}
	for excess > 0 {
		widest, second := 0, narrowest
		for i, w := range widths {
			if w > widths[widest] {
				widest = i
			}
		}
		for i, w := range widths {
			if i != widest && w < widths[widest] {
				second = max(second, w)
			}
		}
		if widths[widest] <= narrowest {
			return
		}
		step := min(excess, max(widths[widest]-second, 1))
		widths[widest] -= step
		excess -= step
	}
}

func plainTable(out *bytes.Buffer, t op.Table, rows [][]cell) {
	for i, row := range rows {
		fields := make([]string, 0, len(row)+1)
		if t.Marked {
			mark := plainInactive
			if t.Rows[i].Active {
				mark = plainActive
			}
			fields = append(fields, mark)
		}
		for _, c := range row {
			fields = append(fields, c.text)
		}
		out.WriteString(strings.Join(fields, plainGap) + "\n")
	}
}
