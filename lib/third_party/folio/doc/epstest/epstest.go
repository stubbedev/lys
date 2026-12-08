// Package epstest writes EPS files for tests: DOS EPS files carrying a
// TIFF or a Windows Metafile preview, and EPSI files carrying a bitmap.
package epstest

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"strings"

	"golang.org/x/image/tiff"

	"github.com/stubbedev/lys/lib/intconv"
)

// postscript is the PostScript a preview stands for.
const postscript = "%!PS-Adobe-3.0 EPSF-3.0\n%%BoundingBox: 0 0 64 32\n0 0 moveto 64 32 lineto stroke\nshowpage\n"

// DOS is a DOS EPS file carrying a TIFF preview w by h of one colour,
// or, where wmf is set, that metafile as its preview.
func DOS(w, h int, c color.NRGBA, wmf []byte) []byte {
	var preview []byte
	if wmf == nil {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
		var b bytes.Buffer
		if err := tiff.Encode(&b, img, nil); err != nil {
			panic(err)
		}
		preview = b.Bytes()
	} else {
		preview = wmf
	}
	le := binary.LittleEndian
	head := []byte("\xc5\xd0\xd3\xc6")
	u32 := func(v int) { head = le.AppendUint32(head, intconv.Must[uint32](v)) }
	psAt, previewAt := 30, 30+len(postscript)
	u32(psAt)
	u32(len(postscript))
	if wmf != nil {
		u32(previewAt)
		u32(len(preview))
		u32(0)
		u32(0)
	} else {
		u32(0)
		u32(0)
		u32(previewAt)
		u32(len(preview))
	}
	head = append(head, 0xFF, 0xFF)
	return append(append(head, postscript...), preview...)
}

// EPSI is an EPSI file carrying a 1-bit bitmap w by h, its left half
// black and its right half white.
func EPSI(w, h int) []byte {
	var b strings.Builder
	b.WriteString("%!PS-Adobe-3.0 EPSF-3.0\n%%BoundingBox: 0 0 " + fmt.Sprint(w, " ", h) + "\n%%EndComments\n")
	rowBytes := (w + 7) / 8
	fmt.Fprintf(&b, "%%%%BeginPreview: %d %d 1 %d\n", w, h, h)
	for range h {
		row := make([]byte, rowBytes)
		for x := range w / 2 {
			row[x/8] |= 0x80 >> (x % 8)
		}
		fmt.Fprintf(&b, "%%%X\n", row)
	}
	b.WriteString("%%EndPreview\n0 0 moveto showpage\n")
	return []byte(b.String())
}

// Plain is PostScript carrying no preview.
func Plain() []byte { return []byte(postscript) }
