package imagedecode

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	stdjpeg "image/jpeg"
	stdpng "image/png"
	"io"
	"os"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/offheap"
	"github.com/stubbedev/lys/desktop/third_party/jpeg"
	"github.com/stubbedev/lys/desktop/third_party/png"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/render"
)

// Decoded is a decoded image whose pixels may live off the Go heap:
// Free releases them once nothing reads Image any more.
type Decoded struct {
	Image image.Image
	mem   *memory.Shared
	pix   memory.Slice[byte]
}

// Free frees the pixels an offHeapCodec decoded into and hands their
// pages back to the system; an image decoded onto the Go heap is left to
// the collector.
func (d Decoded) Free() error {
	if d.pix.Len() == 0 {
		return nil
	}
	return offheap.Free(d.mem, d.pix)
}

// OffHeapRGBA is a w x h RGBA raster in memory mem holds, to be filled,
// and the Decoded that frees it.
func OffHeapRGBA(mem *memory.Shared, w, h int) (Decoded, *image.RGBA, error) {
	img, pix, err := offheap.NewRGBA(mem, w, h)
	if err != nil {
		return Decoded{}, nil, fmt.Errorf("imagedecode: a %dx%d raster off the heap: %w", w, h, err)
	}
	return Decoded{Image: img, mem: mem, pix: pix}, img, nil
}

// decodeReadSize is the buffer a whole image is read through: a wallpaper
// is megabytes, which at bufio's 4 KiB default is hundreds of reads.
const decodeReadSize = 32 << 10

// offHeapCodec is a format whose decoder writes its pixels straight into
// memory off the Go heap, scaled down as it decodes: the bytes its files
// start with, their size and colour model read from their header, the
// decode scaled down by 1<<shift with the slice that frees its pixels,
// and the largest shift it takes. A failed decode holds nothing.
type offHeapCodec struct {
	magic    string
	config   func(io.Reader) (image.Config, error)
	decode   func(r io.Reader, mem *memory.Shared, shift uint) (image.Image, memory.Slice[byte], error)
	maxShift uint
}

var (
	jpegCodec = offHeapCodec{jpegMagic, stdjpeg.DecodeConfig, jpeg.DecodeScaled, jpeg.MaxShift}
	pngCodec  = offHeapCodec{render.PNGMagic, stdpng.DecodeConfig, png.DecodeScaled, png.MaxShift}
)

// jpegMagic is the JPEG start-of-image marker.
const jpegMagic = "\xff\xd8"

// offHeapCodecOf is the codec of the picture whose first bytes are head;
// false for a format that decodes onto the Go heap.
func offHeapCodecOf(head []byte) (offHeapCodec, bool) {
	for _, c := range [...]offHeapCodec{jpegCodec, pngCodec} {
		if bytes.HasPrefix(head, []byte(c.magic)) {
			return c, true
		}
	}
	return offHeapCodec{}, false
}

// decodeInto decodes the picture r reads into memory mem holds, scaled
// down by 1<<shift.
func (c offHeapCodec) decodeInto(mem *memory.Shared, r io.Reader, shift uint) (Decoded, error) {
	img, pix, err := c.decode(r, mem, shift)
	if err != nil {
		return Decoded{}, err
	}
	return Decoded{Image: img, mem: mem, pix: pix}, nil
}

// DecodePNGOffHeap decodes PNG data into memory mem holds, its colours
// as stored: for a picture lys or another program made for the screen, a
// thumbnail of the cache.
func DecodePNGOffHeap(mem *memory.Shared, data []byte) (Decoded, error) {
	return pngCodec.decodeInto(mem, bytes.NewReader(data), 0)
}

// OpenOffHeap decodes the image file at path as Open does, a JPEG or PNG
// (offHeapCodec) straight into memory mem holds: its pixels until Free,
// and what the decode works in, a progressive scan's coefficients among
// it, only while it decodes. The file is opened once and read once.
func OpenOffHeap(mem *memory.Shared, path string) (Decoded, error) {
	f, err := os.Open(path) //nolint:gosec // the caller's image path
	if err != nil {
		return Decoded{}, err
	}
	defer f.Close()
	return decodeOffHeap(mem, newStream(f, f), f, path)
}

// OpenOffHeapOriented decodes the image file at path as OpenOffHeap
// does, turned as its EXIF orientation shows it: a picture stored
// turned or mirrored comes back upright as an RGBA raster in mem, the
// stored pixels freed. The orientation is read from the bytes the
// decode reads, the file opened and read once.
func OpenOffHeapOriented(mem *memory.Shared, path string) (Decoded, error) {
	f, err := os.Open(path) //nolint:gosec // the caller's image path
	if err != nil {
		return Decoded{}, err
	}
	defer f.Close()
	s := newStream(f, f)
	o := readOrientation(s, path)
	stored, err := decodeOffHeap(mem, s, f, path)
	if err != nil || o == exif.TopLeft {
		return stored, err
	}
	shown, err := orient(mem, stored.Image, o)
	if err != nil {
		return Decoded{}, errors.Join(fmt.Errorf("turning %s as it shows: %w", path, err), stored.Free())
	}
	if err := stored.Free(); err != nil {
		return Decoded{}, errors.Join(fmt.Errorf("freeing the stored pixels of %s: %w", path, err), shown.Free())
	}
	return shown, nil
}

// decodeOffHeap is OpenOffHeap's decode of the picture s reads of the
// file f, opened from path.
func decodeOffHeap(mem *memory.Shared, s *stream, f *os.File, path string) (Decoded, error) {
	var head [len(render.PNGMagic)]byte
	n, _ := s.ReadAt(head[:], 0)
	if codec, ok := offHeapCodecOf(head[:n]); ok {
		conv, err := converterBefore(s, path)
		if err != nil {
			return Decoded{}, fmt.Errorf("%s: %w", path, err)
		}
		s.stopRecording()
		stored, err := codec.decodeInto(mem, bufio.NewReaderSize(s, decodeReadSize), 0)
		if err != nil {
			return Decoded{}, fmt.Errorf("decoding %s: %w", path, err)
		}
		d, err := convert(mem, stored, conv)
		if err != nil {
			return Decoded{}, fmt.Errorf("converting %s by its colour profile: %w", path, err)
		}
		return d, nil
	}
	if !s.rewind() {
		return Decoded{}, fmt.Errorf("%s: %w", path, errPastRecorded)
	}
	img, err := decodeFile(context.Background(), s, f, path)
	if err != nil {
		return Decoded{}, err
	}
	return Decoded{Image: img}, nil
}

// orientBandRows is how many rows of the shown raster orient turns at a
// time: the scratch it converts the stored pixels through is that many
// rows of the shown width, never a second whole raster.
const orientBandRows = 64

// orient is src as o shows it, an RGBA raster in mem.
func orient(mem *memory.Shared, src image.Image, o exif.Orientation) (Decoded, error) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	sw, sh := o.Size(w, h)
	dst, pix, err := offheap.NewRGBA(mem, sw, sh)
	if err != nil {
		return Decoded{}, err
	}
	scratch, scratchPix, err := offheap.NewRGBA(mem, sw, min(orientBandRows, sh))
	if err != nil {
		return Decoded{}, errors.Join(err, offheap.Free(mem, pix))
	}
	for y := 0; y < sh; y += orientBandRows {
		end := min(y+orientBandRows, sh)
		r := o.StoredRect(image.Rect(0, y, sw, end), w, h)
		stored := &image.RGBA{Pix: scratch.Pix[:4*r.Dx()*r.Dy()], Stride: 4 * r.Dx(), Rect: image.Rect(0, 0, r.Dx(), r.Dy())}
		draw.Draw(stored, stored.Rect, src, b.Min.Add(r.Min), draw.Src)
		shown := &image.RGBA{Pix: dst.Pix[y*dst.Stride : end*dst.Stride], Stride: dst.Stride, Rect: image.Rect(0, 0, sw, end-y)}
		if err := o.Draw(shown, stored); err != nil {
			return Decoded{}, errors.Join(err, offheap.Free(mem, scratchPix, pix))
		}
	}
	if err := offheap.Free(mem, scratchPix); err != nil {
		return Decoded{}, errors.Join(err, offheap.Free(mem, pix))
	}
	return Decoded{Image: dst, mem: mem, pix: pix}, nil
}

// isJPEG reports whether br starts with the JPEG start-of-image marker.
func isJPEG(br *bufio.Reader) bool {
	magic, err := br.Peek(len(jpegMagic))
	return err == nil && string(magic) == jpegMagic
}
