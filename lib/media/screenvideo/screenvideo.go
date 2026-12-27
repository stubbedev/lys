// Package screenvideo decodes Flash Screen Video, versions 1 and 2, the
// screen captures of FLV files (codec IDs 3 and 6): a grid of zlib blocks,
// of which a packet carries those that changed. It follows the SWF File
// Format Specification 19, chapter 14 and appendix C, and what FFmpeg makes
// of a stream where that leaves a choice open.
//
// What a packet inflates to is bounded by the picture it states, of at most
// screenhead.MaxSide pixels a side; a damaged packet fails with
// screenhead.ErrInvalid.
package screenvideo

import (
	"encoding/binary"
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/media/screenvideo/screenhead"
)

const (
	blockSizeBytes = 2
	bytesPerPixel  = 3
	bytesPerRGBA   = 4
	opaque         = 0xff << 24
)

// Decoder decodes the packets of one stream, in order, onto the picture it
// keeps. It belongs to one goroutine.
type Decoder struct {
	head    screenhead.Head
	picture *image.RGBA
	// started is set while the picture is one that inter frames apply to.
	started  bool
	inflater inflater
	// pixels is what a block of version 1 inflates into.
	pixels []byte
	// v2 is what version 2 keeps, nil in version 1.
	v2 *version2
}

// NewDecoder makes a decoder of version 1.
func NewDecoder() *Decoder { return &Decoder{} }

// NewDecoder2 makes a decoder of version 2.
func NewDecoder2() *Decoder { return &Decoder{v2: newVersion2()} }

// Picture is the picture as of the last packet, opaque and not to be written
// to, which the next packet changes; nil before the first keyframe.
func (d *Decoder) Picture() *image.RGBA { return d.picture }

// Decode applies packet to the picture. key is set for a keyframe, the only
// packet that may change the size of the picture or of its blocks. A packet
// that fails leaves the blocks before the damage drawn; after a keyframe
// that fails every packet does until the next one.
func (d *Decoder) Decode(packet []byte, key bool) error {
	if err := d.decode(packet, key); err != nil {
		return fmt.Errorf("screenvideo: packet of %d bytes: %w", len(packet), err)
	}
	return nil
}

func (d *Decoder) decode(packet []byte, key bool) error {
	head, err := screenhead.Parse(packet)
	if err != nil {
		return err
	}
	switch {
	case key:
		d.started = false
		if head != d.head {
			d.resize(head)
		}
	case !d.started:
		return fmt.Errorf("%w: an inter frame with no keyframe before it", screenhead.ErrInvalid)
	case head != d.head:
		return fmt.Errorf("%w: an inter frame of %+v in a stream of %+v", screenhead.ErrInvalid, head, d.head)
	}
	body := packet[screenhead.Size:]
	if d.v2 != nil {
		err = d.decode2(body, key)
	} else {
		_, err = d.eachBlock(body, d.drawBlock)
	}
	if err != nil {
		return err
	}
	d.started = true
	return nil
}

func (d *Decoder) resize(h screenhead.Head) {
	d.head = h
	d.picture = image.NewRGBA(image.Rect(0, 0, h.Width, h.Height))
	for i := bytesPerRGBA - 1; i < len(d.picture.Pix); i += bytesPerRGBA {
		d.picture.Pix[i] = 0xff
	}
	if d.v2 != nil {
		d.v2.resize(h)
		return
	}
	d.pixels = make([]byte, min(h.BlockWidth, h.Width)*min(h.BlockHeight, h.Height)*bytesPerPixel)
}

// block is a block of the grid, or some of its rows: where in the grid it
// is, and the pixels it covers, y counted from the bottom of the picture.
type block struct {
	column, row         int
	x, y, width, height int
}

// size is how many bytes the block is in B, G and R.
func (b block) size() int { return b.width * b.height * bytesPerPixel }

// eachBlock calls draw with each block of the grid that has data in b, and
// returns what of b follows the last block.
func (d *Decoder) eachBlock(b []byte, draw func(block, []byte) error) ([]byte, error) {
	h, at := d.head, block{}
	for at.y < h.Height {
		at.height = min(h.BlockHeight, h.Height-at.y)
		for at.column, at.x = 0, 0; at.x < h.Width; at.column, at.x = at.column+1, at.x+h.BlockWidth {
			at.width = min(h.BlockWidth, h.Width-at.x)
			data, rest, err := takeBlock(b)
			if err == nil && len(data) > 0 {
				err = draw(at, data)
			}
			if err != nil {
				return nil, fmt.Errorf("block %d,%d: %w", at.column, at.row, err)
			}
			b = rest
		}
		at.row, at.y = at.row+1, at.y+h.BlockHeight
	}
	return b, nil
}

// takeBlock splits b after the data whose size its first two bytes are.
func takeBlock(b []byte) (data, rest []byte, err error) {
	if len(b) < blockSizeBytes {
		return nil, nil, fmt.Errorf("%w: the packet ends before it", screenhead.ErrInvalid)
	}
	size := int(binary.BigEndian.Uint16(b))
	b = b[blockSizeBytes:]
	if size > len(b) {
		return nil, nil, fmt.Errorf("%w: %d bytes of data where the packet has %d left", screenhead.ErrInvalid, size, len(b))
	}
	return b[:size], b[size:], nil
}

func (d *Decoder) drawBlock(at block, data []byte) error {
	pixels := d.pixels[:at.size()]
	if err := d.inflater.exactly(pixels, data, nil); err != nil {
		return err
	}
	drawBGR(d.picture, at, pixels)
	return nil
}

// rowOf is row y of at in p, counted from the bottom.
func rowOf(p *image.RGBA, at block, y int) []byte {
	return p.Pix[p.PixOffset(at.x, p.Rect.Dy()-1-at.y-y):][:at.width*bytesPerRGBA]
}

// drawBGR draws at into p from its pixels, the bottom row first.
func drawBGR(p *image.RGBA, at block, pixels []byte) {
	for y := range at.height {
		row := rowOf(p, at, y)
		for len(row) >= bytesPerRGBA && len(pixels) >= bytesPerPixel {
			binary.LittleEndian.PutUint32(row, fromBGR(pixels))
			row, pixels = row[bytesPerRGBA:], pixels[bytesPerPixel:]
		}
	}
}

// fromBGR is the first pixel of b as four bytes of the picture, read as a
// little-endian number.
func fromBGR(b []byte) uint32 {
	_ = b[bytesPerPixel-1]
	return uint32(b[2]) | uint32(b[1])<<8 | uint32(b[0])<<16 | opaque
}
