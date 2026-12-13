package preview

import (
	"testing"

	lysinter "github.com/stubbedev/lys/lib/inter"
	"github.com/stubbedev/lys/lib/render/fonttest"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/docrender/specimentest"
	"github.com/stubbedev/lys/desktop/i18n"
)

// typeOne is a PostScript Type 1 font of one glyph, A, besides .notdef.
var typeOne = specimentest.Type1{
	FontName: "Tiny-Regular", FamilyName: "Tiny", FullName: "Tiny Regular", Weight: "Regular", LenIV: 4,
	Glyphs: []specimentest.Glyph{
		{Name: ".notdef", Charstring: specimentest.Charstring(specimentest.N(0), specimentest.N(500), specimentest.HSBW, specimentest.EndChar)},
		{Name: "A", Charstring: specimentest.Charstring(specimentest.N(50), specimentest.N(600), specimentest.HSBW,
			specimentest.N(0), specimentest.N(0), specimentest.RMoveTo, specimentest.N(250), specimentest.N(700), specimentest.RLineTo,
			specimentest.N(250), specimentest.N(-700), specimentest.RLineTo, specimentest.ClosePath, specimentest.EndChar)},
	},
}

// A PostScript Type 1 font, of the type the MIME database gives a PFA
// and a PFB, is a font.
func TestAType1FontIsAFont(t *testing.T) {
	db := testDB(t)
	for _, mimeType := range []string{"application/x-font-type1", dochelper.FontCollectionType} {
		if got := RendererFor(db, mimeType); got != Font {
			t.Errorf("RendererFor(%s) = %v, want %v", mimeType, got, Font)
		}
	}
}

// A Type 1 font shows its specimen as a PFB and as a PFA. A collection
// of fonts shows a page for each face whatever the MIME database types
// it as: a .otc it types as an OpenDocument chart template, and a Mac
// suitcase (.dfont), which it has no type for. A file named .dfont that
// does not begin as a suitcase is no font, and a chart template named
// .otc is no collection; a file that begins as a Type 1 font and holds
// none shows its icon saying the font is damaged.
func TestAType1FontAndACollectionTypedOtherwiseShowTheirSpecimens(t *testing.T) {
	h := fontHarness(t)
	v := h.view(nil)
	cantarell := renderFont(t, "Cantarell-Regular.ttf")
	otc, err := fonttest.Collection(lysinter.Regular, cantarell)
	if err != nil {
		t.Fatal(err)
	}
	for name, pages := range map[string]struct {
		data  []byte
		pages int
	}{
		"Tiny.pfb":    {typeOne.PFB(), 1},
		"Tiny.pfa":    {typeOne.PFA(), 1},
		"Fonts.otc":   {otc, 2},
		"Fonts.dfont": {specimentest.Dfont(lysinter.Regular, cantarell), 2},
	} {
		showFont(t, h, v, name, pages.data)
		if v.Renderer() != Font || v.Pages() != pages.pages || !v.PageDrawn(0) {
			t.Errorf("%s shows as %v of %d pages, drawn %v, want its %d specimen pages", name, v.Renderer(), v.Pages(), v.PageDrawn(0), pages.pages)
		}
	}
	for name, data := range map[string][]byte{
		"note.dfont": []byte("not a suitcase"),
		"chart.otc":  []byte("PK\x03\x04mimetypeapplication/vnd.oasis.opendocument.chart-template"),
	} {
		showFont(t, h, v, name, data)
		if v.Renderer() == Font {
			t.Errorf("%s, no font, shows as a font", name)
		}
	}
	showFont(t, h, v, "cut.pfa", []byte("%!PS-AdobeFont-1.0: Cut 001.000\n/FontName /Cut def\n"))
	if want := i18n.T("preview-font-damaged"); v.Renderer() != Icon || v.message.Text() != want {
		t.Errorf("a cut.pfa shows as %v saying %q, want its icon saying %q", v.Renderer(), v.message.Text(), want)
	}
}
