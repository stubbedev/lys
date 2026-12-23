package spell

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// maxWordsHint bounds the room the dictionary file's word count makes
// before any word is read: the count is a hint, not a promise.
const maxWordsHint = 1 << 18

// readDic reads the dictionary file's text into d, its flags read by
// flags: the approximate word count, then a word a line, its flags
// after the first unescaped slash past the first character, and its
// morphological fields, after a tab or a space before a `xx:` field,
// left out.
func (d *Dictionary) readDic(text string, flags *flagReader) error {
	n := 0
	var words *wordListBuilder
	for line := range strings.Lines(text) {
		n++
		if len(line) > maxLineBytes {
			return fmt.Errorf("the dictionary file, line %d: longer than %d bytes", n, maxLineBytes)
		}
		line = strings.TrimRight(line, "\r\n")
		if n == 1 {
			count, err := strconv.Atoi(strings.TrimSpace(line))
			if err != nil || count < 0 {
				return fmt.Errorf("the dictionary file, line 1: %q is not its word count", line)
			}
			words = newWordListBuilder(min(count, maxWordsHint), len(text))
			continue
		}
		word, field := splitEntry(line)
		word = d.stripIgnored(word)
		if word == "" {
			continue
		}
		if err := words.add(word, field, flags.set); err != nil {
			return fmt.Errorf("the dictionary file, line %d: %w", n, err)
		}
	}
	if n == 0 {
		return errors.New("the dictionary file is empty")
	}
	d.words = words.list()
	return nil
}

// splitEntry is a dictionary line's word, `\/` read as a slash, and
// its flag field.
func splitEntry(line string) (word, flags string) {
	line = strings.TrimSpace(cutMorphology(line))
	if line == "" {
		return "", ""
	}
	if !strings.Contains(line, `\/`) {
		if i := strings.IndexByte(line[1:], '/'); i >= 0 {
			return line[:i+1], line[i+2:]
		}
		return line, ""
	}
	var b strings.Builder
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '\\' && i+1 < len(line) && line[i+1] == '/':
			b.WriteByte('/')
			i++
		case c == '/' && i > 0:
			return b.String(), line[i+1:]
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), ""
}

// cutMorphology is line without its morphological fields: what follows
// a tab, or a space before a field written `xx:`.
func cutMorphology(line string) string {
	if i := strings.IndexByte(line, '\t'); i >= 0 {
		line = line[:i]
	}
	for i := 0; i+3 < len(line); i++ {
		if line[i] == ' ' && isMorphTag(line[i+1:i+4]) {
			return line[:i]
		}
	}
	return line
}

// isMorphTag reports s, three bytes, as a morphological field's tag:
// two lower-case letters and a colon.
func isMorphTag(s string) bool {
	return s[0] >= 'a' && s[0] <= 'z' && s[1] >= 'a' && s[1] <= 'z' && s[2] == ':'
}
