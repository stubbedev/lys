package imagedecodetest

import (
	"encoding/binary"

	"github.com/stubbedev/lys/lib/intconv"
)

// The RAFData (Fujifilm directory tag 0xC000) a Bayer RAF carries.
const (
	RAFDataNone  = iota // none: the oldest cameras
	RAFData4096         // 4096 bytes of white balances: the X-A and X-T100/200 line
	RAFDataSizes        // a table of sizes, its first pair the image's (generation 4)
)

// The ways a RAF stores its raw samples.
const (
	RAFUnpacked   = iota // 16 bits each, in the preview's EXIF byte order
	RAF14Bit             // 14 bits each, as Fujifilm packs them
	RAFCompressed        // Fujifilm's lossless compression (FujiCompressed)
)

// RAFOptions describe a Fujifilm RAF file: its model, its raw image's
// size, bits, samples and their storing (compressed, by Pattern, the
// colours of its 2x2 CFA pattern from the raw image's origin, row by
// row, nil RGGB; or by XTrans), its X-Trans sensor's 6x6 pattern from
// the raw image's origin, row by row (nil a Bayer sensor), the image size and crop its directory gives (0 for
// none), its RAFData, its black levels (GRGB order; nil none) and as-shot
// white balance (GRGB; nil none), its raw IFD's black levels (tag
// 0xF00A; nil none), its EXIF CFA pattern (nil none) and
// maker note crop mode (0 for no maker note), and its preview (a
// baseline JPEG, an EXIF block naming FUJIFILM and the model, in
// big-endian order where BigEndianEXIF, put into it).
type RAFOptions struct {
	Model            string
	RawW, RawH, Bits int
	Values           []uint16
	Storing          int
	Pattern          []int
	XTrans           []int
	W, H             int
	CropTop          int
	CropLeft         int
	CropW, CropH     int
	RAFData          int
	Black, WB        []uint16
	Levels           []uint32
	CFA              []byte
	CropMode         int
	Preview          []byte
	BigEndianEXIF    bool
}

// RAFRaw is a RAF file as o describes it, as LibRaw reads one: its header
// (the model at 0x1C; the preview, the directory and the raw block
// placed at 84, 92 and 100), the preview with its EXIF block, the
// Fujifilm directory (big-endian: raw size, crop, image size, layout,
// X-Trans pattern (its 36 colours last first), white balance, black
// levels, RAFData), and the raw block, a TIFF whose
// tag 0xF000 leads to Fujifilm's raw IFD (size, bits, strip, black
// levels, white balance), its offsets the block's.
func RAFRaw(o RAFOptions) []byte {
	be := binary.BigEndian
	exifOrder := "II*\x00"
	var sampleOrder binary.AppendByteOrder = binary.LittleEndian
	if o.BigEndianEXIF {
		exifOrder, sampleOrder = "MM\x00*", binary.BigEndian
	}
	exifTags := []TIFFTag{}
	if o.CFA != nil {
		exifTags = append(exifTags, TIFFTag{0xA302, 7, append([]float64{0, 2, 0, 2}, byteValues(o.CFA)...)})
	}
	if o.CropMode != 0 {
		note := append([]byte("FUJIFILM\x0c\x00\x00\x00"), noteIFD(binary.LittleEndian, []noteTag{{0x104D, 3, binary.LittleEndian.AppendUint16(nil, intconv.Must[uint16](o.CropMode))}}, 12+2+12+4)...)
		exifTags = append(exifTags, TIFFTag{0x927C, 7, byteValues(note)})
	}
	exif := TIFFRaw(exifOrder, &RawIFD{Tags: []TIFFTag{{0x010F, 2, ascii("FUJIFILM")}, {0x0110, 2, ascii(o.Model)}}, Pointers: []IFDPointer{{0x8769, &RawIFD{Tags: exifTags}}}})
	app1 := append(be.AppendUint16([]byte{0xFF, 0xE1}, intconv.Must[uint16](2+6+len(exif))), "Exif\x00\x00"...)
	preview := append(append([]byte{0xFF, 0xD8}, append(app1, exif...)...), o.Preview[2:]...)

	var dir []byte
	entry := func(tag uint16, value []byte) {
		dir = be.AppendUint16(be.AppendUint16(dir, tag), intconv.Must[uint16](len(value)))
		dir = append(dir, value...)
	}
	shorts := func(bo binary.AppendByteOrder, v ...int) []byte {
		var b []byte
		for _, x := range v {
			b = bo.AppendUint16(b, intconv.Must[uint16](x))
		}
		return b
	}
	n := 0
	entry(0x0100, shorts(be, o.RawH, o.RawW))
	n++
	if o.CropW > 0 {
		entry(0x0110, shorts(be, o.CropTop, o.CropLeft))
		entry(0x0111, shorts(be, o.CropH, o.CropW))
		n += 2
	}
	if o.W > 0 {
		entry(0x0121, shorts(be, o.H, o.W))
		n++
	}
	entry(0x0130, []byte{0, 8, 0, 0})
	n++
	if o.XTrans != nil {
		pattern := make([]byte, len(o.XTrans))
		for i, c := range o.XTrans {
			pattern[len(pattern)-1-i] = intconv.Must[byte](c)
		}
		entry(0x0131, pattern)
		n++
	}
	if o.WB != nil {
		entry(0x2FF0, shorts(be, int(o.WB[0]), int(o.WB[1]), int(o.WB[2]), int(o.WB[3])))
		n++
	}
	if o.Black != nil {
		entry(0x4000, shorts(be, int(o.Black[0]), int(o.Black[1]), int(o.Black[2]), int(o.Black[3])))
		n++
	}
	switch o.RAFData {
	case RAFData4096:
		entry(0xC000, make([]byte, 4096))
		n++
	case RAFDataSizes:
		data := make([]byte, 20004)
		le := binary.LittleEndian
		le.PutUint32(data[4:], 0x53545257)
		le.PutUint32(data[8:], uint32(o.W))  //nolint:gosec // a test's small size
		le.PutUint32(data[12:], uint32(o.H)) //nolint:gosec // a test's small size
		entry(0xC000, data)
		n++
	}
	dir = append(be.AppendUint32(nil, intconv.Must[uint32](n)), dir...)

	var strip []byte
	switch o.Storing {
	case RAF14Bit:
		strip = fuji14Bit(o.Values, o.RawW, o.RawH)
	case RAFCompressed:
		pattern := o.XTrans
		switch {
		case pattern != nil:
		case o.Pattern != nil:
			pattern = o.Pattern
		default:
			pattern = []int{0, 1, 1, 2}
		}
		strip = FujiCompressed(o.Values, o.RawW, o.RawH, o.Bits, pattern)
	default:
		for _, v := range o.Values {
			strip = sampleOrder.AppendUint16(strip, v)
		}
	}
	fuji := []noteTag{
		{0xF001, 4, be.AppendUint32(nil, intconv.Must[uint32](o.RawW))},
		{0xF002, 4, be.AppendUint32(nil, intconv.Must[uint32](o.RawH))},
		{0xF003, 4, be.AppendUint32(nil, intconv.Must[uint32](o.Bits))},
	}
	if o.Levels != nil {
		var b []byte
		for _, v := range o.Levels {
			b = be.AppendUint32(b, v)
		}
		fuji = append(fuji, noteTag{0xF00A, 4, b})
	}
	const fujiAt = 8 + 2 + 12 + 4
	dataAt := fujiAt + 2 + 12*(len(fuji)+2) + 4
	stripAt := dataAt
	for _, t := range fuji {
		if len(t.value) > 4 {
			stripAt += len(t.value)
		}
	}
	fuji = append(fuji,
		noteTag{0xF007, 4, be.AppendUint32(nil, intconv.Must[uint32](stripAt))},
		noteTag{0xF008, 4, be.AppendUint32(nil, intconv.Must[uint32](len(strip)))},
	)
	block := []byte("MM\x00*\x00\x00\x00\x08")
	block = append(block, noteIFD(be, []noteTag{{0xF000, 4, be.AppendUint32(nil, fujiAt)}}, fujiAt)...)
	block = append(block, noteIFD(be, fuji, dataAt)...)
	block = append(block, strip...)

	head := make([]byte, 160)
	copy(head, "FUJIFILMCCD-RAW 0201FF383501")
	copy(head[0x1C:], o.Model)
	copy(head[0x3C:], "0100")
	at := len(head)
	place := func(field int, b []byte) {
		be.PutUint32(head[field:], intconv.Must[uint32](at))
		be.PutUint32(head[field+4:], intconv.Must[uint32](len(b)))
		at += len(b)
	}
	place(84, preview)
	place(92, dir)
	place(100, block)
	return append(append(append(head, preview...), dir...), block...)
}

// fuji14Bit is a raw image's w x h samples as Fujifilm packs them at 14
// bits, as LibRaw's fuji_14bit_load_raw reads them: each row w*7/4
// bytes, each sample's 14 bits most significant first, the bytes of
// each whole four of a row reversed; w*h*7/4 bytes in all, the last
// rows' rest zero.
func fuji14Bit(values []uint16, w, h int) []byte {
	line := w * 7 / 4
	out := make([]byte, w*h*7/4)
	for y := range h {
		row := out[y*line : (y+1)*line]
		for x := range w {
			v := values[y*w+x]
			for k := range 14 {
				bit := 14*x + k
				if bit>>3 >= line {
					break
				}
				row[bit>>3] |= byte(v>>(13-k)&1) << (7 - bit&7)
			}
		}
		for i := 0; i+4 <= line; i += 4 {
			row[i], row[i+1], row[i+2], row[i+3] = row[i+3], row[i+2], row[i+1], row[i]
		}
	}
	return out
}
