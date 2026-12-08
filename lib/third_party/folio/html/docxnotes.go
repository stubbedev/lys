package html

import (
	"strconv"
	"strings"
)

// noteSheet styles notes: those at a page's foot and those after the
// text.
const noteSheet = ".footnote{font-size:smaller}\n.footnote p,.note p{margin:0}\n" +
	".notes{margin-top:16px;border-top:1px solid #000000;padding-top:4px;font-size:smaller}\n"

// noteRef writes a reference to a footnote or an endnote and keeps its
// note: a footnote's at the foot of the page the reference lands on,
// numbered 1, 2, 3; an endnote's after the document's text, numbered i,
// ii, iii and linked to, as Word numbers and places them by default.
func (c *docx) noteRef(kind, id string) string {
	n := c.notes[kind+id]
	if n == nil || c.inNote || c.running {
		return ""
	}
	write := func(mark string) string {
		was := c.noteMark
		c.inNote, c.noteMark = true, mark
		text := c.capture(func() { c.block(n, 1) })
		c.inNote, c.noteMark = false, was
		return text
	}
	if kind == "footnote" {
		c.footCount++
		mark := strconv.Itoa(c.footCount)
		ref := "lys-fnref-" + mark
		c.footnotes = append(c.footnotes, footnote{fragment: ref,
			markup: c.head() + `<div class="footnote">` + write(mark) + `</div></body></html>`})
		return `<a class="note-ref" id="` + ref + `"><sup>` + mark + `</sup></a>`
	}
	c.endCount++
	mark := strings.ToLower(romanNumber(c.endCount))
	id = "lys-en-" + mark
	c.endnotes.WriteString(`<div class="note" id="` + id + `">` + write(mark) + `</div>`)
	return `<a class="note-ref" href="` + sectionPath(len(c.sectProps)-1) + "#" + id + `"><sup>` + mark + `</sup></a>`
}

// writeEndnotes writes the endnotes after the document's text.
func (c *docx) writeEndnotes() {
	if c.endnotes.Len() > 0 {
		c.body.WriteString(`<div class="notes">` + c.endnotes.String() + `</div>`)
	}
}
