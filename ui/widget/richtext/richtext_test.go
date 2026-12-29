package richtext

import (
	"errors"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/urischeme"
)

func plain(s string) Span { return Span{Text: s} }

func marked(s string, m Marks) Span { return Span{Text: s, Style: Style{Marks: m}} }

func mustLink(t *testing.T, s string) Link {
	t.Helper()
	l, err := ParseLink(s)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func linkedSpan(t *testing.T, s, to string) Span {
	return Span{Text: s, Style: Style{Link: mustLink(t, to)}}
}

func TestALinkIsAWebOrMailAddressAndNothingElse(t *testing.T) {
	for in, want := range map[string]string{
		"https://example.org/a?b=c": "https://example.org/a?b=c",
		"HTTP://example.org":        "http://example.org",
		"mailto:ada@example.org":    "mailto:ada@example.org",
		"ada@example.org":           "mailto:ada@example.org",
		"example.org/path":          "https://example.org/path",
		"  example.org  ":           "https://example.org",
	} {
		if got := mustLink(t, in).String(); got != want {
			t.Errorf("ParseLink(%q) = %q, want %q", in, got, want)
		}
	}
	for _, in := range []string{"", "javascript:alert(1)", "file:///etc/passwd", "data:text/html,x", "word", urischeme.HTTP, urischeme.Mailto, "two words.org", "localhost:8080"} {
		if l, err := ParseLink(in); !errors.Is(err, ErrLink) {
			t.Errorf("ParseLink(%q) = %q, %v; want ErrLink", in, l, err)
		}
	}
}

func TestADocumentNormalisesItsBlocks(t *testing.T) {
	d := New(Block{Kind: Bullet, Spans: []Span{plain("a"), plain(""), plain("b\nc"), marked("d", Bold), marked("e", Bold)}})
	if d.Len() != 2 {
		t.Fatalf("a run with a line break makes %d blocks, want 2", d.Len())
	}
	if b := d.Block(0); b.Kind != Bullet || len(b.Spans) != 1 || b.Text() != "ab" {
		t.Errorf("the first block is %+v, want one bullet run \"ab\"", b)
	}
	if b := d.Block(1); b.Kind != Bullet || len(b.Spans) != 2 || b.Spans[1] != marked("de", Bold) {
		t.Errorf("the second block is %+v, want a bullet of \"c\" and bold \"de\"", b)
	}
	var zero Doc
	if zero.Len() != 1 || zero.Text() != "" || zero.End() != (Pos{}) {
		t.Errorf("the zero document is %d blocks reading %q", zero.Len(), zero.Text())
	}
}

func TestOffsetsAndPlacesMapBothWays(t *testing.T) {
	d := FromPlain("ab\n\ncdé")
	for o := range len([]rune(d.Text())) + 1 {
		if got := d.Offset(d.PosAt(o)); got != o {
			t.Errorf("offset %d maps to %+v and back to %d", o, d.PosAt(o), got)
		}
	}
	if p := d.PosAt(4); p != (Pos{Block: 2, Offset: 0}) {
		t.Errorf("offset 4 is %+v, want the third block's start", p)
	}
	if p := d.PosAt(99); p != d.End() {
		t.Errorf("an offset past the end is %+v, want the end %+v", p, d.End())
	}
	if p := d.Clamp(Pos{Block: 9, Offset: 9}); p != d.End() {
		t.Errorf("a place past the end clamps to %+v", p)
	}
}

func TestTypingAndDeletingEditTheText(t *testing.T) {
	d := FromPlain("hello world")
	d, at := d.InsertText(Pos{0, 5}, Pos{0, 5}, ",", Style{})
	if d.Text() != "hello, world" || at != (Pos{0, 6}) {
		t.Fatalf("typing reads %q with the caret at %+v", d.Text(), at)
	}
	d, at = d.Delete(Pos{0, 7}, Pos{0, 0})
	if d.Text() != "world" || at != (Pos{0, 0}) {
		t.Errorf("deleting a backward range reads %q, caret %+v", d.Text(), at)
	}
	d, at = d.InsertText(Pos{0, 2}, Pos{0, 2}, "x\ny", Style{Marks: Bold})
	if d.Text() != "wox\nyrld" || at != (Pos{1, 1}) || d.Block(0).Spans[1] != marked("x", Bold) {
		t.Errorf("typing two lines reads %q, caret %+v, blocks %+v", d.Text(), at, d.blocks)
	}
	d, at = d.Delete(Pos{0, 3}, Pos{1, 0})
	if d.Text() != "woxyrld" || at != (Pos{0, 3}) {
		t.Errorf("deleting a line break joins the lines into %q, caret %+v", d.Text(), at)
	}
}

func TestALineBreakInAListStartsAnotherItemAndAnEmptyItemLeavesTheList(t *testing.T) {
	d := New(Block{Kind: Bullet, Spans: []Span{plain("one")}})
	d, at := d.Break(Pos{0, 3}, Pos{0, 3}, Style{})
	if d.Len() != 2 || d.Block(1).Kind != Bullet || at != (Pos{1, 0}) {
		t.Fatalf("Enter at a list item's end makes %+v, caret %+v; want a second item", d.blocks, at)
	}
	d, at = d.Break(at, at, Style{})
	if d.Len() != 2 || d.Block(1).Kind != Paragraph || at != (Pos{1, 0}) {
		t.Errorf("Enter in an empty item makes %+v, caret %+v; want the item a paragraph", d.blocks, at)
	}
	h := New(Block{Kind: Heading2, Spans: []Span{plain("Title")}})
	h, _ = h.Break(Pos{0, 5}, Pos{0, 5}, Style{})
	if h.Block(1).Kind != Paragraph {
		t.Errorf("Enter after a heading starts a %v, want a paragraph", h.Block(1).Kind)
	}
	p := FromPlain("")
	p, _ = p.Break(Pos{}, Pos{}, Style{})
	if p.Len() != 2 {
		t.Errorf("Enter in an empty paragraph makes %d blocks, want 2", p.Len())
	}
}

func TestTypingTakesTheStyleBeforeTheCaretButDoesNotLengthenALink(t *testing.T) {
	l := mustLink(t, "example.org")
	d := New(Block{Spans: []Span{marked("bold", Bold), {Text: "link", Style: Style{Link: l}}, plain("tail")}})
	cases := []struct {
		at   int
		want Style
	}{
		{0, Style{Marks: Bold}},
		{2, Style{Marks: Bold}},
		{4, Style{Marks: Bold}},
		{6, Style{Link: l}},
		{8, Style{}},
		{12, Style{}},
	}
	for _, c := range cases {
		if got := d.TypingStyle(Pos{0, c.at}); got != c.want {
			t.Errorf("typing at %d takes %+v, want %+v", c.at, got, c.want)
		}
	}
	if s := FromPlain("").TypingStyle(Pos{}); s != (Style{}) {
		t.Errorf("typing in an empty document takes %+v", s)
	}
}

func TestMarksToggleOnARangeAndOffWhereItHoldsThemAll(t *testing.T) {
	d := FromPlain("one two\nthree")
	d = d.ToggleMarks(Pos{0, 4}, Pos{1, 3}, Bold)
	if got := d.MarksIn(Pos{0, 4}, Pos{1, 3}); got != Bold {
		t.Fatalf("the range holds %v after bolding, want bold", got)
	}
	if got := d.MarksIn(Pos{0, 0}, Pos{0, 7}); got != 0 {
		t.Errorf("a range half bold holds %v, want none", got)
	}
	d = d.ToggleMarks(Pos{0, 0}, Pos{0, 7}, Bold)
	if got := d.MarksIn(Pos{0, 0}, Pos{0, 7}); got != Bold {
		t.Errorf("bolding a half bold range leaves %v, want all bold", got)
	}
	d = d.ToggleMarks(Pos{0, 0}, Pos{1, 3}, Bold|Italic)
	d = d.ToggleMarks(Pos{0, 0}, Pos{1, 3}, Bold|Italic)
	if d.Formatted() {
		t.Errorf("toggling marks on and off leaves %+v formatted", d.blocks)
	}
	if got := d.MarksIn(Pos{0, 2}, Pos{0, 2}); got != 0 {
		t.Errorf("an empty range holds %v", got)
	}
}

func TestALinkIsSetFoundWholeAndTakenOff(t *testing.T) {
	d := FromPlain("see the site now")
	l := mustLink(t, "https://example.org")
	d = d.SetLink(Pos{0, 4}, Pos{0, 12}, l)
	got, from, to, ok := d.LinkAt(Pos{0, 6})
	if !ok || got != l || from != (Pos{0, 4}) || to != (Pos{0, 12}) {
		t.Fatalf("the link at 6 is %q from %+v to %+v (%v)", got, from, to, ok)
	}
	if _, _, _, ok := d.LinkAt(Pos{0, 12}); !ok {
		t.Error("the place right after a link finds no link")
	}
	if _, _, _, ok := d.LinkAt(Pos{0, 2}); ok {
		t.Error("plain text finds a link")
	}
	d = d.SetLink(from, to, Link{})
	if d.Formatted() {
		t.Errorf("unlinking leaves %+v", d.blocks)
	}
}

func TestKindsToggleOverTheBlocksOfARange(t *testing.T) {
	d := FromPlain("a\nb\nc")
	d = d.ToggleKind(Pos{0, 0}, Pos{1, 1}, Numbered)
	if k, ok := d.KindIn(Pos{0, 0}, Pos{1, 0}); !ok || k != Numbered || d.Block(2).Kind != Paragraph {
		t.Fatalf("numbering two lines makes %+v", d.blocks)
	}
	if _, ok := d.KindIn(Pos{0, 0}, Pos{2, 0}); ok {
		t.Error("blocks of two kinds read as one kind")
	}
	d = d.ToggleKind(Pos{1, 0}, Pos{0, 0}, Numbered)
	if d.Formatted() {
		t.Errorf("numbering numbered lines again leaves %+v", d.blocks)
	}
}

func TestASliceKeepsItsKindsAndMarksAndPastesBack(t *testing.T) {
	d := New(
		Block{Kind: Bullet, Spans: []Span{plain("one "), marked("two", Bold)}},
		Block{Quotes: 1, Spans: []Span{plain("three")}},
	)
	s := d.Slice(Pos{0, 4}, Pos{1, 2})
	if s.Len() != 2 || s.Block(0).Kind != Bullet || s.Block(0).Spans[0] != marked("two", Bold) || s.Block(1).Text() != "th" {
		t.Fatalf("the slice is %+v", s.blocks)
	}
	out, at := FromPlain("x").Replace(Pos{0, 1}, Pos{0, 1}, s)
	if out.Text() != "xtwo\nth" || out.Block(0).Kind != Paragraph || out.Block(1).Quotes != 1 || at != (Pos{1, 2}) {
		t.Errorf("pasting the slice makes %+v, caret %+v", out.blocks, at)
	}
}

func TestReplaceLastSwapsTheLastOccurrence(t *testing.T) {
	d := New(Block{Spans: []Span{marked("hi", Bold)}}, Block{Spans: []Span{plain("-- ")}}, Block{Spans: []Span{plain("Ada")}}, Block{Spans: []Span{plain("-- ")}}, Block{Spans: []Span{plain("Ada")}})
	d, ok := d.ReplaceLast("\n-- \nAda", "\n-- \nGrace\nHopper")
	if !ok || d.Text() != "hi\n-- \nAda\n-- \nGrace\nHopper" || !d.Formatted() {
		t.Fatalf("ReplaceLast makes %q (%v)", d.Text(), ok)
	}
	if _, ok := d.ReplaceLast("absent", "x"); ok {
		t.Error("ReplaceLast found what is not there")
	}
}

func TestPlainTextWritesListsQuotesAndLinks(t *testing.T) {
	d := New(
		Block{Kind: Heading2, Spans: []Span{plain("Plan")}},
		Block{Kind: Numbered, Spans: []Span{plain("first")}},
		Block{Kind: Numbered, Spans: []Span{plain("second")}},
		Block{Kind: Bullet, Spans: []Span{plain("item")}},
		Block{Kind: Numbered, Spans: []Span{plain("again")}},
		Block{Quotes: 1, Spans: []Span{plain("said")}},
		Block{Spans: []Span{plain("see "), linkedSpan(t, "the site", "example.org"), plain(", "), linkedSpan(t, "https://a.example", "https://a.example"), plain(" or "), linkedSpan(t, "ada@example.org", "ada@example.org")}},
	)
	want := "Plan\n1. first\n2. second\n- item\n1. again\n> said\nsee the site <https://example.org>, https://a.example or ada@example.org"
	if got := d.Plain(); got != want {
		t.Errorf("Plain =\n%s\nwant\n%s", got, want)
	}
	if p := FromPlain("a\n\nb"); p.Plain() != p.Text() {
		t.Errorf("plain paragraphs write %q, want their text %q", p.Plain(), p.Text())
	}
}

func TestHTMLWritesTheBlocksAndRunsEscaped(t *testing.T) {
	d := New(
		Block{Kind: Heading2, Spans: []Span{plain("A & B")}},
		Block{Spans: []Span{plain("x  <y>"), marked("b", Bold|Italic), linkedSpan(t, "l", `https://e.example/?a="1"&b=2`)}},
		Block{},
		Block{Kind: Bullet, Spans: []Span{plain("one")}},
		Block{Kind: Bullet, Spans: []Span{marked("two", Underline)}},
		Block{Quotes: 1, Spans: []Span{plain(" q")}},
	)
	want := `<html><body><h2>A &amp; B</h2><div>x &nbsp;&lt;y&gt;<b><i>b</i></b><a href="https://e.example/?a=&#34;1&#34;&amp;b=2">l</a></div><div><br></div>` +
		`<ul><li>one</li><li><u>two</u></li></ul>` + quoteTag + `<div>&nbsp;q</div></blockquote></body></html>`
	if got := d.HTML(); got != want {
		t.Errorf("HTML =\n%s\nwant\n%s", got, want)
	}
}

func TestHTMLHasNoLinkThatLeadsNowhereFromAPage(t *testing.T) {
	for to, there := range map[string]bool{"https://example.org/a": true, "mailto:ada@example.org": true, "route.md": false, "lys:note/a.md": false} {
		l, err := LinkTo(to)
		if err != nil {
			t.Fatal(err)
		}
		html := New(Block{Spans: []Span{{Text: "x", Style: Style{Link: l}}}}).HTML()
		if got := strings.Contains(html, `<a href="`+to+`">`); got != there {
			t.Errorf("a link to %s is written %t: %s", to, got, html)
		}
	}
}

func TestAPageOfHTMLIsAFileOfItsOwn(t *testing.T) {
	d := New(Block{Kind: Heading1, Spans: []Span{plain("Æble")}})
	got := d.Page("</title><script>")
	if !strings.HasPrefix(got, "<!DOCTYPE html>\n<html><head><meta charset=\"utf-8\"><title>&lt;/title&gt;&lt;script&gt;</title>") {
		t.Errorf("the page begins\n%s", got)
	}
	if !strings.HasSuffix(got, "</head><body><h1>Æble</h1></body></html>") {
		t.Errorf("the page ends\n%s", got)
	}
	if strings.Contains(d.HTML(), "<head>") {
		t.Errorf("HTML writes a page: %s", d.HTML())
	}
}

func TestHTMLReadsBackAsTheDocumentItWasWrittenFrom(t *testing.T) {
	d := New(
		Block{Kind: Heading2, Spans: []Span{plain("Plan")}},
		Block{Spans: []Span{plain("  two  spaces "), marked("bold", Bold), plain(" and "), {Text: "both", Style: Style{Marks: Italic | Underline, Link: mustLink(t, "example.org")}}}},
		Block{},
		Block{Kind: Numbered, Spans: []Span{plain("one")}},
		Block{Kind: Numbered},
		Block{Kind: Bullet, Spans: []Span{plain("dot")}},
		Block{Quotes: 1, Spans: []Span{plain("q1")}},
		Block{Quotes: 1, Spans: []Span{plain("q2")}},
		Block{Spans: []Span{plain("<&>")}},
	)
	got, err := ParseHTML(d.HTML())
	if err != nil {
		t.Fatal(err)
	}
	if !got.Equal(d) {
		t.Errorf("read back:\n%+v\nwant\n%+v", got.blocks, d.blocks)
	}
}

func TestHTMLFromElsewhereReadsAsItShows(t *testing.T) {
	in := `<html><head><title>t</title><style>p{}</style><script>x()</script></head><body>
<p>First   paragraph,
 <strong>strong</strong> and <span style="font-style: italic; font-weight:700">styled</span>.</p>
<p>Second<br>line<br></p>
<ul><li>a<ul><li>nested</li></ul></li></ul>
<blockquote><p>quoted</p></blockquote>
<h1>Head</h1>
<a href="javascript:evil()">not a link</a> <img src="x.png" alt="pic">
<table><tr><td>c1</td><td>c2</td></tr></table>
<pre>  keep
  lines</pre>
</body></html>`
	got, err := ParseHTML(in)
	if err != nil {
		t.Fatal(err)
	}
	want := New(
		Block{Spans: []Span{plain("First paragraph, "), marked("strong", Bold), plain(" and "), marked("styled", Bold|Italic), plain(".")}},
		Block{},
		Block{Spans: []Span{plain("Second")}},
		Block{Spans: []Span{plain("line")}},
		Block{},
		Block{Kind: Bullet, Spans: []Span{plain("a")}},
		Block{Kind: Bullet, Depth: 1, Spans: []Span{plain("nested")}},
		Block{Quotes: 1, Spans: []Span{plain("quoted")}},
		Block{},
		Block{Kind: Heading1, Spans: []Span{plain("Head")}},
		Block{Spans: []Span{plain("not a link")}},
		Block{Spans: []Span{plain("c1 c2")}},
		Block{Spans: []Span{plain("  keep")}},
		Block{Spans: []Span{plain("  lines")}},
	)
	if !got.Equal(want) {
		var b strings.Builder
		for i := range got.Len() {
			b.WriteString(got.Block(i).Text() + "|")
		}
		t.Errorf("read:\n%+v\n(%s)\nwant\n%+v", got.blocks, b.String(), want.blocks)
	}
}

func TestQuotesNestAroundEveryKindOfBlock(t *testing.T) {
	d := New(
		Block{Spans: []Span{plain("Yes.")}},
		Block{Quotes: 1, Spans: []Span{plain("one")}},
		Block{Quotes: 1},
		Block{Quotes: 1, Kind: Bullet, Spans: []Span{plain("item")}},
		Block{Quotes: 2, Kind: Bullet, Spans: []Span{plain("deeper")}},
		Block{Quotes: 2, Spans: []Span{marked("two", Bold)}},
		Block{Kind: Bullet, Spans: []Span{plain("mine")}},
	)
	if got, want := d.Plain(), "Yes.\n> one\n>\n> - item\n>> - deeper\n>> two\n- mine"; got != want {
		t.Errorf("plain:\n%s\nwant\n%s", got, want)
	}
	back, err := ParseHTML(d.HTML())
	if err != nil || !back.Equal(d) {
		t.Errorf("%s reads back as %+v, %v", d.HTML(), back.blocks, err)
	}
	if got := d.Quoted().Plain(); !strings.HasPrefix(got, "> Yes.\n>> one\n>>\n>> - item\n>>> - deeper") {
		t.Errorf("quoted once more:\n%s", got)
	}
}

func TestEnterOnAnEmptyLineLeavesTheListAndThenTheQuote(t *testing.T) {
	d := New(Block{Quotes: 2, Kind: Bullet})
	for i, want := range []Block{{Quotes: 2}, {}} {
		d, _ = d.Break(Pos{}, Pos{}, Style{})
		if d.Len() != 1 || !d.Block(0).Equal(want) {
			t.Fatalf("after %d breaks the line is %+v, want %+v", i+1, d.blocks, want)
		}
	}
	if d, _ = d.Break(Pos{}, Pos{}, Style{}); d.Len() != 2 {
		t.Errorf("a break in an empty line outside makes %d lines", d.Len())
	}
	if d, _ = New(Block{Quotes: 1, Spans: []Span{plain("ab")}}).Break(Pos{Offset: 1}, Pos{Offset: 1}, Style{}); d.Len() != 2 || d.Block(1).Quotes != 1 {
		t.Errorf("a break in a quoted line makes %+v, want two quoted lines", d.blocks)
	}
}

func TestQuotingTogglesTheLinesChosen(t *testing.T) {
	d := New(Block{Spans: []Span{plain("a")}}, Block{Quotes: 2, Kind: Bullet, Spans: []Span{plain("b")}}, Block{Spans: []Span{plain("c")}})
	from, to := Pos{}, Pos{Block: 1}
	d = d.ToggleQuote(to, from)
	if d.Block(0).Quotes != 1 || d.Block(1).Quotes != 2 || d.Block(2).Quotes != 0 || !d.QuotedIn(from, to) || d.QuotedIn(from, d.End()) {
		t.Fatalf("quoting two lines makes %+v", d.blocks)
	}
	if d = d.ToggleQuote(from, to); d.Block(0).Quotes+d.Block(1).Quotes != 0 || d.Block(1).Kind != Bullet {
		t.Errorf("quoting quoted lines makes %+v", d.blocks)
	}
}

func TestTrimmingTakesTheEmptyLinesAround(t *testing.T) {
	empty, a, b := Block{}, Block{Spans: []Span{plain("a")}}, Block{Spans: []Span{plain("b")}}
	if got := New(empty, Block{Spans: []Span{plain(" ")}}, a, empty, b, empty).Trimmed(); !got.Equal(New(a, empty, b)) {
		t.Errorf("trimmed to %+v", got.blocks)
	}
	if got := New(empty, empty).Trimmed(); got.Text() != "" || got.Len() != 1 {
		t.Errorf("empty lines trimmed to %+v", got.blocks)
	}
}

func TestWhatAPageHidesIsNotRead(t *testing.T) {
	got, err := ParseHTML(`<div style="display:none">preview <img src="cid:a"></div><p>shown</p>`)
	if err != nil || got.Text() != "shown" {
		t.Errorf("read %q, %v", got.Text(), err)
	}
}
