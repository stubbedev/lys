package tui

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"

	"github.com/stubbedev/lys/agents/desk"
	"github.com/stubbedev/lys/lib/diff"
)

var markdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList, extension.Linkify)).Parser()

const (
	bullet = "• "
	// columnGap stands between the columns of a table.
	columnGap = "  "
)

var (
	emphasis = lipgloss.NewStyle().Italic(true)
	struck   = lipgloss.NewStyle().Strikethrough(true)
	linked   = lipgloss.NewStyle().Underline(true)
)

// ticked is code as it is told where a terminal has no looks at all.
func ticked(code ...string) string { return "`" + strings.Join(code, " ") + "`" }

// prose are the lines of an answer, which is Markdown. Code in a line has the
// look code.
func prose(src string, wide int, code func(...string) string) []string {
	p := page{src: []byte(strings.TrimSpace(plain(src))), code: code}
	return p.blocks(markdown.Parse(text.NewReader(p.src)), wide, true)
}

// page is a text in Markdown.
type page struct {
	src  []byte
	code func(...string) string
}

// blocks are the lines of what n holds, apart from each other or not.
func (p page) blocks(n ast.Node, wide int, apart bool) []string {
	var out []string
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		lines := p.block(c, wide)
		if len(lines) == 0 {
			continue
		}
		if apart && len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, lines...)
	}
	return out
}

func (p page) block(n ast.Node, wide int) []string {
	switch n := n.(type) {
	case *ast.Paragraph, *ast.TextBlock:
		return wrapped(p.inline(n), wide)
	case *ast.Heading:
		return painted(strong, wrapped(p.inline(n), wide))
	case *ast.ThematicBreak:
		return []string{quiet.Render(strings.Repeat("─", max(1, wide)))}
	case *ast.FencedCodeBlock:
		return p.verbatim(n, string(n.Language(p.src)), wide)
	case *ast.CodeBlock, *ast.HTMLBlock:
		return p.verbatim(n, "", wide)
	case *ast.Blockquote:
		return before(quiet.Render(bar), p.blocks(n, wide-lipgloss.Width(bar), true))
	case *ast.List:
		return p.list(n, wide)
	case *east.Table:
		return p.table(n, wide)
	}
	return p.blocks(n, wide, true)
}

// verbatim are the lines of code in a language, "" for one that is not told.
func (p page) verbatim(n ast.Node, language string, wide int) []string {
	return before(tab, wrapped(colored(strings.TrimRight(p.raw(n), "\n"), language), wide-len(tab)))
}

func (p page) raw(n ast.Node) string {
	var out strings.Builder
	for i := range n.Lines().Len() {
		line := n.Lines().At(i)
		out.Write(line.Value(p.src))
	}
	if html, ok := n.(*ast.HTMLBlock); ok && html.HasClosure() {
		out.Write(html.ClosureLine.Value(p.src))
	}
	return out.String()
}

func (p page) list(n *ast.List, wide int) []string {
	var out []string
	number := n.Start
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		sign := bullet
		if n.IsOrdered() {
			sign = fmt.Sprintf("%d. ", number)
			number++
		}
		hang := strings.Repeat(" ", lipgloss.Width(sign))
		lines := before(hang, p.blocks(c, wide-len(hang), !n.IsTight))
		if len(lines) == 0 {
			lines = []string{hang}
		}
		lines[0] = sign + strings.TrimPrefix(lines[0], hang)
		if !n.IsTight && len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, lines...)
	}
	return out
}

// table has the cells of a table under each other, or one row after the other
// where they have no room.
func (p page) table(n *east.Table, wide int) []string {
	var rows [][]string
	for row := n.FirstChild(); row != nil; row = row.NextSibling() {
		var cells []string
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			cells = append(cells, p.inline(cell))
		}
		rows = append(rows, cells)
	}
	head := rows[0]
	widths := make([]int, len(head))
	for _, row := range rows {
		for i, cell := range row[:min(len(row), len(widths))] {
			widths[i] = max(widths[i], lipgloss.Width(cell))
		}
	}
	all := len(columnGap) * (len(widths) - 1)
	for _, w := range widths {
		all += w
	}
	var out []string
	if all > wide {
		for _, row := range rows[1:] {
			if len(out) > 0 {
				out = append(out, "")
			}
			for i, cell := range row[:min(len(row), len(head))] {
				out = append(out, wrapped(strong.Render(head[i])+columnGap+cell, wide)...)
			}
		}
		return out
	}
	for r, row := range rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			if r == 0 {
				cell = strong.Render(cell)
			}
			if i < len(row)-1 && i < len(widths) {
				cell += strings.Repeat(" ", widths[i]-lipgloss.Width(cell))
			}
			cells[i] = cell
		}
		out = append(out, strings.Join(cells, columnGap))
	}
	return out
}

// inline is what n says in its looks.
func (p page) inline(n ast.Node) string {
	var out strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *ast.Text:
			said := c.Segment.Value(p.src)
			if !c.IsRaw() {
				said = []byte(resolved(said))
			}
			out.Write(said)
			if c.SoftLineBreak() || c.HardLineBreak() {
				out.WriteString("\n")
			}
		case *ast.String:
			out.Write(c.Value)
		case *ast.CodeSpan:
			out.WriteString(p.code(p.inline(c)))
		case *ast.Emphasis:
			look := emphasis
			if c.Level > 1 {
				look = strong
			}
			out.WriteString(look.Render(p.inline(c)))
		case *east.Strikethrough:
			out.WriteString(struck.Render(p.inline(c)))
		case *ast.AutoLink:
			out.WriteString(linked.Render(string(c.Label(p.src))))
		case *ast.Link:
			said := p.inline(c)
			out.WriteString(linked.Render(said))
			if to := resolved(c.Destination); to != said {
				out.WriteString(quiet.Render(" (" + to + ")"))
			}
		case *ast.RawHTML:
			for i := range c.Segments.Len() {
				segment := c.Segments.At(i)
				out.Write(segment.Value(p.src))
			}
		case *east.TaskCheckBox:
			box := "[ ] "
			if c.IsChecked {
				box = "[x] "
			}
			out.WriteString(box)
		default:
			out.WriteString(p.inline(c))
		}
	}
	return out.String()
}

// resolved is text with its escapes and references resolved.
func resolved(src []byte) string { return plain(string(desk.Resolved(src))) }

// patch are the lines of a difference with their numbers. A long line goes on
// under itself, so that nothing of it is hidden.
func patch(unified string, wide int) []string {
	pieces, err := diff.ReadUnified(unified)
	if err != nil {
		return wrapped(plain(unified), wide)
	}
	last := 0
	for _, p := range pieces {
		last = max(last, p.OldAbove+strings.Count(p.Old, "\n")+1, p.NewAbove+strings.Count(p.New, "\n")+1)
	}
	digits := len(strconv.Itoa(last))
	var out []string
	line := func(number int, sign, text string, look lipgloss.Style) {
		first := fmt.Sprintf("%*d ", digits, number)
		rows := wrapped(plain(strings.TrimRight(text, "\n")), wide-digits-3)
		for i, row := range rows {
			if i > 0 {
				first = strings.Repeat(" ", digits+1)
			}
			out = append(out, quiet.Render(first)+look.Render(sign+" "+row))
		}
	}
	for i, p := range pieces {
		if i > 0 {
			out = append(out, quiet.Render(strings.Repeat(" ", digits)+" ⋯"))
		}
		d := diff.Lines(p.Old, p.New)
		old, now := 0, 0
		same := func(to int) {
			for ; old < to; old, now = old+1, now+1 {
				line(p.NewAbove+now+1, " ", d.Old[old], lipgloss.NewStyle())
			}
		}
		for _, c := range d.Changes {
			same(c.Old.From)
			for ; old < c.Old.To; old++ {
				line(p.OldAbove+old+1, "-", d.Old[old], removed)
			}
			for ; now < c.New.To; now++ {
				line(p.NewAbove+now+1, "+", d.New[now], added)
			}
		}
		same(len(d.Old))
	}
	return out
}
