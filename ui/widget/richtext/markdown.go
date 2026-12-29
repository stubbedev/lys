package richtext

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html/atom"

	"github.com/stubbedev/lys/lib/frontmatter"
)

// written is how the Markdown a block was read from writes it.
type written struct {
	// before is what stands between the block before and this one, ends of
	// lines and all: nothing for the first block an empty item holds, on
	// the item's own line.
	before string
	// raw is the block as it stands, without the end of its last line.
	raw string
	// was is the block as raw reads.
	was Block
	// prev is the block written before it, nil for the first.
	prev *written
	// columns are where the text of each list item it stands in starts.
	columns []int
	// closed is how many folds end before it.
	closed int
	// marker is an item's marker with the space around it, box where a
	// task's mark is in raw.
	marker string
	box    int
	// lead is how many columns its first line is set in further than it
	// has to be.
	lead int
}

// file is what a document read from Markdown keeps beside its blocks: what
// follows the last, and how its lines end.
type file struct {
	tail, newline string
	// closed is how many folds end in tail.
	closed int
}

// ReadMarkdown is the document Markdown src holds. Everything reads: what
// the document has no form for is a Source block, or text as it stands.
// Written back unedited it is src again.
func ReadMarkdown(src string) Doc {
	r := reader{src: src}
	for at := 0; at < len(src); {
		end := len(src)
		if i := strings.IndexByte(src[at:], '\n'); i >= 0 {
			end = at + i + 1
		}
		r.lines = append(r.lines, [2]int{at, end})
		at = end
	}
	r.frontMatter()
	for r.next < len(r.lines) {
		r.line()
	}
	f := &file{newline: "\n"}
	if len(r.lines) > 0 && strings.HasSuffix(src[:r.lines[0][1]], "\r\n") {
		f.newline = "\r\n"
	}
	f.tail, f.closed = src[r.end:], r.closed
	if src == "" {
		return Doc{}
	}
	return Doc{blocks: r.blocks, file: f}
}

// item is a list item a line may stand in: the column its text starts at. A
// fold is one whose lines are set in no further than itself.
type item struct {
	content int
	fold    bool
}

// reader reads the blocks of Markdown, a line at a time.
type reader struct {
	src    string
	lines  [][2]int
	next   int
	blocks []Block
	// end is where the last block read ends, last its writing.
	end  int
	last *written
	// quotes and items are what the last block stands in.
	quotes int
	items  []item
	// closed is how many folds ended since the last block.
	closed int
	// lead is the lead of the block being read.
	lead int
	// kinds are what the last blocks at each depth were.
	kinds []Kind
}

// cursor is a place in a line: at bytes in, at column col, with owed
// columns of a tab already begun still ahead.
type cursor struct {
	s             string
	at, col, owed int
}

const tabStop = 4

func (r *reader) cursor(i int) cursor {
	return cursor{s: strings.TrimRight(r.src[r.lines[i][0]:r.lines[i][1]], "\r\n")}
}

// indent is how many columns of white space lie ahead.
func (c cursor) indent() int {
	n, col := c.owed, c.col+c.owed
	for i := c.at; i < len(c.s); i++ {
		switch c.s[i] {
		case ' ':
			n, col = n+1, col+1
		case '\t':
			w := tabStop - col%tabStop
			n, col = n+w, col+w
		default:
			return n
		}
	}
	return n
}

func (c cursor) blank() bool { return strings.TrimLeft(c.s[c.at:], " \t") == "" }

// skip goes n columns of white space on, or as many as there are.
func (c *cursor) skip(n int) {
	for n > 0 {
		if c.owed > 0 {
			c.owed--
			c.col++
			n--
			continue
		}
		if c.at >= len(c.s) {
			return
		}
		switch c.s[c.at] {
		case ' ':
			c.owed = 1
		case '\t':
			c.owed = tabStop - c.col%tabStop
		default:
			return
		}
		c.at++
	}
}

func (c *cursor) advance(n int) {
	c.at += n
	c.col += n
}

// rest is the text ahead.
func (c cursor) rest() string { return strings.Repeat(" ", c.owed) + c.s[c.at:] }

// trimmed is the text ahead without the white space around it.
func (c cursor) trimmed() string { return strings.Trim(c.s[c.at:], " \t") }

// quote goes past one mark of a quote.
func (c *cursor) quote() bool {
	d := *c
	if d.indent() >= tabStop {
		return false
	}
	d.skip(tabStop)
	if d.at >= len(d.s) || d.s[d.at] != '>' {
		return false
	}
	d.advance(1)
	d.skip(1)
	*c = d
	return true
}

// inside goes past what makes a line stand in quotes quotes and the items
// given, reporting how many items it stands in and whether the quotes are
// all there.
func (c *cursor) inside(quotes int, items []item) (int, bool) {
	for range quotes {
		if !c.quote() {
			return 0, false
		}
	}
	base := 0
	for i, it := range items {
		if c.indent() < it.content-base {
			return i, true
		}
		c.skip(it.content - base)
		base = it.content
	}
	return len(items), true
}

// add ends a block that starts at byte start of the source and runs to the
// end of line last.
func (r *reader) add(b Block, start, last int) {
	to := r.lines[last][1]
	raw := strings.TrimSuffix(strings.TrimSuffix(r.src[start:to], "\n"), "\r")
	r.addTo(b, start, start+len(raw))
}

func (r *reader) addTo(b Block, start, end int) *written {
	b.Quotes, b.Depth = r.quotes, len(r.items)
	w := &written{before: r.src[r.end:start], raw: r.src[start:end], prev: r.last, lead: r.lead, closed: r.closed}
	r.lead, r.closed = 0, 0
	for _, it := range r.items {
		w.columns = append(w.columns, it.content)
	}
	w.was = b
	b.written = w
	r.kinds = append(r.kinds[:min(b.Depth, len(r.kinds))], b.Kind)
	r.blocks = append(r.blocks, b)
	r.end, r.last = end, w
	return w
}

// frontMatter reads the settings some files start with, between two rules.
func (r *reader) frontMatter() {
	_, rest, ok := frontmatter.Cut(r.src)
	if !ok {
		return
	}
	for end := len(r.src) - len(rest); r.next < len(r.lines) && r.lines[r.next][0] < end; {
		r.next++
	}
	r.add(bareBlock(Source, r.inner(0, r.next-1, 0)), 0, r.next-1)
}

// inner are the texts of lines from through to, each past what the block
// stands in and up to indent columns more.
func (r *reader) inner(from, to, indent int) []string {
	out := make([]string, 0, max(to-from+1, 0))
	for i := from; i <= to; i++ {
		c := r.cursor(i)
		c.inside(r.quotes, r.items)
		c.skip(min(c.indent(), indent))
		out = append(out, c.rest())
	}
	return out
}

// stands reports whether line i stands in what the block being read does:
// a blank line does within its quotes.
func (r *reader) stands(i int) (cursor, bool) {
	c := r.cursor(i)
	n, quoted := c.inside(r.quotes, r.items)
	return c, quoted && (n == len(r.items) || c.blank())
}

// line reads the block that starts on the next line, a blank line none.
func (r *reader) line() {
	c := r.cursor(r.next)
	quotes := 0
	for {
		if c.blank() {
			r.next++
			return
		}
		if quotes == r.quotes && len(r.items) > 0 && c.indent() >= r.items[0].content {
			break
		}
		if !c.quote() {
			break
		}
		quotes++
	}
	if quotes != r.quotes {
		r.quotes, r.items, r.kinds = quotes, nil, nil
	}
	if r.unfold(c) {
		return
	}
	base, n := 0, 0
	for _, it := range r.items {
		if c.indent() < it.content-base {
			break
		}
		c.skip(it.content - base)
		base = it.content
		n++
	}
	r.items = r.items[:n:n]
	r.block(c, r.lines[r.next][0], base)
}

// marker is a list item's: what it is, its number and how long it is.
type marker struct {
	kind   Kind
	number int
	len    int
}

var numberMarker = regexp.MustCompile(`^(\d{1,9})[.)]`)

// markerAt is the marker s starts with.
func markerAt(s string) (marker, bool) {
	m := marker{}
	switch {
	case s == "":
		return m, false
	case strings.IndexByte("-*+", s[0]) >= 0:
		m = marker{kind: Bullet, len: 1}
	default:
		f := numberMarker.FindStringSubmatch(s)
		if f == nil {
			return m, false
		}
		n, _ := strconv.Atoi(f[1])
		m = marker{kind: Numbered, number: n, len: len(f[0])}
	}
	if m.len < len(s) && s[m.len] != ' ' && s[m.len] != '\t' {
		return m, false
	}
	return m, true
}

// quoteMark is what a line in a quote starts with.
const quoteMark = ">"

// emptyBox is the box of a task to do.
const emptyBox = "[ ]"

// taskBox is how a task starts, after its marker.
var taskBox = regexp.MustCompile(`^\[[ xX]\]([ \t]|$)`)

// block reads the block at c, on the next line, whose writing starts at
// start; base is the column of the text of the item it stands in.
func (r *reader) block(c cursor, start, base int) {
	first, s := r.next, c.trimmed()
	r.lead = c.indent()
	if c.indent() >= tabStop {
		r.indented(c, start)
		return
	}
	if isRule(s) {
		r.next++
		r.add(RuleBlock(), start, first)
		return
	}
	if m, ok := markerAt(s); ok {
		r.item(c, m, start, base)
		return
	}
	if b, lines, ok := r.fold(c); ok {
		r.next += lines
		r.add(b, start, first+lines-1)
		r.items = append(r.items, item{content: base, fold: true})
		return
	}
	if b, ok := r.thing(s); ok {
		r.next++
		r.add(b, start, first)
		return
	}
	switch {
	case s[0] == '>':
		r.source(c, start, func(c cursor) bool { return c.blank() || c.trimmed()[0] != '>' })
	case fenceOf(s) != "":
		r.fenced(c, start)
	case headingLevel(s) > 0:
		r.next++
		r.add(heading(s), start, first)
	case htmlEnd(s) != "":
		end := htmlEnd(s)
		done := strings.Contains(strings.ToLower(s), end)
		r.source(c, start, func(c cursor) bool {
			if done {
				return true
			}
			done = strings.Contains(strings.ToLower(c.rest()), end)
			return false
		})
	case htmlBlock(s) || lone.MatchString(s) && !inlineTag(s):
		r.source(c, start, cursor.blank)
	case definition.MatchString(s):
		r.source(c, start, func(c cursor) bool { return !definition.MatchString(c.trimmed()) })
	default:
		r.paragraph(c, start, nil)
	}
}

// thing is the thing the next line, s, stands for: an alert on the first line
// of a quote, or a contents list that is a paragraph of its own.
func (r *reader) thing(s string) (Block, bool) {
	if a, ok := alertOf(s); ok && r.quotes > 0 && len(r.items) == 0 {
		if r.next > 0 {
			if c := r.cursor(r.next - 1); c.quote() {
				return Block{}, false
			}
		}
		return a.block(), true
	}
	if !strings.EqualFold(s, contentsMark) {
		return Block{}, false
	}
	c, ok := r.standsAt(r.next + 1)
	return ContentsBlock(), !ok || c.blank()
}

// starts reports whether a block that is no paragraph starts at c.
func (r *reader) starts(c cursor) bool {
	s := c.trimmed()
	_, item := markerAt(s)
	return c.indent() >= tabStop || item || interrupts(s) || lone.MatchString(s) && !inlineTag(s) || definition.MatchString(s)
}

// interrupts reports whether s starts a block even right after a
// paragraph; items are apart.
func interrupts(s string) bool {
	return s[0] == '>' || isRule(s) || fenceOf(s) != "" || headingLevel(s) > 0 || htmlEnd(s) != "" || htmlBlock(s)
}

// definition is a line that says what a link's label or a footnote is.
var definition = regexp.MustCompile(`^\[[^\]]+\]:[ \t]*\S`)

// lone is an element's tag alone on its line.
var lone = regexp.MustCompile(`^</?([A-Za-z][A-Za-z0-9-]*)([ \t][^<>]*)?/?>$`)

// inlineTag reports whether the lone tag s is one a paragraph holds.
func inlineTag(s string) bool {
	name := strings.ToLower(lone.FindStringSubmatch(s)[1])
	return name == "br" || tagMark(name) != 0
}

// htmlEnds are what the HTML that runs over blank lines starts with and
// ends in.
var htmlEnds = [...][2]string{
	{"<!--", "-->"},
	{"<?", "?>"},
	{"<![cdata[", "]]>"},
	{"<script", "</script>"},
	{"<pre", "</pre>"},
	{"<style", "</style>"},
	{"<textarea", "</textarea>"},
}

func htmlEnd(s string) string {
	if s[0] != '<' {
		return ""
	}
	low := strings.ToLower(s)
	for _, e := range htmlEnds {
		if strings.HasPrefix(low, e[0]) && (len(low) == len(e[0]) || !isWord(e[0][len(e[0])-1]) || !isWord(low[len(e[0])])) {
			return e[1]
		}
	}
	return ""
}

func isWord(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-'
}

// htmlElement is the element whose tag a line starts with.
var htmlElement = regexp.MustCompile(`^</?([A-Za-z][A-Za-z0-9]*)([ \t>/]|$)`)

// htmlBlock reports whether s starts HTML that runs to a blank line.
func htmlBlock(s string) bool {
	m := htmlElement.FindStringSubmatch(s)
	return m != nil && (blockElements[atom.Lookup([]byte(strings.ToLower(m[1])))] || strings.EqualFold(m[1], "summary"))
}

// until goes to the first line after the next that stands outside or that
// ends reports, and is the line before it.
func (r *reader) until(ends func(cursor) bool) int {
	for r.next++; r.next < len(r.lines); r.next++ {
		if c, ok := r.stands(r.next); !ok || ends(c) {
			break
		}
	}
	return r.next - 1
}

// bareBlock is a block of kind k of the text of lines.
func bareBlock(k Kind, lines []string) Block {
	return Block{Kind: k, Spans: verbatim([]Span{{Text: strings.ReplaceAll(strings.Join(lines, "\n"), "\r", "")}})}
}

// source reads the lines from c's to the one ends reports as they stand.
func (r *reader) source(c cursor, start int, ends func(cursor) bool) {
	first, indent := r.next, c.indent()
	c.skip(indent)
	last := r.until(ends)
	r.add(bareBlock(Source, append([]string{c.rest()}, r.inner(first+1, last, indent)...)), start, last)
}

func isRule(s string) bool {
	if s == "" || strings.IndexByte("-*_", s[0]) < 0 {
		return false
	}
	n := 0
	for i := range len(s) {
		switch s[i] {
		case s[0]:
			n++
		case ' ', '\t':
		default:
			return false
		}
	}
	return n >= 3
}

// headingLevel is the level of the heading s is, 0 for none.
func headingLevel(s string) int {
	n := run(s, '#')
	if n < 1 || n > HeadingLevels || n < len(s) && s[n] != ' ' && s[n] != '\t' {
		return 0
	}
	return n
}

// heading is the heading s writes, without the marks that may close it.
func heading(s string) Block {
	n := headingLevel(s)
	text := strings.Trim(s[n:], " \t")
	if open := strings.TrimRight(text, "#"); open == "" || strings.HasSuffix(open, " ") || strings.HasSuffix(open, "\t") {
		text = strings.TrimRight(open, " \t")
	}
	return Block{Kind: HeadingOf(n), Spans: readInline(text)}
}

// fenceLeast is how many marks a fence around code has at least.
const fenceLeast = 3

// fenceOf is the fence s opens code with, "" for none.
func fenceOf(s string) string {
	if s == "" || s[0] != '`' && s[0] != '~' {
		return ""
	}
	n := run(s, s[0])
	if n < fenceLeast || s[0] == '`' && strings.Contains(s[n:], "`") {
		return ""
	}
	return s[:n]
}

// fenced reads code between fences.
func (r *reader) fenced(c cursor, start int) {
	s, indent, first := c.trimmed(), c.indent(), r.next
	fence := fenceOf(s)
	closed := false
	last := r.until(func(c cursor) bool {
		if closed {
			return true
		}
		t := c.trimmed()
		closed = c.indent() < tabStop && len(t) >= len(fence) && run(t, fence[0]) == len(t)
		return false
	})
	to := last
	if closed {
		to--
	}
	b := bareBlock(Code, r.inner(first+1, to, indent))
	b.Language = onOneLine(s[len(fence):])
	r.add(b, start, last)
}

// indented reads code set in by a tab stop.
func (r *reader) indented(c cursor, start int) {
	c.skip(tabStop)
	lines, last := []string{c.rest()}, r.next
	for i := r.next + 1; i < len(r.lines); i++ {
		c, ok := r.stands(i)
		if !ok || !c.blank() && c.indent() < tabStop {
			break
		}
		if !c.blank() {
			lines = append(lines, r.inner(last+1, i, tabStop)...)
			last = i
		}
	}
	r.next = last + 1
	r.add(bareBlock(Code, lines), start, last)
}

// opened is a list item whose text is being read: what it is, the column
// its text starts at, and where the item ends and what it holds starts
// where that turns out to be no paragraph.
type opened struct {
	block      Block
	marker     string
	box        int
	content    int
	end, holds int
}

// put adds the item o as b, written from start to end, and goes into it.
func (r *reader) put(o opened, b Block, start, end int) {
	w := r.addTo(b, start, end)
	w.marker, w.box = o.marker, o.box
	r.items = append(r.items, item{content: o.content})
}

// item reads the list item at c: its marker and the paragraph it starts
// with, or an empty item and the block of another kind it holds.
func (r *reader) item(c cursor, m marker, start, base int) {
	line := r.next
	lead := c.indent()
	c.skip(lead)
	text := c.s[c.at : c.at+m.len]
	c.advance(m.len)
	space := c.indent()
	if c.blank() || space > tabStop {
		space = 1
	}
	c.skip(space)
	o := opened{
		block:   Block{Kind: m.kind},
		marker:  strings.Repeat(" ", lead) + text + strings.Repeat(" ", space),
		content: base + lead + m.len + space,
	}
	if m.number > 1 && (len(r.kinds) <= len(r.items) || r.kinds[len(r.items)] != Numbered) {
		o.block.Start = m.number
	}
	at := r.lines[line][0]
	if s := c.trimmed(); m.kind == Bullet && c.indent() == 0 && taskBox.MatchString(s) {
		o.block.Kind, o.block.Done = Task, s[1] != ' '
		o.box = at + c.at + 1 - start
		c.advance(len(emptyBox))
		c.skip(1)
	}
	lineEnd := start + len(strings.TrimRight(r.src[start:r.lines[line][1]], "\r\n"))
	if !c.blank() {
		o.end, o.holds = at+c.at, at+c.at
		if o.block.Kind != Task && r.starts(c) {
			r.put(o, o.block, start, o.end)
			r.block(c, o.holds, o.content)
			return
		}
		r.paragraph(c, start, &o)
		return
	}
	r.next++
	if r.next < len(r.lines) {
		d := r.cursor(r.next)
		n, quoted := d.inside(r.quotes, append(r.items, item{content: o.content}))
		if quoted && n > len(r.items) && !d.blank() && !r.starts(d) {
			o.end, o.holds = lineEnd, r.lines[r.next][0]
			r.paragraph(d, start, &o)
			return
		}
	}
	r.put(o, o.block, start, lineEnd)
}

// paragraph reads the text at c, on the next line: a paragraph, or the
// text of the item o, or, by the line that follows, a heading or a table.
func (r *reader) paragraph(c cursor, start int, o *opened) {
	items := r.items
	if o != nil {
		items = append(slices.Clip(items), item{content: o.content})
	}
	lines := []string{strings.TrimLeft(c.rest(), " \t")}
	last := r.next
	for r.next++; r.next < len(r.lines); r.next++ {
		d := r.cursor(r.next)
		n, quoted := d.inside(r.quotes, items)
		if d.blank() {
			break
		}
		s := d.trimmed()
		if d.indent() < tabStop {
			within := quoted && n == len(items)
			if within && (run(s, '=') == len(s) || run(s, '-') == len(s)) {
				level := 2
				if s[0] == '=' {
					level = 1
				}
				r.instead(o, start, func(start int) {
					r.add(Block{Kind: HeadingOf(level), Spans: readInline(paragraphText(lines))}, start, r.next)
					r.next++
				})
				return
			}
			if columns, ok := delimiterRow(s); within && ok && len(lines) == 1 && len(columns) == len(rowCells(lines[0])) {
				r.instead(o, start, func(start int) { r.table(columns, lines[0], start) })
				return
			}
			m, item := markerAt(s)
			if interrupts(s) || item && (!within || len(s) > m.len && (m.kind == Bullet || m.number == 1)) {
				break
			}
		}
		lines = append(lines, strings.TrimLeft(d.rest(), " \t"))
		last = r.next
	}
	spans := readInline(paragraphText(lines))
	if o != nil {
		raw := strings.TrimSuffix(strings.TrimSuffix(r.src[start:r.lines[last][1]], "\n"), "\r")
		r.put(*o, o.block.with(spans), start, start+len(raw))
		return
	}
	b := Block{Spans: spans}
	if len(spans) == 1 && spans[0].Style.Marks == 0 && spans[0].Style.Link.kind == pictureLink && spans[0].Style.Link.title == "" {
		p := Picture{url: spans[0].Style.Link.target, name: spans[0].Text}
		if p.name == p.url {
			p.name = ""
		}
		b = PictureBlock(p)
	}
	r.add(b, start, last)
}

func paragraphText(lines []string) string { return strings.TrimRight(strings.Join(lines, "\n"), " \t") }

// instead reads with read a block that turned out to be no paragraph, from
// its start: in the item o, which then holds it and no text, or from start.
func (r *reader) instead(o *opened, start int, read func(start int)) {
	if o != nil {
		r.put(*o, o.block, start, o.end)
		start = o.holds
	}
	read(start)
}

// delimiterCell is a cell of the row under a table's header.
var delimiterCell = regexp.MustCompile(`^(:?)-+(:?)$`)

// delimiterRow is what the row under a table's header says of its columns.
func delimiterRow(s string) ([]Align, bool) {
	if strings.Trim(s, "|:- \t") != "" || !strings.Contains(s, "|") {
		return nil, false
	}
	var out []Align
	for _, cell := range rowCells(s) {
		m := delimiterCell.FindStringSubmatch(cell)
		if m == nil {
			return nil, false
		}
		a := AlignNone
		switch {
		case m[1] != "" && m[2] != "":
			a = AlignCenter
		case m[1] != "":
			a = AlignLeft
		case m[2] != "":
			a = AlignRight
		}
		out = append(out, a)
	}
	return out, true
}

// rowCells are the cells of a table's row, their escaped bars bars again.
func rowCells(s string) []string {
	s = strings.TrimPrefix(strings.Trim(s, " \t"), "|")
	var out []string
	var cell strings.Builder
	end := func() {
		out = append(out, strings.Trim(cell.String(), " \t"))
		cell.Reset()
	}
	closed := false
	for i := 0; i < len(s); i++ {
		closed = false
		switch {
		case s[i] == '\\' && i+1 < len(s) && s[i+1] == '|':
			i++
			cell.WriteByte('|')
		case s[i] == '\\' && i+1 < len(s) && punctuation(s[i+1]):
			cell.WriteString(s[i : i+2])
			i++
		case s[i] == '|':
			end()
			closed = true
		default:
			cell.WriteByte(s[i])
		}
	}
	if !closed {
		end()
	}
	return out
}

// table reads a table of columns whose header is written from start; the
// next line is the one under it.
func (r *reader) table(columns []Align, header string, start int) {
	rows := []string{header}
	from := r.next - 1
	last := r.until(func(c cursor) bool {
		if c.blank() {
			return true
		}
		s := c.trimmed()
		m, item := markerAt(s)
		if c.indent() < tabStop && (interrupts(s) || item && len(s) > m.len) {
			return true
		}
		rows = append(rows, s)
		return false
	})
	b := Block{Kind: Table, Columns: columns}
	grid := make([][][]Span, len(rows))
	for i, row := range rows {
		cells := rowCells(row)
		if len(cells) > len(columns) {
			r.add(bareBlock(Source, append([]string{header}, r.inner(from+1, last, 0)...)), start, last)
			return
		}
		grid[i] = make([][]Span, len(cells))
		for j, cell := range cells {
			grid[i][j] = readInline(cell)
		}
	}
	r.add(b.gridded(grid), start, last)
}
