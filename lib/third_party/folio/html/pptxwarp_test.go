package html

import (
	"regexp"
	"strconv"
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

// A slide's WordArt warps its text as its preset says: an arch and a
// circle lay it along their path, in its runs' colours and outlines,
// shrunk to fit a path too short for it; a wave and an inflated text bend
// its outlines between their warps' two paths. The slide draws as its
// golden.
func TestASlidesWordArtFollowsItsWarp(t *testing.T) {
	d, err := Load(wordArtDeck(t))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Read("slide1.xhtml")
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
		t.Fatalf("the slide draws %d WordArt, want 4", len(pics))
	}
	for i, col := range []string{`fill="#c00000"`, `fill="#2e75b6"`, `fill="#548235"`, `fill="#7030a0"`} {
		along := i == 0 || i == 2
		if strings.Contains(pics[i], `<textPath href="#warp"`) != along || !strings.Contains(pics[i], col) || !strings.Contains(pics[i], `stroke="#000000"`) {
			t.Errorf("WordArt %d draws %.300q, want it in %s outlined in black, along its path %v", i, pics[i], col, along)
		}
	}
	if !strings.Contains(pics[2], "textLength=") {
		t.Error("the circle's text, too long for it, is not fitted to its path")
	}
	for _, i := range []int{1, 3} {
		if !strings.Contains(pics[i], `<path d="M`) {
			t.Errorf("WordArt %d bends no outlines: %.300q", i, pics[i])
		}
	}
	if page := string(b); strings.Contains(page, ">Puffy</span>") || strings.Contains(page, ">ARCHED TITLE</span>") {
		t.Errorf("a WordArt draws as plain text: %s", page)
	}
	golden.Check(t, "testdata", "pptx-wordart", pageImage(t, d, 0), golden.Tolerance{})
}

// Every preset text warp draws: those of one path along it, the rest,
// the envelopes, bending their text's outlines inside the box; a warp
// that is none, or no preset, draws as plain text.
func TestEveryPresetTextWarpDraws(t *testing.T) {
	runs := []warpRun{{text: "Warped", size: 24, fill: "#000000", bold: true}}
	n := 0
	for name := range presetTextWarps() {
		svg, ok := warpSVG(name, nil, runs, "sans-serif", 200, 100)
		if !ok || !strings.Contains(svg, `<textPath`) && !strings.Contains(svg, `<path d="M`) {
			t.Errorf("%s draws %.200q", name, svg)
			continue
		}
		for _, p := range regexp.MustCompile(`[ML](-?[0-9.]+) (-?[0-9.]+)`).FindAllStringSubmatch(svg, -1) {
			x, _ := strconv.ParseFloat(p[1], 64)
			y, _ := strconv.ParseFloat(p[2], 64)
			if x < -1 || x > 201 || y < -1 || y > 101 {
				t.Errorf("%s draws at %g, %g, outside its box", name, x, y)
				break
			}
		}
		n++
	}
	if n < 40 {
		t.Errorf("%d preset text warps draw, want every one", n)
	}
	for _, name := range []string{"textNoShape", "textNoSuchWarp", ""} {
		if svg, ok := warpSVG(name, nil, runs, "sans-serif", 200, 100); ok {
			t.Errorf("%q draws %.100q, want plain text", name, svg)
		}
	}
	adj, err := parseXML([]byte(`<a:avLst xmlns:a="a"><a:gd name="adj" fmla="val 50000"/></a:avLst>`))
	if err != nil {
		t.Fatal(err)
	}
	plain, _ := warpSVG("textInflate", nil, runs, "sans-serif", 200, 100)
	puffed, _ := warpSVG("textInflate", adj, runs, "sans-serif", 200, 100)
	if plain == puffed {
		t.Error("an inflate's adjust value bends its text no further")
	}
}
