package richtext

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// typeInto types keys at the end of the document src, Enter for a newline,
// as an editor that reads Markdown while it is typed does.
func typeInto(src, keys string) (Doc, Pos) {
	d := ReadMarkdown(src)
	at := d.End()
	st := d.TypingStyle(at)
	for _, r := range keys {
		if r == '\n' {
			if made, ok := d.TypedLine(at); ok {
				d, at, st = made.Doc, made.At, made.Style
				continue
			}
			d, at = d.Break(at, at, st)
			continue
		}
		d, at = d.InsertText(at, at, string(r), st)
		if made, ok := d.TypedAt(at); ok {
			d, at, st = made.Doc, made.At, made.Style
		}
	}
	return d, at
}

func TestTypingMarkdownFormatsIt(t *testing.T) {
	for _, tc := range []struct{ name, src, keys, want string }{
		{"a heading", "", "## Plans", "## Plans\n"},
		{"seven marks are no heading", "", "####### x", "####### x\n"},
		{"a bullet and the next", "", "- a\nb", "- a\n- b\n"},
		{"a list left by an empty item", "", "- a\n\nb", "- a\n\nb\n"},
		{"numbers", "", "3. a\nb", "3. a\n4. b\n"},
		{"a task", "", "[ ] a\nb", "- [ ] a\n- [ ] b\n"},
		{"a task done in a list", "", "- [x] a", "- [x] a\n"},
		{"a quote", "", "> a", "> a\n"},
		{"bold", "", "a **b c** d", "a **b c** d\n"},
		{"bold by underscores", "", "__b__ d", "**b** d\n"},
		{"italic", "", "a *b* c", "a *b* c\n"},
		{"struck", "", "~~b~~ c", "~~b~~ c\n"},
		{"code", "", "run `go *test*` now", "run `go *test*` now\n"},
		{"italic in bold", "", "**a *b* c** d", "**a *b* c** d\n"},
		{"an underscore in a word", "", "snake_case_name x", "snake_case_name x\n"},
		{"stars with nothing between", "", "2 * 3 * 4", "2 * 3 * 4\n"},
		{"a link", "", "see [here](https://a.example/b) now", "see [here](https://a.example/b) now\n"},
		{"a note", "", "see [[Plans]] now", "see [[Plans]] now\n"},
		{"a picture", "", "![cat](cat.png)", "![cat](cat.png)\n"},
		{"code between fences", "", "```go\nif x {\n\ty()\n\n\nafter", "```go\nif x {\n\ty()\n\t\n\t\n\tafter\n```\n"},
		{"a fold", "", ">> More\ninside\n\nafter", "<details open>\n<summary>More</summary>\n\ninside\n\n</details>\n\nafter\n"},
		{"a note", "", "[!note]\nmind the gap", "> [!NOTE]\n> mind the gap\n"},
		{"the headings", "", "[toc]\nafter", "[TOC]\n\nafter\n"},
		{"a rule", "", "---\nafter", "---\n\nafter\n"},
		{"a table", "", "|a|b|\nc", "| a   | b   |\n| --- | --- |\n| c   |     |\n"},
		{"nothing in code", "```\nx\n```\n", "**b**", "```\nx**b**\n```\n"},
		{"a marker inside a line", "a", " - b", "a - b\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, _ := typeInto(tc.src, tc.keys)
			if got := d.Markdown(); strings.TrimRight(got, "\n") != strings.TrimRight(tc.want, "\n") {
				t.Errorf("typing %q writes\n%s\nwant\n%s", tc.keys, got, tc.want)
			}
		})
	}
}

func FuzzTyping(f *testing.F) {
	f.Add("- a\n", "**b** `c` [[d]]\n```\nx")
	f.Add("|a|\n|-|\n|b|\n", "# x\n---\n|c|\n![a](b) [x](y)")
	f.Fuzz(func(t *testing.T, src, keys string) {
		if !utf8.ValidString(src) || !utf8.ValidString(keys) || len(keys) > 60 {
			t.Skip()
		}
		d, at := typeInto(src, keys)
		if at != d.Clamp(at) {
			t.Fatalf("typing %q in %q leaves the caret at %v, outside the document", keys, src, at)
		}
		if got := New(d.all()...); !got.Equal(d) {
			t.Fatalf("typing %q in %q leaves a document no reader makes", keys, src)
		}
	})
}
