package app

import (
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/gputest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/buffer"
	"github.com/stubbedev/lys/ui/internal/scale"
	"github.com/stubbedev/lys/ui/internal/window"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

type gpuHarness struct {
	*paintHarness
	carried []gpu.Carry
	targets []*buffer.Buffer
}

func newGPUHarness(root widget.Widget, w, hgt int) *gpuHarness {
	g := &gpuHarness{paintHarness: newPaintHarness(root, w, hgt)}
	wnd := g.wnd
	wnd.renderer = &gpuRenderer{
		dmabufs: buffer.NewDmabufs(time.Now),
		name:    "test", rec: render.NewRecorder(1, 1, render.DeviceScale{Num: 1, Denom: 1}), wake: func(time.Duration) {},
		render: func(_ *render.List, _ *gpu.Target, carry []gpu.Carry, _ bool) (gpuFrame, error) {
			g.carried = append(g.carried[:0], carry...)
			return gpuFrame{}, nil
		},
	}
	wnd.newBuffer = func(buffer.Extent) (*buffer.Buffer, error) {
		bw, bh := wnd.layoutSize()
		dw, dh := scale.DeviceSize(bw, wnd.frac120), scale.DeviceSize(bh, wnd.frac120)
		b := &buffer.Buffer{Width: dw, Height: dh, Scale: 1, Stale: buffer.RegionOf(render.Rect{W: dw, H: dh}), Target: &gpu.Target{}}
		g.targets = append(g.targets, b)
		return b, nil
	}
	wnd.pool = buffer.New(wnd.allocator(), 3)
	return g
}

func TestAGPUResizeStepPaintsTheBandItGrewBy(t *testing.T) {
	g := newGPUHarness(widget.NewBox(widget.Column, 4, 8), 400, 600)
	g.frame()
	g.wnd.host.(*fakeHost).resizeTo(410, 600)
	g.wnd.syncSize()
	painted, _ := g.frame()
	if limit := 10 * 600; painted > limit {
		t.Errorf("a 10 px growth painted %d px, want the band it grew by, at most %d", painted, limit)
	}
	if len(g.carried) == 0 || g.carried[0].From != g.targets[0].Target {
		t.Fatalf("the step carried %v, want the last size's target", g.carried)
	}
}

func TestAGPURescaleCarriesNothing(t *testing.T) {
	g := newGPUHarness(widget.NewBox(widget.Column, 4, 8), 400, 600)
	g.frame()
	g.wnd.rescale(240)
	painted, _ := g.frame()
	if want := 800 * 1200; painted < want {
		t.Errorf("a rescale painted %d px, want the whole %d", painted, want)
	}
	if len(g.carried) != 0 {
		t.Errorf("a rescale carried %v, want nothing", g.carried)
	}
}

func TestAShmRescaleCopiesNothing(t *testing.T) {
	h := newPaintHarness(widget.NewBox(widget.Column, 4, 8), 400, 600)
	h.frame()
	h.wnd.rescale(240)
	painted, _ := h.frame()
	if want := 800 * 1200; painted < want {
		t.Errorf("a rescale painted %d px, want the whole %d", painted, want)
	}
	if n := h.wnd.pool.CopiedPixels(); n != 0 {
		t.Errorf("a rescale copied %d px of the old scale's frame it then repainted", n)
	}
}

type resizingHost struct {
	fakeHost
	state window.State
}

func (h *resizingHost) State() window.State { return h.state }

type dragRig struct {
	*paintHarness
	dev     *gpu.Device
	host    *resizingHost
	sc      *fakeScaleWire
	targets []*buffer.Buffer
}

func newDragRig(t *testing.T, w, hgt int) *dragRig {
	return newDragRigOf(t, widget.NewBox(widget.Column, 4, 8), w, hgt)
}

func newDragRigOf(t *testing.T, root widget.Widget, w, hgt int) *dragRig {
	t.Helper()
	if _, err := gputest.SetupTest(t); err != nil {
		t.Fatal(err)
	}
	dev, err := gpu.Open(xdg.OS)
	if err != nil {
		if gputest.Enabled() {
			t.Fatal(err)
		}
		t.Skipf("no GPU: %v", err)
	}
	t.Cleanup(dev.Close)
	r := &dragRig{paintHarness: newPaintHarness(root, w, hgt), dev: dev, sc: &fakeScaleWire{viewport: true}}
	r.host = &resizingHost{}
	r.host.w, r.host.h = w, hgt
	wnd := r.wnd
	wnd.host, wnd.sc = r.host, r.sc
	wnd.renderer = &gpuRenderer{
		dmabufs: buffer.NewDmabufs(time.Now),
		name:    "test", rec: render.NewRecorder(1, 1, render.DeviceScale{Num: 1, Denom: 1}), wake: func(time.Duration) {},
		render: func(*render.List, *gpu.Target, []gpu.Carry, bool) (gpuFrame, error) { return gpuFrame{}, nil },
	}
	wnd.newBuffer = func(ext buffer.Extent) (*buffer.Buffer, error) {
		tg, err := dev.NewOffscreen(ext.Storage.W, ext.Storage.H)
		if err != nil {
			return nil, err
		}
		c := ext.Content
		b := &buffer.Buffer{Width: c.W, Height: c.H, Storage: ext.Storage, Scale: 1, Stale: buffer.RegionOf(render.Rect{W: c.W, H: c.H}), Target: tg}
		r.targets = append(r.targets, b)
		r.bufs = append(r.bufs, b)
		return b, nil
	}
	wnd.pool = buffer.New(wnd.allocator(), buffer.SurfaceBuffers)
	return r
}

func (r *dragRig) step(w, hgt int) {
	r.host.resizeTo(w, hgt)
	r.wnd.syncSize()
	r.frame()
}

func TestADragAllocatesOnlyWhenItLeavesABucket(t *testing.T) {
	r := newDragRig(t, 300, 200)
	r.frame()
	r.host.state.Resizing = true
	made := len(r.targets)
	if !r.wnd.syncSize() {
		t.Fatal("the drag's start made no frame to ready its buffers in")
	}
	r.frame()
	if n := len(r.targets) - made; n != 2 {
		t.Errorf("the drag's start readied %d targets, want the frame's and a spare", n)
	}
	made, deferred := len(r.targets), r.wnd.pool.Deferrals()
	for i := range 30 {
		r.step(301+i, 201+i/2)
	}
	if n := len(r.targets) - made; n != 0 {
		t.Errorf("30 steps within one bucket allocated %d targets, want none", n)
	}
	if n := r.wnd.pool.Deferrals() - deferred; n != 0 {
		t.Errorf("30 steps deferred %d frames, want none", n)
	}
	last := r.wnd.pool.Front()
	if last == nil || last.Width != 330 || last.Height != 215 || last.Storage != (buffer.Size{W: 512, H: 256}) {
		t.Fatalf("the last step showed %+v, want 330x215 content in a 512x256 target", last)
	}
	if got := r.sc.crops[len(r.sc.crops)-1]; got != [2]int{330, 215} {
		t.Errorf("the last step cropped %v, want the 330x215 content", got)
	}

	made = len(r.targets)
	r.step(520, 215)
	if n := len(r.targets) - made; n != 2 {
		t.Errorf("leaving the bucket allocated %d targets, want the frame's and a spare", n)
	}
	if front := r.wnd.pool.Front(); front.Storage != (buffer.Size{W: 768, H: 256}) {
		t.Errorf("past the bucket the frame drew into %v, want the next bucket", front.Storage)
	}

	made = len(r.targets)
	r.host.state.Resizing = false
	if !r.wnd.syncSize() {
		t.Fatal("the drag's end at the size it reached repainted nothing")
	}
	r.frame()
	front := r.wnd.pool.Front()
	if n := len(r.targets) - made; n != 1 || front.Cropped() || front.Storage != (buffer.Size{W: 520, H: 215}) {
		t.Errorf("after the drag %d targets were made and the frame showed %+v, want one exact 520x215 target", n, front)
	}
	if got := r.sc.crops[len(r.sc.crops)-1]; got != [2]int{} {
		t.Errorf("after the drag the surface crops %v, want the whole buffer", got)
	}
}

func TestAResizeWithoutADragAllocatesExactly(t *testing.T) {
	r := newDragRig(t, 300, 200)
	r.frame()
	made := len(r.targets)
	for i := range 3 {
		r.step(301+i, 200)
	}
	if n := len(r.targets) - made; n < 3 {
		t.Errorf("3 configured sizes outside a drag made %d targets, want one each", n)
	}
	if front := r.wnd.pool.Front(); front.Cropped() || slices.ContainsFunc(r.sc.crops, func(c [2]int) bool { return c != [2]int{} }) {
		t.Errorf("outside a drag the frame showed %+v cropped %v, want exact buffers", front, r.sc.crops)
	}
}

func TestADragsFramesMatchAWholeRepaint(t *testing.T) {
	root := func() widget.Widget {
		box := widget.NewBox(widget.Column, 4, 8)
		box.Append(widget.NewProgressBar(0.4), false)
		return box
	}
	onDevice := func(r *dragRig) {
		r.wnd.renderer = deviceRenderer(r.dev)
		awaitPipelines(t, r.dev)
	}
	dragged := newDragRigOf(t, root(), 300, 200)
	onDevice(dragged)
	frame := func(r *dragRig) {
		if err := r.dev.Finish(); err != nil {
			t.Fatal(err)
		}
		r.frame()
	}
	frame(dragged)
	dragged.host.state.Resizing = true
	dragged.wnd.syncSize()
	frame(dragged)
	for _, size := range [][2]int{{310, 205}, {340, 230}, {320, 220}, {333, 241}} {
		dragged.host.resizeTo(size[0], size[1])
		dragged.wnd.syncSize()
		frame(dragged)
	}
	whole := newDragRigOf(t, root(), 333, 241)
	onDevice(whole)
	frame(whole)
	if err := dragged.dev.Finish(); err != nil {
		t.Fatal(err)
	}
	if err := whole.dev.Finish(); err != nil {
		t.Fatal(err)
	}
	gotB, wantB := dragged.wnd.pool.Front(), whole.wnd.pool.Front()
	if !gotB.Cropped() {
		t.Fatalf("the dragged frame drew into %v, want a bucketed target", gotB.Storage)
	}
	got, err := gotB.Target.ReadPixels()
	if err != nil {
		t.Fatal(err)
	}
	want, err := wantB.Target.ReadPixels()
	if err != nil {
		t.Fatal(err)
	}
	for y := range 241 {
		for x := range 333 {
			if got.RGBAAt(x, y) != want.RGBAAt(x, y) {
				t.Fatalf("(%d,%d) after the drag = %v, a whole repaint %v", x, y, got.RGBAAt(x, y), want.RGBAAt(x, y))
			}
		}
	}
}

// A layer surface sized to its content follows a size transition in
// the content in buckets on the GPU, as a resize drag does: every size
// the transition streams that the buckets hold reuses the buffers, and
// its end allocates exact ones.
func TestALayerInATransitionReusesBuffers(t *testing.T) {
	now := time.Unix(1750000000, 0)
	stack := widget.NewStack().Add("short", widget.NewSpacer(200, 40)).Add("tall", widget.NewSpacer(200, 200))
	stack.SetHomogeneous(false)
	stack.SetInterpolateSize(true)
	stack.SetTransition(widget.StackCrossfade, 200*time.Millisecond)
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(stack, false)
	r := newDragRigOf(t, root, 200, 40)
	r.pinClock(func() time.Time { return now })
	ls := socketLayer(t, 200, 40)
	r.wnd.layer = &LayerWindow{app: &Application{anim: anim.NewClock(time.Now), sess: wlsession.Unconnected()}, ls: ls, cfg: LayerConfig{OwnMotion: true}, fit: fitAxes{w: true, h: true}}
	t.Cleanup(widget.Host(root, r.wnd.anim))
	frame := func() {
		r.frame()
		c := ls.Config()
		r.host.resizeTo(int(c.Width), int(c.Height))
		r.wnd.syncSize()
		r.frame()
	}
	frame()
	frame()
	made := len(r.targets)
	stack.Show("tall")
	sizes := map[int]bool{}
	for steps := 0; r.wnd.anim.Active(); steps++ {
		if steps == 60 {
			t.Fatal("the transition did not land in 60 frames")
		}
		now = now.Add(anim.FrameInterval)
		r.wnd.anim.Tick(now)
		frame()
		sizes[r.wnd.lastH] = true
	}
	frame()
	if len(sizes) < 10 {
		t.Fatalf("the surface took %d sizes, want the transition streaming them", len(sizes))
	}
	if n := len(r.targets) - made; n > 4 {
		t.Errorf("%d sizes within one bucket allocated %d targets, want the bucketed pair at the start and the exact ones at the end", len(sizes), n)
	}
	if front := r.wnd.pool.Front(); front == nil || front.Cropped() || front.Height != 200 {
		t.Errorf("at rest the surface shows %+v, want an exact 200 px tall buffer", front)
	}
}
