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
// the link, so typing after a link does not lengthen it.
func (d Doc) TypingStyle(p Pos) Style {
	p = d.Clamp(p)
	b := d.Block(p.Block)
	before, okBefore := styleOf(b, p.Offset-1)
	after, okAfter := styleOf(b, p.Offset)
	switch {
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

// Replace puts frag in place of the text from start to end. frag's first
// block joins the block start is in, keeping its kind and quotes; its last block
// takes in what followed end; a picture keeps a line of its own. It
// returns the document and the place after frag.
func (d Doc) Replace(start, end Pos, frag Doc) (Doc, Pos) {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	bs := d.all()
	head, _ := cut(bs[start.Block].Spans, start.Offset)
	_, tail := cut(bs[end.Block].Spans, end.Offset)
	fb := frag.all()
	mid := make([]Block, len(fb))
	for i, b := range fb {
		mid[i] = b.with(slices.Clone(b.Spans))
	}
	mid[0] = bs[start.Block].with(slices.Concat(head, mid[0].Spans))
	last := len(mid) - 1
	at := mid[last].Len()
	mid[last].Spans = slices.Concat(mid[last].Spans, tail)
	out := slices.Clip(bs[:start.Block])
	var caret Pos
	for i, b := range mid {
		parts := normal(b)
		if i == last {
			caret = place(parts, at)
			caret.Block += len(out)
		}
		out = append(out, parts...)
	}
	return Doc{blocks: append(out, bs[end.Block+1:]...)}, caret
}

// Delete takes out the text from start to end, returning where it was.
func (d Doc) Delete(start, end Pos) (Doc, Pos) { return d.Replace(start, end, Doc{}) }

// InsertText puts plain text s, in style, in place of the text from
// start to end: each line break in it starts a block of the kind a
// break in the block start is in starts.
func (d Doc) InsertText(start, end Pos, s string, style Style) (Doc, Pos) {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	host := d.Block(start.Block)
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	blocks := make([]Block, len(lines))
	for i, line := range lines {
		blocks[i] = host.with([]Span{{Text: strings.ReplaceAll(line, "\r", ""), Style: style}})
		if i > 0 {
			blocks[i].Kind = host.Kind.next()
		}
	}
	return d.Replace(start, end, New(blocks...))
}

// Break is Enter from start to end: the block breaks there in two, but
// an empty list item or heading becomes a paragraph instead, and an
// empty paragraph in a quote leaves it.
func (d Doc) Break(start, end Pos, style Style) (Doc, Pos) {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	if start == end && d.Block(start.Block).Len() == 0 {
		if out, ok := d.Outdent(start); ok {
			return out, start
		}
	}
	return d.InsertText(start, end, "\n", style)
}

// Slice is the text from start to end as a document of its own, its
// blocks keeping their kinds.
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
		out = append(out, b.with(between(b.Spans, from, to)))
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
		if from >= to {
			continue
		}
		left, rest := cut(b.Spans, from)
		mid, right := cut(rest, to-from)
		styled := make([]Span, len(mid))
		for j, sp := range mid {
			styled[j] = sp
			if sp.Picture.IsZero() {
				styled[j].Style = f(sp.Style)
			}
		}
		bs[i] = normal(Block{Kind: b.Kind, Spans: slices.Concat(left, styled, right)})[0]
	}
	return Doc{blocks: bs}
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
			if !sp.Picture.IsZero() {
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
	all := Bold | Italic | Underline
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
// k; a picture stays a paragraph.
func (d Doc) SetKind(start, end Pos, k Kind) Doc {
	start, end = Order(d.Clamp(start), d.Clamp(end))
	bs := slices.Clone(d.all())
	for i := start.Block; i <= end.Block; i++ {
		if _, ok := bs[i].Picture(); !ok {
			bs[i].Kind = k
		}
	}
	return Doc{blocks: bs}
}

// ToggleKind makes the blocks from start to end blocks of kind k, or
// paragraphs where every one of them is one already.
func (d Doc) ToggleKind(start, end Pos, k Kind) Doc {
	if got, ok := d.KindIn(start, end); ok && got == k {
		return d.SetKind(start, end, Paragraph)
	}
	return d.SetKind(start, end, k)
}

// Join is the blocks of docs, one document after the other.
func Join(docs ...Doc) Doc {
	var out []Block
	for _, d := range docs {
		out = append(out, d.all()...)
	}
	return Doc{blocks: out}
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
	return Doc{blocks: bs[from:to:to]}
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
	return Doc{blocks: bs}
}

// Outdent makes the block at is in a paragraph, or takes one that is one out
// of its quotes, reporting false for one that is in none.
func (d Doc) Outdent(at Pos) (Doc, bool) {
	at = d.Clamp(at)
	switch b := d.Block(at.Block); {
	case b.Kind != Paragraph:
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
