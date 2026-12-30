package document

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stubbedev/lys/ui/widget"
)

// text is a run of plain text.
func text(s string) Inline { return Inline{{Text: s}} }

// para is a paragraph of plain text.
func para(s string) Paragraph { return Paragraph{Text: text(s)} }

// rowText is a text row's text.
func rowText(t *testing.T, r row) string {
	t.Helper()
	c, ok := r.content.(textRow)
	if !ok {
		t.Fatalf("row %+v is no text", r)
	}
	var b strings.Builder
	for _, run := range c.runs {
		b.WriteString(run.Text)
	}
	return b.String()
}

// A document lays out flat: a row a heading, paragraph line, code block,
// rule or table row, each block spaced from the one before but the
// first, a heading's level held within 1 to 6.
func TestBlocksLayOutAsRows(t *testing.T) {
	d := Build([]Block{
		Heading{Level: 0, Text: text("top")},
		Heading{Level: 9, Text: text("deep")},
		Paragraph{Text: text("one\ntwo")},
		Rule{},
		Code{Text: "a\nb\n", Language: "go"},
		Note{Text: "more"},
	})
	rows := d.rows
	if len(rows) != 7 {
		t.Fatalf("the blocks lay out as %d rows, want 7", len(rows))
	}
	if h := rows[0].content.(textRow).kind.(headingText); h.level != 1 || rows[0].spaced {
		t.Errorf("a level 0 heading lays out at level %d, spaced %v; want level 1, unspaced as the first", h.level, rows[0].spaced)
	}
	if h := rows[1].content.(textRow).kind.(headingText); h.level != 6 {
		t.Errorf("a level 9 heading lays out at level %d, want 6", h.level)
	}
	if rowText(t, rows[2]) != "one" || rowText(t, rows[3]) != "two" || !rows[2].spaced || rows[3].spaced {
		t.Errorf("a paragraph's line break lays out as %q spaced %v, %q spaced %v", rowText(t, rows[2]), rows[2].spaced, rowText(t, rows[3]), rows[3].spaced)
	}
	if _, ok := rows[4].content.(ruleRow); !ok {
		t.Errorf("the rule lays out as %+v", rows[4].content)
	}
	if c, ok := rows[5].content.(codeRow); !ok || c.text.Lines() != 2 {
		t.Errorf("the code lays out as %+v, want one row of 2 lines", rows[5].content)
	}
	if _, ok := rows[6].content.(textRow).kind.(noteText); !ok {
		t.Errorf("the note lays out as %+v", rows[6].content)
	}
	if Build(nil).Rows() != 0 {
		t.Error("an empty document lays out rows")
	}
}

// Runs set as their style says: strong bold at a bold weight, emphasis
// and an image's description italic, struck through, code monospace, a
// link underlined toward its destination; alike runs join.
func TestRunsSetInTheirStyles(t *testing.T) {
	runs := markupRuns(Inline{
		{Text: "a", Style: Strong},
		{Text: "b", Style: Strong},
		{Text: "c", Style: Emphasis | Strike},
		{Text: "d", Style: CodeSpan},
		{Text: "e", Target: Link{Destination: "https://x.org"}},
		{Text: "f", Target: Image{Destination: "cat.png"}},
		{Text: ""},
	}, widget.TextStyle{})
	want := []widget.MarkupRun{
		{Text: "ab", Style: widget.TextStyle{Bold: true, Weight: boldWeight}},
		{Text: "c", Style: widget.TextStyle{Italic: true, Strikethrough: true}},
		{Text: "d", Style: widget.TextStyle{Family: "monospace"}},
		{Text: "e", Style: widget.TextStyle{Underline: true, Href: "https://x.org"}},
		{Text: "f", Style: widget.TextStyle{Italic: true}},
	}
	if len(runs) != len(want) {
		t.Fatalf("the runs are %+v, want %+v", runs, want)
	}
	for i := range want {
		if runs[i] != want[i] {
			t.Errorf("run %d is %+v, want %+v", i, runs[i], want[i])
		}
	}
}

// Lists nest by structure: an item's marker counts from the list's
// start, a task item shows its box, a nested list takes the next
// bullet, and only an item's first row shows its marker. A tight list's
// items take no space between them, a loose one's do.
func TestListsNestAndCount(t *testing.T) {
	d := Build([]Block{
		List{Ordered: true, Start: 3, Tight: true, Items: []Item{
			{Blocks: []Block{para("three"), List{Tight: true, Items: []Item{{Blocks: []Block{para("nested")}}}}}},
			{Blocks: []Block{para("four")}},
		}},
		List{Items: []Item{
			{Task: TaskOpen, Blocks: []Block{para("open")}},
			{Task: TaskDone, Blocks: []Block{para("done")}},
		}},
	})
	type want struct {
		text   string
		marker marker
		depth  int
		spaced bool
	}
	wants := []want{
		{"three", marker{kind: numberMarker, n: 3}, 1, false},
		{"nested", marker{kind: bulletMarker, n: 1}, 2, false},
		{"four", marker{kind: numberMarker, n: 4}, 1, false},
		{"open", marker{kind: taskMarker}, 1, true},
		{"done", marker{kind: taskMarker, done: true}, 1, true},
	}
	if len(d.rows) != len(wants) {
		t.Fatalf("the lists lay out as %d rows, want %d", len(d.rows), len(wants))
	}
	for i, w := range wants {
		r := d.rows[i]
		if rowText(t, r) != w.text || r.marker != w.marker || len(r.frames) != w.depth || r.spaced != w.spaced {
			t.Errorf("row %d is %q marked %+v at depth %d spaced %v, want %+v", i, rowText(t, r), r.marker, len(r.frames), r.spaced, w)
		}
	}
	if d.rows[0].frames[0].id != d.rows[2].frames[0].id || d.rows[0].frames[0].item == d.rows[2].frames[0].item {
		t.Error("two items of one list do not stand in the same list as different items")
	}
	if d.rows[0].frames[0].id == d.rows[3].frames[0].id {
		t.Error("items of two lists stand in the same list")
	}
}

// A quote holds blocks, its rows quoted; a row outside it is not.
func TestAQuoteHoldsBlocks(t *testing.T) {
	d := Build([]Block{Quote{Blocks: []Block{para("said"), Code{Text: "x"}}}, para("after")})
	if len(d.rows) != 3 || !d.rows[0].quoted() || !d.rows[1].quoted() || d.rows[2].quoted() {
		t.Fatalf("a quote of a paragraph and code then a paragraph lays out as %+v", d.rows)
	}
	if !sameFrame(d.rows[0], d.rows[1], 0) {
		t.Error("the quote's two rows stand in different quotes")
	}
}

// A long paragraph lays out a row a stretch of at most paragraphRunes,
// cut after a space, its text whole across them; a word longer than the
// stretch is cut where the stretch ends.
func TestALongParagraphLaysOutInStretches(t *testing.T) {
	long := strings.Repeat("word ", 10*paragraphRunes/5)
	d := Build([]Block{para(long)})
	var joined strings.Builder
	for i, r := range d.rows {
		s := rowText(t, r)
		if n := utf8.RuneCountInString(s); n > paragraphRunes || i < len(d.rows)-1 && !strings.HasSuffix(s, " ") {
			t.Errorf("stretch %d holds %d runes ending %q", i, n, s[max(0, len(s)-6):])
		}
		if i > 0 && r.spaced {
			t.Errorf("stretch %d takes a block's space", i)
		}
		joined.WriteString(s)
	}
	if len(d.rows) < 10 || joined.String() != long {
		t.Errorf("the paragraph lays out as %d stretches joining to %d bytes, want 10 or more joining to its %d", len(d.rows), joined.Len(), len(long))
	}
	word := strings.Repeat("x", 3*paragraphRunes)
	rows := Build([]Block{para(word)}).rows
	if len(rows) != 3 || rowText(t, rows[0]) != word[:paragraphRunes] {
		t.Errorf("a word of %d runes lays out as %d stretches", len(word), len(rows))
	}
}

// A table lays out as its header and its rows, sharing columns whose
// shares fill the width; a cell past the columns is dropped and an
// empty table lays out nothing.
func TestATableLaysOutRowByRow(t *testing.T) {
	d := Build([]Block{Table{
		Align:  []Align{AlignStart, AlignEnd},
		Header: []Inline{text("name"), text("size")},
		Rows:   [][]Inline{{text("a"), text("1")}, {text("b")}},
	}})
	if len(d.rows) != 3 {
		t.Fatalf("a table of a header and two rows lays out as %d rows", len(d.rows))
	}
	head := d.rows[0].content.(tableRow)
	sum := 0.0
	for _, s := range head.columns.shares {
		sum += s
	}
	if !head.header || len(head.cells) != 2 || sum < 0.999 || sum > 1.001 || head.columns.align[1] != AlignEnd {
		t.Errorf("the header lays out as %+v with shares summing to %v", head, sum)
	}
	if short := d.rows[2].content.(tableRow); short.header || short.columns != head.columns || len(short.cells[1]) != 0 {
		t.Errorf("a short row lays out as %+v", short)
	}
	if n := Build([]Block{Table{}}).Rows(); n != 0 {
		t.Errorf("an empty table lays out %d rows", n)
	}
}

// A code block's language names its highlighter by its first word; an
// unknown or missing language falls to what the text gives away, and
// prose gives away nothing, so it shows plain.
func TestACodeBlocksLanguageNamesItsHighlighter(t *testing.T) {
	for _, lang := range []string{"go", "json", "sh", "go linenums"} {
		if highlighterFor(Code{Text: "x", Language: lang}) == nil {
			t.Errorf("a block tagged %q has no highlighter", lang)
		}
	}
	for _, lang := range []string{"", "nonesuch"} {
		if h := highlighterFor(Code{Text: "plain words, nothing more", Language: lang}); h != nil {
			t.Errorf("prose tagged %q highlights as %T", lang, h)
		}
	}
}
