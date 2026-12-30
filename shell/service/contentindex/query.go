package contentindex

import (
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/textsearch"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// The bounds on what Lines shows of a document: how many lines, and how
// many bytes of one, cut around its first match.
const (
	maxLines     = 12
	maxLineBytes = 240
	lineLead     = 48
	cutMark      = "…"
)

// lines are the lines of text that q finds something in, at most maxLines,
// each cut to maxLineBytes around its first match and its matches marked.
func lines(q textsearch.Query, text string) []launcher.PreviewLine {
	var out []launcher.PreviewLine
	number := 0
	for line := range strings.Lines(text) {
		number++
		line = strings.TrimRight(line, "\r\n")
		found := q.Find(line)
		if len(found) == 0 {
			continue
		}
		marks := make([]launcher.PreviewMark, len(found))
		for i, at := range found {
			marks[i] = launcher.PreviewMark(at)
		}
		out = append(out, cutLine(launcher.PreviewLine{Number: number, Text: line, Marks: marks}))
		if len(out) == maxLines {
			break
		}
	}
	return out
}

// cutLine is l cut to maxLineBytes, from a little before its first mark,
// what is cut off said with an ellipsis and the marks moved with the
// text; marks past the cut are dropped.
func cutLine(l launcher.PreviewLine) launcher.PreviewLine {
	if len(l.Text) <= maxLineBytes {
		return l
	}
	from := max(l.Marks[0].From-lineLead, 0)
	for from > 0 && !utf8.RuneStart(l.Text[from]) {
		from--
	}
	to := min(from+maxLineBytes, len(l.Text))
	for to < len(l.Text) && !utf8.RuneStart(l.Text[to]) {
		to--
	}
	lead, shift := "", -from
	if from > 0 {
		lead = cutMark
		shift += len(cutMark)
	}
	trail := ""
	if to < len(l.Text) {
		trail = cutMark
	}
	cut := launcher.PreviewLine{Number: l.Number, Text: lead + l.Text[from:to] + trail}
	for _, m := range l.Marks {
		if m.From >= from && m.To <= to {
			cut.Marks = append(cut.Marks, launcher.PreviewMark{From: m.From + shift, To: m.To + shift})
		}
	}
	return cut
}
