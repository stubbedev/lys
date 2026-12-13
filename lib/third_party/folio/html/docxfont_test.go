package html

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/third_party/folio/font"
)

// odttfGUID is the key a test font is obfuscated with.
const odttfGUID = "{0A1B2C3D-4E5F-6071-8293-A4B5C6D7E8F9}"

// embeddedFontDoc is a Word document of a Hebrew line in "Embedded
// Hebrew", a font its font table embeds as an obfuscated part whose key
// is key, the program program.
func embeddedFontDoc(t *testing.T, program []byte, key string) []byte {
	t.Helper()
	k, ok := odttfKey(odttfGUID)
	if !ok {
		t.Fatal("the test GUID is no key")
	}
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml": `<w:document ` + wordNS + `><w:body><w:p><w:r><w:rPr><w:rFonts w:ascii="Embedded Hebrew" w:hAnsi="Embedded Hebrew" w:cs="Embedded Hebrew"/></w:rPr>` +
			`<w:t>שלום עולם</w:t></w:r></w:p></w:body></w:document>`,
		"word/fontTable.xml": `<w:fonts ` + wordNS + `><w:font w:name="Embedded Hebrew"><w:embedRegular r:id="rIdF" w:fontKey="` + key + `"/></w:font>` +
			`<w:font w:name="Broken"><w:embedBold r:id="rIdF" w:fontKey="not a guid"/></w:font></w:fonts>`,
		"word/_rels/fontTable.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rIdF" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/font" Target="fonts/font1.odttf"/></Relationships>`,
		"word/fonts/font1.odttf":        string(deobfuscateODTTF(program, k)),
	})
}

// A Word document's embedded font, obfuscated with its font key, reads
// back as the font's own program, which its text's family resolves to
// through the document's sheet; a face whose key is no GUID is left
// out, and a font obfuscated with another key does not parse.
func TestAWordDocumentsEmbeddedFontsDeobfuscate(t *testing.T) {
	program, err := os.ReadFile("../font/fallback/NotoSansHebrew-Regular.ttf")
	if err != nil {
		t.Fatal(err)
	}
	d, err := Load(embeddedFontDoc(t, program, odttfGUID))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("word/fonts/font1.odttf")
	if err != nil || !bytes.Equal(b, program) {
		t.Fatalf("the embedded font reads back %d bytes, %v; want the program's %d", len(b), err, len(program))
	}
	sheet, err := d.Read(docxSheet)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(sheet), "@font-face"); n != 1 || !strings.Contains(string(sheet), `font-family:'Embedded Hebrew';src:url("word/fonts/font1.odttf");font-weight:400;font-style:normal`) {
		t.Errorf("the sheet declares %d faces: %s", n, sheet)
	}
	root, err := d.ParsePart(d.Spine()[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	set := newFontSet(d, d.Stylesheets(d.Spine()[0].Path, root))
	if prog := set.pick([]string{"Embedded Hebrew"}, false, false); prog == nil {
		t.Error("the text's family resolves to no embedded font")
	}
	if _, err := font.Parse(deobfuscateODTTF(program, []byte("another key here"))); err == nil {
		t.Error("a font scrambled with another key parses")
	}
	for _, bad := range []string{"", "{0A1B2C3D}", "{0A1B2C3D-4E5F-6071-8293-A4B5C6D7E8FZ}", odttfGUID + "00"} {
		if _, ok := odttfKey(bad); ok {
			t.Errorf("%q reads as a key", bad)
		}
	}
	if k, _ := odttfKey(odttfGUID); k[0] != 0xf9 || k[15] != 0x0a {
		t.Errorf("the key of %s is %x, want its bytes from last to first", odttfGUID, k)
	}
}
