package richtext

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Typed is a document as Markdown just typed in it makes it: the place the
// caret goes, and the style what is typed next takes.
type Typed struct {
	Doc   Doc
	At    Pos
	Style Style
}

// TypedAt is the document with what was typed up to p read as Markdown
// where the last rune typed completes some: a space after what begins a
// heading, a list item, a task or a quote, or the end of a run between
// marks, of a link or of a picture. It is false where it completes none.
func (d Doc) TypedAt(p Pos) (Typed, bool) {
	p = d.Clamp(p)
	b := d.Block(p.Block)
	if p.Offset == 0 || b.Kind.lines() {
		return Typed{}, false
	}
	typed, from := plainBefore(b, p.Offset)
	last, _ := utf8.DecodeLastRuneInString(typed)
	switch {
	case last == ' ' && from == 0:
		return d.typedMarker(p, strings.TrimSuffix(typed, " "))
	case strings.ContainsRune(inlineEnds, last):
		return d.typedRun(p, typed)
	}
	return Typed{}, false
}

// inlineStarts and inlineEnds are the runes a run of Markdown between marks
// begins and ends with.
const (
	inlineStarts = "*_~`[!"
	inlineEnds   = "*_~`)]"
)

// plainBefore is the text of b before rune at that has the style of the
// last of it and no link, and the rune it starts at.
func plainBefore(b Block, at int) (s string, from int) {
	left, _ := cut(b.Spans, at)
	if len(left) == 0 {
		return "", at
	}
	last := left[len(left)-1]
	if last.object() || !last.Style.Link.IsZero() || last.Style.Marks.Has(Monospace) {
		return "", at
	}
	return last.Text, at - utf8.RuneCountInString(last.Text)
}

// foldMark, typed at the start of a paragraph with a space after it, makes it a
// fold.
const foldMark = ">>"

// typedMarker is the block p is in as marker, typed at its start with a
// space after it, makes it.
func (d Doc) typedMarker(p Pos, marker string) (Typed, bool) {
	b := d.Block(p.Block)
	made := b.fresh()
	switch m, isItem := markerAt(marker); {
	case marker == quoteMark:
		made.Quotes++
	case b.Kind == Bullet || b.Kind == Paragraph:
		switch {
		case taskBox.MatchString(marker):
			made = made.as(Task)
			made.Done = marker != emptyBox
		case b.Kind == Paragraph && marker == foldMark:
			made = made.as(Fold)
		case b.Kind == Bullet:
			return Typed{}, false
		case headingLevel(marker) > 0:
			made = made.as(HeadingOf(headingLevel(marker)))
		case isItem:
			made = made.as(m.kind)
			if m.number != 1 {
				made.Start = m.number
			}
		default:
			return Typed{}, false
		}
	default:
		return Typed{}, false
	}
	_, rest := cut(b.Spans, p.Offset)
	return d.typedBlocks(p.Block, Pos{Block: p.Block}, made.with(rest)), true
}

// typedBlocks is d with blocks in place of block i and the caret at at.
func (d Doc) typedBlocks(i int, at Pos, blocks ...Block) Typed {
	bs := d.all()
	out := make([]Block, 0, len(bs)+len(blocks)-1)
	out = append(append(append(out, bs[:i]...), blocks...), bs[i+1:]...)
	return Typed{Doc: d.of(nested(out)), At: at}
}

// typedRun is what stands between marks at the end of typed, the text
// before p, in the style the marks give it.
func (d Doc) typedRun(p Pos, typed string) (Typed, bool) {
	around := d.TypingStyle(p)
	for i := strings.LastIndexAny(typed[:len(typed)-1], inlineStarts); i >= 0; i = strings.LastIndexAny(typed[:i], inlineStarts) {
		before, _ := utf8.DecodeLastRuneInString(typed[:i])
		if i > 0 && (before == rune(typed[i]) || before == '\\' || before == '!' || strings.Count(typed[:i], codeMark)%2 != 0 || typed[i] == '_' && (unicode.IsLetter(before) || unicode.IsDigit(before))) {
			continue
		}
		run := typed[i:]
		start := Pos{Block: p.Block, Offset: p.Offset - utf8.RuneCountInString(run)}
		if typed[i] == '!' {
			if picture, ok := ReadMarkdown(run).Block(0).Picture(); ok {
				doc, at := d.InsertPicture(start, p, picture)
				return Typed{Doc: doc, At: at}, true
			}
			continue
		}
		spans := readInline(run)
		if len(spans) != 1 || spans[0].Style == (Style{}) || strings.TrimSpace(spans[0].Text) == "" {
			continue
		}
		sp := spans[0]
		sp.Style.Marks |= around.Marks
		doc, at := d.Replace(start, p, Doc{blocks: []Block{{Spans: []Span{sp}}}})
		return Typed{Doc: doc, At: at, Style: around}, true
	}
	return d.typedAround(p, typed, around)
}

// codeMark begins and ends a run of code.
const codeMark = "`"

// typedAround gives the mark that ends typed, the text before p, to what
// stands between it and the one that opens it, which text in styles of its
// own keeps them apart from.
func (d Doc) typedAround(p Pos, typed string, around Style) (Typed, bool) {
	c := typed[len(typed)-1]
	n := len(typed) - len(strings.TrimRight(typed, string(c)))
	if strings.IndexByte("*_~", c) < 0 || n > len("**") {
		return Typed{}, false
	}
	mark := markOf(c, n)
	left, _ := cut(d.Block(p.Block).Spans, p.Offset-utf8.RuneCountInString(typed))
	at := p.Offset - utf8.RuneCountInString(typed)
	for _, sp := range slices.Backward(left) {
		at -= utf8.RuneCountInString(sp.Text)
		if sp.object() || !sp.Style.Link.IsZero() || sp.Style.Marks.Has(Monospace) {
			continue
		}
		delim := strings.Repeat(string(c), n)
		i := strings.LastIndex(sp.Text, delim)
		if i < 0 || i > 0 && sp.Text[i-1] == c || strings.HasPrefix(sp.Text[i+n:], " ") {
			continue
		}
		open := Pos{Block: p.Block, Offset: at + utf8.RuneCountInString(sp.Text[:i])}
		out, end := d.Delete(Pos{Block: p.Block, Offset: p.Offset - n}, p)
		inner := Pos{Block: p.Block, Offset: open.Offset + n}
		out = out.restyle(inner, end, func(s Style) Style { s.Marks |= mark; return s })
		out, _ = out.Delete(open, inner)
		return Typed{Doc: out, At: Pos{Block: p.Block, Offset: end.Offset - n}, Style: around}, true
	}
	return Typed{}, false
}

// TypedLine is the document with the paragraph p ends read as Markdown
// where it is a whole block of it, as Enter ends it: the fence of code, a
// rule or the first row of a table. It is false where it is none.
func (d Doc) TypedLine(p Pos) (Typed, bool) {
	p = d.Clamp(p)
	b := d.Block(p.Block)
	if b.Kind != Paragraph || p.Offset != b.Len() {
		return Typed{}, false
	}
	line, from := plainBefore(b, p.Offset)
	if from != 0 {
		return Typed{}, false
	}
	line = strings.TrimSpace(line)
	at := Pos{Block: p.Block}
	if a, ok := alertOf(line); ok {
		out, _ := d.typedBlocks(p.Block, at, b.fresh().with(nil)).Doc.Alerted(at, at, a)
		return Typed{Doc: out, At: Pos{Block: p.Block + 1}}, true
	}
	if strings.EqualFold(line, contentsMark) {
		list := ContentsBlock()
		list.Quotes, list.Depth = b.Quotes, b.Depth
		return d.typedBlocks(p.Block, Pos{Block: p.Block + 1}, list, b.fresh().with(nil)), true
	}
	switch fence := fenceOf(line); {
	case fence != "":
		code := b.fresh().as(Code).with(nil)
		code.Language = strings.TrimSpace(line[len(fence):])
		return d.typedBlocks(p.Block, at, code), true
	case isRule(line):
		rule := RuleBlock()
		rule.Quotes, rule.Depth = b.Quotes, b.Depth
		return d.typedBlocks(p.Block, Pos{Block: p.Block + 1}, rule, b.fresh().with(nil)), true
	case len(line) > 2 && line[0] == '|' && line[len(line)-1] == '|':
		cells := rowCells(line)
		header := make([][]Span, len(cells))
		for i, c := range cells {
			header[i] = readInline(strings.TrimSpace(c))
		}
		table := b.fresh().as(Table)
		table.Columns = make([]Align, len(cells))
		table = table.gridded([][][]Span{header, make([][]Span, len(cells))})
		at.Offset = table.cellStart(1, 0)
		return d.typedBlocks(p.Block, at, table), true
	}
	return Typed{}, false
}
