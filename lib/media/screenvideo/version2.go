package screenvideo

import (
	"encoding/binary"
	"fmt"
	"image"

	"github.com/stubbedev/lys/lib/media/screenvideo/screenhead"
)

// The flags of a version 2 packet, the byte after its head.
const (
	hasPalette     = 1 << 0
	hasInterBlocks = 1 << 1
)

// The IMAGEFORMAT byte a version 2 block opens with.
const (
	primedByKeyframe = 1 << 0
	primedByBlock    = 1 << 1
	hasRows          = 1 << 2
	depthShift       = 3
	depthMask        = 3

	depth24     = 0
	depthHybrid = 2
)

const (
	paletteSize = 128
	// wideColour marks the first byte of a 15-bit colour, which a byte with
	// the bit clear is an index into the palette instead of.
	wideColour = 0x80
)

// version2 is what the blocks of version 2 are made from beside the picture.
type version2 struct {
	// palette holds pixels as fromBGR makes them.
	palette [paletteSize]uint32
	entries [paletteSize * bytesPerPixel]byte
	// keyframe is the picture as of the last keyframe, whose rows a block
	// that has only some of its own shows; hasKeyframe is set once it is.
	keyframe    *image.RGBA
	hasKeyframe bool
	columns     int
	blocks      []sent
	// keyData and interData hold what each block last inflated to in a
	// keyframe and after it, as slot lays them out.
	keyData, interData []byte
}

// sent is what a block last inflated to, that others are primed by: in a
// keyframe, and in any packet.
type sent struct{ key, last []byte }

func newVersion2() *version2 {
	v := &version2{}
	for i, c := range defaultPalette {
		v.palette[i] = c>>16 | c&0xff00 | c&0xff<<16 | opaque
	}
	return v
}

func (v *version2) resize(h screenhead.Head) {
	v.keyframe, v.hasKeyframe = image.NewRGBA(image.Rect(0, 0, h.Width, h.Height)), false
	v.columns = blocksAlong(h.Width, h.BlockWidth)
	v.blocks = make([]sent, v.columns*blocksAlong(h.Height, h.BlockHeight))
	size := h.Width * h.Height * bytesPerPixel
	v.keyData, v.interData = make([]byte, size), make([]byte, size)
}

func blocksAlong(side, block int) int { return (side + block - 1) / block }

// slot is the part of data, which holds every block in coding order, that is
// the block at's.
func (v *version2) slot(data []byte, at block) []byte {
	start := (at.y*v.keyframe.Rect.Dx() + at.x*at.height) * bytesPerPixel
	return data[start:][:at.size()]
}

func (d *Decoder) decode2(b []byte, key bool) error {
	if len(b) == 0 {
		return fmt.Errorf("%w: no flags after its head", screenhead.ErrInvalid)
	}
	flags, b := b[0], b[1:]
	if flags&hasPalette != 0 {
		data, rest, err := takeBlock(b)
		if err == nil {
			err = d.readPalette(data)
		}
		if err != nil {
			return fmt.Errorf("palette: %w", err)
		}
		b = rest
	}
	draw := d.drawInterBlock
	if key {
		draw = d.drawKeyBlock
	}
	b, err := d.eachBlock(b, draw)
	if err != nil {
		return err
	}
	if key {
		copy(d.v2.keyframe.Pix, d.picture.Pix)
		d.v2.hasKeyframe = true
	}
	if flags&hasInterBlocks != 0 {
		if _, err := d.eachBlock(b, d.drawInterBlock); err != nil {
			return fmt.Errorf("the second image: %w", err)
		}
	}
	return nil
}

func (d *Decoder) readPalette(data []byte) error {
	v := d.v2
	if err := d.inflater.exactly(v.entries[:], data, nil); err != nil {
		return err
	}
	for i := range v.palette {
		v.palette[i] = fromBGR(v.entries[i*bytesPerPixel:])
	}
	return nil
}

func (d *Decoder) drawKeyBlock(at block, data []byte) error {
	b := d.v2.blockAt(at.column, at.row)
	got, err := d.drawBlock2(at, data, d.v2.slot(d.v2.keyData, at))
	*b = sent{key: got, last: got}
	return err
}

func (d *Decoder) drawInterBlock(at block, data []byte) error {
	b := d.v2.blockAt(at.column, at.row)
	got, err := d.drawBlock2(at, data, d.v2.slot(d.v2.interData, at))
	b.last = got
	return err
}

func (v *version2) blockAt(column, row int) *sent { return &v.blocks[row*v.columns+column] }

// drawBlock2 draws the block at from data and returns what it inflated to,
// in dst.
func (d *Decoder) drawBlock2(at block, data, dst []byte) ([]byte, error) {
	v := d.v2
	form, data := data[0], data[1:]
	rows := at
	if form&hasRows != 0 {
		var err error
		if rows, data, err = v.takeRows(at, data); err != nil {
			return nil, err
		}
	}
	primer, data, err := v.takePrimer(at, form, data)
	if err != nil {
		return nil, err
	}
	dst = dst[:rows.size()]
	depth := form >> depthShift & depthMask
	switch {
	case depth != depth24 && depth != depthHybrid:
		return nil, fmt.Errorf("%w: colour depth %d", screenhead.ErrInvalid, depth)
	case rows.height == 0:
		dst = nil
	case depth == depth24:
		err = d.inflater.exactly(dst, data, primer)
	default:
		dst, err = d.inflater.upTo(dst, data, primer)
	}
	if err != nil {
		return nil, err
	}
	if rows != at {
		d.showKeyframe(at)
	}
	if depth == depth24 {
		drawBGR(d.picture, rows, dst)
		return dst, nil
	}
	return dst, v.drawHybrid(d.picture, rows, dst)
}

// takeRows reads which rows of at a block has, counted from the bottom.
func (v *version2) takeRows(at block, data []byte) (rows block, rest []byte, err error) {
	if len(data) < 2 {
		return at, nil, fmt.Errorf("%w: %d bytes where its rows belong", screenhead.ErrInvalid, len(data))
	}
	first, count := int(data[0]), int(data[1])
	if first+count > at.height {
		return at, nil, fmt.Errorf("%w: rows %d to %d of %d", screenhead.ErrInvalid, first, first+count, at.height)
	}
	if !v.hasKeyframe {
		return at, nil, fmt.Errorf("%w: some rows alone, with no keyframe for the others", screenhead.ErrInvalid)
	}
	rows = at
	rows.y, rows.height = at.y+first, count
	return rows, data[2:], nil
}

// takePrimer is what the zlib stream of a block of format form goes on from,
// nil for one that starts its own.
func (v *version2) takePrimer(at block, form byte, data []byte) (primer, rest []byte, err error) {
	switch form & (primedByKeyframe | primedByBlock) {
	case 0:
		return nil, data, nil
	case primedByKeyframe:
		primer = v.blockAt(at.column, at.row).key
	case primedByBlock:
		if len(data) < 2 {
			return nil, nil, fmt.Errorf("%w: %d bytes where the block it is primed by belongs", screenhead.ErrInvalid, len(data))
		}
		column, row := int(data[0]), int(data[1])
		if column >= v.columns || row >= len(v.blocks)/v.columns {
			return nil, nil, fmt.Errorf("%w: primed by block %d,%d of %dx%d", screenhead.ErrInvalid, column, row, v.columns, len(v.blocks)/v.columns)
		}
		primer, data = v.blockAt(column, row).last, data[2:]
	default:
		return nil, nil, fmt.Errorf("%w: primed by both a keyframe and a block", screenhead.ErrInvalid)
	}
	if len(primer) == 0 {
		return nil, nil, fmt.Errorf("%w: primed by a block that was not sent", screenhead.ErrInvalid)
	}
	return primer, data, nil
}

// showKeyframe draws at as the last keyframe has it.
func (d *Decoder) showKeyframe(at block) {
	for y := range at.height {
		copy(rowOf(d.picture, at, y), rowOf(d.v2.keyframe, at, y))
	}
}

// drawHybrid draws at into p from its colours, of 15 bits or in the palette.
func (v *version2) drawHybrid(p *image.RGBA, at block, colours []byte) error {
	for y := range at.height {
		for row := rowOf(p, at, y); len(row) >= bytesPerRGBA; row = row[bytesPerRGBA:] {
			var pixel uint32
			switch {
			case len(colours) > 0 && colours[0]&wideColour == 0:
				pixel, colours = v.palette[colours[0]], colours[1:]
			case len(colours) > 1:
				pixel, colours = from15Bits(binary.BigEndian.Uint16(colours)), colours[2:]
			default:
				return fmt.Errorf("%w: its colours end in row %d of %d", screenhead.ErrInvalid, y, at.height)
			}
			binary.LittleEndian.PutUint32(row, pixel)
		}
	}
	if len(colours) > 0 {
		return fmt.Errorf("%w: %d bytes past its colours", screenhead.ErrInvalid, len(colours))
	}
	return nil
}

// from15Bits is the colour of five bits each of R, G and B, below the mark,
// as fromBGR makes it.
func from15Bits(c uint16) uint32 {
	widen := func(c uint16) uint32 { return uint32(c&0x1f<<3 | c&0x1f>>2) }
	return widen(c>>10) | widen(c>>5)<<8 | widen(c)<<16 | opaque
}

// defaultPalette is the one of a stream that has sent none (appendix C), a
// colour 0xRRGGBB.
var defaultPalette = [paletteSize]uint32{
	0x000000, 0x333333, 0x666666, 0x999999, 0xcccccc, 0xffffff, 0x330000, 0x660000,
	0x990000, 0xcc0000, 0xff0000, 0x003300, 0x006600, 0x009900, 0x00cc00, 0x00ff00,
	0x000033, 0x000066, 0x000099, 0x0000cc, 0x0000ff, 0x333300, 0x666600, 0x999900,
	0xcccc00, 0xffff00, 0x003333, 0x006666, 0x009999, 0x00cccc, 0x00ffff, 0x330033,
	0x660066, 0x990099, 0xcc00cc, 0xff00ff, 0xffff33, 0xffff66, 0xffff99, 0xffffcc,
	0xff33ff, 0xff66ff, 0xff99ff, 0xffccff, 0x33ffff, 0x66ffff, 0x99ffff, 0xccffff,
	0xcccc33, 0xcccc66, 0xcccc99, 0xccccff, 0xcc33cc, 0xcc66cc, 0xcc99cc, 0xccffcc,
	0x33cccc, 0x66cccc, 0x99cccc, 0xffcccc, 0x999933, 0x999966, 0x9999cc, 0x9999ff,
	0x993399, 0x996699, 0x99cc99, 0x99ff99, 0x339999, 0x669999, 0xcc9999, 0xff9999,
	0x666633, 0x666699, 0x6666cc, 0x6666ff, 0x663366, 0x669966, 0x66cc66, 0x66ff66,
	0x336666, 0x996666, 0xcc6666, 0xff6666, 0x333366, 0x333399, 0x3333cc, 0x3333ff,
	0x336633, 0x339933, 0x33cc33, 0x33ff33, 0x663333, 0x993333, 0xcc3333, 0xff3333,
	0x003366, 0x336600, 0x660033, 0x006633, 0x330066, 0x663300, 0x336699, 0x669933,
	0x993366, 0x339966, 0x663399, 0x996633, 0x6699cc, 0x99cc66, 0xcc6699, 0x66cc99,
	0x9966cc, 0xcc9966, 0x99ccff, 0xccff99, 0xff99cc, 0x99ffcc, 0xcc99ff, 0xffcc99,
	0x111111, 0x222222, 0x444444, 0x555555, 0xaaaaaa, 0xbbbbbb, 0xdddddd, 0xeeeeee,
}
