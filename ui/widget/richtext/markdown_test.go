package richtext

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// kitchen is a document of every kind of block, written as people write
// them.
const kitchen = `---
title: Kitchen
tags: [a, b]
---

# Title #

Setext too
==========

A paragraph that is
wrapped over lines with **bold**, __bold__, *it*, _it_, ~~gone~~, ` + "`code`" + `  
and a hard break, a [link](other.md "Title"), <https://a.example>, https://b.example/x_y_z.
<!-- a comment
over lines -->

* star
* [ ] open
* [x] done
    more of it

  a paragraph in the item

  ` + "```go title=x" + `
  func main() {}

  ` + "```" + `
  1) one
  2) two
     - deep
- # heading in an item
-
- > quote in an item
  > goes on

3. three
3. four

> quoted
lazily
>
> - item in a quote
>> deeper

| a | b \| c |
|---|:-:|
| 1 | **2** |
| 3 |

    indented code

    goes on

~~~
tildes
~~~

![A cat](cat picture.png)
![cat](cat.png)

<details>
<summary>More</summary>
</details>

[ref]: https://example.org
[^1]: a footnote

***
See [[Other note]] and [[Other note|it]] #tag @ada.
	`

func TestMarkdownReadsEveryKindOfBlock(t *testing.T) {
	type read struct {
		kind          Kind
		quotes, depth int
		starts        string
	}
	want := []read{
		{Source, 0, 0, "---\ntitle: Kitchen"},
		{Heading1, 0, 0, "Title"},
		{Heading1, 0, 0, "Setext too"},
		{Paragraph, 0, 0, "A paragraph that is wrapped over lines with bold, bold, it, it, gone, code\u2028and a hard break, a link, https://a.example, https://b.example/x_y_z."},
		{Source, 0, 0, "<!-- a comment"},
		{Bullet, 0, 0, "star"},
		{Task, 0, 0, "open"},
		{Task, 0, 0, "done more of it"},
		{Paragraph, 0, 1, "a paragraph in the item"},
		{Code, 0, 1, "func main() {}"},
		{Numbered, 0, 1, "one"},
		{Numbered, 0, 1, "two"},
		{Bullet, 0, 2, "deep"},
		{Bullet, 0, 0, ""},
		{Heading1, 0, 1, "heading in an item"},
		{Bullet, 0, 0, ""},
		{Bullet, 0, 0, ""},
		{Source, 0, 1, "> quote in an item\n> goes on"},
		{Numbered, 0, 0, "three"},
		{Numbered, 0, 0, "four"},
		{Paragraph, 1, 0, "quoted lazily"},
		{Bullet, 1, 0, "item in a quote"},
		{Paragraph, 2, 0, "deeper"},
		{Table, 0, 0, "a"},
		{Code, 0, 0, "indented code\n\ngoes on"},
		{Code, 0, 0, "tildes"},
		{Paragraph, 0, 0, "![A cat](cat picture.png) cat"},
		{Source, 0, 0, "<details>"},
		{Source, 0, 0, "[ref]: https://example.org"},
		{Rule, 0, 0, ""},
		{Paragraph, 0, 0, "See "},
	}
	d := ReadMarkdown(kitchen)
	for i := range max(len(want), len(d.blocks)) {
		switch {
		case i >= len(d.blocks):
			t.Errorf("block %d is missing, want %+v", i, want[i])
		case i >= len(want):
			t.Errorf("block %d is one too many: %+v %q", i, d.blocks[i].Kind, d.blocks[i].Text())
		default:
			b, w := d.blocks[i], want[i]
			if b.Kind != w.kind || b.Quotes != w.quotes || b.Depth != w.depth || !strings.HasPrefix(b.Text(), w.starts) {
				t.Errorf("block %d reads {%d %d %d %q}, want %+v", i, b.Kind, b.Quotes, b.Depth, b.Text(), w)
			}
		}
	}
}

func TestMarkdownIsWrittenBackAsItWasRead(t *testing.T) {
	for _, src := range []string{
		"", "\n", "\n\n", "a", "a\n", "a\r\nb\r\n\r\nc\r\n", "- a\n\n\n- b\n", "-\n\n  a", "- - a\n  - b", "-\ta\n\n\tb", ">", "> > a\n> b\nc",
		"```\nunclosed", "- ```\n  x\n- y", "a\n===\nb\n---", "- a\n  ---\n  b", "|a|\n|-|\n|b|c|", "\ta\n\n\n\tb\n", "<div>\n\nx", "\xff\xfe", "a\\", "*", "[a](", "`", "\r", "a\rb",
	} {
		if got := ReadMarkdown(src).Markdown(); got != src {
			t.Errorf("%q is written back as %q", src, got)
		}
	}
}

func FuzzMarkdownIsWrittenBackAsItWasRead(f *testing.F) {
	f.Add(kitchen)
	f.Fuzz(func(t *testing.T, src string) {
		if got := ReadMarkdown(src).Markdown(); got != src {
			t.Errorf("%q is written back as %q", src, got)
		}
	})
}

// canonical are the blocks of d as Markdown holds them: without the empty
// paragraphs and the numbers lists start at, their runs settled.
func canonical(d Doc) []Block {
	var out []Block
	for _, b := range nested(slices.Clone(d.all())) {
		if b.unseen() {
			continue
		}
		b = b.fresh()
		b.Start = 0
		switch {
		case b.Kind == Table:
			rows := b.grid()
			for i := range rows {
				for j := range rows[i] {
					rows[i][j] = bareLinks(settled(rows[i][j]))
				}
			}
			b = b.gridded(rows)
		case b.Kind.verbatim(), b.Thing() != NoThing:
		case b.Kind == Fold:
			b.Spans = joined(nil, Span{Text: strings.TrimSpace(b.Text())})
		default:
			if _, ok := b.Picture(); !ok {
				b.Spans = bareLinks(settled(b.Spans))
			}
		}
		out = append(out, b)
	}
	return nested(out)
}

func sameBlocks(a, b []Block) bool {
	return slices.EqualFunc(a, b, func(x, y Block) bool {
		if len(x.Spans) == 0 {
			x.Spans, y.Spans = x.Spans[:0], slices.Clip(y.Spans)
		}
		return x.Equal(y)
	})
}

// scramble makes n edits to d, each some a person makes.
func scramble(d Doc, rng *rand.Rand, n int) Doc {
	words := []string{"x", " ", "word", "*", "**", "_a_", "`", "# ", "- ", "1. ", "> ", "|", "[", "](", "<b>", "\\", "~~", "---", "===", "http://a.b", "```", "é", "&amp;", "!", "+", "a_b_c", "\n", "  ", string(LineBreak), "[ ] ", "[x]: y", "<div>"}
	pos := func() Pos {
		b := rng.IntN(d.Len())
		return Pos{Block: b, Offset: rng.IntN(d.Block(b).Len() + 1)}
	}
	near := func(p Pos) Pos {
		p.Offset += rng.IntN(6)
		if rng.IntN(5) == 0 {
			p.Block++
		}
		return d.Clamp(p)
	}
	for range n {
		p := pos()
		q := near(p)
		switch rng.IntN(16) {
		case 0, 1, 2:
			d, _ = d.InsertText(p, p, words[rng.IntN(len(words))], d.TypingStyle(p))
		case 3:
			d, _ = d.Delete(p, q)
		case 4:
			d = d.ToggleMarks(p, q, Marks(1<<rng.IntN(5)))
		case 5:
			d = d.ToggleKind(p, q, Kind(rng.IntN(int(Table))))
		case 6:
			d, _ = d.Break(p, p, Style{})
		case 7:
			d, _ = d.Indent(p, q)
		case 8:
			d, _ = d.Outdent(p)
		case 9:
			d = d.ToggleQuote(p, q)
		case 10:
			l, _ := LinkTo([]string{"a.md", "a b.md", "https://a.b/c", "x(y)", "mailto:a@b.c"}[rng.IntN(5)])
			d = d.SetLink(p, q, l)
		case 11:
			d = d.ToggleDone(p.Block)
		case 12:
			l, _ := NoteLink("Note")
			d = d.SetLink(p, q, l)
		case 13:
			d = d.ToggleKind(p, p, Fold)
		case 14:
			d, _ = d.Alerted(p, q, Alerts()[rng.IntN(len(Alerts()))])
		case 15:
			r := Blocks{From: p.Block, To: p.Block + 1}
			if to, ok := d.Step(d.Whole(r), 1); ok {
				d, _ = d.Move(d.Whole(r), to)
			}
		}
	}
	return d
}

func holdsSource(d Doc) bool {
	return slices.ContainsFunc(d.all(), func(b Block) bool { return b.Kind == Source })
}

// described is b in short, for a failure.
func described(b Block) string {
	var s strings.Builder
	fmt.Fprintf(&s, "kind %d quotes %d depth %d done %v language %q columns %v:", b.Kind, b.Quotes, b.Depth, b.Done, b.Language, b.Columns)
	for _, sp := range b.Spans {
		fmt.Fprintf(&s, " %q/%d/%q", sp.Text, sp.Style.Marks, sp.Style.Link.target)
	}
	return s.String()
}

func checkReadsBack(t *testing.T, d Doc, what string) {
	t.Helper()
	src := d.Markdown()
	back := ReadMarkdown(src)
	want, got := canonical(d), canonical(back)
	if sameBlocks(want, got) {
		return
	}
	for i := range max(len(want), len(got)) {
		var w, g Block
		if i < len(want) {
			w = want[i]
		}
		if i < len(got) {
			g = got[i]
		}
		if !sameBlocks([]Block{w}, []Block{g}) {
			t.Errorf("%s: block %d reads back as\n%s, want\n%s\nfrom\n%s", what, i, described(g), described(w), src)
			return
		}
	}
}

func TestAnEditedDocumentReadsBackAsItIs(t *testing.T) {
	src := kitchen[strings.Index(kitchen, "# Title"):strings.Index(kitchen, "<details>")]
	src = strings.NewReplacer("<!-- a comment\nover lines -->\n", "", "- > quote in an item\n  > goes on\n", "", "![A cat](cat picture.png)\n", "").Replace(src)
	d := ReadMarkdown(src)
	if holdsSource(d) {
		t.Fatal("the document holds Markdown as it stands, which reads back as anything")
	}
	for seed := range uint64(1500) {
		rng := rand.New(rand.NewPCG(seed, 1))
		checkReadsBack(t, scramble(d, rng, 1+rng.IntN(6)), "seed "+strconv.FormatUint(seed, 10))
		if t.Failed() {
			return
		}
	}
}

func TestOneEditChangesOnlyItsBlock(t *testing.T) {
	d := ReadMarkdown(kitchen)
	for i, b := range d.blocks {
		if b.Kind == Source || b.Kind == Rule {
			continue
		}
		at := Pos{Block: i, Offset: b.Len()}
		edited, _ := d.InsertText(at, at, "zq", Style{})
		got := edited.Markdown()
		start := 0
		for _, before := range d.blocks[:i] {
			start += len(before.written.before) + len(before.written.raw)
		}
		start += len(b.written.before)
		if got[:start] != kitchen[:start] {
			t.Errorf("an edit of block %d, %q, changes what stands before it:\n%s", i, b.Text(), got[:start])
		}
		rest := kitchen[start+len(b.written.raw):]
		if _, picture := b.Picture(); !picture && !strings.HasSuffix(got, rest) {
			t.Errorf("an edit of block %d, %q, changes what stands after it:\n%s", i, b.Text(), got[start:])
		}
		if !strings.Contains(got[start:len(got)-len(rest)], "zq") {
			t.Errorf("the edit of block %d, %q, is not written", i, b.Text())
		}
		if back, _ := edited.Delete(at, Pos{Block: i, Offset: b.Len() + 2}); back.Markdown() != kitchen && b.Kind != Table {
			if _, picture := b.Picture(); !picture {
				t.Errorf("block %d, %q, edited and put back is written otherwise", i, b.Text())
			}
		}
	}
}

func TestATaskTickedChangesItsBoxAlone(t *testing.T) {
	const src = "+ [ ] wrapped\n  over __lines__\n+ [X] b\n"
	d := ReadMarkdown(src).ToggleDone(0)
	if got, want := d.Markdown(), strings.Replace(src, "[ ]", "[x]", 1); got != want {
		t.Errorf("ticked:\n%s", got)
	}
	if got := d.ToggleDone(0).Markdown(); got != src {
		t.Errorf("ticked and unticked:\n%s", got)
	}
	if got := d.ToggleDone(1).Markdown(); !strings.HasSuffix(got, "+ [ ] b\n") {
		t.Errorf("unticked:\n%s", got)
	}
}

func FuzzAnEditedDocumentReadsBackAsItIs(f *testing.F) {
	f.Add("# a\n\n- b\n  - c\n\n|a|b|\n|-|-|\n|c|d|\n", uint64(1))
	f.Fuzz(func(t *testing.T, src string, seed uint64) {
		if !utf8.ValidString(src) || strings.ContainsRune(src, '\r') {
			t.Skip()
		}
		d := ReadMarkdown(src)
		checkReadsBack(t, d, "unedited")
		if holdsSource(d) {
			t.Skip()
		}
		rng := rand.New(rand.NewPCG(seed, 2))
		checkReadsBack(t, scramble(d, rng, 1+rng.IntN(4)), "edited")
	})
}
