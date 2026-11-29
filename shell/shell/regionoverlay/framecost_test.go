package regionoverlay

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/ui/widget"
)

// frameOverlay is one output's overlay surface over a frozen frame of
// the output's device size, the shell's stylesheet and font on it,
// hosted in a frame driver at the output's size and scale and drawn
// until it rests.
type frameOverlay struct {
	o *Overlay
	a *area
	d *treetest.Frames
}

func newFrameOverlay(t *testing.T, mode treetest.DrawMode, size treetest.ReportSize) *frameOverlay {
	t.Helper()
	treetest.PinFrameClock(t)
	mon := Monitor{Connector: "eDP-1", Width: size.W, Height: size.H}
	dw, dh := size.W*size.Num/120, size.H*size.Num/120
	shot := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		for x := range dw {
			at := shot.PixOffset(x, y)
			shot.Pix[at], shot.Pix[at+1], shot.Pix[at+2], shot.Pix[at+3] = uint8(x), uint8(y), uint8(x^y), 0xff
		}
	}
	o := &Overlay{monitors: []Monitor{mon}, font: treetest.Font(t), sheet: apptheme.New(config.Defaults()).Sheet}
	o.ed = editor{bounds: layout(o.monitors)}
	o.reply = make(chan result, 1)
	a := &area{o: o, mon: mon, frame: frameOf(shot)}
	o.areas = []*area{a}
	f := &frameOverlay{o: o, a: a, d: treetest.NewFrames(mode)}
	f.d.Start(t, o.surfaceRoot(a), size.W, size.H, size.Num, render.Color(0))
	f.d.Settle(t, 4)
	return f
}

// stroke draws a frame for each of n pointer steps of step from at,
// the button held through them when held, and returns them; the
// pointer rests at the last step. check, when not nil, sees each frame
// after it is drawn.
func (f *frameOverlay) stroke(t *testing.T, name string, at, step image.Point, n int, held bool, check func(i int)) treetest.Scenario {
	t.Helper()
	p := func(i int) widget.Point {
		q := at.Add(step.Mul(i))
		return widget.Point{X: q.X, Y: q.Y}
	}
	f.a.HoverMove(p(0))
	if held {
		f.a.SetPressed(true)
	}
	f.d.Frame(t)
	s := treetest.Scenario{Name: name}
	for i := range n {
		if held {
			f.a.DragMove(p(i + 1))
		} else {
			f.a.HoverMove(p(i + 1))
		}
		s.Frames = append(s.Frames, f.d.Frame(t))
		if check != nil {
			check(i)
		}
	}
	if held {
		f.a.PressEnd()
		f.d.Frame(t)
	}
	return s
}

// regionGestures plays the overlay's gestures: the magnifier following
// the pointer before a press, a region dragged out, moved by its
// inside and resized by its top-left corner, all clear of the legend.
func (f *frameOverlay) regionGestures(t *testing.T, check func(i int)) []treetest.Scenario {
	t.Helper()
	return []treetest.Scenario{
		f.stroke(t, "hover, the magnifier following", image.Pt(300, 300), image.Pt(7, 5), 30, false, check),
		f.stroke(t, "drag out a region", image.Pt(400, 300), image.Pt(12, 8), 40, true, check),
		f.stroke(t, "move the region", image.Pt(600, 400), image.Pt(-6, 4), 30, true, check),
		f.stroke(t, "resize it by its corner", image.Pt(220, 420), image.Pt(-5, -6), 30, true, check),
	}
}

// TestRegionOverlayFrameCostReport measures the screenshot overlay's
// gestures over a frozen frame at the owner's laptop size and at
// 1920x1080, on the CPU and on Vulkan when LYS_TEST_GPU names a device.
// It runs only when LYS_FRAMECOST is set: the times are for reading,
// not for gating.
func TestRegionOverlayFrameCostReport(t *testing.T) {
	treetest.RequireFrameCost(t)
	for _, mode := range treetest.ReportModes() {
		for _, size := range treetest.ReportSizes {
			f := newFrameOverlay(t, mode, size)
			for _, s := range f.regionGestures(t, nil) {
				t.Log(size.Tag(mode), s)
			}
		}
	}
}

// TestRegionGesturesRepaintWhatTheyChange is the overlay's frame gate,
// at the owner's laptop size (1920x1080 under the race detector, which
// needs the code paths, not the pixels) through the GPU path's
// recording: a pointer step before a press, and a step dragging a
// region out, moving it or resizing it, paints only the bands its old
// and new edges, label and magnifier cover, never the whole output (it
// repainted all 5.2 Mpx of it at 2880x1800 a step, 42-63 ms on the
// CPU), and every few frames the surface shows what painting it whole
// would. It counts work, never time.
func TestRegionGesturesRepaintWhatTheyChange(t *testing.T) {
	size := treetest.ReportSizes[0]
	if testbuild.Race {
		size = treetest.ReportSizes[1]
	}
	f := newFrameOverlay(t, treetest.DrawRecorded, size)
	check := func(i int) {
		if i%10 == 9 {
			f.d.CheckWhole(t)
		}
	}
	output := size.W * size.H * size.Num * size.Num / (120 * 120)
	for _, s := range f.regionGestures(t, check) {
		if got := treetest.Max(s, func(fr treetest.FrameStat) int { return fr.Painted }); got > output/8 {
			t.Errorf("%s: a frame paints up to %d device px, want at most an eighth of the output's %d", s.Name, got, output)
		}
		if got := treetest.Median(s, func(fr treetest.FrameStat) int { return fr.Painted }); got == 0 {
			t.Errorf("%s: a frame paints nothing at the median, want the bands it changed", s.Name)
		}
	}
	f.a.HoverMove(widget.Point{X: 5, Y: 5})
	f.d.Frame(t)
	still := f.d.Frame(t)
	f.a.HoverMove(widget.Point{X: 5, Y: 5})
	if again := f.d.Frame(t); still.Painted != 0 || again.Painted != 0 {
		t.Errorf("the pointer resting where it was paints %d and %d device px, want none", still.Painted, again.Painted)
	}
}
