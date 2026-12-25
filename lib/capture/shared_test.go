package capture

import (
	"slices"
	"testing"

	"github.com/stubbedev/memory-go"

	wlos "github.com/stubbedev/lys/lib/third_party/wayland/os"
)

// A stream whose source's capture is shared fills its buffers from that
// capture on the CPU: the tests here pin what it copies, and the pointer it
// paints over it.

// testFrames is a source's shared capture in a test: one buffer in its ring,
// painted and published frame by frame.
type testFrames struct {
	sc  *streamCapture
	seq uint64
}

// memoryOf is a mapping that holds data, for a buffer no compositor fills.
func memoryOf(t testing.TB, data []byte) *memory.Mapping {
	t.Helper()
	file, err := wlos.CreateAnonymousFile(int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	mapped, err := memory.NewMapping(file.Fd(), 0, len(data))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mapped.Close() })
	copy(mapped.Bytes(), data)
	return mapped
}

func newTestFrames(t testing.TB, width, height int, format Format) *testFrames {
	t.Helper()
	stride := width * format.BytesPerPixel()
	buf := &shmBuffer{mapped: memoryOf(t, make([]byte, stride*height)), width: width, height: height, stride: stride, format: format}
	// A capture whose loop never ran: the frames are published by the test.
	sc := &streamCapture{
		info: StreamInfo{Width: width, Height: height, Stride: stride, Format: format},
		ring: []*shmBuffer{buf}, slots: []streamSlot{{}}, latest: 0,
	}
	sc.captureLoop = captureLoop{done: make(chan struct{})}
	return &testFrames{sc: sc}
}

// paint fills every pixel of the frame with the color of an opaque packed
// 8-bit format: red, green and blue as given.
func (f *testFrames) paint(r, g, b uint8) {
	buf := f.sc.ring[0]
	data := buf.mapped.Bytes()
	for at := 0; at+4 <= len(data); at += 4 {
		setPixel(data[at:], buf.format, r, g, b, 0xff)
	}
}

// publish makes what the frame holds the latest of the capture, damaged by
// damage: empty for all of it.
func (f *testFrames) publish(damage ...Rect) {
	sl := &f.sc.slots[0]
	sl.events.info.Damage = append(sl.events.info.Damage[:0], damage...)
	f.sc.publish(0, f.seq, false)
	f.seq++
}

// fillOf is a fill of buffers from a stream of frames' capture that paints
// ptr, none when it is nil.
func fillOf(frames *testFrames, ptr framePointer) *SharedFill {
	s := &Stream{streamCapture: frames.sc}
	s.paint(ptr)
	return NewSharedFill(s)
}

// wantPixel reads the pixel at x, y of dst, a frame of stride-byte rows.
func wantPixel(t *testing.T, dst []byte, stride int, format Format, x, y int, r, g, b uint8) {
	t.Helper()
	if x*4+4 > len(dst) || y*stride+4 > len(dst) || y*stride+x*4+4 > len(dst) {
		t.Fatalf("reading %d,%d of a %d-byte frame of stride %d", x, y, len(dst), stride)
	}
	gr, gg, gb, _ := pixelOf(dst[y*stride+x*4:], format)
	if gr != r || gg != g || gb != b {
		t.Fatalf("pixel %d,%d = %#x %#x %#x, want %#x %#x %#x", x, y, gr, gg, gb, r, g, b)
	}
}

// testPointer is a still pointer with one image, over the frames a fill
// copies.
type testPointer struct {
	state CursorState
	image []byte
}

func (p *testPointer) State() CursorState { return p.state }

func (p *testPointer) ReadImage(shape uint64, dst []byte, maxWidth, maxHeight int) (width, height int, ok bool) {
	if shape != p.state.Shape {
		return 0, 0, false
	}
	width, height = min(p.state.Width, maxWidth), min(p.state.Height, maxHeight)
	row := width * p.state.Format.BytesPerPixel()
	for y := range height {
		copy(dst[y*row:(y+1)*row], p.image[y*row:])
	}
	return width, height, true
}

// halfRedPointer is a 2x2 cursor image of half alphas: premultiplied red, the
// color a fill blends over a black frame as 0x80 red.
func halfRedPointer(x, y int) *testPointer {
	p := &testPointer{state: CursorState{
		Inside: true, X: x, Y: y, Shape: 1,
		Width: 2, Height: 2, Stride: 8, Format: FormatARGB8888,
	}}
	p.image = make([]byte, p.state.Stride*p.state.Height)
	for at := 0; at+4 <= len(p.image); at += 4 {
		setPixel(p.image[at:], FormatARGB8888, 0x80, 0, 0, 0x80)
	}
	return p
}

func TestASharedFillCopiesTheWholeFrameThenItsDamage(t *testing.T) {
	const width, height = 8, 4
	const stride = width * 4
	frames := newTestFrames(t, width, height, FormatARGB8888)
	frames.paint(0x10, 0x10, 0x10)
	frames.publish()
	fill := fillOf(frames, nil)
	dst := make([]byte, stride*height)

	rects, ok := fill.Fill(dst)
	if !ok {
		t.Fatal("the first fill had no frame")
	}
	want := Rect{Width: width, Height: height}
	if len(rects) != 1 || rects[0] != want {
		t.Fatalf("the first fill reported %v, want the whole frame %v", rects, want)
	}
	wantPixel(t, dst, stride, FormatARGB8888, 0, 0, 0x10, 0x10, 0x10)

	// A frame that changed one rect copies that rect, and leaves the rest of
	// the buffer holding the frame before it.
	frames.paint(0x20, 0x20, 0x20)
	damage := Rect{X: 2, Y: 1, Width: 3, Height: 2}
	frames.publish(damage)
	rects, ok = fill.Fill(dst)
	if !ok || len(rects) != 1 || rects[0] != damage {
		t.Fatalf("the damaged frame reported %v, want %v", rects, damage)
	}
	wantPixel(t, dst, stride, FormatARGB8888, 2, 1, 0x20, 0x20, 0x20)
	wantPixel(t, dst, stride, FormatARGB8888, 4, 2, 0x20, 0x20, 0x20)
	wantPixel(t, dst, stride, FormatARGB8888, 0, 0, 0x10, 0x10, 0x10)
	wantPixel(t, dst, stride, FormatARGB8888, 5, 1, 0x10, 0x10, 0x10)

	// A frame that reports no damage is all of it again.
	frames.paint(0x30, 0x30, 0x30)
	frames.publish()
	rects, ok = fill.Fill(dst)
	if !ok || len(rects) != 1 || rects[0] != want {
		t.Fatalf("the undamaged frame reported %v, want the whole frame", rects)
	}
	wantPixel(t, dst, stride, FormatARGB8888, 5, 1, 0x30, 0x30, 0x30)
}

func TestASharedFillBlendsThePointer(t *testing.T) {
	const width, height = 8, 8
	const stride = width * 4
	frames := newTestFrames(t, width, height, FormatARGB8888)
	frames.paint(0, 0, 0)
	frames.publish()
	ptr := halfRedPointer(4, 4)
	fill := fillOf(frames, ptr)
	dst := make([]byte, stride*height)

	rects, ok := fill.Fill(dst)
	if !ok {
		t.Fatal("the first fill had no frame")
	}
	at := Rect{X: 4, Y: 4, Width: 2, Height: 2}
	if !covered(rects, at) {
		t.Fatalf("the fill reported %v, without the pointer's %v", rects, at)
	}
	wantPixel(t, dst, stride, FormatARGB8888, 4, 4, 0x80, 0, 0)
	wantPixel(t, dst, stride, FormatARGB8888, 5, 5, 0x80, 0, 0)
	wantPixel(t, dst, stride, FormatARGB8888, 0, 0, 0, 0, 0)

	// The pointer moves with no frame in between: the place it left is copied
	// from the frame again, and the place it holds is blended.
	ptr.state.X, ptr.state.Y = 1, 1
	rects, ok = fill.Fill(dst)
	if !ok {
		t.Fatal("the fill of a still frame had none")
	}
	if !contains(rects, at) || !contains(rects, Rect{X: 1, Y: 1, Width: 2, Height: 2}) {
		t.Fatalf("the pointer's move reported %v, without its old and new places", rects)
	}
	wantPixel(t, dst, stride, FormatARGB8888, 4, 4, 0, 0, 0)
	wantPixel(t, dst, stride, FormatARGB8888, 1, 1, 0x80, 0, 0)

	// A pointer that leaves takes its place with it.
	ptr.state.Inside = false
	rects, ok = fill.Fill(dst)
	if !ok || len(rects) != 1 || rects[0] != (Rect{X: 1, Y: 1, Width: 2, Height: 2}) {
		t.Fatalf("the pointer leaving reported %v, want its last place", rects)
	}
	wantPixel(t, dst, stride, FormatARGB8888, 1, 1, 0, 0, 0)
}

func TestASharedFillWithoutAPointerPaintsNone(t *testing.T) {
	const width, height = 4, 4
	const stride = width * 4
	frames := newTestFrames(t, width, height, FormatARGB8888)
	frames.paint(0x40, 0x40, 0x40)
	frames.publish()
	fill := fillOf(frames, nil)
	dst := make([]byte, stride*height)
	rects, ok := fill.Fill(dst)
	if !ok || len(rects) != 1 {
		t.Fatalf("the fill reported %v", rects)
	}
	wantPixel(t, dst, stride, FormatARGB8888, 1, 1, 0x40, 0x40, 0x40)
}

func TestASharedFillThePointerCannotPaintCopiesTheFrame(t *testing.T) {
	const width, height = 4, 4
	// A 24-bit frame takes no blend: the pointer is left out rather than
	// painted in a layout blendPointer does not read.
	const pixel = 3
	frames := newTestFrames(t, width, height, FormatBGR888)
	data := frames.sc.ring[0].mapped.Bytes()
	for at := range data {
		data[at] = 0x11
	}
	frames.publish()
	ptr := halfRedPointer(1, 1)
	fill := fillOf(frames, ptr)
	dst := make([]byte, pixel*width*height)
	rects, ok := fill.Fill(dst)
	if !ok || len(rects) != 1 || rects[0] != (Rect{Width: width, Height: height}) {
		t.Fatalf("the fill of a 24-bit frame reported %v", rects)
	}
	for at := range dst {
		if dst[at] != 0x11 {
			t.Fatalf("byte %d of the whole frame = %#x, want 0x11", at, dst[at])
		}
	}
}

// contains reports whether rects holds r.
func contains(rects []Rect, r Rect) bool { return slices.Contains(rects, r) }
