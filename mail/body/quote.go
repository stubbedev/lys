package body

import (
	"iter"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/htmlmark"
	"github.com/stubbedev/lys/lib/htmlnode"
	"github.com/stubbedev/lys/mail/answer"
)

// foldedLines is the least number of lines a quote has to be marked for
// folding, and lineLetters how many letters of a paragraph make a line.
const (
	foldedLines = 6
	lineLetters = 80
)

// cited is the type mail programs give the blockquote of what is answered.
const cited = "cite"

// quoteClasses are the classes mail programs give what is quoted, or its
// blockquote and the line that says whose it is.
var quoteClasses = []string{"gmail_quote", "protonmail_quote", "yahoo_quoted"}

// headIDs are those of what Outlook puts above the message answered.
var headIDs = []string{"appendonsend", "divRplyFwdMsg"}

// markQuote puts the messages that the page root quotes at its end into an
// open details element, for a view that folds it (htmlmark.Quote). A quote of
// a few lines, one with an answer below it and a page of nothing else stay as
// they are, and so does what subject says is forwarded.
func markQuote(root *html.Node, subject string) {
	if answer.IsForward(subject) {
		return
	}
	last := lastShown(root)
	said, heads := false, answer.IsReply(subject)
	for n := range shownNodes(root) {
		if !said {
			said = shows(n)
			continue
		}
		var from, to *html.Node
		switch {
		case isQuote(n):
			from, to = n, n
		case heads && isHead(n):
			heads = false
			from = outermost(n)
			to = from.Parent.LastChild
		default:
			continue
		}
		if endsWith(from, to, last) && linesOf(from, to) >= foldedLines {
			fold(from, to)
			return
		}
	}
}

// shownNodes are the nodes below root in order, but for those in elements a
// reader does not see.
func shownNodes(root *html.Node) iter.Seq[*html.Node] {
	return func(yield func(*html.Node) bool) {
		var walk func(n *html.Node) bool
		walk = func(n *html.Node) bool {
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.ElementNode && (hidden[c.DataAtom] || htmlnode.Hides(c)) {
					continue
				}
				if !yield(c) || !walk(c) {
					return false
				}
			}
			return true
		}
		walk(root)
	}
}

// shows reports a node that itself shows something: text, or a picture larger
// than those that only count their readers.
func shows(n *html.Node) bool {
	switch {
	case n.Type == html.TextNode:
		return hasInk([]byte(n.Data))
	case n.DataAtom == atom.Img:
		return htmlnode.Attribute(n, "width") != "1" && htmlnode.Attribute(n, "height") != "1"
	default:
		return n.DataAtom == atom.Svg
	}
}

func lastShown(root *html.Node) *html.Node {
	var last *html.Node
	for n := range shownNodes(root) {
		if shows(n) {
			last = n
		}
	}
	return last
}

func isQuote(n *html.Node) bool {
	marked := slices.ContainsFunc(strings.Fields(htmlnode.Attribute(n, "class")), func(c string) bool { return slices.Contains(quoteClasses, c) })
	if n.DataAtom == atom.Blockquote {
		return marked || strings.EqualFold(htmlnode.Attribute(n, "type"), cited)
	}
	if !marked {
		return false
	}
	for c := range n.ChildNodes() {
		if c.DataAtom == atom.Blockquote {
			return true
		}
	}
	return false
}

// isHead reports what Outlook begins the message answered with: its head,
// below a line.
func isHead(n *html.Node) bool {
	if slices.Contains(headIDs, htmlnode.Attribute(n, "id")) {
		return true
	}
	if n.DataAtom != atom.Div {
		return false
	}
	style := strings.ReplaceAll(strings.ToLower(htmlnode.Attribute(n, "style")), " ", "")
	return strings.Contains(style, "border:none;") && strings.Contains(style, "border-top:solid") && strings.Contains(style, "padding:3.0pt")
}

// cells are the elements that a part of a page does not reach out of.
var cells = []atom.Atom{atom.Body, atom.Td, atom.Th, atom.Li}

// outermost is the element that begins where n does: the parts of a message
// after its head are beside that.
func outermost(n *html.Node) *html.Node {
	for !slices.Contains(cells, n.Parent.DataAtom) {
		for before := n.PrevSibling; before != nil; before = before.PrevSibling {
			if shows(before) || lastShown(before) != nil {
				return n
			}
		}
		n = n.Parent
	}
	return n
}

// endsWith reports whether n is in one of the siblings from to to.
func endsWith(from, to, n *html.Node) bool {
	for ; n != nil; n = n.Parent {
		if n.Parent != from.Parent {
			continue
		}
		for s := from; s != nil; s = s.NextSibling {
			if s == n {
				return true
			}
			if s == to {
				return false
			}
		}
	}
	return false
}

// linesOf is about how many lines the siblings from to to show.
func linesOf(from, to *html.Node) int {
	lines := 0
	for s := from; s != nil; s = s.NextSibling {
		lines += ownLines(s)
		for n := range shownNodes(s) {
			lines += ownLines(n)
		}
		if s == to {
			break
		}
	}
	return lines
}

// ownLines is how many lines n makes, less those of what is in it.
func ownLines(n *html.Node) int {
	switch n.DataAtom {
	case atom.Br, atom.P, atom.Li, atom.Tr:
		return 1
	}
	if n.Type != html.TextNode || !hasInk([]byte(n.Data)) {
		return 0
	}
	lines := utf8.RuneCountInString(n.Data) / lineLetters
	if n.Parent.DataAtom == atom.Div {
		lines++
	}
	if n.Parent.DataAtom == atom.Pre || strings.Contains(htmlnode.Attribute(n.Parent, "style"), wrapStyle) {
		lines += strings.Count(n.Data, "\n")
	}
	return lines
}

func fold(from, to *html.Node) {
	details := element(atom.Details, html.Attribute{Key: htmlmark.Quote}, html.Attribute{Key: "open"})
	details.AppendChild(element(atom.Summary))
	from.Parent.InsertBefore(details, from)
	for n := from; n != nil; {
		next := n.NextSibling
		n.Parent.RemoveChild(n)
		details.AppendChild(n)
		if n == to {
			return
		}
		n = next
	}
}
