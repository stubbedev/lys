package filebrowser

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/desktop/thumbnail"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
)

// photoFolder is a folder of n small PNG photos in the harness's tree,
// and their paths.
func photoFolder(t *testing.T, hs *harness, n int) (string, []string) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := filepath.Join(hs.root, "photos")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}
	paths := make([]string, n)
	for i := range paths {
		paths[i] = filepath.Join(dir, string(rune('a'+i))+".png")
		if err := os.WriteFile(paths[i], buf.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir, paths
}

// showGrid turns the browse to the grid and lays its window out, as
// its next frame does: the cells in view ask for their thumbnails.
func (hs *harness) showGrid() {
	hs.do(func() {
		hs.c.SetGrid(true)
		lay(hs.cfg.Root, defaultW, defaultH)
	})
}

// scrollThrough draws the window a frame at a time from where the
// active view stands to its last row, half a view further each frame,
// as scrolling through it does; on each frame until (waittest.Until,
// or UntilSlow for slow lookups) waits for the thumbnail lookups the
// rows in view asked for to end.
func (hs *harness) scrollThrough(t *testing.T, until func(testing.TB, func() bool, string)) {
	t.Helper()
	var last thumbKey
	for {
		hs.frame(defaultW, defaultH)
		var shown []thumbKey
		var end string
		hs.run(func() {
			shown = hs.c.shownThumbs()
			if n := len(hs.c.s.entries); n > 0 {
				end = hs.c.s.entries[n-1].Path
			}
		})
		if len(shown) == 0 || shown[len(shown)-1] == last {
			t.Fatalf("scrolling through the view stopped at %v, short of %q", last, end)
		}
		until(t, func() bool {
			var asked bool
			hs.do(func() {
				asked = slices.ContainsFunc(shown, func(k thumbKey) bool {
					_, ok := hs.c.thumbs.waiting[k]
					return ok
				})
			})
			return !asked
		}, "the thumbnail lookups of the rows in view to end")
		last = shown[len(shown)-1]
		if last.path == end {
			return
		}
		hs.run(func() {
			view := hs.c.activeView()
			view.ScrollPixels(0, float64(view.Bounds().H/2))
		})
	}
}

// thumbIDs are the identities of the request's thumbnails found.
func (hs *harness) thumbIDs() []render.ImageID {
	var ids []render.ImageID
	hs.run(func() {
		hs.c.thumbs.found.Each(func(_ thumbKey, r *thumbnail.Raster) {
			if r != nil {
				ids = append(ids, r.Image.ID)
			}
		})
	})
	slices.Sort(ids)
	return ids
}

// Closing the dialog frees every thumbnail it found: the renderer
// forgets each one and its pixels go back; while it is open none is.
// Opening it again makes them anew.
func TestClosingFreesEveryThumbnailAndReopeningMakesThemAgain(t *testing.T) {
	hs := newHarness(t, "")
	dir, paths := photoFolder(t, hs, 3)
	open := func() []render.ImageID {
		hs.open(t, in(openFile, dir))
		for _, p := range paths {
			hs.waitThumb(t, p, rowIconPx)
		}
		ids := hs.thumbIDs()
		if len(ids) != len(paths) {
			t.Fatalf("%d thumbnails found, want %d", len(ids), len(paths))
		}
		if live := hs.c.thumbnailer.Live(); live != len(paths) {
			t.Errorf("%d thumbnails allocated while the dialog is open, want %d", live, len(paths))
		}
		if len(hs.forgotten) != 0 {
			t.Errorf("the open dialog's thumbnails %v were forgotten", hs.forgotten)
		}
		return ids
	}
	closeDialog := func(ids []render.ImageID) {
		hs.hide()
		hs.run(func() {
			if live := hs.c.thumbnailer.Live(); live != 0 {
				t.Errorf("%d thumbnails still allocated after the dialog closed", live)
			}
			if hs.c.thumbs.found.Len() != 0 || len(hs.c.thumbs.waiting) != 0 {
				t.Errorf("the closed dialog still holds %d thumbnails and %d lookups", hs.c.thumbs.found.Len(), len(hs.c.thumbs.waiting))
			}
			got := slices.Sorted(slices.Values(hs.forgotten))
			if !slices.Equal(got, ids) {
				t.Errorf("forgot %v, want every thumbnail %v", got, ids)
			}
			hs.forgotten = nil
		})
	}
	first := open()
	closeDialog(first)
	again := open()
	if slices.ContainsFunc(again, func(id render.ImageID) bool { return slices.Contains(first, id) }) {
		t.Errorf("the reopened dialog draws the freed thumbnails %v again", first)
	}
	drawn := 0
	hs.run(func() {
		list := rows{hs.c, false}
		for i := range list.Len() {
			for _, img := range treetest.All[*thumbPicture](list.Row(i)) {
				if img.Loaded() {
					drawn++
				}
			}
		}
	})
	if drawn != len(paths) {
		t.Errorf("%d rows draw a thumbnail after reopening, want %d", drawn, len(paths))
	}
	closeDialog(again)
}

// A lookup still waiting when the dialog closes gives up and lands
// nothing; one that finished as it closed is freed instead of shown.
func TestClosingCancelsThumbnailsInFlight(t *testing.T) {
	hs := newHarness(t, "")
	dir, paths := photoFolder(t, hs, 3)
	budget, release := holdBudget(t, hs)
	th := hs.c.thumbnailer
	hs.open(t, in(openFile, dir))
	waittest.Until(t, func() bool { return budget.Waiting() == len(paths) }, "every lookup to wait for the budget")
	hs.hide()
	waittest.Until(t, func() bool { return budget.Waiting() == 0 }, "the lookups to stop waiting")
	release()
	waittest.Until(t, func() bool { return budget.Waiting() == 0 && budget.Held() == 0 }, "the lookups to end")
	hs.flush()
	hs.run(func() {
		if n := hs.c.thumbs.found.Len(); n != 0 {
			t.Errorf("%d cancelled lookups landed", n)
		}
		if live := th.Live(); live != 0 {
			t.Errorf("%d thumbnails allocated after the cancelled lookups", live)
		}
	})

	late, err := th.Square(context.Background(), paths[0], "", 2*rowIconPx)
	if err != nil {
		t.Fatal(err)
	}
	hs.run(func() {
		hs.c.landThumb(hs.c.thumbs, &thumbJob{key: thumbKey{paths[0], rowIconPx}, stop: func() {}}, late, nil)
		if hs.c.thumbs.found.Len() != 0 {
			t.Error("a thumbnail that finished after its dialog closed landed")
		}
		if live := th.Live(); live != 0 {
			t.Errorf("the late thumbnail is still allocated (%d)", live)
		}
	})
}

// Thumbnails made after the loop ended land nowhere: Close frees them
// with the ones the dialog found, leaving no allocation behind.
func TestCloseFreesThumbnailsMadeAfterTheLoopEnded(t *testing.T) {
	hs := newHarness(t, "")
	dir, paths := photoFolder(t, hs, 3)
	budget, release := holdBudget(t, hs)
	th := hs.c.thumbnailer
	hs.open(t, in(openFile, dir))
	waittest.Until(t, func() bool { return budget.Waiting() == len(paths) }, "every lookup to wait for the budget")
	hs.endLoop()
	release()
	waittest.Until(t, func() bool { return th.Live() == len(paths) }, "every lookup to make its thumbnail after the loop ended")
	hs.c.Close()
	if live := th.Live(); live != 0 {
		t.Errorf("%d thumbnails still allocated after Close", live)
	}
}

// holdBudget gives hs a thumbnailer whose decode budget the test holds
// whole until it calls release.
func holdBudget(t *testing.T, hs *harness) (budget *thumbnail.Budget, release func()) {
	t.Helper()
	budget = thumbnail.NewBudget(thumbnail.DecodeBudget)
	hs.c.thumbnailer = thumbnail.New(withBudget(hostThumbnails(), budget))
	release, err := budget.Acquire(context.Background(), budget.Total())
	if err != nil {
		t.Fatal(err)
	}
	return budget, release
}

// foundThumb is the thumbnail ts found for k, nil for none.
func foundThumb(ts *thumbSet, k thumbKey) *thumbnail.Raster {
	r, _ := ts.found.Get(k)
	return r
}

// Leaving a folder frees every thumbnail of it: the renderer forgets
// each one and its pixels go back, while the browse goes on. Coming back
// makes them anew.
func TestLeavingAFolderFreesItsThumbnails(t *testing.T) {
	hs := newHarness(t, "")
	dir, paths := photoFolder(t, hs, 3)
	empty := filepath.Join(hs.root, "empty")
	if err := os.Mkdir(empty, 0o700); err != nil {
		t.Fatal(err)
	}
	visit := func() []render.ImageID {
		hs.do(func() { hs.c.goTo(dir) })
		hs.frame(defaultW, defaultH)
		for _, p := range paths {
			hs.waitThumb(t, p, rowIconPx)
		}
		ids := hs.thumbIDs()
		if len(ids) != len(paths) {
			t.Fatalf("%d thumbnails found, want %d", len(ids), len(paths))
		}
		return ids
	}
	hs.open(t, in(openFile, hs.root))
	first := visit()
	if len(hs.forgotten) != 0 {
		t.Errorf("the folder shown had its thumbnails %v forgotten", hs.forgotten)
	}
	hs.do(func() { hs.c.goTo(empty) })
	hs.frame(defaultW, defaultH)
	hs.run(func() {
		if live := hs.c.thumbnailer.Live(); live != 0 {
			t.Errorf("%d thumbnails still allocated after leaving their folder", live)
		}
		if n := hs.c.thumbs.found.Len(); n != 0 {
			t.Errorf("the empty folder holds %d thumbnails", n)
		}
		if got := slices.Sorted(slices.Values(hs.forgotten)); !slices.Equal(got, first) {
			t.Errorf("forgot %v, want every thumbnail of the folder left %v", got, first)
		}
		hs.forgotten = nil
	})
	again := visit()
	if slices.ContainsFunc(again, func(id render.ImageID) bool { return slices.Contains(first, id) }) {
		t.Errorf("the folder visited again draws the freed thumbnails %v", first)
	}
	if live := hs.c.thumbnailer.Live(); live != len(paths) {
		t.Errorf("%d thumbnails allocated on coming back, want %d", live, len(paths))
	}
	hs.do(hs.c.Reload)
	if len(hs.forgotten) != 0 {
		t.Errorf("reading the folder shown again forgot its thumbnails %v", hs.forgotten)
	}
}

// heldPictures counts the rows of the active view drawing a thumbnail
// their browse holds.
func (hs *harness) heldPictures() int {
	n := 0
	hs.run(func() {
		for _, r := range hs.c.activeView().Children() {
			for _, p := range treetest.All[*thumbPicture](r) {
				if p.held() {
					n++
				}
			}
		}
	})
	return n
}

// Scrolling through a folder of more thumbnails than the budget holds
// keeps those it holds within it, freeing the ones drawn least recently;
// a row scrolled back into view asks for its thumbnail again and draws
// it.
func TestScrollingThroughAFolderKeepsItsThumbnailsWithinTheBudget(t *testing.T) {
	hs := newHarness(t, "")
	dir, paths := photoFolder(t, hs, 60)
	hs.open(t, in(openFile, hs.root))
	var budget int
	hs.run(func() {
		px := hs.c.thumbPx(rowIconPx)
		budget = 24 * 4 * px * px
		hs.c.thumbBudget = budget
	})
	hs.do(func() { hs.c.goTo(dir) })
	hs.scrollThrough(t, waittest.Until)
	hs.run(func() {
		held := 0
		hs.c.thumbs.found.Each(func(_ thumbKey, r *thumbnail.Raster) {
			if r != nil {
				held++
			}
		})
		if cost := hs.c.thumbs.found.Cost(); cost > budget {
			t.Errorf("the browse holds %d bytes of thumbnails, budget %d", cost, budget)
		}
		if held >= len(paths) {
			t.Errorf("the browse holds all %d thumbnails, want the budget to let some go", held)
		}
		if live := hs.c.thumbnailer.Live(); live != held {
			t.Errorf("%d thumbnails allocated, want the %d held: those let go are freed", live, held)
		}
		if len(hs.forgotten) != len(paths)-held {
			t.Errorf("the renderer forgot %d thumbnails, want the %d let go", len(hs.forgotten), len(paths)-held)
		}
	})
	hs.run(func() { hs.c.activeView().ScrollPixels(0, -1e6) })
	hs.frame(defaultW, defaultH)
	hs.waitThumbs(t)
	hs.frame(defaultW, defaultH)
	var shown int
	hs.run(func() { shown = len(hs.c.shownThumbs()) })
	if got := hs.heldPictures(); got < shown || shown == 0 {
		t.Errorf("back at the top %d rows draw a held thumbnail, want all %d in view", got, shown)
	}
}

func withBudget(cfg thumbnail.Config, budget *thumbnail.Budget) thumbnail.Config {
	cfg.Budget = budget
	return cfg
}
