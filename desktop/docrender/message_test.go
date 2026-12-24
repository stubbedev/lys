package docrender

import (
	"image"
	"image/color"
	"image/draw"
	"log"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/htmlview"
	"github.com/stubbedev/lys/desktop/htmlview/htmlviewtest"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/mail/body/bodytest"
)

// A message's thumbnail is finished: its pictures, which decode off the
// goroutine that lays it out, are in it, and one that does not decode
// leaves its place to what follows.
func TestAMessagesThumbnailHasItsPictures(t *testing.T) {
	fonts := htmlview.NewFonts(htmlviewtest.Geist{}, func() htmlview.Families {
		return htmlview.Families{Sans: htmlviewtest.Family, Mono: htmlviewtest.Family}
	}, log.New(&logtest.Log{}, "", 0))
	whole := imagedecodetest.PNG(flat(400, 400, color.NRGBA{R: 0xff, A: 0xff}))
	for name, c := range map[string]struct {
		picture []byte
		drawn   bool
	}{
		"whole":   {whole, true},
		"corrupt": {whole[:len(whole)/2], false},
	} {
		path := filepath.Join(t.TempDir(), "menu.eml")
		if err := os.WriteFile(path, bodytest.Sample(c.picture), 0o600); err != nil {
			t.Fatal(err)
		}
		img, err := MessageThumbnail(path, messagePageHeight, fonts)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		drawn := 0
		for y := range img.Rect.Dy() {
			for x := range img.Rect.Dx() {
				if img.RGBAAt(x, y) == htmlviewtest.Red {
					drawn++
				}
			}
		}
		if want := 40 * 40; (drawn == want) != c.drawn || !c.drawn && drawn != 0 {
			t.Errorf("%s: the picture covers %d pixels of the thumbnail; drawn it covers %d", name, drawn, want)
		}
	}
}

func flat(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(img, img.Rect, image.NewUniform(c), image.Point{}, draw.Src)
	return img
}
