package harness

import (
	"fmt"
	"image"
	"slices"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/udmabuf"
	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/render/soft"
	"github.com/stubbedev/lys/wm/internal/render/vulkan"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/testenv"
)

const heldPasses = 8

func TestAWidgetFirstOpenedWhileItsBlurPipelinesAreStillBuildingShowsNoBlackFrame(t *testing.T) {
	if raceEnabled {
		t.Skip("the pipelines a worker builds are the Vulkan renderer's")
	}
	h := StartVulkan(t, blurredDropdowns, desktop)
	c := testclient.Connect(t, h.Socket())
	w := wallpaper(c)
	w.AwaitMapped("the wallpaper to map")
	d := startDropdown(t, h, 120)
	h.Eventually("the compositor to owe no frame", quiet)
	before := h.shown()
	var release func()
	var skipped uint64
	h.Do(func(b *headless.Backend, c *compositor.Compositor) error {
		r, ok := b.Renderer().(*vulkan.Renderer)
		if !ok {
			return fmt.Errorf("the harness renderer is a %T, not Vulkan", b.Renderer())
		}
		release = r.HoldPipelineBuilds()
		skipped = r.Counts().Incomplete
		return c.BuildOffThread()
	})
	defer release()
	h.recordShown(true)
	h.click(0, float64(d.open.X), float64(d.open.Y), evdev.BTNLeft)
	d.await(t, "demo: dropdown revealed", 0)
	h.Eventually(fmt.Sprintf("%d passes to skip a draw whose pipeline is held", heldPasses), func(b *headless.Backend, _ *compositor.Compositor) bool {
		return b.Renderer().Counts().Incomplete >= skipped+heldPasses
	})
	held := h.takeShown()
	d.assertShown(t, before, held)
	release()
	h.Eventually("the compositor to owe no frame", quiet)
	complete := h.shown()
	if box, n := darkened(held[len(held)-1].Image, complete, before, d.cursors()); n > 0 {
		t.Errorf("the open dropdown's last frame while its pipelines were held has %d pixels in %v over the wallpaper at under half the brightness the complete frame shows there", n, box)
	}
	h.click(0, float64(d.away.X), float64(d.away.Y), evdev.BTNLeft)
	d.await(t, "demo: dropdown closed", 0)
	h.Eventually("the compositor to owe no frame", quiet)
	d.assertShown(t, before, h.takeShown())
}

func darkened(held, complete, closed *soft.Buffer, skip []image.Rectangle) (image.Rectangle, int) {
	var box image.Rectangle
	n := 0
	for y := range complete.H {
		for x := range complete.W {
			p := image.Pt(x, y)
			want, got, under := pixel(complete, x, y), pixel(held, x, y), pixel(closed, x, y)
			if want == under || !saturated(under) || slices.ContainsFunc(skip, p.In) || 2*int(slices.Max(got[:])) >= int(slices.Max(want[:])) {
				continue
			}
			n++
			box = box.Union(image.Rectangle{Min: p, Max: p.Add(image.Pt(1, 1))})
		}
	}
	return box, n
}

func saturated(p [3]byte) bool {
	return p != [3]byte{} && !slices.ContainsFunc(p[:], func(c byte) bool { return c != 0 && c != 0xff })
}

func startVulkanBuildingOffThread(t *testing.T, open func(*loop.Loop, func(error)) (*headless.Backend, error), configure func(*compositor.Config), modes ...backend.Mode) (*Harness, func()) {
	t.Helper()
	vulkanTurn.hold(t)
	testenv.Vulkan(t)
	var release func()
	h := start(t, setup{open: open, configure: configure, traced: true, beforeRun: func(b *headless.Backend, c *compositor.Compositor) error {
		r, ok := b.Renderer().(*vulkan.Renderer)
		if !ok {
			return fmt.Errorf("the harness renderer is a %T, not Vulkan", b.Renderer())
		}
		release = r.HoldPipelineBuilds()
		for _, o := range b.Outputs() {
			o.RecordShown(true)
		}
		return c.BuildOffThread()
	}}, modes...)
	t.Cleanup(release)
	return h, release
}

func TestFramesDrawnBeforeTheStartupPipelinesAreBuiltShowOnlyDrawnContent(t *testing.T) {
	if raceEnabled {
		t.Skip("the pipelines a worker builds are the Vulkan renderer's")
	}
	h, release := startVulkanBuildingOffThread(t, vulkanBackend, func(*compositor.Config) {}, small)
	h.Eventually(fmt.Sprintf("%d passes to skip a draw whose pipeline is held", heldPasses), func(b *headless.Backend, _ *compositor.Compositor) bool {
		return b.Renderer().Counts().Incomplete >= heldPasses
	})
	held := h.takeShown()
	release()
	h.Eventually("the compositor to owe no frame", quiet)
	complete := h.shown()
	background := [3]byte{compositor.Background.R(), compositor.Background.G(), compositor.Background.B()}
	cursor, _ := notColor(complete, image.Rectangle{Max: small.Size}, background, nil)
	if cursor.Dx() > cursorReach || cursor.Dy() > cursorReach {
		t.Fatalf("the complete frame shows %v not the background, more than the cursor covers", cursor)
	}
	for i, f := range held {
		if box, n := notColor(f.Image, image.Rectangle{Max: small.Size}, background, []image.Rectangle{cursor}); n > 0 {
			t.Errorf("frame %d of %d shown while the startup pipelines were held has %d pixels in %v the compositor never drew", i+1, len(held), n, box)
		}
	}
}

func TestAnInheritedFrameStaysWhileTheStartupPipelinesOfTheClientCoveringItAreHeld(t *testing.T) {
	if raceEnabled {
		t.Skip("the pipelines a worker builds are the Vulkan renderer's")
	}
	probe, err := udmabuf.New(4096)
	if err != nil {
		t.Skipf("the headless backend makes the inherited frame a udmabuf: %v", err)
	}
	if err := probe.Close(); err != nil {
		t.Fatal(err)
	}
	d := time.Hour
	off, on := false, true
	table, errs := anim.Resolve(anim.FullMotion, map[anim.Event]anim.Setting{anim.Global: {Enabled: &off}, anim.FadeIn: {Enabled: &on, Shape: anim.Linear, Duration: &d}})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	h, release := startVulkanBuildingOffThread(t, inheritedVulkanBackend, func(cfg *compositor.Config) { cfg.Animations = table }, small)
	c := testclient.Connect(t, h.Socket())
	w := c.Window("greeter", quadrants)
	w.AwaitMapped("the window to map")
	var incomplete uint64
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		incomplete = b.Renderer().Counts().Incomplete
		return nil
	})
	h.Eventually(fmt.Sprintf("%d passes over the covering client to skip a draw whose pipeline is held", heldPasses), func(b *headless.Backend, _ *compositor.Compositor) bool {
		_ = b.Outputs()[0].ScheduleFrame()
		return b.Renderer().Counts().Incomplete >= incomplete+heldPasses
	})
	if presents, inherited := takeover(h); presents != 0 || !inherited {
		t.Fatalf("lys-wm presented %d frames over the inherited one while the pipelines drawing its client were held (still inherited: %v)", presents, inherited)
	}
	release()
	h.Eventually("the frame that replaces the inherited one", func(b *headless.Backend, _ *compositor.Compositor) bool {
		return b.Outputs()[0].Takeover() != nil
	})
	var first [3]byte
	h.Do(func(b *headless.Backend, _ *compositor.Compositor) error {
		first = pixel(b.Outputs()[0].Takeover(), 1, 1)
		return nil
	})
	if inherited := [3]byte{headless.InheritedColor.R, headless.InheritedColor.G, headless.InheritedColor.B}; !near(first, inherited) {
		t.Fatalf("the first frame over the inherited one shows %v at (1, 1), not the inherited %v its fade starts from", first, inherited)
	}
}
