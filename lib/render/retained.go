package render

// RetainedCanvas is a raster canvas whose pixels persist from frame to
// frame and change only through Draw and Resize, so it knows what
// changed since any frame drew it: a GPU renderer keeps its texture and
// uploads only that. A canvas, recording or raster, shows it with
// DrawRetained.
type RetainedCanvas struct {
	identity
	cv *Canvas
	// version counts the changes; dirty is the device rect every change
	// since version since touched.
	version, since uint64
	dirty          Rect
}

// NewRetainedCanvas is a transparent canvas of w x h device pixels at
// the device scale num/denom.
func NewRetainedCanvas(w, h, num, denom int) *RetainedCanvas {
	r := &RetainedCanvas{cv: NewScaled(make([]byte, Stride(w)*h), Stride(w), w, h, num, denom)}
	r.changed(r.cv.Rect())
	return r
}

// Rect is the canvas's device rect.
func (r *RetainedCanvas) Rect() Rect { return r.cv.Rect() }

// DeviceScale is the device scale its pixels are laid down at.
func (r *RetainedCanvas) DeviceScale() (num, denom int) { return r.cv.DeviceScale() }

// Draw runs fn over the canvas with drawing clipped to the logical rect
// clip, the change it records.
func (r *RetainedCanvas) Draw(clip Rect, fn func(cv *Canvas)) {
	r.DrawDevice(r.cv.MapRect(clip), fn)
}

// DrawDevice is Draw for a clip in device pixels.
func (r *RetainedCanvas) DrawDevice(clip Rect, fn func(cv *Canvas)) {
	prev := r.cv.PushClipDevice(clip)
	dev := r.cv.Clip()
	fn(r.cv)
	r.cv.PopClip(prev)
	r.changed(dev)
}

// Resize brings the canvas to w x h device pixels at its scale, keeping
// the pixels the two sizes share and leaving the rest transparent.
func (r *RetainedCanvas) Resize(w, h int) {
	old := r.cv
	if area := old.Rect(); area.W == w && area.H == h {
		return
	}
	num, denom := old.DeviceScale()
	r.cv = NewScaled(make([]byte, Stride(w)*h), Stride(w), w, h, num, denom)
	cw, ch := min(old.w, w)*4, min(old.h, h)
	for y := range ch {
		copy(r.cv.data[y*r.cv.stride:y*r.cv.stride+cw], old.data[y*old.stride:y*old.stride+cw])
	}
	r.changed(r.cv.Rect())
}

func (r *RetainedCanvas) changed(dev Rect) {
	r.version++
	r.dirty = r.dirty.Union(dev)
}

// frame is the canvas as a frame records it now; changes after it
// count from its version.
func (r *RetainedCanvas) frame() RetainedFrame {
	f := RetainedFrame{cv: r.cv, ID: r.ID(), Version: r.version, DirtySince: r.since, Dirty: r.dirty}
	r.since, r.dirty = r.version, Rect{}
	return f
}

// RetainedFrame is a RetainedCanvas as a recorded frame draws it: its
// pixels, identity and version, and Dirty, the device rect every change
// since version DirtySince touched, all a renderer holding that version
// needs again.
type RetainedFrame struct {
	cv                  *Canvas
	ID                  ImageID
	Version, DirtySince uint64
	Dirty               Rect
}

// Canvas is the raster canvas holding the frame's pixels.
func (f RetainedFrame) Canvas() *Canvas { return f.cv }

// Pixels are the frame's premultiplied ARGB8888 pixels, stride bytes a
// row, and the device rect they cover.
func (f RetainedFrame) Pixels() (pix []byte, stride int, area Rect) {
	return f.cv.data, f.cv.stride, f.cv.area
}

// DrawRetained paints src over c with its top-left device pixel at
// (x, y), as DrawCanvasDevice paints a raster canvas.
func (c *Canvas) DrawRetained(src *RetainedCanvas, x, y int) {
	if c.rec != nil {
		f := src.frame()
		c.record(opArgs{kind: opRetained, retained: f, i: [5]int{x, y}})
		return
	}
	c.DrawCanvasDevice(src.cv, x, y)
}
