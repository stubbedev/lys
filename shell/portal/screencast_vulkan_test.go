package portal

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/swaytest"
	"github.com/stubbedev/lys/lib/capture"
	"github.com/stubbedev/lys/lib/dmabufprobe"
	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/pipewire"
	"github.com/stubbedev/lys/lib/pipewire/pwtest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/shell/internal/apptest"
	"github.com/stubbedev/lys/shell/internal/gpuhost"
	"github.com/stubbedev/lys/shell/service/sharepickeripc"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// vulkanNode is the host's first render node, its device number, and
// the Vulkan allocator behind it. No device there is gpuhost.Absent
// (gpuhost.Node); an allocator that then fails to open fails.
func vulkanNode(t *testing.T) (string, uint64, gpuAllocator) {
	t.Helper()
	node, dev, _ := gpuhost.Node(t)
	a, err := openVulkanAllocator(dev)
	if err != nil {
		t.Fatalf("%s has a Vulkan device that fails to open: %v", node, err)
	}
	t.Cleanup(a.Close)
	return node, dev, a
}

// realDevice opens the Vulkan allocator on the host's first render node.
func realDevice(t *testing.T) gpuAllocator {
	t.Helper()
	_, _, a := vulkanNode(t)
	return a
}

// isDmabuf reports whether fd is an open dma-buf.
func isDmabuf(fd int) bool {
	target, err := os.Readlink(fmt.Sprintf("/proc/self/fd/%d", fd))
	return err == nil && strings.HasPrefix(target, "/dmabuf:")
}

// On the host's GPU the stream's buffers are linear XRGB8888 dmabufs,
// the layout every consumer imports, even where the device renders XR24
// only tiled (NVIDIA): the compositor's screencopy imports the probe,
// the PipeWire side gets one of the same layout, and releasing either
// closes its fd.
func TestVulkanBuffersAreLinearXRGBDmabufs(t *testing.T) {
	dev, cp := realDevice(t), probing(0)
	mods, err := dev.ExportModifiers(fourcc.XRGB8888)
	if err != nil {
		t.Fatal(err)
	}
	rendered, err := dev.Modifiers(fourcc.XRGB8888)
	if err != nil {
		t.Fatal(err)
	}
	src, err := newGPUSource(gpuDepsOf(shm64x32(), dev, cp), dmabufOffer{format: offer(), layouts: dmabufprobe.Layouts(mods, rendered, mods), probe: probeFirstFrame})
	if err != nil {
		t.Fatal(err)
	}
	if len(cp.got) != 1 {
		t.Fatalf("screencopy imported %d buffers, want the probe", len(cp.got))
	}
	probe := cp.got[0]
	if probe.Format != fourcc.XRGB8888 || probe.Width != 64 || probe.Height != 32 || len(probe.Planes) != 1 || probe.Planes[0].Stride < 64*4 {
		t.Errorf("screencopy imported %+v, want one XR24 64x32 plane", probe)
	}
	if probe.Modifier != fourcc.Linear {
		t.Errorf("the probe is in modifier %s, want linear among the %v the device exports XR24 in", probe.Modifier, mods)
	}
	if isDmabuf(probe.Planes[0].FD) || cp.destroyed != 1 {
		t.Errorf("the probe outlived the probe: fd still a dmabuf %v, imports destroyed %d", isDmabuf(probe.Planes[0].FD), cp.destroyed)
	}
	if src.Modifier() != probe.Modifier {
		t.Errorf("the stream offers modifier %s, want the probe's %s", src.Modifier(), probe.Modifier)
	}
	d, err := src.AllocDmabuf()
	if err != nil {
		t.Fatal(err)
	}
	fd := d.Fd()
	if !isDmabuf(fd) || d.Stride() != probe.Planes[0].Stride {
		t.Errorf("the PipeWire buffer: fd %d dmabuf %v stride %d, want a dmabuf of stride %d", fd, isDmabuf(fd), d.Stride(), probe.Planes[0].Stride)
	}
	t.Cleanup(src.Close)
	waittest.Until(t, func() bool { _, ok := src.FillDmabuf(d); return ok }, "a frame copied into the bound buffer")
	d.Release()
	if isDmabuf(fd) {
		t.Error("releasing the PipeWire buffer left its dmabuf open")
	}
}

// A device that renders XR24 in none of the offered modifiers (only the
// implicit layout, which Vulkan never allocates) declines the stream,
// naming both lists, with nothing left imported.
func TestVulkanDeclinesWithoutASharedModifier(t *testing.T) {
	dev, cp := realDevice(t), probing(0)
	_, err := newGPUSource(gpuDepsOf(shm64x32(), dev, cp), dmabufOffer{format: offer(), layouts: []dmabufprobe.Layout{{Modifier: fourcc.Invalid, Render: true}}, probe: probeFirstFrame})
	if !errors.Is(err, errNoDmabuf) || !strings.Contains(err.Error(), "none of the modifiers") {
		t.Fatalf("err = %v, want errNoDmabuf naming the modifier lists", err)
	}
	if len(cp.got) != 0 {
		t.Errorf("screencopy imported %d buffers", len(cp.got))
	}
}

// A DRM device no Vulkan device is behind is an error naming it.
func TestADeviceWithoutVulkanOpensNoAllocator(t *testing.T) {
	_, err := openVulkanAllocator(unix.Mkdev(1, 3))
	if err == nil || !strings.Contains(err.Error(), "DRM device 1:3") {
		t.Errorf("/dev/null's device number: %v, want an error naming DRM device 1:3", err)
	}
}

// Against a private headless sway rendering with Vulkan on the host's
// render node: the compositor names that device and the modifiers it
// imports, and an output streams zero-copy without a word; with no
// Vulkan device behind the named one it streams through shared memory,
// and says so once, with the reason.
func TestOutputStreamTakesTheGPUOrSaysWhyNot(t *testing.T) {
	node, dev, _ := vulkanNode(t)
	swaytest.Start(t, "WLR_RENDERER=vulkan", "WLR_RENDER_DRM_DEVICE="+node)
	pwtest.Start(t)
	c, err := capture.Connect()
	if err != nil {
		t.Fatal(err)
	}
	outs := c.Outputs()
	if len(outs) == 0 {
		t.Fatal("the headless sway has no output")
	}
	output := sharepickeripc.Target{Kind: sharepickeripc.TargetOutput, Name: outs[0].Name}
	offered, err := c.DmabufFormat(outs[0], capture.CursorHidden)
	if err != nil {
		t.Fatal(err)
	}
	if offered.Device != dev || len(offered.Modifiers) == 0 {
		t.Errorf("sway offers device %#x and modifiers %v, want %s's and at least one", offered.Device, offered.Modifiers, node)
	}
	_ = c.Close()

	logged := logtest.Capture(t)
	streams := screenStreams{openDevice: openVulkanAllocator, now: time.Now}
	zeroCopy(t, streams, output).Close()
	region := sharepickeripc.Target{Kind: sharepickeripc.TargetRegion, Name: output.Name, X: 10, Y: 20, Width: 200, Height: 100}
	s := zeroCopy(t, streams, region)
	if w, h := s.Size(); w != 200 || h != 100 {
		t.Errorf("the region's stream is %dx%d, want 200x100", w, h)
	}
	s.Close()
	if got := logged.String(); got != "" {
		t.Errorf("a zero-copy stream logged %q", got)
	}

	noVulkan := errors.New("no Vulkan device")
	s, err = screenStreams{openDevice: func(uint64) (gpuAllocator, error) { return nil, noVulkan }, now: time.Now}.start(output, cursorHidden, 30)
	if err != nil {
		t.Fatalf("no Vulkan device failed the stream instead of falling back: %v", err)
	}
	defer s.Close()
	if w, h := s.Size(); w <= 0 || h <= 0 || s.NodeID() == 0 {
		t.Errorf("the shm stream is %dx%d on node %d", w, h, s.NodeID())
	}
	want := "portal: screencast: output " + output.Name + " streams through shared memory: screencast: no dmabuf path: no Vulkan device\n"
	if got := logged.String(); got != want {
		t.Errorf("logged %q, want once %q", got, want)
	}
}

// zeroCopy starts target's stream, which must take the GPU and show on a
// PipeWire node.
func zeroCopy(t *testing.T, streams screenStreams, target sharepickeripc.Target) screenStream {
	t.Helper()
	s, err := streams.start(target, cursorHidden, 30)
	if err != nil {
		t.Fatalf("%s: %v", target.Payload(), err)
	}
	if src := s.(*pipewireStream).source; !isGPU(src) {
		s.Close()
		t.Fatalf("%s streams from %T, not zero-copy", target.Payload(), src)
	}
	if w, h := s.Size(); w <= 0 || h <= 0 || s.NodeID() == 0 {
		s.Close()
		t.Fatalf("%s streams %dx%d on node %d", target.Payload(), w, h, s.NodeID())
	}
	return s
}

func isGPU(src pipewire.Source) bool {
	_, ok := src.(*gpuSource)
	return ok
}

// sharedWindow maps a window on a's sway, showing label, and returns
// its toplevel identifier.
func sharedWindow(t *testing.T, a *app.Application, label *widget.Label) string {
	t.Helper()
	const appID = "dev.stubbe.lys.test.shared"
	swaytest.Msg(t, "for_window", `[app_id="`+appID+`"]`, "floating", "enable")
	opened := make(chan error, 1)
	a.Invoke(func() {
		_, err := a.NewWindow(app.WindowConfig{Title: "shared", AppID: appID, Width: 320, Height: 200, Root: label})
		opened <- err
	})
	if err := <-opened; err != nil {
		t.Fatal(err)
	}
	c, err := capture.Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var id string
	waittest.Until(t, func() bool {
		list, err := c.Toplevels()
		if err != nil {
			t.Fatal(err)
		}
		for _, tl := range list {
			if tl.AppID == appID && tl.Identifier != "" && settled(c, tl) {
				id = tl.Identifier
				return true
			}
		}
		return false
	}, "the shared window to list at a settled size")
	return id
}

// settled reports whether two captures of tl in a row have one size:
// the window floats at the size it asked for, so sway's tiling never
// resizes it under the stream, and it holds once its first frame is up.
func settled(c *capture.Client, tl capture.Toplevel) bool {
	var sizes [2][2]int
	for i := range sizes {
		f, err := c.CaptureToplevel(tl, capture.Options{})
		if err != nil {
			return false
		}
		sizes[i] = [2]int{f.Width, f.Height}
		time.Sleep(50 * time.Millisecond)
	}
	return sizes[0] == sizes[1]
}

// On the host's GPU a window share streams zero-copy too, over the
// window's capture session, and logs nothing; a consumer that takes
// only shared memory still gets frames from it. Without a Vulkan device
// it says why and streams through shared memory.
func TestWindowStreamTakesTheGPUOrSaysWhyNot(t *testing.T) {
	node, _, _ := vulkanNode(t)
	a := apptest.Run(t, "WLR_RENDERER=vulkan", "WLR_RENDER_DRM_DEVICE="+node)
	pwtest.Start(t)
	window := sharepickeripc.Target{Kind: sharepickeripc.TargetWindow, Name: sharedWindow(t, a, widget.NewLabel(widget.TextFace{Font: treetest.Font(t), Px: 14}, "shared", render.RGBA(255, 255, 255, 255)))}

	logged := logtest.Capture(t)
	streams := screenStreams{openDevice: openVulkanAllocator, now: time.Now}
	s := zeroCopy(t, streams, window)
	w, h := s.Size()
	consumer := pwtest.Consume(t, screencastNode)
	for range 2 {
		if size := consumer.Frame(t); size != uint32(w*h*4) {
			t.Fatalf("a shared-memory consumer of the GPU stream got %d bytes, want a %dx%d frame", size, w, h)
		}
	}
	s.Close()
	if got := logged.String(); got != "" {
		t.Errorf("a zero-copy window stream logged %q", got)
	}

	noVulkan := errors.New("no Vulkan device")
	shm, err := screenStreams{openDevice: func(uint64) (gpuAllocator, error) { return nil, noVulkan }, now: time.Now}.start(window, cursorHidden, 30)
	if err != nil {
		t.Fatalf("no Vulkan device failed the stream instead of falling back: %v", err)
	}
	defer shm.Close()
	want := "portal: screencast: window " + window.Name + " streams through shared memory: screencast: no dmabuf path: no Vulkan device\n"
	if got := logged.String(); got != want {
		t.Errorf("logged %q, want once %q", got, want)
	}
}

// windowGPUSource is the zero-copy source of the window id on dev, as
// startGPU readies one: over a capture connection of its own, beside the
// window's shared capture, which fills its buffers when it cannot copy the
// window itself.
func windowGPUSource(t *testing.T, dev gpuAllocator, id string) *gpuSource {
	t.Helper()
	c, err := capture.Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	tl, ok := findToplevel(c, id)
	if !ok {
		t.Fatal("the shared window is gone")
	}
	shm, err := capture.OpenToplevelStream(id, capture.CursorHidden)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = shm.Close() })
	shared := capture.NewSharedFill(shm)
	open := sessionOpener(c, tl, capture.CursorHidden)
	offered, err := preferredDmabufFormat(open, shared)
	if err != nil {
		t.Fatal(err)
	}
	_, layouts, err := screenStreams{openDevice: func(uint64) (gpuAllocator, error) { return dev, nil }, now: time.Now}.deviceLayouts(offered)
	if err != nil {
		t.Fatal(err)
	}
	src, err := newGPUSource(gpuDepsOf(&extSource{stream: shm, now: time.Now}, dev, &castCapture{c: c, open: open}).fedBy(shared), dmabufOffer{format: offered, layouts: layouts, probe: probeImport})
	if err != nil {
		t.Fatalf("the zero-copy path declined: %v", err)
	}
	t.Cleanup(src.Close)
	return src
}

// On the host's GPU the window's session copies into the stream's own
// GPU buffers: a buffer handed over goes out once the window painted
// into it, in the modifier the probe took.
func TestWindowSessionCopiesIntoTheStreamsBuffers(t *testing.T) {
	node, _, dev := vulkanNode(t)
	a := apptest.Run(t, "WLR_RENDERER=vulkan", "WLR_RENDER_DRM_DEVICE="+node)
	label := widget.NewLabel(widget.TextFace{Font: treetest.Font(t), Px: 14}, "shared", render.RGBA(255, 255, 255, 255))
	src := windowGPUSource(t, dev, sharedWindow(t, a, label))
	b, err := src.AllocDmabuf()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Release)
	if !isDmabuf(b.Fd()) {
		t.Fatalf("buffer fd %d is not a dmabuf", b.Fd())
	}
	var redrawn time.Time
	redraws := 0
	waittest.Until(t, func() bool {
		if _, ok := src.FillDmabuf(b); ok {
			return true
		}
		if time.Since(redrawn) >= 500*time.Millisecond {
			redrawn, redraws = time.Now(), redraws+1
			text := fmt.Sprintf("frame %d", redraws)
			a.Invoke(func() { label.SetText(text) })
		}
		return false
	}, "a frame to land in the stream's buffer")
}

// On the host's GPU a still window's stream sends the frame of the window's
// shared capture at the refresh, and goes back to its own session, zero-copy,
// with the window's next change: the shared capture has let go of the window,
// so sway sends the session the change at once.
func TestAStillWindowStreamReturnsToZeroCopyWhenTheWindowChanges(t *testing.T) {
	node, _, dev := vulkanNode(t)
	a := apptest.Run(t, "WLR_RENDERER=vulkan", "WLR_RENDER_DRM_DEVICE="+node)
	label := widget.NewLabel(widget.TextFace{Font: treetest.Font(t), Px: 14}, "shared", render.RGBA(255, 255, 255, 255))
	src := windowGPUSource(t, dev, sharedWindow(t, a, label))
	src.refresh = 100 * time.Millisecond
	b, err := src.AllocDmabuf()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Release)
	sent := func(what string, want frameSource) {
		t.Helper()
		waittest.Until(t, func() bool {
			_, ok := src.FillDmabuf(b)
			return ok && sourceOf(src) == want
		}, what)
	}
	sent("the window's frame from its own session", fromOwnCapture)
	sent("the still window's refresh from the shared capture", fromStillRefresh)
	a.Invoke(func() { label.SetText("changed") })
	sent("the window's change from its own session again", fromOwnCapture)
}
