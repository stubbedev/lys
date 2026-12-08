package html

import (
	"image"
	"image/draw"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

const wordNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`

// field is a complex field of instr whose cached result is result.
func field(instr, result string) string {
	return `<w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText xml:space="preserve"> ` + instr + ` </w:instrText></w:r>` +
		`<w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>` + result + `</w:t></w:r><w:r><w:fldChar w:fldCharType="end"/></w:r>`
}

// fieldDoc is a Word document of three pages on a page set up with its
// own margins, a cover header on its first page, a header numbering the
// others ("page N of M") through complex fields, a footer numbering
// every page through a simple one, and fields in its body: a hyperlink
// out, a link to a bookmark and a reference to it.
func fieldDoc(t *testing.T) []byte {
	t.Helper()
	para := func(runs string) string { return `<w:p>` + runs + `</w:p>` }
	text := func(s string) string { return `<w:r><w:t xml:space="preserve">` + s + `</w:t></w:r>` }
	pageBreak := `<w:r><w:br w:type="page"/></w:r>`
	body := para(text("Visit ")+field(`HYPERLINK "https://example.com/"`, "example.com")+text(" or see ")+field(`HYPERLINK \l "target"`, "the target")) +
		para(pageBreak) + para(`<w:bookmarkStart w:id="0" w:name="target"/>`+text("The target")+`<w:bookmarkEnd w:id="0"/>`) +
		para(text("As said at ")+field(`REF target \h`, "The target")) + para(pageBreak) + para(text("Third page"))
	sect := `<w:sectPr><w:headerReference w:type="default" r:id="rIdH"/><w:headerReference w:type="first" r:id="rIdF"/><w:footerReference w:type="default" r:id="rIdB"/>` +
		`<w:pgSz w:w="8640" w:h="5760"/><w:pgMar w:top="1440" w:right="720" w:bottom="1440" w:left="1080" w:header="360" w:footer="360"/><w:titlePg/></w:sectPr>`
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":   `<w:document ` + wordNS + `><w:body>` + body + sect + `</w:body></w:document>`,
		"word/_rels/document.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rIdH", "header", "header1.xml") + pptxRel("rIdF", "header", "header2.xml") +
			pptxRel("rIdB", "footer", "footer1.xml") + `</Relationships>`,
		"word/header1.xml": `<w:hdr ` + wordNS + `>` + para(text("Report, page ")+field("PAGE", "1")+text(" of ")+field("NUMPAGES", "1")) + `</w:hdr>`,
		"word/header2.xml": `<w:hdr ` + wordNS + `>` + para(text("Cover")) + `</w:hdr>`,
		"word/footer1.xml": `<w:ftr ` + wordNS + `><w:p><w:pPr><w:jc w:val="right"/></w:pPr><w:fldSimple w:instr=" PAGE "><w:r><w:t>9</w:t></w:r></w:fldSimple></w:p></w:ftr>`,
	})
}

// A Word document's pages carry its headers and footers, the first page
// its own, the page numbers and counts their fields stand for filled in
// on each page; its fields link out and to its bookmarks; its page is
// set up with the margins its section gives; the second page draws as
// its golden.
func TestAWordDocumentsPagesCarryTheirHeadersAndFields(t *testing.T) {
	d, err := Load(fieldDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	if n := d.NumPages(); n != 3 {
		t.Fatalf("the document lays out as %d pages, want 3", n)
	}
	m := d.running
	if m == nil || !m.titlePg || m.headerAt != 24 || m.footerAt != 24 {
		t.Fatalf("the running matter reads %+v", m)
	}
	if h := m.header["default"]; !strings.Contains(h, "Report, page "+pageToken) || !strings.Contains(h, pagesToken) || strings.Contains(h, ">1<") {
		t.Errorf("the header holds %q, want the page and page count tokens in place of the cached results", h)
	}
	if f := m.footer["default"]; !strings.Contains(f, pageToken) || strings.Contains(f, ">9<") {
		t.Errorf("the footer holds %q, want the page token in place of the simple field's result", f)
	}
	if got := m.kind(0) + " " + m.kind(1) + " " + m.kind(2); got != "first default default" {
		t.Errorf("the pages take headers %s", got)
	}
	if left, top, w, _ := d.options().box(); left != 72 || top != 96 || w != 576-72-48 {
		t.Errorf("the page's column is at %g, %g and %g wide, want the section's margins", left, top, w)
	}
	p0, _ := d.Page(0)
	var to []string
	for _, l := range p0.Links() {
		to = append(to, l.URI+l.Path+"#"+l.Fragment)
	}
	if !slices.Contains(to, "https://example.com/#") || !slices.Contains(to, docxBody+"#target") {
		t.Errorf("the first page links %q, want out to example.com and to the target", to)
	}
	p1, _ := d.Page(1)
	var refs []string
	for _, l := range p1.Links() {
		refs = append(refs, l.Path+"#"+l.Fragment)
	}
	if !slices.Contains(refs, docxBody+"#target") {
		t.Errorf("the second page links %q, want its reference to the target", refs)
	}
	img, err := p1.ImageDPI(96)
	if err != nil {
		t.Fatal(err)
	}
	out := image.NewNRGBA(img.Bounds())
	draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	golden.Check(t, "testdata", "docx-running", out, golden.Tolerance{})
}

// A field's instruction reads its code and arguments, quoted ones whole.
func TestFieldInstructionsRead(t *testing.T) {
	code, args := fieldCode(` HYPERLINK \l "my place" \o "tip" `)
	if code != "HYPERLINK" || !slices.Equal(args, []string{`\l`, "my place", `\o`, "tip"}) || fieldSwitch(args, `\L`) != "my place" {
		t.Errorf("the instruction reads %q %q", code, args)
	}
	if code, args := fieldCode("page"); code != "PAGE" || len(args) != 0 {
		t.Errorf("PAGE reads %q %q", code, args)
	}
}

// A Word document, however damaged, opens or fails, and its pages lay
// out, draw their headers and footers and say where they lead.
func FuzzWordDocument(f *testing.F) {
	f.Add(fieldDoc(&testing.T{}))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Load(data)
		if err != nil {
			return
		}
		defer d.Close()
		for i := range min(d.NumPages(), 3) {
			if p, err := d.Page(i); err == nil {
				p.Links()
				if _, err := p.ImageDPI(24); err != nil {
					continue
				}
			}
		}
	})
}
