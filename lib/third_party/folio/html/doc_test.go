package html

import (
	"encoding/binary"
	"image/color"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/cfb/cfbtest"
	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/folio/html/wordtest"
)

// A Word 97–2003 document reads as Word lays it out: its heading style
// a heading, bold at 16 points; its runs bold and red where they say;
// a hyperlink field's result a link; a centred paragraph centred; a
// table row of two cells with its red borders; text in both pieces,
// Windows-1252 decoded; its section's page; its header numbering its
// page, its footer, and its footnote at the foot of the page. The page draws as its golden.
func TestAWordBinaryDocumentReads(t *testing.T) {
	d, err := Load(wordtest.Sample())
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind() != KindDOC {
		t.Errorf("the document is %v, want DOC", d.Kind())
	}
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	if b := p.Bounds(); b.X1 != 576*pxPerPoint || b.Y1 != 384*pxPerPoint {
		t.Errorf("the page is %gx%g, want its section's 576x384", b.X1/pxPerPoint, b.Y1/pxPerPoint)
	}
	plain, _ := pageText(t, d, 0)
	for _, want := range []string{"A Heading", "Plain then bold and red and a link.", "Centred", "Cell one", "Cell two", "Quoted “words”"} {
		if !strings.Contains(plain, want) {
			t.Errorf("the page reads %q, want %q in it", plain, want)
		}
	}
	if strings.Contains(plain, "HYPERLINK") {
		t.Errorf("the page reads %q, with a field's instruction", plain)
	}
	body, _ := d.Read(docBody)
	for _, want := range []string{`<h1 class="ds-1">`, `font-weight:bold">bold<`, `color:#ff0000">red<`, `<a href="https://example.com/">a link</a>`,
		`text-align:center`, `<td style="width:192px;border-top:1.33px solid #ff0000;border-left:1.33px solid #ff0000`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the document's markup lacks %q:\n%s", want, body)
		}
	}
	var links []string
	for _, l := range p.Links() {
		links = append(links, l.URI+"#"+l.Fragment)
	}
	if len(links) != 1 || links[0] != "https://example.com/#" {
		t.Errorf("the page links %q, want the field's hyperlink", links)
	}
	for _, want := range []string{"Page 1", "The footer", "1 A footnote."} {
		if !strings.Contains(plain, want) {
			t.Errorf("the page reads %q, want %q: the header numbers the page, the footer and the note show", plain, want)
		}
	}
	if strings.Contains(plain, "Page 9") {
		t.Errorf("the page reads %q, with the PAGE field's cached result", plain)
	}
	at := wordsAt(t, d, 0)
	if at["Page"].Y1 > 48 || at["footer"].Y0 < 384-48 {
		t.Errorf("the header lies %v and the footer %v, want them in the top and bottom margins", at["Page"], at["footer"])
	}
	if note := at["footnote."]; note.Y1 > 384-48 || note.Y1 < 384-48-24 {
		t.Errorf("the footnote lies %v, want it at the foot of the page's column, above the bottom margin at %d", note, 384-48)
	}
	golden.Check(t, "testdata", "doc-sample", pageImage(t, d, 0), golden.Tolerance{})
}

// A file that is not a Word 97 document, or is one of an older version
// or encrypted, is refused with the error that says so.
func TestAWordBinaryDocumentIsRefusedWhereItShould(t *testing.T) {
	good := wordtest.Sample()
	if _, err := Load(cfbtest.Build([]cfbtest.File{{Path: "Workbook", Data: []byte("not a document")}}, 9)); err == nil {
		t.Error("a compound file of no Word document loads")
	}
	if _, err := Load(good[:600]); err == nil {
		t.Error("a cut compound file loads")
	}
	for name, change := range map[string]func(wd []byte){
		"Word 95":   func(wd []byte) { binary.LittleEndian.PutUint16(wd[2:], 0x65) },
		"encrypted": func(wd []byte) { binary.LittleEndian.PutUint16(wd[10:], 0x0300) },
	} {
		wd := make([]byte, 7168)
		binary.LittleEndian.PutUint16(wd, 0xA5EC)
		binary.LittleEndian.PutUint16(wd[2:], 0xC1)
		change(wd)
		if _, err := Load(cfbtest.Build([]cfbtest.File{{Path: "WordDocument", Data: wd}}, 9)); err == nil || !strings.Contains(err.Error(), "unsupported") {
			t.Errorf("a %s document loads with %v, want unsupported", name, err)
		}
	}
}

// A Word 97 document, however damaged, opens or fails, and its pages lay
// out and draw.
func FuzzWordBinaryDocument(f *testing.F) {
	f.Add(wordtest.Sample())
	f.Add(listsAndPictureDoc(&testing.T{}))
	f.Add(reviewedDoc())
	f.Add(floatingDoc(&testing.T{}))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Load(data)
		if err != nil {
			return
		}
		for i := range min(d.NumPages(), 2) {
			if p, err := d.Page(i); err == nil {
				if _, err := p.ImageDPI(24); err != nil {
					continue
				}
			}
		}
	})
}

// listsAndPictureDoc is a Word 97 document of a numbered list of two
// levels, a Symbol-font bullet list, and a red picture 96 by 48 pixels in
// line.
func listsAndPictureDoc(t *testing.T) []byte {
	t.Helper()
	item := func(ilfo, ilvl int, text string) wordtest.Para {
		return wordtest.Para{Grpprl: wordtest.Grpprl(wordtest.Sprm(0x460B, wordtest.U16(ilfo)...), wordtest.Sprm(0x260A, byte(ilvl))),
			Runs: []wordtest.Run{{Text: text + "\r"}}}
	}
	return wordtest.Build(wordtest.Doc{
		Paras: []wordtest.Para{
			item(1, 0, "One"), item(1, 1, "Sub"), item(1, 1, "Subtwo"), item(1, 0, "Two"), item(2, 0, "Dot"),
			{Runs: []wordtest.Run{{Text: "Picture "}, {Text: "\x01", Picture: 1}, {Text: " here\r"}}},
		},
		Lists: []wordtest.List{
			{Levels: []wordtest.Level{
				{Format: 0, Text: "\x00.", Start: 1, Left: 720, Hanging: 360},
				{Format: 4, Text: "\x00.\x01)", Start: 1, Left: 1440, Hanging: 720},
			}},
			{Levels: []wordtest.Level{{Format: 23, Text: "", Left: 720, Hanging: 360, Font: 1, SymbolFont: true}}},
		},
		Pictures: []wordtest.Picture{{PNG: []byte(pngOf(t, 4, 4, color.NRGBA{255, 0, 0, 255})), W: 1440, H: 720}},
	})
}

// A Word 97 document's lists number their paragraphs through their list
// format overrides, each level in its format hung in its indent, a
// Symbol bullet as the bullet it looks like; and its picture shows in
// line at its size. The page draws as its golden.
func TestAWordBinaryDocumentsListsAndPictures(t *testing.T) {
	d, err := Load(listsAndPictureDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := pageText(t, d, 0)
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(plain), "\n") {
		lines = append(lines, strings.Join(strings.Fields(l), " "))
	}
	want := []string{"1. One", "1.a) Sub", "1.b) Subtwo", "2. Two", "• Dot", "Picture here"}
	if strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Errorf("the page reads %q, want %q", lines, want)
	}
	at := wordsAt(t, d, 0)
	if one, n := at["One"], at["1."]; one.X0 < 47+48 || one.X0 > 49+48 || n.X0 < 47+24 || n.X0 > 49+24 {
		t.Errorf("the first item's number starts %g and its text %g across, want 72 and 96: hung 24 into its 48 indent", n.X0, one.X0)
	}
	img := pageImage(t, d, 0)
	pic, here := at["Picture"], at["here"]
	if c := img.NRGBAAt(int(pic.X1)+10, int(pic.Y1)-6); c != (color.NRGBA{255, 0, 0, 255}) {
		t.Errorf("after Picture the page is %v, want the red picture", c)
	}
	if gap := here.X0 - pic.X1; gap < 96 || gap > 110 {
		t.Errorf("the picture takes %g across its line, want its 96 pixels", gap)
	}
	var media []string
	for _, it := range d.Manifest() {
		if strings.HasPrefix(it.Path, "media/") {
			media = append(media, it.Path+" "+it.Type)
		}
	}
	if len(media) != 1 || media[0] != "media/image1.png image/png" {
		t.Errorf("the manifest lists pictures %q, want the one PNG", media)
	}
	golden.Check(t, "testdata", "doc-lists", img, golden.Tolerance{})
}

// reviewedDoc is a Word 97 document titled "Ledger notes", reviewed by
// Alice and Bob: Alice's insertion, Bob's deletion, a plain paragraph,
// and Bob's comment on a sentence.
func reviewedDoc() []byte {
	ins := wordtest.Grpprl(wordtest.Sprm(0x0801, 1), wordtest.Sprm(0x4804, wordtest.U16(0)...))
	del := wordtest.Grpprl(wordtest.Sprm(0x0800, 1), wordtest.Sprm(0x4804, wordtest.U16(1)...))
	return wordtest.Build(wordtest.Doc{
		Title:    "Ledger notes",
		Revisers: []string{"Alice", "Bob"},
		Paras: []wordtest.Para{
			{Runs: []wordtest.Run{{Text: "Kept "}, {Text: "inserted ", Grpprl: ins}, {Text: "deleted", Grpprl: del}, {Text: "\r"}}},
			{Runs: []wordtest.Run{{Text: "Plain paragraph\r"}}},
			{Runs: []wordtest.Run{{Text: "Commented words\x05 then\r"}}},
		},
		Comments: []wordtest.Comment{{Author: "Bob", Paras: []wordtest.Para{{Runs: []wordtest.Run{{Text: "\x05A remark\r"}}}}}},
	})
}

// A Word 97 document shows its review as Word does with all markup: an
// insertion underlined and a deletion struck through in their authors'
// colours, a change bar beside the changed paragraph alone, and its
// comment in a balloon in a pane right of the page, beside its words,
// with its author's name; and it says its title.
func TestAWordBinaryDocumentShowsItsReview(t *testing.T) {
	d, err := Load(reviewedDoc())
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Metadata().Title; got != "Ledger notes" {
		t.Errorf("the document's title is %q, want Ledger notes", got)
	}
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	if b := p.Bounds(); b.X1 != (576+commentPane)*pxPerPoint {
		t.Errorf("the page is %g wide, want %d with the comment pane", b.X1/pxPerPoint, 576+commentPane)
	}
	body, _ := d.Read(docBody)
	for _, want := range []string{`color:#b5082e;text-decoration:underline">inserted <`, `color:#2e97d3;text-decoration:line-through">deleted<`,
		`<div class="change-bar"><p class="ds-0">Kept`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the document's markup lacks %q:\n%s", want, body)
		}
	}
	if strings.Count(string(body), "change-bar") != 1 {
		t.Errorf("the document's markup has %d change bars, want the one", strings.Count(string(body), "change-bar"))
	}
	plain, _ := pageText(t, d, 0)
	for _, want := range []string{"Kept inserted deleted", "Bob", "A remark"} {
		if !strings.Contains(plain, want) {
			t.Errorf("the page reads %q, want %q", plain, want)
		}
	}
	at := wordsAt(t, d, 0)
	if remark, words := at["remark"], at["Commented"]; remark.X0 < 576 || remark.Y0 < words.Y0-8 || remark.Y0 > words.Y1+24 {
		t.Errorf("the comment's text lies %v, want in the pane right of the page, beside its words at %v", remark, words)
	}
	golden.Check(t, "testdata", "doc-review", pageImage(t, d, 0), golden.Tolerance{})
}
