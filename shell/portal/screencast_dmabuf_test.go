package portal

import (
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/dmabuf"
	"github.com/stubbedev/lys/lib/dmabufprobe"
	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/pipewire"
	"github.com/stubbedev/lys/lib/waittest"
)

// fakeDevice allocates memfds posing as GPU buffers.
type fakeDevice struct {
	planes int
	fail   bool
	// echo makes the device pick the first modifier asked for, else 7.
	echo bool
	// targets counts the allocations made for rendering into.
	targets int
	asked   [][]fourcc.Modifier
	sizes   [][2]int
	fds     []int
}

// lastSize is the size of the latest allocation.
func (f *fakeDevice) lastSize() [2]int { return f.sizes[len(f.sizes)-1] }

func (f *fakeDevice) NewTarget(w, h int, format fourcc.Format, mods []fourcc.Modifier) (gpuAllocation, error) {
	f.targets++
	return f.NewBuffer(w, h, format, mods)
}

func (f *fakeDevice) NewBuffer(w, h int, format fourcc.Format, mods []fourcc.Modifier) (gpuAllocation, error) {
	f.asked = append(f.asked, mods)
	f.sizes = append(f.sizes, [2]int{w, h})
	if f.fail {
		return nil, errors.New("no memory")
	}
	modifier := fourcc.Modifier(7)
	if f.echo {
		modifier = mods[0]
	}
	t := &fakeAllocation{b: dmabuf.Buffer{Width: w, Height: h, Format: format, Modifier: modifier}}
	for range max(f.planes, 1) {
		fd, err := unix.MemfdCreate("fake-target", unix.MFD_CLOEXEC)
		if err != nil {
			t.Close()
			return nil, err
		}
		f.fds = append(f.fds, fd)
		t.b.Planes = append(t.b.Planes, dmabuf.Plane{FD: fd, Stride: uint32(w) * 4})
	}
	return t, nil
}

func (f *fakeDevice) Modifiers(fourcc.Format) ([]fourcc.Modifier, error) { return linearOnly, nil }

func (f *fakeDevice) ExportModifiers(fourcc.Format) ([]fourcc.Modifier, error) {
	return linearOnly, nil
}

func (f *fakeDevice) Close() {}

var linearOnly = []fourcc.Modifier{fourcc.Linear}

type fakeAllocation struct {
	b dmabuf.Buffer
	// uploaded are the rects uploaded into it, with the stride they came
	// with and the first pixel of each.
	uploaded []uploadedRect
	// uploadErr refuses an upload.
	uploadErr error
}

// uploadedRect is one rect an upload copied into an allocation.
type uploadedRect struct {
	rect   image.Rectangle
	stride int
	pixel  [4]byte
}

func (t *fakeAllocation) Dmabuf() dmabuf.Buffer { return t.b }

func (t *fakeAllocation) Upload(rects []image.Rectangle, stride int, pix []byte) error {
	if t.uploadErr != nil {
		return t.uploadErr
	}
	for _, r := range rects {
		at := r.Min.Y*stride + r.Min.X*4
		t.uploaded = append(t.uploaded, uploadedRect{rect: r, stride: stride, pixel: [4]byte(pix[at : at+4])})
	}
	return nil
}

func (t *fakeAllocation) Close() {
	for _, p := range t.b.Planes {
		_ = syscall.Close(p.FD)
	}
	t.b.Planes = nil
}

func open(fd int) bool {
	var st syscall.Stat_t
	return syscall.Fstat(fd, &st) == nil
}

type fakeImport struct{ destroyed *int }

func (f fakeImport) Destroy() { *f.destroyed++ }

// fakeCopy imports, or refuses to.
type fakeCopy struct {
	rejectImport        bool
	imported, destroyed int
	got                 []dmabuf.Buffer
}

func (f *fakeCopy) Import(d dmabuf.Buffer) (importedBuffer, error) {
	f.got = append(f.got, d)
	if f.rejectImport {
		return nil, capture.ErrDmabufRejected
	}
	f.imported++
	return fakeImport{&f.destroyed}, nil
}

// fixedShm is a shared-memory source of one 64x32 XRGB layout.
type fixedShm struct{ width, height, stride uint32 }

func shm64x32() fixedShm { return fixedShm{64, 32, 256} }

func (f fixedShm) Size() (width, height, stride uint32) { return f.width, f.height, f.stride }

func (fixedShm) Fill([]byte) ([]pipewire.Rect, bool) { return nil, true }

func (fixedShm) Restart() {}

// gpuDepsOf is a GPU source's deps over shm, dev and c, on the wall clock
// and with no shared capture.
func gpuDepsOf(shm shmSource, dev gpuAllocator, c gpuCapturer) gpuDeps {
	return gpuDeps{shm: shm, dev: dev, capture: c, now: time.Now}
}

// fedBy is d with shared as the target's shared capture.
func (d gpuDeps) fedBy(shared sharedFiller) gpuDeps {
	d.shared = shared
	return d
}

// linearOffer is offer() in the linear layout alone, probed by probe.
func linearOffer(probe copyProbe) dmabufOffer {
	return dmabufOffer{format: offer(), layouts: []dmabufprobe.Layout{{Modifier: fourcc.Linear}}, probe: probe}
}

func offer() capture.DmabufFormat {
	return capture.DmabufFormat{Fourcc: fourcc.XRGB8888, Width: 64, Height: 32}
}

// probing is a session whose captures land at once, failing the first
// fails of them.
func probing(fails int) *fakeSession {
	s := newFakeSession()
	s.atOnce, s.failCopies = true, fails
	return s
}

func TestProbeTakesTheModifierAndReleasesTheProbe(t *testing.T) {
	for _, probe := range []copyProbe{probeImport, probeFirstFrame} {
		dev, sess := &fakeDevice{}, probing(0)
		src, err := newGPUSource(gpuDepsOf(shm64x32(), dev, sess), linearOffer(probe))
		if err != nil {
			t.Fatal(err)
		}
		if src.Modifier() != 7 || len(dev.asked) != 1 || !slices.Equal(dev.asked[0], linearOnly) {
			t.Errorf("modifier %s asked %v, want the offered modifiers probed and the device's pick streamed", src.Modifier(), dev.asked)
		}
		if open(dev.fds[0]) || sess.destroyed != 1 {
			t.Errorf("the probe buffer leaked: fd open %v, imports destroyed %d", open(dev.fds[0]), sess.destroyed)
		}
		if d := sess.got[0]; d.Format != fourcc.XRGB8888 || d.Width != 64 || d.Modifier != 7 || len(d.Planes) != 1 || d.Planes[0].Stride != 256 {
			t.Errorf("imported %+v", d)
		}
		wantCopies := map[copyProbe]int{probeImport: 0, probeFirstFrame: 1}[probe]
		if sess.copies != wantCopies || sess.opened != wantCopies || sess.closes != wantCopies {
			t.Errorf("probe %d: %d copies in %d captures opened, %d closed, want %d of each", probe, sess.copies, sess.opened, sess.closes, wantCopies)
		}
	}
}

func TestProbeDeclines(t *testing.T) {
	rejecting := probing(0)
	rejecting.rejectImport = true
	for name, c := range map[string]struct {
		offered capture.DmabufFormat
		dev     *fakeDevice
		sess    *fakeSession
	}{
		"a 24-bit dmabuf":   {capture.DmabufFormat{Fourcc: capture.FormatBGR888.Fourcc(), Width: 64, Height: 32}, &fakeDevice{}, probing(0)},
		"another size":      {capture.DmabufFormat{Fourcc: fourcc.XRGB8888, Width: 32, Height: 32}, &fakeDevice{}, probing(0)},
		"no allocation":     {offer(), &fakeDevice{fail: true}, probing(0)},
		"two planes":        {offer(), &fakeDevice{planes: 2}, probing(0)},
		"a rejected import": {offer(), &fakeDevice{}, rejecting},
		"a failed copy":     {offer(), &fakeDevice{}, probing(1)},
	} {
		_, err := newGPUSource(gpuDepsOf(shm64x32(), c.dev, c.sess), dmabufOffer{format: c.offered, layouts: []dmabufprobe.Layout{{Modifier: fourcc.Linear}}, probe: probeFirstFrame})
		if !errors.Is(err, errNoDmabuf) {
			t.Errorf("%s: err = %v, want errNoDmabuf (stay on shm)", name, err)
		}
		for _, fd := range c.dev.fds {
			if open(fd) {
				t.Errorf("%s: a buffer leaked", name)
			}
		}
		if c.sess.imported != c.sess.destroyed {
			t.Errorf("%s: %d imports, %d destroyed", name, c.sess.imported, c.sess.destroyed)
		}
	}
}

// A compositor that cannot copy into the linear probe (one rendering on
// NVIDIA) gets the device's tiling, allocated for rendering into, instead
// of shared memory, and the stream's buffers follow it; when every
// layout fails, the error names each one and no buffer is left behind.
// A probe that only imports takes linear.
func TestProbeFallsBackFromLinearToTheTiling(t *testing.T) {
	const tiled fourcc.Modifier = 0x300000000606012
	layouts := []dmabufprobe.Layout{{Modifier: fourcc.Linear}, {Modifier: tiled, Render: true}}
	dev, sess := &fakeDevice{echo: true}, probing(1)
	src, err := newGPUSource(gpuDepsOf(shm64x32(), dev, sess), dmabufOffer{format: offer(), layouts: layouts, probe: probeFirstFrame})
	if err != nil {
		t.Fatalf("a failed linear copy declined the GPU: %v", err)
	}
	if src.Modifier() != tiled || len(dev.asked) != 2 || dev.targets != 1 {
		t.Errorf("streams modifier %s after asking %v with %d render targets, want the tiling after linear, as a render target", src.Modifier(), dev.asked, dev.targets)
	}
	if sess.imported != sess.destroyed {
		t.Errorf("%d probes imported, %d destroyed", sess.imported, sess.destroyed)
	}
	if src, err := newGPUSource(gpuDepsOf(shm64x32(), &fakeDevice{echo: true}, probing(1)), dmabufOffer{format: offer(), layouts: layouts, probe: probeImport}); err != nil || src.Modifier() != fourcc.Linear {
		t.Errorf("a probe that only imports took %v, %v; want linear", src, err)
	}

	dev = &fakeDevice{echo: true}
	_, err = newGPUSource(gpuDepsOf(shm64x32(), dev, probing(2)), dmabufOffer{format: offer(), layouts: layouts, probe: probeFirstFrame})
	if !errors.Is(err, errNoDmabuf) || !strings.Contains(err.Error(), "modifier linear:") || !strings.Contains(err.Error(), "modifier 0x0300000000606012:") {
		t.Errorf("every layout failing gave %v, want errNoDmabuf naming both", err)
	}
	for _, fd := range dev.fds {
		if open(fd) {
			t.Error("a declined probe leaked its buffer")
		}
	}
	if _, err := newGPUSource(gpuDepsOf(shm64x32(), &fakeDevice{}, probing(0)), dmabufOffer{format: offer(), probe: probeImport}); !errors.Is(err, errNoDmabuf) {
		t.Errorf("no layout at all gave %v, want errNoDmabuf", err)
	}
}

// A GPU compositor's shm and dmabuf formats differ: the stream offers
// each its own.
func TestProbeTakesADmabufFormatOtherThanTheShmOne(t *testing.T) {
	shm24 := fixedShm{64, 32, 192}
	offered := capture.DmabufFormat{Fourcc: capture.FormatABGR8888.Fourcc(), Width: 64, Height: 32}
	src, err := newGPUSource(gpuDepsOf(shm24, &fakeDevice{}, probing(0)), dmabufOffer{format: offered, layouts: []dmabufprobe.Layout{{Modifier: fourcc.Linear}}, probe: probeFirstFrame})
	if err != nil {
		t.Fatal(err)
	}
	if src.DmabufVideoFormat() != pipewire.VideoRGBA {
		t.Errorf("dmabuf video format = %v, want RGBA (DRM AB24)", src.DmabufVideoFormat())
	}
}

func TestVideoFormatMapsThePackedLayouts(t *testing.T) {
	for f, want := range map[capture.Format]pipewire.VideoFormat{
		capture.FormatXRGB8888: pipewire.VideoBGRx,
		capture.FormatARGB8888: pipewire.VideoBGRA,
		capture.FormatXBGR8888: pipewire.VideoRGBx,
		capture.FormatABGR8888: pipewire.VideoRGBA,
		capture.FormatBGR888:   pipewire.VideoRGB,
		capture.FormatRGB888:   pipewire.VideoBGR,
	} {
		if got := videoFormat(f); got != want {
			t.Errorf("videoFormat(%v) = %v, want %v", f, got, want)
		}
	}
}

// fakeFill is a target's shared capture as a stream uploads its frames: one
// frame's rects, the pixels it fills, and what its session takes.
type fakeFill struct {
	info  capture.StreamInfo
	rects []capture.Rect
	pixel [4]byte
	// empty makes every fill report no new frame.
	empty bool
	fills int
	// formats are the dmabuf layouts the capture's session takes; asked
	// counts the streams that took them.
	formats []capture.DmabufFormat
	asked   int
	// frame numbers the frames change has published; filled is the frame
	// each buffer was last filled with, by its memory, which a fill of a
	// frame it holds already reports nothing for. wake is the stream's, told
	// of each change. last is the frame the last fill filled from, once one
	// did. starts and stops count the reads of the capture begun and ended.
	mu     sync.Mutex
	frame  int
	filled map[*byte]int
	last   int
	any    bool
	wake   func()
	starts int
	stops  int
	// others counts the other streams that read the capture.
	others int
}

// share has others other streams read the capture.
func (f *fakeFill) share(others int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.others = others
}

func (f *fakeFill) Alone() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.others == 0
}

// fakeClock is a time that moves when a test advances it.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *fakeClock) time() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// reads is how many times the capture's read began and ended.
func (f *fakeFill) reads() (starts, stops int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.starts, f.stops
}

// change publishes a new frame, or moves the pointer the stream paints over
// them, and tells the stream.
func (f *fakeFill) change() {
	f.mu.Lock()
	f.frame++
	wake := f.wake
	f.mu.Unlock()
	if wake != nil {
		wake()
	}
}

func (f *fakeFill) Notify(wake func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.wake = wake
}

func (f *fakeFill) Info() capture.StreamInfo { return f.info }

func (f *fakeFill) DmabufFormats() ([]capture.DmabufFormat, error) {
	f.asked++
	if f.formats == nil {
		return nil, fmt.Errorf("%w: the shared capture's session takes no dmabuf", capture.ErrUnsupported)
	}
	return f.formats, nil
}

func (f *fakeFill) Start() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts++
}

func (f *fakeFill) Stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stops++
}

func (f *fakeFill) Changed() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.any && f.frame != f.last
}

func (f *fakeFill) Fill(dst []byte) ([]capture.Rect, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.empty {
		return nil, false
	}
	f.fills++
	f.last, f.any = f.frame, true
	if f.filled == nil {
		f.filled = map[*byte]int{}
	}
	if at, ok := f.filled[&dst[0]]; ok && at == f.frame {
		return []capture.Rect{}, true
	}
	f.filled[&dst[0]] = f.frame
	for at := 0; at+4 <= len(dst); at += 4 {
		copy(dst[at:at+4], f.pixel[:])
	}
	return f.rects, true
}

// shmFill is the shared capture of the streams' 64x32 target in the tests
// here, filling one frame of one rect with a known pixel.
func shmFill() *fakeFill {
	return &fakeFill{
		info:  capture.StreamInfo{Width: 64, Height: 32, Stride: 256, Format: capture.FormatXRGB8888},
		rects: []capture.Rect{{X: 4, Y: 6, Width: 8, Height: 2}},
		pixel: [4]byte{0x11, 0x22, 0x33, 0xff},
	}
}

// probedCapture is a capture a stream opens for its layouts and closes again
// without copying into it.
type probedCapture struct {
	formats []capture.DmabufFormat
	closed  bool
}

func (p *probedCapture) Formats() ([]capture.DmabufFormat, error) { return p.formats, nil }

func (p *probedCapture) Capture(*capture.DmabufBuffer) (capture.FrameInfo, error) {
	return capture.FrameInfo{}, errors.New("a probe copies nothing")
}

func (p *probedCapture) Close() error {
	p.closed = true
	return nil
}

// A target another stream captures refuses the probe a session of its own: the
// stream takes the dmabuf layouts the target's shared capture's session takes,
// so it still streams GPU buffers, filled by upload. A stream alone on the
// target takes them from its own probe, and a probe or a capture that names no
// dmabuf stays an error rather than a guess.
func TestAJoiningStreamOffersTheSharedCapturesDmabufFormats(t *testing.T) {
	shared := shmFill()
	shared.formats = []capture.DmabufFormat{{
		Fourcc: fourcc.ABGR8888, Width: 64, Height: 32, Modifiers: linearOnly, Device: 3,
	}}
	claimed := func() (capture.DmabufCapture, error) { return nil, capture.ErrSourceClaimed }
	offered, err := preferredDmabufFormat(claimed, shared)
	if err != nil {
		t.Fatalf("a stream joining a shared target found no dmabuf: %v", err)
	}
	if offered.Fourcc != fourcc.ABGR8888 || offered.Device != 3 || !slices.Equal(offered.Modifiers, linearOnly) || shared.asked != 1 {
		t.Errorf("the joining stream offers %+v after %d asks, want the shared capture's own layout", offered, shared.asked)
	}

	// Its buffers are its own GPU buffers all the same: the shared capture's
	// session takes a 32-bit dmabuf of frames the compositor puts in 24-bit shm.
	dev, sess := &fakeDevice{}, newFakeSession()
	sess.openErr = capture.ErrSourceClaimed
	src, err := newGPUSource(gpuDepsOf(fixedShm{64, 32, 192}, dev, sess).fedBy(shared), dmabufOffer{format: offered, layouts: []dmabufprobe.Layout{{Modifier: fourcc.Linear}}, probe: probeImport})
	if err != nil {
		t.Fatalf("a joined stream took no GPU buffers: %v", err)
	}
	t.Cleanup(src.Close)
	b, err := src.AllocDmabuf()
	if err != nil {
		t.Fatalf("a joined stream allocated no buffer: %v", err)
	}
	t.Cleanup(b.Release)
	if d := b.alloc.(*fakeAllocation).b; d.Format != fourcc.ABGR8888 || d.Width != 64 || d.Height != 32 {
		t.Errorf("the joined stream's buffer is a %dx%d %s one, want a dmabuf of the shared capture's layout", d.Width, d.Height, d.Format)
	}
	if sess.opened != 0 {
		t.Errorf("the joined stream opened %d sessions of its own, want the shared capture's only", sess.opened)
	}

	// Alone on the target, the stream takes the probe's own layout, and asks
	// the shared capture for nothing.
	lone := shmFill()
	byProbe := &probedCapture{formats: []capture.DmabufFormat{offer()}}
	offered, err = preferredDmabufFormat(func() (capture.DmabufCapture, error) { return byProbe, nil }, lone)
	if err != nil || offered.Fourcc != fourcc.XRGB8888 || lone.asked != 0 || !byProbe.closed {
		t.Errorf("a stream alone on the target took %+v (%v), want its probe's own layout", offered, err)
	}

	// No layout is guessed from the refusal of a probe the compositor cannot
	// serve, nor from a shared capture that names none.
	if _, err := preferredDmabufFormat(func() (capture.DmabufCapture, error) { return nil, capture.ErrUnsupported }, shared); !errors.Is(err, capture.ErrUnsupported) {
		t.Errorf("a probe against no dmabuf gave %v, want the compositor's error", err)
	}
	if _, err := preferredDmabufFormat(claimed, shmFill()); !errors.Is(err, capture.ErrUnsupported) {
		t.Errorf("a shared capture with no dmabuf gave %v, want ErrUnsupported", err)
	}
}

// copyEnded is a wake channel for the copies a source runs, and the function
// they call.
func copyEnded() (<-chan struct{}, func()) {
	woken := make(chan struct{}, 8)
	return woken, func() { woken <- struct{}{} }
}

// A target another stream holds the capture of takes the stream's GPU buffers
// all the same, filled from the target's shared capture: a wlroots compositor
// gives a still target's frame to one session only, so the second stream does
// not open one.
func TestAClaimedTargetIsFilledFromTheSharedCapture(t *testing.T) {
	for _, stride := range []int{256, 320} {
		t.Run(fmt.Sprintf("rows of %d bytes", stride), func(t *testing.T) {
			dev, sess := &fakeDevice{}, newFakeSession()
			sess.openErr = capture.ErrSourceClaimed
			fill := shmFill()
			fill.info.Stride = stride
			src, err := newGPUSource(gpuDepsOf(shm64x32(), dev, sess).fedBy(fill), linearOffer(probeImport))
			if err != nil {
				t.Fatal(err)
			}
			defer src.Close()
			woken, wake := copyEnded()
			src.NotifyFrames(wake)

			buf, err := src.AllocDmabuf()
			if err != nil {
				t.Fatalf("a target another stream captures took no buffer: %v", err)
			}
			alloc := buf.alloc.(*fakeAllocation)
			if sess.opened != 0 {
				t.Errorf("the claimed stream opened a capture of its own %d times", sess.opened)
			}
			if _, ok := src.FillDmabuf(buf); ok {
				t.Fatal("a buffer went out before its upload landed")
			}
			waittest.For(t, woken, "the upload into the stream's first buffer")
			if fill.fills != 1 {
				t.Fatalf("the shared capture filled %d buffers, want 1", fill.fills)
			}
			want := image.Rect(4, 6, 12, 8)
			if len(alloc.uploaded) != 1 || alloc.uploaded[0].rect != want || alloc.uploaded[0].stride != stride {
				t.Fatalf("uploaded %+v, want %v at the frames' stride %d", alloc.uploaded, want, stride)
			}
			if alloc.uploaded[0].pixel != [4]byte{0x11, 0x22, 0x33, 0xff} {
				t.Errorf("uploaded the pixel %x, want the shared frame's", alloc.uploaded[0].pixel)
			}
			damage, ok := src.FillDmabuf(buf)
			if !ok || len(damage) != 1 || damage[0] != (pipewire.Rect{X: 4, Y: 6, Width: 8, Height: 2}) {
				t.Fatalf("the uploaded buffer's frame = %v, %v; want the shared frame's damage", damage, ok)
			}
		})
	}

	t.Run("rows shorter than the width end the stream", func(t *testing.T) {
		sess := newFakeSession()
		sess.openErr = capture.ErrSourceClaimed
		fill := shmFill()
		fill.info.Stride = 200
		src, err := newGPUSource(gpuDepsOf(shm64x32(), &fakeDevice{}, sess).fedBy(fill), linearOffer(probeImport))
		if err != nil {
			t.Fatal(err)
		}
		defer src.Close()
		if buf, err := src.AllocDmabuf(); err == nil {
			buf.Release()
		}
		waittest.For(t, src.watch.ended, "the stream to end for a shared capture whose rows are shorter than its width")
		if fill.fills != 0 {
			t.Errorf("the shared capture filled %d buffers of rows it does not have", fill.fills)
		}
	})

	t.Run("a capture that fails another way is no upload", func(t *testing.T) {
		sess := newFakeSession()
		sess.openErr = capture.ErrUnsupported
		src, err := newGPUSource(gpuDepsOf(shm64x32(), &fakeDevice{}, sess).fedBy(shmFill()), linearOffer(probeImport))
		if err != nil {
			t.Fatal(err)
		}
		defer src.Close()
		if _, err := src.AllocDmabuf(); !errors.Is(err, capture.ErrUnsupported) {
			t.Fatalf("AllocDmabuf = %v, want the capture's own error", err)
		}
	})

	t.Run("a capture with no frame yet fills no buffer until its first", func(t *testing.T) {
		fill := shmFill()
		fill.empty = true
		src, woken := claimedSource(t, fill, time.Now)
		src.refresh = time.Hour
		buf, err := src.AllocDmabuf()
		if err != nil {
			t.Fatal(err)
		}
		defer buf.Release()
		for i := range 10 {
			if cycle(t, src, buf) {
				t.Fatalf("cycle %d sent a buffer with no frame", i)
			}
		}
		if n := woken.Load(); n != 0 {
			t.Fatalf("a capture with no frame woke the producer %d times", n)
		}
		fill.mu.Lock()
		fill.empty = false
		fill.mu.Unlock()
		fill.change()
		if cycle(t, src, buf) || !cycle(t, src, buf) {
			t.Fatal("the capture's first frame did not go out")
		}
	})
}

// A stream whose claim a second stream of the target revokes fills its next
// buffer from the target's shared capture.
func TestARevokedTargetIsFilledFromTheSharedCapture(t *testing.T) {
	dev, sess := &fakeDevice{}, newFakeSession()
	fill := shmFill()
	src, err := newGPUSource(gpuDepsOf(shm64x32(), dev, sess).fedBy(fill), linearOffer(probeImport))
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	woken, wake := copyEnded()
	src.NotifyFrames(wake)

	buf, err := src.AllocDmabuf()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := src.FillDmabuf(buf); ok {
		t.Fatal("a buffer went out before its copy landed")
	}
	// The window changes into another stream's capture: this one's session is
	// revoked while its copy waits.
	waittest.For(t, sess.started, "the stream's copy")
	sess.results <- capture.ErrRevoked
	waittest.For(t, woken, "the frame the revocation left")
	if fill.fills != 1 {
		t.Fatalf("the shared capture filled %d buffers after the revoke, want 1", fill.fills)
	}
	alloc := buf.alloc.(*fakeAllocation)
	if len(alloc.uploaded) != 1 {
		t.Fatalf("uploaded %d rects after the revoke, want the shared frame's", len(alloc.uploaded))
	}
	damage, ok := src.FillDmabuf(buf)
	if !ok || len(damage) != 1 || damage[0] != (pipewire.Rect{X: 4, Y: 6, Width: 8, Height: 2}) {
		t.Fatalf("the revoked stream's frame = %v, %v; want the shared frame's damage", damage, ok)
	}
}

// claimedSource is a GPU stream of a target another stream holds the capture
// of, filled from fill, with the producer's wakes counted.
func claimedSource(t *testing.T, fill *fakeFill, now func() time.Time) (*gpuSource, *atomic.Int64) {
	t.Helper()
	sess := newFakeSession()
	sess.openErr = capture.ErrSourceClaimed
	deps := gpuDepsOf(shm64x32(), &fakeDevice{}, sess).fedBy(fill)
	deps.now = now
	src, err := newGPUSource(deps, linearOffer(probeImport))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(src.Close)
	var woken atomic.Int64
	src.NotifyFrames(func() { woken.Add(1) })
	return src, &woken
}

// cycle is one producer cycle on buf: the buffer goes out if a frame is ready
// in it, else a copy into it starts, which the cycle waits to be filed.
func cycle(t *testing.T, src *gpuSource, buf *streamBuffer) bool {
	t.Helper()
	if _, ok := src.FillDmabuf(buf); ok {
		return true
	}
	waittest.Until(t, func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.inflight == nil
	}, "the copy to be filed")
	return false
}

// A GPU stream filled from a still target's shared capture sends nothing over
// any number of producer cycles and does not wake the producer: no upload,
// not even an empty one. A change — a frame, or a move of the pointer the
// stream paints — wakes it once, and the next cycles send exactly one frame,
// with the change's damage, before the stream is quiet again.
func TestAStillSharedTargetSendsNothingUntilItChanges(t *testing.T) {
	fill := shmFill()
	src, woken := claimedSource(t, fill, time.Now)
	src.refresh = time.Hour
	buf, err := src.AllocDmabuf()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(buf.Release)
	alloc := buf.alloc.(*fakeAllocation)
	sent := func(cycles int) int {
		n := 0
		for range cycles {
			if cycle(t, src, buf) {
				n++
			}
		}
		return n
	}
	if n := sent(2); n != 1 {
		t.Fatalf("the first frame went out %d times in two cycles, want once", n)
	}
	const still = 100
	wakes, uploads := woken.Load(), len(alloc.uploaded)
	if n := sent(still); n != 0 {
		t.Fatalf("%d cycles of a still target sent %d buffers", still, n)
	}
	if woken.Load() != wakes || len(alloc.uploaded) != uploads {
		t.Fatalf("%d cycles of a still target woke the producer %d times and uploaded %d rects", still, woken.Load()-wakes, len(alloc.uploaded)-uploads)
	}
	for i := range 3 {
		fill.change()
		if got := woken.Load() - wakes; got != 1 {
			t.Fatalf("change %d woke the producer %d times, want once", i, got)
		}
		if _, ok := src.FillDmabuf(buf); ok {
			t.Fatalf("change %d sent a buffer before a copy filled it", i)
		}
		waittest.Until(t, func() bool { return woken.Load()-wakes == 2 }, fmt.Sprintf("the upload of change %d", i))
		damage, ok := src.FillDmabuf(buf)
		if !ok || len(damage) != 1 || damage[0] != (pipewire.Rect{X: 4, Y: 6, Width: 8, Height: 2}) {
			t.Fatalf("change %d went out as %v, %v; want its damage", i, damage, ok)
		}
		wakes = woken.Load()
		if n := sent(still); n != 0 {
			t.Fatalf("change %d went out %d more times over %d still cycles", i, n, still)
		}
		if woken.Load() != wakes {
			t.Fatalf("change %d woke the producer %d more times over %d still cycles", i, woken.Load()-wakes, still)
		}
	}
}

// A buffer the consumer has the target's newest frame in another buffer of is
// not sent again: one change goes out once, in whichever buffer is filled
// first, though the others are behind it.
func TestAChangeGoesOutInOneBuffer(t *testing.T) {
	fill := shmFill()
	src, _ := claimedSource(t, fill, time.Now)
	src.refresh = time.Hour
	var bufs []*streamBuffer
	for range 3 {
		b, err := src.AllocDmabuf()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(b.Release)
		bufs = append(bufs, b)
	}
	for round := range 3 {
		sent := 0
		for range 4 {
			for _, b := range bufs {
				if cycle(t, src, b) {
					sent++
				}
			}
		}
		if sent != 1 {
			t.Fatalf("round %d: one frame went out in %d buffers", round, sent)
		}
		fill.change()
	}
}

// A target still for the refresh sends the frame its buffer holds once
// again, as damage of the whole frame, and then waits for the next refresh;
// the stream keeps a still share moving for consumers that stall without
// frames.
func TestAStillSharedTargetSendsItsFrameAgainAtTheRefresh(t *testing.T) {
	fill := shmFill()
	src, woken := claimedSource(t, fill, time.Now)
	src.refresh = 5 * time.Millisecond
	buf, err := src.AllocDmabuf()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(buf.Release)
	if cycle(t, src, buf) || !cycle(t, src, buf) {
		t.Fatal("the first frame did not go out with the second cycle")
	}
	alloc := buf.alloc.(*fakeAllocation)
	uploads := len(alloc.uploaded)
	for i := range 3 {
		wakes := woken.Load()
		if cycle(t, src, buf) {
			t.Fatalf("refresh %d: a still frame went out before the refresh", i)
		}
		waittest.Until(t, func() bool { return woken.Load() > wakes }, fmt.Sprintf("refresh %d", i))
		cycle(t, src, buf)
		damage, ok := src.FillDmabuf(buf)
		if !ok || len(damage) != 0 {
			t.Fatalf("refresh %d went out as %v, %v; want the whole frame again", i, damage, ok)
		}
	}
	if len(alloc.uploaded) != uploads {
		t.Fatalf("the refreshes uploaded %d rects into a buffer that holds the frame", len(alloc.uploaded)-uploads)
	}
}

// sharedSource is a GPU stream on a target whose shared capture fill another
// stream read when it took its buffers, so its own capture was refused: it
// fills its one buffer by upload, its first frame went out, and its clock is a
// test's. Its own session opens from here on unless refused.
func sharedSource(t *testing.T, fill *fakeFill) (*gpuSource, *fakeSession, *fakeDevice, *fakeClock, *streamBuffer) {
	t.Helper()
	clock := &fakeClock{now: time.Unix(1_000_000, 0).UTC()}
	src, _ := claimedSource(t, fill, clock.time)
	src.refresh = time.Hour
	buf, err := src.AllocDmabuf()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(buf.Release)
	if cycle(t, src, buf) || !cycle(t, src, buf) {
		t.Fatal("the first frame did not go out with the second cycle")
	}
	if from := sourceOf(src); from != fromSharedCapture {
		t.Fatalf("a refused stream's frames come from %d, want the shared capture", from)
	}
	sess := src.cap.(*fakeSession)
	sess.refuse(nil)
	return src, sess, src.dev.(*fakeDevice), clock, buf
}

// sharedChange has the target change, runs the copy that takes it, and
// returns the frame that went out.
func sharedChange(t *testing.T, src *gpuSource, fill *fakeFill, buf *streamBuffer) []pipewire.Rect {
	t.Helper()
	fill.change()
	if cycle(t, src, buf) {
		t.Fatal("the change went out before its copy ran")
	}
	damage, ok := src.FillDmabuf(buf)
	if !ok {
		t.Fatal("the change did not go out")
	}
	return damage
}

// A stream another stream's reader pushed onto the target's shared capture
// goes back to its own session, zero-copy, once that reader left: at the first
// change a refresh interval at least after it left its own capture, which the
// session it opens sends once, with nothing uploaded and no buffer allocated.
// A change before the interval is up goes out by upload.
func TestASharedStreamReturnsToZeroCopyOnceTheOtherReaderLeaves(t *testing.T) {
	fill := shmFill()
	fill.share(1)
	src, sess, dev, clock, buf := sharedSource(t, fill)
	alloc := buf.alloc.(*fakeAllocation)
	tries, opened := sess.opens()
	fill.share(0)

	upload := []pipewire.Rect{{X: 4, Y: 6, Width: 8, Height: 2}}
	if damage := sharedChange(t, src, fill, buf); !slices.Equal(damage, upload) {
		t.Fatalf("a change within the interval went out as %v, want the shared capture's %v", damage, upload)
	}
	if now, _ := sess.opens(); now != tries {
		t.Fatalf("a change within the interval asked for the session %d times", now-tries)
	}

	uploads, allocs := len(alloc.uploaded), len(dev.sizes)
	clock.advance(time.Hour)
	fill.change()
	if _, ok := src.FillDmabuf(buf); ok {
		t.Fatal("the change went out before a copy took it")
	}
	sess.land(t, src, nil)
	damage, ok := src.FillDmabuf(buf)
	if want := []pipewire.Rect{{X: 1, Y: 2, Width: 3, Height: 4}}; !ok || !slices.Equal(damage, want) {
		t.Fatalf("the change after the reader left went out as %v, %v; want the session's frame %v", damage, ok, want)
	}
	if from := sourceOf(src); from != fromOwnCapture {
		t.Fatalf("after the reader left the frames come from %d, want the stream's own capture", from)
	}
	if _, now := sess.opens(); now != opened+1 {
		t.Fatalf("the session opened %d times, want once more than the %d before", now, opened)
	}
	if starts, stops := fill.reads(); starts != 1 || stops != 1 {
		t.Fatalf("the shared capture's read began %d times and ended %d, want once each", starts, stops)
	}
	if len(alloc.uploaded) != uploads || len(dev.sizes) != allocs {
		t.Fatalf("the change uploaded %d rects and allocated %d buffers, want none", len(alloc.uploaded)-uploads, len(dev.sizes)-allocs)
	}
	if _, ok := src.FillDmabuf(buf); ok {
		t.Fatal("the change went out twice")
	}
	waittest.For(t, sess.started, "the next copy to wait on the session")
	if _, ok := src.FillDmabuf(buf); ok {
		t.Fatal("a frame went out while the session waits for the target to change")
	}
}

// While the other stream's reader stays, every change goes out by upload,
// however long the stream has been off its own capture: nothing asks for the
// session, reads the shared capture anew or allocates a buffer.
func TestASharedStreamStaysOnTheSharedCaptureWhileTheOtherReaderStays(t *testing.T) {
	fill := shmFill()
	fill.share(1)
	src, sess, dev, clock, buf := sharedSource(t, fill)
	alloc := buf.alloc.(*fakeAllocation)
	tries, _ := sess.opens()
	uploads, allocs := len(alloc.uploaded), len(dev.sizes)
	upload := []pipewire.Rect{{X: 4, Y: 6, Width: 8, Height: 2}}
	for i := range 3 {
		clock.advance(time.Hour)
		if damage := sharedChange(t, src, fill, buf); !slices.Equal(damage, upload) {
			t.Fatalf("change %d went out as %v, want the shared capture's %v", i, damage, upload)
		}
	}
	if now, _ := sess.opens(); now != tries {
		t.Fatalf("three changes asked for the session %d times while another stream reads", now-tries)
	}
	if starts, stops := fill.reads(); starts != 1 || stops != 0 {
		t.Fatalf("the shared capture's read began %d times and ended %d, want once and never", starts, stops)
	}
	if len(alloc.uploaded) != uploads+3 || len(dev.sizes) != allocs {
		t.Fatalf("three changes uploaded %d rects and allocated %d buffers, want three and none", len(alloc.uploaded)-uploads, len(dev.sizes)-allocs)
	}
	if from := sourceOf(src); from != fromSharedCapture {
		t.Fatalf("the frames come from %d, want the shared capture", from)
	}
}
