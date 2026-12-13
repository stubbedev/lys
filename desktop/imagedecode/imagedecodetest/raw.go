package imagedecodetest

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"slices"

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
// single strip, Panasonic's JpgFromRaw, strips or tiles (Segments,
// their tags Tiled says), other tags, its SubIFDs, IFDs other tags
// point to, data whose bytes depend on where it lies, the IFD after
// it, and bytes written just before its entries (a maker note's head).
type RawIFD struct {
	Orientation, Compression uint16
	JPEG, Strip, RW2         []byte
	Segments                 [][]byte
	Tiled                    bool
	Tags                     []TIFFTag
	Sub                      []*RawIFD
	Pointers                 []IFDPointer
	MakerNotes               []MakerNote
	Placed                   []PlacedData
	Next                     *RawIFD
	Prefix                   []byte
}

// IFDPointer is a tag (a LONG) holding the offset of an IFD.
type IFDPointer struct {
	Tag uint16
	IFD *RawIFD
}

// MakerNote is an IFD written whole as an UNDEFINED tag's bytes, its
// offsets the file's, as Canon's maker note is (its IFD's Prefix
// leading it).
type MakerNote struct {
	Tag uint16
	IFD *RawIFD
}

// PlacedData is data an IFD's tags say the place and length of (LONGs),
// made by Data from the offset it is written at.
type PlacedData struct {
	OffsetTag, LengthTag uint16
	Data                 func(off uint32) []byte
}

// TIFFTag is a tag: its number, its TIFF type (3 SHORT, 4 LONG, 5
// RATIONAL, 10 SRATIONAL, 11 FLOAT, 1 BYTE, 7 UNDEFINED) and its
// values, a rational's to a denominator of 10000.
type TIFFTag struct {
	Tag, Type uint16
	Values    []float64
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

// encode is a tag's values as bytes.
func (w *tiffWriter) encode(t TIFFTag) []byte {
	var out []byte
	for _, v := range t.Values {
		switch t.Type {
		case 1, 2, 7:
			out = append(out, intconv.Must[byte](int(v)))
		case 3:
			out = w.bo.AppendUint16(out, intconv.Must[uint16](int(v)))
		case 4:
			out = w.bo.AppendUint32(out, intconv.Must[uint32](int(v)))
		case 5:
			out = w.bo.AppendUint32(out, intconv.Must[uint32](int(math.Round(float64(v*10000)))))
			out = w.bo.AppendUint32(out, 10000)
		case 10:
			out = w.bo.AppendUint32(out, uint32(int32(math.Round(float64(v*10000))))) //nolint:gosec // a signed rational's bits
			out = w.bo.AppendUint32(out, 10000)
		case 11:
			out = w.bo.AppendUint32(out, math.Float32bits(float32(v)))
		}
	}
	return out
}

// ifd writes d and what it points to, and is its offset.
func (w *tiffWriter) ifd(d *RawIFD) uint32 {
	tags := append([]TIFFTag{}, d.Tags...)
	var notes []struct {
		tag       uint16
		off, size int
	}
	if d.Orientation != 0 {
		tags = append(tags, TIFFTag{0x0112, 3, []float64{float64(d.Orientation)}})
	}
	if d.Compression != 0 {
		tags = append(tags, TIFFTag{0x0103, 3, []float64{float64(d.Compression)}})
	}
	if d.JPEG != nil {
		tags = append(tags, TIFFTag{0x0201, 4, []float64{float64(w.blob(d.JPEG))}}, TIFFTag{0x0202, 4, []float64{float64(len(d.JPEG))}})
	}
	segments := d.Segments
	if d.Strip != nil {
		segments = [][]byte{d.Strip}
	}
	if segments != nil {
		var offs, counts []float64
		for _, s := range segments {
			offs = append(offs, float64(w.blob(s)))
			counts = append(counts, float64(len(s)))
		}
		offTag, countTag := uint16(0x0111), uint16(0x0117)
		if d.Tiled {
			offTag, countTag = 0x0144, 0x0145
		}
		tags = append(tags, TIFFTag{offTag, 4, offs}, TIFFTag{countTag, 4, counts})
	}
	if d.RW2 != nil {
		tags = append(tags, TIFFTag{0x002E, 7, nil})
	}
	for _, p := range d.Pointers {
		tags = append(tags, TIFFTag{p.Tag, 4, []float64{float64(w.ifd(p.IFD))}})
	}
	for _, m := range d.MakerNotes {
		off := int(w.ifd(m.IFD)) - len(m.IFD.Prefix)
		size := w.b.Len() - off
		tags = append(tags, TIFFTag{m.Tag, 7, nil})
		notes = append(notes, struct {
			tag       uint16
			off, size int
		}{m.Tag, off, size})
	}
	for _, p := range d.Placed {
		off := intconv.Must[uint32](w.b.Len())
		data := p.Data(off)
		w.blob(data)
		tags = append(tags, TIFFTag{p.OffsetTag, 4, []float64{float64(off)}}, TIFFTag{p.LengthTag, 4, []float64{float64(len(data))}})
	}
	if len(d.Sub) > 0 {
		var offs []float64
		for _, s := range d.Sub {
			offs = append(offs, float64(w.ifd(s)))
		}
		tags = append(tags, TIFFTag{0x014A, 4, offs})
	}
	var next uint32
	if d.Next != nil {
		next = w.ifd(d.Next)
	}
	slices.SortStableFunc(tags, func(a, b TIFFTag) int { return int(a.Tag) - int(b.Tag) })
	type entry struct {
		tag, typ uint16
		count    uint32
		data     []byte
	}
	entries := make([]entry, 0, len(tags))
	for _, t := range tags {
		data, count := w.encode(t), len(t.Values)
		if t.Tag == 0x002E && d.RW2 != nil {
			data, count = d.RW2, len(d.RW2)
		}
		for _, n := range notes {
			if n.tag == t.Tag && t.Type == 7 && t.Values == nil {
				data, count = w.bo.AppendUint32(nil, intconv.Must[uint32](n.off)), n.size
			}
		}
		entries = append(entries, entry{t.Tag, t.Type, intconv.Must[uint32](count), data})
	}
	for i, e := range entries {
		if len(e.data) > 4 {
			entries[i].data = w.bo.AppendUint32(nil, w.blob(e.data))
		}
	}
	w.b.Write(d.Prefix)
	off := intconv.Must[uint32](w.b.Len())
	w.b.Write(w.bo.AppendUint16(nil, intconv.Must[uint16](len(entries))))
	for _, e := range entries {
		raw := w.bo.AppendUint16(nil, e.tag)
		raw = w.bo.AppendUint16(raw, e.typ)
		raw = w.bo.AppendUint32(raw, e.count)
		raw = append(raw, e.data...)
		w.b.Write(append(raw, make([]byte, 12-len(raw))...))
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
