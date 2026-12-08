package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// listDoc is a Word document numbering its paragraphs: a two-level list
// ("1." then "1.a)") on abstract list 0 with a hanging indent, a third
// level of Symbol bullets, a second list on the same abstract list
// starting at 5, a heading style numbered "Chapter I" by its style, a
// paragraph taking its numbering away with numId 0, and a level-one
// paragraph after a plain one, which counts on.
func listDoc(t *testing.T) []byte {
	t.Helper()
	lvl := func(at, format, text, ind, extra string) string {
		return `<w:lvl w:ilvl="` + at + `"><w:start w:val="1"/><w:numFmt w:val="` + format + `"/><w:lvlText w:val="` + text + `"/>` + extra +
			`<w:pPr><w:ind ` + ind + `/></w:pPr></w:lvl>`
	}
	numbering := `<w:numbering ` + wordNS + `>` +
		`<w:abstractNum w:abstractNumId="0">` + lvl("0", "decimal", "%1.", `w:left="720" w:hanging="360"`, "") +
		lvl("1", "lowerLetter", "%1.%2)", `w:left="1440" w:hanging="720"`, "") +
		lvl("2", "bullet", "", `w:left="2160" w:hanging="360"`, `<w:rPr><w:rFonts w:ascii="Symbol" w:hAnsi="Symbol"/></w:rPr>`) + `</w:abstractNum>` +
		`<w:abstractNum w:abstractNumId="1">` + lvl("0", "upperRoman", "Chapter %1", `w:left="0" w:hanging="0"`, `<w:suff w:val="space"/>`) + `</w:abstractNum>` +
		`<w:num w:numId="1"><w:abstractNumId w:val="0"/></w:num>` +
		`<w:num w:numId="2"><w:abstractNumId w:val="0"/><w:lvlOverride w:ilvl="0"><w:startOverride w:val="5"/></w:lvlOverride></w:num>` +
		`<w:num w:numId="3"><w:abstractNumId w:val="1"/></w:num></w:numbering>`
	styles := `<w:styles ` + wordNS + `><w:style w:type="paragraph" w:styleId="Chapter"><w:name w:val="Chapter"/>` +
		`<w:pPr><w:numPr><w:numId w:val="3"/></w:numPr></w:pPr></w:style></w:styles>`
	item := func(num, level, text string) string {
		return `<w:p><w:pPr><w:numPr><w:ilvl w:val="` + level + `"/><w:numId w:val="` + num + `"/></w:numPr></w:pPr><w:r><w:t>` + text + `</w:t></w:r></w:p>`
	}
	styled := func(style, pPr, text string) string {
		return `<w:p><w:pPr><w:pStyle w:val="` + style + `"/>` + pPr + `</w:pPr><w:r><w:t>` + text + `</w:t></w:r></w:p>`
	}
	body := styled("Chapter", "", "Start") + item("1", "0", "One") + item("1", "1", "Sub") + item("1", "1", "Subtwo") + item("1", "2", "Dot") +
		item("1", "0", "Two") + item("1", "1", "Again") + `<w:p><w:r><w:t>Plain</w:t></w:r></w:p>` + item("1", "0", "Three") +
		item("2", "0", "Five") + styled("Chapter", `<w:numPr><w:numId w:val="0"/></w:numPr>`, "Unnumbered") + styled("Chapter", "", "Next")
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml": `<w:document ` + wordNS + `><w:body>` + body +
			`<w:sectPr><w:pgSz w:w="4320" w:h="4320"/><w:pgMar w:top="0" w:right="0" w:bottom="0" w:left="0"/></w:sectPr></w:body></w:document>`,
		"word/numbering.xml": numbering,
		"word/styles.xml":    styles,
	})
}

// A Word document's lists number their paragraphs as Word does: each
// level in its format through its level text, a lower level starting
// again after a higher one, a list counting on past a paragraph not in
// it, a second list on the same abstract list starting where it says, a
// style numbering its paragraphs, numId 0 numbering nothing, and Symbol
// bullets as the bullets they look like. A number hangs in the indent
// its level gives, the text at the indent. The page draws as its golden.
func TestAWordDocumentsListsNumberAsWordDoes(t *testing.T) {
	d, err := Load(listDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := pageText(t, d, 0)
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(plain), "\n") {
		lines = append(lines, strings.Join(strings.Fields(l), " "))
	}
	want := []string{"Chapter I Start", "1. One", "1.a) Sub", "1.b) Subtwo", "• Dot", "2. Two", "2.a) Again", "Plain", "3. Three", "5. Five", "Unnumbered", "Chapter II Next"}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Errorf("the paragraphs read\n%q\nwant\n%q", lines, want)
	}
	at := wordsAt(t, d, 0)
	if one, n := at["One"], at["1."]; one.X0 < 47 || one.X0 > 49 || n.X0 < 23 || n.X0 > 25 {
		t.Errorf("the first item's number starts at %g and its text at %g, want 24 and 48: hanging 24 into its 48 indent", n.X0, one.X0)
	}
	if sub := at["Sub"]; sub.X0 < 95 || sub.X0 > 97 {
		t.Errorf("the second level's text starts at %g, want at its 96 indent", sub.X0)
	}
	golden.Check(t, "testdata", "docx-lists", pageImage(t, d, 0), golden.Tolerance{})
}

// Word writes numbers in its formats: letters doubling past Z, Roman
// numerals, ordinals, zero-padded decimals, and none at all.
func TestWordNumbersAreWrittenInTheirFormats(t *testing.T) {
	for _, c := range []struct {
		format string
		n      int
		want   string
	}{
		{"decimal", 12, "12"}, {"lowerLetter", 1, "a"}, {"upperLetter", 27, "AA"}, {"lowerLetter", 53, "aaa"},
		{"upperRoman", 14, "XIV"}, {"lowerRoman", 4, "iv"}, {"ordinal", 12, "12th"}, {"ordinal", 22, "22nd"},
		{"decimalZero", 7, "07"}, {"decimalZero", 12, "12"}, {"none", 3, ""}, {"chineseCounting", 3, "3"},
	} {
		if got := wordNumber(c.format, c.n); got != c.want {
			t.Errorf("%d in %s is %q, want %q", c.n, c.format, got, c.want)
		}
	}
}
