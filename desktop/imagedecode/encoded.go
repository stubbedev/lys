package imagedecode

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/filemagic"
	"github.com/stubbedev/lys/lib/icc"
	"github.com/stubbedev/lys/lib/render"
)

// ErrNotEmbeddable is data in none of the formats a document embeds its
// pictures in (filemagic.Picture).
var ErrNotEmbeddable = errors.New("imagedecode: not a PNG, JPEG, GIF, WebP or BMP picture")

// Encoded is a picture a document carries in itself, a mail's or a web
// page's, known from its header alone: its Size as stored, the
// Orientation it shows in, and the most bytes decoding it works in
// (DecodeBytes).
type Encoded struct {
	Size        image.Point
	Orientation exif.Orientation
	DecodeBytes int64
	data        []byte
}

// ReadEncoded reads the header of the picture data holds, decoding none
// of its pixels: ErrNotEmbeddable for data in another format than those,
// whatever else it is called. Decode reads data, which stays as it is.
func ReadEncoded(data []byte) (Encoded, error) {
	if _, ok := filemagic.Picture(data); !ok {
		return Encoded{}, ErrNotEmbeddable
	}
	m, err := measure(bytes.NewReader(data))
	if err != nil {
		return Encoded{}, fmt.Errorf("imagedecode: reading the size of %s: %w", nameOf(data), err)
	}
	if m.size.X <= 0 || m.size.Y <= 0 {
		return Encoded{}, fmt.Errorf("imagedecode: %s is %v large", nameOf(data), m.size)
	}
	return Encoded{Size: m.size, Orientation: OrientationOf(data, nameOf(data)), DecodeBytes: m.bytes, data: data}, nil
}

// nameOf says which picture data is where a log or an error names it.
func nameOf(data []byte) string { return fmt.Sprintf("a picture of %d bytes", len(data)) }

// Decode decodes the picture turned as o shows it and scaled to size, no
// side of it above the picture's own, into straight pixels mem holds until
// Free. A JPEG and a PNG decode scaled down, off the Go heap, as small as
// keeps both sides at least as long as size's (offHeapCodec); a GIF, whose
// first frame it is, and a WebP decode whole onto it. Its colours are
// converted by the profile it embeds, but stay as stored for one that
// lys-docthumb alone converts by (ErrNeedsHelper). It gives up with ctx's
// error at the decoder's next read once ctx is done, and then as at any
// other error leaves nothing in mem.
func (e Encoded) Decode(ctx context.Context, mem *memory.Shared, o exif.Orientation, size image.Point) (Decoded, *image.NRGBA, error) {
	least, err := e.asStored(o, size)
	if err != nil {
		return Decoded{}, nil, err
	}
	stored, conv, err := e.decodeAtLeast(ctx, mem, least)
	if err != nil {
		return Decoded{}, nil, fmt.Errorf("imagedecode: decoding %s: %w", nameOf(e.data), err)
	}
	return e.finished(mem, stored, conv, o, least)
}

// asStored is size, one to scale the picture to turned as o shows it, of the
// picture as it is stored.
func (e Encoded) asStored(o exif.Orientation, size image.Point) (image.Point, error) {
	if w, h := o.Size(e.Size.X, e.Size.Y); size.X <= 0 || size.Y <= 0 || size.X > w || size.Y > h {
		return image.Point{}, fmt.Errorf("imagedecode: %s, %dx%d, scaled to %v", nameOf(e.data), w, h, size)
	}
	return image.Pt(o.Size(size.X, size.Y)), nil
}

// finished is stored scaled to least, its colours converted by conv, turned as
// o shows it, and straight.
func (e Encoded) finished(mem *memory.Shared, stored Decoded, conv *icc.Converter, o exif.Orientation, least image.Point) (Decoded, *image.NRGBA, error) {
	d, err := fitted(mem, stored, least)
	if err != nil {
		return Decoded{}, nil, fmt.Errorf("imagedecode: scaling %s to %v: %w", nameOf(e.data), least, err)
	}
	if d, err = convert(mem, d, conv); err != nil {
		return Decoded{}, nil, fmt.Errorf("imagedecode: converting %s by its colour profile: %w", nameOf(e.data), err)
	}
	if o != exif.TopLeft {
		turned, err := orient(mem, d.Image, o)
		if err := errors.Join(err, d.Free()); err != nil {
			return Decoded{}, nil, errors.Join(fmt.Errorf("imagedecode: turning %s as it shows: %w", nameOf(e.data), err), turned.Free())
		}
		d = turned
	}
	img, _ := d.Image.(*image.RGBA)
	straight := &image.NRGBA{Pix: img.Pix, Stride: img.Stride, Rect: img.Rect}
	unpremultiply(straight.Pix)
	d.Image = straight
	return d, straight, nil
}

// decodeAtLeast is the picture as stored, at least as large as least, and
// what converts its colours once it is scaled (nil for nothing): a
// photo's, whose YCbCr planes convert into a raster and not in place, so
// only the pixels it keeps are converted, and need no second whole raster.
func (e Encoded) decodeAtLeast(ctx context.Context, mem *memory.Shared, least image.Point) (Decoded, *icc.Converter, error) {
	data := bytes.NewReader(e.data)
	conv, err := converterBefore(data, nameOf(e.data))
	if err != nil && !errors.Is(err, ErrNeedsHelper) {
		return Decoded{}, nil, err
	}
	stored, err := e.storedAtLeast(ctx, mem, least)
	if err != nil {
		return Decoded{}, nil, err
	}
	if _, ok := stored.Image.(*image.YCbCr); ok {
		return stored, conv, nil
	}
	stored, err = convert(mem, stored, conv)
	return stored, nil, err
}

// storedAtLeast is the picture as stored, its colours too, at least as
// large as least.
func (e Encoded) storedAtLeast(ctx context.Context, mem *memory.Shared, least image.Point) (Decoded, error) {
	r := ctxReader{ctx, bytes.NewReader(e.data)}
	if codec, ok := offHeapCodecOf(e.data); ok {
		return codec.decodeInto(mem, bufio.NewReaderSize(r, decodeReadSize), atLeastShift(e.Size, least, codec.maxShift))
	}
	img, _, err := decodeStored(r)
	if err != nil {
		return Decoded{}, err
	}
	return e.wholeOf(mem, img)
}

// wholeOf is img over all of the picture: a GIF's first frame may cover
// a part of it, the rest then transparent.
func (e Encoded) wholeOf(mem *memory.Shared, img image.Image) (Decoded, error) {
	if img.Bounds() == (image.Rectangle{Max: e.Size}) {
		return Decoded{Image: img}, nil
	}
	whole, canvas, err := OffHeapRGBA(mem, e.Size.X, e.Size.Y)
	if err != nil {
		return Decoded{}, err
	}
	draw.Draw(canvas, img.Bounds(), img, img.Bounds().Min, draw.Src)
	return whole, nil
}

// fitted is stored scaled to size in an RGBA raster mem holds, stored
// freed.
func fitted(mem *memory.Shared, stored Decoded, size image.Point) (Decoded, error) {
	d, dst, err := OffHeapRGBA(mem, size.X, size.Y)
	if err != nil {
		return Decoded{}, errors.Join(err, stored.Free())
	}
	if err := errors.Join(render.ResampleTo(dst, stored.Image, stored.Image.Bounds()), stored.Free()); err != nil {
		return Decoded{}, errors.Join(err, d.Free())
	}
	return d, nil
}

// unpremultiply makes premultiplied RGBA pixels straight ones.
func unpremultiply(pix []byte) {
	for ; len(pix) >= 4; pix = pix[4:] {
		a := uint32(pix[3])
		if a == 0 || a == 0xff {
			continue
		}
		px := render.Color(a<<24 | uint32(pix[0])<<16 | uint32(pix[1])<<8 | uint32(pix[2])).Straight()
		copy(pix, px[:])
	}
}
