package richtext

import (
	"strconv"
	"strings"
)

// prefix is what a block of kind k starts with in plain text, n its
// number in its list.
func prefix(k Kind, n int) string {
	switch k {
	case Bullet:
		return "- "
	case Numbered:
		return strconv.Itoa(n) + ". "
	}
	return ""
}

// quoting is what a line in quotes quotes starts with in plain text, a
// space after it where the line has text (RFC 3676 section 4.5).
func quoting(quotes int, text string) string {
	if quotes == 0 {
		return text
	}
	mark := strings.Repeat(">", quotes)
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
// address already, and a picture as "[picture: name]".
func (d Doc) Plain() string {
	lines := make([]string, d.Len())
	n := 0
	for i, b := range d.all() {
		if b.Kind == Numbered {
			n++
		} else {
			n = 0
		}
		if p, ok := b.Picture(); ok {
			lines[i] = quoting(b.Quotes, p.placeholder())
			continue
		}
		var s strings.Builder
		s.WriteString(prefix(b.Kind, n))
		for _, group := range linked(b.Spans) {
			text := Block{Spans: group}.Text()
			s.WriteString(text)
			if l := group[0].Style.Link; !l.IsZero() && text != l.shown() && text != l.String() {
				s.WriteString(" <" + l.shown() + ">")
			}
		}
		lines[i] = quoting(b.Quotes, s.String())
	}
	return strings.Join(lines, "\n")
}
