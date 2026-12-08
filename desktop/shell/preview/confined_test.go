package preview

import (
	"image"
	"image/color"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper/dochelpertest"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/desktop/thumbnail"
)

// A Photoshop document shows as a picture, its merged pixels decoded by
// lys-docthumb rather than in this process; one the helper cannot
// decode fails, one past the pictures' budget is too large, and without
// a thumbnailer to run the helper it does not decode, while a PNG still
// decodes here as before.
func TestAPhotoshopDocumentShowsAsAPictureTheHelperDecodes(t *testing.T) {
	h := newHarness(t)
	dir := t.TempDir()
	img := imagedecodetest.Gradient(37, 11)
	psd := writeFile(t, filepath.Join(dir, "art.psd"), imagedecodetest.PSD(img, imagedecodetest.PSDOptions{Mode: imagedecodetest.PSDRGB, Depth: 8, Compression: imagedecodetest.PSDRLE, Alpha: true}))
	png := writeFile(t, filepath.Join(dir, "plain.png"), pngData(t, gradient(8, 8)))
	damaged := writeFile(t, filepath.Join(dir, "damaged.psd"), []byte("8BPS\x00\x01 nothing more"))
	h.src.Thumbnails = thumbnail.New(thumbnail.Config{DocumentHelper: dochelpertest.Installed(t), MIME: h.src.MIME})
	v := h.view(nil)
	h.show(v, psd)
	if v.Renderer() != Image || v.Shape().Size != image.Pt(37, 11) {
		t.Fatalf("the document shows as %v of %v, want a 37x11 picture", v.Renderer(), v.Shape().Size)
	}
	if got := color.NRGBAModel.Convert(v.shown.picture.img.At(36, 10)).(color.NRGBA); got != img.NRGBAAt(36, 10) {
		t.Errorf("the corner pixel is %v, want %v", got, img.NRGBAAt(36, 10))
	}
	h.show(v, damaged)
	if v.Renderer() != Failed || v.shown.failure != Undecodable {
		t.Errorf("a damaged document shows as %v (%v), want it undecodable", v.Renderer(), v.shown.failure)
	}
	v.Close()
	h.src.Pictures = NewPictures(4 * 37 * 11)
	small := h.view(nil)
	h.show(small, psd)
	if small.Renderer() != Image {
		t.Errorf("a document of exactly the budget shows as %v", small.Renderer())
	}
	small.Close()
	h.src.Pictures = NewPictures(4*37*11 - 4)
	tight := h.view(nil)
	h.show(tight, psd)
	if tight.Renderer() != Failed || tight.shown.failure != TooLarge {
		t.Errorf("a document past the budget shows as %v (%v), want it too large", tight.Renderer(), tight.shown.failure)
	}
	h.src.Pictures, h.src.Thumbnails = NewPictures(PictureBudget), nil
	bare := h.view(nil)
	h.show(bare, psd)
	if bare.Renderer() != Failed || bare.shown.failure != Undecodable {
		t.Errorf("with no helper the document shows as %v (%v), want it undecodable", bare.Renderer(), bare.shown.failure)
	}
	h.show(bare, png)
	if bare.Renderer() != Image {
		t.Errorf("with no helper a PNG shows as %v, want it decoded here", bare.Renderer())
	}
}
