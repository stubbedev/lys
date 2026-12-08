package imagedecodetest

import (
	"encoding/binary"
	"fmt"
	"image"
	"strings"

	"github.com/stubbedev/lys/lib/intconv"
)

// SGI is an SGI image of w x h pixels of planes channels (each plane's
// values row by row, top row first) of bpc bytes, run-length encoded
// where rle.
func SGI(w, h, bpc int, rle bool, planes ...[]uint16) []byte {
	be := binary.BigEndian
	head := make([]byte, 512)
	be.PutUint16(head, 474)
	if rle {
		head[2] = 1
	}
	head[3] = intconv.Must[byte](bpc)
	be.PutUint16(head[4:], 3)
	be.PutUint16(head[6:], intconv.Must[uint16](w))
	be.PutUint16(head[8:], intconv.Must[uint16](h))
	be.PutUint16(head[10:], intconv.Must[uint16](len(planes)))
	be.PutUint32(head[16:], uint32(1)<<(8*bpc)-1)
	put := func(out []byte, v uint16) []byte {
		if bpc == 2 {
			return be.AppendUint16(out, v)
		}
		return append(out, intconv.Must[byte](v))
	}
	var rows [][]byte
	for _, plane := range planes {
		for y := h - 1; y >= 0; y-- {
			row := plane[y*w : (y+1)*w]
			if !rle {
				var raw []byte
				for _, v := range row {
					raw = put(raw, v)
				}
				rows = append(rows, raw)
				continue
			}
			var enc []byte
			for x := 0; x < w; {
				n := 1
				for x+n < w && n < 127 && row[x+n] == row[x] {
					n++
				}
				if n >= 2 {
					enc = put(enc, intconv.Must[uint16](n))
					enc = put(enc, row[x])
					x += n
					continue
				}
				start := x
				for x < w && x-start < 127 && (x+1 >= w || row[x+1] != row[x]) {
					x++
				}
				if x == start {
					x++
				}
				enc = put(enc, intconv.Must[uint16](0x80|(x-start)))
				for _, v := range row[start:x] {
					enc = put(enc, v)
				}
			}
			rows = append(rows, put(enc, 0))
		}
	}
	out := head
	if rle {
		at := 512 + 8*len(rows)
		var offsets, lengths []byte
		for _, r := range rows {
			offsets = be.AppendUint32(offsets, intconv.Must[uint32](at))
			lengths = be.AppendUint32(lengths, intconv.Must[uint32](len(r)))
			at += len(r)
		}
		out = append(append(out, offsets...), lengths...)
	}
	for _, r := range rows {
		out = append(out, r...)
	}
	return out
}

// PCX is a run-length encoded PCX image of w x h pixels of bits a pixel
// in planes, each plane's line of stride bytes, value giving pixel
// (x, y)'s value in a plane; its header palette, and a trailing palette
// of 256 colours where there is one.
func PCX(w, h, bits, planes int, value func(x, y, plane int) int, header, trailing [][3]byte) []byte {
	le := binary.LittleEndian
	stride := (w*bits + 15) / 16 * 2
	head := make([]byte, 128)
	head[0], head[1], head[2], head[3] = 0x0a, 5, 1, intconv.Must[byte](bits)
	le.PutUint16(head[8:], intconv.Must[uint16](w-1))
	le.PutUint16(head[10:], intconv.Must[uint16](h-1))
	for i, c := range header {
		copy(head[16+3*i:], c[:])
	}
	head[65] = intconv.Must[byte](planes)
	le.PutUint16(head[66:], intconv.Must[uint16](stride))
	out := head
	for y := range h {
		line := make([]byte, planes*stride)
		for p := range planes {
			for x := range w {
				v := value(x, y, p)
				shift := 8 - bits - (x*bits)%8
				line[p*stride+x*bits/8] |= intconv.Must[byte](v << shift & 0xff)
			}
		}
		for i := 0; i < len(line); {
			n := 1
			for i+n < len(line) && n < 63 && line[i+n] == line[i] {
				n++
			}
			if n > 1 || line[i] >= 0xc0 {
				out = append(out, intconv.Must[byte](0xc0|n), line[i])
			} else {
				out = append(out, line[i])
			}
			i += n
		}
	}
	if trailing != nil {
		out = append(out, 0x0c)
		for _, c := range trailing {
			out = append(out, c[:]...)
		}
	}
	return out
}

// XBM is an X bitmap of w x h pixels, set saying which are set: of
// bytes, or (where short) X10's shorts.
func XBM(w, h int, short bool, set func(x, y int) bool) []byte {
	unit, kind := 8, "char"
	if short {
		unit, kind = 16, "short"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "#define test_width %d\n#define test_height %d\nstatic %s test_bits[] = {\n", w, h, kind)
	for y := range h {
		for x0 := 0; x0 < w; x0 += unit {
			v := 0
			for k := range unit {
				if x0+k < w && set(x0+k, y) {
					v |= 1 << k
				}
			}
			fmt.Fprintf(&b, " 0x%0*x,", unit/4, v)
		}
		b.WriteString("\n")
	}
	b.WriteString("};\n")
	return []byte(b.String())
}

// XPM is an X pixmap (version 3) of colours (each its characters and
// definition) and rows of those characters.
func XPM(colours [][2]string, rows ...string) []byte {
	cpp := len(colours[0][0])
	var b strings.Builder
	b.WriteString("/* XPM */\nstatic char *test[] = {\n/* columns rows colors chars-per-pixel */\n")
	fmt.Fprintf(&b, "\"%d %d %d %d \",\n", len(rows[0])/cpp, len(rows), len(colours), cpp)
	for _, c := range colours {
		fmt.Fprintf(&b, "\"%s %s\",\n", c[0], c[1])
	}
	b.WriteString("/* pixels */\n")
	for i, r := range rows {
		sep := ","
		if i == len(rows)-1 {
			sep = ""
		}
		fmt.Fprintf(&b, "\"%s\"%s\n", r, sep)
	}
	b.WriteString("};\n")
	return []byte(b.String())
}

// QOI is img as a QOI image of four channels, as the reference encoder
// writes it: runs, then indices of seen colours, then differences, then
// literal colours.
func QOI(img *image.NRGBA) []byte {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	out := []byte("qoif")
	out = binary.BigEndian.AppendUint32(out, intconv.Must[uint32](w))
	out = binary.BigEndian.AppendUint32(out, intconv.Must[uint32](h))
	out = append(out, 4, 0)
	var seen [64][4]byte
	prev := [4]byte{0, 0, 0, 255}
	run := 0
	for i := 0; i < len(img.Pix); i += 4 {
		var px [4]byte
		copy(px[:], img.Pix[i:i+4])
		if px == prev {
			run++
			if run == 62 || i+4 == len(img.Pix) {
				out = append(out, intconv.Must[byte](0xc0|(run-1)))
				run = 0
			}
			continue
		}
		if run > 0 {
			out = append(out, intconv.Must[byte](0xc0|(run-1)))
			run = 0
		}
		hash := (int(px[0])*3 + int(px[1])*5 + int(px[2])*7 + int(px[3])*11) % 64
		switch {
		case seen[hash] == px:
			out = append(out, intconv.Must[byte](hash))
		case px[3] != prev[3]:
			out = append(out, 0xff, px[0], px[1], px[2], px[3])
		default:
			dr, dg, db := int(int8(px[0]-prev[0])), int(int8(px[1]-prev[1])), int(int8(px[2]-prev[2])) //nolint:gosec // wrapped differences
			drg, dbg := dr-dg, db-dg
			switch {
			case dr >= -2 && dr <= 1 && dg >= -2 && dg <= 1 && db >= -2 && db <= 1:
				out = append(out, intconv.Must[byte](0x40|(dr+2)<<4|(dg+2)<<2|(db+2)))
			case dg >= -32 && dg <= 31 && drg >= -8 && drg <= 7 && dbg >= -8 && dbg <= 7:
				out = append(out, intconv.Must[byte](0x80|(dg+32)), intconv.Must[byte]((drg+8)<<4|(dbg+8)))
			default:
				out = append(out, 0xfe, px[0], px[1], px[2])
			}
		}
		seen[hash] = px
		prev = px
	}
	return append(out, 0, 0, 0, 0, 0, 0, 0, 1)
}
