package mpeg2

import "github.com/stubbedev/lys/lib/media/yuv"

const (
	mbSize    = 16
	blockSize = 8
	// neutral is mid-grey, and no colour in chroma.
	neutral = 128
)

// layout is how the frames of a sequence lie in memory: planes of whole
// macroblocks.
type layout struct {
	width, height     int
	mbWidth, mbHeight int
	chroma422         bool
}

func newLayout(s *sequence) layout {
	l := layout{width: s.Width, height: s.Height, chroma422: s.chroma422}
	l.mbWidth = (s.Width + mbSize - 1) / mbSize
	l.mbHeight = (s.Height + mbSize - 1) / mbSize
	if !s.Progressive {
		l.mbHeight += l.mbHeight & 1
	}
	return l
}

func (l *layout) lumaWidth() int    { return l.mbWidth * mbSize }
func (l *layout) lumaHeight() int   { return l.mbHeight * mbSize }
func (l *layout) chromaWidth() int  { return l.mbWidth * blockSize }
func (l *layout) chromaHeight() int { return l.lumaHeight() >> l.chromaShift() }

// chromaShift is the log2 of the chroma's vertical subsampling.
func (l *layout) chromaShift() int {
	if l.chroma422 {
		return 0
	}
	return 1
}

// plane is the width, the height and the stride of plane i.
func (l *layout) plane(i int) (width, height int) {
	if i == 0 {
		return l.lumaWidth(), l.lumaHeight()
	}
	return l.chromaWidth(), l.chromaHeight()
}

// frame is a decoded frame: its planes with their padding, and the
// picture that shows them.
type frame struct {
	planes  [3][]uint8
	picture yuv.Picture
	coding  codingType
	// fields is the parities decoded into it so far.
	fields structure
	// temporalReference is the first field's, which the second repeats.
	temporalReference int
	// outCall is the call that handed the picture out.
	outCall int
}

// newFrame takes a frame that is no reference and that the current call
// has not handed out.
func (d *Decoder) newFrame() *frame {
	for _, f := range d.frames {
		if f != d.older && f != d.newer && f != d.open && f.outCall != d.call {
			return f
		}
	}
	l := &d.layout
	luma, chroma := l.lumaWidth()*l.lumaHeight(), l.chromaWidth()*l.chromaHeight()
	b := make([]uint8, luma+2*chroma)
	f := &frame{planes: [3][]uint8{b[:luma:luma], b[luma : luma+chroma : luma+chroma], b[luma+chroma:]}}
	f.picture = yuv.Picture{
		Width: l.width, Height: l.height,
		Y: f.planes[0], Cb: f.planes[1], Cr: f.planes[2],
		StrideY: l.lumaWidth(), StrideC: l.chromaWidth(),
		ChromaX: 1, ChromaY: l.chromaShift(),
	}
	d.frames = append(d.frames, f)
	return f
}

// area is a run of a frame's lines: all of them, or one field's.
type area struct {
	frame *frame
	// first is the first line and step the lines from one to the next.
	first, step int
}

func wholeFrame(f *frame) area { return area{frame: f, step: 1} }

func fieldOf(f *frame, parity int) area { return area{frame: f, first: parity, step: 2} }

// emit hands out a frame's picture.
func (d *Decoder) emit(f *frame) {
	f.outCall = d.call
	d.out = append(d.out, &f.picture)
}

func (d *Decoder) releaseHeld() {
	if d.held {
		d.held = false
		d.emit(d.newer)
	}
}

// closeFrame ends the open frame: a B picture is shown at once, an anchor
// once the next one is there, or at once in a stream that says it has no
// B pictures. A field without its pair fills the lines of both.
func (d *Decoder) closeFrame() {
	f := d.open
	if f == nil {
		return
	}
	d.open = nil
	if f.fields != frameStructure {
		d.layout.doubleField(f, f.fields.parity())
	}
	if f.coding == codingB {
		d.emit(f)
		return
	}
	d.releaseHeld()
	d.older, d.newer, d.held = d.newer, f, true
	d.gop.anchors++
	if d.active.lowDelay {
		d.releaseHeld()
	}
}

// doubleField copies the lines of one parity over the other's.
func (l *layout) doubleField(f *frame, parity int) {
	for i, p := range f.planes {
		stride, height := l.plane(i)
		for y := parity; y < height; y += 2 {
			copy(p[(y^1)*stride:][:stride], p[y*stride:])
		}
	}
}

// fillNeutral makes a frame a reference where there is none.
func (f *frame) fillNeutral() {
	for _, p := range f.planes {
		for i := range p {
			p[i] = neutral
		}
	}
}
