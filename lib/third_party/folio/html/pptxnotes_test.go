package html

import (
	"strings"
	"testing"
)

// notesDeck is a presentation of two 480x360 slides; the first's notes
// slide is notes, whose relationship from the slide notesTarget names.
func notesDeck(t *testing.T, notesTarget, notes string) []byte {
	t.Helper()
	slide := func(text string) string {
		return `<p:sld ` + pptxNS + `><p:cSld><p:spTree><p:sp><p:nvSpPr><p:cNvPr id="2" name="t"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr>` + xfrm(40, 40, 400, 80) +
			`</p:spPr><p:txBody><a:bodyPr/><a:p><a:r><a:t>` + text + `</a:t></a:r></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sld>`
	}
	files := map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"ppt/presentation.xml": `<p:presentation ` + pptxNS + `><p:sldIdLst><p:sldId id="256" r:id="rId1"/><p:sldId id="257" r:id="rId2"/></p:sldIdLst>` +
			`<p:sldSz cx="4572000" cy="3429000"/></p:presentation>`,
		"ppt/_rels/presentation.xml.rels":  `<Relationships ` + relsNS + `>` + pptxRel("rId1", "slide", "slides/slide1.xml") + pptxRel("rId2", "slide", "slides/slide2.xml") + `</Relationships>`,
		"ppt/slides/slide1.xml":            slide("Agenda"),
		"ppt/slides/slide2.xml":            slide("Questions"),
		"ppt/slides/_rels/slide1.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rIdN", "notesSlide", notesTarget) + `</Relationships>`,
	}
	if notes != "" {
		files["ppt/notesSlides/notesSlide1.xml"] = notes
	}
	return zipOf(t, files)
}

// notesSlide is a notes slide holding the slide's image, its number and
// a body of paragraphs.
func notesSlide(paras ...string) string {
	ph := func(id, kind, body string) string {
		return `<p:sp><p:nvSpPr><p:cNvPr id="` + id + `" name="n"/><p:cNvSpPr/><p:nvPr><p:ph type="` + kind + `"/></p:nvPr></p:nvSpPr><p:spPr/>` + body + `</p:sp>`
	}
	var body strings.Builder
	body.WriteString(`<p:txBody><a:bodyPr/>`)
	for _, p := range paras {
		body.WriteString(`<a:p>` + p + `</a:p>`)
	}
	body.WriteString(`</p:txBody>`)
	return `<p:notes ` + pptxNS + `><p:cSld><p:spTree>` + ph("2", "sldImg", "") +
		ph("3", "body", body.String()) +
		ph("4", "sldNum", `<p:txBody><a:bodyPr/><a:p><a:fld type="slidenum"><a:t>1</a:t></a:fld></a:p></p:txBody>`) +
		`</p:spTree></p:cSld></p:notes>`
}

func slideText(t *testing.T, d *Document, i int) (string, float32) {
	t.Helper()
	p, err := d.Page(i)
	if err != nil {
		t.Fatal(err)
	}
	st, err := p.StructuredText()
	if err != nil {
		t.Fatal(err)
	}
	return st.Text(), p.Bounds().Y1
}

// A slide's speaker notes show under it on its page, in its body
// placeholder's paragraphs, a line break starting another, as a notes
// page sets them, and the page grows to hold them; a slide without
// notes keeps the slide's size, and every slide stays one page.
func TestASlidesNotesShowUnderIt(t *testing.T) {
	d, err := Load(notesDeck(t, "../notesSlides/notesSlide1.xml", notesSlide(
		`<a:r><a:t>Welcome everyone</a:t></a:r>`,
		`<a:r><a:t>Then the </a:t></a:r><a:r><a:rPr b="1"/><a:t>plan</a:t></a:r><a:br/><a:r><a:t>and the dates</a:t></a:r>`,
		``,
	)))
	if err != nil {
		t.Fatal(err)
	}
	if n := d.NumPages(); n != 2 {
		t.Fatalf("two slides lay out as %d pages", n)
	}
	b, err := d.Read("slide1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	slideEnd, notes := strings.Index(page, "</div><div class=\"notes\""), strings.Index(page, "<p>Welcome everyone</p><p>Then the plan</p><p>and the dates</p></div>")
	if slideEnd < 0 || notes < slideEnd || strings.Contains(page, "<p>1</p>") {
		t.Errorf("the notes are not their body's paragraphs after the slide, without its number:\n%s", page)
	}
	text, h := slideText(t, d, 0)
	if !strings.Contains(text, "Agenda") || !strings.Contains(text, "Welcome everyone") || !strings.Contains(text, "and the dates") {
		t.Errorf("the first page reads %q, want the slide and its notes", text)
	}
	c := &pptx{w: 480}
	want := float32(360+c.notesHeight([]string{"Welcome everyone", "Then the plan", "and the dates"})) * pxPerPoint
	if h != want || h <= 360*pxPerPoint {
		t.Errorf("the noted slide's page is %g points tall, want %g", h, want)
	}
	text, h = slideText(t, d, 1)
	if h != 360*pxPerPoint || strings.Contains(text, "Welcome") {
		t.Errorf("the slide without notes is %g points tall reading %q, want the slide alone", h, text)
	}
}

// Notes longer than the box allows are cut at its last line, the slide
// still one page.
func TestLongNotesStayOnTheSlidesPage(t *testing.T) {
	paras := make([]string, pptxMaxNoteLines+50)
	for i := range paras {
		paras[i] = `<a:r><a:t>line</a:t></a:r>`
	}
	d, err := Load(notesDeck(t, "../notesSlides/notesSlide1.xml", notesSlide(paras...)))
	if err != nil {
		t.Fatal(err)
	}
	if n := d.NumPages(); n != 2 {
		t.Errorf("a slide of %d lines of notes and another lay out as %d pages", len(paras), n)
	}
	one, err := Load(notesDeck(t, "../notesSlides/notesSlide1.xml", notesSlide(`<a:r><a:t>`+strings.Repeat("word ", 20000)+`</a:t></a:r>`)))
	if err != nil {
		t.Fatal(err)
	}
	b, err := one.Read("slide1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	if n := one.NumPages(); n != 2 || !strings.Contains(string(b), "<p>word word") {
		t.Errorf("a paragraph of notes too long for the box lays out as %d pages, its start shown %v", n, strings.Contains(string(b), "<p>word word"))
	}
}

// A notes relationship to a part the file lacks, and a notes slide whose
// body holds no text, give the slide no notes.
func TestMissingOrEmptyNotesAreNone(t *testing.T) {
	for name, deck := range map[string][]byte{
		"missing": notesDeck(t, "../notesSlides/notesSlide9.xml", ""),
		"empty":   notesDeck(t, "../notesSlides/notesSlide1.xml", notesSlide(``, `<a:r><a:t>  </a:t></a:r>`)),
	} {
		d, err := Load(deck)
		if err != nil {
			t.Fatal(err)
		}
		b, err := d.Read("slide1.xhtml")
		if err != nil {
			t.Fatal(err)
		}
		if _, h := slideText(t, d, 0); h != 360*pxPerPoint || strings.Contains(string(b), `class="notes"`) {
			t.Errorf("%s notes: the slide's page is %g points tall:\n%s", name, h, b)
		}
	}
}
