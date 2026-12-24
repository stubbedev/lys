package preview

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget"
)

// flatPage is a w x h page of one colour.
func flatPage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
	}
	return img
}

// turn presses key in v and, where it turned a page, pumps the loop
// until that page landed; it reports whether the key turned one.
func (h *harness) turn(v *View, key xkb.Keysym) bool {
	h.t.Helper()
	if !v.Key(key) {
		return false
	}
	h.until("the page turned to", func() bool { return v.Renderer() != Loading })
	return true
}

// showsBelow reports w among what the view shows.
func showsBelow(v *View, w widget.Widget) bool { return slices.Contains(v.visual.Children(), w) }

// shownPage is the indicator under the picture shown, "" for none.
func shownPage(v *View) string {
	if !showsBelow(v, v.pageIndicator) {
		return ""
	}
	return v.pageIndicator.Text()
}

// A TIFF of three pages shows its first, says so under it, and turns
// page by page with Page Down and Page Up, stopping at either end.
func TestATIFFOfSeveralPagesTurnsThemOneByOne(t *testing.T) {
	h := newHarness(t)
	sizes := []image.Point{{40, 30}, {20, 36}, {48, 12}}
	var pages []*image.NRGBA
	for i, s := range sizes {
		pages = append(pages, flatPage(s.X, s.Y, color.NRGBA{R: uint8(60 * (i + 1)), G: 40, B: 200}))
	}
	path := writeFile(t, filepath.Join(t.TempDir(), "scan.tif"), imagedecodetest.PagedTIFF(pages...))
	v := h.view(nil)
	h.show(v, path)
	at := func(page int) {
		t.Helper()
		if v.Renderer() != Image || v.shown.picture.size != sizes[page] {
			t.Fatalf("page %d shows as %v of %v, want a picture of %v", page+1, v.Renderer(), v.shown.picture.size, sizes[page])
		}
		if want := pageOf(shelllocale.Desktop().Integer(int64(page+1)), 3); shownPage(v) != want {
			t.Fatalf("page %d says %q under it, want %q", page+1, shownPage(v), want)
		}
	}
	at(0)
	if h.turn(v, xkb.KeyPageUp) {
		t.Fatal("Page Up turned back from the first page")
	}
	for page := 1; page < 3; page++ {
		if !h.turn(v, xkb.KeyPageDown) {
			t.Fatalf("Page Down did not turn to page %d", page+1)
		}
		at(page)
	}
	if h.turn(v, xkb.KeyPageDown) {
		t.Fatal("Page Down turned past the last page")
	}
	at(2)
	if !h.turn(v, xkb.KeyPageUp) {
		t.Fatal("Page Up did not turn back from the last page")
	}
	at(1)
	v.Fit(image.Pt(200, 150), image.Pt(200, 120))
	at(1)
	other := writeFile(t, filepath.Join(t.TempDir(), "other.tif"), imagedecodetest.PagedTIFF(pages...))
	h.show(v, other)
	at(0)
}

// A TIFF whose link to its second page leads past its end shows its
// first page, with no page to turn to, and says the pages after it are
// damaged.
func TestATIFFWhoseSecondPageIsLostShowsItsFirstAndSaysSo(t *testing.T) {
	h := newHarness(t)
	data := imagedecodetest.PagedTIFF(flatPage(40, 30, color.NRGBA{R: 200}), flatPage(20, 36, color.NRGBA{B: 200}))
	binary.LittleEndian.PutUint32(data[len(data)-4:], uint32(len(data))+4096)
	v := h.view(nil)
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "torn.tif"), data))
	if v.Renderer() != Image || v.shown.picture.size != image.Pt(40, 30) {
		t.Fatalf("the torn TIFF shows as %v of %v, want its 40x30 first page", v.Renderer(), v.shown.picture.size)
	}
	if want := shelllocale.T("preview-pages-damaged"); !showsBelow(v, v.message) || v.message.Text() != want {
		t.Errorf("the torn TIFF says %q, want %q", v.message.Text(), want)
	}
	if shownPage(v) != "" || h.turn(v, xkb.KeyPageDown) {
		t.Errorf("the torn TIFF of one page left says %q under it and turns", shownPage(v))
	}
	whole := writeFile(t, filepath.Join(t.TempDir(), "whole.png"), pngData(t, gradient(8, 8)))
	h.show(v, whole)
	if showsBelow(v, v.message) || shownPage(v) != "" {
		t.Errorf("a PNG after the torn TIFF says %q, page %q", v.message.Text(), shownPage(v))
	}
}

// An MPO turns from its first picture to its second; a second picture
// that does not decode says so, still saying which page it is, and
// turns back.
func TestAnMPOTurnsToItsBrokenSecondPicture(t *testing.T) {
	h := newHarness(t)
	data := imagedecodetest.MPO(nil, imagedecodetest.JPEG(24, 16, color.NRGBA{R: 200, A: 255}), bytes.Repeat([]byte{0x5a}, 600))
	v := h.view(nil)
	h.show(v, writeFile(t, filepath.Join(t.TempDir(), "stereo.jpg"), data))
	if v.Renderer() != Image || v.shown.picture.size != image.Pt(24, 16) || shownPage(v) != pageOf("1", 2) {
		t.Fatalf("the MPO shows as %v of %v saying %q, want its first picture, page 1 of 2", v.Renderer(), v.shown.picture.size, shownPage(v))
	}
	if !h.turn(v, xkb.KeyPageDown) {
		t.Fatal("Page Down did not turn to the second picture")
	}
	if v.Renderer() != Failed || v.shown.failure != Undecodable || v.message.Text() != message(Undecodable) || shownPage(v) != pageOf("2", 2) {
		t.Fatalf("the broken second picture shows as %v (%v) saying %q, page %q", v.Renderer(), v.shown.failure, v.message.Text(), shownPage(v))
	}
	if h.turn(v, xkb.KeyPageDown) {
		t.Fatal("Page Down turned past the second picture")
	}
	if !h.turn(v, xkb.KeyPageUp) || v.Renderer() != Image || v.shown.picture.size != image.Pt(24, 16) {
		t.Fatalf("Page Up back shows %v of %v, want the first picture", v.Renderer(), v.shown.picture.size)
	}
}

// A picture of several pages held in memory turns its pages as a file
// does, each page typed by its own format.
func TestAPictureInMemoryTurnsItsPages(t *testing.T) {
	h := newHarness(t)
	data := imagedecodetest.MPO(nil, imagedecodetest.JPEG(24, 16, color.NRGBA{R: 200, A: 255}), imagedecodetest.JPEG(8, 8, color.NRGBA{B: 200, A: 255}))
	v := h.view(nil)
	v.ShowPicture(Memory{Name: "copied", Read: func() ([]byte, error) { return data, nil }})
	h.until("the copied picture", func() bool { return v.Renderer() != Loading })
	if v.Renderer() != Image || shownPage(v) != pageOf("1", 2) {
		t.Fatalf("the copied MPO shows as %v saying %q", v.Renderer(), shownPage(v))
	}
	if !h.turn(v, xkb.KeyPageDown) || v.Renderer() != Image || v.shown.picture.size != image.Pt(8, 8) || v.shown.info.Type != mediatype.JPEG {
		t.Fatalf("its second page shows as %v of %v typed %q", v.Renderer(), v.shown.picture.size, v.shown.info.Type)
	}
}
