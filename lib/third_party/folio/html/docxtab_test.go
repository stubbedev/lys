package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// tabDoc is a Word document on a 576 pixel wide page with margins of 48,
// default tab stops every 96 pixels (1440 twips): a contents line with a
// right stop at the column's end (480) filled with dots, a header style
// with a centre stop at 240 and a right one at 480, a paragraph indented
// 48 with a left stop at 144 from the margin and a decimal one at 336,
// and a paragraph of default stops whose style's stops its own clear.
func tabDoc(t *testing.T) []byte {
	t.Helper()
	tab := `<w:r><w:tab/></w:r>`
	text := func(s string) string { return `<w:r><w:t xml:space="preserve">` + s + `</w:t></w:r>` }
	stop := func(val, pos, leader string) string {
		return `<w:tab w:val="` + val + `" w:pos="` + pos + `" w:leader="` + leader + `"/>`
	}
	styles := `<w:styles ` + wordNS + `><w:style w:type="paragraph" w:styleId="Header"><w:name w:val="header"/>` +
		`<w:pPr><w:tabs>` + stop("center", "3600", "none") + stop("right", "7200", "none") + `</w:tabs></w:pPr></w:style></w:styles>`
	body := `<w:p><w:pPr><w:tabs>` + stop("right", "7200", "dot") + `</w:tabs></w:pPr>` + text("Introduction") + tab + text("3") + `</w:p>` +
		`<w:p><w:pPr><w:pStyle w:val="Header"/></w:pPr>` + text("Left") + tab + text("Middle") + tab + text("Right") + `</w:p>` +
		`<w:p><w:pPr><w:ind w:left="720"/><w:tabs>` + stop("left", "2160", "none") + stop("decimal", "5040", "hyphen") + `</w:tabs></w:pPr>` +
		text("Item") + tab + text("Name") + tab + text("12.50") + `</w:p>` +
		`<w:p><w:pPr><w:pStyle w:val="Header"/><w:tabs>` + stop("clear", "3600", "none") + stop("clear", "7200", "none") + `</w:tabs></w:pPr>` + text("A") + tab + text("B") + `</w:p>`
	sect := `<w:sectPr><w:pgSz w:w="8640" w:h="2880"/><w:pgMar w:top="720" w:right="720" w:bottom="720" w:left="720"/></w:sectPr>`
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":   `<w:document ` + wordNS + `><w:body>` + body + sect + `</w:body></w:document>`,
		"word/styles.xml":     styles,
		"word/settings.xml":   `<w:settings ` + wordNS + `><w:defaultTabStop w:val="1440"/></w:settings>`,
	})
}

// A Word paragraph's tabs go to its stops: text after a right stop ends
// at it, after a centre one is centred on it, after a decimal one has
// its point at it, after a left one starts at it, a leader filling the
// tab; stops count from the margin whatever the indent; stops its own
// paragraph clears are gone, and past every stop a tab goes to the next
// default one. The text reads the tabs as tabs, and the page draws as
// its golden.
func TestAWordParagraphsTabsGoToTheirStops(t *testing.T) {
	d, err := Load(tabDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	at := wordsAt(t, d, 0)
	near := func(what string, got, want float32) {
		t.Helper()
		if got < want-1.5 || got > want+1.5 {
			t.Errorf("%s is at %g, want %g", what, got, want)
		}
	}
	near("the right-aligned page number's end", at["3"].X1, 48+480)
	near("the centred word's middle", (at["Middle"].X0+at["Middle"].X1)/2, 48+240)
	near("the right-aligned word's end", at["Right"].X1, 48+480)
	near("the word after the left stop", at["Name"].X0, 48+144)
	near("the cleared stop's word, at the next default stop", at["B"].X0, 48+96)
	if p := at["12.50"]; p.X0 > 48+336 || p.X1 < 48+336 {
		t.Errorf("the decimal-aligned number spans %g to %g, want its point at %g", p.X0, p.X1, float32(48+336))
	}
	plain, _ := pageText(t, d, 0)
	if !strings.Contains(plain, "Introduction\t3") || !strings.Contains(plain, "Left\tMiddle\tRight") {
		t.Errorf("the page reads %q, want its tabs as tabs and no leaders", plain)
	}
	img := pageImage(t, d, 0)
	dots := 0
	y := int((at["Introduction"].Y0 + at["Introduction"].Y1) / 2)
	for x := int(at["Introduction"].X1) + 4; x < int(at["3"].X0)-4; x++ {
		for dy := range 10 {
			if c := img.NRGBAAt(x, y+dy); c.R < 128 {
				dots++
				break
			}
		}
	}
	if dots < 40 {
		t.Errorf("the contents line's tab has %d dark columns, want a leader of dots across it", dots)
	}
	golden.Check(t, "testdata", "docx-tabs", img, golden.Tolerance{})
}

// cssValue is the value text as the properties of a style read it.
func cssValue(text string) value {
	l := newCSSLexer(text)
	var v value
	for t := l.next(); t.kind != cssEOF; t = l.next() {
		v.toks = append(v.toks, t)
	}
	v.em, v.rm = 16, 16
	return v
}

// -lys-tab-stops reads stops in order of position, each a length, an
// alignment and a leader, and none; anything else is not read.
// -lys-tab-interval reads a positive interval and an origin.
func TestTabStopPropertiesRead(t *testing.T) {
	stops, ok := cssValue("200px right dot, 50px left none, 1in center middle-dot").tabStops()
	want := []TabStop{{50, TabLeft, 0}, {96, TabCenter, '·'}, {200, TabRight, '.'}}
	if !ok || len(stops) != len(want) {
		t.Fatalf("the stops read %v, %v, want %v", stops, ok, want)
	}
	for i := range want {
		if stops[i] != want[i] {
			t.Errorf("stop %d reads %v, want %v", i, stops[i], want[i])
		}
	}
	if s, ok := cssValue("none").tabStops(); !ok || s != nil {
		t.Errorf("none reads %v, %v", s, ok)
	}
	for _, bad := range []string{"10px", "10px sideways none", "10px left stars", "10% left none", "left 10px none"} {
		if s, ok := cssValue(bad).tabStops(); ok {
			t.Errorf("%q reads as stops %v", bad, s)
		}
	}
	if every, from, ok := cssValue("48px 12px").tabInterval(); !ok || every != 48 || from != 12 {
		t.Errorf("48px 12px reads %g, %g, %v", every, from, ok)
	}
	for _, bad := range []string{"0px 0px", "48px", "-4px 0px", "auto 0px"} {
		if _, _, ok := cssValue(bad).tabInterval(); ok {
			t.Errorf("%q reads as an interval", bad)
		}
	}
}
