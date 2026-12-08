package html

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"strconv"
)

// The record types of the Office Art blips folio draws (MS-ODRAW 2.2.23),
// and of the records that lead to them.
const (
	escherFBSE      = 0xF007
	escherBlipFirst = 0xF018
	escherEMF       = 0xF01A
	escherWMF       = 0xF01B
	escherBlipLast  = 0xF117
	escherJPEG      = 0xF01D
	escherPNG       = 0xF01E
	escherDIB       = 0xF01F
	escherTIFF      = 0xF029
	escherJPEGCMYK  = 0xF02A
)

// docPicture is a picture a document's text holds: its bytes, its media
// type, the name it is served by, and its size in CSS pixels.
type docPicture struct {
	data       []byte
	kind, name string
	w, h       float64
}

// readPicture reads the inline picture at offset at of the Data stream
// (PICFAndOfficeArtData, MS-DOC 2.9.192): its size from its PICF, its
// picture from the first blip of its Office Art records; false for
// a picture of none folio draws.
func readPicture(data []byte, at int) (docPicture, bool) {
	le := binary.LittleEndian
	if at < 0 || at+68 > len(data) {
		return docPicture{}, false
	}
	picf := data[at:]
	lcb := int(le.Uint32(picf))
	if lcb < 68 || at+lcb > len(data) || le.Uint16(picf[4:]) != 0x44 {
		return docPicture{}, false
	}
	picf = picf[:lcb]
	mm := le.Uint16(picf[6:])
	goalW, goalH := int(int16(le.Uint16(picf[28:]))), int(int16(le.Uint16(picf[30:])))
	scaleX, scaleY := int(le.Uint16(picf[32:])), int(le.Uint16(picf[34:]))
	p := 68
	if mm == 0x66 && p < len(picf) {
		p += 1 + int(picf[p])
	}
	pic, ok := findBlip(picf, p, 0)
	if !ok {
		return docPicture{}, false
	}
	pic.w = round2(float64(float64(float64(goalW*scaleX)/1000) / twipsPerPixel))
	pic.h = round2(float64(float64(float64(goalH*scaleY)/1000) / twipsPerPixel))
	return pic, pic.w > 0 && pic.h > 0
}

// findBlip walks Office Art records from p in b, into containers and
// past a blip store entry's header, to the first blip.
func findBlip(b []byte, p, depth int) (docPicture, bool) {
	le := binary.LittleEndian
	for p+8 <= len(b) && depth <= ooxmlMaxDepth {
		verInst, kind, size := le.Uint16(b[p:]), le.Uint16(b[p+2:]), int(le.Uint32(b[p+4:]))
		body := p + 8
		if size < 0 || body+size > len(b) {
			return docPicture{}, false
		}
		switch {
		case verInst&0x000F == 0x000F:
			return findBlip(b, body, depth+1)
		case kind == escherFBSE:
			if size < 36 {
				return docPicture{}, false
			}
			return findBlip(b[:body+size], body+36+int(b[body+33]), depth+1)
		case kind >= escherBlipFirst && kind <= escherBlipLast:
			return blipPicture(kind, verInst>>4, b[body:body+size])
		}
		p = body + size
	}
	return docPicture{}, false
}

// blipPicture is the picture a blip holds, after its one or two
// identifiers: a metafile (EMF or WMF), or after a tag byte a PNG, a
// JPEG, a TIFF, or a device independent bitmap made a BMP file.
func blipPicture(kind, inst uint16, b []byte) (docPicture, bool) {
	uids := 1
	switch {
	case kind == escherEMF && inst == 0x3D5, kind == escherWMF && inst == 0x217:
		uids = 2
	case kind == escherJPEG && (inst == 0x46B || inst == 0x6E3),
		kind == escherPNG && inst == 0x6E1,
		kind == escherDIB && inst == 0x7A9,
		kind == escherTIFF && inst == 0x6E5,
		kind == escherJPEGCMYK && (inst == 0x6E3 || inst == 0x46B):
		uids = 2
	}
	if kind == escherEMF || kind == escherWMF {
		return metafileBlip(kind, b[min(16*uids, len(b)):])
	}
	at := 16*uids + 1
	if at > len(b) {
		return docPicture{}, false
	}
	img := b[at:]
	switch kind {
	case escherPNG:
		return docPicture{data: img, kind: "image/png", name: ".png"}, true
	case escherJPEG, escherJPEGCMYK:
		return docPicture{data: img, kind: "image/jpeg", name: ".jpg"}, true
	case escherTIFF:
		return docPicture{data: img, kind: "image/tiff", name: ".tiff"}, true
	case escherDIB:
		if len(img) < 40 {
			return docPicture{}, false
		}
		head := binary.LittleEndian.Uint32(img)
		colors := int(binary.LittleEndian.Uint32(img[32:]))
		bits := int(binary.LittleEndian.Uint16(img[14:]))
		if colors == 0 && bits <= 8 {
			colors = 1 << bits
		}
		offset := 14 + int(head) + 4*colors
		file := []byte("BM")
		file = binary.LittleEndian.AppendUint32(file, uint32(14+len(img)))
		file = append(file, 0, 0, 0, 0)
		file = binary.LittleEndian.AppendUint32(file, uint32(offset))
		return docPicture{data: append(file, img...), kind: "image/bmp", name: ".bmp"}, true
	}
	return docPicture{}, false
}

// maxMetafile bounds a metafile blip inflated.
const maxMetafile = 1 << 26

// metafileBlip is the metafile a metafile blip holds after its
// identifiers: its OfficeArtMetafileHeader, then its data, deflated
// (compression 0) or not (0xFE).
func metafileBlip(kind uint16, b []byte) (docPicture, bool) {
	if len(b) < 34 {
		return docPicture{}, false
	}
	size := int(binary.LittleEndian.Uint32(b))
	data := b[34:]
	if b[32] == 0 {
		z, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			return docPicture{}, false
		}
		defer z.Close()
		inflated, err := io.ReadAll(io.LimitReader(z, int64(min(size, maxMetafile))))
		if err != nil || len(inflated) == 0 {
			return docPicture{}, false
		}
		data = inflated
	}
	if kind == escherEMF {
		return docPicture{data: data, kind: "image/emf", name: ".emf"}, true
	}
	return docPicture{data: data, kind: "image/wmf", name: ".wmf"}, true
}

// picture is the markup of the inline picture at offset at of the Data
// stream, kept to be served; "" for one folio cannot draw.
func (w *wordBin) picture(at int) string {
	p, ok := readPicture(w.data, at)
	if !ok {
		return ""
	}
	name := "media/image" + strconv.Itoa(len(w.media)+1) + p.name
	p.name = name
	w.media[name] = p
	return `<img src="` + name + `" style="width:` + px(p.w) + "px;height:" + px(p.h) + `px"/>`
}

// picLocation is where in the Data stream a run's picture lies
// (sprmCPicLocation), false for a run of none.
func picLocation(grpprl []byte) (int, bool) {
	for _, s := range sprms(grpprl) {
		if s.code == 0x6A03 {
			return int(s.u32()), true
		}
	}
	return 0, false
}
