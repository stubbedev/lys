package html

import (
	"testing"
)

// styleDoc is a Word document whose defaults space paragraphs 16 pixels
// apart after them, whose default paragraph style is blue, a style Base
// red and spaced 32 pixels before, a style Child based on Base and bold,
// and a style Plain of nothing: a paragraph of no style, one of Child
// and one of Plain.
func styleDoc(t *testing.T) []byte {
	t.Helper()
	styles := `<w:styles ` + wordNS + `><w:docDefaults><w:pPrDefault><w:pPr><w:spacing w:after="240"/></w:pPr></w:pPrDefault></w:docDefaults>` +
		`<w:style w:type="paragraph" w:default="1" w:styleId="Normal"><w:name w:val="Normal"/><w:rPr><w:color w:val="0000FF"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Base"><w:name w:val="Base"/><w:pPr><w:spacing w:before="480"/></w:pPr><w:rPr><w:color w:val="FF0000"/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Child"><w:name w:val="Child"/><w:basedOn w:val="Base"/><w:rPr><w:b/></w:rPr></w:style>` +
		`<w:style w:type="paragraph" w:styleId="Plain"><w:name w:val="Plain"/></w:style></w:styles>`
	para := func(style, text string) string {
		pPr := ""
		if style != "" {
			pPr = `<w:pPr><w:pStyle w:val="` + style + `"/></w:pPr>`
		}
		return `<w:p>` + pPr + `<w:r><w:t>` + text + `</w:t></w:r></w:p>`
	}
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":   `<w:document ` + wordNS + `><w:body>` + para("", "Defaulted") + para("Child", "Derived") + para("Plain", "Bare") + `</w:body></w:document>`,
		"word/styles.xml":     styles,
	})
}

// A Word paragraph takes the default paragraph style when it names
// none, a style takes the properties of the style it is based on, and
// the document's default paragraph properties space every paragraph,
// which has no spacing of its own besides; a style of nothing leaves
// its paragraph black.
func TestAWordParagraphTakesItsStylesAndDefaults(t *testing.T) {
	d, err := Load(styleDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	st, err := p.StructuredText()
	if err != nil {
		t.Fatal(err)
	}
	colour := map[string][3]uint8{}
	var tops, bottoms []float32
	for _, b := range st.Blocks {
		for _, l := range b.Lines {
			colour[lineString(l)] = l.Chars[0].Color
			tops, bottoms = append(tops, l.Bounds.Y0/pxPerPoint), append(bottoms, l.Bounds.Y1/pxPerPoint)
		}
	}
	for text, want := range map[string][3]uint8{"Defaulted": {0, 0, 255}, "Derived": {255, 0, 0}, "Bare": {0, 0, 0}} {
		if got, ok := colour[text]; !ok || got != want {
			t.Errorf("%q is drawn in %v, want %v", text, got, want)
		}
	}
	if len(tops) != 3 {
		t.Fatalf("the page has %d lines, want 3", len(tops))
	}
	if first := tops[0]; first > 4 {
		t.Errorf("the first paragraph starts %g down, want it at the top, with no spacing before", first)
	}
	gap1, gap2 := tops[1]-bottoms[0], tops[2]-bottoms[1]
	if diff := gap1 - gap2; diff < 15 || diff > 17 {
		t.Errorf("the paragraphs are %g and %g apart, want the derived one's 32 before 16 more than the default 16 after", gap1, gap2)
	}
}
