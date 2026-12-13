package html

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/golden"
)

// wordArtShape is a shape of no fill whose text text, in size points
// and the colour hex outlined in black, its body warps as prst.
func wordArtShape(id, prst, text string, size int, hex string, x, y, w, h int) string {
	return `<p:sp><p:nvSpPr><p:cNvPr id="` + id + `" name="w"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr><p:spPr>` + xfrm(x, y, w, h) +
		`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/></p:spPr><p:txBody><a:bodyPr wrap="none"><a:prstTxWarp prst="` + prst + `"><a:avLst/></a:prstTxWarp></a:bodyPr>` +
		`<a:p><a:r><a:rPr sz="` + itoa(size*100) + `" b="1"><a:ln w="9525"><a:solidFill><a:srgbClr val="000000"/></a:solidFill></a:ln>` +
		`<a:solidFill><a:srgbClr val="` + hex + `"/></a:solidFill></a:rPr><a:t>` + text + `</a:t></a:r></a:p></p:txBody></p:sp>`
}

// wordArtDeck is a slide of WordArt: an arch, a wave, a circle and a
// puffed text, whose warp bends each glyph and draws as plain text.
func wordArtDeck(t *testing.T) []byte {
	t.Helper()
	return slideDeck(t, wordArtShape("2", "textArchUp", "ARCHED TITLE", 28, "C00000", 20, 10, 280, 140)+
		wordArtShape("3", "textWave1", "Waving along", 24, "2E75B6", 20, 170, 280, 80)+
		wordArtShape("4", "textCircle", "ROUND AND ROUND AND ROUND AND ROUND", 14, "548235", 320, 30, 140, 140)+
		wordArtShape("5", "textInflate", "Puffy", 24, "7030A0", 320, 230, 140, 60), "", nil)
}

// A slide's WordArt lays its text along its warp's path, in its runs'
// colours and outlines, shrunk to fit a path too short for it; a warp
// that bends glyphs rather than lay them along a path draws its text
// plain. The slide draws as its golden.
func TestASlidesWordArtFollowsItsWarp(t *testing.T) {
	d, err := Load(wordArtDeck(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("slide1.xhtml")
	if err != nil {
		t.Fatal(err)
	}
	pics := map[string]string{}
	for k := 1; k < 10; k++ {
		pic, err := d.Read("shape" + itoa(k) + ".svg")
		if err != nil {
			continue
		}
		for _, text := range []string{"ARCHED TITLE", "Waving along", "ROUND AND ROUND AND ROUND AND ROUND"} {
			if strings.Contains(string(pic), ">"+text+"<") {
				pics[text] = string(pic)
			}
		}
	}
	for text, col := range map[string]string{"ARCHED TITLE": `fill="#c00000"`, "Waving along": `fill="#2e75b6"`, "ROUND AND ROUND AND ROUND AND ROUND": `fill="#548235"`} {
		pic := pics[text]
		if !strings.Contains(pic, `<textPath href="#warp"`) || !strings.Contains(pic, col) || !strings.Contains(pic, `stroke="#000000"`) {
			t.Errorf("%s draws %q, want it along a path in %s outlined in black", text, pic, col)
		}
	}
	if !strings.Contains(pics["ROUND AND ROUND AND ROUND AND ROUND"], "textLength=") || strings.Contains(pics["Waving along"], "textLength=") {
		t.Error("the circle's text, too long for it, is not fitted to its path, or the wave's, which fits, is")
	}
	if page := string(b); !strings.Contains(page, ">Puffy</span>") || strings.Contains(page, ">ARCHED TITLE</span>") {
		t.Errorf("the puffed text is not plain, or the arch is: %s", page)
	}
	golden.Check(t, "testdata", "pptx-wordart", pageImage(t, d, 0), golden.Tolerance{})
}
