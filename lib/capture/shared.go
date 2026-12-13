package capture

import "slices"

// A stream that cannot fill its buffers from a capture of its own — its
// source's zero-copy claim was revoked by a shared capture, or was claimed
// before it asked (ErrSourceClaimed, ErrRevoked) — fills them from the
// source's shared, shared-memory capture instead, on the CPU: a wlroots
// compositor gives a still source's frame to the one session it is alone on,
// so every stream of a shared source reads that session's frames.
//
// The pointer is each consumer's: the shared capture carries none, so that
// two streams that asked for different ones read the same frames, and a
// stream that shows the pointer over its frames blends its own into them
// (Stream.Read, StreamFrame.Frame, SharedFill).

// framePointer is the pointer a stream paints over the frames it fills its
// buffers with: a Cursor over the source the frames are of.
type framePointer interface {
	State() CursorState
	ReadImage(shape uint64, dst []byte, maxWidth, maxHeight int) (width, height int, ok bool)
}

// SharedFill fills the buffers of a stream from its source's shared capture:
// what each buffer is stale by since the last time it was filled — the
// frames published since, and the pointer's place, past and present, when the
// stream paints it — copied into the caller's memory, which a GPU stream then
// uploads into the buffer it belongs to.
type SharedFill struct {
	stream *Stream
	// painter paints the pointer the stream paints, nil for a stream that
	// carries the pointer beside the frames or hides it.
	painter *pointerPainter
	frame   StreamFrame
	// reading is whether the fill reads the capture, under its readMu:
	// between Start and Stop. filled is whether a Fill filled a buffer, and
	// seq the frame it filled it from.
	reading bool
	filled  bool
	seq     uint64
}

// NewSharedFill is a fill of buffers from stream's frames, painting the
// pointer stream paints over them: the buffers are another consumer's of the
// same stream, so they show what the stream shows. The stream follows that
// pointer from the first buffer filled on.
func NewSharedFill(stream *Stream) *SharedFill {
	return &SharedFill{stream: stream}
}

// Info is the layout of the frames it fills buffers with.
func (f *SharedFill) Info() StreamInfo { return f.stream.Info() }

// DmabufFormats are the dmabuf layouts the capture's session takes, which a
// stream filling its buffers from these frames allocates them in.
func (f *SharedFill) DmabufFormats() ([]DmabufFormat, error) { return f.stream.DmabufFormats() }

// Start has the capture take the source, unless something reads it already:
// the frames a stream fills its buffers with from here on are this capture's,
// and one that nothing reads has no frame to fill a buffer with.
func (f *SharedFill) Start() { f.stream.addRead(&f.reading) }

// Stop is the end of the fill's read of the capture that Start began: the
// stream fills its buffers some other way again. Once nothing else reads the
// capture, Stop returns only when it has let go of the source, whose
// compositor then gives a still source's frame to a zero-copy session opened
// next, alone on it; the frame the capture held goes stale, so Fill finds
// none until a Start and the capture's next frame.
func (f *SharedFill) Stop() { f.stream.dropRead(&f.reading) }

// Alone reports whether the fill is all that reads the capture: no Stream
// reads its frames and no other fill fills from them, so a Stop now has the
// capture let go of the source.
func (f *SharedFill) Alone() bool {
	sc := f.stream.streamCapture
	sc.readMu.Lock()
	defer sc.readMu.Unlock()
	return f.reading && sc.readers == 1
}

// Changed reports whether the capture published a frame since the one the
// last Fill filled a buffer from: the source changed since. It is false before
// the first Fill.
func (f *SharedFill) Changed() bool {
	seq, ok := f.stream.latestSeq()
	return f.filled && ok && seq != f.seq
}

// Notify has wake called whenever a Fill may find something new: the capture
// published a frame, or the pointer the stream paints changed. wake runs on
// the capture's or the pointer's goroutine and must not block; it replaces
// the stream's earlier one.
func (f *SharedFill) Notify(wake func()) { f.stream.wake.Store(&wake) }

// Fill copies into dst — buf's memory, height rows of stride bytes in the
// capture's format — what changed since buf was last filled, and reports the
// rects it wrote, the whole frame as one rect for a buffer it never filled
// and for a frame that arrives bottom-up. It returns false before the first
// frame, once the stream is closed or ended, and when dst is too short for
// the frame.
// The pointer, where the stream paints it, is blended into dst with it, and
// the rects it covers are among the rects reported.
func (f *SharedFill) Fill(dst []byte) ([]Rect, bool) {
	if !f.stream.usePointer() {
		return nil, false
	}
	switch ptr := f.stream.pointer; {
	case ptr == nil:
		f.painter = nil
	case f.painter == nil || f.painter.ptr != ptr:
		f.painter = newPointerPainter(ptr)
	}
	rects, _, ok := f.stream.fill(dst, &f.frame, f.painter)
	if ok {
		f.filled, f.seq = true, f.frame.Seq
	}
	return rects, ok
}

// pointerPainter paints one consumer's pointer over the frames it fills its
// buffers with: the image it last read, and the rect of each of the
// consumer's buffers the pointer is painted at, by the buffer's address — the
// pixels under the pointer when it moved away are stale too.
type pointerPainter struct {
	ptr     framePointer
	blended map[*byte]Rect
	// image is the pointer's image, read again when its shape changes.
	image                   []byte
	shape                   uint64
	imageWidth, imageHeight int
}

// newPointerPainter paints ptr over the frames of one consumer.
func newPointerPainter(ptr framePointer) *pointerPainter {
	return &pointerPainter{ptr: ptr, blended: map[*byte]Rect{}}
}

// paint copies the pixels the pointer covers — the place it holds now, and the
// one it left since the buffer was last filled — over the frame's and blends
// its image into them, reporting the rects that changed for the buffer: those
// the caller has not copied yet, so that the whole of each is in dst.
func (p *pointerPainter) paint(dst []byte, fr *StreamFrame, key *byte, rects []Rect, all bool) []Rect {
	last, had := p.blended[key]
	delete(p.blended, key)
	var out []Rect
	if had && !all && !covered(rects, last) {
		fr.buf.readRects(dst, []Rect{last})
		out = append(out, last)
	}
	at, ok := p.pointerRect(fr)
	if !ok {
		return out
	}
	if !all && !covered(rects, at) && !covered(out, at) {
		fr.buf.readRects(dst, []Rect{at})
		out = append(out, at)
	}
	state := p.ptr.State()
	blendPointer(dst, fr.Stride, fr.buf.format, at, p.image, p.imageWidth*state.Format.BytesPerPixel(), state)
	p.blended[key] = at
	return out
}

// paintFrame blends the pointer into out, the pixels of fr copied out on
// their own: all of the frame is out's, so nothing under the pointer needs
// copying first.
func (p *pointerPainter) paintFrame(out *Frame, fr *StreamFrame) {
	if fr.yInvert {
		return
	}
	at, ok := p.pointerRect(fr)
	if !ok {
		return
	}
	state := p.ptr.State()
	blendPointer(out.Data, out.Stride, fr.buf.format, at, p.image, p.imageWidth*state.Format.BytesPerPixel(), state)
}

// pointerRect is where the pointer's image goes in the frames, and whether
// the consumer paints it there at all: inside the source, in a layout
// blendPointer takes, with an image whose shape the state still numbers. The
// image is read into p.image when that shape is new.
func (p *pointerPainter) pointerRect(fr *StreamFrame) (Rect, bool) {
	state := p.ptr.State()
	if !state.Inside || state.Shape == 0 || !blendable(fr.buf.format) || !blendable(state.Format) {
		return Rect{}, false
	}
	if state.Shape != p.shape {
		if cap(p.image) < state.Stride*state.Height {
			p.image = make([]byte, state.Stride*state.Height)
		}
		p.image = p.image[:cap(p.image)]
		w, h, ok := p.ptr.ReadImage(state.Shape, p.image, fr.Width, fr.Height)
		if !ok {
			return Rect{}, false
		}
		p.shape, p.imageWidth, p.imageHeight = state.Shape, w, h
	}
	at := Rect{X: state.X - state.HotspotX, Y: state.Y - state.HotspotY, Width: p.imageWidth, Height: p.imageHeight}
	at = clipRect(at, fr.Width, fr.Height)
	return at, !at.empty()
}

// covered reports whether one of rects holds r.
func covered(rects []Rect, r Rect) bool {
	return slices.ContainsFunc(rects, func(c Rect) bool {
		return c.X <= r.X && c.Y <= r.Y && c.X+c.Width >= r.X+r.Width && c.Y+c.Height >= r.Y+r.Height
	})
}

// clipRects is rects clipped to the width x height frame, the empty ones
// dropped.
func clipRects(rects []Rect, whole Rect) []Rect {
	out := make([]Rect, 0, len(rects))
	for _, r := range rects {
		if c := clipRect(r, whole.Width, whole.Height); !c.empty() {
			out = append(out, c)
		}
	}
	return out
}

// clipRect is r clipped to a width x height frame.
func clipRect(r Rect, width, height int) Rect {
	x0, y0 := max(r.X, 0), max(r.Y, 0)
	x1, y1 := min(r.X+r.Width, width), min(r.Y+r.Height, height)
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}
}

// empty reports whether r covers no pixel.
func (r Rect) empty() bool { return r.Width <= 0 || r.Height <= 0 }

// blendable reports whether blendPointer takes a format: the packed 8-bit
// formats a compositor's cursor images and frames come in.
func blendable(f Format) bool {
	switch f {
	case FormatARGB8888, FormatXRGB8888, FormatABGR8888, FormatXBGR8888:
		return true
	}
	return false
}

// blendPointer paints src, a cursor image of state's format whose rows are
// srcStride bytes, over dst — a frame of stride-byte rows in format — at r,
// in the top left of both, each pixel of the image premultiplied over the
// frame's and writing an opaque one: a pointer's image has transparent pixels
// around it. Both are clipped to what each holds.
func blendPointer(dst []byte, stride int, format Format, r Rect, src []byte, srcStride int, state CursorState) {
	if !blendable(format) || !blendable(state.Format) || srcStride <= 0 || r.empty() {
		return
	}
	for y := max(r.Y, 0); y < r.Y+r.Height; y++ {
		row := y * stride
		srow := (y - r.Y) * srcStride
		for x := max(r.X, 0); x < r.X+r.Width; x++ {
			at := row + x*4
			if at+4 > len(dst) {
				return
			}
			sp := srow + (x-r.X)*4
			if sp+4 > len(src) {
				return
			}
			sr, sg, sb, sa := pixelOf(src[sp:], state.Format)
			if sa == 0 {
				continue
			}
			dr, dg, db, _ := pixelOf(dst[at:], format)
			setPixel(dst[at:], format, premultiply(sr, dr, sa), premultiply(sg, dg, sa), premultiply(sb, db, sa), 0xff)
		}
	}
}

// premultiply is the red, green or blue channel of src, premultiplied, over
// dst's under the alpha a of 255.
func premultiply(src, dst, a uint8) uint8 {
	sum := uint16(src) + uint16(dst)*uint16(255-a)/255
	if sum > 0xff {
		return 0xff
	}
	return uint8(sum)
}

// setPixel writes one pixel of a packed 8-bit format, pixelOf's inverse.
func setPixel(b []byte, f Format, r, g, bl, a uint8) {
	switch f {
	case FormatARGB8888, FormatXRGB8888:
		b[0], b[1], b[2], b[3] = bl, g, r, a
	case FormatABGR8888, FormatXBGR8888:
		b[0], b[1], b[2], b[3] = r, g, bl, a
	}
}

// pixelOf decodes one pixel of a packed 8-bit format as premultiplied red,
// green, blue and alpha.
func pixelOf(b []byte, f Format) (r, g, bl, a uint8) {
	switch f {
	case FormatARGB8888:
		return b[2], b[1], b[0], b[3]
	case FormatXRGB8888:
		return b[2], b[1], b[0], 0xff
	case FormatABGR8888:
		return b[0], b[1], b[2], b[3]
	case FormatXBGR8888:
		return b[0], b[1], b[2], 0xff
	}
	return 0, 0, 0, 0
}
