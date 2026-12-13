package iwa

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// The objects text is kept in: a storage of text, a reference to one,
// and the character and paragraph styles its runs and paragraphs take.
const (
	typeText           = 2001
	typeCharacterStyle = 2021
	typeParagraphStyle = 2022
	typeTextRef        = 6218
)

// maxStyleDepth bounds how far a style's parents are followed.
const maxStyleDepth = 32

// charProps are what a style says of characters, nil where it says
// nothing and its parent's hold.
type charProps struct {
	bold, italic, underline, strike *bool
	size                            *float32
	font                            *string
	color                           *Color
}

// over is p with what q says laid over it.
func (p charProps) over(q charProps) charProps {
	if q.bold != nil {
		p.bold = q.bold
	}
	if q.italic != nil {
		p.italic = q.italic
	}
	if q.underline != nil {
		p.underline = q.underline
	}
	if q.strike != nil {
		p.strike = q.strike
	}
	if q.size != nil {
		p.size = q.size
	}
	if q.font != nil {
		p.font = q.font
	}
	if q.color != nil {
		p.color = q.color
	}
	return p
}

// style is the character style p says.
func (p charProps) style() CharStyle {
	var s CharStyle
	set := func(dst *bool, v *bool) {
		if v != nil {
			*dst = *v
		}
	}
	set(&s.Bold, p.bold)
	set(&s.Italic, p.italic)
	set(&s.Underline, p.underline)
	set(&s.Strike, p.strike)
	if p.size != nil {
		s.Size = *p.size
	}
	if p.font != nil {
		s.Font = *p.font
	}
	s.Color = p.color
	return s
}

// paraProps are what a paragraph style says of its layout, nil where it
// says nothing.
type paraProps struct {
	align                                                         *Align
	spaceBefore, spaceAfter, firstIndent, leftIndent, rightIndent *float32
}

func (p paraProps) over(q paraProps) paraProps {
	if q.align != nil {
		p.align = q.align
	}
	for _, f := range []struct{ dst, src **float32 }{
		{&p.spaceBefore, &q.spaceBefore},
		{&p.spaceAfter, &q.spaceAfter},
		{&p.firstIndent, &q.firstIndent},
		{&p.leftIndent, &q.leftIndent},
		{&p.rightIndent, &q.rightIndent},
	} {
		if *f.src != nil {
			*f.dst = *f.src
		}
	}
	return p
}

func (p paraProps) style() ParagraphStyle {
	var s ParagraphStyle
	if p.align != nil {
		s.Align = *p.align
	}
	for _, f := range []struct {
		dst *float32
		src *float32
	}{{&s.SpaceBefore, p.spaceBefore}, {&s.SpaceAfter, p.spaceAfter}, {&s.FirstIndent, p.firstIndent}, {&s.LeftIndent, p.leftIndent}, {&s.RightIndent, p.rightIndent}} {
		if f.src != nil {
			*f.dst = *f.src
		}
	}
	return s
}

// resolvedStyle is a style with its parents' laid under it.
type resolvedStyle struct {
	char charProps
	para paraProps
}

// style is the character or paragraph style id, of type typ, with its
// parents': its own properties (field 11, a paragraph's layout field
// 12) over those of the parent its style information (field 1) names
// (field 3). One that is not there, or not of the type, says nothing.
func (d *docReading) style(id uint64, typ uint32) resolvedStyle {
	if s, ok := d.styles[id]; ok {
		return s
	}
	m, ok := d.s.object(id)
	if !ok || m.Type != typ || d.depth >= maxStyleDepth {
		return resolvedStyle{}
	}
	d.styles[id] = resolvedStyle{}
	d.depth++
	var out resolvedStyle
	if info, ok := d.sub(Msg(m.Data), 1); ok {
		if parent, ok := d.ref(info, 3); ok {
			out = d.style(parent, typ)
		}
	}
	d.depth--
	if props, ok := d.sub(Msg(m.Data), 11); ok {
		out.char = out.char.over(d.charProps(props))
	}
	if props, ok := d.sub(Msg(m.Data), 12); ok && typ == typeParagraphStyle {
		out.para = out.para.over(d.paraProps(props))
	}
	d.styles[id] = out
	return out
}

// charProps reads character properties: bold (1), italic (2), size
// (3), font (5), colour (7), underline (11) and strikethrough (12).
func (d *docReading) charProps(m Msg) charProps {
	var p charProps
	for n, dst := range map[int]**bool{1: &p.bold, 2: &p.italic, 11: &p.underline, 12: &p.strike} {
		if v, ok := d.boolean(m, n); ok {
			*dst = &v
		}
	}
	if v, ok := d.float(m, 3); ok && v > 0 {
		p.size = &v
	}
	if v, ok := d.str(m, 5); ok && v != "" {
		p.font = &v
	}
	if c, ok := d.color(m, 7); ok {
		p.color = &c
	}
	return p
}

// color is the colour field n holds: its red, green and blue (fields
// 3, 4 and 5).
func (d *docReading) color(m Msg, n int) (Color, bool) {
	c, ok := d.sub(m, n)
	if !ok {
		return Color{}, false
	}
	r, rok := d.float(c, 3)
	g, gok := d.float(c, 4)
	b, bok := d.float(c, 5)
	if !rok || !gok || !bok {
		return Color{}, false
	}
	return Color{R: clamp01(r), G: clamp01(g), B: clamp01(b)}, true
}

func clamp01(v float32) float32 { return min(max(v, 0), 1) }

// paraProps reads paragraph properties: alignment (1), first line
// indent (7), left indent (11), right indent (19), space after (20) and
// before (21).
func (d *docReading) paraProps(m Msg) paraProps {
	var p paraProps
	if v, ok := d.uint(m, 1); ok && v <= uint64(AlignNatural) {
		a := Align(v)
		p.align = &a
	}
	for n, dst := range map[int]**float32{7: &p.firstIndent, 11: &p.leftIndent, 19: &p.rightIndent, 20: &p.spaceAfter, 21: &p.spaceBefore} {
		if v, ok := d.float(m, n); ok {
			*dst = &v
		}
	}
	return p
}

// styleRun is where a style begins in a text, by character, and the
// style.
type styleRun struct {
	at    int
	style resolvedStyle
}

// runsOf are the entries of the attribute table field n of a text
// holds, each a character (field 1) and a style (field 2, of type typ;
// none for the default) from it on, in order.
func (d *docReading) runsOf(m Msg, n int, typ uint32) []styleRun {
	table, ok := d.sub(m, n)
	if !ok {
		return nil
	}
	var out []styleRun
	for _, e := range d.subs(table, 1) {
		at, ok := d.uint(e, 1)
		if !ok || at > 1<<31 {
			continue
		}
		var st resolvedStyle
		if id, ok := d.ref(e, 2); ok {
			st = d.style(id, typ)
		}
		out = append(out, styleRun{at: int(at), style: st})
	}
	return out
}

// styleAt is the style of runs in force at character i, moving at on
// to the run it is in.
func styleAt(runs []styleRun, at *int, i int) resolvedStyle {
	for *at+1 < len(runs) && runs[*at+1].at <= i {
		*at++
	}
	if len(runs) == 0 || runs[*at].at > i {
		return resolvedStyle{}
	}
	return runs[*at].style
}

// The object a list style is kept in.
const typeListStyle = 2023

// listStyle is what a list style says of each level's label: its kind
// (none, a picture's bullet, a text bullet, a number), its bullet text
// and its number format.
type listStyle struct {
	id      uint64
	kinds   []uint64
	bullets []string
	numbers []uint64
}

// The kinds of a list level's label.
const (
	labelNone = iota
	labelPicture
	labelBullet
	labelNumber
)

// listRun is where a list level and style begin in a text.
type listRun struct {
	at    int
	level int
	style *listStyle
}

// listsOf are the list levels (field 6, each a character and a level)
// and list styles (field 7, each a character and a style) of a text,
// merged in order of where they begin.
func (d *docReading) listsOf(m Msg) []listRun {
	var levels, styles []listRun
	if t, ok := d.sub(m, 6); ok {
		for _, e := range d.subs(t, 1) {
			at, ok := d.uint(e, 1)
			lv, _ := d.uint(e, 2)
			if ok && at <= 1<<31 && lv < 16 {
				levels = append(levels, listRun{at: int(at), level: int(lv)})
			}
		}
	}
	if t, ok := d.sub(m, 7); ok {
		for _, e := range d.subs(t, 1) {
			at, ok := d.uint(e, 1)
			if !ok || at > 1<<31 {
				continue
			}
			var st *listStyle
			if id, ok := d.ref(e, 2); ok {
				st = d.listStyle(id)
			}
			styles = append(styles, listRun{at: int(at), style: st})
		}
	}
	var out []listRun
	li, si := 0, 0
	cur := listRun{}
	for li < len(levels) || si < len(styles) {
		at := math.MaxInt
		if li < len(levels) {
			at = levels[li].at
		}
		if si < len(styles) && styles[si].at < at {
			at = styles[si].at
		}
		for li < len(levels) && levels[li].at == at {
			cur.level = levels[li].level
			li++
		}
		for si < len(styles) && styles[si].at == at {
			cur.style = styles[si].style
			si++
		}
		cur.at = at
		out = append(out, cur)
	}
	return out
}

// listStyle is the list style id: its levels' label kinds (field 11),
// bullets (16) and number formats (15).
func (d *docReading) listStyle(id uint64) *listStyle {
	m, ok := d.s.object(id)
	if !ok || m.Type != typeListStyle {
		return nil
	}
	st := &listStyle{id: id, kinds: d.uints(Msg(m.Data), 11), numbers: d.uints(Msg(m.Data), 15)}
	for _, f := range d.fields(Msg(m.Data), 16) {
		if f.Wire == Bytes {
			st.bullets = append(st.bullets, string(f.Data))
		}
	}
	return st
}

// uints are the values of the repeated field n, packed or not.
func (r *reading) uints(m Msg, n int) []uint64 {
	var out []uint64
	for _, f := range r.fields(m, n) {
		switch f.Wire {
		case Varint:
			out = append(out, f.Value)
		case Bytes:
			for b := f.Data; len(b) > 0; {
				v, k := binary.Uvarint(b)
				if k <= 0 {
					r.err = fmt.Errorf("%w: a packed field %d cut short", ErrInvalid, n)
					return nil
				}
				out, b = append(out, v), b[k:]
			}
		}
	}
	return out
}

// listAt is the list level and style in force at character i.
func listAt(runs []listRun, at *int, i int) listRun {
	for *at+1 < len(runs) && runs[*at+1].at <= i {
		*at++
	}
	if len(runs) == 0 || runs[*at].at > i {
		return listRun{}
	}
	return runs[*at]
}

// listCounters count the paragraphs numbered at each level of each
// list style.
type listCounters map[uint64][]int

// label is the level and label of a paragraph of the list l: its
// level's bullet, or its number in its format, counted on from the
// last paragraph at that level and restarting the levels under it;
// none for a paragraph in no list, or at a level that labels nothing.
func (c listCounters) label(l listRun) (int, string) {
	st := l.style
	if st == nil || l.level >= len(st.kinds) {
		return 0, ""
	}
	counts := c[st.id]
	if len(counts) <= l.level {
		counts = append(counts, make([]int, l.level+1-len(counts))...)
	}
	counts[l.level]++
	for k := l.level + 1; k < len(counts); k++ {
		counts[k] = 0
	}
	c[st.id] = counts
	switch st.kinds[l.level] {
	case labelPicture:
		return l.level + 1, "•"
	case labelBullet:
		if l.level < len(st.bullets) {
			return l.level + 1, st.bullets[l.level]
		}
		return l.level + 1, "•"
	case labelNumber:
		format := uint64(0)
		if l.level < len(st.numbers) {
			format = st.numbers[l.level]
		}
		return l.level + 1, numberLabel(counts[l.level], format)
	}
	return l.level + 1, ""
}

// numberLabel is n in the number format: its kind (its third: arabic,
// upper and lower roman, upper and lower letters) and the marks around
// it (the rest: "1.", "(1)", "1)").
func numberLabel(n int, format uint64) string {
	var s string
	switch format / 3 {
	case 1:
		s = roman(n)
	case 2:
		s = strings.ToLower(roman(n))
	case 3:
		s = letters(n)
	case 4:
		s = strings.ToLower(letters(n))
	default:
		s = strconv.Itoa(n)
	}
	switch format % 3 {
	case 1:
		return "(" + s + ")"
	case 2:
		return s + ")"
	}
	return s + "."
}

// roman is n in roman numerals, arabic past 3999.
func roman(n int) string {
	if n <= 0 || n > 3999 {
		return strconv.Itoa(n)
	}
	var b strings.Builder
	for _, p := range []struct {
		v int
		s string
	}{{1000, "M"}, {900, "CM"}, {500, "D"}, {400, "CD"}, {100, "C"}, {90, "XC"}, {50, "L"}, {40, "XL"}, {10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}} {
		for n >= p.v {
			b.WriteString(p.s)
			n -= p.v
		}
	}
	return b.String()
}

// letters is n as letters: A to Z, then AA.
func letters(n int) string {
	if n <= 0 {
		return strconv.Itoa(n)
	}
	var out []byte
	for n > 0 {
		n--
		out = append([]byte{byte('A' + n%26)}, out...)
		n /= 26
	}
	return string(out)
}

// text is the paragraphs of the text storage id (a reference to one
// followed): its text (field 3), each paragraph in the paragraph style
// its table (field 5) gives from where it begins, its characters in
// the paragraph style's character properties under those of the
// character style their table (field 8) gives. A newline ends a
// paragraph, a carriage return breaks a line, and a page or section
// break ends a paragraph; other control characters and attachments'
// marks are not shown.
func (d *docReading) text(id uint64) []Paragraph {
	for range maxStyleDepth {
		m, ok := d.s.object(id)
		if !ok {
			return nil
		}
		switch m.Type {
		case typeTextRef:
			if id, ok = d.ref(Msg(m.Data), 1); !ok {
				return nil
			}
			continue
		case typeText:
			return d.storage(Msg(m.Data))
		}
		return nil
	}
	return nil
}

func (d *docReading) storage(m Msg) []Paragraph {
	text, _ := d.str(m, 3)
	paras := d.runsOf(m, 5, typeParagraphStyle)
	chars := d.runsOf(m, 8, typeCharacterStyle)
	lists := d.listsOf(m)
	lAt := 0
	counters := listCounters{}
	var out []Paragraph
	var cur Paragraph
	var run strings.Builder
	var runStyle CharStyle
	pAt, cAt := 0, 0
	open := false
	flushRun := func() {
		if run.Len() > 0 {
			cur.Runs = append(cur.Runs, Run{Text: run.String(), Style: runStyle})
			run.Reset()
		}
	}
	endPara := func() {
		flushRun()
		out = append(out, cur)
		cur, open = Paragraph{}, false
	}
	i := 0
	for _, r := range text {
		ps := styleAt(paras, &pAt, i)
		if !open {
			cur.Style, open = ps.para.style(), true
			cur.Level, cur.Label = counters.label(listAt(lists, &lAt, i))
		}
		switch r {
		case '\n', 4, 5, 12, 0x2029:
			endPara()
		default:
			if (r < 0x20 && r != '\t' && r != '\r') || r == 0xfffc {
				break
			}
			if r == '\r' || r == 0x2028 {
				r = '\n'
			}
			cs := ps.char.over(styleAt(chars, &cAt, i).char).style()
			if cs != runStyle {
				flushRun()
				runStyle = cs
			}
			run.WriteRune(r)
		}
		i++
	}
	if open && (run.Len() > 0 || len(cur.Runs) > 0) {
		endPara()
	}
	return out
}
