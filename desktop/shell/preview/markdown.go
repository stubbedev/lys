package preview

import (
	"bytes"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	gast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/stubbedev/lys/lib/urischeme"
	uidoc "github.com/stubbedev/lys/ui/document"
)

// mdHead is the head of a Markdown file as it shows: its blocks, whether
// the file goes on past them, the document they make with the note
// saying so, ready to show, and free, which lets go of the pictures
// their blocks hold (nil for none).
type mdHead struct {
	blocks []uidoc.Block
	more   bool
	doc    *uidoc.Document
	free   func()
}

// markdownParser reads CommonMark with the GitHub extensions people
// write: tables, strikethrough, task lists and bare links. Only its
// parser is used: nothing is rendered to HTML, fetched or run, and raw
// HTML maps to text. It is safe for concurrent use.
var markdownParser = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList, extension.Linkify)).Parser()

// markdownHead lays src out as blocks and builds the document they
// make, note after them unless it is "", the pictures its blocks stand
// on decoded by pictures when it is not nil. A text cut short (cut) is
// read to its last whole line, and its last block goes when the cut may
// have fallen inside it, so no half a block shows as though it were
// whole.
func markdownHead(src string, cut bool, note string, pictures *markdownPictures) mdHead {
	blocks, _ := markdownBlocks(src, cut)
	head := mdHead{blocks: blocks, more: cut}
	if pictures != nil {
		pictures.resolve(blocks)
		head.free = pictures.release
	}
	shown := blocks
	if note != "" {
		shown = append(slices.Clip(blocks), uidoc.Note{Text: note})
	}
	head.doc = uidoc.Build(shown)
	return head
}

// markdownBlocks lays src out as blocks, a leading block of front
// matter as YAML code, and names the kinds of node it met and does not
// know, each shown as its source text. A text cut short loses its last
// line and any last block that line may have gone on.
func markdownBlocks(src string, cut bool) (blocks []uidoc.Block, unknown []string) {
	if cut {
		src = src[:strings.LastIndexByte(src, '\n')+1]
	}
	if yaml, rest, ok := frontMatter(src); ok {
		blocks = append(blocks, uidoc.Code{Text: yaml, Language: "yaml"})
		src = rest
	}
	body, unknown := bodyBlocks(src, cut)
	return append(blocks, body...), unknown
}

// bodyBlocks is markdownBlocks for a text without front matter, its last
// line whole.
func bodyBlocks(src string, cut bool) (blocks []uidoc.Block, unknown []string) {
	m := mdMapper{src: []byte(src)}
	root := markdownParser.Parse(text.NewReader(m.src))
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		if cut && n.NextSibling() == nil && !closedBlock(n, m.src) {
			break
		}
		blocks = m.appendBlock(blocks, n)
	}
	return blocks, m.unknown
}

// frontMatter splits a leading block of YAML front matter, a line of
// "---" to the next of "---" or "...", from the Markdown after it.
func frontMatter(text string) (yaml, rest string, ok bool) {
	first, body, found := strings.Cut(text, "\n")
	if !found || strings.TrimRight(first, " \t\r") != "---" {
		return "", text, false
	}
	for at := 0; at < len(body); {
		line, next := body[at:], len(body)
		if i := strings.IndexByte(line, '\n'); i >= 0 {
			line, next = line[:i], at+i+1
		}
		if l := strings.TrimRight(line, " \t\r"); l == "---" || l == "..." {
			return body[:at], body[next:], true
		}
		at = next
	}
	return "", text, false
}

// closedBlock reports whether n, the last block of src, a text cut at a
// line's end, is whole: a heading or rule always, a fence when its
// closing fence is in src, an HTML block when its closing line is, a
// paragraph, quote or table when a blank line ends src. A list or an
// indented code block may go on past a blank line and is never whole.
func closedBlock(n gast.Node, src []byte) bool {
	switch n := n.(type) {
	case *gast.Heading, *gast.ThematicBreak, *gast.LinkReferenceDefinition:
		return true
	case *gast.FencedCodeBlock:
		return fenceClosed(n.Pos(), src)
	case *gast.HTMLBlock:
		return n.HasClosure() || n.HTMLBlockType >= gast.HTMLBlockType6 && endsBlank(src)
	case *gast.List, *gast.CodeBlock:
		return false
	}
	return endsBlank(src)
}

// endsBlank reports whether src's last line is blank.
func endsBlank(src []byte) bool {
	s := bytes.TrimSuffix(src, []byte("\n"))
	return len(bytes.TrimSpace(s[bytes.LastIndexByte(s, '\n')+1:])) == 0
}

// fenceClosed reports whether the fence opening at pos in src has a
// closing fence after it: a line of at least as many of its characters
// and only blanks after them, indented less than four spaces.
func fenceClosed(pos int, src []byte) bool {
	if pos < 0 || pos >= len(src) {
		return false
	}
	char := src[pos]
	n := 0
	for pos+n < len(src) && src[pos+n] == char {
		n++
	}
	at := bytes.IndexByte(src[pos:], '\n')
	if at < 0 {
		return false
	}
	for rest := src[pos+at+1:]; len(rest) > 0; {
		line := rest
		if i := bytes.IndexByte(rest, '\n'); i >= 0 {
			line, rest = rest[:i], rest[i+1:]
		} else {
			rest = nil
		}
		trimmed := bytes.TrimLeft(line, " ")
		if len(line)-len(trimmed) > 3 {
			continue
		}
		k := 0
		for k < len(trimmed) && trimmed[k] == char {
			k++
		}
		if k >= n && util.IsBlank(trimmed[k:]) {
			return true
		}
	}
	return false
}

// mdMapper maps goldmark's tree over src onto document blocks, noting
// the node kinds it does not know.
type mdMapper struct {
	src     []byte
	unknown []string
}

// appendBlock appends the block n maps to: none for a link definition,
// its source text as a paragraph for a kind not known.
func (m *mdMapper) appendBlock(out []uidoc.Block, n gast.Node) []uidoc.Block {
	switch n := n.(type) {
	case *gast.Heading:
		return append(out, uidoc.Heading{Level: n.Level, Text: m.inline(n)})
	case *gast.Paragraph, *gast.TextBlock:
		if img, ok := soleImage(n); ok {
			return append(out, uidoc.Picture{Destination: plainText(img.Destination), Text: m.inline(img)})
		}
		return append(out, uidoc.Paragraph{Text: m.inline(n)})
	case *gast.Blockquote:
		return append(out, uidoc.Quote{Blocks: m.blocks(n)})
	case *gast.List:
		l := uidoc.List{Ordered: n.IsOrdered(), Tight: n.IsTight}
		if l.Ordered {
			l.Start = n.Start
		}
		for it := n.FirstChild(); it != nil; it = it.NextSibling() {
			l.Items = append(l.Items, uidoc.Item{Task: taskOf(it), Blocks: m.blocks(it)})
		}
		return append(out, l)
	case *gast.FencedCodeBlock:
		return append(out, uidoc.Code{Text: string(n.Lines().Value(m.src)), Language: plainText(n.Language(m.src))})
	case *gast.CodeBlock:
		return append(out, uidoc.Code{Text: string(n.Lines().Value(m.src))})
	case *gast.HTMLBlock:
		code := n.Lines().Value(m.src)
		if n.HasClosure() {
			code = append(code, n.ClosureLine.Value(m.src)...)
		}
		return append(out, uidoc.Code{Text: string(code), Language: "html"})
	case *gast.ThematicBreak:
		return append(out, uidoc.Rule{})
	case *east.Table:
		return append(out, m.table(n))
	case *gast.LinkReferenceDefinition:
		return out
	}
	m.unknown = append(m.unknown, n.Kind().String())
	var src []byte
	if n.Type() == gast.TypeBlock {
		src = n.Lines().Value(m.src)
	}
	return append(out, uidoc.Paragraph{Text: uidoc.Inline{{Text: string(src)}}})
}

// soleImage is the image n holds and nothing else, false when n holds
// text or another node beside it: a picture standing on its own shows
// as one, where an image within a line keeps its description there.
func soleImage(n gast.Node) (*gast.Image, bool) {
	first := n.FirstChild()
	if first == nil || first.NextSibling() != nil {
		return nil, false
	}
	img, ok := first.(*gast.Image)
	return img, ok
}

// blocks are the blocks n's children map to.
func (m *mdMapper) blocks(n gast.Node) []uidoc.Block {
	var out []uidoc.Block
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		out = m.appendBlock(out, c)
	}
	return out
}

// taskOf is a list item's check box: the one its first block starts
// with, if any.
func taskOf(item gast.Node) uidoc.Task {
	first := item.FirstChild()
	if first == nil {
		return uidoc.NoTask
	}
	box, ok := first.FirstChild().(*east.TaskCheckBox)
	switch {
	case !ok:
		return uidoc.NoTask
	case box.IsChecked:
		return uidoc.TaskDone
	}
	return uidoc.TaskOpen
}

// table maps a table: its columns' alignments, its header and its rows.
func (m *mdMapper) table(n *east.Table) uidoc.Table {
	t := uidoc.Table{Align: make([]uidoc.Align, len(n.Alignments))}
	for i, a := range n.Alignments {
		switch a {
		case east.AlignCenter:
			t.Align[i] = uidoc.AlignCenter
		case east.AlignRight:
			t.Align[i] = uidoc.AlignEnd
		}
	}
	for row := n.FirstChild(); row != nil; row = row.NextSibling() {
		var cells []uidoc.Inline
		for c := row.FirstChild(); c != nil; c = c.NextSibling() {
			cells = append(cells, m.inline(c))
		}
		if _, header := row.(*east.TableHeader); header {
			t.Header = cells
			continue
		}
		t.Rows = append(t.Rows, cells)
	}
	return t
}

// inline is the runs of n's inline children, alike runs joined.
func (m *mdMapper) inline(n gast.Node) uidoc.Inline {
	return m.appendInline(nil, n, 0, nil).Joined()
}

// appendInline appends the runs of n's children in style st, standing
// for target: text with its escapes and references resolved, a soft
// break a space and a hard one a newline.
func (m *mdMapper) appendInline(out uidoc.Inline, n gast.Node, st uidoc.Style, target uidoc.Target) uidoc.Inline {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *gast.Text:
			v := c.Value(m.src)
			if c.IsRaw() {
				out = appendRun(out, string(v), st, target)
			} else {
				out = appendRun(out, plainText(v), st, target)
			}
			switch {
			case c.HardLineBreak():
				out = appendRun(out, "\n", st, target)
			case c.SoftLineBreak():
				out = appendRun(out, " ", st, target)
			}
		case *gast.String:
			out = appendRun(out, string(c.Value), st, target)
		case *gast.CodeSpan:
			out = appendRun(out, m.codeSpan(c), st|uidoc.CodeSpan, target)
		case *gast.Emphasis:
			s := uidoc.Emphasis
			if c.Level >= 2 {
				s = uidoc.Strong
			}
			out = m.appendInline(out, c, st|s, target)
		case *east.Strikethrough:
			out = m.appendInline(out, c, st|uidoc.Strike, target)
		case *gast.Link:
			out = m.appendInline(out, c, st, uidoc.Link{Destination: plainText(c.Destination)})
		case *gast.Image:
			out = m.appendInline(out, c, st, uidoc.Image{Destination: plainText(c.Destination)})
		case *gast.AutoLink:
			dest := string(c.URL(m.src))
			if c.AutoLinkType == gast.AutoLinkEmail && !strings.HasPrefix(strings.ToLower(dest), urischeme.Mailto) {
				dest = urischeme.Mailto + dest
			}
			out = appendRun(out, string(c.Label(m.src)), st, uidoc.Link{Destination: dest})
		case *gast.RawHTML:
			for i := range c.Segments.Len() {
				seg := c.Segments.At(i)
				out = appendRun(out, string(seg.Value(m.src)), st, target)
			}
		case *east.TaskCheckBox:
		default:
			m.unknown = append(m.unknown, c.Kind().String())
			out = m.appendInline(out, c, st, target)
		}
	}
	return out
}

// codeSpan is a code span's text as written, a line ending in it a
// space.
func (m *mdMapper) codeSpan(n *gast.CodeSpan) string {
	var b []byte
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch c := c.(type) {
		case *gast.Text:
			v := c.Segment.Value(m.src)
			if l := len(v); l > 0 && v[l-1] == '\n' {
				b = append(append(b, v[:l-1]...), ' ')
				continue
			}
			b = append(b, v...)
		case *gast.String:
			b = append(b, c.Value...)
		}
	}
	return string(b)
}

// appendRun appends text in style st standing for target, unless it is
// empty.
func appendRun(out uidoc.Inline, text string, st uidoc.Style, target uidoc.Target) uidoc.Inline {
	if text == "" {
		return out
	}
	return append(out, uidoc.Run{Text: text, Style: st, Target: target})
}

// referenceMax bounds the bytes an entity or numeric reference spans,
// "&CounterClockwiseContourIntegral;" the longest.
const referenceMax = 40

// plainText is Markdown text as it reads: a backslash before
// punctuation dropped, entity and numeric references resolved, and a
// NUL the replacement character, in one pass, so what one resolves is
// not read again.
func plainText(b []byte) string {
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c == '\\' && i+1 < len(b) && util.IsPunct(b[i+1]):
			out = append(out, b[i+1])
			i++
		case c == '&':
			r, n := reference(b[i:])
			if n == 0 {
				out = append(out, c)
				continue
			}
			out = append(out, r...)
			i += n - 1
		case c == 0:
			out = utf8.AppendRune(out, utf8.RuneError)
		default:
			out = append(out, c)
		}
	}
	return string(out)
}

// reference resolves the entity or numeric reference b starts with: its
// text and how many bytes it spans, 0 for none.
func reference(b []byte) ([]byte, int) {
	end := bytes.IndexByte(b[:min(len(b), referenceMax)], ';')
	if end < 2 {
		return nil, 0
	}
	ref := b[:end+1]
	if ref[1] == '#' {
		if r := util.ResolveNumericReferences(ref); !bytes.Equal(r, ref) {
			return r, len(ref)
		}
		return nil, 0
	}
	if e, ok := util.LookUpHTML5EntityByName(string(ref[1:end])); ok {
		return e.Characters, len(ref)
	}
	return nil, 0
}
