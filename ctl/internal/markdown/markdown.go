// Package markdown writes the pages of the manual that are generated.
package markdown

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
)

// Page is a page being written.
type Page struct{ out bytes.Buffer }

// New begins a page, title its name in the browser and heading its first
// line.
func New(title, heading string) *Page {
	var p Page
	fmt.Fprintf(&p.out, "---\ntitle: %s\noutline: 2\n---\n\n<div v-pre>\n\n# %s\n", title, heading)
	return &p
}

func (p *Page) Heading(text string)   { p.out.WriteString("\n## " + text + "\n") }
func (p *Page) Paragraph(text string) { p.out.WriteString("\n" + text + "\n") }
func (p *Page) Shell(text string)     { p.out.WriteString("\n```sh\n" + text + "\n```\n") }

// Table is a table with a column for each of head, nothing without rows.
func (p *Page) Table(head []string, rows [][]string) {
	if len(rows) == 0 {
		return
	}
	p.out.WriteByte('\n')
	p.row(head)
	p.row(slices.Repeat([]string{"---"}, len(head)))
	for _, row := range rows {
		p.row(row)
	}
}

func (p *Page) row(cells []string) { p.out.WriteString("| " + strings.Join(cells, " | ") + " |\n") }

// End is the whole page.
func (p *Page) End() []byte {
	p.out.WriteString("\n</div>\n")
	return p.out.Bytes()
}

// Text shows text as it is, in a paragraph or a table.
func Text(text string) string {
	return strings.NewReplacer(`\`, `\\`, "`", "\\`", "*", `\*`, "<", `\<`, "[", `\[`, "|", `\|`).Replace(text)
}

// Code is text in a code span, which a table may hold.
func Code(text string) string { return "`" + strings.ReplaceAll(text, "|", `\|`) + "`" }

// Link leads from text, which is Markdown, to the address to.
func Link(text, to string) string { return "[" + text + "](" + to + ")" }
