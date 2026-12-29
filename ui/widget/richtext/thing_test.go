package richtext

import (
	"slices"
	"strings"
	"testing"
)

const foldedNote = `# Trip

<details open>
<summary>What to bring &amp; why</summary>

- boots
  - laces

Two maps.

<DETAILS><summary>Deeper</summary>

> kept as it is

</DETAILS>

</details>

> [!WARNING]
> The path is closed.
>
> - at high tide

[TOC]

- item
  <details>
  <summary>In an item</summary>

  hidden

  </details>
- next

> <details>
> <summary>In a quote</summary>
>
> text
>
> </details>
`

func shape(d Doc) string {
	var lines []string
	for _, b := range d.all() {
		lines = append(lines, strings.Repeat("> ", b.Quotes)+strings.Repeat(". ", b.Depth)+map[Kind]string{Paragraph: "p", Bullet: "li", Fold: "fold", Callout: "callout", Contents: "toc", Source: "source", Heading1: "h1"}[b.Kind]+" "+strings.Trim(b.Text(), string(ObjectRune)))
	}
	return strings.Join(lines, "\n")
}

func TestFoldsAndCalloutsAreReadAsBlocks(t *testing.T) {
	d := ReadMarkdown(foldedNote)
	want := strings.Join([]string{
		"h1 Trip",
		"fold What to bring & why", ". li boots", ". . li laces", ". p Two maps.", ". fold Deeper", ". . source > kept as it is",
		"> callout ", "> p The path is closed.", "> li at high tide",
		"toc ",
		"li item", ". fold In an item", ". . p hidden", "li next",
		"> fold In a quote", "> . p text",
	}, "\n")
	if got := shape(d); got != want {
		t.Errorf("it reads as\n%s\nwant\n%s", got, want)
	}
	if got := d.Markdown(); got != foldedNote {
		t.Errorf("it is written back as\n%s", got)
	}
	checkReadsBack(t, d, "unedited")
	if got := d.Block(7).Thing(); got != WarningAlert {
		t.Errorf("the callout is %d", got)
	}
}

func TestWhatIsNoFoldStaysAsItIsWritten(t *testing.T) {
	for _, src := range []string{
		"<details>\n<summary>a</summary>\n\nno end\n",
		"<details>\n<summary>a <b>bold</b></summary>\n\nx\n\n</details>\n",
		"<details>\n<summary>a</summary>\nno Markdown\n</details>\n",
		"<details>\n\nx\n\n</details>\n",
		"</details>\n",
		"<details>",
	} {
		d := ReadMarkdown(src)
		if slices.ContainsFunc(d.all(), func(b Block) bool { return b.Kind == Fold }) || d.Block(0).Kind != Source {
			t.Errorf("%q reads as\n%s", src, shape(d))
		}
		if got := d.Markdown(); got != src {
			t.Errorf("%q is written back as %q", src, got)
		}
	}
	for src, want := range map[string]string{
		"[!NOTE]\n": "p [!NOTE]", "> [!OTHER]\n> x\n": "> p [!OTHER] x", "> a\n>\n> [!NOTE]\n": "> p a\n> p [!NOTE]", "[TOC] here\n": "p [TOC] here", "[TOC]\nhere\n": "p [TOC] here",
	} {
		if got := shape(ReadMarkdown(src)); got != want {
			t.Errorf("%q reads as\n%s\nwant\n%s", src, got, want)
		}
	}
}

func TestAFoldEndsWhereItsBlocksDo(t *testing.T) {
	d := ReadMarkdown("<details>\n<summary>a</summary>\n\nx\n\ny\n\n</details>\n\nz\n")
	out, _ := d.Unindent(Pos{Block: 2}, Pos{Block: 2})
	if got, want := out.Markdown(), "<details>\n<summary>a</summary>\n\nx\n\n</details>\n\ny\n\nz\n"; got != want {
		t.Errorf("a block taken out of it writes\n%s", got)
	}
	in, _ := d.Indent(Pos{Block: 3}, Pos{Block: 3})
	if got, want := in.Markdown(), "<details>\n<summary>a</summary>\n\nx\n\ny\n\nz\n\n</details>\n"; got != want {
		t.Errorf("a block taken into it writes\n%s", got)
	}
	bare := d.SetKind(Pos{}, Pos{}, Paragraph)
	if got, want := bare.Markdown(), "a\n\nx\n\ny\n\nz\n"; got != want {
		t.Errorf("without it is written\n%s", got)
	}
}

func TestAClosedFoldHidesWhatStandsInIt(t *testing.T) {
	d := ReadMarkdown("<details>\n<summary>a</summary>\n\nx\n\n<details open>\n<summary>b</summary>\n\ny\n\n</details>\n\n</details>\n\nz\n")
	if got := d.Hidden(); !slices.Equal(got, []bool{false, true, true, true, false}) {
		t.Errorf("hidden are %v", got)
	}
	open := d.SetOpen(0, true)
	if got := open.Hidden(); slices.Contains(got, true) {
		t.Errorf("open it hides %v", got)
	}
	if got, want := open.Markdown(), strings.Replace(d.Markdown(), "<details>", "<details open>", 1); got != want {
		t.Errorf("open it is written\n%s", got)
	}
	if got := d.SetOpen(2, false).Shown(3).Hidden(); slices.Contains(got, true) {
		t.Errorf("with the last block shown it hides %v", got)
	}
}

func TestCalloutsAreMadeChangedAndTakenAway(t *testing.T) {
	d := ReadMarkdown("a\n\nb\n")
	d, more := d.Alerted(Pos{Block: 1}, Pos{Block: 1}, TipAlert)
	if got := d.Markdown(); got != "a\n\n> [!TIP]\n> b\n" || more != 1 {
		t.Errorf("made it is %q, %d more", got, more)
	}
	d, more = d.Alerted(Pos{Block: 2}, Pos{Block: 2}, CautionAlert)
	if got := d.Markdown(); got != "a\n\n> [!CAUTION]\n> b\n" || more != 0 {
		t.Errorf("changed it is %q, %d more", got, more)
	}
	if got := d.ToggleQuote(Pos{Block: 1}, Pos{Block: 2}).Markdown(); got != "a\n\nb\n" {
		t.Errorf("taken away it is %q", got)
	}
}

func TestHeadingsAreAllButTheTitle(t *testing.T) {
	got := ReadMarkdown("# Title\n\n## a\n\n### b\n\n#\n\n## c\n\n# d\n").Headings()
	want := []Headed{{1, 0, "a"}, {2, 1, "b"}, {4, 0, "c"}, {5, 0, "d"}}
	if !slices.Equal(got, want) {
		t.Errorf("the headings are %+v, want %+v", got, want)
	}
}

func TestThingsReadBackFromHTML(t *testing.T) {
	d := ReadMarkdown("<details open>\n<summary>a & b</summary>\n\n- x\n\n</details>\n\n[TOC]\n\n## h\n")
	page := d.HTML()
	for _, want := range []string{"<details open><summary>a &amp; b</summary><ul><li>x</li></ul></details>", `<a href="#h3">h</a>`, `<h2 id="h3">h</h2>`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %s:\n%s", want, page)
		}
	}
	back, err := ParseHTML(page)
	if err != nil {
		t.Fatal(err)
	}
	if got := shape(back); !strings.HasPrefix(got, "fold a & b\n. li x\n") {
		t.Errorf("it reads back as\n%s", got)
	}
}
