// Package metafiletest writes small WMF and EMF metafiles for tests.
package metafiletest

import (
	"encoding/binary"
	"math"
	"unicode/utf16"

	"github.com/stubbedev/lys/lib/intconv"
)

// The record numbers the samples use (MS-WMF 2.1.1.1, MS-EMF 2.1.1).
const (
	wmfEOF          = 0x0000
	wmfSelectObject = 0x012D
	wmfSetTextColor = 0x0209
	wmfSetWindowOrg = 0x020B
	wmfSetWindowExt = 0x020C
	wmfLineTo       = 0x0213
	wmfMoveTo       = 0x0214
	wmfCreatePen    = 0x02FA
	wmfCreateFont   = 0x02FB
	wmfCreateBrush  = 0x02FC
	wmfPolygon      = 0x0324
	wmfEllipse      = 0x0418
	wmfRectangle    = 0x041B
	wmfTextOut      = 0x0521
	wmfStretchDIB   = 0x0F43

	emrHeader              = 1
	emrEOF                 = 14
	emrSetTextColor        = 24
	emrMoveToEx            = 27
	emrSelectObject        = 37
	emrCreatePen           = 38
	emrCreateBrushIndirect = 39
	emrRectangle           = 43
	emrBeginPath           = 59
	emrEndPath             = 60
	emrCloseFigure         = 61
	emrFillPath            = 62
	emrExtCreateFontW      = 82
	emrExtTextOutW         = 84
	emrPolyBezier16        = 85
	emrPolylineTo16        = 89

	emrExcludeClipRect         = 29
	emrIntersectClipRect       = 30
	emrPolyDraw                = 56
	emrExtSelectClipRgn        = 75
	emrStretchDIBits           = 81
	emrCreateDIBPatternBrushPt = 94
	emrSmallTextOut            = 108
	emrComment                 = 70
)

// wmfRecord is a WMF record of function fn with 16-bit parameters and
// raw bytes after them.
func wmfRecord(fn uint16, params []int, raw []byte) []byte {
	body := []byte{}
	for _, v := range params {
		body = binary.LittleEndian.AppendUint16(body, intconv.Must[uint16](v&0xFFFF))
	}
	body = append(body, raw...)
	if len(body)%2 != 0 {
		body = append(body, 0)
	}
	rec := binary.LittleEndian.AppendUint32(nil, intconv.Must[uint32](3+len(body)/2))
	rec = binary.LittleEndian.AppendUint16(rec, fn)
	return append(rec, body...)
}

// colorRefBytes is a COLORREF.
func colorRefBytes(r, g, b byte) []byte { return []byte{r, g, b, 0} }

// dib is a 2 by 2 bitmap of 24 bits a pixel, bottom up: blue and white
// over red and green.
func dib() []byte {
	head := make([]byte, 40)
	binary.LittleEndian.PutUint32(head, 40)
	binary.LittleEndian.PutUint32(head[4:], 2)
	binary.LittleEndian.PutUint32(head[8:], 2)
	binary.LittleEndian.PutUint16(head[12:], 1)
	binary.LittleEndian.PutUint16(head[14:], 24)
	rows := []byte{0, 0, 255, 0, 255, 0, 0, 0, 255, 0, 0, 255, 255, 255, 0, 0}
	return append(head, rows...)
}

// WMF is a placeable WMF of 2 by 1 inches at 1440 units an inch,
// its window the same: a red rectangle with a black outline at its left,
// a blue ellipse at its right, a green triangle, a line, "Hello" in black
// text, and a bitmap.
func WMF() []byte {
	head := make([]byte, 22)
	binary.LittleEndian.PutUint32(head, 0x9AC6CDD7)
	binary.LittleEndian.PutUint16(head[10:], 2880)
	binary.LittleEndian.PutUint16(head[12:], 1440)
	binary.LittleEndian.PutUint16(head[14:], 1440)
	std := []byte{1, 0, 9, 0, 0, 3, 0, 0, 0, 0, 3, 0, 0, 0, 0, 0, 0, 0}
	var recs []byte
	add := func(r []byte) { recs = append(recs, r...) }
	add(wmfRecord(wmfSetWindowOrg, []int{0, 0}, nil))
	add(wmfRecord(wmfSetWindowExt, []int{1440, 2880}, nil))
	add(wmfRecord(wmfCreatePen, []int{0, 15, 0}, colorRefBytes(0, 0, 0)))
	add(wmfRecord(wmfCreateBrush, []int{0}, append(colorRefBytes(255, 0, 0), 0, 0)))
	add(wmfRecord(wmfCreateBrush, []int{0}, append(colorRefBytes(0, 0, 255), 0, 0)))
	add(wmfRecord(wmfCreateBrush, []int{0}, append(colorRefBytes(0, 128, 0), 0, 0)))
	add(wmfRecord(wmfSelectObject, []int{0}, nil))
	add(wmfRecord(wmfSelectObject, []int{1}, nil))
	add(wmfRecord(wmfRectangle, []int{1000, 900, 100, 100}, nil))
	add(wmfRecord(wmfSelectObject, []int{2}, nil))
	add(wmfRecord(wmfEllipse, []int{1000, 2700, 100, 1900}, nil))
	add(wmfRecord(wmfSelectObject, []int{3}, nil))
	add(wmfRecord(wmfPolygon, []int{3, 1000, 1300, 1800, 1300, 1400, 400}, nil))
	add(wmfRecord(wmfMoveTo, []int{1200, 100}, nil))
	add(wmfRecord(wmfLineTo, []int{1200, 2800}, nil))
	add(wmfRecord(wmfSetTextColor, nil, colorRefBytes(0, 0, 0)))
	face := append([]byte("Arial"), 0)
	add(wmfRecord(wmfCreateFont, []int{-200, 0, 0, 0, 700, 0, 0, 0, 0}, face))
	add(wmfRecord(wmfSelectObject, []int{4}, nil))
	add(wmfRecord(wmfTextOut, []int{5}, append([]byte("Hello"), 0, 0x30, 0x02, 0x64, 0x00)))
	add(wmfRecord(wmfStretchDIB, []int{0x0020, 0x00CC, 0, 2, 2, 0, 0, 200, 200, 1240, 2600}, dib()))
	add(wmfRecord(wmfEOF, nil, nil))
	return append(append(head, std...), recs...)
}

// emfRecord is an EMF record of kind with its body.
func emfRecord(kind uint32, body []byte) []byte {
	for len(body)%4 != 0 {
		body = append(body, 0)
	}
	rec := binary.LittleEndian.AppendUint32(nil, kind)
	rec = binary.LittleEndian.AppendUint32(rec, intconv.Must[uint32](8+len(body)))
	return append(rec, body...)
}

// i32s is 32-bit values.
func i32s(vs ...int) []byte {
	var b []byte
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint32(b, intconv.Must[uint32](int64(v)&0xFFFFFFFF))
	}
	return b
}

// EMF is an EMF of 200 by 100 device units on a 50 by 25 mm frame:
// a red rectangle at its left, a filled blue path triangle at its right
// drawn turned by the world transform, a green Bézier, and "World" in
// text.
func EMF() []byte {
	header := make([]byte, 100)
	copy(header[8:], i32s(0, 0, 199, 99, 0, 0, 5000, 2500))
	binary.LittleEndian.PutUint32(header[40:], 0x464D4520)
	copy(header[72:], i32s(800, 400, 200, 100))
	hdr := emfRecord(emrHeader, header[8:])
	var recs []byte
	add := func(r []byte) { recs = append(recs, r...) }
	add(emfRecord(emrCreateBrushIndirect, append(i32s(1, 0), append(colorRefBytes(255, 0, 0), i32s(0)...)...)))
	add(emfRecord(emrSelectObject, i32s(1)))
	add(emfRecord(emrSelectObject, i32s(0x80000008)))
	add(emfRecord(emrRectangle, i32s(10, 10, 90, 90)))
	add(emfRecord(emrCreateBrushIndirect, append(i32s(2, 0), append(colorRefBytes(0, 0, 255), i32s(0)...)...)))
	add(emfRecord(emrSelectObject, i32s(2)))
	add(emfRecord(emrBeginPath, nil))
	add(emfRecord(emrMoveToEx, i32s(120, 90)))
	add(emfRecord(emrPolylineTo16, append(i32s(0, 0, 0, 0, 2), 0xBE, 0, 90, 0, 0x9B, 0, 10, 0)))
	add(emfRecord(emrCloseFigure, nil))
	add(emfRecord(emrEndPath, nil))
	add(emfRecord(emrFillPath, i32s(0, 0, 0, 0)))
	add(emfRecord(emrCreatePen, append(i32s(3, 0, 3, 0), colorRefBytes(0, 128, 0)...)))
	add(emfRecord(emrSelectObject, i32s(3)))
	add(emfRecord(emrPolyBezier16, append(i32s(0, 0, 0, 0, 4), 10, 0, 95, 0, 60, 0, 60, 0, 140, 0, 60, 0, 190, 0, 95, 0)))
	face := make([]byte, 92)
	copy(face, i32s(-20))
	for i, u := range utf16.Encode([]rune("Arial")) {
		binary.LittleEndian.PutUint16(face[28+2*i:], u)
	}
	add(emfRecord(emrExtCreateFontW, append(i32s(4), face...)))
	add(emfRecord(emrSelectObject, i32s(4)))
	add(emfRecord(emrSetTextColor, colorRefBytes(0, 0, 0)))
	text := utf16.Encode([]rune("World"))
	body := append(i32s(0, 0, 0, 0, 1), i32s(0, 0)...)
	body = append(body, i32s(100, 40, len(text), 76, 0, 0, 0, 0, 0, 0)...)
	for _, u := range text {
		body = binary.LittleEndian.AppendUint16(body, u)
	}
	add(emfRecord(emrExtTextOutW, body))
	add(emfRecord(emrEOF, i32s(0, 0, 20)))
	return append(hdr, recs...)
}

// dibOf is a bitmap w by h of bits a pixel, compression, a palette and
// its pixel data as given.
func dibOf(w, h, bits, compression int, palette [][3]byte, data []byte) []byte {
	head := make([]byte, 40)
	binary.LittleEndian.PutUint32(head, 40)
	copy(head[4:], i32s(w, h))
	binary.LittleEndian.PutUint16(head[12:], 1)
	binary.LittleEndian.PutUint16(head[14:], intconv.Must[uint16](bits))
	binary.LittleEndian.PutUint32(head[16:], intconv.Must[uint32](compression))
	binary.LittleEndian.PutUint32(head[32:], intconv.Must[uint32](len(palette)))
	for _, c := range palette {
		head = append(head, c[2], c[1], c[0], 0)
	}
	return append(head, data...)
}

// stretchDIBits is an EMR_STRETCHDIBITS drawing dib into x, y, w by h.
func stretchDIBits(x, y, w, h int, dib []byte) []byte {
	const fixed = 72
	info := int(binary.LittleEndian.Uint32(dib))
	colors := int(binary.LittleEndian.Uint32(dib[32:]))
	head := info + 4*colors
	body := i32s(0, 0, 0, 0, x, y, 0, 0, w, h, 8+fixed, head, 8+fixed+head, len(dib)-head, 0, 0x00CC0020, w, h)
	return emfRecord(emrStretchDIBits, append(body, dib...))
}

// Features is an EMF of 400 by 200 device units on a 100 by 50 mm frame
// of what clips, patterns and bitmaps draw: in its top row a red fill
// clipped to its first square, a blue fill with a hole excluded from it,
// a black cross-hatched fill on white and a fill of a red and green
// bitmap pattern; in its bottom row an RLE8 bitmap of blue, a 16-bit
// bitmap of red, a PolyDraw triangle closed and filled green, an arc
// drawn clockwise, "Tiny" in a SmallTextOut and spaced text.
func Features() []byte {
	header := make([]byte, 100)
	copy(header[8:], i32s(0, 0, 399, 199, 0, 0, 10000, 5000))
	binary.LittleEndian.PutUint32(header[40:], 0x464D4520)
	copy(header[72:], i32s(1600, 800, 400, 200))
	var recs []byte
	add := func(r []byte) { recs = append(recs, r...) }
	brush := func(id, style int, r, g, b byte, hatch int) []byte {
		return emfRecord(emrCreateBrushIndirect, append(i32s(id, style), append(colorRefBytes(r, g, b), i32s(hatch)...)...))
	}
	reset := emfRecord(emrExtSelectClipRgn, i32s(0, 5))
	add(emfRecord(emrSelectObject, i32s(0x80000008)))
	add(brush(1, 0, 255, 0, 0, 0))
	add(emfRecord(emrSelectObject, i32s(1)))
	add(emfRecord(emrIntersectClipRect, i32s(0, 0, 100, 100)))
	add(emfRecord(emrRectangle, i32s(0, 0, 400, 200)))
	add(reset)
	add(brush(2, 0, 0, 0, 255, 0))
	add(emfRecord(emrSelectObject, i32s(2)))
	add(emfRecord(emrExcludeClipRect, i32s(130, 30, 170, 70)))
	add(emfRecord(emrRectangle, i32s(100, 0, 200, 100)))
	add(reset)
	add(brush(3, 2, 0, 0, 0, 4))
	add(emfRecord(emrSelectObject, i32s(3)))
	add(emfRecord(emrRectangle, i32s(200, 0, 300, 100)))
	pattern := dibOf(2, 2, 24, 0, nil, []byte{0, 0, 255, 0, 255, 0, 0, 0, 0, 255, 0, 0, 0, 255, 0, 0})
	body := i32s(4, 0, 8+24, 40, 8+24+40, len(pattern)-40)
	add(emfRecord(emrCreateDIBPatternBrushPt, append(body, pattern...)))
	add(emfRecord(emrSelectObject, i32s(4)))
	add(emfRecord(emrRectangle, i32s(300, 0, 400, 100)))
	rle := dibOf(4, 2, 8, 1, [][3]byte{{0, 0, 255}}, []byte{4, 0, 0, 0, 4, 0, 0, 1})
	add(stretchDIBits(0, 100, 100, 100, rle))
	red16 := dibOf(2, 1, 16, 0, nil, []byte{0x00, 0x7C, 0x00, 0x7C})
	add(stretchDIBits(100, 100, 100, 100, red16))
	add(brush(5, 0, 0, 128, 0, 0))
	add(emfRecord(emrSelectObject, i32s(5)))
	add(emfRecord(emrBeginPath, nil))
	draw := append(i32s(0, 0, 0, 0, 3), i32s(210, 190, 290, 190, 250, 110)...)
	add(emfRecord(emrPolyDraw, append(draw, 6, 2, 3, 0)))
	add(emfRecord(emrEndPath, nil))
	add(emfRecord(emrFillPath, i32s(0, 0, 0, 0)))
	add(emfRecord(emrSetTextColor, colorRefBytes(0, 0, 0)))
	tiny := Grpprl(i32s(300, 110, 4, 0x300, 1), i32s(0, 0), []byte("Tiny"))
	add(emfRecord(emrSmallTextOut, tiny))
	text := utf16.Encode([]rune("Wide"))
	spaced := append(i32s(0, 0, 0, 0, 1), i32s(0, 0)...)
	spaced = append(spaced, i32s(300, 150, len(text), 76, 0, 0, 0, 0, 0, 84)...)
	for _, u := range text {
		spaced = binary.LittleEndian.AppendUint16(spaced, u)
	}
	spaced = append(spaced, i32s(20, 20, 20, 20)...)
	add(emfRecord(emrExtTextOutW, spaced))
	add(emfRecord(emrEOF, i32s(0, 0, 20)))
	return append(emfRecord(emrHeader, header[8:]), recs...)
}

// Grpprl joins parts.
func Grpprl(parts ...[]byte) []byte {
	var out []byte
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// plusRecord is an EMF+ record of kind and flags with its data.
func plusRecord(kind, flags uint16, data []byte) []byte {
	for len(data)%4 != 0 {
		data = append(data, 0)
	}
	rec := binary.LittleEndian.AppendUint16(nil, kind)
	rec = binary.LittleEndian.AppendUint16(rec, flags)
	rec = binary.LittleEndian.AppendUint32(rec, intconv.Must[uint32](12+len(data)))
	rec = binary.LittleEndian.AppendUint32(rec, intconv.Must[uint32](len(data)))
	return append(rec, data...)
}

// comment is an EMR_COMMENT carrying EMF+ records.
func comment(records ...[]byte) []byte {
	body := binary.LittleEndian.AppendUint32(nil, 0x2B464D45)
	for _, r := range records {
		body = append(body, r...)
	}
	return emfRecord(emrComment, append(i32s(len(body)), body...))
}

// floats is float32 values.
func floats(vs ...float64) []byte {
	var b []byte
	for _, v := range vs {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(v)))
	}
	return b
}

// argb is an EMF+ colour, blue, green, red, alpha.
func argb(r, g, b byte) []byte { return []byte{b, g, r, 255} }

// object is an EmfPlusObject record defining object id of kind.
func object(id, kind int, data []byte) []byte {
	return plusRecord(0x4008, intconv.Must[uint16](kind<<8|id), append(i32s(0xDBC01002), data...))
}

// Plus is a dual EMF of 400 by 200 device units on a 100 by 50 mm frame,
// drawn from its EMF+ records: a red rectangle, a blue to green gradient,
// a black closed polyline, a green path triangle, a yellow ellipse moved
// by the world transform, a magenta fill clipped to a square, "Plus" in
// text centred in a rectangle, and a PNG image; its EMF records draw a
// black rectangle over everything, which a dual file's player leaves
// out, but for a cyan square after GetDC.
func Plus(png []byte) []byte {
	header := make([]byte, 100)
	copy(header[8:], i32s(0, 0, 399, 199, 0, 0, 10000, 5000))
	binary.LittleEndian.PutUint32(header[40:], 0x464D4520)
	copy(header[72:], i32s(1600, 800, 400, 200))
	solid := func(r, g, b byte) []byte { return Grpprl(i32s(0), argb(r, g, b)) }
	asColor := func(r, g, b byte) []byte { return argb(r, g, b) }
	family := utf16.Encode([]rune("Arial"))
	fontData := Grpprl(floats(20), i32s(2, 0, 0, len(family)))
	for _, u := range family {
		fontData = binary.LittleEndian.AppendUint16(fontData, u)
	}
	image := Grpprl(i32s(1, 2, 2, 8, 0x26200A, 1), png)
	path := Grpprl(i32s(3), []byte{0, 0, 0, 0}, floats(110, 190, 190, 190, 150, 110), []byte{0, 1, 0x81})
	plusRecs := Grpprl(
		plusRecord(0x4001, 1, i32s(0xDBC01002, 1, 96, 96)),
		object(0, 1, solid(255, 0, 0)),
		object(1, 1, Grpprl(i32s(4), i32s(0, 0), floats(200, 0, 100, 100), argb(0, 0, 255), argb(0, 255, 0), i32s(0, 0))),
		object(2, 2, Grpprl(i32s(0, 0, 2), floats(4), i32s(0xDBC01002), solid(0, 0, 0))),
		object(3, 3, path),
		object(4, 6, fontData),
		object(5, 5, image),
		object(6, 7, i32s(0, 0, 1, 0, 0, 0, 0, 0, 0, 0)),
		plusRecord(0x400A, 0, Grpprl(i32s(0, 1), floats(10, 10, 80, 80))),
		plusRecord(0x400A, 0, Grpprl(i32s(1, 1), floats(200, 10, 100, 80))),
		plusRecord(0x400D, 0x2002, Grpprl(i32s(2), floats(5, 195, 95, 195))),
		plusRecord(0x4014, 0x8003, asColor(0, 128, 0)),
		plusRecord(0x402D, 0, floats(300, 100)),
		plusRecord(0x400E, 0x8000, Grpprl(asColor(255, 255, 0), floats(10, 10, 60, 60))),
		plusRecord(0x402B, 0, nil),
		plusRecord(0x4032, 0x0100, floats(0, 100, 100, 100)),
		plusRecord(0x400A, 0x8000, Grpprl(asColor(255, 0, 255), i32s(1), floats(0, 100, 400, 100))),
		plusRecord(0x4031, 0, nil),
		plusRecord(0x401C, 0x8004, Grpprl(asColor(0, 0, 0), i32s(6, 4), floats(200, 120, 100, 30), utf16Bytes("Plus"))),
		plusRecord(0x401A, 5, Grpprl(i32s(0, 2), floats(0, 0, 2, 2), floats(340, 10, 40, 40))),
	)
	black := emfRecord(emrCreateBrushIndirect, append(i32s(1, 0), append(colorRefBytes(0, 0, 0), i32s(0)...)...))
	cyan := emfRecord(emrCreateBrushIndirect, append(i32s(2, 0), append(colorRefBytes(0, 255, 255), i32s(0)...)...))
	recs := Grpprl(
		comment(plusRecs),
		black, emfRecord(emrSelectObject, i32s(1)), emfRecord(emrRectangle, i32s(0, 0, 400, 200)),
		comment(plusRecord(0x4004, 0, nil)),
		cyan, emfRecord(emrSelectObject, i32s(2)), emfRecord(emrSelectObject, i32s(0x80000008)), emfRecord(emrRectangle, i32s(350, 150, 390, 190)),
		comment(plusRecord(0x4002, 0, nil)),
		emfRecord(emrEOF, i32s(0, 0, 20)),
	)
	return append(emfRecord(emrHeader, header[8:]), recs...)
}

// utf16Bytes is a string's UTF-16 code units.
func utf16Bytes(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}
