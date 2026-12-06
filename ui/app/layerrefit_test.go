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
