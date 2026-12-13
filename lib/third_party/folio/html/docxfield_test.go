package html

import (
	"image"
	"image/draw"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
	"github.com/stubbedev/lys/lib/third_party/folio/gfx"
	"github.com/stubbedev/lys/lib/third_party/folio/raster"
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
	m := d.running[docxBody]
	if m == nil || !m.titlePg || m.headerAt != 24 || m.footerAt != 24 {
		t.Fatalf("the running matter reads %+v", m)
	}
	if h := m.header["default"].markup; !strings.Contains(h, "Report, page "+pageToken) || !strings.Contains(h, pagesToken) || strings.Contains(h, ">1<") {
		t.Errorf("the header holds %q, want the page and page count tokens in place of the cached results", h)
	}
	if f := m.footer["default"].markup; !strings.Contains(f, pageToken) || strings.Contains(f, ">9<") {
		t.Errorf("the footer holds %q, want the page token in place of the simple field's result", f)
	}
	if got := m.kind(0, 1) + " " + m.kind(1, 2) + " " + m.kind(2, 3); got != "first default default" {
		t.Errorf("the pages take headers %s", got)
	}
	p0, _ := d.Page(0)
	if left, top, w, _ := p0.options().box(); left != 72 || top != 96 || w != 576-72-48 {
		t.Errorf("the page's column is at %g, %g and %g wide, want the section's margins", left, top, w)
	}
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
	f.Add(sectionDoc(&testing.T{}, true))
	f.Add(anchorDoc(&testing.T{}))
	f.Add(shapeDoc(&testing.T{}))
	f.Add(styleDoc(&testing.T{}))
	f.Add(listDoc(&testing.T{}))
	f.Add(tabDoc(&testing.T{}))
	f.Add(mathDoc(&testing.T{}))
	f.Add(tableDoc(&testing.T{}))
	f.Add(pageDecorDoc(&testing.T{}))
	f.Add(bandedDoc(&testing.T{}))
	f.Add(groupDoc(&testing.T{}))
	f.Add(reviewDoc(&testing.T{}))
	f.Add(columnsDoc(&testing.T{}))
	f.Add(notesDoc(&testing.T{}))
	f.Add(dmlDoc(&testing.T{}))
	f.Add(regionMapDoc(&testing.T{}, false))
	f.Add(embeddedFontDoc(&testing.T{}, []byte(strings.Repeat("font", 32)), odttfGUID))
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

// sectionDoc is a Word document of two sections set to even and odd
// headers in its settings when even is set: the first a wide page of
// two pages, with a header and a footer linking out; the second a tall
// page numbered from ten, with a header of its own and one for even
// pages, and no footer, so it carries on the first's. The section
// after the second page's starts continuously, so that page runs on.
func sectionDoc(t *testing.T, even bool) []byte {
	t.Helper()
	para := func(runs string) string { return `<w:p>` + runs + `</w:p>` }
	text := func(s string) string { return `<w:r><w:t xml:space="preserve">` + s + `</w:t></w:r>` }
	pageBreak := `<w:r><w:br w:type="page"/></w:r>`
	first := `<w:p><w:pPr><w:sectPr><w:type w:val="continuous"/><w:headerReference w:type="default" r:id="rIdA"/><w:footerReference w:type="default" r:id="rIdF"/>` +
		`<w:pgSz w:w="8640" w:h="5760"/><w:pgMar w:top="1440" w:right="720" w:bottom="1440" w:left="720" w:header="360" w:footer="360"/></w:sectPr></w:pPr>` +
		text("End of the wide section") + `</w:p>`
	last := `<w:sectPr><w:headerReference w:type="default" r:id="rIdB"/><w:headerReference w:type="even" r:id="rIdE"/>` +
		`<w:pgSz w:w="5760" w:h="8640"/><w:pgMar w:top="1440" w:right="720" w:bottom="1440" w:left="720" w:header="360" w:footer="360"/><w:pgNumType w:start="10"/></w:sectPr>`
	continuous := `<w:p><w:pPr><w:sectPr><w:pgSz w:w="5760" w:h="5760"/></w:sectPr></w:pPr>` + text("Runs on") + `</w:p>`
	body := para(text("Wide one ")+field(`HYPERLINK \l "tall"`, "to the tall section")) + para(pageBreak) + continuous + first +
		para(`<w:bookmarkStart w:id="0" w:name="tall"/>`+text("Tall one")+`<w:bookmarkEnd w:id="0"/>`) + para(pageBreak) + para(text("Tall two")) + last
	settings := `<w:settings ` + wordNS + `/>`
	if even {
		settings = `<w:settings ` + wordNS + `><w:evenAndOddHeaders/></w:settings>`
	}
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":   `<w:document ` + wordNS + `><w:body>` + body + `</w:body></w:document>`,
		"word/settings.xml":   settings,
		"word/_rels/document.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rIdA", "header", "header1.xml") + pptxRel("rIdB", "header", "header2.xml") +
			pptxRel("rIdE", "header", "header3.xml") + pptxRel("rIdF", "footer", "footer1.xml") + `</Relationships>`,
		"word/header1.xml": `<w:hdr ` + wordNS + `>` + para(text("Alpha header")) + `</w:hdr>`,
		"word/header2.xml": `<w:hdr ` + wordNS + `>` + para(text("Beta header ")+field("PAGE", "1")) + `</w:hdr>`,
		"word/header3.xml": `<w:hdr ` + wordNS + `>` + para(text("Even header ")+field("PAGE", "1")) + `</w:hdr>`,
		"word/footer1.xml": `<w:ftr ` + wordNS + `>` + para(field(`HYPERLINK "https://footer.example/"`, "Footer link")+text(" of ")+field("SECTIONPAGES", "9")) + `</w:ftr>`,
	})
}

// pageText is the text of page i of d and where its words are, by word.
func pageText(t *testing.T, d *Document, i int) (string, map[string]raster.Rect) {
	t.Helper()
	p, err := d.Page(i)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := p.Text()
	if err != nil {
		t.Fatal(err)
	}
	st, err := p.StructuredText()
	if err != nil {
		t.Fatal(err)
	}
	at := map[string]raster.Rect{}
	for _, b := range st.Blocks {
		for _, l := range b.Lines {
			var word strings.Builder
			var r raster.Rect
			for _, c := range append(l.Chars, gfx.TextChar{Rune: ' '}) {
				if c.Rune == ' ' {
					if word.Len() > 0 {
						at[word.String()] = r
					}
					word.Reset()
					continue
				}
				if word.Len() == 0 {
					r = c.Quad.Bounds()
				} else {
					r = r.Union(c.Quad.Bounds())
				}
				word.WriteRune(c.Rune)
			}
		}
	}
	return plain, at
}

// A Word document's sections each lay out on pages of their own size
// with their own headers, a continuous one running on on the page it
// starts on, carrying on the footer the section before
// gave; its settings give even pages their own headers, blank where a
// section has none for them, and the page
// numbers count from where a section restarts them; a link to a
// bookmark leads into the section it is in; the text of the
// headers and footers reads with the page's, where they are drawn, and
// their links lead out.
func TestAWordDocumentsSectionsSetUpTheirOwnPages(t *testing.T) {
	d, err := Load(sectionDoc(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if n := d.NumPages(); n != 4 {
		t.Fatalf("the document lays out as %d pages, want 4", n)
	}
	want := []struct {
		w, h        float32
		reads, gone string
		footer      bool
	}{
		{576, 384, "Alpha header", "Even header", true},
		{576, 384, "Runs on", "Alpha header", false},
		{384, 576, "Even header 10", "Beta header", false},
		{384, 576, "Beta header 11", "Even header", true},
	}
	for i, w := range want {
		p, _ := d.Page(i)
		if b := p.Bounds(); b.X1 != w.w*pxPerPoint || b.Y1 != w.h*pxPerPoint {
			t.Errorf("page %d is %gx%g, want %gx%g", i, b.X1, b.Y1, w.w*pxPerPoint, w.h*pxPerPoint)
		}
		plain, at := pageText(t, d, i)
		if !strings.Contains(plain, w.reads) {
			t.Errorf("page %d reads %q, want %q", i, plain, w.reads)
		}
		if strings.Contains(plain, w.gone) {
			t.Errorf("page %d reads %q, with %q it does not take", i, plain, w.gone)
		}
		if !w.footer {
			if strings.Contains(plain, "Footer") || len(p.Links()) != 0 {
				t.Errorf("page %d reads %q, with a footer on an even page that has none", i, plain)
			}
			continue
		}
		if !strings.Contains(plain, "Footer link of 2") {
			t.Errorf("page %d reads %q, want the footer carried on, counting its section's two pages", i, plain)
		}
		foot := p.Bounds().Y1 * 3 / 4
		if f, ok := at["Footer"]; !ok || f.Y0 < foot {
			t.Errorf("page %d has the footer's text at %v, want it at the foot of the page", i, f)
		}
		var out []string
		for _, l := range p.Links() {
			if l.URI == "https://footer.example/" && l.Rect.Y0 > foot {
				out = append(out, l.URI)
			}
		}
		if len(out) != 1 {
			t.Errorf("page %d links the footer out %d times where it is drawn, want once", i, len(out))
		}
	}
	p0, _ := d.Page(0)
	var into []int
	for _, l := range p0.Links() {
		if l.URI == "" {
			into = append(into, d.PageOf(l.Path, l.Fragment))
		}
	}
	if !slices.Equal(into, []int{2}) {
		t.Errorf("the first page links to pages %v, want the bookmark in the next section, page 2", into)
	}
	if _, at := pageText(t, d, 0); at["Alpha"].Y1 == 0 || at["Alpha"].Y1 > p0.Bounds().Y1/4 {
		t.Errorf("the first page has its header's text at %v, want it at the top", at["Alpha"])
	}
}

// Without even and odd headers in its settings, a Word document's even
// pages take the default header; and a layout given its own page size
// lays every section out on it.
func TestAWordDocumentWithoutEvenHeadersAndAPageSizeGiven(t *testing.T) {
	d, err := Load(sectionDoc(t, false))
	if err != nil {
		t.Fatal(err)
	}
	if n := d.NumPages(); n != 4 {
		t.Fatalf("the document lays out as %d pages, want 4", n)
	}
	for i, header := range []string{"Alpha header", "Alpha header", "Beta header 10", "Beta header 11"} {
		if plain, _ := pageText(t, d, i); !strings.Contains(plain, header) || strings.Contains(plain, "Even") {
			t.Errorf("page %d reads %q, want %q and no even header", i, plain, header)
		}
	}
	if _, err := d.Layout(&LayoutOptions{Width: 300, Height: 400, Margin: 20}); err != nil {
		t.Fatal(err)
	}
	for i := range d.NumPages() {
		p, _ := d.Page(i)
		if b := p.Bounds(); b.X1 != 300*pxPerPoint || b.Y1 != 400*pxPerPoint {
			t.Errorf("page %d is %gx%g given a 300x400 page", i, b.X1, b.Y1)
		}
	}
}

// Pages number on from the part before theirs, but for a part whose
// running matter restarts the count, each knowing which page of its
// part it is and how many its part has.
func TestPagesCountOnThroughTheirSections(t *testing.T) {
	a, b, c := &laidPart{path: "a"}, &laidPart{path: "b"}, &laidPart{path: "c"}
	pages := []*Page{{part: a}, {part: a}, {part: b}, {part: b}, {part: c}}
	countPages(pages, map[string]*runningMatter{"b": {startAt: 10}, "c": {}})
	want := []pageCount{{1, 0, 2}, {2, 1, 2}, {10, 0, 2}, {11, 1, 2}, {12, 0, 1}}
	for i, p := range pages {
		if p.count != want[i] {
			t.Errorf("page %d counts %+v, want %+v", i, p.count, want[i])
		}
	}
}
