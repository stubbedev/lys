package html

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// equationDeck is a slide holding an equation as PowerPoint writes one:
// a text box, in a markup compatibility choice that requires Office
// 2010's drawing, whose paragraph holds the display equation x² = a/b
// in 28 point red, its fallback a text box saying so.
func equationDeck(t *testing.T) []byte {
	t.Helper()
	const m = `xmlns:m="http://schemas.openxmlformats.org/officeDocument/2006/math"`
	run := func(text string) string {
		return `<m:r><a:rPr lang="en-US" sz="2800" i="1"><a:solidFill><a:srgbClr val="C00000"/></a:solidFill><a:latin typeface="Cambria Math"/></a:rPr><m:t>` + text + `</m:t></m:r>`
	}
	eq := `<a14:m xmlns:a14="http://schemas.microsoft.com/office/drawing/2010/main"><m:oMathPara ` + m + `><m:oMathParaPr><m:jc m:val="centerGroup"/></m:oMathParaPr><m:oMath>` +
		`<m:sSup><m:e>` + run("x") + `</m:e><m:sup>` + run("2") + `</m:sup></m:sSup>` + run("=") +
		`<m:f><m:num>` + run("a") + `</m:num><m:den>` + run("b") + `</m:den></m:f></m:oMath></m:oMathPara></a14:m>`
	box := func(body string) string {
		return `<p:sp><p:nvSpPr><p:cNvPr id="2" name="Eq"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr>` + xfrm(60, 80, 360, 120) +
			`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/></p:spPr><p:txBody><a:bodyPr anchor="ctr"/><a:p>` + body + `</a:p></p:txBody></p:sp>`
	}
	return slideDeck(t, `<mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"><mc:Choice xmlns:a14="http://schemas.microsoft.com/office/drawing/2010/main" Requires="a14">`+
		box(eq)+`</mc:Choice><mc:Fallback>`+box(`<a:r><a:t>Fallback picture</a:t></a:r>`)+`</mc:Fallback></mc:AlternateContent>`, "", nil)
}

// A slide's equation draws as Word's do, at its first run's DrawingML
// size, in its runs' colour and typeface: a superscript raised and
// shrunk, a fraction stacked over its bar, its variables in italic; the shape it lies in, a markup
// compatibility choice, draws its choice rather than its fallback. The
// slide draws as its golden.
func TestASlidesEquationDraws(t *testing.T) {
	d, err := Load(equationDeck(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("slide1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	page := string(b)
	for _, want := range []string{`class="math-para"`, `class="m-sup"`, `class="m-num"`, `<i>x</i>`, `font-size:37.33px`, `color:#c00000`, `Cambria Math`} {
		if !strings.Contains(page, want) {
			t.Errorf("the slide holds no %s:\n%s", want, page)
		}
	}
	if m := regexp.MustCompile(`class="m-sup"><span style="([^"]*)"`).FindStringSubmatch(page); m == nil || strings.Contains(m[1], "font-size") {
		t.Errorf("the superscript's run sets a size of its own, which keeps it from shrinking: %v", m)
	}
	if strings.Contains(page, "Fallback") {
		t.Errorf("the slide draws the choice's fallback:\n%s", page)
	}
	golden.Check(t, "testdata", "pptx-equation", pageImage(t, d, 0), golden.Tolerance{})
}
