package notewindow

import (
	"regexp"
	"strconv"
	"strings"
)

// edit is a change to a note's text, in rune offsets: the runes
// [from, to) replaced by insert, then [selStart, selEnd) selected.
type edit struct {
	from, to         int
	insert           string
	selStart, selEnd int
}

// shortcut is what a Markdown shortcut does to text with [start, end)
// selected; false when it does nothing there, which leaves the key to
// the text area.
type shortcut func(text []rune, start, end int) (edit, bool)

// The marks the shortcuts put around the selection.
const (
	markBold   = "**"
	markItalic = "_"
	markStrike = "~~"
	markCode   = "`"
)

// wrapIn toggles mark around the selection: a selection mark already
// surrounds loses it, any other is put inside it and stays selected,
// and with nothing selected a pair goes in with the caret between.
func wrapIn(mark string) shortcut {
	m := []rune(mark)
	n := len(m)
	return func(text []rune, start, end int) (edit, bool) {
		if start >= n && end+n <= len(text) && string(text[start-n:start]) == mark && string(text[end:end+n]) == mark {
			inner := string(text[start:end])
			return edit{from: start - n, to: end + n, insert: inner, selStart: start - n, selEnd: end - n}, true
		}
		inner := string(text[start:end])
		return edit{from: start, to: end, insert: mark + inner + mark, selStart: start + n, selEnd: end + n}, true
	}
}

// link makes the selection a link's text with the caret where its
// target goes, or with nothing selected puts an empty link in with the
// caret where its text goes.
func link(text []rune, start, end int) (edit, bool) {
	inner := string(text[start:end])
	at := start + 1
	if start != end {
		at = end + len("[](")
	}
	return edit{from: start, to: end, insert: "[" + inner + "]()", selStart: at, selEnd: at}, true
}

// listItem is a Markdown list item's start: its indent, its bullet or
// number and the delimiter after it, and a task's box.
var listItem = regexp.MustCompile(`^([ \t]*)(?:([-*+])|(\d{1,9})([.)]))[ \t]+(\[[ xX]\][ \t]+)?`)

// continueList is Enter in a list item, with nothing selected and the
// caret past its marker: the next item, numbered one on and its task
// unticked, or on an item with no text the list's end, its marker
// taken away. Anywhere else Enter is the text area's own.
func continueList(text []rune, start, end int) (edit, bool) {
	if start != end {
		return edit{}, false
	}
	lineStart := start
	for lineStart > 0 && text[lineStart-1] != '\n' {
		lineStart--
	}
	lineEnd := start
	for lineEnd < len(text) && text[lineEnd] != '\n' {
		lineEnd++
	}
	line := string(text[lineStart:lineEnd])
	m := listItem.FindStringSubmatchIndex(line)
	if m == nil {
		return edit{}, false
	}
	marker := len([]rune(line[:m[1]]))
	if start-lineStart < marker {
		return edit{}, false
	}
	if strings.TrimSpace(line[m[1]:]) == "" {
		return edit{from: lineStart, to: lineEnd, selStart: lineStart, selEnd: lineStart}, true
	}
	next := "\n" + line[m[2]:m[3]] + nextMarker(line, m)
	at := start + len([]rune(next))
	return edit{from: start, to: start, insert: next, selStart: at, selEnd: at}, true
}

// nextMarker is the marker the item after the one line starts with
// takes, with the space after it: its bullet, or its number one on, and
// an unticked box where it has one.
func nextMarker(line string, m []int) string {
	var b strings.Builder
	if m[4] >= 0 {
		b.WriteString(line[m[4]:m[5]])
	} else {
		n, _ := strconv.Atoi(line[m[6]:m[7]])
		b.WriteString(strconv.Itoa(n + 1))
		b.WriteString(line[m[8]:m[9]])
	}
	b.WriteByte(' ')
	if m[10] >= 0 {
		b.WriteString("[ ] ")
	}
	return b.String()
}
