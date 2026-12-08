package html

import (
	"image/color"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// pageDecorDoc is a Word document of 288 by 192 pixel pages with margins
// of 48, coloured a pale yellow: a first section of two pages whose red
// page border, 4 pixels wide, lies 32 pixels in from the page's edge on
// every page but its first; and a second section whose blue border lies
// 8 pixels out from its text, on its first page alone.
func pageDecorDoc(t *testing.T) []byte {
	t.Helper()
	text := func(s string) string { return `<w:p><w:r><w:t>` + s + `</w:t></w:r></w:p>` }
	side := func(name, col, space string) string {
		return `<w:` + name + ` w:val="single" w:sz="24" w:space="` + space + `" w:color="` + col + `"/>`
	}
	sides := func(col, space string) string {
		return side("top", col, space) + side("left", col, space) + side("bottom", col, space) + side("right", col, space)
	}
	page := `<w:pgSz w:w="4320" w:h="2880"/><w:pgMar w:top="720" w:right="720" w:bottom="720" w:left="720"/>`
	first := `<w:p><w:pPr><w:sectPr>` + page + `<w:pgBorders w:offsetFrom="page" w:display="notFirstPage">` + sides("FF0000", "24") +
		`</w:pgBorders></w:sectPr></w:pPr><w:r><w:t>Two</w:t></w:r></w:p>`
	last := `<w:sectPr>` + page + `<w:pgBorders w:display="firstPage" w:zOrder="back">` + sides("0000FF", "6") + `</w:pgBorders></w:sectPr>`
	body := text("One") + `<w:p><w:r><w:br w:type="page"/></w:r></w:p>` + first + text("Three") + last
	return zipOf(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":   `<w:document ` + wordNS + `><w:background w:color="FFF2CC"/><w:body>` + body + `</w:body></w:document>`,
	})
}

// A Word document's pages are its background colour, and a section's
// page borders lie at their space from the page's edge or from the text
// on the pages they are shown on, and on no others.
func TestAWordDocumentsPagesTakeTheirBackgroundAndBorders(t *testing.T) {
	d, err := Load(pageDecorDoc(t))
	if err != nil {
		t.Fatal(err)
	}
	if n := d.NumPages(); n != 3 {
		t.Fatalf("the document lays out as %d pages, want 3", n)
	}
	paper, red, blue := color.NRGBA{255, 242, 204, 255}, color.NRGBA{255, 0, 0, 255}, color.NRGBA{0, 0, 255, 255}
	pages := []struct {
		red, blue bool
	}{{false, false}, {true, false}, {false, true}}
	for i, want := range pages {
		img := pageImage(t, d, i)
		if c := img.NRGBAAt(2, 2); c != paper {
			t.Errorf("page %d's corner is %v, want the background %v", i, c, paper)
		}
		if got := img.NRGBAAt(34, 96) == red; got != want.red {
			t.Errorf("page %d has a red border 32 in from its edge: %v, want %v", i, got, want.red)
		}
		if got := img.NRGBAAt(38, 96) == blue; got != want.blue {
			t.Errorf("page %d has a blue border 8 out from its text: %v, want %v", i, got, want.blue)
		}
		if want.blue && img.NRGBAAt(44, 96) == blue {
			t.Errorf("page %d's blue border reaches into its 8 pixel space from the text", i)
		}
	}
	plain, _ := pageText(t, d, 2)
	if strings.TrimSpace(plain) != "Three" {
		t.Errorf("the last page reads %q, want its text alone", plain)
	}
	golden.Check(t, "testdata", "docx-page-borders", pageImage(t, d, 1), golden.Tolerance{})
}
