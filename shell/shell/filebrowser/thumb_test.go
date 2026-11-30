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
	"github.com/stubbedev/lys/ui/widget"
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
		for _, r := range hs.c.thumbs.found {
			if r != nil {
				ids = append(ids, r.Image.ID)
			}
		}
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
			if len(hs.c.thumbs.found) != 0 || len(hs.c.thumbs.waiting) != 0 {
				t.Errorf("the closed dialog still holds %d thumbnails and %d lookups", len(hs.c.thumbs.found), len(hs.c.thumbs.waiting))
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
			for _, img := range treetest.All[*widget.Image](list.Row(i)) {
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
		if n := len(hs.c.thumbs.found); n != 0 {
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
		if len(hs.c.thumbs.found) != 0 {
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
	hs.c.thumbnailer = thumbnail.New(thumbnail.Config{Budget: budget})
	release, err := budget.Acquire(context.Background(), budget.Total())
	if err != nil {
		t.Fatal(err)
	}
	return budget, release
}
