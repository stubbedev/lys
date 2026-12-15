package dictionary

import (
	"strconv"
	"strings"
)

// maxEntityLen bounds what an entity's name or number takes between
// its '&' and its ';'.
const maxEntityLen = 10

// entities are the named entities decoded.
var entities = map[string]string{"lt": "<", "gt": ">", "amp": "&", "quot": `"`, "apos": "'"}

// breakingTags are the tags whose end, or whose self, starts a new
// line.
var breakingTags = map[string]bool{"br": true, "p": true, "div": true, "li": true, "tr": true}

// stripMarkup is the text of HTML, Pango or XDXF markup: tags removed,
// a line broken at <br> and at the end of a paragraph, the entities
// decoded.
func stripMarkup(s string) string {
	var out strings.Builder
	out.Grow(len(s))
	for s != "" {
		lt := strings.IndexByte(s, '<')
		if lt < 0 {
			writeDecoded(&out, s)
			break
		}
		writeDecoded(&out, s[:lt])
		gt := strings.IndexByte(s[lt:], '>')
		if gt < 0 {
			break
		}
		if breakingTags[tagName(s[lt+1:lt+gt])] {
			out.WriteByte('\n')
		}
		s = s[lt+gt+1:]
	}
	return collapseBlankLines(out.String())
}

// tagName is a tag's name, lower case: "br" of "br/", "/p" and
// "div class=x"; "" for an opening tag that does not break a line.
func tagName(tag string) string {
	closing := strings.HasPrefix(tag, "/")
	tag = strings.TrimPrefix(tag, "/")
	end := strings.IndexAny(tag, " \t\n/")
	if end >= 0 {
		tag = tag[:end]
	}
	tag = strings.ToLower(tag)
	if !closing && tag != "br" {
		return ""
	}
	return tag
}

// writeDecoded writes text with its entities decoded; one it does not
// know is written as it stands.
func writeDecoded(out *strings.Builder, text string) {
	for text != "" {
		amp := strings.IndexByte(text, '&')
		if amp < 0 {
			out.WriteString(text)
			return
		}
		out.WriteString(text[:amp])
		text = text[amp:]
		semi := strings.IndexByte(text[:min(len(text), maxEntityLen+2)], ';')
		if semi < 0 {
			out.WriteByte('&')
			text = text[1:]
			continue
		}
		if r, ok := entity(text[1:semi]); ok {
			out.WriteString(r)
		} else {
			out.WriteString(text[:semi+1])
		}
		text = text[semi+1:]
	}
}

// entity is what a named or numbered entity stands for.
func entity(name string) (string, bool) {
	if r, ok := entities[name]; ok {
		return r, true
	}
	digits, base := strings.CutPrefix(name, "#")
	if !base || digits == "" {
		return "", false
	}
	radix := 10
	if hex, ok := strings.CutPrefix(strings.ToLower(digits), "x"); ok {
		digits, radix = hex, 16
	}
	n, err := strconv.ParseUint(digits, radix, 21)
	if err != nil || n == 0 || n > 0x10FFFF || (n >= 0xD800 && n <= 0xDFFF) {
		return "", false
	}
	return string(rune(n)), true
}

// collapseBlankLines keeps at most one blank line in a row and trims
// the ends of each line.
func collapseBlankLines(s string) string {
	lines := strings.Split(s, "\n")
	out := lines[:0]
	blank := 0
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "" {
			blank++
			if blank > 1 {
				continue
			}
		} else {
			blank = 0
		}
		out = append(out, l)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
