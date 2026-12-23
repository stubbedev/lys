package wallpaper

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stubbedev/memory-go"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/imagedecode"
	"github.com/stubbedev/lys/desktop/imagedecode/imagedecodetest"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

// photo is a decoder's YCbCr output with detail in every channel.
func photo(w, h int) image.Image {
	img := image.NewYCbCr(image.Rect(0, 0, w, h), image.YCbCrSubsampleRatio420)
	for y := range h {
		for x := range w {
			img.Y[img.YOffset(x, y)] = uint8(x*7 + y*3 + x*y/5)
			ci := img.COffset(x, y)
			img.Cb[ci], img.Cr[ci] = uint8(x*2+y), uint8(255-x-y*2)
		}
	}
	return img
}

func photoFile(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, photo(w, h), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// The pixels on screen are the ones the Go-heap pipeline drew before
// the rasters moved off the heap (render.Resample, then the widget),
// hashed from it, for every fit: downscaled, upscaled at a fractional
// and an integer scale, and shown as decoded.
func TestRasterPixelsMatchTheHeapPipeline(t *testing.T) {
	src := photo(300, 170)
	for _, tc := range []struct {
		box  target
		fit  wallpapermode.FitMode
		want string
	}{
		{target{w: 128, h: 72, scale: 1}, wallpapermode.FitFill, "a2574480a11dfd5b58be80db66d82bf2d955e0b18f8c9569374aa099bb171e69"},
		{target{w: 128, h: 72, scale: 1}, wallpapermode.FitFit, "aee5510f001996a48919da4b1a61878bcf25ec87c70a5db9869a3ac719014dc6"},
		{target{w: 128, h: 72, scale: 1}, wallpapermode.FitCenter, "aee5510f001996a48919da4b1a61878bcf25ec87c70a5db9869a3ac719014dc6"},
		{target{w: 128, h: 72, scale: 1}, wallpapermode.FitStretch, "aa03c09eda71cf79605a29aaf38fe207ae9c7b4281a19de6f0f12de81e61ad48"},
		{target{w: 96, h: 120, scale: 1.5}, wallpapermode.FitFill, "b44a1df67a8d2c5eefc5c23c3dd9a5b7e0efcf8bc191f39a126746aed3ae27c7"},
		{target{w: 96, h: 120, scale: 1.5}, wallpapermode.FitFit, "0e40ccc8b66f40136cab24df3be885d629c7fe3d4c6abb5a7ae5068e37b2a7e5"},
		{target{w: 96, h: 120, scale: 1.5}, wallpapermode.FitCenter, "0e40ccc8b66f40136cab24df3be885d629c7fe3d4c6abb5a7ae5068e37b2a7e5"},
		{target{w: 96, h: 120, scale: 1.5}, wallpapermode.FitStretch, "cc2b5bcf407f093d81531e40b4dfb3d4d96c9d6b3f09406b16b8700ee19796e2"},
		{target{w: 640, h: 360, scale: 2}, wallpapermode.FitFill, "d0566fbe9390a87840cd2e793af0e773ff87d082727b9ca60ff93ca02965bf5f"},
		{target{w: 640, h: 360, scale: 2}, wallpapermode.FitFit, "e0c2ebd9b559b8075b98cdc7342dff633d41b0a4f2674b0348a6376dd1db972e"},
		{target{w: 640, h: 360, scale: 2}, wallpapermode.FitCenter, "904716d7c34418c1004b0f871a130b790f249cbb7c2154f402fb6937d6d43c9f"},
		{target{w: 640, h: 360, scale: 2}, wallpapermode.FitStretch, "d246f14ef685efb962b6614638269199fa80224bce2d40f3fd25277f2b7d51e2"},
		{target{w: 640, h: 360, scale: 1}, wallpapermode.FitFill, "d0566fbe9390a87840cd2e793af0e773ff87d082727b9ca60ff93ca02965bf5f"},
		{target{w: 640, h: 360, scale: 1}, wallpapermode.FitFit, "e0c2ebd9b559b8075b98cdc7342dff633d41b0a4f2674b0348a6376dd1db972e"},
		{target{w: 640, h: 360, scale: 1}, wallpapermode.FitCenter, "e221d1bde70863dcca61f9ce3e91109303f13ebed15a2a15daa819c7dd025d57"},
		{target{w: 640, h: 360, scale: 1}, wallpapermode.FitStretch, "d246f14ef685efb962b6614638269199fa80224bce2d40f3fd25277f2b7d51e2"},
	} {
		var mem memory.Shared
		r, err := rasterize(&mem, src, tc.fit, tc.box)
		if err != nil {
			t.Fatal(err)
		}
		pic := widget.NewImage(r.image)
		pic.SetScale(r.scale)
		v := newView()
		v.show(&shown{pic: pic, size: r.size(), release: func() {}}, TransitionNone)
		data, _ := paintView(v, tc.box.w, tc.box.h)
		if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != tc.want {
			t.Errorf("%v on %+v: the screen changed", tc.fit, tc.box)
		}
		if err := mem.Trim(); err != nil || mem.Stats().Live != 1 {
			t.Errorf("%v on %+v: %d allocations, want the raster alone", tc.fit, tc.box, mem.Stats().Live)
		}
	}
}

// An output whose size is not reported yet shows the whole image, by
// the fit's widget policy, still off the heap.
func TestRasterUnknownOutputKeepsTheSourceSize(t *testing.T) {
	var mem memory.Shared
	r, err := rasterize(&mem, photo(30, 20), wallpapermode.FitFit, target{})
	if err != nil {
		t.Fatal(err)
	}
	if r.size() != image.Pt(30, 20) || r.scale != widget.ImageFit || r.image.ID == 0 || mem.Stats().Live != 1 {
		t.Errorf("raster %v scale %v id %d, %d allocations", r.size(), r.scale, r.image.ID, mem.Stats().Live)
	}
}

// harness runs a shell on fake surfaces: work off the loop waits in a
// queue until run, decodes read JPEG files into the rasters' memory as
// Start's do, turned as their EXIF orientation shows them,
// unless made undecodable, every renderer forget is
// recorded and checked, and once the loop has ended an invoke is
// dropped, as lys-ui drops it.
type harness struct {
	t         *testing.T
	s         *Shell
	dir       string
	decodable map[string]bool
	decodes   map[string]int
	queued    []func()
	// forgotten are the IDs the renderer was told to forget, in order.
	forgotten []render.ImageID
	// closed counts each output's closed layers; onClosed is its
	// compositor-side close.
	refuseLayers bool
	opened       map[string]int
	paint        map[string]func()
	// prepare is each open layer's Prepare; elapse, not nil while the rest
	// timer runs, is its fire, and wakes how often it fired.
	prepare  map[string]func() bool
	elapse   func()
	wakes    int
	closed   map[string]int
	onClosed map[string]func()
	clock    *anim.Clock
	now      *time.Time
	ended    atomic.Bool
}

// newHarness starts a shell on monitors, all showing a.png, with the
// wallpaper transition kind lasting a millisecond.
func newHarness(t *testing.T, kind config.AnimationType, monitors ...string) *harness {
	t.Helper()
	h := &harness{
		t: t, dir: files(t, "a.png", "b.png", "c.png"),
		decodable: map[string]bool{}, decodes: map[string]int{},
		closed: map[string]int{}, onClosed: map[string]func(){}, now: pinnedAnimNow(t),
		opened: map[string]int{}, paint: map[string]func(){}, prepare: map[string]func() bool{},
	}
	h.clock = anim.NewClock(func() time.Time { return *h.now })
	data := photoFile(t, 120, 80)
	for _, n := range []string{"a.png", "b.png", "c.png"} {
		if err := os.WriteFile(h.path(n), data, 0o600); err != nil {
			t.Fatal(err)
		}
		h.decodable[h.path(n)] = true
	}
	cfg := config.Defaults()
	ms := config.AnimationMS(1)
	cfg.Animations.Wallpaper.Enter, cfg.Animations.Wallpaper.EnterDuration = &kind, &ms
	cfg.Wallpaper.Wallpaper = h.path("a.png")
	svc := newSvc(monitors...)
	Bootstrap(svc, cfg.Wallpaper)
	ui := loop{
		newLayer: func(c app.LayerConfig) (func(), error) {
			name := c.Output.Name
			if h.refuseLayers {
				return nil, errors.New("no layer for you")
			}
			h.onClosed[name] = c.OnClosed
			h.opened[name]++
			if c.OnPresented != nil {
				h.t.Errorf("the wallpaper layer of %s waits for a presentation the compositor withholds from a hidden surface", name)
			}
			root := c.Root.(*view)
			h.prepare[name] = c.Prepare
			h.paint[name] = func() { paintView(root, 64, 36) }
			unhost := widget.Host(root, h.clock)
			return func() {
				unhost()
				h.closed[name]++
			}, nil
		},
		invoke: func(fn func()) { fn() },
	}
	h.s = newShell(ui, svc, cfg, rasterDeps{
		decode: func(mem *memory.Shared, path string) (imagedecode.Decoded, error) {
			h.decodes[path]++
			if !h.decodable[path] {
				return imagedecode.Decoded{}, errors.New("no such image")
			}
			return imagedecode.OpenOffHeapOriented(mem, path)
		},
		spawn: func(fn func()) { h.queued = append(h.queued, fn) },
		invoke: func(fn func()) {
			if !h.ended.Load() {
				fn()
			}
		},
		forget: func(id render.ImageID) {
			if id == 0 {
				t.Error("forgot a raster without an ImageID")
			}
			for _, f := range h.forgotten {
				if f == id {
					t.Errorf("forgot raster %d twice", id)
				}
			}
			h.forgotten = append(h.forgotten, id)
		},
		every: func(d time.Duration, fn func()) func() {
			if h.elapse != nil {
				t.Errorf("a timer of %v beside one running, want one at a time", d)
			}
			h.elapse = func() {
				h.wakes++
				fn()
			}
			return func() { h.elapse = nil }
		},
	})
	return h
}

// pinnedNows are the animation instants of each running test, so that
// every harness of a test shares one.
var pinnedNows = map[testing.TB]*time.Time{}

// pinnedAnimNow is the animation instant of t, which the harnesses of t
// advance frame by frame.
func pinnedAnimNow(t testing.TB) *time.Time {
	if now, ok := pinnedNows[t]; ok {
		return now
	}
	now := new(time.Time)
	*now = time.Unix(1_000_000, 0)
	pinnedNows[t] = now
	t.Cleanup(func() { delete(pinnedNows, t) })
	return now
}

func (h *harness) path(name string) string { return filepath.Join(h.dir, name) }

// plug adds an output of w x h device pixels at scale 1.
func (h *harness) plug(name string, w, ht int) *app.Output {
	out := testOutput(name, w, ht)
	h.s.AddOutput(out)
	return out
}

// run does the queued work off the loop until none is left.
func (h *harness) run() {
	for len(h.queued) > 0 {
		fn := h.queued[0]
		h.queued[0] = nil
		h.queued = h.queued[1:]
		fn()
	}
}

// step does the work queued now, leaving what it queues in turn: a
// decode, but not the resamples it starts.
func (h *harness) step() {
	queued := h.queued
	h.queued = nil
	for _, fn := range queued {
		fn()
	}
}

func (h *harness) settle() {
	h.run()
	h.finish()
	h.forgotten = nil
}

// show sets path on every monitor and lets it land.
func (h *harness) show(name string) {
	h.t.Helper()
	if err := h.s.svc.Set("", h.path(name)); err != nil {
		h.t.Fatal(err)
	}
	h.s.reconcile()
	h.run()
}

// frame advances the pinned animation clock by d and draws a frame.
func (h *harness) frame(d time.Duration) {
	*h.now = h.now.Add(d)
	h.clock.Tick(*h.now)
}

// finish plays every running transition to its end.
func (h *harness) finish() { h.frame(time.Hour) }

// transitioning reports whether a transition still runs on any surface.
func (h *harness) transitioning() bool { return h.clock.Active() }

func (h *harness) live() int { return h.s.rasters.mem.Stats().Live }

// current is the raster an output shows.
func (h *harness) current(name string) render.ImageID {
	h.t.Helper()
	surf := h.s.surfaces[name]
	if surf == nil || surf.view.cur == nil {
		h.t.Fatalf("%s shows nothing", name)
	}
	box := outputTarget(surf.out)
	r, ok := h.s.rasters.live[rasterKey{path: surf.path, fit: surf.fit, box: box}]
	if !ok {
		h.t.Fatalf("%s shows no live raster", name)
	}
	return r.image.ID
}

func (h *harness) wantLive(n int, why string) {
	h.t.Helper()
	if got := h.live(); got != n {
		h.t.Fatalf("%s: %d rasters allocated, want %d", why, got, n)
	}
}

func (h *harness) wantForgotten(why string, ids ...render.ImageID) {
	h.t.Helper()
	if fmt.Sprint(h.forgotten) != fmt.Sprint(ids) {
		h.t.Fatalf("%s: forgot %v, want %v", why, h.forgotten, ids)
	}
}

// The outgoing raster lives through its crossfade and is forgotten and
// freed when it ends, not before.
func TestCrossfadeFreesTheOutgoingRasterWhenItEnds(t *testing.T) {
	h := newHarness(t, config.AnimationFade, "DP-1")
	h.plug("DP-1", 64, 36)
	h.settle()
	a := h.current("DP-1")
	h.wantLive(1, "a shown")
	h.show("b.png")
	h.wantLive(2, "mid-crossfade")
	h.wantForgotten("mid-crossfade")
	h.finish()
	h.wantLive(1, "crossfade done")
	h.wantForgotten("crossfade done", a)
}

// Without a transition the replaced raster goes at once.
func TestSwapWithoutTransitionFreesAtOnce(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1")
	h.plug("DP-1", 64, 36)
	h.settle()
	a := h.current("DP-1")
	h.show("b.png")
	h.wantLive(1, "b replaced a")
	h.wantForgotten("b replaced a", a)
	if h.transitioning() {
		t.Error("a swap without a transition started one")
	}
}

// A swap that overtakes a running crossfade drops the image still
// fading out; the one it fades from stays until its own fade ends.
func TestSwapMidCrossfadeFreesTheImageFadingOut(t *testing.T) {
	h := newHarness(t, config.AnimationFade, "DP-1")
	h.plug("DP-1", 64, 36)
	h.settle()
	a := h.current("DP-1")
	h.show("b.png")
	b := h.current("DP-1")
	h.show("c.png")
	h.wantLive(2, "c fading in over b")
	h.wantForgotten("c overtook the a -> b fade", a)
	h.finish()
	h.wantLive(1, "c landed")
	h.wantForgotten("c landed", a, b)
}

// A decode a newer request overtook is released when it lands, never
// shown, and freed.
func TestOvertakenDecodeIsFreed(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1")
	h.plug("DP-1", 64, 36)
	if err := h.s.svc.Set("", h.path("b.png")); err != nil {
		t.Fatal(err)
	}
	h.s.reconcile()
	h.run()
	h.wantLive(1, "only b kept")
	if len(h.forgotten) != 2 {
		t.Fatalf("forgot %v, want the overtaken a and the built-in wallpaper it decoded under", h.forgotten)
	}
	if got := h.current("DP-1"); slices.Contains(h.forgotten, got) {
		t.Error("the overtaken raster is on screen")
	}
}

// Removing an output closes its surface and frees its raster.
func TestOutputRemovalFreesItsRaster(t *testing.T) {
	h := newHarness(t, config.AnimationFade, "DP-1", "DP-2")
	out := h.plug("DP-1", 64, 36)
	h.plug("DP-2", 32, 18)
	h.settle()
	gone := h.current("DP-1")
	h.wantLive(2, "two sizes")
	h.s.RemoveOutput(out)
	h.wantLive(1, "DP-1 removed")
	h.wantForgotten("DP-1 removed", gone)
	if h.closed["DP-1"] != 1 || h.closed["DP-2"] != 0 {
		t.Errorf("closed layers %v, want DP-1's alone", h.closed)
	}
}

// A surface the compositor closes lets go of its raster too, including
// one mid-crossfade.
func TestCompositorCloseFreesTheRasters(t *testing.T) {
	h := newHarness(t, config.AnimationFade, "DP-1")
	h.plug("DP-1", 64, 36)
	h.settle()
	h.show("b.png")
	h.wantLive(2, "mid-crossfade")
	h.onClosed["DP-1"]()
	h.wantLive(0, "closed by the compositor")
	if len(h.forgotten) != 2 || h.transitioning() {
		t.Errorf("forgot %v with a transition left running: %v", h.forgotten, h.transitioning())
	}
}

// Shutdown frees every raster, outgoing ones included, forgetting each
// once.
func TestShutdownFreesEveryRaster(t *testing.T) {
	h := newHarness(t, config.AnimationFade, "DP-1", "DP-2")
	h.plug("DP-1", 64, 36)
	h.plug("DP-2", 32, 18)
	h.settle()
	h.show("b.png")
	h.wantLive(4, "both outputs mid-crossfade")
	h.s.shutdown()
	h.wantLive(0, "shut down")
	if len(h.forgotten) != 4 || len(h.s.surfaces) != 0 || len(h.s.rasters.live) != 0 {
		t.Errorf("forgot %v; %d surfaces, %d rasters left", h.forgotten, len(h.s.surfaces), len(h.s.rasters.live))
	}
}

// A resample that finishes after the loop ended hands a raster to a
// loop that never takes it: shutdown frees it, and it is never
// forgotten, as the renderer never saw it.
func TestShutdownFreesARasterMadeAfterTheLoopEnded(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1")
	h.plug("DP-1", 64, 36)
	h.step()
	if len(h.queued) != 1 {
		t.Fatalf("%d resamples queued, want one", len(h.queued))
	}
	h.ended.Store(true)
	h.run()
	h.wantLive(2, "the built-in wallpaper shown, the raster landed nowhere")
	builtin := h.liveBuiltin("DP-1")
	h.s.shutdown()
	h.wantLive(0, "shut down")
	h.wantForgotten("shut down", builtin)
}

// Shutdown waits for a resample running alongside it and frees what
// it makes, whichever finishes first.
func TestShutdownAwaitsAResampleInFlight(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1")
	h.plug("DP-1", 64, 36)
	h.step()
	h.ended.Store(true)
	resampled := make(chan struct{})
	go func() {
		defer close(resampled)
		h.run()
	}()
	h.s.shutdown()
	<-resampled
	h.wantLive(0, "shut down mid-resample")
}

// A decode spawned but not yet running when shutdown begins does
// nothing: no decode and no raster, and shutdown waits for it.
func TestShutdownStartsNoQueuedWork(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1")
	h.plug("DP-1", 64, 36)
	h.ended.Store(true)
	shut := make(chan struct{})
	go func() {
		defer close(shut)
		h.s.shutdown()
	}()
	waittest.Until(t, h.s.rasters.work.Closed, "the shutdown to close the raster work")
	h.run()
	<-shut
	h.wantLive(0, "shut down before the decode ran")
	if n := h.decodes[h.path("a.png")]; n != 0 {
		t.Errorf("a.png decoded %d times after shutdown", n)
	}
}

// An output removed mid-resample has its raster freed when it lands,
// never shown or forgotten, while the other output keeps its own.
func TestOutputRemovedMidResampleFreesItsRaster(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1", "DP-2")
	gone := h.plug("DP-1", 64, 36)
	h.plug("DP-2", 32, 18)
	h.step()
	h.s.RemoveOutput(gone)
	h.run()
	h.wantLive(1, "DP-1 removed mid-resample")
	if len(h.forgotten) != 3 {
		t.Errorf("forgot %v, want DP-1's unshown raster and both built-in wallpapers", h.forgotten)
	}
	h.current("DP-2")
	h.s.shutdown()
	h.wantLive(0, "shut down")
}

// An output removed mid-resample whose raster lands after the loop
// ended leaves nothing behind at shutdown.
func TestOutputRemovedMidResampleThenShutdownFreesItsRaster(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1", "DP-2")
	gone := h.plug("DP-1", 64, 36)
	h.plug("DP-2", 32, 18)
	h.step()
	h.s.RemoveOutput(gone)
	h.ended.Store(true)
	h.run()
	h.s.shutdown()
	h.wantLive(0, "shut down after DP-1 went mid-resample")
}

// Nothing is freed while a List recorded before the release is open:
// a frame still being played may read it.
func TestRasterOutlivesTheListsThatDrawIt(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1")
	h.plug("DP-1", 64, 36)
	h.settle()
	drawing := render.NewRecorder(1, 1, render.DeviceScale{Num: 1, Denom: 1}).Recording()
	h.show("b.png")
	if len(h.forgotten) != 1 {
		t.Fatalf("forgot %v, want a", h.forgotten)
	}
	h.wantLive(2, "a List from before the swap is open")
	drawing.End()
	h.wantLive(1, "the List ended")
}

// Outputs showing the same file at the same size share one raster,
// decoded once, which lives until its last user ends; a different size
// is its own raster from the same decode.
func TestSharedRasterLivesUntilItsLastUser(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1", "DP-2", "HDMI-1")
	one := h.plug("DP-1", 64, 36)
	two := h.plug("DP-2", 64, 36)
	h.plug("HDMI-1", 32, 18)
	h.settle()
	if h.current("DP-1") != h.current("DP-2") || h.current("DP-1") == h.current("HDMI-1") {
		t.Fatal("the same size does not share, or another size does")
	}
	h.wantLive(2, "one raster per size")
	if n := h.decodes[h.path("a.png")]; n != 1 {
		t.Errorf("a.png decoded %d times, want once for every size", n)
	}
	h.s.RemoveOutput(one)
	h.wantLive(2, "DP-2 still shows the shared raster")
	h.wantForgotten("DP-2 still shows the shared raster")
	shared := h.current("DP-2")
	h.s.RemoveOutput(two)
	h.wantLive(1, "the last user is gone")
	h.wantForgotten("the last user is gone", shared)
}

// A phone photo stored turned shows upright: an output whose size is
// not reported yet shows it at its shown size, portrait, not as stored.
func TestTurnedPhotoShowsUpright(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1")
	if err := os.WriteFile(h.path("b.png"), imagedecodetest.OrientedJPEG(t, photo(120, 80), uint16(exif.RightTop)), 0o600); err != nil {
		t.Fatal(err)
	}
	h.s.AddOutput(testOutput("DP-1", 0, 0))
	h.settle()
	h.show("b.png")
	surf := h.s.surfaces["DP-1"]
	box := outputTarget(surf.out)
	r, ok := h.s.rasters.live[rasterKey{path: h.path("b.png"), fit: surf.fit, box: box}]
	if !ok {
		t.Fatal("the turned photo has no live raster")
	}
	if got := r.size(); got != image.Pt(80, 120) {
		t.Errorf("the 120x80 photo stored turned shows at %v, want 80x120", got)
	}
}

// A later output asking for a live raster gets it without a decode.
func TestLiveRasterIsSharedWithoutADecode(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1", "DP-2")
	h.plug("DP-1", 64, 36)
	h.settle()
	h.plug("DP-2", 64, 36)
	if len(h.queued) != 0 || h.decodes[h.path("a.png")] != 1 {
		t.Fatalf("a live raster was made again: %d decodes", h.decodes[h.path("a.png")])
	}
	if h.current("DP-1") != h.current("DP-2") {
		t.Error("the second output got another raster")
	}
	h.wantLive(1, "shared")
}

// A file that does not decode shows nothing new and leaves no raster
// or waiter behind.
func TestUndecodableFileLeavesNothing(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1")
	h.plug("DP-1", 64, 36)
	h.settle()
	delete(h.decodable, h.path("b.png"))
	h.show("b.png")
	h.wantLive(1, "a kept")
	h.wantForgotten("a kept")
	if len(h.s.rasters.waiting) != 0 || len(h.s.rasters.decoding) != 0 {
		t.Errorf("left %d waiting keys and %d decodes", len(h.s.rasters.waiting), len(h.s.rasters.decoding))
	}
}

// The decoded image lives off the heap while its rasters are made, and
// is freed once the last of them is.
func TestDecodedImageIsFreedOnceEveryRasterIsMade(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1", "DP-2")
	h.plug("DP-1", 64, 36)
	h.plug("DP-2", 32, 18)
	h.wantLive(0, "nothing decoded yet")
	h.step()
	if len(h.queued) != 2 {
		t.Fatalf("%d resamples queued, want one per size", len(h.queued))
	}
	h.wantLive(3, "the decoded image waits for its resamples under both built-in wallpapers")
	fn := h.queued[0]
	h.queued = h.queued[1:]
	fn()
	h.wantLive(3, "one raster replaced its built-in wallpaper, the decoded image still needed")
	h.run()
	h.wantLive(2, "both rasters made, the decoded image and the built-in wallpapers freed")
}

// A decode that finishes after the loop ended lands nowhere: shutdown
// frees the decoded image, and no raster is made from it.
func TestShutdownFreesADecodeTheLoopNeverTook(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1")
	h.plug("DP-1", 64, 36)
	h.ended.Store(true)
	h.step()
	if len(h.queued) != 0 {
		t.Fatalf("%d resamples queued from a decode the loop never took", len(h.queued))
	}
	h.wantLive(2, "the decoded image and the built-in wallpaper landed nowhere")
	h.s.shutdown()
	h.wantLive(0, "shut down")
}

// Resamples that never start because shutdown began still free the
// decoded image they would have read.
func TestShutdownFreesTheDecodedImageOfResamplesNotStarted(t *testing.T) {
	h := newHarness(t, config.AnimationNone, "DP-1", "DP-2")
	h.plug("DP-1", 64, 36)
	h.plug("DP-2", 32, 18)
	h.step()
	h.ended.Store(true)
	shut := make(chan struct{})
	go func() {
		defer close(shut)
		h.s.shutdown()
	}()
	waittest.Until(t, h.s.rasters.work.Closed, "the shutdown to close the raster work")
	h.run()
	<-shut
	h.wantLive(0, "shut down before the resamples ran")
}

// Releasing a raster nobody holds is a bug, not a no-op.
func TestReleaseOfAnUnheldRasterPanics(t *testing.T) {
	rs := newRasters(rasterDeps{})
	defer func() {
		if recover() == nil {
			t.Error("a double release passed")
		}
	}()
	rs.release(&raster{})
}

func testOutput(name string, w, ht int) *app.Output {
	return &app.Output{Name: name, ModeW: w, ModeH: ht, Scale: 1, LogicalW: int32(w), LogicalH: int32(ht)}
}

func (h *harness) useFile(t *testing.T, image string) {
	t.Helper()
	if image == "" {
		return
	}
	h.decodable[image] = true
	h.s.cfg.Wallpaper = image
	if err := h.s.svc.Set("", image); err != nil {
		t.Fatal(err)
	}
}
