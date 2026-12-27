package mpeg2

import "github.com/stubbedev/lys/lib/media/internal/msb"

// codingType is a picture's picture_coding_type, Table 6-12.
type codingType uint8

const (
	codingI codingType = 1
	codingP codingType = 2
	codingB codingType = 3
	codingD codingType = 4
)

// directions is how many directions a picture is predicted from.
func (c codingType) directions() int {
	switch c {
	case codingP:
		return 1
	case codingB:
		return 2
	default:
		return 0
	}
}

// structure is a picture's picture_structure, Table 6-14: a bit per
// parity.
type structure uint8

const (
	topField       structure = 1
	bottomField    structure = 2
	frameStructure           = topField | bottomField
)

// parity is a field's: 0 for the top field and 1 for the bottom.
func (s structure) parity() int { return int(s >> 1) }

// The directions of prediction, the index s of H.262's vectors.
const (
	forward = iota
	backward
)

// picture is a picture header with its coding extension, and the frames
// the picture is decoded from and into.
type picture struct {
	coding            codingType
	temporalReference int
	// fCode is by direction and component, x then y; fullPel is
	// MPEG-1's vectors in whole samples.
	fCode   [2][2]int
	fullPel [2]bool
	// extended is set by a picture coding extension.
	extended            bool
	dcPrecision         int
	structure           structure
	topFieldFirst       bool
	framePredFrameDCT   bool
	concealmentVectors  bool
	nonLinearQuantiser  bool
	intraTable          int
	alternateScan       bool
	mpeg1               bool
	layout              *layout
	matrices            *matrices
	dst                 area
	references          [2]area
	fields              [2][2]area
	mbRows, macroblocks int
	// done is the macroblocks decoded, counted by decoded.
	done    []bool
	decoded int
}

// groupOfPictures is what the last group of pictures header says of the
// B pictures after its first anchor.
type groupOfPictures struct {
	closed, broken bool
	// anchors counts the anchors since.
	anchors int
}

func (d *Decoder) groupHeader(data []byte) error {
	var r msb.Reader
	r.Reset(data)
	const timeCode = 25
	r.Skip(timeCode)
	d.gop = groupOfPictures{closed: r.Flag(), broken: r.Flag()}
	if r.Overrun() {
		return invalid("group of pictures header of %d bytes", len(data))
	}
	return nil
}

func (d *Decoder) pictureHeader(data []byte) error {
	d.state = skipped
	var r msb.Reader
	r.Reset(data)
	p := picture{done: d.picture.done}
	p.temporalReference = r.Int(10)
	p.coding = codingType(r.Read(3)) //nolint:gosec // three bits
	const vbvDelay = 16
	r.Skip(vbvDelay)
	for s := range p.coding.directions() {
		p.fullPel[s] = r.Flag()
		code := r.Int(3)
		p.fCode[s] = [2]int{code, code}
	}
	if r.Overrun() {
		return invalid("picture header of %d bytes", len(data))
	}
	switch p.coding {
	case codingI, codingP, codingB:
	case codingD:
		return unsupported("D picture")
	default:
		return invalid("picture coding type %d", p.coding)
	}
	p.structure, p.framePredFrameDCT = frameStructure, true
	d.picture = p
	d.state = headed
	return nil
}

func (d *Decoder) extension(data []byte) error {
	if d.state == noPicture && d.atSequence {
		return d.coded.extend(data)
	}
	if d.state != headed {
		return nil
	}
	var r msb.Reader
	r.Reset(data)
	switch r.Int(4) {
	case pictureCodingExtension:
		d.picture.extend(&r)
	case quantMatrixExtension:
		d.matrices.read(&r, matrixIntra, matrixNonIntra, matrixChromaIntra, matrixChromaNonIntra)
	}
	if r.Overrun() {
		d.state = skipped
		return invalid("picture extension of %d bytes", len(data))
	}
	return nil
}

func (p *picture) extend(r *msb.Reader) {
	p.extended = true
	for s := range p.fCode {
		for t := range p.fCode[s] {
			p.fCode[s][t] = r.Int(4)
		}
	}
	p.dcPrecision = r.Int(2)
	p.structure = structure(r.Read(2)) //nolint:gosec // two bits
	p.topFieldFirst = r.Flag()
	p.framePredFrameDCT = r.Flag()
	p.concealmentVectors = r.Flag()
	p.nonLinearQuantiser = r.Flag()
	p.intraTable = r.Int(1)
	p.alternateScan = r.Flag()
	const repeatFirstFieldAndProgressive = 1 + 1 + 1
	r.Skip(repeatFirstFieldAndProgressive)
}

// startPicture readies the frames of the picture whose first slice has
// come. A picture whose references are not there is skipped.
func (d *Decoder) startPicture() error {
	d.state = skipped
	if err := d.activate(); err != nil {
		return err
	}
	p := &d.picture
	p.mpeg1 = d.active.MPEG1
	switch {
	case p.mpeg1 == p.extended:
		return invalid("a picture coding extension without a sequence extension, or the reverse")
	case p.structure == 0:
		return invalid("reserved picture structure")
	case p.structure != frameStructure && d.active.Progressive:
		return invalid("a field picture in a progressive sequence")
	}
	p.layout, p.matrices = &d.layout, &d.matrices
	second := d.open != nil && d.open.pairs(p)
	if !second {
		d.closeFrame()
	}
	atSequence := d.atSequence
	d.atSequence = false
	if !d.reference(p, atSequence) {
		d.recognised = true
		return nil
	}
	if second {
		d.open.fields |= p.structure
	} else {
		f := d.newFrame()
		f.coding, f.fields, f.temporalReference = p.coding, p.structure, p.temporalReference
		f.picture.PTS = d.pts
		d.open = f
	}
	p.mbRows = d.layout.mbHeight
	p.dst = wholeFrame(d.open)
	if p.structure != frameStructure {
		p.mbRows /= 2
		p.dst = fieldOf(d.open, p.structure.parity())
	}
	p.macroblocks = p.mbRows * d.layout.mbWidth
	p.setFields(d.open, second)
	if cap(p.done) < p.macroblocks {
		p.done = make([]bool, p.macroblocks)
	}
	p.done = p.done[:p.macroblocks]
	clear(p.done)
	d.slice.start(d.tables, p)
	d.state = decoding
	return nil
}

// pairs reports whether p is the second field of f's frame.
func (f *frame) pairs(p *picture) bool {
	return p.structure != frameStructure && f.fields == frameStructure&^p.structure &&
		f.temporalReference == p.temporalReference && (f.coding == codingB) == (p.coding == codingB)
}

// reference finds the picture's reference frames, for an I picture the one
// that conceals what it leaves out, and reports whether it can be decoded.
// A B picture needs the anchors on both sides, but in a closed group the
// later one alone. A P picture needs the last anchor, but where a sequence
// header lets decoding begin at it, as it does in streams that refresh a
// picture slice by slice and have no I pictures.
func (d *Decoder) reference(p *picture, atSequence bool) bool {
	switch p.coding {
	case codingI:
		p.references[forward] = wholeFrame(d.newer)
	case codingP:
		if d.newer == nil && d.open == nil {
			if !atSequence {
				return false
			}
			d.newer = d.newFrame()
			d.newer.fillNeutral()
		}
		p.references[forward] = wholeFrame(d.newer)
	case codingB:
		if d.newer == nil || d.gop.broken && !d.gop.closed && d.gop.anchors < 2 {
			return false
		}
		older := d.older
		if older == nil {
			if !d.gop.closed {
				return false
			}
			older = d.newer
		}
		p.references = [2]area{wholeFrame(older), wholeFrame(d.newer)}
	}
	return true
}

// setFields finds the fields a picture refers to: those of the reference
// frames, but for the second field of an anchor the first, which is the
// latest field of its parity. That field stands in for the other parity
// too where there is no frame before.
func (p *picture) setFields(open *frame, second bool) {
	for s := range p.references {
		for parity := range p.fields[s] {
			p.fields[s][parity] = fieldOf(p.references[s].frame, parity)
		}
	}
	if !second || p.coding == codingB {
		return
	}
	own := p.structure.parity()
	p.fields[forward][1-own] = fieldOf(open, 1-own)
	if p.references[forward].frame == nil {
		p.fields[forward][own] = fieldOf(open, 1-own)
	}
}

// decodeSlice decodes a slice of the picture. One with an error leaves
// the macroblocks from it on to be concealed.
func (d *Decoder) decodeSlice(row int, data []byte) error {
	if d.state == headed {
		if err := d.startPicture(); err != nil {
			return err
		}
	}
	if d.state != decoding {
		return nil
	}
	return d.slice.decode(row, data)
}

// endPicture conceals what the picture's slices left out, and closes its
// frame once it is whole. A picture none of whose macroblocks decoded is
// an error; its frame is dropped, unless its other field stands.
func (d *Decoder) endPicture() error {
	state := d.state
	d.state = noPicture
	switch state {
	case headed:
		return invalid("a picture without slices")
	case decoding:
	default:
		return nil
	}
	p := &d.picture
	if p.decoded == 0 {
		if d.open.fields &^= p.structure; d.open.fields == 0 {
			d.open = nil
		}
		return invalid("a picture with no slice that decodes")
	}
	d.recognised = true
	if p.decoded < p.macroblocks {
		p.conceal()
	}
	if d.open.fields == frameStructure {
		d.closeFrame()
	}
	return nil
}

// conceal copies the macroblocks that were not decoded from where they
// are in the reference, the latest anchor for an I picture, or makes
// them grey where there is none.
func (p *picture) conceal() {
	from := p.references[forward]
	if p.structure != frameStructure {
		from = p.fields[forward][p.structure.parity()]
	}
	for at, done := range p.done {
		if done {
			continue
		}
		col, row := at%p.layout.mbWidth, at/p.layout.mbWidth
		for i := range p.dst.frame.planes {
			w, h := p.layout.macroblock(i)
			stride, _ := p.layout.plane(i)
			for y := row * h; y < (row+1)*h; y++ {
				dst := p.dst.frame.planes[i][(p.dst.first+y*p.dst.step)*stride+col*w:][:w]
				if from.frame == nil {
					for x := range dst {
						dst[x] = neutral
					}
					continue
				}
				copy(dst, from.frame.planes[i][(from.first+y*from.step)*stride+col*w:])
			}
		}
	}
}

// macroblock is a macroblock's size in plane i.
func (l *layout) macroblock(i int) (width, height int) {
	if i == 0 {
		return mbSize, mbSize
	}
	return blockSize, mbSize >> l.chromaShift()
}
