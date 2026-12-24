package imagedecode

import (
	"bufio"
	"context"
	"fmt"
	"image"
	"io"
	"os"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/third_party/jpeg"
	"github.com/stubbedev/lys/lib/avif"
	"github.com/stubbedev/lys/lib/filemagic"
)

// Scaled is a decode of a picture scaled down, as a stand-in shown
// while the picture itself decodes or a thumbnail's source: Image, and
// Size, the stored picture's size.
type Scaled struct {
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
func OpenStandIn(mem *memory.Shared, path string, box image.Point) (Scaled, bool, error) {
	f, err := os.Open(path) //nolint:gosec // the caller's image path
	if err != nil {
		return Scaled{}, false, err
	}
	defer f.Close()
	st := newStream(f, f)
	br := bufio.NewReaderSize(st, decodeReadSize)
	if head, _ := br.Peek(avifSniffBytes); avif.Is(head) {
		return avifStandIn(st, br, path, box)
	}
	if !isJPEG(br) {
		return Scaled{}, false, nil
	}
	return jpegCodec.decodeScaled(mem, st, br, path, func(size image.Point) (uint, bool) {
		shift := standInShift(size, box)
		return shift, shift != 0
	})
}

// OpenAtLeast decodes the picture at path as small as keeps both its
// sides at least side pixels, where its format decodes scaled into mem
// (offHeapCodec), its pixels there until Free: a JPEG at the largest
// scale-down its coefficients give (down to 1/8), a 6000x4000 photo for
// a 256 pixel thumbnail as 750x500, and a PNG averaged down row by row,
// a 3840x2160 screenshot as 480x270. A picture in another format decodes
// whole, as OpenContext decodes it. Each gives up with ctx's error at
// the decoder's next read once ctx is done.
func OpenAtLeast(ctx context.Context, mem *memory.Shared, path string, side int) (Scaled, error) {
	f, err := os.Open(path) //nolint:gosec // the caller's image path
	if err != nil {
		return Scaled{}, err
	}
	defer f.Close()
	st := newStream(ctxReader{ctx, f}, f)
	br := bufio.NewReaderSize(st, decodeReadSize)
	head, _ := br.Peek(len(filemagic.PNG))
	if codec, ok := offHeapCodecOf(head); ok {
		scaled, _, err := codec.decodeScaled(mem, st, br, path, func(size image.Point) (uint, bool) {
			return atLeastShift(size, image.Pt(side, side), codec.maxShift), true
		})
		return scaled, err
	}
	if !st.rewind() {
		return Scaled{}, fmt.Errorf("decoding %s: %w", path, errPastRecorded)
	}
	img, err := decodeFile(ctx, st, f, path)
	if err != nil {
		return Scaled{}, err
	}
	return Scaled{Decoded{Image: img}, img.Bounds().Size()}, nil
}

// decodeScaled decodes the picture br buffers from s, into mem, at the
// scale-down shift picks for its size, converted by the colour profile
// it embeds (converterBefore); false when shift picks none. Its head,
// read for its size and profile, is read again from what s kept.
func (c offHeapCodec) decodeScaled(mem *memory.Shared, s *stream, br *bufio.Reader, path string, shift func(image.Point) (uint, bool)) (Scaled, bool, error) {
	cfg, err := c.config(br)
	if err != nil {
		return Scaled{}, false, fmt.Errorf("reading the size of %s: %w", path, err)
	}
	size := image.Pt(cfg.Width, cfg.Height)
	by, ok := shift(size)
	if !ok {
		return Scaled{}, false, nil
	}
	conv, err := converterBefore(s, path)
	if err != nil {
		return Scaled{}, false, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := s.Seek(0, io.SeekStart); err != nil {
		return Scaled{}, false, fmt.Errorf("decoding %s: %w", path, err)
	}
	br.Reset(s)
	stored, err := c.decodeInto(mem, br, by)
	if err != nil {
		return Scaled{}, false, fmt.Errorf("decoding %s at 1/%d: %w", path, 1<<by, err)
	}
	d, err := convert(mem, stored, conv)
	if err != nil {
		return Scaled{}, false, fmt.Errorf("converting %s by its colour profile: %w", path, err)
	}
	return Scaled{d, size}, true, nil
}

// atLeastShift is the largest scale-down, 0 to maxShift, that keeps a
// picture of size at least as wide and as tall as least.
func atLeastShift(size, least image.Point, maxShift uint) uint {
	shift := uint(0)
	for shift < maxShift {
		next := shift + 1
		if (size.X+(1<<next)-1)>>next < least.X || (size.Y+(1<<next)-1)>>next < least.Y {
			break
		}
		shift = next
	}
	return shift
}

// avifStandIn is the thumbnail item of the AVIF picture br reads from
// file, when it is at least a quarter as wide as the picture shows
// fitted into box and the picture is past standInMinPixels, converted
// by the picture's colour profile.
func avifStandIn(file io.ReaderAt, br *bufio.Reader, path string, box image.Point) (Scaled, bool, error) {
	conv, err := converterBefore(file, path)
	if err != nil {
		return Scaled{}, false, fmt.Errorf("%s: %w", path, err)
	}
	data, err := io.ReadAll(br)
	if err != nil {
		return Scaled{}, false, fmt.Errorf("reading %s: %w", path, err)
	}
	cfg, err := avif.DecodeConfig(data)
	if err != nil {
		return Scaled{}, false, fmt.Errorf("reading the size of %s: %w", path, err)
	}
	size := image.Pt(cfg.Width, cfg.Height)
	shown := fitWidth(size, box)
	if shown == 0 {
		return Scaled{}, false, nil
	}
	thumb, ok, err := avif.DecodeThumbnail(data)
	if err != nil {
		return Scaled{}, false, fmt.Errorf("decoding the thumbnail of %s: %w", path, err)
	}
	if !ok || float64(4*thumb.Bounds().Dx()) < shown {
		return Scaled{}, false, nil
	}
	d, err := convert(nil, Decoded{Image: thumb}, conv)
	if err != nil {
		return Scaled{}, false, fmt.Errorf("converting the thumbnail of %s by its colour profile: %w", path, err)
	}
	return Scaled{d, size}, true, nil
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
