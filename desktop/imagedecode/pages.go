package imagedecode

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/stubbedev/lys/lib/exif"
)

// ErrPagesDamaged is a multi-page picture whose chain of pages breaks
// after the pages counted: a page that lies past the file's end, one
// that leads back to an earlier one, or one whose entry is cut short.
var ErrPagesDamaged = errors.New("imagedecode: the pages after those counted are damaged")

// maxPages bounds the pages counted of one file: a TIFF's chain of
// directories longer than it is taken as damaged.
const maxPages = 4096

// TIFF tags and values the pages are told by: NewSubfileType, whose
// reducedImage bit marks a thumbnail of another page.
const (
	tagNewSubfileType = 254
	reducedImage      = 1
)

// MPO markers: the APP2 segment a Multi-Picture Format index rides in,
// its identifier, and the index's tags for its number of images and
// its entries.
const (
	markerAPP2      = 0xe2
	mpfIdentifier   = "MPF\x00"
	tagMPImages     = 0xb001
	tagMPEntries    = 0xb002
	mpEntryBytes    = 16
	jpegSegmentHead = 4
)

// Page is one page of a multi-page picture read as a picture of its own:
// a TIFF's directory, through the file with its header leading there,
// or an MPO's image, the bytes its index places it in.
type Page struct {
	r    io.ReaderAt
	size int64
}

// Pages is how many pages the picture r holds, size bytes long, steps
// through: a TIFF's directories but its thumbnails, an MPO's images as
// its Multi-Picture index lists them, and 1 for any other picture. A
// chain that breaks after its first page counts the pages before the
// break, with ErrPagesDamaged.
func Pages(r io.ReaderAt, size int64) (int, error) {
	starts, err := pageStarts(r, size)
	if len(starts) == 0 {
		return 1, nil
	}
	return len(starts), err
}

// OpenPage is page n (from zero) of the picture r holds, size bytes
// long, as Pages counts them; past the pages it holds is an error.
func OpenPage(r io.ReaderAt, size int64, n int) (Page, error) {
	starts, err := pageStarts(r, size)
	if len(starts) == 0 {
		starts, err = []func() Page{func() Page { return Page{r: r, size: size} }}, nil
	}
	if n < 0 || n >= len(starts) {
		return Page{}, errors.Join(fmt.Errorf("imagedecode: page %d of a picture of %d", n+1, len(starts)), err)
	}
	return starts[n](), nil
}

// Measure is the MIME type of the page's format and what decoding it
// allocates, as MeasureData measures a picture's bytes.
func (p Page) Measure() (string, int64, error) {
	m, err := measure(p.reader())
	return m.mimeType, m.bytes, err
}

// Orientation is the orientation the page records, as Orientation reads
// a file's; name says which picture in the log.
func (p Page) Orientation(name string) exif.Orientation {
	return readOrientation(p.reader(), name)
}

// Decode decodes the page as Decode decodes a picture: ErrNeedsHelper
// for one only lys-docthumb converts by.
func (p Page) Decode(name string) (image.Image, error) {
	r := p.reader()
	return decodeImage(r, r, name)
}

// WriteTo writes the page's bytes, a picture of its own, to w.
func (p Page) WriteTo(w io.Writer) (int64, error) {
	return io.Copy(w, p.reader())
}

func (p Page) reader() *io.SectionReader { return io.NewSectionReader(p.r, 0, p.size) }

// pageStarts are the pages of the picture r holds, each opening its
// page, nil for a picture of no pages to step through.
func pageStarts(r io.ReaderAt, size int64) ([]func() Page, error) {
	head := make([]byte, 8)
	if _, err := r.ReadAt(head, 0); err != nil {
		return nil, nil
	}
	if bo, ok := tiffOrder(head); ok {
		return tiffPages(r, size, bo, head)
	}
	if bytes.HasPrefix(head, []byte{0xff, 0xd8}) {
		return mpoPages(r, size)
	}
	return nil, nil
}

// tiffPages are the directories of a TIFF from the one its header
// leads to on, but for the reduced images that stand for another; each
// opens through the file with its header leading to the directory.
func tiffPages(r io.ReaderAt, size int64, bo binary.ByteOrder, head []byte) ([]func() Page, error) {
	var pages []func() Page
	seen := map[int64]bool{}
	for off := int64(bo.Uint32(head[4:])); off != 0; {
		if seen[off] || len(seen) == maxPages {
			return pages, fmt.Errorf("%w: the TIFF directory at %d leads back or past %d directories", ErrPagesDamaged, off, maxPages)
		}
		seen[off] = true
		entries, next, err := tiffDirectory(r, size, bo, off)
		if err != nil {
			return pages, fmt.Errorf("%w: %w", ErrPagesDamaged, err)
		}
		if !tiffReduced(bo, entries) {
			header := bytes.Clone(head)
			bo.PutUint32(header[4:], uint32(off)) //nolint:gosec // a directory offset read as 32 bits
			pages = append(pages, func() Page { return Page{r: headed{r: r, header: header}, size: size} })
		}
		off = next
	}
	return pages, nil
}

// tiffDirectory reads the TIFF directory at off: its entries and the
// offset of the next, 0 for none.
func tiffDirectory(r io.ReaderAt, size int64, bo binary.ByteOrder, off int64) ([]byte, int64, error) {
	if off < 8 || off > size-2 {
		return nil, 0, fmt.Errorf("the TIFF directory at %d lies outside the file's %d bytes", off, size)
	}
	var c [2]byte
	if _, err := r.ReadAt(c[:], off); err != nil {
		return nil, 0, fmt.Errorf("the TIFF directory at %d: %w", off, err)
	}
	n := int64(bo.Uint16(c[:]))
	end := off + 2 + 12*n + 4
	if end > size {
		return nil, 0, fmt.Errorf("the TIFF directory at %d of %d entries runs past the file's %d bytes", off, n, size)
	}
	b := make([]byte, 12*n+4)
	if _, err := r.ReadAt(b, off+2); err != nil {
		return nil, 0, fmt.Errorf("the TIFF directory at %d: %w", off, err)
	}
	return b[:12*n], int64(bo.Uint32(b[12*n:])), nil
}

// tiffReduced reports a directory whose NewSubfileType marks it a
// reduced image of another.
func tiffReduced(bo binary.ByteOrder, entries []byte) bool {
	for i := 0; i+12 <= len(entries); i += 12 {
		e := entries[i : i+12]
		if bo.Uint16(e) != tagNewSubfileType {
			continue
		}
		return bo.Uint32(e[8:])&reducedImage != 0
	}
	return false
}

// headed reads r with its first bytes replaced by header.
type headed struct {
	r      io.ReaderAt
	header []byte
}

func (h headed) ReadAt(p []byte, off int64) (int, error) {
	n, err := h.r.ReadAt(p, off)
	if off < int64(len(h.header)) {
		copy(p[:n], h.header[off:])
	}
	return n, err
}

// mpoPages are the images an MPO's Multi-Picture index lists, from the
// APP2 segment before its first scan; a JPEG without one has none. The
// first image is the file itself, the others the bytes their entries
// place them in, relative to the index's header.
func mpoPages(r io.ReaderAt, size int64) ([]func() Page, error) {
	seg, base, ok := mpfSegment(r, size)
	if !ok {
		return nil, nil
	}
	whole := func() Page { return Page{r: r, size: size} }
	pages := []func() Page{whole}
	entries, bo, err := mpEntries(seg)
	if err != nil {
		return pages, fmt.Errorf("%w: %w", ErrPagesDamaged, err)
	}
	for i := 1; i < len(entries)/mpEntryBytes; i++ {
		e := entries[i*mpEntryBytes:]
		n, at := int64(bo.Uint32(e[4:])), base+int64(bo.Uint32(e[8:]))
		if n == 0 || at <= base || at+n > size {
			return pages, fmt.Errorf("%w: the MPO's image %d of %d bytes at %d lies outside the file's %d bytes", ErrPagesDamaged, i+1, n, at, size)
		}
		pages = append(pages, func() Page { return Page{r: io.NewSectionReader(r, at, n), size: n} })
	}
	return pages, nil
}

// mpfSegment is the Multi-Picture index of the JPEG r holds, from its
// byte order mark on, and the file offset of that mark, which the
// index's offsets count from; false for a JPEG without one.
func mpfSegment(r io.ReaderAt, size int64) ([]byte, int64, bool) {
	for off := int64(2); off+jpegSegmentHead <= size; {
		var m [jpegSegmentHead]byte
		if _, err := r.ReadAt(m[:], off); err != nil || m[0] != 0xff {
			return nil, 0, false
		}
		switch {
		case m[1] == 0xda || m[1] == 0xd9:
			return nil, 0, false
		case m[1] == 0xff:
			off++
			continue
		case m[1] == 0x01 || m[1] >= 0xd0 && m[1] <= 0xd7:
			off += 2
			continue
		}
		n := int64(binary.BigEndian.Uint16(m[2:])) - 2
		if n < 0 {
			return nil, 0, false
		}
		data := off + jpegSegmentHead
		if m[1] == markerAPP2 && n >= int64(len(mpfIdentifier))+8 {
			seg := make([]byte, n)
			if _, err := r.ReadAt(seg, data); err != nil {
				return nil, 0, false
			}
			if string(seg[:len(mpfIdentifier)]) == mpfIdentifier {
				return seg[len(mpfIdentifier):], data + int64(len(mpfIdentifier)), true
			}
		}
		off = data + n
	}
	return nil, 0, false
}

// mpEntries is the MP Entry table of a Multi-Picture index, 16 bytes an
// image, as long as its number of images says, and the index's byte
// order.
func mpEntries(seg []byte) ([]byte, binary.ByteOrder, error) {
	bo, ok := tiffOrder(seg)
	if !ok {
		return nil, nil, errors.New("the MPO's index has no TIFF header")
	}
	at := func(off, n uint32) ([]byte, error) {
		if uint64(off)+uint64(n) > uint64(len(seg)) {
			return nil, fmt.Errorf("the MPO's index runs past its segment: %d bytes at %d of %d", n, off, len(seg))
		}
		return seg[off : off+n], nil
	}
	ifd := bo.Uint32(seg[4:])
	c, err := at(ifd, 2)
	if err != nil {
		return nil, nil, err
	}
	dir, err := at(ifd+2, 12*uint32(bo.Uint16(c)))
	if err != nil {
		return nil, nil, err
	}
	images, table := uint32(0), []byte(nil)
	for i := 0; i < len(dir); i += 12 {
		e := dir[i : i+12]
		switch bo.Uint16(e) {
		case tagMPImages:
			images = bo.Uint32(e[8:])
		case tagMPEntries:
			if table, err = at(bo.Uint32(e[8:]), bo.Uint32(e[4:])); err != nil {
				return nil, nil, err
			}
		}
	}
	if images == 0 || uint64(len(table)) < uint64(images)*mpEntryBytes {
		return nil, nil, fmt.Errorf("the MPO's index lists %d images in an entry table of %d bytes", images, len(table))
	}
	return table[:images*mpEntryBytes], bo, nil
}
