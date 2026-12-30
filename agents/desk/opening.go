package desk

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Opening is the first paragraph or heading of an answer, which is Markdown, as
// one line of plain text, "" for one without any.
func Opening(answer string) string {
	src := []byte(answer)
	var out strings.Builder
	var first ast.Node
	_ = ast.Walk(goldmark.DefaultParser().Parse(text.NewReader(src)), func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		switch n := n.(type) {
		case *ast.Paragraph, *ast.TextBlock, *ast.Heading:
			if entering && first == nil {
				first = n
			}
			if !entering && n == first {
				if strings.TrimSpace(out.String()) != "" {
					return ast.WalkStop, nil
				}
				first = nil
			}
		case *ast.Text:
			if entering {
				said := n.Segment.Value(src)
				if !n.IsRaw() {
					said = Resolved(said)
				}
				out.Write(said)
				if n.SoftLineBreak() || n.HardLineBreak() {
					out.WriteByte(' ')
				}
			}
		case *ast.AutoLink:
			if entering {
				out.Write(n.Label(src))
			}
		}
		return ast.WalkContinue, nil
	})
	return strings.Join(strings.Fields(out.String()), " ")
}

// Resolved is text of Markdown with its escapes and references resolved. What a
// reference stands for is as foreign as the text.
func Resolved(src []byte) []byte {
	return util.ResolveNumericReferences(util.ResolveEntityNames(util.UnescapePunctuations(bytes.Clone(src))))
}
