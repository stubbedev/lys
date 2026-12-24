package harness

import (
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/frametrace"
	"github.com/stubbedev/lys/wm/internal/loop"
	cwlr "github.com/stubbedev/lys/wm/internal/protocol/client/wlrlayershell"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/testenv"
	"github.com/stubbedev/lys/wm/internal/wm"
)

// costFloat is the floating window the frame cost interactions open,
// drag and resize over a still tiled window filling the output.
var costFloat = image.Rect(560, 300, 1160, 700)

const (
	costFloatTitle = "float"
	costWallTitle  = "wall"
	costDragSteps  = 30
	costDragStep   = 8
	costMotions    = 60
	costSettle     = 90
)

// costScene is lys-wm at 1920x1080 with its default look and motion, a
// bar along the top, a still window tiled under it, and a frame trace
// recording what each frame costs, the frame's CPU time read on the
// local clock.
type costScene struct {
	h     *Harness
	c     *testclient.Client
	wall  *testclient.Window
	trace string
}

func newCostScene(t *testing.T, start gpuStarter) *costScene {
	t.Helper()
	began := time.Now()
	s := &costScene{trace: filepath.Join(t.TempDir(), "frames.jsonl")}
	s.h = start(t, func(cfg *compositor.Config) {
		cfg.WM, cfg.Decor, cfg.Animations = compositor.DefaultSettings(), compositor.DefaultDecor(compositor.DefaultAccent), anim.MustResolve(anim.DefaultMotion())
		cfg.Rules = []wm.Rule{{Match: wm.Match{Title: regexp.MustCompile("^" + costFloatTitle + "$")}, Mode: wm.RuleFloat, Size: wm.Px(costFloat.Dx(), costFloat.Dy())}}
		withBinds(t, bindSpec{chord: "SUPER + mouse:272", action: "movewindow"}, bindSpec{chord: "SUPER + mouse:273", action: "resizewindow"})(cfg)
		cfg.Hooks.OpenFrameTrace = func(path string, _ func() time.Duration) (*frametrace.Recorder, error) {
			out, err := os.Create(path)
			if err != nil {
				return nil, err
			}
			return frametrace.Create(out, frametrace.Header{Backend: "headless", Allocs: true}, frametrace.Env{Clock: frametrace.Clock{Now: func() time.Duration { return time.Since(began) }}, Process: frametrace.Self(), Report: cfg.Report})
		}
	}, benchMode)
	s.c = testclient.Connect(t, s.h.Socket())
	bar := s.c.Layer(topBar(cwlr.ZwlrLayerSurfaceV1KeyboardInteractivityNone), testclient.Fill(barColor[2], barColor[1], barColor[0]))
	bar.Stop()
	bar.AwaitMapped("the bar to map")
	s.wall = s.c.Window(costWallTitle, quadrants)
	s.wall.AwaitMapped("the wall to map")
	s.pointer(t, image.Pt(100, 100))
	quiesce(t, s.h, s.c, s.wall)
	s.h.Hold()
	s.frames(costSettle)
	t.Cleanup(func() {
		if t.Failed() {
			s.logWindows(t)
		}
	})
	return s
}

func (s *costScene) logWindows(t *testing.T) {
	t.Helper()
	s.h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
		snap := c.Snapshot()
		for _, o := range snap.Outputs {
			t.Logf("output %s shows workspace %d", o.Name, o.Workspace)
		}
		for _, w := range snap.Windows {
			t.Logf("window %q on workspace %d at %v, focused %v", w.Title, w.Workspace, w.Rect, w.Focused)
		}
		return nil
	})
}

// frames draws n refreshes of the held clock.
func (s *costScene) frames(n int) {
	for range n {
		s.h.Advance(benchMode.Interval())
	}
}

func (s *costScene) pointer(t *testing.T, at image.Point) {
	t.Helper()
	s.h.DoComposed(func(b *headless.Backend, _ *compositor.Compositor) error {
		p := b.Pointer()
		return errors.Join(p.MoveTo(b.Outputs()[0], float64(at.X)/float64(benchMode.Size.X), float64(at.Y)/float64(benchMode.Size.Y)), p.Frame())
	})
}

// measure records the composited frames act and the refreshes after it
// cost, until the scene settles.
func (s *costScene) measure(t *testing.T, name string, act func()) costRun {
	t.Helper()
	path := fmt.Sprintf("%s.%d", s.trace, time.Now().UnixNano())
	s.h.dispatch("debug trace start " + path)
	act()
	s.frames(costSettle)
	s.h.dispatch("debug trace stop")
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h, frames, err := frametrace.Read(f)
	if err != nil {
		t.Fatalf("read the frame trace of %s: %v", name, err)
	}
	if err := h.AllocationCounts(); err != nil {
		t.Fatalf("the frame trace of %s cannot budget allocations: %v", name, err)
	}
	t.Cleanup(func() {
		if t.Failed() {
			for _, fr := range frames {
				t.Logf("%s: %s %v frame at %v, animating %v, repaint %d px, carried %d px, draws %d", name, fr.Output, fr.Kind, fr.Start, fr.Animating, fr.Cost.RepaintPx, fr.Cost.CarriedPx, fr.Cost.Draws)
			}
		}
	})
	run := costRun{name: name}
	for _, fr := range frames {
		if fr.Kind == frametrace.Composited {
			run.frames = append(run.frames, fr)
		}
	}
	return run
}

// costRun is one interaction's composited frames.
type costRun struct {
	name   string
	frames []frametrace.Frame
}

func costMedian[T uint64 | time.Duration](r costRun, f func(frametrace.Frame) T) T {
	if len(r.frames) == 0 {
		return 0
	}
	v := make([]T, len(r.frames))
	for i, fr := range r.frames {
		v[i] = f(fr)
	}
	slices.Sort(v)
	return v[len(v)/2]
}

func costMax[T uint64 | time.Duration](r costRun, f func(frametrace.Frame) T) T {
	var m T
	for _, fr := range r.frames {
		m = max(m, f(fr))
	}
	return m
}

func (r costRun) String() string {
	ms := func(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }
	return fmt.Sprintf("%-26s frames %3d  cpu %6.2f ms (max %6.2f)  repaint %8d px  carried %8d px  damage rects %2d  draws %4d  uploads %2d  allocs %4d  file io %2d  passes %2d",
		r.name, len(r.frames),
		ms(costMedian(r, func(f frametrace.Frame) time.Duration { return f.CPU })),
		ms(costMax(r, func(f frametrace.Frame) time.Duration { return f.CPU })),
		costMedian(r, func(f frametrace.Frame) uint64 { return f.Cost.RepaintPx }),
		costMedian(r, func(f frametrace.Frame) uint64 { return f.Cost.CarriedPx }),
		costMedian(r, func(f frametrace.Frame) uint64 { return f.Cost.DamageRects }),
		costMedian(r, func(f frametrace.Frame) uint64 { return f.Cost.Draws }),
		costMedian(r, func(f frametrace.Frame) uint64 { return f.Cost.Uploads }),
		costMedian(r, func(f frametrace.Frame) uint64 { return f.Cost.Allocs }),
		costMedian(r, func(f frametrace.Frame) uint64 { return f.Cost.FileIO }),
		costMedian(r, func(f frametrace.Frame) uint64 { return f.Cost.Passes }))
}

// motion moves the pointer over the still scene, a step a refresh.
func (s *costScene) motion(t *testing.T, name string) costRun {
	t.Helper()
	return s.measure(t, name, func() {
		for i := range costMotions {
			s.pointer(t, image.Pt(100+4*i, 900))
			s.frames(1)
		}
	})
}

// onEachCostRenderer runs test on the soft renderer and on Vulkan, each
// lys-wm without the wire trace, whose log of every message would count
// in a frame's allocations; with planes, each output has a cursor plane.
func onEachCostRenderer(t *testing.T, planes bool, test func(t *testing.T, start gpuStarter)) {
	open := func(backend func(*loop.Loop, func(error)) (*headless.Backend, error)) func(*loop.Loop, func(error)) (*headless.Backend, error) {
		if planes {
			return withCursorPlanes(backend, image.Pt(64, 64))
		}
		return backend
	}
	t.Run("soft", func(t *testing.T) {
		test(t, func(t *testing.T, configure func(*compositor.Config), modes ...backend.Mode) *Harness {
			return start(t, setup{open: open(softBackend), configure: configure}, modes...)
		})
	})
	if raceEnabled {
		return
	}
	t.Run("vulkan", func(t *testing.T) {
		test(t, func(t *testing.T, configure func(*compositor.Config), modes ...backend.Mode) *Harness {
			vulkanTurn.hold(t)
			testenv.Vulkan(t)
			return start(t, setup{open: open(vulkanBackend), configure: configure}, modes...)
		})
	})
}

// costInteractions plays every hot interaction once over the scene and
// returns each one's frames.
func costInteractions(t *testing.T, s *costScene) []costRun {
	t.Helper()
	var runs []costRun
	var float *testclient.Window
	runs = append(runs, s.measure(t, "window open", func() {
		float = s.c.Window(costFloatTitle, testclient.Fill(0x30, 0x60, 0x90))
		float.Stop()
		float.AwaitMapped("the float to map")
	}))
	at := image.Pt(costFloat.Min.X+costFloat.Dx()/2, costFloat.Min.Y+costFloat.Dy()/2)
	runs = append(runs, s.motion(t, "pointer motion"))
	runs = append(runs, s.measure(t, "drag move", func() {
		s.pointer(t, at)
		s.h.key(evdev.KeyLeftMeta, true)
		s.h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
			return errors.Join(b.Pointer().Button(evdev.BTNLeft, true), b.Pointer().Frame())
		})
		for i := range costDragSteps {
			s.pointer(t, at.Add(image.Pt(costDragStep*(i+1), costDragStep*(i+1)/2)))
			s.frames(1)
		}
		s.h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
			return errors.Join(b.Pointer().Button(evdev.BTNLeft, false), b.Pointer().Frame())
		})
		s.h.key(evdev.KeyLeftMeta, false)
	}))
	moved := at.Add(image.Pt(costDragStep*costDragSteps, costDragStep*costDragSteps/2))
	runs = append(runs, s.measure(t, "drag resize", func() {
		s.pointer(t, moved)
		s.h.key(evdev.KeyLeftMeta, true)
		s.h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
			return errors.Join(b.Pointer().Button(evdev.BTNRight, true), b.Pointer().Frame())
		})
		for i := range costDragSteps {
			s.pointer(t, moved.Add(image.Pt(costDragStep*(i+1)/2, costDragStep*(i+1)/2)))
			s.c.Sync()
			s.frames(1)
		}
		s.h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
			return errors.Join(b.Pointer().Button(evdev.BTNRight, false), b.Pointer().Frame())
		})
		s.h.key(evdev.KeyLeftMeta, false)
	}))
	runs = append(runs, s.measure(t, "window close", func() {
		if err := errors.Join(float.Destroy(), s.c.Display.Flush()); err != nil {
			t.Fatal(err)
		}
		s.c.Sync()
	}))
	runs = append(runs, s.measure(t, "workspace there", func() { s.h.dispatch("workspace 2") }))
	runs = append(runs, s.measure(t, "workspace back", func() { s.h.dispatch("workspace 1") }))
	runs = append(runs, s.measure(t, "overview open", func() { s.h.dispatch("overview show") }))
	runs = append(runs, s.measure(t, "overview close", func() { s.h.dispatch("overview hide") }))
	return runs
}

// TestInteractionFrameCostReport measures lys-wm's hot interactions at
// 1920x1080 on the soft renderer and on Vulkan, and pointer motion over
// an output with a cursor plane. It runs only when
// LYS_FRAMECOST is set: the times are for reading, not for gating.
func TestInteractionFrameCostReport(t *testing.T) {
	if os.Getenv("LYS_FRAMECOST") == "" {
		t.Skip("LYS_FRAMECOST asks for the frame cost report")
	}
	onEachCostRenderer(t, false, func(t *testing.T, start gpuStarter) {
		s := newCostScene(t, start)
		for _, r := range costInteractions(t, s) {
			t.Log(r)
		}
	})
	t.Run("cursor plane", func(t *testing.T) {
		onEachCostRenderer(t, true, func(t *testing.T, start gpuStarter) {
			t.Log(newCostScene(t, start).motion(t, "pointer motion, cursor plane"))
		})
	})
}

// costBudget is what one interaction may cost: at most frames
// composited frames, and per frame at the median at most repaint
// device pixels, uploads uploads and allocs heap allocations.
const costSwitchSkew = 4

type costBudget struct {
	frames  int
	repaint uint64
	uploads uint64
	allocs  uint64
}

// TestPointerMotionOverACursorPlaneComposesNothing is the pointer
// motion gate of #485 for an output with a cursor plane: the plane
// moves and no frame is composited.
func TestPointerMotionOverACursorPlaneComposesNothing(t *testing.T) {
	onEachCostRenderer(t, true, func(t *testing.T, start gpuStarter) {
		if r := newCostScene(t, start).motion(t, "pointer motion"); len(r.frames) != 0 {
			t.Errorf("pointer motion over a cursor plane composited %d frames: %v", len(r.frames), r)
		}
	})
}

// TestInteractionsComposeBoundedWork is the regression gate of #485 at
// 1920x1080 under the default look and motion, on the soft renderer
// and on Vulkan: pointer motion repaints the cursor alone, a drag
// repaints the window it moves and uploads nothing it did not get, an
// animation composites only the frames that change a pixel (an
// overview's spring tail composited 17 more frames of the whole output
// whose fades changed by less than a step of an 8-bit channel), a
// workspace switch carries what slid from the frame before and repaints
// at most a sixteenth of the output a frame, either way within
// costSwitchSkew times of the other (#525), and no interaction allocates
// per frame beyond its budget. It counts work, never time.
func TestInteractionsComposeBoundedWork(t *testing.T) {
	onEachCostRenderer(t, false, func(t *testing.T, start gpuStarter) {
		s := newCostScene(t, start)
		output := uint64(benchMode.Size.X * benchMode.Size.Y)
		window := uint64(costFloat.Dx() * costFloat.Dy())
		cursor := uint64(2 * compositor.DefaultCursorSize * compositor.DefaultCursorSize)
		budgets := map[string]costBudget{
			"window open":     {frames: 18, repaint: 2 * window, allocs: 8},
			"pointer motion":  {frames: costMotions, repaint: cursor},
			"drag move":       {frames: costDragSteps + 12, repaint: 2 * window},
			"drag resize":     {frames: costDragSteps + 12, repaint: 2 * window, uploads: 4},
			"window close":    {frames: 16, repaint: output, allocs: 8},
			"workspace there": {frames: 18, repaint: output / 16, allocs: 8},
			"workspace back":  {frames: 22, repaint: output / 16, allocs: 8},
			"overview open":   {frames: 30, repaint: output, allocs: 8},
			"overview close":  {frames: 30, repaint: output, allocs: 8},
		}
		repaints := map[string]uint64{}
		var allocated uint64
		for _, r := range costInteractions(t, s) {
			b, ok := budgets[r.name]
			if !ok {
				t.Fatalf("no budget for %s", r.name)
			}
			repaints[r.name] = costMedian(r, func(f frametrace.Frame) uint64 { return f.Cost.RepaintPx })
			if len(r.frames) == 0 || len(r.frames) > b.frames {
				t.Errorf("%s composited %d frames, want 1 to %d", r.name, len(r.frames), b.frames)
			}
			if got := costMedian(r, func(f frametrace.Frame) uint64 { return f.Cost.RepaintPx }); got > b.repaint {
				t.Errorf("%s repaints %d device px a frame at the median, budget %d", r.name, got, b.repaint)
			}
			if got := costMedian(r, func(f frametrace.Frame) uint64 { return f.Cost.Uploads }); got > b.uploads {
				t.Errorf("%s uploads %d times a frame at the median, budget %d", r.name, got, b.uploads)
			}
			if got := costMedian(r, func(f frametrace.Frame) uint64 { return f.Cost.Allocs }); testbuild.AllocBudgetsHold && got > b.allocs {
				t.Errorf("%s allocates %d times a frame at the median, budget %d", r.name, got, b.allocs)
			}
			allocated = max(allocated, costMax(r, func(f frametrace.Frame) uint64 { return f.Cost.Allocs }))
		}
		if allocated == 0 {
			t.Error("no interaction measured a heap allocation: the frame trace carries none")
		}
		there, back := repaints["workspace there"], repaints["workspace back"]
		if max(there, back) > costSwitchSkew*min(there, back) {
			t.Errorf("a workspace switch repaints %d px a frame at the median there and %d back, more than %d times apart", there, back, costSwitchSkew)
		}
	})
}
