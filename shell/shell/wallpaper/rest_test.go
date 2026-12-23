package wallpaper

import (
	"bytes"
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/rastercache"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/desktop/styling/material"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/testbuild"
)

// idle lets time pass with no frame drawn.
func (h *harness) idle() {
	h.t.Helper()
	if h.elapse != nil {
		h.elapse()
	}
	if h.elapse != nil {
		h.t.Fatal("the rest timer wakes an idle shell again")
	}
}

// atRest is a login on DP-1 whose wallpaper is cached and has come to
// rest, and the pixels it showed.
func atRest(t *testing.T, dir string) (*harness, []byte) {
	t.Helper()
	h := loginWith(t, dir, "")
	h.wantLive(1, "the wallpaper just shown")
	want := bytes.Clone(h.livePixels())
	h.idle()
	h.wantLive(0, "at rest")
	return h, want
}

func (h *harness) wantBack(want []byte) {
	h.t.Helper()
	if h.prepare["DP-1"]() {
		h.t.Fatal("a frame was let draw a wallpaper at rest")
	}
	h.run()
	if !h.prepare["DP-1"]() {
		h.t.Fatal("the wallpaper was not read back")
	}
	h.wantLive(1, "read back")
	if !bytes.Equal(h.livePixels(), want) {
		h.t.Error("the wallpaper came back different")
	}
}

// cutShort truncates the one cached raster in place, as no cache does.
func cutShort(t *testing.T, dir string) {
	t.Helper()
	if err := os.Truncate(cacheFile(t, dir), 100); err != nil {
		t.Fatal(err)
	}
}

func TestAWallpaperNoFrameDrawsHoldsNoPixels(t *testing.T) {
	h, want := atRest(t, t.TempDir())
	id := h.current("DP-1")
	decodes := h.decodes[h.path("a.png")]
	h.forgotten = nil
	for range 2 {
		h.wantBack(want)
		h.idle()
		h.wantLive(0, "at rest again")
	}
	if h.current("DP-1") != id {
		t.Error("the wallpaper came back as another image: the GPU uploads it beside its own texture")
	}
	h.wantForgotten("the wallpaper is still shown")
	if n := h.decodes[h.path("a.png")]; n != decodes {
		t.Errorf("reading it back decoded the file %d times", n-decodes)
	}
}

func TestACachedWallpaperRestsToo(t *testing.T) {
	dir := t.TempDir()
	first := loginWith(t, dir, "")
	source := first.path("a.png")
	first.s.shutdown()
	second := loginWith(t, dir, source)
	want := bytes.Clone(second.livePixels())
	second.idle()
	second.wantLive(0, "at rest")
	second.wantBack(want)
	if n := second.decodes[source]; n != 0 {
		t.Errorf("decoded %d times, want 0", n)
	}
}

func TestAWallpaperIsReadBackInOneRead(t *testing.T) {
	h, _ := atRest(t, t.TempDir())
	reads := testbuild.ReadCalls(t, func() {
		h.prepare["DP-1"]()
		h.prepare["DP-1"]()
		h.run()
	})
	if reads != 1 {
		t.Errorf("%d read calls for one wallpaper brought back, want 1", reads)
	}
	h.wantLive(1, "read back")
}

func TestAFrameCostsAnIdleShellOneWake(t *testing.T) {
	h := loginWith(t, t.TempDir(), "")
	for range 4 {
		if !h.prepare["DP-1"]() {
			t.Fatal("the pixels went between two frames")
		}
	}
	h.wakes = 0
	h.idle()
	h.idle()
	if h.wakes != 1 {
		t.Errorf("the shell woke %d times after its last frame, want 1", h.wakes)
	}
}

func TestAReloadThatChangesNothingLeavesTheWallpaperAtRest(t *testing.T) {
	h, _ := atRest(t, t.TempDir())
	cfg := config.Defaults()
	cfg.Wallpaper, cfg.Animations = h.s.cfg, h.s.anims
	h.wakes = 0
	h.s.SetConfig(cfg)
	h.s.reconcile()
	if len(h.queued) != 0 || h.elapse != nil {
		t.Errorf("%d jobs queued, rest timer running %v; want neither", len(h.queued), h.elapse != nil)
	}
	h.wantLive(0, "still at rest")
}

func TestOutputsWaitForTheirOwnWallpaperOnly(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1", "DP-2")
	h.s.rasters.d.cache = rastercache.New(t.TempDir())
	h.plug("DP-1", 64, 36)
	h.plug("DP-2", 32, 18)
	h.run()
	h.idle()
	h.wantLive(0, "at rest")
	h.prepare["DP-1"]()
	h.prepare["DP-2"]()
	if len(h.queued) != 2 {
		t.Fatalf("%d reads queued, want one for each size", len(h.queued))
	}
	h.queued[1]()
	h.queued = h.queued[:1]
	if h.prepare["DP-1"]() || !h.prepare["DP-2"]() {
		t.Error("an output that has its wallpaper waits for another's")
	}
}

func TestAWallpaperNothingElseHoldsDoesNotRest(t *testing.T) {
	logtest.Capture(t)
	for name, h := range map[string]*harness{
		"no cache":         newHarness(t, config.AnimationNone, "DP-1"),
		"unwritable cache": cachedHarness(t, filepath.Join(t.TempDir(), "missing")),
	} {
		h.plug("DP-1", 64, 36)
		h.run()
		h.wakes = 0
		h.idle()
		h.wantLive(1, name)
		if h.wakes != 0 {
			t.Errorf("%s: %d wakes for rasters that cannot rest", name, h.wakes)
		}
		if !h.prepare["DP-1"]() {
			t.Errorf("%s: a frame waits for pixels that are there", name)
		}
	}
}

func TestAWallpaperAtRestOutlivesItsCacheFile(t *testing.T) {
	dir := t.TempDir()
	h, want := atRest(t, dir)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	h.wantBack(want)
}

func TestAWallpaperCutShortAtRestIsDecodedAgain(t *testing.T) {
	dir := t.TempDir()
	h, want := atRest(t, dir)
	source := h.path("a.png")
	before := h.decodes[source]
	cutShort(t, dir)
	logs := logtest.Capture(t)
	h.wantBack(want)
	if n := h.decodes[source] - before; n != 1 {
		t.Errorf("decoded %d times, want 1", n)
	}
	if !strings.Contains(logs.String(), "decoding "+source+" again") {
		t.Errorf("logged %q", logs.String())
	}

	h.idle()
	h.wantLive(0, "at rest on the file written again")
	h.wantBack(want)
	if n := h.decodes[source] - before; n != 1 {
		t.Errorf("decoded %d times once written again, want 1", n)
	}
}

func TestAWallpaperThatCannotBeReadBackTurnsBuiltin(t *testing.T) {
	for name, spoil := range map[string]func(h *harness){
		"its file is gone": func(h *harness) { h.decodable[h.path("a.png")] = false },
		"its file has another size": func(h *harness) {
			if err := os.WriteFile(h.path("a.png"), photoFile(h.t, 40, 90), 0o600); err != nil {
				h.t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			h := cachedHarness(t, dir)
			setFit(h.s.svc, "", wallpapermode.FitFit)
			h.plug("DP-1", 64, 36)
			h.run()
			h.idle()
			h.wantLive(0, "at rest")
			size := h.liveRaster().size()
			cutShort(t, dir)
			spoil(h)
			logs := logtest.Capture(t)
			builtin := image.NewRGBA(image.Rectangle{Max: size})
			paintBuiltin(builtin)
			h.wantBack(builtin.Pix)
			if !strings.Contains(logs.String(), "showing the built-in wallpaper for "+h.path("a.png")) {
				t.Errorf("logged %q", logs.String())
			}
			h.idle()
			h.wantLive(1, "the built-in wallpaper no file holds")
		})
	}
}

type unreadable struct{}

func (unreadable) Read(*memory.Shared) (*image.RGBA, memory.Slice[byte], error) {
	return nil, memory.Slice[byte]{}, errors.New("no such raster")
}

func (unreadable) Close() error { return nil }

func TestAWallpaperNoMemoryHoldsIsTriedAgainLater(t *testing.T) {
	h, want := atRest(t, t.TempDir())
	r := h.liveRaster()
	kept, size := r.again, r.image.Rect
	source := h.path("a.png")
	h.decodable[source] = false
	r.again, r.image.Rect = unreadable{}, image.Rect(0, 0, 1<<40, 1<<40)
	logs := logtest.Capture(t)
	decodes := h.decodes[source]
	for range 3 {
		if h.prepare["DP-1"]() {
			t.Fatal("a frame was let draw a wallpaper that is not there")
		}
		h.run()
	}
	if n := h.decodes[source] - decodes; n != 1 || h.elapse == nil {
		t.Fatalf("%d tries, retry timer running %v; want one and a pause", n, h.elapse != nil)
	}
	if !strings.Contains(logs.String(), "cannot be made again yet") {
		t.Errorf("logged %q", logs.String())
	}

	r.again, r.image.Rect = kept, size
	h.elapse()
	h.wantBack(want)
	h.s.shutdown()
	h.wantLive(0, "shut down")
}

func TestACrossfadeWaitsForTheWallpaperItLeaves(t *testing.T) {
	h := newHarness(t, config.AnimationFade, "DP-1")
	h.s.rasters.d.cache = rastercache.New(t.TempDir())
	h.plug("DP-1", 64, 36)
	h.settle()
	h.idle()
	h.wantLive(0, "at rest")
	h.show("b.png")
	if h.prepare["DP-1"]() {
		t.Fatal("a crossfade was drawn without the wallpaper it leaves")
	}
	h.run()
	if !h.prepare["DP-1"]() {
		t.Fatal("the crossfade never starts")
	}
	h.wantLive(2, "mid-crossfade")
	h.finish()
	h.wantLive(1, "crossfade done")
}

func TestAWallpaperAtRestIsSampledFromItsPixels(t *testing.T) {
	h := loginWith(t, t.TempDir(), "")
	want, err := h.s.sample(context.Background(), "DP-1")
	if err != nil {
		t.Fatal(err)
	}
	h.idle()
	h.wantLive(0, "at rest")
	var got []material.ARGB
	h.s.sampleOnLoop("DP-1", func(pixels []material.ARGB, err error) {
		if err != nil {
			t.Error(err)
		}
		got = pixels
	})
	if got != nil {
		t.Fatal("sampled a wallpaper at rest")
	}
	h.run()
	if !slices.Equal(got, want) {
		t.Errorf("%d samples once read back differ from the %d before", len(got), len(want))
	}
}

// countedReader counts how often a kept raster is closed.
type countedReader struct {
	rastercache.Reader
	closed *int
}

func (c countedReader) Read(mem *memory.Shared) (*image.RGBA, memory.Slice[byte], error) {
	return c.Reader.Read(mem)
}

func (c countedReader) Close() error {
	*c.closed++
	return c.Reader.Close()
}

func TestAWallpaperLetGoClosesWhatItRestsOn(t *testing.T) {
	for name, letGo := range map[string]func(h *harness){
		"replaced":     func(h *harness) { h.show("b.png") },
		"output gone":  func(h *harness) { h.s.RemoveOutput(h.s.outputs["DP-1"]) },
		"shut down":    func(h *harness) { h.s.shutdown() },
		"reading back": func(h *harness) { h.prepare["DP-1"](); h.s.RemoveOutput(h.s.outputs["DP-1"]); h.run() },
		"shut down reading back": func(h *harness) {
			h.prepare["DP-1"]()
			h.ended.Store(true)
			go h.run()
			h.s.shutdown()
		},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := atRest(t, t.TempDir())
			r, closed := h.liveRaster(), 0
			r.again = countedReader{Reader: r.again, closed: &closed}
			letGo(h)
			if closed != 1 {
				t.Errorf("closed %d times, want once", closed)
			}
			if !r.atRest() && name != "reading back" {
				t.Error("the raster let go still holds pixels")
			}
		})
	}
}

func TestShutdownStopsTheRestTimer(t *testing.T) {
	h := loginWith(t, t.TempDir(), "")
	if h.elapse == nil {
		t.Fatal("no rest timer after a frame")
	}
	h.s.shutdown()
	if h.elapse != nil {
		t.Error("the rest timer outlived the shell")
	}
}
