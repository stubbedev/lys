package confined_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/imagedecode/confined"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
)

// A file of a form of its format the helper does not decode fails as
// unsupported, one of more pixels than allowed as too large, and one
// whose bytes are wrong as damaged.
func TestAFileFailsAsTheHelpersErrorForWhyItFails(t *testing.T) {
	dir := t.TempDir()
	exr := imagedecodetest.EXR(4, 4, hdrPixels(imagedecodetest.Gradient(4, 4), 1), false, false, imagedecodetest.EXRNone)
	tiled := bytes.Clone(exr)
	tiled[5] |= 0x02
	for _, c := range []struct {
		name      string
		data      []byte
		maxPixels int
		want      error
	}{
		{"tiled.exr", tiled, 1 << 20, dochelper.ErrUnsupported},
		{"large.exr", exr, 15, dochelper.ErrTooLarge},
		{"cut.exr", exr[:len(exr)-4], 1 << 20, dochelper.ErrDamaged},
	} {
		path := filepath.Join(dir, c.name)
		if err := os.WriteFile(path, c.data, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := confined.DecodeFile(path, c.maxPixels, 0); !errors.Is(err, c.want) {
			t.Errorf("%s = %v, want %v", c.name, err, c.want)
		}
	}
}

// The helper decodes a raw file to fit what it is asked for: a
// thumbnail from the camera's preview where the preview fills it, the
// full picture developed where the preview is smaller than the photo.
func TestTheHelperDecodesARawFileToFitTheAsk(t *testing.T) {
	o := shot(96, 64, "RGGB", imagedecodetest.DNGOptions{Preview: imagedecodetest.JPEG(48, 32, color.NRGBA{200, 40, 40, 255})})
	path := filepath.Join(t.TempDir(), "shot.dng")
	if err := os.WriteFile(path, imagedecodetest.DNG(o), 0o600); err != nil {
		t.Fatal(err)
	}
	for side, want := range map[int]image.Point{40: image.Pt(48, 32), 0: image.Pt(96, 64)} {
		img, err := confined.DecodeFile(path, 1<<20, side)
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Size() != want {
			t.Errorf("to fit %d, the raw file decodes to %v, want %v", side, img.Bounds().Size(), want)
		}
	}
}
