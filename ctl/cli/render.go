package cli

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/ctl/op"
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
	// notice tells a person of a result with nothing in it.
	notice string
}

func (s Screen) json(data any, stream bool) (answer, error) {
	options := []json.Options{json.Deterministic(true), jsontext.AllowInvalidUTF8(true)}
	if s.Terminal && !stream {
		options = append(options, jsontext.WithIndent("  "))
	}
	text, err := json.Marshal(data, options...)
	if err != nil {
		return answer{}, fmt.Errorf("write the result as JSON: %w", err)
	}
	return answer{text: append(escape(text), '\n')}, nil
}

// escape writes what JSON lets stand in a string and a terminal acts on
// as an escape sequence.
func escape(text []byte) []byte {
	unsafe := func(r rune) bool { return r >= utf8.RuneSelf && unprintable(r) }
	if !bytes.ContainsFunc(text, unsafe) {
		return text
	}
	var out bytes.Buffer
	for _, r := range string(text) {
		if unsafe(r) {
			fmt.Fprintf(&out, `\u%04x`, r)
			continue
		}
		out.WriteRune(r)
	}
	return out.Bytes()
}

func (s Screen) document(d op.Document) answer {
	var out bytes.Buffer
	var a answer
	for i, block := range d {
		if i > 0 && s.Terminal {
			out.WriteByte('\n')
		}
		switch b := block.(type) {
		case op.Table:
			if len(b.Rows) == 0 {
				a.notice = b.Empty
				continue
			}
			s.table(&out, b)
		case op.Record:
			s.record(&out, b)
		case op.Line:
			s.line(&out, b)
		case op.Prose:
			prose(&out, b)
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

func prose(out *bytes.Buffer, text op.Prose) {
	for line := range strings.Lines(string(text)) {
		out.WriteString(clean(strings.TrimRight(line, "\r\n")))
		out.WriteByte('\n')
	}
}

func (s Screen) line(out *bytes.Buffer, l op.Line) {
	first := true
	for _, v := range l {
		if v.Text == "" {
			continue
		}
		if !first {
			out.WriteString(s.gap())
		}
		first = false
		out.WriteString(s.paint(toneStyles[v.Tone], clean(v.Text)))
	}
	out.WriteByte('\n')
}

func (s Screen) gap() string {
	if s.Terminal {
		return columnGap
	}
	return plainGap
}

func (s Screen) record(out *bytes.Buffer, r op.Record) {
	width := 0
	for i, label := range r.Labels {
		if r.Values[i].Text != "" {
			width = max(width, cells(label))
		}
	}
	for i, label := range r.Labels {
		v := r.Values[i]
		switch {
		case !s.Terminal:
			out.WriteString(label + plainGap + clean(v.Text) + "\n")
		case v.Text != "":
			out.WriteString(s.pad(muted, label, width, false) + columnGap + s.paint(toneStyles[v.Tone], clean(v.Text)) + "\n")
		}
	}
}

func (s Screen) table(out *bytes.Buffer, t op.Table) {
	if !s.Terminal {
		plainTable(out, t)
		return
	}
	rows := make([][]op.Value, len(t.Rows))
	widths := make([]int, len(t.Labels))
	for i, label := range t.Labels {
		widths[i] = cells(label)
	}
	for i, row := range t.Rows {
		rows[i] = slices.Clone(row.Cells)
		for column := range rows[i] {
			cell := &rows[i][column]
			cell.Text = clean(cell.Text)
			widths[column] = max(widths[column], cells(cell.Text))
		}
	}
	mark := ""
	if t.Marked {
		mark = "  "
	}
	shrink(widths, s.Width-len(mark)-len(columnGap)*(len(widths)-1))
	header := make([]op.Value, len(t.Labels))
	for i, label := range t.Labels {
		header[i] = op.Value{Text: label, Number: rows[0][i].Number}
	}
	out.WriteString(mark)
	s.row(out, header, widths, func(op.Value) style { return heading })
	for i, row := range rows {
		if t.Marked && t.Rows[i].Active {
			out.WriteString(s.paint(accent, activeMark) + " ")
		} else {
			out.WriteString(mark)
		}
		s.row(out, row, widths, func(v op.Value) style {
			if t.Rows[i].Active && v.Tone == op.Plain {
				return accent
			}
			return toneStyles[v.Tone]
		})
	}
}

func (s Screen) row(out *bytes.Buffer, row []op.Value, widths []int, as func(op.Value) style) {
	last := len(row) - 1
	for last > 0 && row[last].Text == "" {
		last--
	}
	for i, v := range row[:last+1] {
		text := fit(v.Text, widths[i])
		switch {
		case i < last:
			out.WriteString(s.pad(as(v), text, widths[i], v.Number) + columnGap)
		case v.Number:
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

func plainTable(out *bytes.Buffer, t op.Table) {
	for _, row := range t.Rows {
		fields := make([]string, 0, len(row.Cells)+1)
		if t.Marked {
			mark := plainInactive
			if row.Active {
				mark = plainActive
			}
			fields = append(fields, mark)
		}
		for _, v := range row.Cells {
			fields = append(fields, clean(v.Text))
		}
		out.WriteString(strings.Join(fields, plainGap) + "\n")
	}
}
