package html

import (
	"image/color"
	"math"
	"strings"
	"testing"
)

// pcaRing compresses points with Bing's Point Compression Algorithm.
func pcaRing(points [][2]float64) string {
	var b strings.Builder
	lat, lon := 0, 0
	for _, p := range points {
		y, x := int(math.Round(p[0]*1e5)), int(math.Round(p[1]*1e5))
		dy, dx := y-lat, x-lon
		lat, lon = y, x
		dy, dx = dy<<1^dy>>31, dx<<1^dx>>31
		index := (dy+dx)*(dy+dx+1)/2 + dy
		for {
			rem := index & 31
			index = (index - rem) / 32
			if index > 0 {
				rem += 32
			}
			b.WriteByte(pcaAlphabet[rem])
			if index == 0 {
				break
			}
		}
	}
	return b.String()
}

// square is the ring of a square of side degrees with its south-west
// corner at lat, lon.
func square(lat, lon, side float64) string {
	return pcaRing([][2]float64{{lat, lon}, {lat + side, lon}, {lat + side, lon + side}, {lat, lon + side}})
}

// regionMapPart is a chartex part of a region map of Red, Green and
// Blue (whose entity its data names by id) with values 10, 30 and none,
// and a fourth region it has no data for, its geography cached in the
// clear when clear is set, else only in Bing's binary form.
func regionMapPart(clear bool) string {
	cache := `<cx:binary>AAAA</cx:binary>`
	if clear {
		var q strings.Builder
		for _, e := range [][3]string{{"R1", "Red", square(40, 0, 5)}, {"G1", "Green", square(40, 6, 5)}, {"B1", "Blue", square(46, 0, 5)}, {"X1", "Other", square(46, 6, 5)}} {
			q.WriteString(`<cx:geoDataEntityQueryResult><cx:geoDataEntityQuery entityType="CountryRegion" entityId="` + e[0] + `"/><cx:geoData entityName="` + e[1] + `" entityId="` + e[0] +
				`" east="0" west="0" north="0" south="0"><cx:geoPolygons><cx:geoPolygon polygonId="1" numPoints="4" pcaRings="1,` + e[2] + `"/></cx:geoPolygons></cx:geoData></cx:geoDataEntityQueryResult>`)
		}
		cache = `<cx:clear><cx:geoDataEntityQueryResults>` + q.String() + `</cx:geoDataEntityQueryResults></cx:clear>`
	}
	return `<cx:chartSpace ` + chartexNS + `><cx:chartData><cx:data id="0"><cx:strDim type="cat"><cx:f>Sheet1!$A$2:$A$4</cx:f>` + lvl([]string{"Red", "Green", "Blue"}) + `</cx:strDim>` +
		`<cx:strDim type="entityId">` + lvl([]string{"", "G1", ""}) + `</cx:strDim><cx:numDim type="colorVal">` + `<cx:lvl ptCount="3"><cx:pt idx="0">10</cx:pt><cx:pt idx="1">30</cx:pt></cx:lvl></cx:numDim>` +
		`</cx:data></cx:chartData><cx:chart><cx:plotArea><cx:plotAreaRegion><cx:series layoutId="regionMap" uniqueId="{1}"><cx:tx><cx:txData><cx:v>Sales</cx:v></cx:txData></cx:tx>` +
		`<cx:dataId val="0"/><cx:layoutPr><cx:geography cultureLanguage="en-US" cultureRegion="US" attribution="Powered by Bing"><cx:geoCache provider="{E9337A44-BEBE-4D9F-B70C-5C5E7DAFC167}">` +
		cache + `</cx:geoCache></cx:geography></cx:layoutPr></cx:series></cx:plotAreaRegion></cx:plotArea><cx:legend pos="r"/></cx:chart></cx:chartSpace>`
}

// A region map draws as a choropleth from the geography it caches in
// the clear: each region filled by its value from near white to the
// series' colour, a region its data names by id or by name, one without
// a value in grey, with its scale's legend; a map cached only in Bing's
// binary form draws nothing, for its replacement to show. The map draws
// as its golden.
func TestARegionMapDrawsFromItsCachedGeography(t *testing.T) {
	root, err := parseXML([]byte(regionMapPart(true)))
	if err != nil {
		t.Fatal(err)
	}
	svg, ok := chartexSVG(root, ooxmlTheme{colors: map[string]string{}}, 360, 240)
	if !ok {
		t.Fatal("the region map draws nothing")
	}
	accent := ooxmlTheme{colors: map[string]string{}}.accent(0)
	for _, want := range []string{`fill="` + accent + `"`, `fill="` + blend(accent, "#ffffff", 0.1) + `"`, `fill="#f2f2f2"`, `id="regionScale"`, `>30</text>`, `>10</text>`} {
		if !strings.Contains(svg, want) {
			t.Errorf("the region map draws %s, want %s in it", svg, want)
		}
	}
	if n := strings.Count(svg, `fill="#f2f2f2"`); n != 2 {
		t.Errorf("%d regions draw without a value, want Blue and the other", n)
	}
	checkChartGolden(t, "chartex-regionmap", svg)
	if root, err = parseXML([]byte(regionMapPart(false))); err != nil {
		t.Fatal(err)
	}
	if svg, ok := chartexSVG(root, ooxmlTheme{}, 360, 240); ok {
		t.Errorf("a region map cached only in Bing's binary form draws %.200s", svg)
	}
}

// A ring compressed with Bing's Point Compression Algorithm reads as its
// points; one of a character outside the algorithm's, one cut short, or
// past the points read, reads as none.
func TestBingPointCompressionReads(t *testing.T) {
	want := [][2]float64{{35.89431, -110.72522}, {35.89393, -110.72578}, {-12.5, 170}, {0, 0}}
	budget := 10
	got, ok := pcaPoints(pcaRing(want), &budget)
	if !ok || len(got) != len(want) || budget != 6 {
		t.Fatalf("the ring reads as %v, %v, budget %d", got, ok, budget)
	}
	for i := range want {
		if math.Abs(got[i][0]-want[i][0]) > 1e-9 || math.Abs(got[i][1]-want[i][1]) > 1e-9 {
			t.Errorf("point %d reads %v, want %v", i, got[i], want[i])
		}
	}
	for _, bad := range []string{"A!", "z", strings.Repeat("z", 20) + "A"} {
		b := 10
		if pts, ok := pcaPoints(bad, &b); ok {
			t.Errorf("%q reads as %v", bad, pts)
		}
	}
	b := 1
	if _, ok := pcaPoints(pcaRing(want), &b); ok {
		t.Error("a ring past the points read reads")
	}
}

// regionMapWorkbook is a sheet whose drawing holds a region map, as
// Excel writes one: a markup compatibility choice of the chart, its
// geography cached in the clear where clear is set, and a fallback text
// box saying the chart is not available.
func regionMapWorkbook(t *testing.T, clear bool) []byte {
	t.Helper()
	const xdr = `xmlns:xdr="http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	anchor := func(inner string) string {
		return `<xdr:twoCellAnchor><xdr:from><xdr:col>1</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>1</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:from>` +
			`<xdr:to><xdr:col>6</xdr:col><xdr:colOff>0</xdr:colOff><xdr:row>12</xdr:row><xdr:rowOff>0</xdr:rowOff></xdr:to>` + inner + `<xdr:clientData/></xdr:twoCellAnchor>`
	}
	chart := `<xdr:graphicFrame macro=""><xdr:nvGraphicFramePr><xdr:cNvPr id="2" name="Map"/><xdr:cNvGraphicFramePr/></xdr:nvGraphicFramePr><xdr:xfrm/>` +
		`<a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/drawing/2014/chartex"><cx:chart xmlns:cx="http://schemas.microsoft.com/office/drawing/2014/chartex" r:id="rIdC"/></a:graphicData></a:graphic></xdr:graphicFrame>`
	fallback := `<xdr:sp><xdr:nvSpPr><xdr:cNvPr id="3" name="Fallback"/><xdr:cNvSpPr/></xdr:nvSpPr><xdr:spPr><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></xdr:spPr>` +
		`<xdr:txBody><a:bodyPr/><a:p><a:r><a:t>This chart isn't available in your version of Excel.</a:t></a:r></a:p></xdr:txBody></xdr:sp>`
	files := map[string]string{
		"xl/worksheets/_rels/sheet1.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rIdD" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/drawing" Target="../drawings/drawing1.xml"/></Relationships>`,
		"xl/drawings/drawing1.xml": `<xdr:wsDr ` + xdr + `><mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice xmlns:cx4="http://schemas.microsoft.com/office/drawing/2016/5/10/chartex" Requires="cx4">` +
			anchor(chart) + `</mc:Choice><mc:Fallback>` + anchor(fallback) + `</mc:Fallback></mc:AlternateContent></xdr:wsDr>`,
		"xl/drawings/_rels/drawing1.xml.rels": `<Relationships ` + relsNS + `><Relationship Id="rIdC" Type="http://schemas.microsoft.com/office/2014/relationships/chartEx" Target="../charts/chartEx1.xml"/></Relationships>`,
		"xl/charts/chartEx1.xml":              regionMapPart(clear),
	}
	return workbookWith(t, files, "", [2]string{"Map", rowsOfValues([]float64{1}) + `<drawing r:id="rIdD"/>`})
}

// A sheet's region map draws where its geography is cached in the
// clear, and its markup compatibility choice's fallback, Excel's text
// saying so, where it is cached only in Bing's binary form.
func TestASheetsRegionMapFallsBackWithoutItsGeography(t *testing.T) {
	for _, clear := range []bool{true, false} {
		d, err := Load(regionMapWorkbook(t, clear))
		if err != nil {
			t.Fatal(err)
		}
		b, err := d.Read("sheet1.xhtml")
		if err != nil {
			t.Fatal(err)
		}
		page := string(b)
		if strings.Contains(page, `alt="Map"`) != clear || strings.Contains(page, "isn't available") == clear {
			t.Errorf("a region map cached in the clear %v draws %s", clear, page)
		}
	}
}

// A slide's region map cached only in Bing's binary form shows its
// markup compatibility choice's fallback, the picture PowerPoint keeps
// of it.
func TestASlidesRegionMapFallsBackToItsPicture(t *testing.T) {
	frame := `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="2" name="Map"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr>` +
		`<p:xfrm>` + strings.TrimSuffix(strings.TrimPrefix(xfrm(40, 40, 320, 200), "<a:xfrm>"), "</a:xfrm>") + `</p:xfrm>` +
		`<a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/drawing/2014/chartex"><cx:chart xmlns:cx="http://schemas.microsoft.com/office/drawing/2014/chartex" r:id="rIdC"/></a:graphicData></a:graphic></p:graphicFrame>`
	pic := `<p:pic><p:nvPicPr><p:cNvPr id="3" name="Map"/><p:cNvPicPr/><p:nvPr/></p:nvPicPr><p:blipFill><a:blip r:embed="rIdP"/></p:blipFill><p:spPr>` + xfrm(40, 40, 320, 200) + `</p:spPr></p:pic>`
	deck := slideDeck(t, `<mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice xmlns:cx4="http://schemas.microsoft.com/office/drawing/2016/5/10/chartex" Requires="cx4">`+
		frame+`</mc:Choice><mc:Fallback>`+pic+`</mc:Fallback></mc:AlternateContent>`,
		pptxRel("rIdC", "chartEx", "../charts/chartEx1.xml")+pptxRel("rIdP", "image", "../media/map.png"),
		map[string]string{"ppt/charts/chartEx1.xml": regionMapPart(false), "ppt/media/map.png": pngOf(t, 8, 8, color.NRGBA{G: 255, A: 255})})
	d, err := Load(deck)
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("slide1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `<img src="ppt/media/map.png"`) {
		t.Errorf("the slide shows no fallback picture: %s", b)
	}
}

// regionMapDoc is a Word document of a region map in line, as Word
// writes one: a markup compatibility choice of the chart, its geography
// cached in the clear where clear is set, and a fallback picture.
func regionMapDoc(t *testing.T, clear bool) []byte {
	t.Helper()
	inline := func(graphic string) string {
		return `<w:drawing><wp:inline><wp:extent cx="3048000" cy="1905000"/><wp:docPr id="1" name="Map"/>` + graphic + `</wp:inline></w:drawing>`
	}
	chart := `<a:graphic><a:graphicData uri="http://schemas.microsoft.com/office/drawing/2014/chartex"><cx:chart xmlns:cx="http://schemas.microsoft.com/office/drawing/2014/chartex" r:id="rIdC"/></a:graphicData></a:graphic>`
	pic := `<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture"><pic:pic xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture">` +
		`<pic:blipFill><a:blip r:embed="rIdP"/></pic:blipFill></pic:pic></a:graphicData></a:graphic>`
	run := `<w:r><mc:AlternateContent><mc:Choice Requires="cx4">` + inline(chart) + `</mc:Choice><mc:Fallback>` + inline(pic) + `</mc:Fallback></mc:AlternateContent></w:r>`
	return zipOf(t, map[string]string{
		"[Content_Types].xml":          `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"word/document.xml":            `<w:document ` + wordNS + ` ` + drawingNS + ` ` + shapeNS + `><w:body><w:p>` + run + `</w:p></w:body></w:document>`,
		"word/_rels/document.xml.rels": `<Relationships ` + relsNS + `>` + pptxRel("rIdC", "chartEx", "charts/chartEx1.xml") + pptxRel("rIdP", "image", "media/map.png") + `</Relationships>`,
		"word/charts/chartEx1.xml":     regionMapPart(clear),
		"word/media/map.png":           pngOf(t, 8, 8, color.NRGBA{G: 255, A: 255}),
	})
}

// A Word document's region map draws where its geography is cached in
// the clear, and its markup compatibility choice's fallback picture
// where it is cached only in Bing's binary form.
func TestAWordDocumentsRegionMapFallsBackToItsPicture(t *testing.T) {
	for _, clear := range []bool{true, false} {
		d, err := Load(regionMapDoc(t, clear))
		if err != nil {
			t.Fatal(err)
		}
		b, err := d.Read(d.Spine()[0].Path)
		if err != nil {
			t.Fatal(err)
		}
		page := string(b)
		if strings.Contains(page, `src="chart1.svg"`) != clear || strings.Contains(page, `src="word/media/map.png"`) == clear {
			t.Errorf("a region map cached in the clear %v draws %s", clear, page)
		}
	}
}
