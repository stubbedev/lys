package html

import (
	"bytes"
	"encoding/binary"
	"os"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/folio/font"
)

// eotOf is an Embedded OpenType font of program, its flags flags, the
// data XORed where they say.
func eotOf(program []byte, flags uint32) []byte {
	const header = 82
	b := make([]byte, header+len(program))
	binary.LittleEndian.PutUint32(b, uint32(len(b)))
	binary.LittleEndian.PutUint32(b[4:], uint32(len(program)))
	binary.LittleEndian.PutUint32(b[8:], 0x00020001)
	binary.LittleEndian.PutUint32(b[12:], flags)
	binary.LittleEndian.PutUint16(b[eotMagicAt:], eotMagic)
	copy(b[header:], program)
	if flags&eotXORed != 0 {
		for i := header; i < len(b); i++ {
			b[i] ^= eotXORKey
		}
	}
	return b
}

// fontDeck is a presentation of a Hebrew line in "Embedded Hebrew",
// whose regular face it embeds as the Embedded OpenType font eot.
func fontDeck(t *testing.T, eot []byte) []byte {
	t.Helper()
	text := `<p:sp><p:nvSpPr><p:cNvPr id="2" name="t"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr>` + xfrm(40, 40, 400, 80) +
		`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr><p:txBody><a:bodyPr/><a:p><a:r><a:rPr sz="2800"><a:latin typeface="Embedded Hebrew"/><a:cs typeface="Embedded Hebrew"/></a:rPr>` +
		`<a:t>שלום עולם</a:t></a:r></a:p></p:txBody></p:sp>`
	return slideDeck(t, text, "", map[string]string{
		"ppt/fonts/font1.fntdata": string(eot),
		"ppt/presentation.xml": `<p:presentation ` + pptxNS + `><p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst><p:sldSz cx="4572000" cy="3429000"/>` +
			`<p:embeddedFontLst><p:embeddedFont><p:font typeface="Embedded Hebrew" charset="0"/><p:regular r:id="rIdF"/><p:bold r:id="rIdGone"/></p:embeddedFont></p:embeddedFontLst></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rId1", "slide", "slides/slide1.xml") + pptxRel("rIdF", "font", "fonts/font1.fntdata") + `</Relationships>`,
	})
}

// A presentation's embedded fonts, Embedded OpenType fonts, read back
// as their font programs, plain or XORed, which its text's family
// resolves to through its sheet; a face whose part it lacks is left out.
func TestAPresentationsEmbeddedFontsRead(t *testing.T) {
	program, err := os.ReadFile("../font/fallback/NotoSansHebrew-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	for _, flags := range []uint32{0, eotXORed} {
		d, err := Load(fontDeck(t, eotOf(program, flags)))
		if err != nil {
			t.Fatal(err)
		}
		b, err := d.Read("ppt/fonts/font1.fntdata")
		if err != nil || !bytes.Equal(b, program) {
			t.Fatalf("flags %#x: the embedded font reads back %d bytes, %v; want the program's %d", flags, len(b), err, len(program))
		}
		sheet, err := d.Read(pptxSheet)
		if err != nil {
			t.Fatal(err)
		}
		if n := strings.Count(string(sheet), "@font-face"); n != 1 || !strings.Contains(string(sheet), `font-family:'Embedded Hebrew';src:url("ppt/fonts/font1.fntdata")`) {
			t.Errorf("the sheet declares %d faces: %s", n, sheet)
		}
		root, err := d.ParsePart(d.Spine()[0].Path)
		if err != nil {
			t.Fatal(err)
		}
		if newFontSet(d, d.Stylesheets(d.Spine()[0].Path, root)).pick([]string{"Embedded Hebrew"}, false, false) == nil {
			t.Error("the text's family resolves to no embedded font")
		}
	}
}

// An Embedded OpenType font reads as its font data, XORed back and
// decompressed from MicroType Express where its flags say; one whose
// compressed data is no MicroType Express, without its magic number, or
// whose sizes run past its bytes, reads as none.
func TestEmbeddedOpenTypeFontsRead(t *testing.T) {
	program := []byte(strings.Repeat("glyphs", 20))
	mtx, err := os.ReadFile("testdata/hebrew.mtx")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		eot  []byte
		want []byte
	}{
		"plain":      {eotOf(program, 0), program},
		"xored":      {eotOf(program, eotXORed), program},
		"compressed": {eotOf(program, eotCompressed), nil},
		"mtx":        {eotOf(mtx, eotCompressed|eotXORed), nil},
		"no magic":   {append(eotOf(program, 0)[:eotMagicAt:eotMagicAt], eotOf(program, 0)[eotMagicAt+2:]...), nil},
		"truncated":  {eotOf(program, 0)[:60], nil},
		"short":      {[]byte{1, 2, 3}, nil},
	} {
		got, err := eotFont(c.eot)
		if name == "mtx" {
			f, perr := font.Parse(got)
			if err != nil || perr != nil || f.NumGlyphs() < 10 || f.GIDForRune('א') <= 0 {
				t.Errorf("a MicroType Express font reads as %d bytes, %v, %v", len(got), err, perr)
			}
			continue
		}
		if c.want == nil {
			if err == nil {
				t.Errorf("%s reads as %d bytes, want none", name, len(got))
			}
			continue
		}
		if err != nil || !bytes.Equal(got, c.want) {
			t.Errorf("%s reads as %q, %v", name, got, err)
		}
	}
}
