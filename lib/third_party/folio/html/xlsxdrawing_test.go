package html

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"regexp"
	"strings"
	"testing"
)

// pngOf is a w by h PNG all of col.
func pngOf(t *testing.T, w, h int, col color.NRGBA) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = col.R, col.G, col.B, col.A
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// pictureWorkbook is a sheet whose drawing holds a red picture between
// B2 and D5 linking out to https://example.net/, and a blue one from E2
// at 40 by 20 pixels linking to A1 of the sheet itself.
func pictureWorkbook(t *testing.T) []byte {
	t.Helper()
	const ws = `Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet"`
	const xdr = `xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	pic := func(id, embed, link string) string {
		return `<xdr:pic><xdr:nvPicPr><xdr:cNvPr id="` + id + `" name="Picture" descr="a picture"><a:hlinkClick r:id="` + link + `"/></xdr:cNvPr></xdr:nvPicPr>` +
			`<xdr:blipFill><a:blip r:embed="` + embed + `"/></xdr:blipFill></xdr:pic><xdr:clientData/>`
	}
	return zipOf(t, map[string]string{
		"[Content_Types].xml":        `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"xl/workbook.xml":            `<workbook ` + xlsxMain + `><sheets><sheet name="Pictures" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rId1" ` + ws + ` Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml": `<worksheet ` + xlsxMain + `><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>Top</t></is></c></row></sheetData>` +
			`<drawing r:id="rId1"/></worksheet>`,
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/></Relationships>`,
		"xl/drawings/drawing1.xml": `<xdr:wsDr ` + xdr + `>` +
			`<xdr:twoCellAnchor><xdr:from><xdr:col>1</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>1</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from>` +
			`<xdr:to><xdr:col>3</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>4</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:to>` + pic("2", "rId1", "rId2") + `</xdr:twoCellAnchor>` +
			`<xdr:oneCellAnchor><xdr:from><xdr:col>4</xdr:col><xdr:colOff>95250</xdr:colOff><xdr:row>1</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from>` +
			`<xdr:ext cx="381000" cy="190500"/>` + pic("3", "rId3", "rId4") + `</xdr:oneCellAnchor>` +
			`<xdr:twoCellAnchor><xdr:from><xdr:col>0</xdr:col><xdr:row>0</xdr:row></xdr:from><xdr:to><xdr:col>1</xdr:col><xdr:row>1</xdr:row></xdr:to>` +
			pic("4", "rId9", "") + `</xdr:twoCellAnchor></xdr:wsDr>`,
		"xl/drawings/_rels/drawing1.xml.rels": `<Relationships ` + relsNS + `>` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/image1.png"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.net/" TargetMode="External"/>` +
			`<Relationship Id="rId3" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/image2.png"/>` +
			`<Relationship Id="rId4" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="#Pictures!A1"/></Relationships>`,
		"xl/media/image1.png": pngOf(t, 8, 8, color.NRGBA{R: 255, A: 255}),
		"xl/media/image2.png": pngOf(t, 8, 8, color.NRGBA{B: 255, A: 255}),
	})
}

// A sheet's pictures lie over its cells where their anchors put them,
// at their anchors' size, drawn, each a link where it carries one; an
// anchor whose picture the workbook lacks places nothing.
func TestASheetsPicturesLieWhereTheyAreAnchored(t *testing.T) {
	d, err := Load(pictureWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, want := range []string{
		`<div class="drawing" style="left:64px;top:20px;width:128px;height:60px"><a href="https://example.net/"><img src="xl/media/image1.png" alt="a picture" style="width:128px;height:60px"/></a></div>`,
		`<div class="drawing" style="left:266px;top:20px;width:40px;height:20px"><a href="sheet1.xhtml#r1"><img src="xl/media/image2.png"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page holds no\n%s\nin\n%s", want, page)
		}
	}
	if n := strings.Count(page, `class="drawing"`); n != 2 {
		t.Errorf("%d drawings are placed, want 2", n)
	}
	p, err := d.Page(0)
	if err != nil {
		t.Fatal(err)
	}
	img, err := p.ImageDPI(96)
	if err != nil {
		t.Fatal(err)
	}
	red, blue := 0, 0
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			c := img.RGBAAt(x, y)
			switch {
			case c.R > 200 && c.G < 50 && c.B < 50:
				red++
			case c.B > 200 && c.R < 50 && c.G < 50:
				blue++
			}
		}
	}
	if red < 100*55 || blue < 38*18 {
		t.Errorf("the page draws %d red and %d blue pixels, want the pictures drawn at about 128x60 and 40x20", red, blue)
	}
	var uris []string
	for _, l := range p.Links() {
		uris = append(uris, l.URI+l.Path+"#"+l.Fragment)
	}
	if !strings.Contains(strings.Join(uris, " "), "https://example.net/") || !strings.Contains(strings.Join(uris, " "), "sheet1.xhtml#r1") {
		t.Errorf("the page links %q, want both pictures' links", uris)
	}
}

// A sheet's grid reaches as far as its drawings: past its last row and
// column to the cells its anchors cover, though no further than a
// sheet's page lays out rows its part holds nothing in.
func TestASheetsGridCoversItsDrawings(t *testing.T) {
	d, err := Load(pictureWorkbook(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	widths := regexp.MustCompile(`<tr class="widths">(.*?)</tr>`).FindStringSubmatch(page)
	if rows := strings.Count(page, `<tr id="r`); rows != 4 || widths == nil || strings.Count(widths[1], "<td") != 5 {
		t.Errorf("the grid has %d rows and columns %v, want 4 rows and 5 columns under the pictures", rows, widths)
	}
	const xdr = `xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	files := map[string]string{
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rIdD" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/></Relationships>`,
		"xl/drawings/drawing1.xml": `<xdr:wsDr ` + xdr + `><xdr:oneCellAnchor><xdr:from><xdr:col>2</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>500000</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from>` +
			`<xdr:ext cx="95250" cy="95250"/><xdr:sp><xdr:spPr><a:prstGeom prst="rect"/><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></xdr:spPr></xdr:sp><xdr:clientData/></xdr:oneCellAnchor></xdr:wsDr>`,
	}
	if d, err = Load(workbookWith(t, files, "", [2]string{"Far", rowsOfValues([]float64{1}) + `<drawing r:id="rIdD"/>`})); err != nil {
		t.Fatal(err)
	}
	if b, err = d.Read("sheet1.xhtml"); err != nil {
		t.Fatal(err)
	}
	if rows := strings.Count(string(b), `<tr id="r`); rows != 1+xlsxMaxGap {
		t.Errorf("a drawing 500000 rows down lays out %d rows, want %d", rows, 1+xlsxMaxGap)
	}
}
