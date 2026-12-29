package richtext

import (
	"strconv"
	"strings"
)

// plainRule is a rule in plain text.
const plainRule = "---"

// prefix is what b starts with in plain text, n its number in its list.
func (b Block) prefix(n int) string {
	switch b.Kind {
	case Bullet:
		return "- "
	case Numbered:
		return strconv.Itoa(n) + ". "
	case Task:
		return "[" + doneMark(b.Done) + "] "
	}
	return ""
}

// plainIndent is how far plain text sets in what stands in a list item.
const plainIndent = "  "

// quoting is what a line in quotes quotes starts with in plain text, a
// space after it where the line has text (RFC 3676 section 4.5).
func quoting(quotes int, text string) string {
	if quotes == 0 {
		return text
	}
	mark := strings.Repeat(quoteMark, quotes)
	if text == "" {
		return mark
	}
	return mark + " " + text
}

// linked is spans grouped into the runs of one link each, in order.
func linked(spans []Span) [][]Span {
	var out [][]Span
	for i, sp := range spans {
		if i > 0 && spans[i-1].Style.Link == sp.Style.Link {
			out[len(out)-1] = append(out[len(out)-1], sp)
			continue
		}
		out = append(out, []Span{sp})
	}
	return out
}

// Plain is the document as plain text: a line a block, a list item
// after "- " or its number, a quoted line after a ">" a quote, a link's text
// followed by its address in angle brackets where the text is not the
// address already, a picture as "[picture: name]", and what stands in a
// list item set in under it.
func (d Doc) Plain() string {
	numbers := d.Numbers()
	var lines []string
	for i, b := range d.all() {
		var s strings.Builder
		s.WriteString(b.prefix(numbers[i]))
		if p, ok := b.Picture(); ok {
			s.WriteString(p.placeholder())
			b.Spans = nil
		}
		if t := b.Thing(); t != NoThing {
			s.WriteString(t.plain())
			b.Spans = nil
		}
		for _, group := range linked(b.Spans) {
			text := Block{Spans: group}.Text()
			s.WriteString(text)
			if l := group[0].Style.Link; l.kind == addressLink && !l.IsZero() && text != l.Shown() && text != l.String() {
				s.WriteString(" <" + l.Shown() + ">")
			}
		}
		for line := range strings.SplitSeq(strings.ReplaceAll(s.String(), string(LineBreak), "\n"), "\n") {
			if line != "" {
				line = strings.Repeat(plainIndent, b.Depth) + line
			}
			lines = append(lines, quoting(b.Quotes, line))
		}
	}
	return strings.Join(lines, "\n")
}
