package filebrowser

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/widget"
)

// framePictures is how many pictures, and as many text files, the
// frame cost folder holds.
const framePictures = 200

// frameFolder writes the frame cost folder under root: pictures to
// thumbnail and text files beside them, interleaved by name.
func frameFolder(t *testing.T, root string) string {
	t.Helper()
	return pictureFolder(t, filepath.Join(root, "many"), "holiday", framePictures)
}

// pictureFolder writes n pictures named stem and a number, each with a
// text file of its name beside it, into dir.
func pictureFolder(t *testing.T, dir, stem string, n int) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 320, 240))
	for y := range 240 {
		for x := range 320 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 128, A: 255})
		}
	}
	var pic bytes.Buffer
	if err := png.Encode(&pic, img); err != nil {
		t.Fatal(err)
	}
	for i := range n {
		for name, data := range map[string][]byte{
			fmt.Sprintf("%s %03d.png", stem, i): pic.Bytes(),
			fmt.Sprintf("%s %03d.txt", stem, i): []byte("notes\n"),
		} {
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return dir
}

// frameBrowser is the browser's window over the frame cost folder in
// view (the list, or the grid), hosted in a frame driver at w x h and
// scale num/120, every thumbnail in view landed.
func frameBrowser(t *testing.T, mode treetest.DrawMode, size treetest.ReportSize, grid bool) (*harness, *treetest.Frames) {
	t.Helper()
	return frameBrowserOver(t, mode, size, grid, Options{}, frameFolder)
}

// frameBrowserOver is frameBrowser over the folder folder writes under
// the harness's root, browsed as o says.
func frameBrowserOver(t *testing.T, mode treetest.DrawMode, size treetest.ReportSize, grid bool, o Options, folder func(*testing.T, string) string) (*harness, *treetest.Frames) {
	t.Helper()
	treetest.PinFrameClock(t)
	hs := newHarnessWith(t, filepath.Join(t.TempDir(), "view"), nil)
	hs.open(t, in(o, folder(t, hs.root)))
	d := treetest.NewFrames(mode)
	hs.run(func() {
		if grid {
			hs.c.toggleView()
		}
		hs.cfg.Root.(interface {
			AttachStylesheet(*widget.Stylesheet)
		}).AttachStylesheet(hs.theme.Sheet)
		d.Start(t, hs.cfg.Root, size.W/2, size.H*2/3, size.Num, hs.theme.RenderPalette().Surface)
	})
	hs.settle()
	settleThumbs(t, hs, d)
	return hs, d
}

// settleThumbs draws until the thumbnails in view landed.
func settleThumbs(t *testing.T, hs *harness, d *treetest.Frames) {
	t.Helper()
	for range 3 {
		hs.frames(t, d, 4)
		hs.waitThumbs(t)
	}
	hs.frames(t, d, 4)
}

func (hs *harness) frames(t *testing.T, d *treetest.Frames, n int) {
	t.Helper()
	for range n {
		hs.run(func() { d.Frame(t) })
	}
}

// waitThumbs waits until no thumbnail lookup is running.
func (hs *harness) waitThumbs(t *testing.T) {
	t.Helper()
	hs.settle()
	waittest.Until(t, func() bool {
		var waiting int
		hs.run(func() { waiting = len(hs.c.thumbs.waiting) })
		return waiting == 0
	}, "the thumbnails in view")
	hs.flush()
}

// scrollView scrolls the active view n times by step, a step every
// interval frames, and draws every frame.
func scrollView(t *testing.T, hs *harness, d *treetest.Frames, name string, n, interval int, step func(*widget.List)) treetest.Scenario {
	t.Helper()
	s := treetest.Scenario{Name: name}
	for i := range n * interval {
		hs.run(func() {
			if i%interval == 0 {
				step(hs.c.activeView())
			}
			s.Frames = append(s.Frames, d.Frame(t))
		})
	}
	return s
}

// openQuicklook selects name and opens Quick Look on it as Space does:
// the browser's frame the key draws (key), then, its content loaded,
// the first frame of Quick Look's window drawn on its own driver at
// the size it opened at (first), the frames that window draws at rest
// and the browser's frames at rest under it (rest, under).
func openQuicklook(t *testing.T, hs *harness, d *treetest.Frames, mode treetest.DrawMode, size treetest.ReportSize, name string) (key, first, rest, under treetest.Scenario, look *treetest.Frames) {
	t.Helper()
	hs.pick(t, name)
	hs.frames(t, d, 4)
	hs.run(hs.c.toggleQuicklook)
	key = treetest.Scenario{Name: "quick look, the browser's frame of its key"}
	hs.run(func() { key.Frames = append(key.Frames, d.Frame(t)) })
	hs.waitPreview(t, name)
	w := hs.look()
	if w == nil {
		t.Fatal("Quick Look opened no window once its content landed")
	}
	look = treetest.NewFrames(mode)
	first = treetest.Scenario{Name: "quick look, its window's first frame"}
	hs.run(func() {
		look.Start(t, w.cfg.Root, int(w.cfg.Width), int(w.cfg.Height), size.Num, hs.theme.RenderPalette().Surface)
		first.Frames = append(first.Frames, look.Frame(t))
	})
	hs.run(func() {
		rest = look.Run(t, "quick look, its window at rest", 30, nil)
		under = d.Run(t, "quick look, the browser at rest under it", 30, nil)
	})
	return key, first, rest, under, look
}

func wheelStep(l *widget.List)    { l.ScrollBy(0, 1) }
func touchpadStep(l *widget.List) { l.ScrollPixels(0, 7.3) }

// TestBrowserFrameCostReport measures scrolling the list and the grid
// of a folder of pictures at the owner's laptop size and at 1920x1080,
// on the CPU and on Vulkan when LYS_TEST_GPU names a device. It runs
// only when LYS_FRAMECOST is set: the times are for reading, not for
// gating.
func TestBrowserFrameCostReport(t *testing.T) {
	treetest.RequireFrameCost(t)
	for _, mode := range treetest.ReportModes() {
		for _, size := range treetest.ReportSizes {
			for _, grid := range []bool{false, true} {
				hs, d := frameBrowser(t, mode, size, grid)
				tag := size.Tag(mode)
				view := "list"
				if grid {
					view = "grid"
				}
				t.Log(tag, scrollView(t, hs, d, view+" wheel, a step every 2 frames", 20, 2, wheelStep))
				t.Log(tag, scrollView(t, hs, d, view+" touchpad 7.3 px", 60, 1, touchpadStep))
				if !grid {
					key, first, rest, under, _ := openQuicklook(t, hs, d, mode, size, "holiday 003.png")
					t.Log(tag, key)
					t.Log(tag, first)
					t.Log(tag, rest)
					t.Log(tag, under)
					hs.run(hs.c.closeQuicklook)
				}
			}
		}
	}
}

// TestQuicklookOpensWithoutRepaintingTheBrowser is the regression gate
// of #479 and #518 for Quick Look, at the owner's laptop size through
// the GPU path's recording. Quick Look is a window of its own: the key
// that opens it, and the browser at rest under it, paint none of the
// browser, nor does the key closing it; its window's first frame paints
// that window once, within an allocation budget, and at rest nothing.
// It counts work, never time.
func TestQuicklookOpensWithoutRepaintingTheBrowser(t *testing.T) {
	size := treetest.ReportSizes[0]
	hs, d := frameBrowser(t, treetest.DrawRecorded, size, false)
	key, first, rest, under, look := openQuicklook(t, hs, d, treetest.DrawRecorded, size, "holiday 003.png")
	for _, s := range []treetest.Scenario{key, under} {
		if got := treetest.Max(s, func(f treetest.FrameStat) int { return f.Painted }); got != 0 {
			t.Errorf("%s painted %d device px of the browser, want none", s.Name, got)
		}
	}
	w := hs.look()
	var window render.Rect
	hs.run(func() { window = look.DeviceRect(w.cfg.Root.(widget.Boundser).Bounds()) })
	if got, limit := treetest.Max(first, func(f treetest.FrameStat) int { return f.Painted }), window.W*window.H; got == 0 || got > limit {
		t.Errorf("Quick Look's first frame painted %d device px, want its window's %d once", got, limit)
	}
	if got, limit := treetest.Max(first, func(f treetest.FrameStat) uint64 { return f.Allocs }), uint64(4000); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("Quick Look's first frame allocates %d times, budget %d", got, limit)
	}
	if got := treetest.Max(rest, func(f treetest.FrameStat) int { return f.Painted }); got != 0 {
		t.Errorf("Quick Look's window at rest painted %d device px in a frame, want none", got)
	}
	hs.run(hs.c.closeQuicklook)
	closing := treetest.Scenario{Name: "quick look closing, the browser's frame"}
	hs.run(func() { closing.Frames = append(closing.Frames, d.Frame(t)) })
	if got := treetest.Max(closing, func(f treetest.FrameStat) int { return f.Painted }); got != 0 || hs.c.quicklookOpen() {
		t.Errorf("closing Quick Look painted %d device px of the browser (open %v), want none", got, hs.c.quicklookOpen())
	}
}

// TestGridWheelStepsOverWarmRowsCopyAndAllocateWithinBudget is the
// regression gate of #482 for lys-files' grid, at the owner's laptop
// size through the GPU path's recording: once the rows and their
// thumbnails have loaded, each wheel step copies the view, paints only
// the strip it exposes and allocates at most twice at the median (the
// driver's own damage append; 22 to 26 times before #482). It counts
// work, never time.
func TestGridWheelStepsOverWarmRowsCopyAndAllocateWithinBudget(t *testing.T) {
	hs, d := frameBrowser(t, treetest.DrawRecorded, treetest.ReportSizes[0], true)
	scrollView(t, hs, d, "grid wheel, a first pass", 10, 2, wheelStep)
	hs.run(func() { hs.c.activeView().ScrollBy(0, -10) })
	settleThumbs(t, hs, d)
	var view render.Rect
	hs.run(func() { view = d.DeviceRect(hs.c.activeView().Bounds()) })
	s := scrollView(t, hs, d, "grid wheel over warm rows", 10, 2, wheelStep)
	copied, moves := 0, 0
	for _, f := range s.Frames {
		copied, moves = copied+f.Copied, moves+f.Moves
	}
	if moves == 0 || copied != moves {
		t.Errorf("wheel steps over warm rows copied %d of %d moves, want every one", copied, moves)
	}
	if got, limit := treetest.Median(s, func(f treetest.FrameStat) int { return f.Painted }), view.W*view.H/6; got > limit {
		t.Errorf("wheel steps over warm rows paint %d device px at the median, want the exposed strip, at most %d", got, limit)
	}
	if got, limit := treetest.Median(s, func(f treetest.FrameStat) uint64 { return f.Allocs }), uint64(2); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("a wheel step over warm rows allocates %d times at the median, budget %d", got, limit)
	}
}

// holdThumbs keeps every thumbnail lookup the browser starts from
// running until the returned release (or the test's end), so a frame
// measured meanwhile counts the loop's own work, not the workers
// decoding pictures beside it.
func (hs *harness) holdThumbs(t *testing.T) (release func()) {
	t.Helper()
	var held []func()
	hs.run(func() { hs.c.spawnThumb = func(fn func()) { held = append(held, fn) } })
	release = func() {
		hs.run(func() {
			hs.c.spawnThumb = hs.c.offLoop.Go
			for _, fn := range held {
				hs.c.offLoop.Go(fn)
			}
			held = nil
		})
	}
	t.Cleanup(release)
	return release
}

// rowNodes is the most widgets a row of the list is made of over the
// active view's entries.
func rowNodes(c *Browser) int {
	most := 0
	m := rows{c, false}
	for i := range m.Len() {
		n := 0
		treetest.Walk(m.Row(i), func(widget.Widget) { n++ })
		most = max(most, n)
	}
	return most
}

// enterFolder goes to dir and draws the frame showing its listing.
func enterFolder(t *testing.T, hs *harness, d *treetest.Frames, dir string) treetest.FrameStat {
	t.Helper()
	hs.run(func() { hs.c.goTo(dir) })
	hs.settle()
	var f treetest.FrameStat
	hs.run(func() { f = d.Frame(t) })
	return f
}

// bigFolderRuns numbers the runs of TestEnteringABigFolderDrawsWithinBudget
// in the process.
var bigFolderRuns atomic.Int64

// TestEnteringABigFolderDrawsWithinBudget is the gate of #502 for
// entering a folder of 400 entries, half of them pictures, at the
// owner's laptop size through the GPU path's recording: the frame that
// shows its listing builds only the rows in view, each of at most six
// widgets (nine before: the row box around the columns around the
// name box around the icon box), and records and allocates on the
// loop at most a budget a row more than entering an empty folder does:
// 40 ops, which the name's, size's, date's and kind's glyphs take
// nearly all of, and 56 allocations (81 before the toolkit shared styles), the thumbnail
// lookups it starts held until it is drawn, after a folder of a
// picture and a text file warmed the process's caches of styles and
// icons. Its names are new to the
// process on every run, so their text is shaped as on a first visit.
// It counts work, never time.
func TestEnteringABigFolderDrawsWithinBudget(t *testing.T) {
	size := treetest.ReportSizes[0]
	treetest.PinFrameClock(t)
	hs := newHarnessWith(t, filepath.Join(t.TempDir(), "view"), nil)
	many := pictureFolder(t, filepath.Join(hs.root, "many"), fmt.Sprintf("trip %d", bigFolderRuns.Add(1)), framePictures)
	warm := pictureFolder(t, filepath.Join(hs.root, "warm"), "warm", 1)
	empty := filepath.Join(hs.root, "empty")
	if err := os.Mkdir(empty, 0o750); err != nil {
		t.Fatal(err)
	}
	hs.open(t, Options{})
	d := treetest.NewFrames(treetest.DrawRecorded)
	hs.run(func() {
		hs.cfg.Root.(interface {
			AttachStylesheet(*widget.Stylesheet)
		}).AttachStylesheet(hs.theme.Sheet)
		d.Start(t, hs.cfg.Root, size.W/2, size.H*2/3, size.Num, hs.theme.RenderPalette().Surface)
	})
	hs.settle()
	settleThumbs(t, hs, d)
	enterFolder(t, hs, d, warm)
	settleThumbs(t, hs, d)
	bare := enterFolder(t, hs, d, empty)
	hs.frames(t, d, 4)
	release := hs.holdThumbs(t)
	f := enterFolder(t, hs, d, many)
	var rows, nodes int
	hs.run(func() { rows, nodes = len(hs.c.activeView().Children()), rowNodes(hs.c) })
	release()
	t.Logf("entering the folder: layout %v, record %v, %d rows of at most %d widgets, %d ops (%d entering an empty one), %d allocs (%d), %d px painted", f.Layout, f.Record, rows, nodes, f.Ops, bare.Ops, f.Allocs, bare.Allocs, f.Painted)
	if rows == 0 || rows > 2*framePictures/10 {
		t.Fatalf("entering the folder realized %d rows, want those in view", rows)
	}
	if limit := 6; nodes > limit {
		t.Errorf("a row is %d widgets, budget %d", nodes, limit)
	}
	if limit := bare.Ops + 40*rows; f.Ops > limit {
		t.Errorf("entering the folder recorded %d ops for its %d rows, budget %d", f.Ops, rows, limit)
	}
	if limit := bare.Allocs + uint64(56*rows); testbuild.AllocBudgetsHold && f.Allocs > limit {
		t.Errorf("entering the folder allocated %d times on the loop for its %d rows, budget %d", f.Allocs, rows, limit)
	}
}

// TestAWindowEdgeDragRepaintsWhatItChanges is the gate of an edge drag
// on the browser window at the owner's laptop size, in both views: a
// frame a configure lays the window out once, keeps the last frame's
// pixels at their origin in the buffer it holds and allocates little. A
// drag of the bottom edge repaints the bands along the bottom the new
// height changed; a corner drag repaints the views, whose columns and
// cells follow the width, and leaves the rest as it was. It counts
// work, never time.
func TestAWindowEdgeDragRepaintsWhatItChanges(t *testing.T) {
	size := treetest.ReportSizes[0]
	for _, grid := range []bool{false, true} {
		hs, d := frameBrowser(t, treetest.DrawRecorded, size, grid)
		w, h := size.W/2, size.H*2/3
		window := d.DeviceRect(render.Rect{W: w, H: h})
		for _, corner := range []bool{false, true} {
			drag := treetest.Scenario{Name: "edge drag"}
			buffers := 0
			for i := range 30 {
				step := min(i, 29-i) + 1
				dw := 0
				if corner {
					dw = 12 * step
				}
				hs.run(func() {
					d.Resize(w-dw, h-8*step)
					f := d.Frame(t)
					drag.Frames = append(drag.Frames, f)
					buffers += f.Buffers
					if f.Arranges > 1 {
						t.Errorf("grid %v corner %v: drag frame %d arranged the root %d times, want once", grid, corner, i, f.Arranges)
					}
				})
			}
			limit := window.W * window.H * 9 / 10
			if !corner {
				limit = window.W * 40
			}
			if got := treetest.Median(drag, func(f treetest.FrameStat) int { return f.Painted }); got > limit {
				t.Errorf("grid %v corner %v: a drag frame paints %d device px at the median, want what the new size changed, at most %d", grid, corner, got, limit)
			}
			if buffers != 0 {
				t.Errorf("grid %v corner %v: a drag within the window's first size readied %d buffers, want none", grid, corner, buffers)
			}
			if got, limit := treetest.Median(drag, func(f treetest.FrameStat) uint64 { return f.Allocs }), uint64(512); testbuild.AllocBudgetsHold && got > limit {
				t.Errorf("grid %v corner %v: a drag frame allocates %d times at the median, budget %d", grid, corner, got, limit)
			}
			hs.run(func() {
				d.Resize(w, h)
				d.Frame(t)
			})
		}
	}
}
