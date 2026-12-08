package html

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

// A loose HTML file reading beside it draws a picture it names in its
// directory, and not one outside it however it names it; read from
// bytes alone it draws neither.
func TestALooseHTMLFileReadsThePartsBesideIt(t *testing.T) {
	outer := t.TempDir()
	dir := filepath.Join(outer, "page")
	if err := os.MkdirAll(filepath.Join(dir, "img"), 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(path string, c color.NRGBA) {
		if err := os.WriteFile(path, []byte(pngOf(t, 4, 4, c)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(dir, "img", "red.png"), color.NRGBA{255, 0, 0, 255})
	write(filepath.Join(outer, "blue.png"), color.NRGBA{0, 0, 255, 255})
	markup := []byte(`<html><body style="margin:0"><img src="img/red.png" style="width:40px;height:40px;display:block"/>` +
		`<img src="../blue.png" style="width:40px;height:40px;display:block"/><img src="` + filepath.Join(outer, "blue.png") + `" style="width:40px;height:40px;display:block"/></body></html>`)
	count := func(d *Document) (red, blue int) {
		img := pageImage(t, d, 0)
		for k := 0; k+3 < len(img.Pix); k += 4 {
			switch [3]byte{img.Pix[k], img.Pix[k+1], img.Pix[k+2]} {
			case [3]byte{255, 0, 0}:
				red++
			case [3]byte{0, 0, 255}:
				blue++
			}
		}
		return red, blue
	}
	d, err := Load(markup)
	if err != nil {
		t.Fatal(err)
	}
	if red, blue := count(d); red != 0 || blue != 0 {
		t.Errorf("read from bytes alone the page draws %d red and %d blue pixels, want neither picture", red, blue)
	}
	beside, err := Load(markup)
	if err != nil {
		t.Fatal(err)
	}
	if err := beside.ReadBeside(dir); err != nil {
		t.Fatal(err)
	}
	defer beside.Close()
	if red, blue := count(beside); red < 40*40*9/10 || blue != 0 {
		t.Errorf("reading beside it the page draws %d red and %d blue pixels, want the picture in its directory and none outside it", red, blue)
	}
}
