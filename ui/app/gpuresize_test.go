package app

import (
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/internal/buffer"
	"github.com/stubbedev/lys/ui/internal/scale"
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
		name: "test", rec: render.NewRecorder(1, 1, 1, 1), wake: func(time.Duration) {},
		render: func(_ *render.List, _ *gpu.Target, carry []gpu.Carry, _ bool) (gpuFrame, error) {
			g.carried = append(g.carried[:0], carry...)
			return gpuFrame{}, nil
		},
	}
	wnd.newBuffer = func() (*buffer.Buffer, error) {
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
