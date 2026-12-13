package confined

import (
	"encoding/binary"
	"fmt"
	"image"
	"math"
	"slices"
)

// canvas is the picture a texture is drawn into: eight bits a channel,
// or, for a format of light (half or full floats, BC6H), linear light
// tone mapped when done.
type canvas struct {
	w, h  int
	img   *image.NRGBA
	light floatPicture
}

func newCanvas(w, h int, hdr bool) canvas {
	c := canvas{w: w, h: h}
	if hdr {
		c.light = floatPicture{w: w, h: h, rgb: make([]float32, 3*w*h), alpha: make([]float32, w*h)}
		return c
	}
	c.img = image.NewNRGBA(image.Rect(0, 0, w, h))
	return c
}

// set draws texel (x, y), RGBA in 0..1 (or light, unbounded).
func (c canvas) set(x, y int, p [4]float32) {
	i := y*c.w + x
	if c.img == nil {
		copy(c.light.rgb[3*i:], p[:3])
		c.light.alpha[i] = p[3]
		return
	}
	copy(c.img.Pix[4*i:], []uint8{unitByte(p[0]), unitByte(p[1]), unitByte(p[2]), unitByte(p[3])})
}

// picture is what was drawn, tone mapped where it is light.
func (c canvas) picture() image.Image {
	if c.img != nil {
		return c.img
	}
	return c.light.toneMapped()
}

// blockFormat is a format of 4 x 4 texel blocks: its block's bytes,
// whether it holds light, and how a block decodes into its 16 texels,
// row by row (RGBA in 0..1, or light).
type blockFormat struct {
	bytes  int
	hdr    bool
	decode func(block []byte, out *[16][4]float32)
}

// The block formats: BC1 to BC7, BC4's and BC5's signed variants, and
// BC6H's unsigned and signed.
var (
	formatBC1  = byteBlocks(8, func(b []byte, o *[16][4]uint8) { decodeBC1(b, punchThroughBlock, o) })
	formatBC2  = byteBlocks(16, decodeBC2)
	formatBC3  = byteBlocks(16, decodeBC3)
	formatBC7  = byteBlocks(16, decodeBC7)
	formatBC4  = rgtcBlocks(1, unsignedChannel)
	formatBC4S = rgtcBlocks(1, signedChannel)
	formatBC5  = rgtcBlocks(2, unsignedChannel)
	formatBC5S = rgtcBlocks(2, signedChannel)
	formatBC6U = bc6Blocks(unsignedChannel)
	formatBC6S = bc6Blocks(signedChannel)

	formatETC2     = byteBlocks(8, func(b []byte, o *[16][4]uint8) { decodeETC2(b, opaqueBlock, o) })
	formatETC2A1   = byteBlocks(8, func(b []byte, o *[16][4]uint8) { decodeETC2(b, punchThroughBlock, o) })
	formatETC2EAC  = byteBlocks(16, decodeETC2Alpha)
	formatEACR11   = eacBlocks(1, unsignedChannel)
	formatEACR11S  = eacBlocks(1, signedChannel)
	formatEACRG11  = eacBlocks(2, unsignedChannel)
	formatEACRG11S = eacBlocks(2, signedChannel)
)

// decodeETC2Alpha decodes an ETC2 block with EAC alpha: the alpha
// block, then the colour block.
func decodeETC2Alpha(b []byte, out *[16][4]uint8) {
	decodeETC2(b[8:], opaqueBlock, out)
	var alpha [16]float32
	decodeEAC(b, eacAlpha, &alpha)
	for t := range 16 {
		out[t][3] = unitByte(alpha[t])
	}
}

// byteBlocks are blocks decoding to eight-bit RGBA.
func byteBlocks(n int, decode func([]byte, *[16][4]uint8)) blockFormat {
	return blockFormat{bytes: n, decode: func(b []byte, out *[16][4]float32) {
		var px [16][4]uint8
		decode(b, &px)
		for t, p := range px {
			for k, v := range p {
				out[t][k] = float32(float32(v) / 255)
			}
		}
	}}
}

// blockAlpha is whether a colour block is opaque, or punch-through: a
// block whose texels may be transparent black.
type blockAlpha uint8

// The two alphas of a colour block.
const (
	opaqueBlock blockAlpha = iota
	punchThroughBlock
)

// channelSign is whether a channel holds unsigned values, 0..1, or
// signed ones, -1..1.
type channelSign uint8

// The two signs.
const (
	unsignedChannel channelSign = iota
	signedChannel
)

// rgtcBlocks are BC4 (one channel, shown grey) or BC5 (two, shown red
// and green) blocks.
func rgtcBlocks(channels int, sign channelSign) blockFormat {
	return channelBlocks(channels, sign, func(b []byte, out *[16]float32) { decodeBC4(b, sign, out) })
}

// eacBlocks are EAC blocks of one 11-bit channel (shown grey) or two
// (shown red and green).
func eacBlocks(channels int, sign channelSign) blockFormat {
	return channelBlocks(channels, sign, func(b []byte, out *[16]float32) { decodeEAC(b, eac11Of(sign), out) })
}

// channelBlocks are blocks of one or two channels, each eight bytes
// decode decodes: one shown grey, two red and green; a signed channel
// shows -1..1 as 0..1.
func channelBlocks(channels int, sign channelSign, decode func([]byte, *[16]float32)) blockFormat {
	return blockFormat{bytes: 8 * channels, decode: func(b []byte, out *[16][4]float32) {
		var ch [2][16]float32
		for k := range ch[:channels] {
			decode(b[8*k:], &ch[k])
			if sign == signedChannel {
				for t, v := range ch[k] {
					ch[k][t] = float32(float32(v+1) / 2)
				}
			}
		}
		for t := range 16 {
			out[t] = [4]float32{ch[0][t], ch[1][t], 0, 1}
			if channels == 1 {
				out[t] = [4]float32{ch[0][t], ch[0][t], ch[0][t], 1}
			}
		}
	}}
}

// bc6Blocks are BC6H blocks of light, opaque.
func bc6Blocks(sign channelSign) blockFormat {
	return blockFormat{bytes: 16, hdr: true, decode: func(b []byte, out *[16][4]float32) {
		var light [16][3]float32
		decodeBC6(b, sign, &light)
		for t, p := range light {
			out[t] = [4]float32{p[0], p[1], p[2], 1}
		}
	}}
}

// levelBytes is the bytes the blocks of a w x h level take.
func (f blockFormat) levelBytes(w, h int) int {
	return (w + 3) / 4 * ((h + 3) / 4) * f.bytes
}

// draw decodes a w x h level of blocks, row by row, from data.
func (f blockFormat) draw(data []byte, w, h int) (image.Image, error) {
	if n := f.levelBytes(w, h); len(data) < n {
		return nil, fmt.Errorf("%w: %d bytes of blocks, want %d", ErrDamaged, len(data), n)
	}
	c := newCanvas(w, h, f.hdr)
	bw := (w + 3) / 4
	var texels [16][4]float32
	for by := range (h + 3) / 4 {
		for bx := range bw {
			at := (by*bw + bx) * f.bytes
			f.decode(data[at:at+f.bytes], &texels)
			for t, p := range texels {
				if x, y := 4*bx+t%4, 4*by+t/4; x < w && y < h {
					c.set(x, y, p)
				}
			}
		}
	}
	return c.picture(), nil
}

// levelFormat is how a texture format's level draws, w x h texels from
// data,
// and the bytes a w x h level takes.
type levelFormat interface {
	draw(data []byte, w, h int) (image.Image, error)
	levelBytes(w, h int) int
}

// texelFormat is a format of whole texels: its bytes, whether it holds
// light, and a texel's RGBA (0..1, or light).
type texelFormat struct {
	bytes int
	hdr   bool
	texel func(b []byte) [4]float32
}

// levelBytes is the bytes a w x h level of packed rows takes.
func (f texelFormat) levelBytes(w, h int) int { return w * h * f.bytes }

// draw decodes a w x h level of texels, rows packed, from data.
func (f texelFormat) draw(data []byte, w, h int) (image.Image, error) {
	if n := f.levelBytes(w, h); len(data) < n {
		return nil, fmt.Errorf("%w: %d bytes of texels, want %d", ErrDamaged, len(data), n)
	}
	c := newCanvas(w, h, f.hdr)
	for y := range h {
		for x := range w {
			at := (y*w + x) * f.bytes
			c.set(x, y, f.texel(data[at:at+f.bytes]))
		}
	}
	return c.picture(), nil
}

// masks is a texel of bits bits holding each channel under a mask (red,
// green, blue, alpha; a zero mask a missing channel, alpha then opaque),
// red alone shown grey where luminance.
func masks(bits int, m [4]uint32, luminance bool) texelFormat {
	return texelFormat{bytes: bits / 8, texel: func(b []byte) [4]float32 {
		v := uint32(0)
		for _, c := range slices.Backward(b) {
			v = v<<8 | uint32(c)
		}
		var p [4]float32
		for k, mask := range m {
			if mask == 0 {
				continue
			}
			shift := 0
			for mask>>shift&1 == 0 {
				shift++
			}
			p[k] = float32(float64(v&mask>>shift) / float64(mask>>shift))
		}
		if m[3] == 0 {
			p[3] = 1
		}
		if luminance {
			p[1], p[2] = p[0], p[0]
		}
		return p
	}}
}

// The texel formats of numbers: channels of unsigned bytes or 16 bits,
// halves or floats, each in the order red, green, blue, alpha, a
// missing colour 0 and a missing alpha opaque; a single channel shows
// grey where grey.
func unormTexels(channels, size int, grey bool) texelFormat {
	return numberTexels(channels, size, false, grey, func(b []byte) float32 {
		if size == 1 {
			return float32(float32(b[0]) / 255)
		}
		return float32(float32(binary.LittleEndian.Uint16(b)) / 65535)
	})
}

func floatTexels(channels, size int) texelFormat {
	return numberTexels(channels, size, true, false, func(b []byte) float32 {
		if size == 2 {
			return halfToFloat(binary.LittleEndian.Uint16(b))
		}
		return math.Float32frombits(binary.LittleEndian.Uint32(b))
	})
}

func numberTexels(channels, size int, hdr, grey bool, value func([]byte) float32) texelFormat {
	return texelFormat{bytes: channels * size, hdr: hdr, texel: func(b []byte) [4]float32 {
		p := [4]float32{0, 0, 0, 1}
		for k := range channels {
			p[k] = value(b[k*size:])
		}
		if grey && channels == 1 {
			p[1], p[2] = p[0], p[0]
		}
		return p
	}}
}
