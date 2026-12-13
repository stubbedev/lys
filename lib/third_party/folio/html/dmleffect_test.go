package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// effectShape is a shape of preset geom filled in accent 1, its effect
// list effects, or, with effects empty, its style naming the theme's
// first effect style in accent 2.
func effectShape(id, geom, effects string, x, y, w, h int) string {
	style := ""
	if effects == "" {
		style = `<p:style><a:lnRef idx="0"><a:schemeClr val="accent1"/></a:lnRef><a:fillRef idx="0"><a:schemeClr val="accent1"/></a:fillRef>` +
			`<a:effectRef idx="1"><a:schemeClr val="accent2"/></a:effectRef><a:fontRef idx="minor"/></p:style>`
	} else {
		effects = `<a:effectLst>` + effects + `</a:effectLst>`
	}
	return `<p:sp><p:nvSpPr><p:cNvPr id="` + id + `" name="e"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr>` + xfrm(x, y, w, h) +
		`<a:prstGeom prst="` + geom + `"><a:avLst/></a:prstGeom><a:solidFill><a:schemeClr val="accent1"/></a:solidFill>` + effects + `</p:spPr>` + style + `</p:sp>`
}

// effectsDeck is a slide of a rectangle casting a shadow down and to the
// right, an ellipse glowing in accent 2, a rounded rectangle with soft
// edges, and a shape whose style names the theme's first effect style,
// a shadow in its style's colour.
func effectsDeck(t *testing.T) []byte {
	t.Helper()
	theme := strings.Replace(officeTheme, `</a:fmtScheme>`, `<a:effectStyleLst><a:effectStyle><a:effectLst><a:outerShdw blurRad="76200" dist="76200" dir="5400000">`+
		`<a:schemeClr val="phClr"><a:alpha val="50000"/></a:schemeClr></a:outerShdw></a:effectLst></a:effectStyle></a:effectStyleLst></a:fmtScheme>`, 1)
	return slideDeck(t,
		effectShape("2", "rect", `<a:outerShdw blurRad="50800" dist="38100" dir="2700000" algn="tl"><a:srgbClr val="000000"><a:alpha val="40000"/></a:srgbClr></a:outerShdw>`, 30, 30, 160, 100)+
			effectShape("3", "ellipse", `<a:glow rad="101600"><a:schemeClr val="accent2"><a:alpha val="60000"/></a:schemeClr></a:glow>`, 260, 30, 160, 100)+
			effectShape("4", "roundRect", `<a:softEdge rad="63500"/>`, 30, 190, 160, 100)+
			effectShape("5", "rect", "", 260, 190, 160, 100), "", map[string]string{"ppt/theme/theme1.xml": theme})
}

// A slide's shapes draw their effects: an outer shadow offset by its
// distance in its direction, blurred, in its colour and opacity; a glow
// grown round the shape in its colour; soft edges faded;
// and the theme's effect style a shape's style names, in the style's
// colour; the picture grows to hold them. The slide draws as its golden.
func TestASlidesShapesDrawTheirEffects(t *testing.T) {
	d, err := Load(effectsDeck(t))
	if err != nil {
		t.Fatal(err)
	}
	var pics []string
	for k := 1; k < 10; k++ {
		if pic, err := d.Read("shape" + itoa(k) + ".svg"); err == nil {
			pics = append(pics, string(pic))
		}
	}
	if len(pics) != 4 {
		t.Fatalf("the slide draws %d shapes, want 4", len(pics))
	}
	for i, wants := range [][]string{
		{`<feOffset in="shadowBlur" dx="2.83" dy="2.83"`, `flood-color="#000000" flood-opacity="0.4"`, `stdDeviation="2.67"`, `width="181.66"`},
		{`operator="dilate" radius="5.33"`, `flood-color="#ed7d31" flood-opacity="0.6"`},
		{`<feGaussianBlur in="SourceAlpha" stdDeviation="2.67" result="edge"/>`, `<feComposite in="SourceGraphic" in2="edge" operator="in" result="soft"/>`},
		{`<feOffset in="shadowBlur" dx="0" dy="8"`, `flood-color="#ed7d31" flood-opacity="0.5"`},
	} {
		for _, want := range wants {
			if !strings.Contains(pics[i], want) {
				t.Errorf("shape %d draws %s, want %s in it", i+2, pics[i], want)
			}
		}
	}
	golden.Check(t, "testdata", "pptx-effects", pageImage(t, d, 0), golden.Tolerance{})
}

// Effects of reaches that are no number, below zero or past what a
// shape draws are bounded or left out, and a colour that is none draws
// no shadow or glow.
func TestShapeEffectsOutOfRangeAreBounded(t *testing.T) {
	spPr, err := parseXML([]byte(`<p:spPr xmlns:p="p" xmlns:a="a"><a:effectLst><a:outerShdw blurRad="NaN" dist="1e300" dir="Inf"><a:srgbClr val="000000"/></a:outerShdw>` +
		`<a:glow rad="-5"><a:srgbClr val="FF0000"/></a:glow><a:softEdge rad="Inf"/></a:effectLst></p:spPr>`))
	if err != nil {
		t.Fatal(err)
	}
	e := ooxmlTheme{}.shapeEffects(spPr, nil)
	if e.shadowBlur != 0 || e.shadowX != dmlMaxEffect || e.shadowY != 0 || e.glowColor != "" || e.soft != 0 {
		t.Errorf("the effects read %+v, want a shadow reaching %v right unblurred, no glow and no soft edge", e, dmlMaxEffect)
	}
	none, err := parseXML([]byte(`<p:spPr xmlns:p="p" xmlns:a="a"><a:effectLst><a:outerShdw dist="38100"/><a:glow rad="38100"/></a:effectLst></p:spPr>`))
	if err != nil {
		t.Fatal(err)
	}
	if e := (ooxmlTheme{}).shapeEffects(none, nil); !e.none() {
		t.Errorf("effects without colours read %+v", e)
	}
}
