package html

import (
	"encoding/binary"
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
