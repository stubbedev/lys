package body

import (
	"regexp"
	"strings"

	"github.com/stubbedev/lys/mail/envelope"
	"github.com/stubbedev/lys/mail/mailapi"
)

// maxSnippet is the most characters of a snippet.
const maxSnippet = 200

var (
	// rule is a line that is only a rule drawn in characters.
	rule = regexp.MustCompile(`^(?:[-=_*~#+\x{2010}-\x{2015}\x{2500}-\x{257f}]{3,}\s*)+$`)
	// bracketed is an address set in brackets behind what it is the link of.
	bracketed = regexp.MustCompile(`(?i)[<\[(]\s*(?:https?://|mailto:)[^\s<>\[\]]*\s*[>\])]`)
	// clock is a time of day.
	clock = regexp.MustCompile(`\d{1,2}[:.]\d{2}`)
)

// Snippet is what text, an Excerpt, says on one line of a list: what its
// sender wrote, without what they quote, what they link to, their signature
// and the characters nobody sees. A text of nothing else is shown as it is.
func Snippet(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(bracketed.ReplaceAllString(envelope.Seen(line), ""))
	}
	var b strings.Builder
	for i := 0; i < len(lines) && b.Len() < maxSnippet*8; i++ {
		line := lines[i]
		if line == strings.TrimSpace(mailapi.SignatureMark) && b.Len() > 0 {
			break
		}
		if n := attribution(lines[i:]); n > 0 {
			i += n - 1
			continue
		}
		if line == "" || strings.HasPrefix(line, ">") || rule.MatchString(line) {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if b.Len() == 0 {
		b.WriteString(envelope.Seen(text))
	}
	return envelope.Text(b.String(), maxSnippet)
}

// attribution is how many of lines, from the first, say whose words those
// quoted below them are: one that ends in a colon, or two where the time is
// in the one before it.
func attribution(lines []string) int {
	for n := 1; n <= min(2, len(lines)); n++ {
		line := lines[n-1]
		if line == "" {
			return 0
		}
		if strings.HasSuffix(line, ":") && (n == 1 || clock.MatchString(lines[0]) && !clock.MatchString(line)) {
			for _, next := range lines[n:] {
				if next != "" {
					if strings.HasPrefix(next, ">") {
						return n
					}
					return 0
				}
			}
			return 0
		}
	}
	return 0
}
