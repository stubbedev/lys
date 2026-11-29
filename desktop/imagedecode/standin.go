package imagedecode

import (
	"bufio"
	"fmt"
	"image"
	stdjpeg "image/jpeg"
	"io"
	"os"

	"github.com/stubbedev/lys/lib/avif"
	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/third_party/jpeg"
)

// StandIn is a quick, downscaled decode of a picture, shown while the
// picture itself decodes: Image, and Size, the stored picture's size.
type StandIn struct {
	Decoded
	Size image.Point
}

// OpenStandIn decodes the picture at path at the largest scale-down a
// JPEG's coefficients give (down to 1/8, a pixel a block) whose copy is
// at least a quarter as wide as fitting it into box shows it: a
// 6000x4000 photo fitting 2048x2048 decodes 750x500 pixels, little more
// than the cost of reading its entropy codes. An AVIF picture stands in
// as its thumbnail item, when that is as wide. ok is false for a
// picture that has no quicker decode than its own: one in another
// format, a JPEG or AVIF under two megapixels, or an AVIF without a
// thumbnail that wide.
func OpenStandIn(mem *memory.Shared, path string, box image.Point) (StandIn, bool, error) {
	f, err := os.Open(path) //nolint:gosec // the caller's image path
	if err != nil {
		return StandIn{}, false, err
	}
	defer f.Close()
	br := bufio.NewReaderSize(f, decodeReadSize)
	if head, _ := br.Peek(avifSniffBytes); avif.Is(head) {
		return avifStandIn(br, path, box)
	}
	if !isJPEG(br) {
		return StandIn{}, false, nil
	}
	cfg, err := stdjpeg.DecodeConfig(br)
	if err != nil {
		return StandIn{}, false, fmt.Errorf("reading the size of %s: %w", path, err)
	}
	size := image.Pt(cfg.Width, cfg.Height)
	shift := standInShift(size, box)
	if shift == 0 {
		return StandIn{}, false, nil
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return StandIn{}, false, fmt.Errorf("decoding %s: %w", path, err)
	}
	br.Reset(f)
	img, pix, err := jpeg.DecodeScaled(br, mem, shift)
	if err != nil {
		return StandIn{}, false, fmt.Errorf("decoding %s at 1/%d: %w", path, 1<<shift, err)
	}
	stand := StandIn{Size: size}
	stand.Image, stand.mem, stand.pix = img, mem, pix
	return stand, true, nil
}

// avifStandIn is the thumbnail item of the AVIF picture br reads, when
// it is at least a quarter as wide as the picture shows fitted into box
// and the picture is past standInMinPixels.
func avifStandIn(br *bufio.Reader, path string, box image.Point) (StandIn, bool, error) {
	data, err := io.ReadAll(br)
	if err != nil {
		return StandIn{}, false, fmt.Errorf("reading %s: %w", path, err)
	}
	cfg, err := avif.DecodeConfig(data)
	if err != nil {
		return StandIn{}, false, fmt.Errorf("reading the size of %s: %w", path, err)
	}
	size := image.Pt(cfg.Width, cfg.Height)
	shown := fitWidth(size, box)
	if shown == 0 {
		return StandIn{}, false, nil
	}
	thumb, ok, err := avif.DecodeThumbnail(data)
	if err != nil {
		return StandIn{}, false, fmt.Errorf("decoding the thumbnail of %s: %w", path, err)
	}
	if !ok || float64(4*thumb.Bounds().Dx()) < shown {
		return StandIn{}, false, nil
	}
	return StandIn{Image: thumb, Size: size}, true, nil
}

// fitWidth is how wide a picture of size shows fitted into box, never
// above its own width; 0 for a picture under standInMinPixels, which
// needs no stand-in.
func fitWidth(size, box image.Point) float64 {
	if size.X <= 0 || size.Y <= 0 || box.X <= 0 || box.Y <= 0 || size.X*size.Y < standInMinPixels {
		return 0
	}
	fit := min(float64(box.X)/float64(size.X), float64(box.Y)/float64(size.Y), 1)
	return float64(float64(size.X) * fit)
}

// standInMinPixels is the size below which a picture decodes whole as
// quickly as a stand-in would show: two megapixels, tens of
// milliseconds.
const standInMinPixels = 2_000_000

// standInShift is the largest scale-down, 0 to jpeg.MaxShift, whose
// copy of a picture of size is at least a quarter as wide as fitting
// the picture into box shows it, never above its own size; 0 for a
// picture under standInMinPixels.
func standInShift(size, box image.Point) uint {
	shown := fitWidth(size, box)
	if shown == 0 {
		return 0
	}
	shift := uint(0)
	for shift < jpeg.MaxShift {
		w := (size.X + (1 << (shift + 1)) - 1) >> (shift + 1)
		if float64(4*w) < shown {
			break
		}
		shift++
	}
	return shift
}
