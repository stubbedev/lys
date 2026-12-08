package app

import (
	"errors"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/lib/wlr"

	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/animclock"
	"github.com/stubbedev/lys/ui/internal/buffer"
	"github.com/stubbedev/lys/ui/internal/layersurface"
	"github.com/stubbedev/lys/ui/internal/surfx"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

type socketShell struct{ shell *wlr.ZwlrLayerShellV1 }

func (s socketShell) LayerShell() *wlr.ZwlrLayerShellV1 { return s.shell }
func (s socketShell) LayerShellVersion() uint32         { return 4 }

// socketDisplay connects to a socket whose peer hands every byte the
// client sends to serve, and nothing back.
func socketDisplay(t *testing.T, serve func(io.Reader)) *wl.Display {
	t.Helper()
	path := filepath.Join(t.TempDir(), "wayland")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	display, err := wl.Connect(path)
	if err != nil {
		t.Fatal(err)
	}
	peer, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan struct{})
	go func() {
		serve(peer)
		close(served)
	}()
	t.Cleanup(func() {
		_ = display.Context().Close()
		<-served
		_ = peer.Close()
	})
	return display
}

// socketSurface binds the layer shell and the compositor on display and
// makes a layer surface of size w x h anchored on the bottom edge.
func socketSurface(t *testing.T, display *wl.Display, w, h uint32) (*wl.Surface, *layersurface.Surface) {
	t.Helper()
	ctx := display.Context()
	reg, err := display.GetRegistry()
	if err != nil {
		t.Fatal(err)
	}
	shell, comp := wlr.NewZwlrLayerShellV1(ctx), wl.NewCompositor(ctx)
	if err := errors.Join(reg.Bind(1, "zwlr_layer_shell_v1", 4, shell), reg.Bind(2, "wl_compositor", 6, comp)); err != nil {
		t.Fatal(err)
	}
	surf, err := comp.CreateSurface()
	if err != nil {
		t.Fatal(err)
	}
	ls, err := layersurface.New(socketShell{shell}, surf, nil, layersurface.Config{
		Anchor: layersurface.AnchorBottom,
		Width:  w,
		Height: h,
	})
	if err != nil {
		t.Fatal(err)
	}
	return surf, ls
}

// socketLayer is a layer surface of size w x h anchored on the bottom
// edge, whose requests go to a socket nobody answers.
func socketLayer(t *testing.T, w, h uint32) *layersurface.Surface {
	t.Helper()
	display := socketDisplay(t, func(r io.Reader) { _, _ = io.Copy(io.Discard, r) })
	_, ls := socketSurface(t, display, w, h)
	return ls
}

// layerRefitHarness is a paint harness whose window is a layer surface
// sized to its content: a static 200x40 header over a body that grows
// and shrinks, as a revealer's natural size does while it opens, in a
// revealer that reserves room for a lift outside itself.
type layerRefitHarness struct {
	*paintHarness
	ls   *layersurface.Surface
	body *widget.DrawingArea
}

func newLayerRefitHarness(t *testing.T, cfg LayerConfig, bodyH int) *layerRefitHarness {
	t.Helper()
	ink := func(c render.Color) func(*render.Canvas, render.Rect) {
		return func(cv *render.Canvas, r render.Rect) { cv.FillRect(r, c) }
	}
	head := widget.NewDrawingArea(200, 40)
	head.OnDraw = ink(0xff2060d0)
	body := widget.NewDrawingArea(200, bodyH)
	body.OnDraw = ink(0xff30a050)
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(head, false)
	lift := widget.NewRevealer(body)
	lift.ReserveTransitions(widget.RevealFade, widget.RevealLift)
	root.Append(lift, false)
	h := 40 + bodyH
	ph := newPaintHarness(root, 200, h)
	if layerMotion(cfg) != surfx.KindStill {
		ph.wnd.morph = widget.NewMorph(ph.wnd.router.Root)
		ph.wnd.router.Root = ph.wnd.morph
	}
	ls := socketLayer(t, 200, uint32(h))
	ph.wnd.layer = &LayerWindow{
		app: &Application{sess: &wlsession.Session{}},
		ls:  ls,
		cfg: cfg,
		fit: fitAxes{w: true, h: true},
	}
	return &layerRefitHarness{paintHarness: ph, ls: ls, body: body}
}

// configure plays the compositor answering the size the surface asked
// for.
func (h *layerRefitHarness) configure() {
	c := h.ls.Config()
	h.wnd.host.(*fakeHost).resizeTo(int(c.Width), int(c.Height))
}

// A frame whose content's size moved asks for the new size and commits
// it without painting a buffer at the old size; the frame after the
// configure paints the band the surface grew by and the widget that
// changed, not the whole surface, and shows what a whole repaint
// would, growing and shrinking alike.
func TestALayerRefitPaintsOnceAtTheNewSize(t *testing.T) {
	h := newLayerRefitHarness(t, LayerConfig{OwnMotion: true}, 20)
	h.warm(nil, 4)
	for _, bodyH := range []int{30, 10} {
		attaches, commits := h.surf.attaches, h.surf.commits
		h.body.SetContentSize(200, bodyH)
		if painted, _ := h.frame(); painted != 0 || h.surf.attaches != attaches || h.surf.commits != commits+1 {
			t.Errorf("body %d: the refit frame painted %d px, attached %d and committed %d times, want 0 px and the size committed alone", bodyH, painted, h.surf.attaches-attaches, h.surf.commits-commits)
		}
		if c := h.ls.Config(); c.Width != 200 || c.Height != uint32(40+bodyH) {
			t.Fatalf("body %d: the surface asked for %dx%d, want 200x%d", bodyH, c.Width, c.Height, 40+bodyH)
		}
		h.configure()
		painted, _ := h.frame()
		h.wholePaint(t, "after the configure")
		bw, bh := h.wnd.layoutSize()
		h.wnd.damage.Full(render.Rect{W: bw, H: bh})
		whole, _ := h.frame()
		if 2*painted > whole {
			t.Errorf("body %d: the frame after the configure painted %d px, want the body and the band, at most half the %d of a whole repaint", bodyH, painted, whole)
		}
	}
}

// A refit that moves the paint gutter moves the content inside the
// surface in the same commit as the margins that keep it in place on
// screen: that frame copies the surface's pixels along with the content
// and paints only what changed and the bands the move exposed, at most
// half a whole repaint, showing what a whole repaint would, as the
// gutter grows and shrinks.
func TestALayerRefitThatMovesTheGutterCopiesThePixels(t *testing.T) {
	h := newLayerRefitHarness(t, LayerConfig{}, 400)
	h.warm(nil, 4)
	h.configure()
	h.warm(nil, 2)
	for _, bodyH := range []int{500, 400, 600} {
		was := h.wnd.layer.gutter
		attaches := h.surf.attaches
		h.body.SetContentSize(200, bodyH)
		painted, _ := h.frame()
		if h.wnd.layer.gutter == was {
			t.Fatalf("body %d: the gutter stayed %d, want it moved", bodyH, was)
		}
		if h.surf.attaches != attaches+1 {
			t.Errorf("body %d: the frame that moved the gutter attached %d buffers, want one", bodyH, h.surf.attaches-attaches)
		}
		h.wholePaint(t, "the frame that moved the gutter")
		bw, bh := h.wnd.layoutSize()
		h.wnd.damage.Full(render.Rect{W: bw, H: bh})
		if whole, _ := h.frame(); 2*painted > whole {
			t.Errorf("body %d: the frame that moved the gutter painted %d px, want at most half the %d of a whole repaint", bodyH, painted, whole)
		}
		h.configure()
		h.frame()
	}
}

// A morph mid-motion paints its content scaled about its own bounds,
// which the move does not carry: the frame that moves the gutter then
// repaints the surface whole, and shows what a whole repaint would.
func TestAMovingMorphRepaintsWholeWhenTheGutterMoves(t *testing.T) {
	h := newLayerRefitHarness(t, LayerConfig{}, 400)
	h.warm(nil, 4)
	h.configure()
	h.warm(nil, 2)
	h.wnd.morph.SetReveal(0.5, anim.VisualGrow)
	h.frame()
	was := h.wnd.layer.gutter
	h.body.SetContentSize(200, 500)
	painted, _ := h.frame()
	if h.wnd.layer.gutter == was {
		t.Fatalf("the gutter stayed %d, want it moved", was)
	}
	h.wholePaint(t, "the frame that moved the gutter mid-motion")
	bw, bh := h.wnd.layoutSize()
	h.wnd.damage.Full(render.Rect{W: bw, H: bh})
	if whole, _ := h.frame(); painted != whole {
		t.Errorf("mid-motion the frame that moved the gutter painted %d px, want the %d of a whole repaint", painted, whole)
	}
}

// A surface that has shown no buffer yet paints its first frame even
// when that frame asks for a new size: no configure follows a commit
// that maps nothing, and the frame callback waits on a buffer.
func TestALayerRefitOnTheFirstFramePaints(t *testing.T) {
	h := newLayerRefitHarness(t, LayerConfig{OwnMotion: true}, 20)
	h.body.SetContentSize(200, 30)
	if painted, _ := h.frame(); painted == 0 || h.surf.attaches != 1 {
		t.Errorf("the first frame painted %d px and attached %d buffers, want it painted and attached", painted, h.surf.attaches)
	}
}

// A surface collapsing while an animation runs keeps the gutter it had:
// its refit frames commit the size alone and paint nothing, where a
// moved gutter moves the content inside the surface, and the first frame once the
// animations settle shrinks the gutter to what the content needs.
func TestALayerHoldsItsGutterWhileAnimating(t *testing.T) {
	h := newLayerRefitHarness(t, LayerConfig{}, 400)
	h.warm(nil, 4)
	h.configure()
	h.warm(nil, 2)
	held := h.wnd.layer.gutter
	cancel := anim.Start(h.body, time.Minute, func(float64) {})
	if !h.wnd.anim.Active() {
		t.Fatal("the animation did not start")
	}
	for _, bodyH := range []int{300, 200, 100} {
		h.body.SetContentSize(200, bodyH)
		if painted, _ := h.frame(); painted != 0 || h.wnd.layer.gutter != held {
			t.Errorf("body %d while animating: the refit frame painted %d px with the gutter %d, want 0 px and the gutter kept at %d", bodyH, painted, h.wnd.layer.gutter, held)
		}
		h.configure()
		h.frame()
	}
	cancel()
	h.frame()
	if h.wnd.layer.gutter >= held {
		t.Errorf("settled, the gutter stayed %d, want it shrunk below %d", h.wnd.layer.gutter, held)
	}
}

// Without an animation a collapse shrinks the gutter on its refit.
func TestALayerAtRestShrinksItsGutter(t *testing.T) {
	h := newLayerRefitHarness(t, LayerConfig{}, 400)
	h.warm(nil, 4)
	h.configure()
	h.warm(nil, 2)
	was := h.wnd.layer.gutter
	h.body.SetContentSize(200, 100)
	h.frame()
	if h.wnd.layer.gutter >= was {
		t.Errorf("at rest the collapse kept the gutter %d, want it shrunk below %d", h.wnd.layer.gutter, was)
	}
}

// A stack growing and shrinking by whole notifications moves its paint
// gutter on each refit: that frame lays the content out at the size it
// asked for, so the frame after the configure finds the content where
// it was and paints only the band the content itself changed, showing
// what a whole repaint would.
func TestAMovedGutterPaintsTheBandAfterConfigure(t *testing.T) {
	h := newLayerRefitHarness(t, LayerConfig{}, 400)
	h.warm(nil, 4)
	h.configure()
	h.warm(nil, 2)
	for _, bodyH := range []int{500, 400, 600} {
		was := h.wnd.layer.gutter
		h.body.SetContentSize(200, bodyH)
		h.frame()
		if h.wnd.layer.gutter == was {
			t.Fatalf("body %d: the gutter stayed %d, want it moved", bodyH, was)
		}
		h.configure()
		painted, _ := h.frame()
		h.wholePaint(t, "after the configure")
		bw, bh := h.wnd.layoutSize()
		h.wnd.damage.Full(render.Rect{W: bw, H: bh})
		whole, _ := h.frame()
		if 2*painted > whole {
			t.Errorf("body %d: the frame after the configure painted %d px, want at most half the %d of a whole repaint", bodyH, painted, whole)
		}
	}
}

func TestAnUndamagedDrawOfACenterBoxLayerAllocatesNothing(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	area := func() *widget.DrawingArea {
		a := widget.NewDrawingArea(60, 30)
		a.OnDraw = func(cv *render.Canvas, r render.Rect) { cv.FillRect(r, 0xff2060d0) }
		return a
	}
	root := widget.NewCenterBox(area(), area(), area())
	ph := newPaintHarness(root, 200, 30)
	ls := socketLayer(t, 200, 30)
	ph.wnd.layer = &LayerWindow{
		app: &Application{sess: &wlsession.Session{}},
		ls:  ls,
		fit: fitAxes{h: true},
	}
	ph.warm(nil, 4)
	if n := testing.AllocsPerRun(50, func() { ph.frame() }); n != 0 {
		t.Errorf("an undamaged draw of a CenterBox layer allocated %v objects, want none", n)
	}
}

// transitionLayer is a layer surface sized to its content, anchored to
// the bottom edge alone, over a clear background, whose content is a
// stack interpolating its size between a 200x40 and a 260x200 page.
type transitionLayer struct {
	*paintHarness
	ls    *layersurface.Surface
	stack *widget.Stack
	now   *time.Time
}

func newTransitionLayer(t *testing.T, background render.Color) *transitionLayer {
	t.Helper()
	now := time.Unix(1750000000, 0)
	l := &transitionLayer{now: &now}
	t.Cleanup(animclock.SetClock(func() time.Time { return *l.now }))
	l.stack = widget.NewStack().Add("short", widget.NewSpacer(200, 40)).Add("tall", widget.NewSpacer(260, 200))
	l.stack.SetHomogeneous(false)
	l.stack.SetInterpolateSize(true)
	l.stack.SetTransition(widget.StackCrossfade, 200*time.Millisecond)
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(l.stack, false)
	l.paintHarness = newPaintHarness(root, 200, 40)
	l.wnd.cfg.background = background
	l.ls = socketLayer(t, 200, 40)
	l.wnd.layer = &LayerWindow{app: &Application{sess: &wlsession.Session{}}, ls: l.ls, cfg: LayerConfig{OwnMotion: true}, fit: fitAxes{w: true, h: true}}
	t.Cleanup(widget.Host(root, l.wnd.anim))
	return l
}

// switchTo shows page and draws the transition to its end, the
// compositor configuring each size asked for, and reports how many
// sizes the surface asked for and how many frames it held for their
// configures.
func (l *transitionLayer) switchTo(t *testing.T, page string, each func()) (asked, held int) {
	t.Helper()
	l.stack.Show(page)
	last := l.ls.Config()
	frame := func() {
		attaches, commits := l.surf.attaches, l.surf.commits
		l.frame()
		if c := l.ls.Config(); c.Width != last.Width || c.Height != last.Height {
			asked++
			last = c
		}
		if l.surf.attaches == attaches && l.surf.commits == commits+1 {
			held++
		}
		l.wnd.host.(*fakeHost).resizeTo(int(last.Width), int(last.Height))
	}
	for frames := 0; l.wnd.anim.Active(); frames++ {
		if frames == 60 {
			t.Fatal("the transition did not land in 60 frames")
		}
		*l.now = l.now.Add(anim.FrameInterval)
		l.wnd.anim.Tick(*l.now)
		frame()
		if each != nil {
			each()
		}
	}
	frame()
	frame()
	return asked, held
}

// A layer surface sized to its content follows a size transition in it
// in steps, not frames: growing it asks for a popoverGrowStep beyond the
// content when the content outgrows it, shrinking it holds, and either
// way it takes the exact size once the transition lands. Held larger,
// the content lies against the anchored edge and centred across, and
// takes input there alone.
func TestALayerFollowsASizeTransitionInSteps(t *testing.T) {
	l := newTransitionLayer(t, 0)
	l.warm(nil, 2)
	for _, sw := range []struct {
		page string
		want [2]uint32
	}{{"tall", [2]uint32{260, 200}}, {"short", [2]uint32{200, 40}}} {
		asked, held := l.switchTo(t, sw.page, func() {
			bw, bh := l.wnd.layoutSize()
			whole := render.Rect{W: bw, H: bh}
			area := l.wnd.layer.layoutRect(whole)
			if area.Y+area.H != bh || area.X != (bw-area.W)/2 {
				t.Fatalf("%s: the content lies at %v in a %dx%d surface, want against its bottom, centred", sw.page, area, bw, bh)
			}
			if region, ok := l.wnd.wantedInputRegion(); area != whole && (!ok || len(region) != 1 || region[0] != area) {
				t.Fatalf("%s: held at %v the surface takes input on %v", sw.page, area, region)
			}
		})
		if asked > 3 || held > 3 {
			t.Errorf("to %s the surface asked for %d sizes and held %d frames for their configures, want at most 3 each", sw.page, asked, held)
		}
		if c := l.ls.Config(); [2]uint32{c.Width, c.Height} != sw.want {
			t.Errorf("to %s the surface rests asking %dx%d, want %v", sw.page, c.Width, c.Height, sw.want)
		}
	}
}

// An opaque layer surface cannot show room around its content, so it
// follows a size transition frame by frame.
func TestAnOpaqueLayerFollowsASizeTransitionExactly(t *testing.T) {
	l := newTransitionLayer(t, render.RGB(10, 20, 30))
	l.warm(nil, 2)
	if asked, _ := l.switchTo(t, "tall", nil); asked < 10 {
		t.Errorf("the opaque surface asked for %d sizes through the transition, want each one it streamed", asked)
	}
}

// An opaque layer surface drawing in shared memory follows a size
// transition frame by frame in buckets of the session's arena, as one on
// the GPU does: the sizes the buckets hold reuse its buffers, and its
// end draws into exact ones again.
func TestACPULayerInATransitionReusesBuffers(t *testing.T) {
	l := newTransitionLayer(t, render.RGB(10, 20, 30))
	sc := &fakeScaleWire{viewport: true}
	l.wnd.sc = sc
	made := 0
	l.wnd.newBuffer = func(ext buffer.Extent) (*buffer.Buffer, error) {
		made++
		b, err := buffer.NewFileExtent(nil, ext, 1)
		if err == nil {
			l.bufs = append(l.bufs, b)
		}
		return b, err
	}
	l.wnd.pool = buffer.New(l.wnd.allocator(), buffer.SurfaceBuffers)
	l.warm(nil, 2)
	before := made
	sizes := map[int]bool{}
	asked, _ := l.switchTo(t, "tall", func() { sizes[l.wnd.lastH] = true })
	if asked < 10 || len(sizes) < 10 {
		t.Fatalf("the surface asked for %d sizes and took %d, want the transition streaming them", asked, len(sizes))
	}
	if n := made - before; n > 6 {
		t.Errorf("%d sizes within one bucket allocated %d shared-memory buffers, want the bucketed rotation at the start and the exact one at the end", len(sizes), n)
	}
	front := l.wnd.pool.Front()
	if front == nil || front.Cropped() || front.Height != 200 {
		t.Errorf("at rest the surface shows %+v, want an exact 200 px tall buffer", front)
	}
	if got := sc.crops[len(sc.crops)-1]; got != [2]int{} {
		t.Errorf("at rest the surface crops %v, want the whole buffer", got)
	}
}
