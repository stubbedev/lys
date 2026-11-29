package launcher

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/apptheme"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/app"
)

// frameApps are the words the frame cost panel's applications are named
// from: every pair, so a typed prefix finds many and narrows as it grows.
var frameApps = [2][]string{
	{"Fire", "File", "Film", "Font", "Photo", "Paint", "Power", "Print", "Text", "Term", "Disk", "Data", "Mail", "Music", "Map", "Media"},
	{"fox", "Manager", "Viewer", "Editor", "Studio", "Monitor", "Player", "Browser", "Settings", "Tool", "Writer", "Reader", "Mixer", "Center", "Shot"},
}

var frameIcons = []string{"ld-search-symbolic", "ld-calculator-symbolic", "ld-globe-symbolic", "ld-link-symbolic", "ld-activity-symbolic"}

// framePanel is the search panel over 240 installed applications, the
// owner's animations on, hosted in a frame driver at w x h and scale
// num/120 and settled open.
func framePanel(t *testing.T, mode treetest.DrawMode, size treetest.ReportSize) (*panelHarness, *panel, *treetest.Frames) {
	t.Helper()
	h, d := frameApps240(t, mode, size)
	p, _ := h.openPanel()
	p.v.list.setScale(size.Num, 120)
	h.typed(p, "e")
	h.until("the applications", func() bool { return len(p.frame.Rows) >= 8 })
	settleFrames(t, h, p, d)
	h.typed(p, "")
	settleFrames(t, h, p, d)
	return h, p, d
}

// frameApps240 is a launcher over 240 installed applications, the
// owner's animations on, whose panel opens in a frame driver at w x h
// and scale num/120.
func frameApps240(t *testing.T, mode treetest.DrawMode, size treetest.ReportSize) (*panelHarness, *treetest.Frames) {
	t.Helper()
	treetest.PinFrameClock(t)
	useBundledIcons(t)
	h := newPanelHarness(t)
	apps := filepath.Join(os.Getenv("XDG_DATA_HOME"), "applications")
	if err := os.MkdirAll(apps, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DATA_DIRS", t.TempDir())
	n := 0
	for _, a := range frameApps[0] {
		for _, b := range frameApps[1] {
			entry := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=%s%s\nExec=true\nIcon=%s\n", a, b, frameIcons[n%len(frameIcons)])
			if err := os.WriteFile(filepath.Join(apps, fmt.Sprintf("app%03d.desktop", n)), []byte(entry), 0o600); err != nil {
				t.Fatal(err)
			}
			n++
		}
	}
	h.cfg.Animations.Enabled = true
	h.cfg.Launcher.Search.Providers = []config.LauncherSearchProvider{config.SearchApps, config.SearchCalculator, config.SearchWeb}
	h.cfg.Launcher.Search.Previews = false
	h.cfg.Launcher.Lines = 5
	h.s.d.Sheet = apptheme.New(h.cfg).Sheet
	return h, hostFrames(t, h, mode, size)
}

// hostFrames hosts the surface h opens next in a frame driver at w x h
// and scale num/120, as the window hosts its root as it maps.
func hostFrames(t *testing.T, h *panelHarness, mode treetest.DrawMode, size treetest.ReportSize) *treetest.Frames {
	t.Helper()
	d := treetest.NewFrames(mode)
	open := h.s.d.Open
	h.s.d.Open = func(c app.LayerConfig) (Window, error) {
		d.Start(t, c.Root, size.W, size.H, size.Num, render.Color(0))
		return open(c)
	}
	return d
}

// settleFrames draws until the panel's springs rest and its icons came.
func settleFrames(t *testing.T, h *panelHarness, p *panel, d *treetest.Frames) {
	t.Helper()
	for range 60 {
		h.loop.pump()
		d.Frame(t)
	}
	h.until("the rows' icons", func() bool { return len(p.v.list.waiting) == 0 })
	d.Settle(t, 4)
}

// typeKeys types text one key at a time and draws each key: the loop's
// work showing the rows the engine sent back (apply), the key's first
// frame, and the frames after it until the next key, a key every
// interval at 120 frames a second.
func typeKeys(t *testing.T, h *panelHarness, p *panel, d *treetest.Frames, text string, interval int) (apply, first, after treetest.Scenario) {
	t.Helper()
	apply = treetest.Scenario{Name: "keystroke, the rows applied on the loop"}
	first = treetest.Scenario{Name: "keystroke, its frame"}
	after = treetest.Scenario{Name: "keystroke, the frames after"}
	for i := range text {
		typed := text[:i+1]
		p.v.Entry.SetText(typed)
		apply.Frames = append(apply.Frames, applyRows(h, p, typed))
		first.Frames = append(first.Frames, d.Frame(t))
		for range interval - 1 {
			h.loop.pump()
			after.Frames = append(after.Frames, d.Frame(t))
		}
	}
	return apply, first, after
}

// applyRows pumps the loop until it applied the rows for typed, and
// returns the loop's own work as Layout and Allocs: the time and heap
// allocations of the functions it ran, never the wait for the search
// off the loop.
func applyRows(h *panelHarness, p *panel, typed string) treetest.FrameStat {
	h.t.Helper()
	var st treetest.FrameStat
	waittest.UntilShowing(h.t, func() bool {
		if h.loop.queued() {
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			start := time.Now()
			h.loop.pump()
			st.Layout += time.Since(start)
			runtime.ReadMemStats(&after)
			st.Allocs += after.Mallocs - before.Mallocs
			st.Bytes += after.TotalAlloc - before.TotalAlloc
		}
		return p.frame.Query == typed
	}, "rows for "+typed, h.state)
	return st
}

// wheelList turns the wheel over the list n times, a step every interval
// frames, and draws every frame.
func wheelList(t *testing.T, h *panelHarness, p *panel, d *treetest.Frames, name string, n, interval int) treetest.Scenario {
	t.Helper()
	return d.Run(t, name, n*interval, func(i int) {
		h.loop.pump()
		if i%interval == 0 {
			p.v.list.ScrollBy(0, 1)
		}
	})
}

// TestLauncherFrameCostReport measures typing into and scrolling the
// search panel at the owner's laptop size and at 1920x1080, on the CPU
// and on Vulkan when LYS_TEST_GPU names a device. It runs only when
// LYS_FRAMECOST is set: the times are for reading, not for gating.
func TestLauncherFrameCostReport(t *testing.T) {
	treetest.RequireFrameCost(t)
	for _, mode := range treetest.ReportModes() {
		for _, size := range treetest.ReportSizes {
			h, p, d := framePanel(t, mode, size)
			tag := size.Tag(mode)
			apply, first, after := typeKeys(t, h, p, d, "photo", 10)
			t.Log(tag, apply)
			t.Log(tag, first)
			t.Log(tag, after)
			h.typed(p, "e")
			settleFrames(t, h, p, d)
			t.Log(tag, wheelList(t, h, p, d, "results wheel, a step every 4 frames", 3, 4))
			h.stop()
			h, p, d, path := quickLookFrames(t, mode, size)
			open, first, rest, closing, _ := lookFrames(t, h, p, d, mode, size, path)
			t.Log(tag, open)
			t.Log(tag, first)
			t.Log(tag, rest)
			t.Log(tag, closing)
			h.stop()
		}
	}
}

// TestLauncherKeystrokeFramesPaintOnlyThePanel is the regression gate
// of #479 for typing, at the owner's laptop size through the GPU path's
// recording: a key's frame and the frames of the panel springing to its
// new height repaint the panel, never the output it floats on (all of
// it painted on every frame before), a spring frame only the band at
// the panel's moving bottom edge (#497, the whole panel before), allocate within budget, and a
// panel at rest paints nothing. The loop's work applying the rows a key's
// search sent back allocates at most 16 times (#502). It counts work,
// never time.
func TestLauncherKeystrokeFramesPaintOnlyThePanel(t *testing.T) {
	size := treetest.ReportSizes[0]
	h, p, d := framePanel(t, treetest.DrawRecorded, size)
	output := d.DeviceRect(p.v.root.Bounds())
	apply, first, after := typeKeys(t, h, p, d, "photo", 10)
	t.Logf("%s", apply)
	if got, limit := treetest.Median(apply, func(f treetest.FrameStat) uint64 { return f.Allocs }), uint64(16); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("applying a keystroke's rows allocates %d times on the loop at the median, budget %d", got, limit)
	}
	for _, s := range []treetest.Scenario{first, after} {
		painted := treetest.Median(s, func(f treetest.FrameStat) int { return f.Painted })
		if limit := output.W * output.H / 4; painted > limit {
			t.Errorf("%s paints %d device px at the median, want the panel's, at most %d of the output's %d", s.Name, painted, limit, output.W*output.H)
		}
		t.Logf("%s", s)
	}
	panel := d.DeviceRect(p.v.box.Bounds())
	if got, limit := treetest.Median(after, func(f treetest.FrameStat) int { return f.Painted }), panel.W*panel.H/3; got > limit {
		t.Errorf("a frame of the panel springing to its height paints %d device px at the median, want the band at its moving bottom edge, at most a third of the panel's %d", got, panel.W*panel.H)
	}
	if got, limit := treetest.Median(first, func(f treetest.FrameStat) uint64 { return f.Allocs }), uint64(320); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("a keystroke's frame allocates %d times at the median, budget %d", got, limit)
	}
	if got, limit := treetest.Median(after, func(f treetest.FrameStat) uint64 { return f.Allocs }), uint64(8); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("a frame of the panel springing allocates %d times at the median, budget %d", got, limit)
	}
	settleFrames(t, h, p, d)
	rest := d.Run(t, "at rest", 10, func(int) { h.loop.pump() })
	if got := treetest.Max(rest, func(f treetest.FrameStat) int { return f.Painted }); got != 0 {
		t.Errorf("a panel at rest painted %d device px in a frame, want none", got)
	}
}

// lookFrames opens Quick Look on the selected copied file and draws the
// panel's frames until it shows the text (open) and the panel's frame
// of the key closing it (closing); then it opens Quick Look again and
// draws its window on a driver of its own at the size it opened at,
// its first frame and its frames at rest (first, rest). The two drivers
// never take turns, so neither's frames count the other's.
func lookFrames(t *testing.T, h *panelHarness, p *panel, d *treetest.Frames, mode treetest.DrawMode, size treetest.ReportSize, path string) (open, first, rest, closing treetest.Scenario, look *treetest.Frames) {
	t.Helper()
	open = lookOpen(t, h, p, d, path)
	opened := lookShows(h, p, path)
	if !h.key("Shift+space") {
		t.Fatal("the second Shift+Space was not taken")
	}
	closing = d.Run(t, "quick look, the panel's frame of its close", 1, nil)
	h.key("Shift+space")
	h.until("Quick Look open again", opened)
	w := h.look()
	look = treetest.NewFrames(mode)
	look.Start(t, w.cfg.Root, int(w.cfg.Width), int(w.cfg.Height), size.Num, apptheme.New(h.cfg).RenderPalette().Surface)
	first = treetest.Scenario{Name: "quick look, its window's first frame"}
	first.Frames = append(first.Frames, look.Frame(t))
	rest = look.Run(t, "quick look, its window at rest", 20, func(int) { h.loop.pump() })
	return open, first, rest, closing, look
}

// lookShows reports Quick Look's window open on path's text.
func lookShows(h *panelHarness, p *panel, path string) func() bool {
	return func() bool {
		q := p.v.ql
		v := q.look.View()
		return q.shows == quickLookFile && v.Path() == path && v.Renderer() == preview.Text && h.look() != nil
	}
}

// lookOpen presses Shift+Space on the selected copied file and draws
// the panel's frames until Quick Look's window opens on its text.
func lookOpen(t *testing.T, h *panelHarness, p *panel, d *treetest.Frames, path string) treetest.Scenario {
	t.Helper()
	opened := lookShows(h, p, path)
	open := treetest.Scenario{Name: "quick look, the panel's frames from its key to its content"}
	if !h.key("Shift+space") {
		t.Fatal("Shift+Space was not taken")
	}
	h.until("Quick Look's window showing the text", func() bool {
		open.Frames = append(open.Frames, d.Frame(t))
		return opened()
	})
	return open
}

// quickLookFrames is a search panel over a copied file, hosted in a
// frame driver and settled with the file selected.
func quickLookFrames(t *testing.T, mode treetest.DrawMode, size treetest.ReportSize) (*panelHarness, *panel, *treetest.Frames, string) {
	t.Helper()
	treetest.PinFrameClock(t)
	h, path := quickLookHarness(t)
	h.s.d.Sheet = apptheme.New(h.cfg).Sheet
	d := hostFrames(t, h, mode, size)
	p, _ := h.openPanel()
	h.typed(p, "notes.txt")
	h.until("the copied file selected", func() bool { return isFile(path)(p.selectedRow()) })
	settleFrames(t, h, p, d)
	return h, p, d, path
}

// TestLauncherQuickLookPaintsOnlyItsOwnWindow is the regression gate of
// #479 and #518 for the launcher's Quick Look, at the owner's laptop
// size through the GPU path's recording. Quick Look is a window of its
// own over the launcher: opening and closing it paint nothing of the
// launcher's surface but the field's blinking caret, its window's first
// frame paints that window once within an allocation budget, and at
// rest it paints nothing. It counts work, never time.
func TestLauncherQuickLookPaintsOnlyItsOwnWindow(t *testing.T) {
	size := treetest.ReportSizes[0]
	h, p, d, path := quickLookFrames(t, treetest.DrawRecorded, size)
	open, first, rest, closing, look := lookFrames(t, h, p, d, treetest.DrawRecorded, size, path)
	caret := d.DeviceRect(p.v.Entry.Bounds()).H * 4
	for _, s := range []treetest.Scenario{open, closing} {
		if got := treetest.Max(s, func(f treetest.FrameStat) int { return f.Painted }); got > caret {
			t.Errorf("%s painted %d device px of the launcher in a frame, want at most the field's blinking caret, %d", s.Name, got, caret)
		}
	}
	window := look.DeviceRect(p.v.ql.look.View().Root().Bounds())
	if got, limit := treetest.Max(first, func(f treetest.FrameStat) int { return f.Painted }), window.W*window.H; got == 0 || got > limit {
		t.Errorf("Quick Look's first frame painted %d device px, want its window's %d once", got, limit)
	}
	if got, limit := treetest.Max(first, func(f treetest.FrameStat) uint64 { return f.Allocs }), uint64(4000); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("Quick Look's first frame allocates %d times, budget %d", got, limit)
	}
	if got := treetest.Max(rest, func(f treetest.FrameStat) int { return f.Painted }); got != 0 {
		t.Errorf("Quick Look's window at rest painted %d device px in a frame, want none", got)
	}
}

// TestLauncherWheelStepsCopyTheResults is the regression gate of #496:
// at the owner's laptop size through the GPU path's recording, every
// frame of a wheel step over the results copies the rows on show and
// paints only what the step exposed and what floats over the list,
// never the list's whole view. It counts work, never time.
func TestLauncherWheelStepsCopyTheResults(t *testing.T) {
	size := treetest.ReportSizes[0]
	h, p, d := framePanel(t, treetest.DrawRecorded, size)
	h.typed(p, "e")
	h.until("the applications", func() bool { return len(p.frame.Rows) >= 8 })
	settleFrames(t, h, p, d)
	view := d.DeviceRect(p.v.list.Bounds())
	s := wheelList(t, h, p, d, "results wheel", 6, 4)
	moving := 0
	for i, f := range s.Frames {
		if f.Moves == 0 {
			continue
		}
		moving++
		if f.Copied != f.Moves {
			t.Errorf("frame %d copied %d of its %d moves, want the rows on show copied", i, f.Copied, f.Moves)
		}
		if limit := view.W * view.H / 3; f.Painted > limit {
			t.Errorf("frame %d painted %d device px, want the strip it exposed, at most a third of the list's %d", i, f.Painted, view.W*view.H)
		}
	}
	if moving == 0 {
		t.Fatal("no frame of the wheel steps moved the list")
	}
	t.Logf("%s", s)
}
