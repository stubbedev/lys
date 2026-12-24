package filemagic

import (
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/mediatype"
)

func TestAPictureIsKnownByItsFirstBytes(t *testing.T) {
	const bmp = "BM\x3a\x00\x00\x00\x00\x00\x00\x00\x36\x00\x00\x00\x28\x00\x00\x00"
	for name, c := range map[string]struct{ data, want string }{
		"PNG":                {PNG + "\x00\x00\x00\rIHDR", mediatype.PNG},
		"JPEG":               {JPEG + "\xff\xe0", mediatype.JPEG},
		"GIF87a":             {"GIF87a", mediatype.GIF},
		"GIF89a":             {"GIF89a", mediatype.GIF},
		"WebP":               {"RIFF\x00\x01\x00\x00WEBPVP8 ", mediatype.WebP},
		"BMP":                {bmp + "\x01\x00", mediatype.BMP},
		"nothing":            {"", ""},
		"text":               {"hello", ""},
		"text beginning BM":  {"BMW will call you back on Tuesday", ""},
		"a cut BMP":          {bmp[:len(bmp)-1], ""},
		"another RIFF":       {"RIFF\x00\x01\x00\x00WAVEfmt ", ""},
		"a cut RIFF":         {"RIFF\x00\x01", ""},
		"HTML":               {"<html>", ""},
		"a PNG further down": {" " + PNG, ""},
		"SVG":                {`<svg xmlns="http://www.w3.org/2000/svg"/>`, ""},
	} {
		if got, ok := Picture([]byte(c.data)); got != c.want || ok != (c.want != "") {
			t.Errorf("%s reads as %q, %v, want %q", name, got, ok, c.want)
		}
		if len(c.data) > PictureHead {
			if got, _ := Picture([]byte(c.data[:PictureHead] + strings.Repeat("x", 100))); got != c.want {
				t.Errorf("%s reads as %q by its head, want %q", name, got, c.want)
			}
		}
	}
}

func TestAnSVGDocumentIsMarkupWithItsElement(t *testing.T) {
	const svg = `<svg xmlns="http://www.w3.org/2000/svg"/>`
	for data, want := range map[string]bool{
		svg: true,
		"\ufeff\n<?xml version=\"1.0\"?>\n<!-- drawn -->" + svg: true,
		"see <svg> for more": false,
		"<html></html>":      false,
		"":                   false,
		"<!--" + strings.Repeat("x", svgHead) + "-->" + svg: false,
	} {
		if got := SVG([]byte(data)); got != want {
			t.Errorf("%.40q is an SVG document %v, want %v", data, got, want)
		}
	}
}
