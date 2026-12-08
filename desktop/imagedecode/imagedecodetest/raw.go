package imagedecodetest

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"

	"github.com/stubbedev/lys/lib/intconv"
)

// JPEG is a w x h baseline JPEG of one colour.
func JPEG(w, h int, c color.NRGBA) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 255
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// LosslessJPEG is the head of a lossless JPEG (SOF3), as a raw file's
// sensor data is stored, which no picture decoder here decodes.
func LosslessJPEG() []byte {
	return []byte{0xFF, 0xD8, 0xFF, 0xC3, 0x00, 0x11, 0x0C, 0x10, 0x00, 0x10, 0x00, 0x03, 0x01, 0x11, 0x00, 0x02, 0x11, 0x00, 0x03, 0x11, 0x00, 0xFF, 0xD9}
}

// RawIFD is an IFD of a TIFF-structured raw file: its orientation and
// compression (0 for no tag), a JPEG interchange format picture, a
// single strip, Panasonic's JpgFromRaw, its SubIFDs, and the IFD after
// it.
type RawIFD struct {
	Orientation, Compression uint16
	JPEG, Strip, RW2         []byte
	Sub                      []*RawIFD
	Next                     *RawIFD
}

// tiffWriter lays a TIFF file out: data first, each IFD after the IFDs
// it points to.
type tiffWriter struct {
	b  bytes.Buffer
	bo interface {
		binary.ByteOrder
		binary.AppendByteOrder
	}
}

// blob writes data and is its offset.
func (w *tiffWriter) blob(data []byte) uint32 {
	off := intconv.Must[uint32](w.b.Len())
	w.b.Write(data)
	if w.b.Len()%2 == 1 {
		w.b.WriteByte(0)
	}
	return off
}

// ifd writes d and what it points to, and is its offset.
func (w *tiffWriter) ifd(d *RawIFD) uint32 {
	type entry struct {
		tag, typ uint16
		count    uint32
		value    uint32
	}
	var es []entry
	short := func(tag, v uint16) { es = append(es, entry{tag, 3, 1, uint32(v)}) }
	long := func(tag uint16, v uint32) { es = append(es, entry{tag, 4, 1, v}) }
	if d.Orientation != 0 {
		short(0x0112, d.Orientation)
	}
	if d.Compression != 0 {
		short(0x0103, d.Compression)
	}
	if d.JPEG != nil {
		long(0x0201, w.blob(d.JPEG))
		long(0x0202, intconv.Must[uint32](len(d.JPEG)))
	}
	if d.Strip != nil {
		long(0x0111, w.blob(d.Strip))
		long(0x0117, intconv.Must[uint32](len(d.Strip)))
	}
	if d.RW2 != nil {
		es = append(es, entry{0x002E, 7, intconv.Must[uint32](len(d.RW2)), w.blob(d.RW2)})
	}
	if len(d.Sub) > 0 {
		offs := make([]byte, 0, 4*len(d.Sub))
		for _, s := range d.Sub {
			offs = w.bo.AppendUint32(offs, w.ifd(s))
		}
		if len(d.Sub) == 1 {
			long(0x014A, w.bo.Uint32(offs))
		} else {
			es = append(es, entry{0x014A, 4, intconv.Must[uint32](len(d.Sub)), w.blob(offs)})
		}
	}
	var next uint32
	if d.Next != nil {
		next = w.ifd(d.Next)
	}
	off := intconv.Must[uint32](w.b.Len())
	head := w.bo.AppendUint16(nil, intconv.Must[uint16](len(es)))
	w.b.Write(head)
	for _, e := range es {
		var raw []byte
		raw = w.bo.AppendUint16(raw, e.tag)
		raw = w.bo.AppendUint16(raw, e.typ)
		raw = w.bo.AppendUint32(raw, e.count)
		if e.typ == 3 && e.count == 1 {
			raw = w.bo.AppendUint16(raw, intconv.Must[uint16](e.value))
			raw = append(raw, 0, 0)
		} else {
			raw = w.bo.AppendUint32(raw, e.value)
		}
		w.b.Write(raw)
	}
	w.b.Write(w.bo.AppendUint32(nil, next))
	return off
}

// TIFFRaw is a TIFF-structured raw file beginning with magic (II*\0,
// MM\0*, IIRO, IIU\0 ...), in its byte order, of the IFDs ifd0 leads
// to.
func TIFFRaw(magic string, ifd0 *RawIFD) []byte {
	w := &tiffWriter{bo: binary.LittleEndian}
	if magic[0] == 'M' {
		w.bo = binary.BigEndian
	}
	w.b.WriteString(magic)
	w.b.Write(make([]byte, 4))
	first := w.ifd(ifd0)
	out := w.b.Bytes()
	w.bo.PutUint32(out[4:], first)
	return out
}

// RAF is a Fujifilm RAF file carrying picture where its header says.
func RAF(picture []byte) []byte {
	head := make([]byte, 160)
	copy(head, "FUJIFILMCCD-RAW 0201FF383501")
	binary.BigEndian.PutUint32(head[84:], intconv.Must[uint32](len(head)))
	binary.BigEndian.PutUint32(head[88:], intconv.Must[uint32](len(picture)))
	return append(head, picture...)
}

// X3F is a Sigma X3F file whose image sections hold pictures, JPEG
// (format 18), and one other section.
func X3F(pictures ...[]byte) []byte {
	le := binary.LittleEndian
	var b bytes.Buffer
	b.WriteString("FOVb")
	b.Write(make([]byte, 60))
	type section struct {
		off, size uint32
		kind      string
	}
	var secs []section
	for _, p := range pictures {
		off := intconv.Must[uint32](b.Len())
		b.WriteString("SECi")
		head := make([]byte, 24)
		le.PutUint32(head[8:], 18)
		b.Write(head)
		b.Write(p)
		secs = append(secs, section{off, intconv.Must[uint32](b.Len()) - off, "IMA2"})
	}
	propOff := intconv.Must[uint32](b.Len())
	b.WriteString("SECpnothing")
	secs = append(secs, section{propOff, 11, "PROP"})
	dir := intconv.Must[uint32](b.Len())
	b.WriteString("SECd")
	b.Write(le.AppendUint32(nil, 0x00020000))
	b.Write(le.AppendUint32(nil, intconv.Must[uint32](len(secs))))
	for _, s := range secs {
		b.Write(le.AppendUint32(nil, s.off))
		b.Write(le.AppendUint32(nil, s.size))
		b.WriteString(s.kind)
	}
	b.Write(le.AppendUint32(nil, dir))
	return b.Bytes()
}

// box is an ISO base media box, or a JP2 box, of kind holding body.
func box(kind string, body ...[]byte) []byte {
	n := 8
	for _, p := range body {
		n += len(p)
	}
	out := binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](n))
	out = append(out, kind...)
	for _, p := range body {
		out = append(out, p...)
	}
	return out
}

// CR3 is a Canon CR3 file: its first track's one sample full, in its
// media data, and preview in its preview UUID box.
func CR3(full, preview []byte) []byte {
	ftyp := box("ftyp", []byte("crx \x00\x00\x00\x01crx isom"))
	uuid := []byte{0xea, 0xf4, 0x2b, 0x5e, 0x1c, 0x98, 0x4b, 0x88, 0xb9, 0xfb, 0xb7, 0xdc, 0x40, 0x6e, 0x4d, 0x16}
	prvw := box("PRVW", make([]byte, 8), binary.BigEndian.AppendUint32(nil, intconv.Must[uint32](len(preview))), preview)
	uuidBox := box("uuid", uuid, make([]byte, 8), prvw)
	stsz := func() []byte {
		b := make([]byte, 12)
		binary.BigEndian.PutUint32(b[4:], intconv.Must[uint32](len(full)))
		binary.BigEndian.PutUint32(b[8:], 1)
		return box("stsz", b)
	}
	moov := func(at uint32) []byte {
		stco := box("stco", []byte{0, 0, 0, 0, 0, 0, 0, 1}, binary.BigEndian.AppendUint32(nil, at))
		return box("moov", box("trak", box("mdia", box("minf", box("stbl", stsz(), stco)))))
	}
	head := append(append([]byte{}, ftyp...), uuidBox...)
	at := len(head) + len(moov(0)) + 8
	return append(append(head, moov(intconv.Must[uint32](at))...), box("mdat", full)...)
}
