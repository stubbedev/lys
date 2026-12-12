package imagedecodetest

import (
	"encoding/binary"
	"image"
	"slices"

	"github.com/stubbedev/lys/lib/intconv"
)

// RGBIFD is a directory of an uncompressed eight-bit RGB TIFF of img,
// marked a reduced image of another when reduced, leading to next.
func RGBIFD(img *image.NRGBA, reduced bool, next *RawIFD) *RawIFD {
	b := img.Bounds()
	strip := make([]byte, 0, 3*b.Dx()*b.Dy())
	for i := 0; i < len(img.Pix); i += 4 {
		strip = append(strip, img.Pix[i:i+3]...)
	}
	subfile := 0.0
	if reduced {
		subfile = 1
	}
	return &RawIFD{Strip: strip, Next: next, Tags: []TIFFTag{
		{0x00fe, 4, []float64{subfile}},
		{0x0100, 4, []float64{float64(b.Dx())}},
		{0x0101, 4, []float64{float64(b.Dy())}},
		{0x0102, 3, []float64{8, 8, 8}},
		{0x0103, 3, []float64{1}},
		{0x0106, 3, []float64{2}},
		{0x0115, 3, []float64{3}},
		{0x0116, 4, []float64{float64(b.Dy())}},
	}}
}

// PagedTIFF is an uncompressed eight-bit RGB TIFF of a page for each of
// pages, in order. Its first directory is written last, so its link to
// the second is the file's last four bytes.
func PagedTIFF(pages ...*image.NRGBA) []byte {
	var next *RawIFD
	for _, p := range slices.Backward(pages) {
		next = RGBIFD(p, false, next)
	}
	return TIFFRaw("II*\x00", next)
}

// MPO is a Multi-Picture Format file of pictures, JPEGs: the first with
// an APP2 MPF index after its start-of-image marker listing each, the
// others after it in order. sizes, where it is not nil, replaces the
// size each entry gives its picture.
func MPO(sizes []uint32, pictures ...[]byte) []byte {
	bo := binary.LittleEndian
	n := len(pictures)
	const header, dirEntries = 8, 3
	ifdBytes := 2 + 12*dirEntries + 4
	tableAt := header + ifdBytes
	segBytes := 4 + tableAt + 16*n
	app2 := 4 + segBytes
	base := 2 + 4 + 4
	starts := make([]int, n)
	at := len(pictures[0]) + app2
	for i := 1; i < n; i++ {
		starts[i] = at
		at += len(pictures[i])
	}
	idx := []byte("II*\x00")
	idx = bo.AppendUint32(idx, header)
	idx = bo.AppendUint16(idx, dirEntries)
	entry := func(tag, typ uint16, count, value uint32) {
		idx = bo.AppendUint16(idx, tag)
		idx = bo.AppendUint16(idx, typ)
		idx = bo.AppendUint32(idx, count)
		idx = bo.AppendUint32(idx, value)
	}
	entry(0xb000, 7, 4, bo.Uint32([]byte("0100")))
	entry(0xb001, 4, 1, intconv.Must[uint32](n))
	entry(0xb002, 7, intconv.Must[uint32](16*n), intconv.Must[uint32](tableAt))
	idx = bo.AppendUint32(idx, 0)
	for i, p := range pictures {
		size := intconv.Must[uint32](len(p))
		if i == 0 {
			size += intconv.Must[uint32](app2)
		}
		if sizes != nil {
			size = sizes[i]
		}
		offset := uint32(0)
		if i > 0 {
			offset = intconv.Must[uint32](starts[i] - base)
		}
		idx = bo.AppendUint32(idx, 0)
		idx = bo.AppendUint32(idx, size)
		idx = bo.AppendUint32(idx, offset)
		idx = bo.AppendUint32(idx, 0)
	}
	first := AfterSOI(pictures[0], Segment(0xe2, append([]byte("MPF\x00"), idx...)))
	return slices.Concat(append([][]byte{first}, pictures[1:]...)...)
}
