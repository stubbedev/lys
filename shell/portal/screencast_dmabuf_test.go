package portal

import (
	"errors"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/dmabuf"
	"github.com/stubbedev/lys/lib/dmabufprobe"
	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/pipewire"
	"golang.org/x/sys/unix"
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
	t := &fakeAllocation{dmabuf.Buffer{Width: w, Height: h, Format: format, Modifier: modifier}}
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

type fakeAllocation struct{ b dmabuf.Buffer }

func (t *fakeAllocation) Dmabuf() dmabuf.Buffer { return t.b }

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
		src, err := newGPUSource(shm64x32(), dev, sess, offer(), []dmabufprobe.Layout{{Modifier: fourcc.Linear}}, probe)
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
		_, err := newGPUSource(shm64x32(), c.dev, c.sess, c.offered, []dmabufprobe.Layout{{Modifier: fourcc.Linear}}, probeFirstFrame)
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
	src, err := newGPUSource(shm64x32(), dev, sess, offer(), layouts, probeFirstFrame)
	if err != nil {
		t.Fatalf("a failed linear copy declined the GPU: %v", err)
	}
	if src.Modifier() != tiled || len(dev.asked) != 2 || dev.targets != 1 {
		t.Errorf("streams modifier %s after asking %v with %d render targets, want the tiling after linear, as a render target", src.Modifier(), dev.asked, dev.targets)
	}
	if sess.imported != sess.destroyed {
		t.Errorf("%d probes imported, %d destroyed", sess.imported, sess.destroyed)
	}
	if src, err := newGPUSource(shm64x32(), &fakeDevice{echo: true}, probing(1), offer(), layouts, probeImport); err != nil || src.Modifier() != fourcc.Linear {
		t.Errorf("a probe that only imports took %v, %v; want linear", src, err)
	}

	dev = &fakeDevice{echo: true}
	_, err = newGPUSource(shm64x32(), dev, probing(2), offer(), layouts, probeFirstFrame)
	if !errors.Is(err, errNoDmabuf) || !strings.Contains(err.Error(), "modifier linear:") || !strings.Contains(err.Error(), "modifier 0x0300000000606012:") {
		t.Errorf("every layout failing gave %v, want errNoDmabuf naming both", err)
	}
	for _, fd := range dev.fds {
		if open(fd) {
			t.Error("a declined probe leaked its buffer")
		}
	}
	if _, err := newGPUSource(shm64x32(), &fakeDevice{}, probing(0), offer(), nil, probeImport); !errors.Is(err, errNoDmabuf) {
		t.Errorf("no layout at all gave %v, want errNoDmabuf", err)
	}
}

type otherDmabuf struct{}

func (otherDmabuf) Fd() int        { return -1 }
func (otherDmabuf) Offset() uint32 { return 0 }
func (otherDmabuf) Stride() uint32 { return 0 }
func (otherDmabuf) Release()       {}

// A GPU compositor's shm and dmabuf formats differ: the stream offers
// each its own.
func TestProbeTakesADmabufFormatOtherThanTheShmOne(t *testing.T) {
	shm24 := fixedShm{64, 32, 192}
	offered := capture.DmabufFormat{Fourcc: capture.FormatABGR8888.Fourcc(), Width: 64, Height: 32}
	src, err := newGPUSource(shm24, &fakeDevice{}, probing(0), offered, []dmabufprobe.Layout{{Modifier: fourcc.Linear}}, probeFirstFrame)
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
