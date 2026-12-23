package portal

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/service/lyswm/lyswmtest"
	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/pipewire/pwtest"
	"github.com/stubbedev/lys/lib/vinput"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/wltest"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
)

// cursorRig is a headless lys-wm with a still output under a pointer
// the test moves and whose image it sets.
type cursorRig struct {
	t       *testing.T
	painter *wltest.Painter
	pointer *vinput.Device
	target  sharepickeripc.Target
	w, h    uint32
}

var stillColor = color.RGBA{R: 0x20, G: 0x40, B: 0x60, A: 0xff}

func newCursorRig(t *testing.T) *cursorRig {
	t.Helper()
	lyswmtest.Headless(t)
	pwtest.Start(t)
	p := wltest.NewPainter(t)
	p.Layer(wltest.AnchorTop|wltest.AnchorBottom|wltest.AnchorLeft|wltest.AnchorRight, 0, 0, stillColor)
	p.Run()
	pointer, err := vinput.Dial("", vinput.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pointer.Close)
	c, err := capture.Connect()
	if err != nil {
		t.Fatal(err)
	}
	outs := c.Outputs()
	_ = c.Close()
	if len(outs) == 0 {
		t.Fatal("lys-wm lists no output")
	}
	o := outs[0]
	r := &cursorRig{
		t: t, painter: p, pointer: pointer, target: sharepickeripc.Target{Kind: sharepickeripc.TargetOutput, Name: o.Name},
		w: uint32(o.Width), h: uint32(o.Height),
	}
	r.move(r.w/2, r.h/2)
	p.Cursor(16, pointerColor)
	return r
}

func (r *cursorRig) move(x, y uint32) {
	r.t.Helper()
	if err := errors.Join(r.pointer.MotionAbsolute(x, y, r.w, r.h), r.pointer.Roundtrip()); err != nil {
		r.t.Fatal(err)
	}
}

// at is where move i of a run puts the pointer: a new place each time.
func at(i int) (x, y uint32) {
	return uint32(20 + i*3), uint32(30 + i*2)
}

// castView is a stream of the rig's output as its consumer sees it: each
// buffer the producer queued, once, and the frames the capture took.
type castView struct {
	t        *testing.T
	consumer *pwtest.Consumer
	seq      uint64
	seen     bool
	ext      *extSource
	frames   uint64
}

// stream starts the output's stream in mode with its consumer linked.
func (r *cursorRig) stream(mode cursorMode) *castView { return r.streamOf(r.target, mode) }

// streamOf starts target's stream in mode with its consumer linked; it
// streams from a shared-memory capture.Stream, as lys-wm's software
// renderer offers no dmabuf.
func (r *cursorRig) streamOf(target sharepickeripc.Target, mode cursorMode) *castView {
	r.t.Helper()
	s := r.start(target, mode)
	ext, ok := s.(*pipewireStream).source.(*extSource)
	if !ok {
		r.t.Fatalf("lys-wm's %s streams from %T, not a capture.Stream", target.Payload(), s.(*pipewireStream).source)
	}
	return &castView{t: r.t, consumer: pwtest.Consume(r.t, screencastNode), ext: ext}
}

// take is the next buffer the consumer dequeued, and whether the producer
// queued it anew rather than the consumer dequeuing it again.
func (v *castView) take() (pwtest.Buffer, bool) {
	v.t.Helper()
	b := v.consumer.Buffer(v.t)
	if v.seen && b.Seq == v.seq {
		return b, false
	}
	v.seq, v.seen = b.Seq, true
	return b, true
}

// start streams target in mode, closed with the test.
func (r *cursorRig) start(target sharepickeripc.Target, mode cursorMode) screenStream {
	r.t.Helper()
	s, err := screenStreams{openDevice: openVulkanAllocator, now: time.Now}.start(target, mode, defaultFPS)
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(s.Close)
	return s
}

// next is the next buffer the producer queued.
func (v *castView) next() pwtest.Buffer {
	v.t.Helper()
	for range 2000 {
		if b, fresh := v.take(); fresh {
			return b
		}
	}
	v.t.Fatal("two thousand buffers dequeued again and none queued anew")
	return pwtest.Buffer{}
}

// until reads buffers up to the first ok takes, passing each to seen;
// past a thousand it fails.
func (v *castView) until(what string, ok func(pwtest.Buffer) bool, seen func(pwtest.Buffer)) pwtest.Buffer {
	v.t.Helper()
	for range 200 {
		b := v.next()
		seen(b)
		if ok(b) {
			return b
		}
	}
	v.t.Fatalf("two hundred buffers and none with %s", what)
	return pwtest.Buffer{}
}

func (v *castView) settle(seen func(pwtest.Buffer)) {
	v.t.Helper()
	still := false
	for range 1000 {
		b := v.next()
		seen(b)
		if b.Size == 0 {
			continue
		}
		if !still {
			still = v.cornersShow(stillColor)
			v.captured()
			continue
		}
		if v.captured() == 0 {
			return
		}
	}
	v.t.Fatal("lys-wm kept changing the output through a thousand buffers")
}

func (v *castView) cornersShow(c color.RGBA) bool {
	v.t.Helper()
	var f capture.StreamFrame
	if !v.ext.stream.Latest(&f) {
		return false
	}
	frame, err := f.Frame()
	if err != nil {
		v.t.Fatal(err)
	}
	img, err := frame.Image()
	if err != nil {
		v.t.Fatal(err)
	}
	b := img.Bounds()
	for _, p := range []image.Point{b.Min, {b.Max.X - 1, b.Min.Y}, {b.Min.X, b.Max.Y - 1}, b.Max.Sub(image.Pt(1, 1))} {
		if got := img.RGBAAt(p.X, p.Y); got.R != c.R || got.G != c.G || got.B != c.B {
			return false
		}
	}
	return true
}

// captured is how many frames the capture took since the last call.
func (v *castView) captured() uint64 {
	v.t.Helper()
	var f capture.StreamFrame
	if !v.ext.stream.Latest(&f) {
		v.t.Fatal("the stream published no frame")
	}
	n := f.Seq + 1 - v.frames
	v.frames = f.Seq + 1
	return n
}

func bitmapOf(side int32) func(pwtest.Buffer) bool {
	return func(b pwtest.Buffer) bool {
		return b.Cursor != nil && b.Cursor.Bitmap != nil && b.Cursor.Bitmap.Width == uint32(side)
	}
}

// pointerAt accepts a cursor meta placing the pointer where the test moved
// it, within the pixel lys-wm may round an absolute motion to.
func pointerAt(x, y uint32) func(pwtest.Buffer) bool {
	near := func(got int32, want uint32) bool { return abs(int64(got)-int64(want)) <= 1 }
	return func(b pwtest.Buffer) bool {
		return b.Cursor != nil && b.Cursor.ID != 0 && near(b.Cursor.X, x) && near(b.Cursor.Y, y)
	}
}

func abs(v int64) int64 { return max(v, -v) }

// The metadata cursor mode on a real lys-wm: 100 moves of the pointer
// over a still output make 100 cursor meta updates, each in a buffer
// without a frame, and capture no frame; a bitmap goes out once per new
// image and never for a move.
func TestTheMetadataCursorModeSendsMovesWithoutCapturingFrames(t *testing.T) {
	r := newCursorRig(t)
	v := r.stream(cursorMetadata)
	updates, images := 0, 0
	var lastX, lastY int32 = -1, -1
	var shown pwtest.Bitmap
	tally := func(b pwtest.Buffer) {
		if b.Cursor == nil {
			t.Fatalf("a buffer without the cursor meta: %+v", b)
		}
		if b.Cursor.ID != 0 && (b.Cursor.X != lastX || b.Cursor.Y != lastY) {
			updates++
			lastX, lastY = b.Cursor.X, b.Cursor.Y
		}
		bm := b.Cursor.Bitmap
		if bm == nil || bm.Width == 0 {
			return
		}
		if *bm != shown {
			images++
			shown = *bm
			return
		}
		if b.Size == 0 {
			t.Fatalf("the %dx%d image went out again in a buffer without the frame a resend carries: %+v", bm.Width, bm.Height, *b.Cursor)
		}
	}
	v.until("the first frame", func(b pwtest.Buffer) bool { return b.Size > 0 }, tally)
	if images != 1 {
		v.until("the 16x16 image", bitmapOf(16), tally)
	}
	v.settle(tally)
	updates, images, metaOnly := 0, 0, 0
	const moves = 100
	for i := range moves {
		x, y := at(i)
		r.move(x, y)
		b := v.until("the pointer moved", pointerAt(x, y), tally)
		if b.Size == 0 && !b.Corrupted {
			t.Fatalf("move %d came in an empty buffer not marked corrupted", i)
		}
		if b.Size == 0 {
			metaOnly++
		}
	}
	if updates != moves || images != 0 {
		t.Fatalf("%d moves made %d cursor meta updates and %d new images", moves, updates, images)
	}
	if n := v.captured(); n != 0 {
		t.Fatalf("%d moves over a still output captured %d frames", moves, n)
	}
	if metaOnly == 0 {
		t.Fatalf("none of %d moves came in a buffer without a frame", moves)
	}
	sides := []int32{24, 32, 20}
	for _, side := range sides {
		r.painter.Cursor(side, color.RGBA{G: 0xff, A: 0xff})
		b := v.until("the new image", bitmapOf(side), tally)
		if bm := b.Cursor.Bitmap; bm.Height != uint32(side) || bm.Stride != side*4 || b.Cursor.HotspotX != side/2 {
			t.Fatalf("the %dx%d image went out as %+v, hotspot %d,%d", side, side, *bm, b.Cursor.HotspotX, b.Cursor.HotspotY)
		}
	}
	for i := range 5 {
		x, y := at(moves + i)
		r.move(x, y)
		v.until("the pointer moved", pointerAt(x, y), tally)
	}
	if images != len(sides) {
		t.Fatalf("%d new images went out as %d", len(sides), images)
	}
}

// The embedded mode paints the pointer over the output's capture, which
// carries none: each move sends a frame, no buffer carries a cursor meta,
// and the still output under the moving pointer captures nothing.
func TestTheEmbeddedCursorModeSendsAFramePerMoveWithoutCapturing(t *testing.T) {
	r := newCursorRig(t)
	v := r.stream(cursorEmbedded)
	noCursor := func(b pwtest.Buffer) {
		if b.Cursor != nil {
			t.Fatalf("a buffer carries a cursor meta: %+v", *b.Cursor)
		}
	}
	v.until("the first frame", func(b pwtest.Buffer) bool { return b.Size > 0 }, noCursor)
	v.settle(noCursor)
	const moves = 20
	for i := range moves {
		before := v.ext.stream.PointerMoves()
		r.move(at(i))
		waittest.Until(t, func() bool { return v.ext.stream.PointerMoves() > before }, fmt.Sprintf("move %d followed", i))
		v.until("a frame of the moved pointer", func(b pwtest.Buffer) bool { return b.Size > 0 }, noCursor)
	}
	if n := v.captured(); n != 0 {
		t.Fatalf("%d moves of a pointer painted over a still output captured %d frames", moves, n)
	}
}

// The hidden mode leaves the pointer out: no buffer carries a cursor
// meta, and a moving pointer or a new image captures nothing.
func TestTheHiddenCursorModeCarriesNoCursorMeta(t *testing.T) {
	r := newCursorRig(t)
	v := r.stream(cursorHidden)
	noCursor := func(b pwtest.Buffer) {
		if b.Cursor != nil {
			t.Fatalf("a buffer carries a cursor meta: %+v", *b.Cursor)
		}
	}
	v.until("the first frame", func(b pwtest.Buffer) bool { return b.Size > 0 }, noCursor)
	v.settle(noCursor)
	for i := range 20 {
		r.move(at(i))
	}
	moved := v.captured()
	r.painter.Cursor(24, color.RGBA{B: 0xff, A: 0xff})
	newImage := v.captured()
	v.until("the still frame sent again", func(b pwtest.Buffer) bool { return b.Size > 0 }, noCursor)
	if later := v.captured(); moved+newImage+later != 0 {
		var f capture.StreamFrame
		v.ext.stream.Latest(&f)
		t.Fatalf("a pointer over a still output captured frames without a cursor: %d during the moves, %d for the new image, %d after; the last damaged %+v", moved, newImage, later, f.Damage)
	}
}

// A region's metadata cursor is placed from the region's corner, and a
// pointer off the region leaves it: an empty bitmap, then the image again
// once the pointer is back.
func TestTheMetadataCursorModePlacesThePointerInARegion(t *testing.T) {
	r := newCursorRig(t)
	region := sharepickeripc.Target{Kind: sharepickeripc.TargetRegion, Name: r.target.Name, X: 100, Y: 50, Width: 400, Height: 300}
	r.start(region, cursorMetadata)
	v := &castView{t: t, consumer: pwtest.Consume(t, screencastNode)}
	none := func(pwtest.Buffer) {}
	r.move(300, 200)
	v.until("the pointer in the region", pointerAt(200, 150), none)
	r.move(20, 20)
	v.until("the pointer off the region", func(b pwtest.Buffer) bool {
		return b.Cursor != nil && b.Cursor.ID != 0 && b.Cursor.Bitmap != nil && b.Cursor.Bitmap.Width == 0
	}, none)
	r.move(150, 80)
	b := v.until("the pointer back in the region", pointerAt(50, 30), none)
	if b.Cursor.Bitmap == nil || b.Cursor.Bitmap.Width != 16 {
		t.Fatalf("the pointer came back into the region without its image: %+v", *b.Cursor)
	}
}

// A region of a still output streams from a damage-driven capture: the
// buffers it sends while nothing changes are its one frame sent again,
// and capture nothing; each move of a pointer painted into it is one
// capture.
func TestARegionOfAStillOutputCapturesOnlyWhatChanges(t *testing.T) {
	r := newCursorRig(t)
	region := sharepickeripc.Target{Kind: sharepickeripc.TargetRegion, Name: r.target.Name, X: 100, Y: 50, Width: 400, Height: 300}
	v := r.streamOf(region, cursorEmbedded)
	none := func(pwtest.Buffer) {}
	v.until("the first frame", func(b pwtest.Buffer) bool { return b.Size > 0 }, none)
	v.settle(none)
	const resends = 2
	for range resends {
		v.until("the still frame sent again", func(b pwtest.Buffer) bool { return b.Size > 0 }, none)
	}
	if n := v.captured(); n != 0 {
		t.Fatalf("%d buffers of a still region captured %d frames", resends, n)
	}
	const moves = 10
	frames := uint64(0)
	for i := range moves {
		r.move(uint32(150+i*5), 100)
		waittest.Until(t, func() bool {
			frames += v.captured()
			return frames > uint64(i)
		}, fmt.Sprintf("move %d to capture a frame", i))
	}
	if frames != moves {
		t.Fatalf("%d moves in the region captured %d frames", moves, frames)
	}
}

// Each buffer an output's stream fills holds the frame it was filled with and
// the pointer the stream paints over it, though a fill copies only what
// changed since that buffer's last: moves of the pointer, filled into two
// buffers in turn, leave each holding the frame with the pointer where it
// is. A stream of the same output that hides the pointer shows the output
// alone where the other shows the pointer.
func TestAStreamsBuffersHoldTheirFrameAndItsOwnPointer(t *testing.T) {
	r := newCursorRig(t)
	s, err := capture.OpenOutputStream(r.target.Name, capture.CursorPainted)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	hidden, err := capture.OpenOutputStream(r.target.Name, capture.CursorHidden)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hidden.Close() })
	src := &extSource{stream: s, now: time.Now}
	_, height, stride := src.Size()
	bufs := [2][]byte{make([]byte, stride*height), make([]byte, stride*height)}
	const moves = 8
	// lys-wm shows the still layer over its background once it mapped it: the
	// places the pointer moves to show the layer before any move is checked.
	waittest.Until(t, func() bool {
		var f capture.StreamFrame
		if !hidden.Latest(&f) {
			return false
		}
		frame := latestFrame(t, hidden)
		for i := range moves {
			if x, y := at(i); pixelAt(t, frame, x, y) != stillColor {
				return false
			}
		}
		return true
	}, "the still output under the pointer's places")
	for i := range moves {
		x, y := at(i)
		r.move(x, y)
		dst := bufs[i%2]
		waittest.Until(t, func() bool {
			src.Fill(dst)
			want := latestFrame(t, s)
			return pixelAt(t, want, x, y) == pointerColor && bytes.Equal(dst, want.Data)
		}, fmt.Sprintf("fill %d to hold the frame with the pointer at %d,%d", i, x, y))
		if got := pixelAt(t, latestFrame(t, hidden), x, y); got != stillColor {
			t.Fatalf("the stream that hides the pointer shows %v under it at %d,%d, want the output's %v", got, x, y, stillColor)
		}
	}
}

// pointerColor is the color of the rig's pointer image.
var pointerColor = color.RGBA{R: 0xff, A: 0xff}

// latestFrame is s's latest frame, copied out with the pointer s paints.
func latestFrame(t *testing.T, s *capture.Stream) *capture.Frame {
	t.Helper()
	var f capture.StreamFrame
	if !s.Latest(&f) {
		t.Fatal("the stream published no frame")
	}
	frame, err := f.Frame()
	if err != nil {
		t.Fatal(err)
	}
	return frame
}

// pixelAt is the color of frame's pixel at x, y, made opaque.
func pixelAt(t *testing.T, frame *capture.Frame, x, y uint32) color.RGBA {
	t.Helper()
	img, err := frame.Image()
	if err != nil {
		t.Fatal(err)
	}
	c := img.RGBAAt(int(x), int(y))
	c.A = 0xff
	return c
}
