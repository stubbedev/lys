package filebrowser

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/internal/thumbset"
	"github.com/stubbedev/lys/ui/widget"
)

// thumbPictures is how many pictures the thumbnail folder holds, as a
// camera's import folder does.
const thumbPictures = 2000

// thumbFolder writes thumbPictures pictures under root, every one its
// own file to decode.
func thumbFolder(t *testing.T, root string) string {
	t.Helper()
	t.Setenv(xdg.CacheHomeEnv, t.TempDir())
	dir := filepath.Join(root, "camera")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 320, 240))
	for y := range 240 {
		for x := range 320 {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 96, A: 255})
		}
	}
	var pic bytes.Buffer
	if err := png.Encode(&pic, img); err != nil {
		t.Fatal(err)
	}
	for i := range thumbPictures {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("IMG_%04d.png", i)), pic.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// thumbScene is the browser over the thumbnail folder in a frame
// driver, counting the thumbnail lookups it starts.
type thumbScene struct {
	hs      *harness
	d       *treetest.Frames
	dir     string
	started int
	held    []func()
}

// newThumbScene is the browser in view (the list, or the grid) in a
// frame driver at size, over the harness's root, the thumbnail folder
// beside it.
func newThumbScene(t *testing.T, mode treetest.DrawMode, size treetest.ReportSize, grid bool) *thumbScene {
	t.Helper()
	s := &thumbScene{hs: newHarness(t, filepath.Join(t.TempDir(), "view"))}
	hs := s.hs
	s.dir = thumbFolder(t, hs.root)
	hs.open(t, Options{})
	s.d = treetest.NewFrames(mode)
	hs.run(func() {
		hs.c.spawnThumb = s.spawn
		if grid {
			hs.c.toggleView()
		}
		hs.cfg.Root.(interface {
			AttachStylesheet(*widget.Stylesheet)
		}).AttachStylesheet(hs.theme.Sheet)
		s.d.Start(t, hs.cfg.Root, size.W/2, size.H*2/3, size.Num, hs.theme.RenderPalette().Surface)
	})
	hs.settle()
	settleThumbs(t, hs, s.d)
	t.Cleanup(func() { hs.run(s.release) })
	return s
}

// spawn starts a lookup's worker, counted, or holds it while hold
// asked.
func (s *thumbScene) spawn(fn func()) {
	s.started++
	if s.held != nil {
		s.held = append(s.held, fn)
		return
	}
	s.hs.c.offLoop.Go(fn)
}

// hold keeps the lookups started from running until release, so the
// frames meanwhile count the loop's own work.
func (s *thumbScene) hold() { s.held = []func(){} }

func (s *thumbScene) release() {
	held := s.held
	s.held = nil
	for _, fn := range held {
		s.hs.c.offLoop.Go(fn)
	}
}

// enter goes to the thumbnail folder, its lookups held, and draws the
// frame showing its listing and four more; then lets them run and
// draws until every row in view shows its thumbnail.
func (s *thumbScene) enter(t *testing.T) (entering, landing treetest.Scenario) {
	t.Helper()
	hs := s.hs
	hs.run(s.hold)
	hs.run(func() { hs.c.goTo(s.dir) })
	hs.settle()
	hs.run(func() { entering = s.d.Run(t, "entering the folder", 5, nil) })
	hs.run(s.release)
	var shown int
	hs.run(func() { shown = len(s.shown()) })
	return entering, s.untilLanded(t, fmt.Sprintf("the %d thumbnails in view landing", shown))
}

// shown are the paths of the entries whose rows are in view.
func (s *thumbScene) shown() map[string]bool {
	out := map[string]bool{}
	view := s.hs.c.activeView()
	for _, k := range view.Children() {
		b := k.(widget.Boundser).Bounds()
		if i := view.IndexAt(widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}); i >= 0 && i < len(s.hs.c.s.entries) {
			out[s.hs.c.s.entries[i].Path] = true
		}
	}
	return out
}

// made counts the thumbnails the browse made, and of them those for
// rows that are not among shown.
func (s *thumbScene) made(shown map[string]bool) (made, unseen int) {
	s.hs.c.thumbs.Each(func(k thumbset.Key, r *thumbnail.Raster) {
		if r == nil {
			return
		}
		made++
		if !shown[k.Path] {
			unseen++
		}
	})
	return made, unseen
}

// landed reports whether every row in view shows its thumbnail.
func (s *thumbScene) landed() bool {
	for p := range s.shown() {
		r, ok := s.hs.c.thumbs.Found(tk(p, s.px()))
		if !ok || r == nil {
			return false
		}
	}
	return true
}

func (s *thumbScene) px() int {
	if s.hs.c.s.view.grid {
		return defaultGridIcon
	}
	return rowIconPx
}

// untilLanded draws frames until every row in view shows its
// thumbnail, the frames that landed one in landing.
func (s *thumbScene) untilLanded(t *testing.T, name string) treetest.Scenario {
	t.Helper()
	landing := treetest.Scenario{Name: name}
	waittest.Until(t, func() bool {
		var done bool
		s.hs.run(func() {
			before := s.hs.c.thumbs.Len()
			f := s.d.Frame(t)
			if s.hs.c.thumbs.Len() != before || f.Painted > 0 {
				landing.Frames = append(landing.Frames, f)
			}
			done = s.landed()
		})
		return done
	}, "the thumbnails in view")
	return landing
}

// fling scrolls the active view by step rows a frame for n frames,
// drawing each, while the lookups it starts are held, then lets them
// run and draws until every row in view at its end shows its
// thumbnail and no lookup is left. It returns the lookups started,
// the thumbnails made before the view's last landed, those made in
// all, and of those the ones for rows the fling had passed.
func (s *thumbScene) fling(t *testing.T, n, step int) (started, beforeView, made, unseen int) {
	t.Helper()
	hs := s.hs
	var first map[string]bool
	var base int
	hs.run(func() { first, base = s.shown(), s.hs.c.thumbs.Len() })
	from := s.started
	hs.run(s.hold)
	for range n {
		hs.run(func() {
			hs.c.activeView().ScrollBy(0, step)
			s.d.Frame(t)
		})
	}
	var rest map[string]bool
	hs.run(func() {
		rest = s.shown()
		s.release()
	})
	s.untilLanded(t, "after the fling")
	hs.run(func() { beforeView = s.hs.c.thumbs.Len() - base })
	hs.waitThumbs(t)
	hs.run(func() {
		for p := range first {
			rest[p] = true
		}
		made, unseen = s.made(rest)
		made -= base
	})
	return s.started - from, beforeView, made, unseen
}

// TestThumbnailFrameCostReport measures a folder of 2,000 pictures in
// the list and the grid: the frames that draw the first screen's
// thumbnails as they land, and a fling down the folder: the lookups it
// starts, the thumbnails made before those in view at its end, and
// those made for rows it passed. At the owner's laptop size and at
// 1920x1080, on the CPU and on Vulkan when LYS_TEST_GPU names a
// device. It runs only when LYS_FRAMECOST is set: the times are for
// reading, not for gating.
func TestThumbnailFrameCostReport(t *testing.T) {
	treetest.RequireFrameCost(t)
	for _, mode := range treetest.ReportModes() {
		for _, size := range treetest.ReportSizes {
			for _, grid := range []bool{false, true} {
				s := newThumbScene(t, mode, size, grid)
				view := "list"
				if grid {
					view = "grid"
				}
				tag := size.Tag(mode) + " " + view
				entering, landing := s.enter(t)
				t.Log(tag, entering)
				t.Log(tag, landing)
				started, beforeView, made, unseen := s.fling(t, 40, 3)
				t.Logf("%s fling of 40 frames, 3 rows a frame: %d lookups started, %d thumbnails made before the view's last, %d in all, %d for rows it passed", tag, started, beforeView, made, unseen)
			}
		}
	}
}

// TestAFlingThumbnailsOnlyTheRowsItStopsOn is the gate of a fling down
// a folder of 2,000 pictures, in the list and the grid at the owner's
// laptop size through the GPU path's recording: the rows it passes
// make no thumbnail (all 120 of the list's and 222 of the grid's
// before), it starts at most a lookup for each row in view at its end
// and one for each worker, which it stops, and the view's own
// thumbnails are the first to land (after every one the fling passed,
// before). It counts work, never time.
func TestAFlingThumbnailsOnlyTheRowsItStopsOn(t *testing.T) {
	for _, grid := range []bool{false, true} {
		s := newThumbScene(t, treetest.DrawRecorded, treetest.ReportSizes[0], grid)
		s.enter(t)
		var shown int
		s.hs.run(func() { shown = len(s.shown()) })
		started, beforeView, made, unseen := s.fling(t, 40, 3)
		if unseen != 0 {
			t.Errorf("grid %v: the fling made %d thumbnails for rows it passed, want none", grid, unseen)
		}
		if made == 0 {
			t.Errorf("grid %v: the fling made no thumbnail for the rows it stopped on", grid)
		}
		if limit := shown + thumbnail.Workers; started > limit {
			t.Errorf("grid %v: the fling started %d lookups, want at most the %d rows in view and the %d workers", grid, started, shown, thumbnail.Workers)
		}
		if beforeView > shown {
			t.Errorf("grid %v: %d thumbnails were made before the last of the %d in view, want none besides theirs", grid, beforeView, shown)
		}
	}
}

// TestALookupLetGoOfAsItsRowLeftAsksAgainBack is the gate of a row
// whose lookup was let go of: entering the folder, the lookups held,
// then scrolling a screen down and straight back up, the rows back in
// view (kept by the view, never built again) ask for their thumbnails
// again, which land, made at the device size the rows show them at:
// 72 px for the grid's 48 at scale 1.5, never 96 resampled on the loop.
func TestALookupLetGoOfAsItsRowLeftAsksAgainBack(t *testing.T) {
	for _, grid := range []bool{false, true} {
		s := newThumbScene(t, treetest.DrawRecorded, treetest.ReportSizes[0], grid)
		hs := s.hs
		hs.run(s.hold)
		hs.run(func() { hs.c.goTo(s.dir) })
		hs.settle()
		var lines int
		hs.run(func() {
			s.d.Frame(t)
			lines = len(s.shown()) / max(1, hs.c.ui.grid.Columns())
			if !grid {
				lines = len(s.shown())
			}
		})
		for _, step := range []int{lines, -lines} {
			hs.run(func() {
				hs.c.activeView().ScrollBy(0, step)
				s.d.Frame(t)
				s.d.Frame(t)
			})
		}
		hs.run(s.release)
		s.untilLanded(t, "back at the top")
		hs.run(func() {
			want := s.px() * treetest.ReportSizes[0].Num / 120
			for p := range s.shown() {
				if got := foundThumb(s.hs.c.thumbs, tk(p, s.px())).Image.Bounds().Dx(); got != want {
					t.Errorf("grid %v: %s's thumbnail is %d px, want the %d its row shows", grid, filepath.Base(p), got, want)
				}
			}
		})
	}
}
