// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package png

import (
	"image"
	"image/color"
)

// pixels is the layout of a decoded image's pixels, one for each type
// of image a decode gives.
type pixels int

const (
	gray pixels = iota
	gray16
	paletted
	rgba
	nrgba
	rgba64
	nrgba64
)

// bytes is what a pixel takes.
func (p pixels) bytes() int {
	switch p {
	case gray, paletted:
		return 1
	case gray16:
		return 2
	case rgba, nrgba:
		return 4
	}
	return 8
}

// scaled is the layout an image of layout p is scaled down to.
func (p pixels) scaled() pixels {
	if p == gray || p == gray16 {
		return gray
	}
	return rgba
}

// image is the width x height image of layout p whose pixels are pix.
func (p pixels) image(pix []byte, width, height int, palette color.Palette) image.Image {
	stride, rect := width*p.bytes(), image.Rect(0, 0, width, height)
	switch p {
	case gray:
		return &image.Gray{Pix: pix, Stride: stride, Rect: rect}
	case gray16:
		return &image.Gray16{Pix: pix, Stride: stride, Rect: rect}
	case paletted:
		return &image.Paletted{Pix: pix, Stride: stride, Rect: rect, Palette: palette}
	case rgba:
		return &image.RGBA{Pix: pix, Stride: stride, Rect: rect}
	case nrgba:
		return &image.NRGBA{Pix: pix, Stride: stride, Rect: rect}
	case rgba64:
		return &image.RGBA64{Pix: pix, Stride: stride, Rect: rect}
	}
	return &image.NRGBA64{Pix: pix, Stride: stride, Rect: rect}
}

// wire is how a file stores its pixels, and the layout they decode to.
type wire struct {
	bitsPerPixel int
	pixels       pixels
}

// rowSize is the bytes a row of width pixels takes in the file: the +1
// is for the per-row filter type, its first byte.
func (w wire) rowSize(width int) int { return 1 + (w.bitsPerPixel*width+7)/8 }

// wire is how d's file stores its pixels.
func (d *decoder) wire() wire {
	switch d.cb {
	case cbG1, cbG2, cbG4, cbG8:
		if d.useTransparent {
			return wire{d.depth, nrgba}
		}
		return wire{d.depth, gray}
	case cbGA8:
		return wire{16, nrgba}
	case cbTC8:
		if d.useTransparent {
			return wire{24, nrgba}
		}
		return wire{24, rgba}
	case cbP1, cbP2, cbP4, cbP8:
		return wire{d.depth, paletted}
	case cbTCA8:
		return wire{32, nrgba}
	case cbG16:
		if d.useTransparent {
			return wire{16, nrgba64}
		}
		return wire{16, gray16}
	case cbGA16:
		return wire{32, nrgba64}
	case cbTC16:
		if d.useTransparent {
			return wire{48, nrgba64}
		}
		return wire{48, rgba64}
	}
	return wire{64, nrgba64}
}

// expand converts a row from the file's bytes, src, to the pixels dst
// holds, one row of the layout d.wire names.
func (d *decoder) expand(dst, src []byte) {
	t := &d.transparent
	switch d.cb {
	case cbG1, cbG2, cbG4:
		scale := 0xff / (1<<d.depth - 1)
		if !d.useTransparent {
			for x := range dst {
				dst[x] = d.sample(src, x) * uint8(scale)
			}
			return
		}
		for x := range len(dst) / 4 {
			y := d.sample(src, x) * uint8(scale)
			putNRGBA(dst[4*x:], y, y, y, opaqueUnless(y == t[1]))
		}
	case cbG8:
		if !d.useTransparent {
			copy(dst, src)
			return
		}
		for x, y := range src {
			putNRGBA(dst[4*x:], y, y, y, opaqueUnless(y == t[1]))
		}
	case cbGA8:
		for x := range len(dst) / 4 {
			y := src[2*x]
			putNRGBA(dst[4*x:], y, y, y, src[2*x+1])
		}
	case cbTC8:
		for x := range len(dst) / 4 {
			s := src[3*x:][:3]
			clear := d.useTransparent && s[0] == t[1] && s[1] == t[3] && s[2] == t[5]
			putNRGBA(dst[4*x:], s[0], s[1], s[2], opaqueUnless(clear))
		}
	case cbP1, cbP2, cbP4:
		for x := range dst {
			dst[x] = d.sample(src, x)
		}
		d.growPalette(dst)
	case cbP8:
		copy(dst, src)
		d.growPalette(dst)
	case cbTCA8, cbTCA16:
		copy(dst, src)
	case cbG16:
		if !d.useTransparent {
			copy(dst, src)
			return
		}
		for x := range len(dst) / 8 {
			y := src[2*x:][:2]
			alpha := opaqueUnless(y[0] == t[0] && y[1] == t[1])
			putNRGBA64(dst[8*x:], y, y, y, alpha, alpha)
		}
	case cbGA16:
		for x := range len(dst) / 8 {
			s := src[4*x:][:4]
			putNRGBA64(dst[8*x:], s[:2], s[:2], s[:2], s[2], s[3])
		}
	case cbTC16:
		for x := range len(dst) / 8 {
			s := src[6*x:][:6]
			alpha := opaqueUnless(d.useTransparent && [6]byte(s) == *t)
			putNRGBA64(dst[8*x:], s[:2], s[2:4], s[4:], alpha, alpha)
		}
	}
}

// sample is the value of pixel x of a row of 1, 2 or 4 bits a pixel, the
// leftmost in a byte's high bits.
func (d *decoder) sample(row []byte, x int) uint8 {
	bit := x * d.depth
	return row[bit>>3] << (bit & 7) >> (8 - d.depth)
}

// growPalette extends the palette over the largest of a row's indices,
// into the opaque black parsePLTE filled it up with.
func (d *decoder) growPalette(row []byte) {
	if len(d.palette) == 256 {
		return
	}
	for _, index := range row {
		if len(d.palette) <= int(index) {
			d.palette = d.palette[:int(index)+1]
		}
	}
}

func opaqueUnless(transparent bool) uint8 {
	if transparent {
		return 0
	}
	return 0xff
}

func putNRGBA(dst []byte, r, g, b, a uint8) {
	dst = dst[:4]
	dst[0], dst[1], dst[2], dst[3] = r, g, b, a
}

// putNRGBA64 stores a pixel of big-endian 16-bit channels, as the file
// and image.NRGBA64 both hold them.
func putNRGBA64(dst, r, g, b []byte, aHigh, aLow uint8) {
	dst = dst[:8]
	dst[0], dst[1] = r[0], r[1]
	dst[2], dst[3] = g[0], g[1]
	dst[4], dst[5] = b[0], b[1]
	dst[6], dst[7] = aHigh, aLow
}
