package preview

import (
	"fmt"
	"image"
	"math"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	gast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/testbuild"
	uidoc "github.com/stubbedev/lys/ui/document"
	"github.com/stubbedev/lys/ui/widget"
)

// in is inline content of plain text.
func in(s string) uidoc.Inline { return uidoc.Inline{{Text: s}} }

// para is a paragraph of plain text.
func para(s string) uidoc.Paragraph { return uidoc.Paragraph{Text: in(s)} }

// item is a list item of blocks.
func item(bs ...uidoc.Block) uidoc.Item { return uidoc.Item{Blocks: bs} }

// mapsTo checks that src maps to want with no node kind unknown.
func mapsTo(t *testing.T, name, src string, want ...uidoc.Block) {
	t.Helper()
	got, unknown := markdownBlocks(src, false)
	if !reflect.DeepEqual(got, want) || len(unknown) != 0 {
		t.Errorf("%s: %q maps to\n%#v\n(unknown %v), want\n%#v", name, src, got, unknown, want)
	}
}

// Every kind of node goldmark gives maps onto the document's blocks and
// runs, with the destinations, levels, languages and alignments it
// carries; text reads as it does, escapes and references resolved.
func TestMarkdownMapsOntoTheDocument(t *testing.T) {
	link := func(text, dest string) uidoc.Run { return uidoc.Run{Text: text, Target: uidoc.Link{Destination: dest}} }
	cases := []struct {
		name, src string
		want      []uidoc.Block
	}{
		{"an ATX heading", "## Title *one*\n", []uidoc.Block{uidoc.Heading{Level: 2, Text: uidoc.Inline{{Text: "Title "}, {Text: "one", Style: uidoc.Emphasis}}}}},
		{"a paragraph's soft break", "a\nb\n", []uidoc.Block{para("a b")}},
		{"emphasis, strong and both", "*e* **s** ***b***\n", []uidoc.Block{uidoc.Paragraph{Text: uidoc.Inline{
			{Text: "e", Style: uidoc.Emphasis}, {Text: " "}, {Text: "s", Style: uidoc.Strong}, {Text: " "}, {Text: "b", Style: uidoc.Emphasis | uidoc.Strong},
		}}}},
		{"strikethrough", "~~gone~~\n", []uidoc.Block{uidoc.Paragraph{Text: uidoc.Inline{{Text: "gone", Style: uidoc.Strike}}}}},
		{"a code span", "`a<b`\n", []uidoc.Block{uidoc.Paragraph{Text: uidoc.Inline{{Text: "a<b", Style: uidoc.CodeSpan}}}}},
		{"a link", "[text](https://x.org)\n", []uidoc.Block{uidoc.Paragraph{Text: uidoc.Inline{link("text", "https://x.org")}}}},
		{"an autolink", "<https://a.org> <me@x.org>\n", []uidoc.Block{uidoc.Paragraph{Text: uidoc.Inline{link("https://a.org", "https://a.org"), {Text: " "}, link("me@x.org", "mailto:me@x.org")}}}},
		{"a bare link", "see https://b.org now\n", []uidoc.Block{uidoc.Paragraph{Text: uidoc.Inline{{Text: "see "}, link("https://b.org", "https://b.org"), {Text: " now"}}}}},
		{"an image", "![a cat](cat.png)\n", []uidoc.Block{uidoc.Picture{Destination: "cat.png", Text: uidoc.Inline{{Text: "a cat"}}}}},
		{"an image in a line", "see ![a cat](cat.png) here\n", []uidoc.Block{uidoc.Paragraph{Text: uidoc.Inline{
			{Text: "see "}, {Text: "a cat", Target: uidoc.Image{Destination: "cat.png"}}, {Text: " here"},
		}}}},
		{"an image described in emphasis", "![*a cat*](cat.png)\n", []uidoc.Block{uidoc.Picture{Destination: "cat.png", Text: uidoc.Inline{{Text: "a cat", Style: uidoc.Emphasis}}}}},
		{"an image in a quote", "> ![a cat](cat.png)\n", []uidoc.Block{uidoc.Quote{Blocks: []uidoc.Block{uidoc.Picture{Destination: "cat.png", Text: uidoc.Inline{{Text: "a cat"}}}}}}},
		{"a quote", "> said\n", []uidoc.Block{uidoc.Quote{Blocks: []uidoc.Block{para("said")}}}},
		{"a rule", "a\n\n***\n", []uidoc.Block{para("a"), uidoc.Rule{}}},
		{"an indented code block", "    code\n    more\n", []uidoc.Block{uidoc.Code{Text: "code\nmore\n"}}},
		{"an HTML block as its source", "<div>\n*x*\n</div>\n", []uidoc.Block{uidoc.Code{Text: "<div>\n*x*\n</div>\n", Language: "html"}}},
		{"inline HTML as written", "a <b>x</b> c\n", []uidoc.Block{para("a <b>x</b> c")}},
		{"a table", "| a | b | c |\n|:--|:-:|--:|\n| 1 | *2* | 3 |\n", []uidoc.Block{uidoc.Table{
			Align:  []uidoc.Align{uidoc.AlignStart, uidoc.AlignCenter, uidoc.AlignEnd},
			Header: []uidoc.Inline{in("a"), in("b"), in("c")},
			Rows:   [][]uidoc.Inline{{in("1"), {{Text: "2", Style: uidoc.Emphasis}}, in("3")}},
		}}},
		{"a task list", "- [ ] open\n- [x] done\n", []uidoc.Block{uidoc.List{Tight: true, Items: []uidoc.Item{
			{Task: uidoc.TaskOpen, Blocks: []uidoc.Block{para("open")}},
			{Task: uidoc.TaskDone, Blocks: []uidoc.Block{para("done")}},
		}}}},
		{"front matter as YAML", "---\ntitle: x\n---\n# H\n", []uidoc.Block{uidoc.Code{Text: "title: x\n", Language: "yaml"}, uidoc.Heading{Level: 1, Text: in("H")}}},
		{"a | line that is no table", "| not a table\n", []uidoc.Block{para("| not a table")}},
		{"a_b_c", "a_b_c\n", []uidoc.Block{para("a_b_c")}},
		{"an unclosed fence runs to the end", "```\na\n\nb", []uidoc.Block{uidoc.Code{Text: "a\n\nb\n"}}},
		{"four spaces after a paragraph", "para\n    lazy\n", []uidoc.Block{para("para lazy")}},
		{"a rule that is no front matter", "---\n\na\n", []uidoc.Block{uidoc.Rule{}, para("a")}},
	}
	for _, c := range cases {
		mapsTo(t, c.name, c.src, c.want...)
	}
}

// What the hand-written scanner got wrong, each read now as CommonMark
// and GitHub read it; every case fails against the scanner it replaced.
func TestMarkdownReadsAsCommonMark(t *testing.T) {
	mapsTo(t, "a list nests by structure: a continuation, a second paragraph and code in an item, a nested list",
		"1. one\n   continued\n\n   second\n\n       code\n2. two\n   - nested\n",
		uidoc.List{Ordered: true, Start: 1, Items: []uidoc.Item{
			item(para("one continued"), para("second"), uidoc.Code{Text: "code\n"}),
			item(para("two"), uidoc.List{Tight: true, Items: []uidoc.Item{item(para("nested"))}}),
		}})
	mapsTo(t, "an ordered list counts from its start", "3. a\n3. b\n",
		uidoc.List{Ordered: true, Start: 3, Tight: true, Items: []uidoc.Item{item(para("a")), item(para("b"))}})
	mapsTo(t, "a quote holds a heading, a list and a quote", "> # H\n> - x\n>\n> > nested\n",
		uidoc.Quote{Blocks: []uidoc.Block{
			uidoc.Heading{Level: 1, Text: in("H")},
			uidoc.List{Tight: true, Items: []uidoc.Item{item(para("x"))}},
			uidoc.Quote{Blocks: []uidoc.Block{para("nested")}},
		}})
	mapsTo(t, "setext headings", "Title\n=====\n\nSub\n---\n",
		uidoc.Heading{Level: 1, Text: in("Title")}, uidoc.Heading{Level: 2, Text: in("Sub")})
	mapsTo(t, "a fence keeps its language", "```go linenums\nx := 1\n```\n", uidoc.Code{Text: "x := 1\n", Language: "go"})
	mapsTo(t, "a fence closes only on one as long, of its kind", "````\n```\n~~~~\nstill code\n````\n", uidoc.Code{Text: "```\n~~~~\nstill code\n"})
	mapsTo(t, "hard line breaks", "a  \nb\\\nc\n", para("a\nb\nc"))
	mapsTo(t, "a reference link and its definition", "[text][ref]\n\n[ref]: https://r.org\n",
		uidoc.Paragraph{Text: uidoc.Inline{{Text: "text", Target: uidoc.Link{Destination: "https://r.org"}}}})
	mapsTo(t, "entities and escapes", "a &amp; b &#8212; c \\*d\\* &nosuch;\n", para("a & b — c *d* &nosuch;"))
	mapsTo(t, "emphasis by flanking delimiter runs", "*foo**bar**baz*\n",
		uidoc.Paragraph{Text: uidoc.Inline{{Text: "foo", Style: uidoc.Emphasis}, {Text: "bar", Style: uidoc.Emphasis | uidoc.Strong}, {Text: "baz", Style: uidoc.Emphasis}}})
}

// strange is a node kind the mapping does not know.
type strange struct{ gast.BaseBlock }

var kindStrange = gast.NewNodeKind("Strange")

func (*strange) Kind() gast.NodeKind     { return kindStrange }
func (*strange) Dump(src []byte, lv int) {}

// A node kind the mapping does not know shows as its source text in a
// paragraph and is named, so a goldmark that adds a kind is noticed.
func TestAnUnknownNodeShowsAsItsSource(t *testing.T) {
	m := mdMapper{src: []byte("odd text")}
	n := &strange{}
	n.Lines().Append(text.NewSegment(0, 8))
	got := m.appendBlock(nil, n)
	if !reflect.DeepEqual(got, []uidoc.Block{para("odd text")}) || len(m.unknown) != 1 || m.unknown[0] != "Strange" {
		t.Errorf("an unknown node maps to %#v naming %v", got, m.unknown)
	}
}

// specSample is a sample of the CommonMark spec's examples and GitHub's,
// by section.
var specSample = map[string][]string{
	"tabs":                   {"\tfoo\tbaz\t\tbim\n", "  - foo\n\n\tbar\n", ">\t\tfoo\n"},
	"thematic breaks":        {"***\n---\n___\n", " - - -\n", "Foo\n***\nbar\n"},
	"ATX headings":           {"# foo\n## foo\n###### foo\n", "####### foo\n", "#5 bolt\n", "### foo ###\n"},
	"setext headings":        {"Foo *bar*\n=========\n", "Foo\n---\n\nFoo\n-----\n", "> foo\n-----\n"},
	"indented code":          {"    a simple\n      indented code block\n", "  - foo\n\n    bar\n"},
	"fenced code":            {"```\n<\n >\n```\n", "~~~\naaa\n```\n~~~\n", "``` ruby startline=3\ndef foo(x)\n```\n", "```\n"},
	"HTML blocks":            {"<table><tr><td>\n<pre>\n**Hello**,\n</pre>\n</td></tr></table>\n", "<!-- foo -->*bar*\n*baz*\n", "<?php\necho '>';\n?>\n"},
	"link definitions":       {"[foo]: /url \"title\"\n\n[foo]\n", "[foo]:\n/url\n\n[foo]\n", "[foo]: /url\n"},
	"paragraphs":             {"aaa\n\nbbb\n", "  aaa\n bbb\n", "aaa     \nbbb     \n"},
	"block quotes":           {"> # Foo\n> bar\n> baz\n", "> foo\n---\n", ">\n> foo\n>  \n"},
	"list items":             {"1.  A paragraph\n    with two lines.\n\n        indented code\n\n    > A block quote.\n", "- one\n\n two\n", "10) foo\n    - bar\n"},
	"lists":                  {"- foo\n- bar\n+ baz\n", "1. foo\n2. bar\n3) baz\n", "- a\n- b\n\n- c\n"},
	"backslash escapes":      {"\\!\\\"\\#\\$\\%\\&\\'\\(\\)\\*\\+\\,\\-\\.\\/\\:\n", "foo\\\nbar\n", "`` \\[\\` ``\n"},
	"entity references":      {"&nbsp; &amp; &copy; &AElig; &Dcaron;\n", "&#35; &#1234; &#992; &#0;\n", "&#X22; &#XD06; &#xcab;\n"},
	"code spans":             {"`foo`\n", "`` foo ` bar ``\n", "`foo   bar \nbaz`\n"},
	"emphasis":               {"*foo bar*\n", "a * foo bar*\n", "_foo_bar_baz_\n", "**foo \"*bar*\" foo**\n", "*(**foo**)*\n"},
	"links":                  {"[link](/uri \"title\")\n", "[link](</my uri>)\n", "[a](<b)c>)\n", "[link [foo [bar]]](/uri)\n"},
	"images":                 {"![foo](/url \"title\")\n", "![foo *bar*][]\n\n[foo *bar*]: train.jpg \"train & tracks\"\n"},
	"autolinks":              {"<http://foo.bar.baz>\n", "<MAILTO:FOO@BAR.BAZ>\n", "<foo@bar.example.com>\n"},
	"raw HTML":               {"<a><bab><c2c>\n", "foo <!-- this is a --\ncomment - with hyphens -->\n", "<a href=\"foo\nbar\">\n"},
	"hard line breaks":       {"foo  \nbaz\n", "foo\\\nbaz\n", "*foo  \nbar*\n"},
	"tables (GitHub)":        {"| foo | bar |\n| --- | --- |\n| baz | bim |\n", "| f\\|oo  |\n| ------ |\n| b `\\|` az |\n", "| abc | def |\n| --- | --- |\n| bar |\n| bar | baz | boo |\n"},
	"task lists (GitHub)":    {"- [ ] foo\n- [x] bar\n", "- [x] foo\n  - [ ] bar\n  - [x] baz\n- [ ] bim\n"},
	"strikethrough (GitHub)": {"~~Hi~~ Hello, ~there~ world!\n", "This ~~has a\n\nnew paragraph~~.\n"},
	"autolinks (GitHub)":     {"www.commonmark.org\n", "Visit www.commonmark.org/help for more information.\n", "foo@bar.baz\n"},
}

// The spec's examples, section by section, map without a node kind the
// mapping does not know and without a panic.
func TestTheSpecsExamplesMap(t *testing.T) {
	for section, examples := range specSample {
		for _, src := range examples {
			if _, unknown := markdownBlocks(src, false); len(unknown) != 0 {
				t.Errorf("%s: %q meets kinds the mapping does not know: %v", section, src, unknown)
			}
		}
	}
}

// Malformed and adversarial Markdown parses at a cost linear in its
// size: four times the input allocates at most five times the bytes.
func TestAdversarialMarkdownCostsItsSize(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	for name, unit := range map[string]string{
		"deep quotes":         ">",
		"deep lists":          "- ",
		"brackets":            "[",
		"unbalanced emphasis": "*a **b ",
		"open links":          "[a](",
		"backticks":           "`a ``",
		"entities":            "&amp",
	} {
		cost := func(n int) uint64 {
			src := strings.Repeat(unit, n/len(unit)) + "x\n"
			return testbuild.Allocated(func() { markdownBlocks(src, false) }).Bytes
		}
		small, large := cost(4<<10), cost(16<<10)
		if large > 5*small+64<<10 {
			t.Errorf("%s: 16 KiB allocates %d bytes against %d for 4 KiB, more than linear", name, large, small)
		}
	}
}

// Raw HTML shows as the text it is, through the view too: nothing reads
// it as markup.
func TestRawHTMLShowsAsText(t *testing.T) {
	src := "<script>alert(1)</script>\n\nhi <img src=x onerror=y> <b>bold?</b>\n"
	mapsTo(t, "raw HTML", src,
		uidoc.Code{Text: "<script>alert(1)</script>\n", Language: "html"},
		para("hi <img src=x onerror=y> <b>bold?</b>"))
	h := newHarness(t)
	v := h.view(nil)
	showIn(t, h, v, "page.md", []byte(src))
	var texts []string
	for _, l := range allRichLabels(v) {
		texts = append(texts, l.Text())
	}
	if !strings.Contains(strings.Join(texts, "|"), "hi <img src=x onerror=y> <b>bold?</b>") {
		t.Errorf("the page shows %q, want its HTML as written", texts)
	}
}

// allRichLabels are the rich labels the Markdown view shows.
func allRichLabels(v *View) []*widget.RichLabel {
	var out []*widget.RichLabel
	var walk func(w widget.Widget)
	walk = func(w widget.Widget) {
		if l, ok := w.(*widget.RichLabel); ok && widget.RoleOf(l) != widget.RoleLabel {
			out = append(out, l)
		}
		if c, ok := w.(interface{ Children() []widget.Widget }); ok {
			for _, k := range c.Children() {
				walk(k)
			}
		}
	}
	walk(v.markdown.Widget())
	return out
}

// textsOf appends every text the blocks show.
func textsOf(dst []string, bs []uidoc.Block) []string {
	inline := func(in uidoc.Inline) {
		for _, r := range in {
			dst = append(dst, r.Text)
		}
	}
	for _, b := range bs {
		switch b := b.(type) {
		case uidoc.Heading:
			inline(b.Text)
		case uidoc.Paragraph:
			inline(b.Text)
		case uidoc.Picture:
			inline(b.Text)
		case uidoc.Quote:
			dst = textsOf(dst, b.Blocks)
		case uidoc.List:
			for _, it := range b.Items {
				dst = textsOf(dst, it.Blocks)
			}
		case uidoc.Code:
			dst = append(dst, b.Text)
		case uidoc.Table:
			for _, c := range b.Header {
				inline(c)
			}
			for _, row := range b.Rows {
				for _, c := range row {
					inline(c)
				}
			}
		}
	}
	return dst
}

// FuzzMarkdownMaps feeds the mapping arbitrary bytes: it never panics,
// and the text it shows holds no character the source does not, as
// written or as an escape or reference in it resolves, but the space a
// line break becomes and the replacement character.
func FuzzMarkdownMaps(f *testing.F) {
	for _, examples := range specSample {
		for _, src := range examples {
			f.Add([]byte(src))
		}
	}
	f.Add([]byte("---\na: b\n---\n# x"))
	f.Add([]byte("\x00\xff&#0;&#x110000;"))
	f.Fuzz(func(t *testing.T, src []byte) {
		for _, cut := range []bool{false, true} {
			blocks, _ := markdownBlocks(string(src), cut)
			allowed := map[rune]bool{' ': true, utf8.RuneError: true}
			for _, r := range string(src) {
				allowed[r] = true
			}
			for _, r := range plainText(src) {
				allowed[r] = true
			}
			for _, s := range textsOf(nil, blocks) {
				for _, r := range s {
					if !allowed[r] {
						t.Fatalf("%q (cut %v) shows %q, which it does not hold", src, cut, r)
					}
				}
			}
		}
	})
}

// markdownFiles writes files beside one another in a folder of their
// own, a Markdown file among them, and shows it: pictures a Markdown
// file names are read from the folder the file is in.
func showMarkdownDir(t *testing.T, h *harness, v *View, doc string, files map[string][]byte) string {
	t.Helper()
	dir := t.TempDir()
	for name, data := range files {
		writeFile(t, filepath.Join(dir, name), data)
	}
	path := writeFile(t, filepath.Join(dir, "README.md"), []byte(doc))
	h.show(v, path)
	lay(v.Root())
	return path
}

// A Markdown picture shows the picture itself: decoded through the
// pictures' budget, laid out at the page's width with its aspect ratio,
// its description its alt text. An image within a line keeps its
// description there, and one whose file is missing, unreadable or past
// the budget shows its description alone.
func TestAMarkdownPictureShowsThePicture(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	showMarkdownDir(t, h, v, "# Notes\n\n![a cat](cat.png)\n", map[string][]byte{"cat.png": pngData(t, gradient(160, 90))})
	blocks := v.markdown.Document().Blocks()
	if n := len(blocks); n != 2 {
		t.Fatalf("the Markdown lays out as %#v", blocks)
	}
	pic, ok := blocks[1].(uidoc.Picture)
	if !ok || pic.Image == nil || pic.Size != image.Pt(160, 90) || pic.Destination != "cat.png" {
		t.Fatalf("a picture maps to %#v, want its pixels and their size", blocks[1])
	}
	images := treetest.All[*widget.Image](v.markdown.Widget())
	if len(images) != 1 {
		t.Fatalf("the document shows %d pictures, want the one", len(images))
	}
	box := v.markdown.Scroll().AxisRange(widget.Column).Page
	b := images[0].Bounds()
	if b.W < v.cfg.Text.X-16 || b.H != int(math.Round(float64(b.W)*90.0/160.0)) {
		t.Errorf("a 160x90 picture shows at %v, want the page's width and its aspect ratio", b)
	}
	if st := widget.Describe(images[0]); st.Role != widget.RoleImage || st.Name != "a cat" {
		t.Errorf("the picture reads as %#v, want an image named by its description", st)
	}
	if box < 180 {
		t.Errorf("the view is %d px tall, too tall to tell the picture fits it", box)
	}
	for _, l := range allRichLabels(v) {
		if strings.Contains(l.Text(), "a cat") {
			t.Errorf("the description shows %q where the picture should be", l.Text())
		}
	}

	// A picture taller than the view scrolls with the document.
	v.Close()
	showMarkdownDir(t, h, v, "![a tower](tower.png)\n", map[string][]byte{"tower.png": pngData(t, gradient(100, 400))})
	if images := treetest.All[*widget.Image](v.markdown.Widget()); len(images) != 1 || images[0].Bounds().H <= v.cfg.Text.Y {
		t.Fatalf("a 100x400 picture shows as %v, want it taller than the %d px view", images, v.cfg.Text.Y)
	}
	before := treetest.All[*widget.Image](v.markdown.Widget())[0].Bounds().Y
	if !v.markdown.PageDown() {
		t.Error("a document of a picture taller than its view does not scroll")
	}
	lay(v.Root())
	if after := treetest.All[*widget.Image](v.markdown.Widget())[0].Bounds().Y; after >= before {
		t.Errorf("scrolling moved the picture from y=%d to y=%d, want it up with the document", before, after)
	}

	// An image within a line keeps its description where it stands.
	v.Close()
	showMarkdownDir(t, h, v, "see ![a cat](cat.png) here\n", map[string][]byte{"cat.png": pngData(t, gradient(160, 90))})
	if _, ok := v.markdown.Document().Blocks()[0].(uidoc.Paragraph); !ok || len(treetest.All[*widget.Image](v.markdown.Widget())) != 0 {
		t.Errorf("an image within a line maps to %#v, want the description in its text", v.markdown.Document().Blocks())
	}
	if held := h.src.Pictures.Held(); held != 0 {
		t.Errorf("the pictures no longer shown hold %d bytes", held)
	}
}

// A Markdown picture the preview cannot have shows its description and
// nothing else: one on a remote URL, which is never fetched, one whose
// file is missing, one that does not decode, and one past the budget.
func TestAMarkdownPictureThatCannotShowIsItsDescription(t *testing.T) {
	for _, c := range []struct {
		name  string
		doc   string
		files map[string][]byte
		fail  bool
	}{
		{name: "remote", doc: "![a cat](https://example.org/cat.png)\n"},
		{name: "missing", doc: "![a cat](gone.png)\n"},
		{name: "undecodable", doc: "![a cat](cat.png)\n", files: map[string][]byte{"cat.png": []byte("not a picture at all")}},
		{name: "past the budget", doc: "![a cat](cat.png)\n", files: map[string][]byte{"cat.png": pngData(t, gradient(400, 400))}, fail: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newHarness(t)
			if c.fail {
				h.src.Pictures = NewPictures(1 << 10)
			}
			v := h.view(nil)
			showMarkdownDir(t, h, v, c.doc, c.files)
			if v.Renderer() != Markdown {
				t.Fatalf("%s shows as %v", c.name, v.Renderer())
			}
			pic, ok := v.markdown.Document().Blocks()[0].(uidoc.Picture)
			if !ok || pic.Image != nil {
				t.Fatalf("%s maps to %#v, want the picture without pixels", c.name, pic)
			}
			if images := treetest.All[*widget.Image](v.markdown.Widget()); len(images) != 0 {
				t.Errorf("%s shows %d pictures", c.name, len(images))
			}
			var texts []string
			for _, l := range allRichLabels(v) {
				texts = append(texts, l.Text())
			}
			if !strings.Contains(strings.Join(texts, "|"), "a cat") {
				t.Errorf("%s shows %q, want its description", c.name, texts)
			}
		})
	}
}

// A Markdown file of many pictures opens at the view's cost: the rows it
// lays out are those near the view, not one per picture, and the
// pictures it decoded go when the view lets the file go.
func TestAMarkdownFileOfPicturesOpensAtTheViewsCost(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	var b strings.Builder
	for i := range 100 {
		fmt.Fprintf(&b, "![picture %d](cat.png)\n\n", i)
	}
	showMarkdownDir(t, h, v, b.String(), map[string][]byte{"cat.png": pngData(t, gradient(160, 90))})
	if v.Renderer() != Markdown {
		t.Fatalf("a file of pictures shows as %v", v.Renderer())
	}
	if rows, laid := v.markdown.Document().Rows(), v.markdown.Laid(); laid == 0 || laid > rows/4 {
		t.Errorf("the document lays %d rows out of %d, want those near the view", laid, rows)
	}
	if held := h.src.Pictures.Held(); held == 0 {
		t.Error("the pictures the document shows hold no bytes")
	}
	v.Close()
	if held := h.src.Pictures.Held(); held != 0 {
		t.Errorf("the pictures hold %d bytes once the view lets them go", held)
	}
}

func TestATurnedPhotoInMarkdownShowsUpright(t *testing.T) {
	h := newHarness(t)
	v := h.view(nil)
	showMarkdownDir(t, h, v, "![a phone](phone.jpg)\n", map[string][]byte{"phone.jpg": imagedecodetest.OrientedJPEG(t, gradient(60, 20), 6)})
	pic, ok := v.markdown.Document().Blocks()[0].(uidoc.Picture)
	if !ok || pic.Image == nil {
		t.Fatalf("the photo lays out as %#v", v.markdown.Document().Blocks())
	}
	if b := pic.Image.Bounds(); b.Dx() != 20 || b.Dy() != 60 || pic.Size != image.Pt(20, 60) {
		t.Errorf("a 60x20 photo turned once shows as %v of %v, want 20x60", b, pic.Size)
	}
}
