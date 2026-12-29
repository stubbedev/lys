package richtext

import "testing"

// after is the place after the text s in d.
func after(t *testing.T, d Doc, s string) Pos {
	t.Helper()
	for i, b := range d.all() {
		text := []rune(b.Text())
		want := []rune(s)
		for o := 0; o+len(want) <= len(text); o++ {
			if string(text[o:o+len(want)]) == s {
				return Pos{Block: i, Offset: o + len(want)}
			}
		}
	}
	t.Fatalf("%q is nowhere in the document", s)
	return Pos{}
}

const smallTable = "| a | b |\n|:--|--:|\n| c | d |\n"

func TestEditsWriteTheirMarkdown(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		edit      func(t *testing.T, d Doc) Doc
		want      string
	}{
		{"a list item indents under the one before", "- a\n- b\n- c\n", func(t *testing.T, d Doc) Doc {
			d, ok := d.Indent(after(t, d, "b"), after(t, d, "b"))
			if !ok {
				t.Error("it does not")
			}
			return d
		}, "- a\n  - b\n- c\n"},
		{"the first item does not", "- a\n- b\n", func(t *testing.T, d Doc) Doc {
			d, ok := d.Indent(Pos{}, Pos{})
			if ok {
				t.Error("it does")
			}
			return d
		}, "- a\n- b\n"},
		{"an item goes with what stands in it", "- a\n- b\n  - c\n", func(t *testing.T, d Doc) Doc {
			d, _ = d.Indent(after(t, d, "b"), after(t, d, "b"))
			return d
		}, "- a\n  - b\n    - c\n"},
		{"an item goes back out", "- a\n  - b\n", func(t *testing.T, d Doc) Doc {
			d, _ = d.Unindent(after(t, d, "b"), after(t, d, "b"))
			return d
		}, "- a\n- b\n"},
		{"bold keeps the quote", "> a b\n", func(t *testing.T, d Doc) Doc {
			return d.ToggleMarks(Pos{}, after(t, d, "a"), Bold)
		}, "> **a** b\n"},
		{"Enter before a heading makes room above", "# a\n", func(_ *testing.T, d Doc) Doc {
			d, _ = d.Break(Pos{}, Pos{}, Style{})
			d, _ = d.InsertText(Pos{}, Pos{}, "x", Style{})
			return d
		}, "x\n\n# a\n"},
		{"Enter in code keeps the indent", "```\n\tx\n```\n", func(t *testing.T, d Doc) Doc {
			d, at := d.Break(after(t, d, "x"), after(t, d, "x"), Style{})
			d, _ = d.InsertText(at, at, "y", Style{})
			return d
		}, "```\n\tx\n\ty\n```\n"},
		{"formatted text is bare in code", "```\nx\n```\n", func(t *testing.T, d Doc) Doc {
			d, _ = d.Replace(after(t, d, "x"), after(t, d, "x"), ReadMarkdown("**b**\n\n- c\n"))
			return d
		}, "```\nxb\nc\n```\n"},
		{"two blocks stay in a table's cell", smallTable, func(t *testing.T, d Doc) Doc {
			d, _ = d.Replace(after(t, d, "c"), after(t, d, "c"), ReadMarkdown("**x**\n\ny\n"))
			return d
		}, "| a        | b   |\n| :------- | --: |\n| c**x** y | d   |\n"},
		{"a deletion over a table's edge leaves the table whole", smallTable + "\nafter\n", func(t *testing.T, d Doc) Doc {
			d, _ = d.Delete(after(t, d, "c"), after(t, d, "af"))
			return d
		}, "| a   | b   |\n| :-- | --: |\n| c   |     |\n\nter\n"},
		{"a row", smallTable, func(t *testing.T, d Doc) Doc {
			d, at, _ := d.InsertRow(after(t, d, "c"))
			d, _ = d.InsertText(at, at, "x", Style{})
			return d
		}, "| a   | b   |\n| :-- | --: |\n| c   | d   |\n| x   |     |\n"},
		{"a column", smallTable, func(t *testing.T, d Doc) Doc {
			d, at, _ := d.InsertColumn(after(t, d, "a"))
			d, _ = d.InsertText(at, at, "x", Style{})
			return d
		}, "| a   | x   | b   |\n| :-- | --- | --: |\n| c   |     | d   |\n"},
		{"a column less", smallTable, func(t *testing.T, d Doc) Doc {
			d, _, _ = d.DeleteColumn(after(t, d, "a"))
			return d
		}, "| b   |\n| --: |\n| d   |\n"},
		{"every row less", smallTable, func(t *testing.T, d Doc) Doc {
			d, at, _ := d.DeleteRow(after(t, d, "c"))
			d, _, _ = d.DeleteRow(at)
			return d
		}, "\n"},
		{"a column centered", smallTable, func(t *testing.T, d Doc) Doc {
			d, _ = d.AlignColumn(after(t, d, "a"), AlignCenter)
			return d
		}, "| a   | b   |\n| :-: | --: |\n| c   | d   |\n"},
		{"lines made code are one block", "a\n\n**b**\n", func(_ *testing.T, d Doc) Doc {
			return d.SetKind(Pos{}, d.End(), Code)
		}, "```\na\nb\n```\n"},
		{"code made text is a line a block", "```\na\nb\n```\n", func(_ *testing.T, d Doc) Doc {
			return d.SetKind(Pos{}, d.End(), Bullet)
		}, "- a\n- b\n"},
		{"code pasted in an empty line takes it", "a\n", func(_ *testing.T, d Doc) Doc {
			d, at := d.Below(0)
			d, _ = d.Replace(at, at, ReadMarkdown("```go\nx\n```\n"))
			return d
		}, "a\n\n```go\nx\n```\n"},
		{"part of a list copied keeps its nesting", "- a\n  - b\n    - c\n", func(t *testing.T, d Doc) Doc {
			return d.Slice(Pos{Block: 1}, after(t, d, "c"))
		}, "- b\n  - c\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := tc.edit(t, ReadMarkdown(tc.src))
			checkReadsBack(t, d, "edited")
			if got := d.Markdown(); got != tc.want {
				t.Errorf("writes\n%s\nwant\n%s", got, tc.want)
			}
		})
	}
}

func TestEveryKindOfBlockReadsBackFromHTML(t *testing.T) {
	const src = "# One\n\n###### Six\n\n- a\n  - b\n    1. c\n- [x] done\n- [ ] open\n\n> quoted\n\n```go\nx\n\ty\n```\n\n---\n\n| a | b |\n|---|---|\n| **c** | d |\n\n~~gone~~ `code`\n"
	d := ReadMarkdown(src)
	back, err := ParseHTML(d.HTML())
	if err != nil {
		t.Fatal(err)
	}
	if got, want := canonical(back), canonical(d); !sameBlocks(got, want) {
		t.Errorf("from HTML\n%s\nwant\n%s", back.Markdown(), d.Markdown())
	}
}

func TestRenameLinkPutsATitleWhereTheAddressShows(t *testing.T) {
	const address, title = "https://a.example/x", "A page"
	link, err := ParseLink(address)
	if err != nil {
		t.Fatal(err)
	}
	shown := Span{Text: address, Style: Style{Link: link}}
	named := Span{Text: "here", Style: Style{Link: link}}
	d := New(Block{Spans: []Span{plain("see "), shown, plain(" now")}}, Block{Spans: []Span{named}})
	for _, tc := range []struct {
		name     string
		from, to int
	}{
		{"before the link", 2, 2},
		{"after the link", d.Block(0).Len(), len("see " + title + " now")},
	} {
		out, at := d.RenameLink(link, title, Pos{Offset: tc.from})
		if out.Text() != "see "+title+" now\nhere" || at != (Pos{Offset: tc.to}) {
			t.Errorf("%s: reads %q, the caret at %+v", tc.name, out.Text(), at)
		}
	}
	other, err := ParseLink("https://b.example")
	if err != nil {
		t.Fatal(err)
	}
	if out, _ := d.RenameLink(other, title, Pos{}); out.Text() != d.Text() {
		t.Errorf("another link's title changes the text to %q", out.Text())
	}
	if d.Block(0).Spans[1] != shown {
		t.Error("the document renamed changed too")
	}
}
