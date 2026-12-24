package compose

import (
	"strings"

	"github.com/stubbedev/lys/mail/mailapi"
)

// maxFlowedMarks is the most quotes a line is broken in: past it the marks
// again before every part would outweigh the text.
const maxFlowedMarks = 20

// flowed is text with each line broken at spaces to be at most lineLimit
// characters, for a reader to join again (RFC 3676 section 4.2): a line that
// goes on ends in a space, and one that begins as a mark does has a space put
// before it.
func flowed(text string) string {
	var b strings.Builder
	b.Grow(len(text) + len(text)/lineLimit)
	for line := range strings.Lines(lines(text)) {
		line = strings.TrimSuffix(line, "\r\n")
		said := strings.TrimLeft(line, ">")
		marks := line[:len(line)-len(said)]
		if marks != "" {
			said = strings.TrimPrefix(said, " ")
		}
		if said != mailapi.SignatureMark {
			said = strings.TrimRight(said, " ")
		}
		for {
			begin := marks
			if marks != "" && said != "" || strings.HasPrefix(said, " ") || strings.HasPrefix(said, ">") || strings.HasPrefix(said, "From ") {
				begin += " "
			}
			n := len(said)
			if len(marks) <= maxFlowedMarks {
				n = breakAt(said, lineLimit-len(begin))
			}
			b.WriteString(begin)
			b.WriteString(said[:n])
			b.WriteString("\r\n")
			if said = said[n:]; said == "" {
				break
			}
		}
	}
	return b.String()
}

// breakAt is where the first line of s of up to limit characters ends: behind
// the last space that fits, or the first where none does, or at the end.
func breakAt(s string, limit int) int {
	at, n := 0, 0
	for i, r := range s {
		if n++; n > limit && at > 0 {
			return at
		}
		if r == ' ' && s[:i+1] != mailapi.SignatureMark && i+1 < len(s) && s[i+1] != ' ' {
			at = i + 1
		}
	}
	if n > limit && at > 0 {
		return at
	}
	return len(s)
}
