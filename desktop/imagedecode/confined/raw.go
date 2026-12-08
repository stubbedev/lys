package confined

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"

	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/intconv"
)

// TIFF tags a raw file's pictures are found by.
const (
	tagNewSubfileType = 0x00FE
	tagCompression    = 0x0103
	tagStripOffsets   = 0x0111
	tagOrientation    = 0x0112
	tagStripCounts    = 0x0117
	tagSubIFDs        = 0x014A
	tagJPEGOffset     = 0x0201
	tagJPEGLength     = 0x0202
	tagExifIFD        = 0x8769
	tagRW2JPEG        = 0x002E
)

// The bounds a raw file's TIFF structure is read within.
const (
	maxIFDs       = 64
	maxIFDEntries = 1 << 12
)

// rawTIFF is a TIFF-structured raw file: its bytes and byte order.
type rawTIFF struct {
	b  []byte
	bo binary.ByteOrder
}

// ifdEntry is one tag of an IFD: its type, count, and value or offset.
type ifdEntry struct {
	typ   uint16
	count uint32
	raw   []byte
}

// tiffMagics are how the TIFF-structured raw files begin: TIFF itself
// (DNG, CR2, NEF, NRW, ARW, SRF, SR2, PEF, SRW, 3FR, IIQ), Olympus's
// ORF and Panasonic's RW2, each in its byte order.
var tiffMagics = []struct {
	magic string
	bo    binary.ByteOrder
}{
	{"II*\x00", binary.LittleEndian},
	{"MM\x00*", binary.BigEndian},
	{"IIRO", binary.LittleEndian},
	{"IIRS", binary.LittleEndian},
	{"MMOR", binary.BigEndian},
	{"IIU\x00", binary.LittleEndian},
}

// isRawTIFF reports a TIFF-structured raw file's head.
func isRawTIFF(head []byte) bool {
	for _, m := range tiffMagics {
		if bytes.HasPrefix(head, []byte(m.magic)) {
			return true
		}
	}
	return false
}

// ifd reads the IFD at off: its entries by tag, and the offset of the
// next.
func (t rawTIFF) ifd(off uint32) (map[uint16]ifdEntry, uint32, error) {
	if uint64(off)+2 > uint64(len(t.b)) {
		return nil, 0, fmt.Errorf("%w: an IFD at %d past the file", ErrDamaged, off)
	}
	n := int(t.bo.Uint16(t.b[off:]))
	end := uint64(off) + 2 + 12*uint64(t.bo.Uint16(t.b[off:]))
	if n > maxIFDEntries || end+4 > uint64(len(t.b)) {
		return nil, 0, fmt.Errorf("%w: an IFD of %d entries at %d past the file", ErrDamaged, n, off)
	}
	entries := make(map[uint16]ifdEntry, n)
	for i := range n {
		e := t.b[int(off)+2+12*i:]
		entries[t.bo.Uint16(e)] = ifdEntry{typ: t.bo.Uint16(e[2:]), count: t.bo.Uint32(e[4:]), raw: e[8:12]}
	}
	return entries, t.bo.Uint32(t.b[end:]), nil
}

// typeSize is the bytes a TIFF type's value takes.
func typeSize(typ uint16) uint64 {
	switch typ {
	case 1, 2, 6, 7:
		return 1
	case 3, 8:
		return 2
	case 4, 9, 11, 13:
		return 4
	case 5, 10, 12:
		return 8
	}
	return 0
}

// bytesOf is an entry's value bytes, in the entry or where it points.
func (t rawTIFF) bytesOf(e ifdEntry) ([]byte, error) {
	size := typeSize(e.typ) * uint64(e.count)
	if size == 0 {
		return nil, fmt.Errorf("%w: a tag of type %d", ErrDamaged, e.typ)
	}
	if size <= 4 {
		return e.raw[:size], nil
	}
	off := uint64(t.bo.Uint32(e.raw))
	if off+size > uint64(len(t.b)) {
		return nil, fmt.Errorf("%w: a tag's %d bytes at %d past the file", ErrDamaged, size, off)
	}
	return t.b[off : off+size], nil
}

// uints are an entry's values as unsigned integers (BYTE, SHORT, LONG,
// IFD).
func (t rawTIFF) uints(e ifdEntry) ([]uint32, error) {
	b, err := t.bytesOf(e)
	if err != nil {
		return nil, err
	}
	size := typeSize(e.typ)
	out := make([]uint32, 0, e.count)
	for i := range uint64(e.count) {
		v := b[i*size:]
		switch size {
		case 1:
			out = append(out, uint32(v[0]))
		case 2:
			out = append(out, uint32(t.bo.Uint16(v)))
		case 4:
			out = append(out, t.bo.Uint32(v))
		default:
			return nil, fmt.Errorf("%w: an offset of type %d", ErrDamaged, e.typ)
		}
	}
	return out, nil
}

// first is an entry's first value, false for none.
func (t rawTIFF) first(entries map[uint16]ifdEntry, tag uint16) (uint32, bool) {
	e, ok := entries[tag]
	if !ok {
		return 0, false
	}
	v, err := t.uints(e)
	if err != nil || len(v) == 0 {
		return 0, false
	}
	return v[0], true
}

// span is the file's bytes from off for n, false past its end.
func (t rawTIFF) span(off, n uint32) ([]byte, bool) {
	end := uint64(off) + uint64(n)
	if n == 0 || end > uint64(len(t.b)) {
		return nil, false
	}
	return t.b[off:end], true
}

// jpegs are the JPEG pictures the IFDs from IFD0 lead to, through their
// next IFDs, SubIFDs and Exif IFD: each a JPEG interchange format span,
// a JPEG-compressed strip, or Panasonic's JpgFromRaw; and IFD0's
// orientation.
func (t rawTIFF) jpegs(first uint32) ([][]byte, exif.Orientation, error) {
	var found [][]byte
	orientation := exif.TopLeft
	seen := map[uint32]bool{}
	queue := []uint32{first}
	for len(queue) > 0 && len(seen) < maxIFDs {
		off := queue[0]
		queue = queue[1:]
		if off == 0 || seen[off] {
			continue
		}
		seen[off] = true
		entries, next, err := t.ifd(off)
		if err != nil {
			if len(seen) == 1 {
				return nil, 0, err
			}
			continue
		}
		queue = append(queue, next)
		if len(seen) == 1 {
			if o, ok := t.first(entries, tagOrientation); ok && exif.Orientation(o).Valid() { //nolint:gosec // a tag's small value
				orientation = exif.Orientation(o) //nolint:gosec // checked valid
			}
		}
		for _, tag := range []uint16{tagSubIFDs, tagExifIFD} {
			if e, ok := entries[tag]; ok {
				if subs, err := t.uints(e); err == nil {
					queue = append(queue, subs...)
				}
			}
		}
		if off, ok := t.first(entries, tagJPEGOffset); ok {
			if n, ok := t.first(entries, tagJPEGLength); ok {
				if b, ok := t.span(off, n); ok {
					found = append(found, b)
				}
			}
		}
		if c, ok := t.first(entries, tagCompression); ok && (c == 6 || c == 7) {
			offs, errO := t.uintsOf(entries, tagStripOffsets)
			counts, errC := t.uintsOf(entries, tagStripCounts)
			if errO == nil && errC == nil && len(offs) == 1 && len(counts) == 1 {
				if b, ok := t.span(offs[0], counts[0]); ok {
					found = append(found, b)
				}
			}
		}
		if e, ok := entries[tagRW2JPEG]; ok && e.typ == 7 {
			if b, err := t.bytesOf(e); err == nil {
				found = append(found, b)
			}
		}
	}
	return found, orientation, nil
}

// uintsOf is a tag's values, an error for none.
func (t rawTIFF) uintsOf(entries map[uint16]ifdEntry, tag uint16) ([]uint32, error) {
	e, ok := entries[tag]
	if !ok {
		return nil, fmt.Errorf("%w: no tag %#x", ErrDamaged, tag)
	}
	return t.uints(e)
}

// decodeTIFFRaw decodes a TIFF-structured raw file to fit a square of
// side (0 its full size): the largest JPEG picture it carries of its
// photo, as the camera rendered it, turned as its IFD0 says, where it
// is that large (a DNG's full size is its default crop's); else a DNG
// developed from its raw image (developDNG), or its picture after all
// where its raw image is of a form not developed. Another camera's raw
// file shows its picture whatever its size.
func decodeTIFFRaw(data []byte, maxPixels, side int) (image.Image, error) {
	var t rawTIFF
	for _, m := range tiffMagics {
		if bytes.HasPrefix(data, []byte(m.magic)) {
			t = rawTIFF{b: data, bo: m.bo}
		}
	}
	if len(data) < 8 {
		return nil, fmt.Errorf("%w: a raw file of %d bytes", ErrDamaged, len(data))
	}
	found, orientation, err := t.jpegs(t.bo.Uint32(data[4:]))
	if err != nil {
		return nil, err
	}
	preview := largestPreview(found, maxPixels)
	ifd0, ifd, err := t.dngRawIFD()
	switch {
	case errors.Is(err, errNotDNG):
	case err != nil:
		return nil, fmt.Errorf("reading the DNG: %w", err)
	default:
		full, err := t.fullSize(ifd)
		if err != nil {
			return nil, err
		}
		if !preview.fits(full, side) {
			img, err := t.developRaw(ifd0, ifd, maxPixels)
			if !errors.Is(err, ErrUnsupported) {
				return img, err
			}
		}
	}
	img, err := preview.decode(found)
	if err != nil {
		return nil, err
	}
	return oriented(img, orientation)
}

// preview is the largest JPEG picture a raw file carries: its index
// among the spans (-1 for none), its size, and whether a larger one is
// past the pixels allowed.
type preview struct {
	index, w, h int
	tooLarge    bool
}

// largestPreview finds the picture of most pixels among spans that are
// JPEG pictures of a kind image/jpeg decodes (a raw file's lossless
// JPEG sensor data is not one), within maxPixels.
func largestPreview(spans [][]byte, maxPixels int) preview {
	p := preview{index: -1}
	for i, b := range spans {
		if !bytes.HasPrefix(b, []byte{0xFF, 0xD8}) {
			continue
		}
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			continue
		}
		if checkSize(cfg.Width, cfg.Height, maxPixels) != nil {
			p.tooLarge = true
			continue
		}
		if cfg.Width*cfg.Height > p.w*p.h {
			p.index, p.w, p.h = i, cfg.Width, cfg.Height
		}
	}
	return p
}

// fits reports whether the preview shows the photo to fit a square of
// side (0: at the full size, either way round).
func (p preview) fits(full image.Point, side int) bool {
	switch {
	case p.index < 0:
		return false
	case side > 0:
		return max(p.w, p.h) >= side
	}
	return max(p.w, p.h) >= max(full.X, full.Y) && min(p.w, p.h) >= min(full.X, full.Y)
}

// largestJPEG decodes the largest preview among spans.
func largestJPEG(spans [][]byte, maxPixels int) (image.Image, error) {
	return largestPreview(spans, maxPixels).decode(spans)
}

// decode decodes the preview among spans.
func (p preview) decode(spans [][]byte) (image.Image, error) {
	switch {
	case p.index >= 0:
	case p.tooLarge:
		return nil, fmt.Errorf("%w: every picture it carries is past the pixels allowed", ErrTooLarge)
	default:
		return nil, fmt.Errorf("%w: no JPEG picture of the photo in it", ErrNoPreview)
	}
	img, err := jpeg.Decode(bytes.NewReader(spans[p.index]))
	if err != nil {
		return nil, fmt.Errorf("%w: its picture: %w", ErrDamaged, err)
	}
	return img, nil
}

// ErrNoPreview is a raw file that carries no picture of its photo this
// package decodes.
var ErrNoPreview = errors.New("confined: the raw file carries no picture of its photo")

// oriented is img turned as o shows it.
func oriented(img image.Image, o exif.Orientation) (image.Image, error) {
	b := img.Bounds()
	src := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(src, src.Bounds(), img, b.Min, draw.Src)
	if o == exif.TopLeft {
		return src, nil
	}
	w, h := o.Size(b.Dx(), b.Dy())
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := o.Draw(dst, src); err != nil {
		return nil, fmt.Errorf("turning the picture: %w", err)
	}
	return dst, nil
}

// decodeRAF decodes a Fujifilm RAF file's JPEG picture, which its
// header places.
func decodeRAF(data []byte, maxPixels int) (image.Image, error) {
	if len(data) < 92 {
		return nil, fmt.Errorf("%w: a RAF header of %d bytes", ErrDamaged, len(data))
	}
	t := rawTIFF{b: data, bo: binary.BigEndian}
	b, ok := t.span(binary.BigEndian.Uint32(data[84:]), binary.BigEndian.Uint32(data[88:]))
	if !ok {
		return nil, fmt.Errorf("%w: a JPEG picture past the file", ErrDamaged)
	}
	return largestJPEG([][]byte{b}, maxPixels)
}

// x3fJPEG is the format an X3F image section holds a JPEG picture in.
const x3fJPEG = 18

// decodeX3F decodes a Sigma X3F file's largest JPEG picture: its
// directory (SECd), at the offset the file's last four bytes give, lists
// its sections, of which the image ones (SECi) of format 18 are JPEG.
func decodeX3F(data []byte, maxPixels int) (image.Image, error) {
	le := binary.LittleEndian
	if len(data) < 8 {
		return nil, fmt.Errorf("%w: an X3F file of %d bytes", ErrDamaged, len(data))
	}
	dir := uint64(le.Uint32(data[len(data)-4:]))
	if dir+12 > uint64(len(data)) || string(data[dir:dir+4]) != "SECd" {
		return nil, fmt.Errorf("%w: no section directory", ErrDamaged)
	}
	n := uint64(le.Uint32(data[dir+8:]))
	if n > maxIFDEntries || dir+12+12*n > uint64(len(data)) {
		return nil, fmt.Errorf("%w: a directory of %d sections past the file", ErrDamaged, n)
	}
	var found [][]byte
	for i := range n {
		e := data[dir+12+12*i:]
		off, size, kind := uint64(le.Uint32(e)), uint64(le.Uint32(e[4:])), string(e[8:12])
		if (kind != "IMAG" && kind != "IMA2") || size < 28 || off+size > uint64(len(data)) {
			continue
		}
		sec := data[off : off+size]
		if string(sec[:4]) == "SECi" && le.Uint32(sec[12:]) == x3fJPEG {
			found = append(found, sec[28:])
		}
	}
	return largestJPEG(found, maxPixels)
}

// The ISO base media boxes a CR3 file's pictures are found by: Canon's
// preview UUID box, the movie and its tracks' sample tables.
var cr3PreviewUUID = []byte{0xea, 0xf4, 0x2b, 0x5e, 0x1c, 0x98, 0x4b, 0x88, 0xb9, 0xfb, 0xb7, 0xdc, 0x40, 0x6e, 0x4d, 0x16}

// bmffBox is a box: its type and contents.
type bmffBox struct {
	kind string
	body []byte
}

// boxes are the boxes b holds, in order, bounded by its bytes.
func boxes(b []byte) []bmffBox {
	var out []bmffBox
	for len(b) >= 8 && len(out) < maxIFDEntries {
		size := uint64(binary.BigEndian.Uint32(b))
		head := uint64(8)
		if size == 1 {
			if len(b) < 16 {
				break
			}
			size, head = binary.BigEndian.Uint64(b[8:]), 16
		}
		if size == 0 {
			size = uint64(len(b))
		}
		if size < head || size > uint64(len(b)) {
			break
		}
		out = append(out, bmffBox{kind: string(b[4:8]), body: b[head:size]})
		b = b[size:]
	}
	return out
}

// child is the first box of kind among bs, false for none.
func child(bs []bmffBox, kind string) (bmffBox, bool) {
	for _, b := range bs {
		if b.kind == kind {
			return b, true
		}
	}
	return bmffBox{}, false
}

// decodeCR3 decodes a Canon CR3 file's largest JPEG picture: its first
// track's sample, the full-size JPEG Canon stores, or the preview (PRVW)
// in its preview UUID box.
func decodeCR3(data []byte, maxPixels int) (image.Image, error) {
	top := boxes(data)
	var found [][]byte
	for _, b := range top {
		if b.kind == "uuid" && len(b.body) >= 16 && bytes.Equal(b.body[:16], cr3PreviewUUID) && len(b.body) > 24 {
			if prvw, ok := child(boxes(b.body[24:]), "PRVW"); ok && len(prvw.body) > 12 {
				n := uint64(binary.BigEndian.Uint32(prvw.body[8:]))
				if 12+n <= uint64(len(prvw.body)) {
					found = append(found, prvw.body[12:12+n])
				}
			}
		}
	}
	if moov, ok := child(top, "moov"); ok {
		if trak, ok := child(boxes(moov.body), "trak"); ok {
			if b, ok := firstSample(data, trak); ok {
				found = append(found, b)
			}
		}
	}
	return largestJPEG(found, maxPixels)
}

// firstSample is a track's first sample: where its chunk offset (stco
// or co64) puts it, as long as its sample size (stsz) says.
func firstSample(data []byte, trak bmffBox) ([]byte, bool) {
	path := []string{"mdia", "minf", "stbl"}
	bs := boxes(trak.body)
	for _, kind := range path {
		b, ok := child(bs, kind)
		if !ok {
			return nil, false
		}
		bs = boxes(b.body)
	}
	stsz, ok := child(bs, "stsz")
	if !ok || len(stsz.body) < 12 {
		return nil, false
	}
	size := uint64(binary.BigEndian.Uint32(stsz.body[4:]))
	if size == 0 {
		if len(stsz.body) < 16 {
			return nil, false
		}
		size = uint64(binary.BigEndian.Uint32(stsz.body[12:]))
	}
	var off uint64
	if stco, ok := child(bs, "stco"); ok && len(stco.body) >= 12 {
		off = uint64(binary.BigEndian.Uint32(stco.body[8:]))
	} else if co64, ok := child(bs, "co64"); ok && len(co64.body) >= 16 {
		off = binary.BigEndian.Uint64(co64.body[8:])
	} else {
		return nil, false
	}
	if off > uint64(len(data)) || size > uint64(len(data))-off {
		return nil, false
	}
	return data[intconv.Must[int](off) : intconv.Must[int](off)+intconv.Must[int](size)], true
}
