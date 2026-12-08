package capture

import "slices"

// A stream that cannot fill its buffers from a capture of its own — its
// source's zero-copy claim was revoked by a shared capture, or was claimed
// before it asked (ErrSourceClaimed, ErrRevoked) — fills them from the
// source's shared, shared-memory capture instead, on the CPU: a wlroots
// compositor gives a still source's frame to the one session it is alone on,
// so every stream of a shared source reads that session's frames.

// Pointer is the pointer a SharedFill paints over the frames it fills buffers
// with: a Cursor, over the source the frames are of.
type Pointer interface {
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
	// pointer is painted over the frames, nil for a stream that carries the
	// pointer beside them or hides it.
	pointer Pointer
	frame   StreamFrame
	// blended is the rect of each buffer the pointer is painted at, by its
	// address: the pixels under the pointer when it moved away are stale too.
	blended map[*byte]Rect
	// image is the pointer's image, read again when its shape changes.
	image                   []byte
	shape                   uint64
	imageWidth, imageHeight int
}

// NewSharedFill is a fill of the buffers of a stream of stream's source,
// painting ptr over the frames when it is not nil.
func NewSharedFill(stream *Stream, ptr Pointer) *SharedFill {
	return &SharedFill{stream: stream, pointer: ptr, blended: map[*byte]Rect{}}
}

// Info is the layout of the frames it fills buffers with.
func (f *SharedFill) Info() StreamInfo { return f.stream.Info() }

// DmabufFormats are the dmabuf layouts the capture's session takes, which a
// stream filling its buffers from these frames allocates them in.
func (f *SharedFill) DmabufFormats() ([]DmabufFormat, error) { return f.stream.DmabufFormats() }

// Start has the capture take the source, unless something asked it for a
// frame already: the frames a stream fills its buffers with from here on are
// this capture's, and one that nothing reads yet has no frame to fill the
// first buffer with.
func (f *SharedFill) Start() { f.stream.startCapture() }

// Fill copies into dst — buf's memory, height rows of stride bytes in the
// capture's format — what changed since buf was last filled, and reports the
// rects it wrote, the whole frame as one rect for a buffer it never filled
// and for a frame that arrives bottom-up. It returns false before the first
// frame, once the stream is closed, and when dst is too short for the frame.
// The pointer, where the stream paints it, is blended into dst with it, and
// the rects it covers are among the rects reported.
func (f *SharedFill) Fill(dst []byte) ([]Rect, bool) {
	sc := f.stream.streamCapture
	sc.memMu.RLock()
	defer sc.memMu.RUnlock()
	sc.pubMu.Lock()
	defer sc.pubMu.Unlock()
	if sc.unmapped || !sc.latestLocked(&f.frame) {
		return nil, false
	}
	fr := &f.frame
	if fr.buf == nil || len(dst) < fr.Stride*fr.Height || fr.Width <= 0 || fr.Height <= 0 {
		return nil, false
	}
	whole := Rect{X: 0, Y: 0, Width: fr.Width, Height: fr.Height}
	key := &dst[0]
	// The capture tracks what each buffer of it is stale by, keyed by the
	// buffer's address: a fill's own buffers are its share of that.
	stale, all := sc.reads.stale(key, sc.readGen)
	stale = slices.Clone(stale)
	sc.reads.current(key, sc.readGen)
	var rects []Rect
	if all || fr.yInvert {
		fr.buf.readInto(dst, fr.yInvert)
		rects = append(rects, whole)
		all = true
	} else {
		fr.buf.readRects(dst, stale)
		rects = append(rects, clipRects(stale, whole)...)
	}
	rects = append(rects, f.paintPointer(dst, fr, key, rects, all)...)
	return rects, true
}

// paintPointer copies the pixels the pointer covers — the place it holds now,
// and the one it left since the buffer was last filled — over the frame's and
// blends its image into them, reporting the rects that need uploading: those
// the caller has not copied yet, so that the whole of each is in dst.
func (f *SharedFill) paintPointer(dst []byte, fr *StreamFrame, key *byte, rects []Rect, all bool) []Rect {
	last, had := f.blended[key]
	delete(f.blended, key)
	var out []Rect
	if had && !all && !covered(rects, last) {
		fr.buf.readRects(dst, []Rect{last})
		out = append(out, last)
	}
	if f.pointer == nil {
		return out
	}
	state := f.pointer.State()
	at, ok := f.pointerRect(state, fr)
	if !ok {
		return out
	}
	if !all && !covered(rects, at) && !covered(out, at) {
		fr.buf.readRects(dst, []Rect{at})
		out = append(out, at)
	}
	blendPointer(dst, fr.Stride, fr.buf.format, at, f.image, f.imageWidth*state.Format.BytesPerPixel(), state)
	f.blended[key] = at
	return out
}

// pointerRect is where the pointer's image goes in the frames, and whether
// the stream paints it there at all: inside the source, in a layout
// blendPointer takes, with an image whose shape the state still numbers. The
// image is read into f.image when that shape is new.
func (f *SharedFill) pointerRect(state CursorState, fr *StreamFrame) (Rect, bool) {
	if !state.Inside || state.Shape == 0 || !blendable(fr.buf.format) || !blendable(state.Format) {
		return Rect{}, false
	}
	if state.Shape != f.shape {
		if cap(f.image) < state.Stride*state.Height {
			f.image = make([]byte, state.Stride*state.Height)
		}
		f.image = f.image[:cap(f.image)]
		w, h, ok := f.pointer.ReadImage(state.Shape, f.image, fr.Width, fr.Height)
		if !ok {
			return Rect{}, false
		}
		f.shape, f.imageWidth, f.imageHeight = state.Shape, w, h
	}
	at := Rect{X: state.X - state.HotspotX, Y: state.Y - state.HotspotY, Width: f.imageWidth, Height: f.imageHeight}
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
