package contentindex

import (
	"strings"
	"unicode"
	"unicode/utf8"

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

// Query is a search's words, each matched as the start of a word of a
// document's text, every one of them in it.
type Query struct{ words []string }

// ParseQuery is text's words: those with a letter or a digit, which the
// index's tokenizer keeps.
func ParseQuery(text string) Query {
	var q Query
	for w := range strings.FieldsSeq(text) {
		if strings.IndexFunc(w, isWordRune) >= 0 {
			q.words = append(q.words, w)
		}
	}
	return q
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// Empty reports a query with no word to look for.
func (q Query) Empty() bool { return len(q.words) == 0 }

// match is q as an FTS5 query: each word a quoted prefix.
func (q Query) match() string {
	var b strings.Builder
	for i, w := range q.words {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteByte('"')
		b.WriteString(strings.ReplaceAll(w, `"`, `""`))
		b.WriteString(`"*`)
	}
	return b.String()
}

// Lines are the lines of text that hold a word of q at the start of one
// of theirs, at most maxLines, each cut to maxLineBytes around its first
// match and its matches marked.
func (q Query) Lines(text string) []launcher.PreviewLine {
	var out []launcher.PreviewLine
	number := 0
	for line := range strings.Lines(text) {
		number++
		line = strings.TrimRight(line, "\r\n")
		marks := q.marks(line)
		if len(marks) == 0 {
			continue
		}
		out = append(out, cutLine(launcher.PreviewLine{Number: number, Text: line, Marks: marks}))
		if len(out) == maxLines {
			break
		}
	}
	return out
}

// marks are where in line a word of q starts a word, case aside.
func (q Query) marks(line string) []launcher.PreviewMark {
	var out []launcher.PreviewMark
	prev := ' '
	for i, r := range line {
		starts := isWordRune(r) && !isWordRune(prev)
		prev = r
		if !starts || len(out) > 0 && i < out[len(out)-1].To {
			continue
		}
		for _, w := range q.words {
			if n := foldPrefix(line[i:], w); n > 0 {
				out = append(out, launcher.PreviewMark{From: i, To: i + n})
				break
			}
		}
	}
	return out
}

// foldPrefix is how many bytes of s spell w, case aside; 0 when s does
// not start with w.
func foldPrefix(s, w string) int {
	at := 0
	for _, wr := range w {
		r, size := utf8.DecodeRuneInString(s[at:])
		if size == 0 || !equalFold(r, wr) {
			return 0
		}
		at += size
	}
	return at
}

func equalFold(a, b rune) bool {
	if a == b {
		return true
	}
	for f := unicode.SimpleFold(a); f != a; f = unicode.SimpleFold(f) {
		if f == b {
			return true
		}
	}
	return false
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
