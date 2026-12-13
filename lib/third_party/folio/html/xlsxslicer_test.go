package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// slicerWorkbook is a sheet with a slicer on its pivot table's Region
// field, in style, in two columns, as Excel writes one: an anchor whose
// markup compatibility choice is the slicer's graphic frame, falling
// back on a shape saying so; the slicer's part, its cache's part (North
// and South selected, East with no data), and its pivot cache, whose
// Office 2010 id is cacheID.
func slicerWorkbook(t *testing.T, style, cacheID string) []byte {
	t.Helper()
	const xdr = `xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	const x14 = `http://schemas.microsoft.com/office/spreadsheetml/2009/9/main`
	anchor := func(inner string) string {
		return `<xdr:twoCellAnchor editAs="oneCell"><xdr:from><xdr:col>1</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>1</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from>` +
			`<xdr:to><xdr:col>5</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>8</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:to>` + inner + `<xdr:clientData/></xdr:twoCellAnchor>`
	}
	frame := `<xdr:graphicFrame macro=""><xdr:nvGraphicFramePr><xdr:cNvPr id="2" name="Region"/><xdr:cNvGraphicFramePr/></xdr:nvGraphicFramePr><xdr:xfrm/>` +
		`<a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/drawing/2010/slicer"><sle:slicer xmlns:sle="http://schemas.microsoft.com/office/drawing/2010/slicer" name="Region"/></a:graphicData></a:graphic></xdr:graphicFrame>`
	fallback := `<xdr:sp><xdr:nvSpPr><xdr:cNvPr id="3" name="Fallback"/><xdr:cNvSpPr/></xdr:nvSpPr><xdr:spPr><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></xdr:spPr>` +
		`<xdr:txBody><a:bodyPr/><a:p><a:r><a:t>This shape represents a table slicer.</a:t></a:r></a:p></xdr:txBody></xdr:sp>`
	files := map[string]string{
		"xl/theme/theme1.xml": officeTheme,
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rIdD" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/>` +
			`<Relationship Id="rIdS" Type="http://schemas.microsoft.com/office/2007/relationships/slicer" Target="../slicers/slicer1.xml"/></Relationships>`,
		"xl/drawings/drawing1.xml": `<xdr:wsDr ` + xdr + `><mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice xmlns:a14="http://schemas.microsoft.com/office/drawing/2010/main" Requires="a14">` +
			anchor(frame) + `</mc:Choice><mc:Fallback>` + anchor(fallback) + `</mc:Fallback></mc:AlternateContent></xdr:wsDr>`,
		"xl/slicers/slicer1.xml": `<slicers xmlns="` + x14 + `"><slicer name="Region" cache="Slicer_Region" caption="Region" columnCount="2" rowHeight="241300" style="` + style + `"/></slicers>`,
		"xl/slicerCaches/slicerCache1.xml": `<slicerCacheDefinition xmlns="` + x14 + `" name="Slicer_Region" sourceName="Region"><pivotTables><pivotTable tabId="1" name="PivotTable1"/></pivotTables>` +
			`<data><tabular pivotCacheId="7"><items count="4"><i x="1" s="1"/><i x="0" s="1"/><i x="3"/><i x="2" nd="1"/></items></tabular></data></slicerCacheDefinition>`,
		"xl/pivotCache/pivotCacheDefinition1.xml": `<pivotCacheDefinition xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><cacheFields count="2">` +
			`<cacheField name="Sales"><sharedItems containsNumber="1"/></cacheField><cacheField name="Region"><sharedItems count="4"><s v="South"/><s v="North"/><s v="East"/><s v="West"/></sharedItems></cacheField></cacheFields>` +
			`<extLst><ext uri="{725AE2AE-9491-48be-B2B4-4EB974FC3084}"><x14:pivotCacheDefinition xmlns:x14="` + x14 + `" pivotCacheId="` + cacheID + `"/></ext></extLst></pivotCacheDefinition>`,
	}
	rels := `<Relationship Id="th" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/>` +
		`<Relationship Id="pc" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/pivotCacheDefinition" Target="pivotCache/pivotCacheDefinition1.xml"/>` +
		`<Relationship Id="sc" Type="http://schemas.microsoft.com/office/2007/relationships/slicerCache" Target="slicerCaches/slicerCache1.xml"/>`
	return workbookWith(t, files, rels, [2]string{"Slicer", rowsOfValues([]float64{1}) + `<drawing r:id="rIdD"/>`})
}

// slicerPicture is the slicer picture the sheet of workbook data shows,
// and the sheet's page.
func slicerPicture(t *testing.T, data []byte) (*Document, string, string) {
	t.Helper()
	d, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("sheet1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for name := range strings.SplitSeq(page, `src="`) {
		if name, _, ok := strings.Cut(name, `"`); ok && strings.HasPrefix(name, "slicer") {
			pic, err := d.Read(name)
			if err != nil {
				t.Fatal(err)
			}
			return d, page, string(pic)
		}
	}
	return d, page, ""
}

// A sheet's slicer draws from its cache: its caption, its items in the
// cache's order named by their pivot cache's field, the selected ones
// filled in its style's tint of the first accent, the one with no data
// greyed, and not the fallback Excel writes beside it. The page draws
// as its golden.
func TestASlicerDrawsItsItemsAndSelection(t *testing.T) {
	d, page, pic := slicerPicture(t, slicerWorkbook(t, "SlicerStyleLight1", "7"))
	if pic == "" || strings.Contains(page, "represents a table slicer") {
		t.Fatalf("the slicer draws no picture of its own: %s", page)
	}
	items := []string{">Region<", ">North<", ">South<", ">West<", ">East<"}
	at := -1
	for _, it := range items {
		i := strings.Index(pic, it)
		if i <= at {
			t.Fatalf("%s is not where it belongs in %s", it, pic)
		}
		at = i
	}
	selected := `fill="` + tinted("#4472c4", 0.6) + `"`
	if n := strings.Count(pic, selected); n != 2 {
		t.Errorf("%d items are filled as selected, want 2: %s", n, pic)
	}
	if !strings.Contains(pic, `fill="#bfbfbf">East<`) || strings.Contains(pic, `fill="#bfbfbf">West<`) {
		t.Errorf("the item with no data is not the one greyed: %s", pic)
	}
	golden.Check(t, "testdata", "xlsx-slicer", pageImage(t, d, 0), golden.Tolerance{})
}

// A dark slicer style fills its selected items with its accent and
// writes them white.
func TestADarkSlicerFillsItsSelectionWithItsAccent(t *testing.T) {
	_, _, pic := slicerPicture(t, slicerWorkbook(t, "SlicerStyleDark2", "7"))
	if n := strings.Count(pic, `fill="#ed7d31"`); n != 2 {
		t.Errorf("%d items are filled in the second accent, want 2: %s", n, pic)
	}
}

// A slicer whose cache names a pivot cache the workbook does not have
// draws Excel's fallback in its place.
func TestASlicerWithoutItsPivotCacheFallsBack(t *testing.T) {
	_, page, pic := slicerPicture(t, slicerWorkbook(t, "SlicerStyleLight1", "8"))
	if pic != "" || !strings.Contains(page, "represents a table slicer") {
		t.Errorf("a slicer without its pivot cache draws %q on %s", pic, page)
	}
}
