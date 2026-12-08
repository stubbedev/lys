// Package metafiletest writes small WMF and EMF metafiles for tests.
package metafiletest

import (
	"encoding/binary"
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
