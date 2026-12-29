package richtext

import (
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/stubbedev/lys/lib/urischeme"
)

// Markdown is the document as Markdown. A block as it was read stands as
// it was written, with the lines around it; one an edit made or changed is
// written so that it reads back as it is. Empty paragraphs are the blank
// lines between blocks.
func (d Doc) Markdown() string {
	f := file{tail: "\n", newline: "\n"}
	if d.file != nil {
		f = *d.file
	}
	w := writer{newline: f.newline}
	blocks := d.all()
	for i, b := range blocks {
		w.bare = b.Kind.Item() && b.Len() == 0 && (i+1 >= len(blocks) || !blocks[i+1].onItsMarker(b))
		w.block(b)
	}
	if d.file == nil && w.prev == nil {
		return ""
	}
	if closes := w.closing(0, 0); len(closes) > 0 || f.closed > 0 {
		if !w.kept || f.closed != len(closes) {
			f.tail = f.newline + strings.Join(closes, "")
		}
	} else if w.prev != nil && !w.kept && f.tail != "" && !strings.HasPrefix(f.tail, f.newline) {
		f.tail = f.newline
	}
	return w.out.String() + f.tail
}

// writer writes blocks one after the other.
type writer struct {
	out     strings.Builder
	newline string
	// prev is the block written last, nil for none; kept reports that it
	// stands as it was written.
	prev *Block
	kept bool
	// bare reports that the block being written is an item with nothing on
	// its line.
	bare bool
	// blanks are the empty paragraphs since prev.
	blanks int
	// columns are where the text of the items the last block stands in, and
	// its own, starts; numbers are the numbers of the lists there.
	columns []int
	numbers numbering
	// folds are the folds the last block stands in and is.
	folds []openFold
}

// openFold is a fold that has yet to end: what its lines stand in, and how deep
// it is itself.
type openFold struct {
	prefix        string
	quotes, depth int
}

// closing ends the folds that a block in quotes quotes and depth items, the
// next one, is not in: what their ends are written as, the innermost first.
func (w *writer) closing(quotes, depth int) []string {
	var out []string
	for n := len(w.folds); n > 0; n = len(w.folds) {
		f := w.folds[n-1]
		if f.quotes == quotes && f.depth < depth {
			break
		}
		out = append(out, strings.TrimRight(f.prefix, " ")+w.newline+f.prefix+foldEnd+w.newline)
		w.folds = w.folds[:n-1]
	}
	return out
}

// blank is an empty line between the last block and b.
func (w *writer) blank(b Block) string {
	return strings.Repeat(quoteMark, w.shared(b)) + w.newline
}

// shared is how many quotes the last block and b both stand in: none before a
// callout, which begins a quote anew.
func (w *writer) shared(b Block) int {
	if b.Kind == Callout {
		return 0
	}
	return min(b.Quotes, w.prev.Quotes)
}

// parts reports whether before, which stood before b and has a blank line, sets
// it apart from the last block and leaves both in the quotes they share.
func (w *writer) parts(b Block, before string, beside bool) bool {
	if beside && b.Quotes == b.written.was.Quotes {
		return true
	}
	return strings.Count(strings.SplitN(before, "\n", blankLines+1)[1], ">") == w.shared(b)
}

// numbering counts the items of numbered lists as their blocks go by.
type numbering struct {
	quotes int
	// at is the number of the last item of the list at each depth, 0 where
	// a block of another kind came since.
	at []int
}

// next is the number of b, the block after the last one asked for, 0 for
// one that is no numbered item.
func (n *numbering) next(b Block) int {
	if b.Quotes != n.quotes {
		n.quotes, n.at = b.Quotes, nil
	}
	for len(n.at) <= b.Depth {
		n.at = append(n.at, 0)
	}
	n.at = n.at[:b.Depth+1]
	last := &n.at[b.Depth]
	switch {
	case b.Kind != Numbered:
		*last = 0
	case *last == 0:
		*last = max(b.Start, 1)
	default:
		*last++
	}
	return *last
}

// onItsMarker reports whether b stands as it was written on the line of the
// marker of the item prev.
func (b Block) onItsMarker(prev Block) bool {
	was := b.written
	return was != nil && was.prev != nil && was.prev == prev.written && was.before == "" && b.Depth == prev.Depth+1 && b.Equal(was.was)
}

// swallows reports whether the list before b would take it in as it was
// written: set in further than it has to be, which it may be only right
// after what stood before it.
func (w *writer) swallows(b Block) bool {
	if b.written == nil || b.written.lead == 0 || w.prev == nil || w.prev.Quotes != b.Quotes || w.kept && w.prev.written == b.written.prev {
		return false
	}
	return w.prev.Depth > b.Depth || w.prev.Kind.Item() && w.prev.Depth >= b.Depth
}

// Numbers are the numbers of the document's blocks in their lists, 0 for
// those that are no numbered items.
func (d Doc) Numbers() []int {
	var n numbering
	out := make([]int, d.Len())
	for i, b := range d.all() {
		out[i] = n.next(b)
	}
	return out
}

func (w *writer) block(b Block) {
	if w.swallows(b) {
		b = b.fresh()
	}
	was := b.written
	if b.unseen() && (was == nil || !b.Equal(was.was)) {
		w.blanks++
		return
	}
	if w.prev != nil && w.prev.Quotes != b.Quotes {
		w.columns = nil
	}
	b.Depth = min(b.Depth, len(w.columns))
	w.columns = w.columns[:b.Depth]
	base, prefix := 0, strings.Repeat("> ", b.Quotes)
	if b.Depth > 0 {
		base = w.columns[b.Depth-1]
		prefix += strings.Repeat(" ", base)
	}
	number := w.numbers.next(b)
	raw, stands := b.standing(w.columns)
	same := stands && b.Equal(was.was)
	beside := was != nil && was.prev != nil && w.kept && w.prev.written == was.prev
	var marker, text string
	if stands {
		marker, text = was.marker, raw
	} else {
		var lines []string
		marker, lines = b.writing(number)
		var out strings.Builder
		out.WriteString(marker + lines[0])
		for _, line := range lines[1:] {
			in := prefix + strings.Repeat(" ", len(marker))
			if line == "" {
				in = strings.TrimRight(in, " ")
			}
			out.WriteString(w.newline + in + line)
		}
		text = out.String()
	}
	if m, ok := markerAt(strings.TrimSpace(marker)); ok && m.kind == Numbered {
		w.numbers.at[b.Depth] = m.number
	}
	between := ""
	if closes := w.closing(b.Quotes, b.Depth); len(closes) > 0 || w.prev != nil && was != nil && was.closed > 0 {
		between = w.newline + strings.Join(closes, "") + w.blank(b)
		if beside && same && was.closed == len(closes) {
			between = was.before
		}
	} else {
		between = w.between(b, text, beside, same)
	}
	if onItsLine := w.prev != nil && between == ""; !onItsLine && (!stands || was.prev != nil && was.before == "") {
		text = prefix + text
	}
	w.out.WriteString(between)
	w.out.WriteString(text)
	if b.Kind.Holds() {
		w.columns = append(w.columns, base+len(marker))
	}
	if b.Kind == Fold {
		w.folds = append(w.folds, openFold{prefix: prefix, quotes: b.Quotes, depth: b.Depth})
	}
	w.prev, w.kept, w.blanks = &b, same, 0
}

// unseen reports whether b is a paragraph of nothing but white space, which
// Markdown holds as blank lines.
func (b Block) unseen() bool {
	return b.Kind == Paragraph && strings.Trim(b.Text(), blankRunes) == ""
}

// blankRunes are the white space of a line of text.
const blankRunes = " \t" + string(LineBreak)

// standing is how b is written already, in items whose text starts at
// columns: as it was read, or with only a task's mark changed.
func (b Block) standing(columns []int) (string, bool) {
	w := b.written
	if w == nil || !slices.Equal(columns, w.columns) {
		return "", false
	}
	if b.Equal(w.was) {
		return w.raw, true
	}
	if b.Kind != Task || b.Done == w.was.Done {
		return "", false
	}
	was := b
	was.Done = !b.Done
	if !was.Equal(w.was) {
		return "", false
	}
	return w.raw[:w.box] + doneMark(b.Done) + w.raw[w.box+1:], true
}

// doneMark is what the box of a task holds.
func doneMark(done bool) string {
	if done {
		return "x"
	}
	return " "
}

// blankLines is how many ends of lines leave a blank line.
const blankLines = 2

// between is what goes before b, written as text: what stood there where it
// still sets the two blocks apart, else the end of a line within a list and
// a blank line anywhere else.
func (w *writer) between(b Block, text string, beside, same bool) string {
	was := b.written
	if w.prev == nil {
		if was != nil && was.prev == nil {
			return was.before
		}
		return ""
	}
	tight := w.tight(b, text)
	if was != nil && was.prev != nil {
		ends := strings.Count(was.before, "\n")
		switch {
		case beside && same && (tight || !w.bare), ends >= blankLines && w.parts(b, was.before, beside), ends == 1 && tight:
			return was.before
		case ends == 0 && beside && b.Depth == w.prev.Depth+1 && b.Kind != Paragraph:
			return ""
		}
	}
	if tight && w.blanks == 0 && (w.prev.Kind == Callout || b.Kind.Item() && (w.prev.Kind.Item() || w.prev.Depth > 0)) {
		return w.newline
	}
	blank := w.blank(b)
	return w.newline + strings.Repeat(blank, 1+w.blanks)
}

// tight reports whether b, written as text, starts a block of its own on
// the line right after the last one.
func (w *writer) tight(b Block, text string) bool {
	prev := w.prev
	open := prev.Kind == Paragraph || prev.Kind == Table || prev.Kind.Item() && prev.Len() > 0
	text = strings.TrimLeft(strings.TrimLeft(text, "> "), " ")
	switch {
	case prev.Kind == Source, prev.Kind == Fold, prev.Kind == Contents, b.Kind == Fold, b.Kind == Callout, b.Kind == Contents:
		return false
	case prev.Kind == Callout:
		return b.Quotes == prev.Quotes
	case b.Quotes > prev.Quotes:
		return true
	case b.Kind.Level() > 0:
		return !open || headingLevel(strings.SplitN(text, "\n", 2)[0]) > 0
	case b.Kind == Code:
		return !open && !prev.Kind.Item() || fenceOf(strings.SplitN(text, "\n", 2)[0]) != ""
	case b.Kind == Rule:
		return !open
	case b.Kind.Item():
		inside := prev.Depth
		if prev.Kind.Item() {
			inside++
		}
		m, _ := markerAt(text)
		return !open || b.Quotes != prev.Quotes || b.Depth != inside || b.Len() > 0 && (b.Kind != Numbered || m.number == 1)
	}
	return !open && !prev.Kind.Item()
}

// writing is how b is written anew: its marker, for an item numbered
// number, and its lines, without what they stand in.
func (b Block) writing(number int) (marker string, lines []string) {
	switch b.Kind {
	case Bullet, Numbered, Task:
		marker = b.markerAs(number)
		box := ""
		if b.Kind == Task {
			box = "[" + doneMark(b.Done) + "] "
		}
		return marker, b.paragraphLines(strings.TrimLeft(marker, " ")+box, box)
	case Code:
		text := b.Text()
		fence := strings.Repeat("`", fenceLeast)
		mark := fence[:1]
		if strings.Contains(b.Language, mark) {
			mark = "~"
			fence = strings.Repeat(mark, fenceLeast)
		}
		for strings.Contains(text, fence) {
			fence += mark
		}
		lines = append(lines, fence+b.Language)
		if text != "" {
			lines = append(lines, strings.Split(text, "\n")...)
		}
		return "", append(lines, fence)
	case Source:
		return "", strings.Split(b.Text(), "\n")
	case Rule:
		return "", []string{"---"}
	case Contents:
		return "", []string{contentsMark}
	case Callout:
		return "", []string{"[!" + alertNames[b.Thing()] + "]"}
	case Fold:
		return "", b.foldLines()
	case Table:
		return "", b.tableLines()
	case Paragraph:
		if p, ok := b.Picture(); ok {
			return "", []string{"![" + escaped(p.name, inlineEscapes) + "](" + writeTarget(p.url) + ")"}
		}
		return "", b.paragraphLines("", "")
	}
	level := strings.Repeat("#", b.Kind.Level()) + " "
	return "", []string{strings.TrimRight(level+chosen(b.Spans, inlineStyle{lineBreak: lineBreakTag, escapes: "#"}, func(s string) []Span {
		return heading(level + s).Spans
	}), " ")}
}

// markerAs is the marker b had where it still is an item of its kind, else
// one of its own.
func (b Block) markerAs(number int) string {
	if w := b.written; w != nil && w.marker != "" && (w.was.Kind == Numbered) == (b.Kind == Numbered) {
		return w.marker
	}
	if b.Kind == Numbered {
		return strconv.Itoa(number) + ". "
	}
	return "- "
}

// paragraphLines are the lines of a paragraph, the first after lead; it is
// read back after marker, as the text of the block marker starts.
func (b Block) paragraphLines(marker, lead string) []string {
	hard := "\\\n"
	read := func(s string) []Span {
		got := ReadMarkdown(marker + strings.ReplaceAll(s, "\n", "\n"+strings.Repeat(" ", len(marker))))
		if got.Len() != 1 || got.Block(0).Kind != b.Kind {
			return []Span{{Text: string(objectRune)}}
		}
		return got.Block(0).Spans
	}
	text := chosen(b.Spans, inlineStyle{lineBreak: hard, starts: true}, read)
	return strings.Split(strings.TrimRight(lead+text, " "), "\n")
}

// tableLines are the rows of a table, its columns as wide as their widest
// cell.
func (b Block) tableLines() []string {
	rows := b.grid()
	cells := make([][]string, len(rows))
	widths := make([]int, len(b.Columns))
	for i := range widths {
		widths[i] = fenceLeast
	}
	for i, row := range rows {
		cells[i] = make([]string, len(row))
		for j, spans := range row {
			cells[i][j] = strings.ReplaceAll(chosen(spans, inlineStyle{lineBreak: lineBreakTag}, func(s string) []Span {
				return readInline(rowCells(strings.ReplaceAll(s, "|", `\|`))[0])
			}), "|", `\|`)
			widths[j] = max(widths[j], utf8.RuneCountInString(cells[i][j]))
		}
	}
	line := func(cell func(j int) string) string {
		var s strings.Builder
		for j := range b.Columns {
			text := cell(j)
			s.WriteString("| " + text + strings.Repeat(" ", max(widths[j]-utf8.RuneCountInString(text), 0)+1))
		}
		return s.String() + "|"
	}
	out := make([]string, 0, len(rows)+1)
	for i := range cells {
		out = append(out, line(func(j int) string { return cells[i][j] }))
		if i == 0 {
			out = append(out, line(func(j int) string { return b.Columns[j].delimiter(widths[j]) }))
		}
	}
	return out
}

// delimiter is the cell under a header that says how its column sets, n
// wide.
func (a Align) delimiter(n int) string {
	switch a {
	case AlignLeft:
		return ":" + strings.Repeat("-", n-1)
	case AlignRight:
		return strings.Repeat("-", n-1) + ":"
	case AlignCenter:
		return ":" + strings.Repeat("-", n-2) + ":"
	}
	return strings.Repeat("-", n)
}

// inlineEscapes are the bytes a backslash makes text.
const inlineEscapes = "\\`*_[]<~!"

// inlineStyle is how runs are written: what breaks a line, the bytes to
// escape beside inlineEscapes, and whether a line may start a block of
// another kind.
type inlineStyle struct {
	lineBreak, escapes string
	starts             bool
	// italic is the delimiter of emphasis; tags writes elements for the
	// delimiters, and escape escapes the text.
	italic       string
	tags, escape bool
}

// chosen is spans written the plainest way that read reads back as them.
func chosen(spans []Span, st inlineStyle, read func(string) []Span) string {
	want := settled(spans)
	runes := bareLinks(want)
	s := ""
	for _, try := range [...]struct {
		italic       string
		escape, tags bool
	}{{italic: "*"}, {italic: "_"}, {italic: "*", escape: true}, {italic: "_", escape: true}, {escape: true, tags: true}} {
		st.italic, st.escape, st.tags = try.italic, try.escape, try.tags
		s = st.write(want)
		if slices.Equal(bareLinks(settled(read(s))), runes) {
			return s
		}
		if !st.starts {
			continue
		}
		s = unstarted(s)
		if slices.Equal(bareLinks(settled(read(s))), runes) {
			return s
		}
	}
	return s
}

// unstarted is s with the start of each line escaped, so that none starts a
// block of another kind.
func unstarted(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if m := numberMarker.FindString(line); m != "" {
			lines[i] = line[:len(m)-1] + "\\" + line[len(m)-1:]
		} else if line != "" && punctuation(line[0]) && line[0] != '\\' {
			lines[i] = "\\" + line
		}
	}
	return strings.Join(lines, "\n")
}

// letter is a rune of text in its style.
type letter struct {
	r     rune
	style Style
}

func spaceLetter(l letter) bool {
	return strings.ContainsRune(blankRunes, l.r) && !l.style.Marks.Has(Monospace)
}

// settled is spans as Markdown can write them: without white space at the
// ends and around line breaks, and with none at the ends of a mark.
func settled(spans []Span) []Span {
	var ls []letter
	for _, sp := range spans {
		for _, r := range sp.Text {
			l := letter{r, sp.Style}
			switch {
			case r == LineBreak:
				l.style = Style{Marks: sp.Style.Marks &^ Monospace}
			case sp.Style.Link.kind == noteLink:
				l.style.Marks &^= Monospace
			}
			if r == LineBreak || l.r == ' ' || l.r == '\t' {
				for r == LineBreak && len(ls) > 0 && ls[len(ls)-1].r != LineBreak && spaceLetter(ls[len(ls)-1]) {
					ls = ls[:len(ls)-1]
				}
				if spaceLetter(l) && (len(ls) == 0 || r != LineBreak && ls[len(ls)-1].r == LineBreak) {
					continue
				}
			}
			if r != '\r' {
				ls = append(ls, l)
			}
		}
	}
	for len(ls) > 0 && spaceLetter(ls[len(ls)-1]) {
		ls = ls[:len(ls)-1]
	}
	for _, m := range [...]Marks{Bold, Italic, Underline, Strike} {
		for i := 0; i < len(ls); {
			if !ls[i].style.Marks.Has(m) {
				i++
				continue
			}
			j := i
			for j < len(ls) && ls[j].style.Marks.Has(m) {
				j++
			}
			next := j
			blank := func(l letter) bool { return strings.ContainsRune(blankRunes, l.r) }
			for i < j && blank(ls[i]) {
				ls[i].style.Marks &^= m
				i++
			}
			for j > i && blank(ls[j-1]) {
				j--
				ls[j].style.Marks &^= m
			}
			i = next
		}
	}
	var out []Span
	for i := 0; i < len(ls); {
		var s strings.Builder
		j := i
		for ; j < len(ls) && ls[j].style == ls[i].style; j++ {
			s.WriteRune(ls[j].r)
		}
		out = append(out, Span{Text: s.String(), Style: ls[i].style})
		i = j
	}
	return out
}

// bareLinks is spans with the links that are their own text as text: an
// address written out is a link either way.
func bareLinks(spans []Span) []Span {
	var out []Span
	for _, group := range linked(spans) {
		bare := group[0].Style.Link.itself(Block{Spans: group}.Text())
		for _, sp := range group {
			if bare {
				sp.Style.Link = Link{}
			}
			out = joined(out, sp)
		}
	}
	return out
}

// itself reports whether text says no more than the link.
func (l Link) itself(text string) bool {
	return l.kind == addressLink && l.title == "" && (text == l.target || urischeme.Mailto+text == l.target)
}

// tokens are what opens and closes one mark or link.
type tokens struct {
	mark        Marks
	open, close string
}

// write is spans as st writes them.
func (st inlineStyle) write(spans []Span) string {
	var s strings.Builder
	var stack []tokens
	reaches := func(i int, m Marks) int {
		for i < len(spans) && spans[i].Style.Marks.Has(m) {
			i++
		}
		return i
	}
	set := func(i int) {
		var style Style
		if i < len(spans) {
			style = spans[i].Style
		}
		keep := 0
		for keep < len(stack) && style.Marks.Has(stack[keep].mark) {
			keep++
		}
		for len(stack) > keep {
			s.WriteString(stack[len(stack)-1].close)
			stack = stack[:len(stack)-1]
		}
		var fresh []tokens
		for _, t := range st.marks() {
			if style.Marks.Has(t.mark) && !slices.Contains(stack, t) {
				fresh = append(fresh, t)
			}
		}
		slices.SortStableFunc(fresh, func(a, b tokens) int { return reaches(i, b.mark) - reaches(i, a.mark) })
		for _, t := range fresh {
			s.WriteString(t.open)
			stack = append(stack, t)
		}
	}
	at := 0
	for _, group := range linked(spans) {
		l := group[0].Style.Link
		if l.IsZero() || l.kind == noteLink {
			for _, sp := range group {
				set(at)
				at++
				if l.IsZero() {
					s.WriteString(st.text(sp))
					continue
				}
				s.WriteString(noteOpen + l.target)
				if sp.Text != l.target {
					s.WriteString(noteText + escaped(sp.Text, noteEnds+`\`))
				}
				s.WriteString(noteClose)
			}
			continue
		}
		inner := make([]Span, len(group))
		common := allMarks &^ Monospace
		for i, sp := range group {
			common &= sp.Style.Marks
			inner[i] = Span{Text: sp.Text, Style: Style{Marks: sp.Style.Marks}}
		}
		for i := range inner {
			inner[i].Style.Marks &^= common
		}
		whole := slices.Clone(spans)
		for i := range group {
			whole[at+i].Style = Style{Marks: common, Link: l}
		}
		spans = whole
		set(at)
		at += len(group)
		s.WriteString(st.link(l, inner))
	}
	set(len(spans))
	return s.String()
}

// link is the runs inner linked to l.
func (st inlineStyle) link(l Link, inner []Span) string {
	text := Block{Spans: inner}.Text()
	if l.itself(text) && len(inner) == 1 && inner[0].Style.Marks == 0 {
		if st.escape || !strings.HasPrefix(l.target, urischeme.HTTP) && !strings.HasPrefix(l.target, urischeme.HTTPS) {
			return "<" + text + ">"
		}
		return text
	}
	open := "["
	if l.kind == pictureLink {
		open = "!["
	}
	target := writeTarget(l.target)
	if l.title != "" {
		target += ` "` + escaped(l.title, "\\\"") + `"`
	}
	return open + st.write(inner) + "](" + target + ")"
}

// writeTarget is a link's address as it stands between parentheses.
func writeTarget(s string) string {
	if strings.ContainsAny(s, " \t<>()\\") || strings.ContainsFunc(s, unwritable) {
		return "<" + escaped(s, "\\<>") + ">"
	}
	return s
}

// marks are the tokens of each mark but Monospace.
func (st inlineStyle) marks() []tokens {
	out := make([]tokens, 0, len(markdownTags))
	for _, t := range markdownTags {
		open, end := "<"+t.tags[0]+">", "</"+t.tags[0]+">"
		if !st.tags {
			switch t.mark {
			case Bold:
				open, end = "**", "**"
			case Italic:
				open, end = st.italic, st.italic
			case Strike:
				open, end = "~~", "~~"
			}
		}
		if t.mark != Monospace {
			out = append(out, tokens{t.mark, open, end})
		}
	}
	return out
}

// addressEscapes keep a web address in text from linking as it is read.
var addressEscapes = strings.NewReplacer(
	urischeme.HTTP, strings.Replace(urischeme.HTTP, ":", `\:`, 1),
	urischeme.HTTPS, strings.Replace(urischeme.HTTPS, ":", `\:`, 1),
)

// text is the text of sp, between backticks where it is monospaced.
func (st inlineStyle) text(sp Span) string {
	if sp.Style.Marks.Has(Monospace) {
		return codeSpan(sp.Text)
	}
	s := sp.Text
	if st.escape {
		s = escaped(s, inlineEscapes+st.escapes)
		s = addressEscapes.Replace(s)
	}
	return strings.ReplaceAll(s, string(LineBreak), st.lineBreak)
}

// codeSpan is code between backticks, more of them than any run in it.
func codeSpan(code string) string {
	fence := "`"
	for strings.Contains(code, fence) {
		fence += "`"
	}
	spaced := strings.HasPrefix(code, " ") && strings.HasSuffix(code, " ") && strings.Trim(code, " ") != ""
	if spaced || strings.HasPrefix(code, "`") || strings.HasSuffix(code, "`") {
		code = " " + code + " "
	}
	return fence + code + fence
}
