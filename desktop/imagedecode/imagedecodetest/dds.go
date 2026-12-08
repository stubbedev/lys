package imagedecodetest

import "encoding/binary"

// DDSFormat is a DirectDraw Surface's pixel format: a four-character
// code (with DXGI the format a DX10 header names, where it is "DX10"),
// or the flags, bits and masks (red, green, blue, alpha) of texels.
type DDSFormat struct {
	FourCC string
	DXGI   uint32
	Flags  uint32
	Bits   uint32
	Masks  [4]uint32
}

// DDS is a w x h DirectDraw Surface of format holding surface, its
// largest level (and whatever follows it).
func DDS(w, h int, format DDSFormat, surface []byte) []byte {
	le := binary.LittleEndian
	out := []byte("DDS ")
	header := make([]byte, 124)
	le.PutUint32(header, 124)
	le.PutUint32(header[4:], 0x1007)
	le.PutUint32(header[8:], uint32(h))  //nolint:gosec // a test picture's size
	le.PutUint32(header[12:], uint32(w)) //nolint:gosec // a test picture's size
	pf := header[72:104]
	le.PutUint32(pf, 32)
	flags := format.Flags
	if format.FourCC != "" {
		flags |= 0x4
		copy(pf[8:], format.FourCC)
	}
	le.PutUint32(pf[4:], flags)
	le.PutUint32(pf[12:], format.Bits)
	for k, m := range format.Masks {
		le.PutUint32(pf[16+4*k:], m)
	}
	le.PutUint32(header[104:], 0x1000)
	out = append(out, header...)
	if format.FourCC == "DX10" {
		dx10 := make([]byte, 20)
		le.PutUint32(dx10, format.DXGI)
		le.PutUint32(dx10[4:], 3)
		le.PutUint32(dx10[12:], 1)
		out = append(out, dx10...)
	}
	return append(out, surface...)
}

// BitBlock is a texture block written field by field, each field's
// lowest bit first, from the block's first bit.
type BitBlock struct {
	bytes []byte
	at    int
}

// NewBitBlock is an empty block of n bytes.
func NewBitBlock(n int) *BitBlock { return &BitBlock{bytes: make([]byte, n)} }

// Put writes the bits low bits of v next.
func (b *BitBlock) Put(bits int, v int) *BitBlock {
	for i := range bits {
		if v>>i&1 != 0 {
			b.bytes[(b.at+i)>>3] |= 1 << ((b.at + i) & 7)
		}
	}
	b.at += bits
	return b
}

// PutAt writes the bits low bits of v from bit offset on, the next
// write going on after them.
func (b *BitBlock) PutAt(offset, bits, v int) *BitBlock {
	b.at = offset
	return b.Put(bits, v)
}

// Bytes is the block, its bits written so far.
func (b *BitBlock) Bytes() []byte { return b.bytes }
