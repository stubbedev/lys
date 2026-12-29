package richtext

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// cut splits spans before rune at.
func cut(spans []Span, at int) (left, right []Span) {
	for i, sp := range spans {
		n := utf8.RuneCountInString(sp.Text)
		if at >= n {
			at -= n
			continue
		}
		if at == 0 {
			return spans[:i:i], spans[i:]
		}
		b := byteAt(sp.Text, at)
		left = append(slices.Clip(spans[:i]), Span{Text: sp.Text[:b], Style: sp.Style})
		right = append([]Span{{Text: sp.Text[b:], Style: sp.Style}}, spans[i+1:]...)
		return left, right
	}
	return spans, nil
}

// byteAt is the byte offset of rune n of s.
func byteAt(s string, n int) int {
	for i := range s {
		if n == 0 {
			return i
		}
		n--
	}
	return len(s)
}

// between is the runs of spans from rune from to rune to.
func between(spans []Span, from, to int) []Span {
	_, right := cut(spans, from)
	left, _ := cut(right, to-from)
	return left
}

// styleOf is the style of rune at of b, false past its end.
func styleOf(b Block, at int) (Style, bool) {
	if at < 0 {
		return Style{}, false
	}
	for _, sp := range b.Spans {
		n := utf8.RuneCountInString(sp.Text)
		if at < n {
			return sp.Style, true
		}
		at -= n
	}
	return Style{}, false
}

// TypingStyle is the style text typed at p takes: the style of the rune
// before it, else of the rune after it, its link only where p is inside
// the link, so typing after a link does not lengthen it, but for one that is a
// card, whose title it is.
func (d Doc) TypingStyle(p Pos) Style {
	p = d.Clamp(p)
	b := d.Block(p.Block)
	before, okBefore := styleOf(b, p.Offset-1)
	after, okAfter := styleOf(b, p.Offset)
	_, card := b.Card()
	switch {
	case okBefore && card:
		return before
	case okBefore:
		if !okAfter || after.Link != before.Link {
			before.Link = Link{}
		}
		return before
	case okAfter:
		after.Link = Link{}
		return after
	}
	return Style{}
}

// apart reports whether a block takes in no text of a block beside it: one
// of many lines.
func (b Block) apart() bool { return b.Kind.lines() }

// Replace puts frag in place of the text from start to end. frag's first
// block joins the block start is in, keeping its kind and quotes, and its
// last block takes in what followed end, but where one of the two is of
// many lines: a table, code. A block of a kind of its own put in an empty
// paragraph takes its place, and a picture keeps a line of its own. In a
// table text stays in its cell, and in code it is bare. It returns the
// document and the place after frag.
func (d Doc) Replace(start, end Pos, frag Doc) (Doc, Pos) {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	bs := d.all()
	host := bs[start.Block]
	if start.Block < end.Block {
		if host.Kind == Table && start.Offset > 0 {
			rest, _ := d.replaceCells(start.Block, start.Offset, host.Len(), nil)
			out, at := rest.Replace(Pos{Block: start.Block + 1}, end, frag)
			if frag.empty() {
				at = start
			}
			return out, at
		}
		if last := bs[end.Block]; last.Kind == Table && end.Offset < last.Len() {
			rest, _ := d.replaceCells(end.Block, 0, end.Offset, nil)
			return rest.Replace(start, Pos{Block: end.Block - 1, Offset: bs[end.Block-1].Len()}, frag)
		}
	}
	_, tail := cut(bs[end.Block].Spans, end.Offset)
	after := bs[end.Block].with(tail)
	switch {
	case host.Kind == Table && start.Block == end.Block:
		return d.replaceCells(start.Block, start.Offset, end.Offset, flat(frag.all()))
	case host.Kind.verbatim():
		return d.replaceBare(start, end.Block, bare(frag.all()), after)
	case host.Kind == Table:
		host = host.as(Paragraph).with(nil)
	}
	if frag.empty() && start.Block < end.Block && host.Len() == 0 {
		out := append(slices.Clone(bs[:start.Block]), after)
		return d.of(nested(append(out, bs[end.Block+1:]...))), start
	}
	head, _ := cut(host.Spans, start.Offset)
	fb := frag.all()
	mid := make([]Block, 0, len(fb)+2)
	for _, b := range fb {
		b = b.fresh().with(slices.Clone(b.Spans))
		mid = append(mid, b)
	}
	first := &mid[0]
	switch {
	case first.apart() && len(head) > 0:
		mid = slices.Insert(mid, 0, host.with(head))
	case first.apart(), len(head)+len(tail) == 0 && host.Kind == Paragraph && first.Kind != Paragraph:
		first.Quotes += host.Quotes
		first.Depth += host.Depth
	default:
		*first = host.with(slices.Concat(head, first.Spans))
	}
	last := len(mid) - 1
	at := mid[last].Len()
	switch {
	case len(tail) > 0 && after.apart() && start.Block < end.Block:
		mid = append(mid, after)
	case len(tail) > 0 && mid[last].apart():
		mid = append(mid, host.fresh().with(tail))
	default:
		mid[last].Spans = slices.Concat(mid[last].Spans, tail)
	}
	out := slices.Clone(bs[:start.Block])
	var caret Pos
	for i, b := range mid {
		parts := normal(b)
		if i == last {
			caret = place(parts, at)
			caret.Block += len(out)
		}
		out = append(out, parts...)
	}
	return d.of(nested(append(out, bs[end.Block+1:]...))), caret
}

// empty reports whether the document is one empty paragraph.
func (d Doc) empty() bool { return d.Len() == 1 && d.Block(0).Equal(Block{}) }

// bare is the text of blocks without their styles, a line a block, a
// picture by its name.
func bare(blocks []Block) string {
	lines := make([]string, len(blocks))
	for i, b := range blocks {
		var s strings.Builder
		for _, sp := range b.Spans {
			if sp.object() {
				s.WriteString(sp.Picture.name)
				continue
			}
			s.WriteString(sp.Text)
		}
		lines[i] = strings.ReplaceAll(s.String(), string(LineBreak), "\n")
	}
	return strings.Join(lines, "\n")
}

// replaceBare puts text in place of what follows start in its block of
// bare text and the blocks through last, and after's text after it.
func (d Doc) replaceBare(start Pos, last int, text string, after Block) (Doc, Pos) {
	bs := d.all()
	host := bs[start.Block]
	head, _ := cut(host.Spans, start.Offset)
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "")
	out := append(slices.Clone(bs[:start.Block]), host.with(verbatim(slices.Concat(head, []Span{{Text: text}, {Text: bare([]Block{after})}}))))
	return d.of(nested(append(out, bs[last+1:]...))), Pos{Block: start.Block, Offset: start.Offset + utf8.RuneCountInString(text)}
}

// Delete takes out the text from start to end, returning where it was.
func (d Doc) Delete(start, end Pos) (Doc, Pos) { return d.Replace(start, end, Doc{}) }

// InsertText puts plain text s, in style, in place of the text from
// start to end: each newline in it starts a block of the kind a break in
// the block start is in starts, but in code, where it breaks the line, and
// in a table, where it is a space.
func (d Doc) InsertText(start, end Pos, s string, style Style) (Doc, Pos) {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	host := d.Block(start.Block)
	if host.Kind.lines() {
		return d.Replace(start, end, Doc{blocks: []Block{{Kind: Code, Spans: []Span{{Text: strings.ReplaceAll(s, "\r\n", "\n"), Style: style}}}}})
	}
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	blocks := make([]Block, len(lines))
	for i, line := range lines {
		blocks[i] = Block{Kind: Paragraph, Spans: joined(nil, Span{Text: strings.ReplaceAll(line, "\r", ""), Style: style})}
		if i > 0 {
			blocks[i].Kind, blocks[i].Quotes, blocks[i].Depth = host.Kind.next(), host.Quotes, host.Depth
		}
	}
	return d.Replace(start, end, Doc{blocks: blocks})
}

// Break is Enter from start to end: the block breaks there in two, but
// an empty list item moves out of its list, an empty heading becomes a
// paragraph and an empty paragraph in a quote leaves it. Before a heading's
// text it puts a line above, in code it breaks the line, keeping its
// indent, and leaves the code from an empty last line.
func (d Doc) Break(start, end Pos, style Style) (Doc, Pos) {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	b := d.Block(start.Block)
	if start != end {
		return d.InsertText(start, end, "\n", style)
	}
	switch {
	case b.Kind.verbatim():
		return d.breakCode(start)
	case b.Kind == Table:
		return d, start
	case b.Len() == 0:
		if out, ok := d.Outdent(start); ok {
			return out, start
		}
	case b.Kind == Fold:
		return d.breakFold(start)
	case start.Offset == 0 && b.Kind.Level() > 0:
		above := Block{Quotes: b.Quotes, Depth: b.Depth}
		return d.of(nested(slices.Insert(slices.Clone(d.all()), start.Block, above))), Pos{Block: start.Block + 1}
	}
	return d.InsertText(start, end, "\n", style)
}

// breakFold is Enter at p in the line of a fold: what follows p is the first of
// what stands in it, or a fold after it where it is closed.
func (d Doc) breakFold(p Pos) (Doc, Pos) {
	b := d.Block(p.Block)
	left, right := cut(b.Spans, p.Offset)
	bs := slices.Clone(d.all())
	bs[p.Block] = b.with(left)
	if !b.Open {
		after := d.Whole(Blocks{From: p.Block, To: p.Block + 1}).To
		return d.of(nested(slices.Insert(bs, after, Block{Kind: Fold, Quotes: b.Quotes, Depth: b.Depth, Open: true, Spans: right}))), Pos{Block: after}
	}
	return d.of(nested(slices.Insert(bs, p.Block+1, Block{Quotes: b.Quotes, Depth: b.Depth + 1, Spans: right}))), Pos{Block: p.Block + 1}
}

// breakCode is Enter at p in code.
func (d Doc) breakCode(p Pos) (Doc, Pos) {
	b := d.Block(p.Block)
	text := []rune(b.Text())
	if n := len(text); p.Offset == n && n > 0 && text[n-1] == '\n' {
		bs := slices.Clone(d.all())
		bs[p.Block] = b.with(verbatim([]Span{{Text: string(text[:n-1])}}))
		return d.of(bs).Below(p.Block)
	}
	from := p.Offset
	for from > 0 && text[from-1] != '\n' {
		from--
	}
	to := from
	for to < p.Offset && (text[to] == ' ' || text[to] == '\t') {
		to++
	}
	return d.InsertText(p, p, "\n"+string(text[from:to]), Style{})
}

// Below puts an empty paragraph under block i, in the same quotes and list
// items, returning its place.
func (d Doc) Below(i int) (Doc, Pos) {
	b := d.Block(i)
	below := Block{Quotes: b.Quotes, Depth: b.Depth}
	return d.of(nested(slices.Insert(slices.Clone(d.all()), i+1, below))), Pos{Block: i + 1}
}

// Slice is the text from start to end as a document of its own, its
// blocks keeping their kinds, the least deep of them outermost; part of a
// table is its text.
func (d Doc) Slice(start, end Pos) Doc {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	out := make([]Block, 0, end.Block-start.Block+1)
	for i := start.Block; i <= end.Block; i++ {
		b := d.Block(i)
		from, to := 0, b.Len()
		if i == start.Block {
			from = start.Offset
		}
		if i == end.Block {
			to = end.Offset
		}
		b = b.fresh()
		if b.Kind == Table && (from > 0 || to < b.Len()) {
			b = b.as(Paragraph).with(flat([]Block{b.with(between(b.Spans, from, to))}))
		} else {
			b = b.with(between(b.Spans, from, to))
		}
		out = append(out, b)
	}
	least := slices.MinFunc(out, func(a, b Block) int { return a.Depth - b.Depth }).Depth
	for i := range out {
		out[i].Depth -= least
	}
	return New(out...)
}

// restyle is d with f applied to the style of every rune of text from
// start to end.
func (d Doc) restyle(start, end Pos, f func(Style) Style) Doc {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	bs := slices.Clone(d.all())
	for i := start.Block; i <= end.Block; i++ {
		b := bs[i]
		from, to := 0, b.Len()
		if i == start.Block {
			from = start.Offset
		}
		if i == end.Block {
			to = end.Offset
		}
		if from >= to || b.Kind.verbatim() {
			continue
		}
		left, rest := cut(b.Spans, from)
		mid, right := cut(rest, to-from)
		styled := make([]Span, len(mid))
		for j, sp := range mid {
			styled[j] = sp
			if !sp.object() {
				styled[j].Style = f(sp.Style)
			}
		}
		bs[i] = normal(b.with(slices.Concat(left, styled, right)))[0]
	}
	return d.of(bs)
}

// runes calls f with the style of every run of text from start to end,
// until f returns false; it reports whether it saw any.
func (d Doc) runes(start, end Pos, f func(Style) bool) bool {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	seen := false
	for i := start.Block; i <= end.Block; i++ {
		b := d.Block(i)
		from, to := 0, b.Len()
		if i == start.Block {
			from = start.Offset
		}
		if i == end.Block {
			to = end.Offset
		}
		for _, sp := range between(b.Spans, from, to) {
			if sp.object() || b.Kind.verbatim() {
				continue
			}
			seen = true
			if !f(sp.Style) {
				return true
			}
		}
	}
	return seen
}

// MarksIn are the marks every rune from start to end holds, none where
// the range holds no rune.
func (d Doc) MarksIn(start, end Pos) Marks {
	all := allMarks
	if !d.runes(start, end, func(s Style) bool { all &= s.Marks; return all != 0 }) {
		return 0
	}
	return all
}

// ToggleMarks sets m on the runes from start to end, or takes it off
// where every one of them holds it already.
func (d Doc) ToggleMarks(start, end Pos, m Marks) Doc {
	if d.MarksIn(start, end).Has(m) {
		return d.restyle(start, end, func(s Style) Style { s.Marks &^= m; return s })
	}
	return d.restyle(start, end, func(s Style) Style { s.Marks |= m; return s })
}

// SetLink links the runes from start to end to l, or unlinks them for
// the zero Link.
func (d Doc) SetLink(start, end Pos, l Link) Doc {
	return d.restyle(start, end, func(s Style) Style { s.Link = l; return s })
}

// LinkAt is the link the rune after p, else the rune before it, is in,
// and where that link's text starts and ends; false for none.
func (d Doc) LinkAt(p Pos) (Link, Pos, Pos, bool) {
	p = d.Clamp(p)
	b := d.Block(p.Block)
	for _, at := range [...]int{p.Offset, p.Offset - 1} {
		s, ok := styleOf(b, at)
		if !ok || s.Link.IsZero() {
			continue
		}
		from, to := at, at+1
		for from > 0 {
			if prev, _ := styleOf(b, from-1); prev.Link != s.Link {
				break
			}
			from--
		}
		for {
			if next, ok := styleOf(b, to); !ok || next.Link != s.Link {
				break
			}
			to++
		}
		return s.Link, Pos{Block: p.Block, Offset: from}, Pos{Block: p.Block, Offset: to}, true
	}
	return Link{}, Pos{}, Pos{}, false
}

// KindIn is the kind of every block from start to end, false when they
// differ.
func (d Doc) KindIn(start, end Pos) (Kind, bool) {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	k := d.Block(start.Block).Kind
	for i := start.Block + 1; i <= end.Block; i++ {
		if d.Block(i).Kind != k {
			return 0, false
		}
	}
	return k, true
}

// SetKind makes every block of text from start to end a block of kind
// k; a picture stays a paragraph. Blocks made code are one block of code,
// a line each, and code made anything else is a block a line.
func (d Doc) SetKind(start, end Pos, k Kind) Doc {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	bs := d.all()
	chosen := bs[start.Block : end.Block+1]
	out := slices.Clone(bs[:start.Block])
	if k.verbatim() {
		first := chosen[0]
		out = append(out, first.as(k).with(verbatim([]Span{{Text: bare(chosen)}})))
	} else {
		for _, b := range chosen {
			if _, ok := b.Picture(); ok || b.Thing() != NoThing {
				out = append(out, b)
				continue
			}
			out = append(out, b.unlined(k)...)
		}
	}
	return d.of(nested(append(out, bs[end.Block+1:]...)))
}

// unlined is b as blocks of kind k: one, or one a line of a block of many.
func (b Block) unlined(k Kind) []Block {
	if !b.Kind.lines() || b.Kind == k {
		return []Block{b.as(k)}
	}
	var out []Block
	if b.Kind == Table {
		for _, row := range b.grid() {
			cells := make([]Block, len(row))
			for i, spans := range row {
				cells[i] = Block{Spans: spans}
			}
			out = append(out, b.fresh().as(k).with(flat(cells)))
		}
		return out
	}
	for line := range strings.SplitSeq(b.Text(), "\n") {
		out = append(out, b.fresh().as(k).with(joined(nil, Span{Text: line})))
	}
	return out
}

// ToggleKind makes the blocks from start to end blocks of kind k, or
// paragraphs where every one of them is one already.
func (d Doc) ToggleKind(start, end Pos, k Kind) Doc {
	if got, ok := d.KindIn(start, end); ok && got == k {
		return d.SetKind(start, end, Paragraph)
	}
	return d.SetKind(start, end, k)
}

// SetLanguage names what the Code block i is written in.
func (d Doc) SetLanguage(i int, language string) Doc {
	bs := slices.Clone(d.all())
	if bs[i].Kind == Code {
		bs[i].Language = strings.TrimSpace(onOneLine(language))
	}
	return d.of(bs)
}

// ToggleDone marks the Task block i done, or takes the mark off.
func (d Doc) ToggleDone(i int) Doc {
	bs := slices.Clone(d.all())
	if bs[i].Kind == Task {
		bs[i].Done = !bs[i].Done
	}
	return d.of(bs)
}

// Join is the blocks of docs, one document after the other.
func Join(docs ...Doc) Doc {
	var out []Block
	for _, d := range docs {
		out = append(out, d.all()...)
	}
	return Doc{blocks: nested(out)}
}

// Quoted is the document in one quote more.
func (d Doc) Quoted() Doc {
	bs := slices.Clone(d.all())
	for i := range bs {
		bs[i].Quotes++
	}
	return Doc{blocks: bs}
}

// Trimmed is the document without the empty lines it begins and ends with.
func (d Doc) Trimmed() Doc {
	bs := d.all()
	filled := func(b Block) bool { return strings.TrimSpace(b.Text()) != "" }
	from := slices.IndexFunc(bs, filled)
	if from < 0 {
		return Doc{}
	}
	to := len(bs)
	for !filled(bs[to-1]) {
		to--
	}
	return Doc{blocks: nested(slices.Clone(bs[from:to]))}
}

// Alerted puts the blocks from start to end into a quote that is the note a says,
// or has the one they are in say so. It returns how many blocks more there are
// before them.
func (d Doc) Alerted(start, end Pos, a Thing) (Doc, int) {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	bs := slices.Clone(d.all())
	if at, ok := d.AlertOver(start.Block); ok {
		bs[at] = bs[at].fresh().with(a.block().Spans)
		return d.of(bs), 0
	}
	for i := start.Block; i <= end.Block; i++ {
		bs[i].Quotes = max(bs[i].Quotes, 1)
	}
	head := AlertBlock(a)
	head.Quotes = bs[start.Block].Quotes
	return d.of(nested(slices.Insert(bs, start.Block, head))), 1
}

// AlertOver is the head of the callout that block i is in, false for one in
// none.
func (d Doc) AlertOver(i int) (int, bool) {
	bs := d.all()
	for at := i; at >= 0 && bs[at].Quotes > 0 && bs[at].Quotes == bs[i].Quotes; at-- {
		if bs[at].Kind == Callout {
			return at, true
		}
	}
	return 0, false
}

// QuotedIn reports whether every block from start to end lies in a quote.
func (d Doc) QuotedIn(start, end Pos) bool {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	return !slices.ContainsFunc(d.all()[start.Block:end.Block+1], func(b Block) bool { return b.Quotes == 0 })
}

// ToggleQuote quotes the blocks from start to end that lie in no quote, or
// takes them all out of theirs where every one lies in one.
func (d Doc) ToggleQuote(start, end Pos) Doc {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	quoted := d.QuotedIn(start, end)
	bs := slices.Clone(d.all())
	for i := start.Block; i <= end.Block; i++ {
		if quoted {
			bs[i].Quotes = 0
		} else {
			bs[i].Quotes = max(bs[i].Quotes, 1)
		}
	}
	if quoted {
		bs = slices.DeleteFunc(bs, func(b Block) bool { return b.Kind == Callout && b.Quotes == 0 })
	}
	return d.of(nested(bs))
}

// Indent moves the blocks from start to end one list item deeper, with what
// stands in them, reporting false where the block before makes no room.
func (d Doc) Indent(start, end Pos) (Doc, bool) { return d.shift(start, end, 1) }

// Unindent moves the blocks from start to end one list item out, with what
// stands in them, reporting false where they stand in none.
func (d Doc) Unindent(start, end Pos) (Doc, bool) { return d.shift(start, end, -1) }

func (d Doc) shift(start, end Pos, by int) (Doc, bool) {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	bs := slices.Clone(d.all())
	r := d.Whole(Blocks{From: start.Block, To: end.Block + 1})
	for i := r.From; i < r.To; i++ {
		bs[i].Depth = max(bs[i].Depth+by, 0)
	}
	out := d.of(nested(bs))
	return out, !out.Equal(d)
}

// Outdent moves the block at is in one list item out, or makes one in none
// a paragraph, or takes one that is one out of its quotes, reporting false
// for one that is in none and for a table that holds text.
func (d Doc) Outdent(at Pos) (Doc, bool) {
	at = d.Clamp(at)
	switch b := d.Block(at.Block); {
	case b.Kind == Table && strings.Trim(b.Text(), cellEnds) != "":
		return d, false
	case b.Kind == Table:
		out, _, _ := d.withoutTable(at)
		return out, true
	case b.Depth > 0:
		return d.Unindent(at, at)
	case b.Kind != Paragraph && b.Thing() == NoThing:
		return d.SetKind(at, at, Paragraph), true
	case b.Quotes > 0:
		return d.ToggleQuote(at, at), true
	}
	return d, false
}

// ReplaceLast puts plain text new in place of the last occurrence of
// old in Text, reporting whether old occurs.
func (d Doc) ReplaceLast(old, new string) (Doc, bool) {
	text := d.Text()
	at := strings.LastIndex(text, old)
	if old == "" || at < 0 {
		return d, false
	}
	from := utf8.RuneCountInString(text[:at])
	out, _ := d.InsertText(d.PosAt(from), d.PosAt(from+utf8.RuneCountInString(old)), new, Style{})
	return out, true
}

// RenameLink is the document with text in place of the address of every link
// to l that shows it, and the place p is then at.
func (d Doc) RenameLink(l Link, text string, p Pos) (Doc, Pos) {
	p = d.Clamp(p)
	bs := slices.Clone(d.all())
	shown := l.Shown()
	grown := utf8.RuneCountInString(text) - utf8.RuneCountInString(shown)
	for i, b := range bs {
		if b.Kind.verbatim() {
			continue
		}
		at, moved := 0, p.Offset
		for j, sp := range b.Spans {
			at += utf8.RuneCountInString(sp.Text)
			if sp.Style.Link != l || sp.Text != shown {
				continue
			}
			if &bs[i].Spans[0] == &b.Spans[0] {
				bs[i] = b.with(slices.Clone(b.Spans))
			}
			bs[i].Spans[j].Text = text
			if i == p.Block && p.Offset >= at {
				moved += grown
			}
		}
		if i == p.Block {
			p.Offset = moved
		}
	}
	out := d.of(bs)
	return out, out.Clamp(p)
}
