package harness

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/soft"
	"github.com/stubbedev/lys/wm/internal/testclient"
)

const readableContrast = 12

func openSwitcher(t *testing.T, start gpuStarter, blur bool) (*Harness, image.Rectangle) {
	t.Helper()
	return openSwitcherOn(t, start, blur, "fine", func(*testclient.Client, *testclient.Window) {})
}

func openSwitcherOn(t *testing.T, start gpuStarter, blur bool, title string, mapped func(*testclient.Client, *testclient.Window)) (*Harness, image.Rectangle) {
	t.Helper()
	h := start(t, func(cfg *compositor.Config) {
		cfg.Switcher.OpenDelay = 0
		cfg.Decor.Blur.Enabled = blur
		withBinds(t, bindSpec{chord: "ALT + Tab", action: "switcher next"})(cfg)
	}, overviewMode)
	c := testclient.Connect(t, h.Socket())
	w := c.Window(title, fineDetail)
	w.AwaitMapped("the window to map")
	mapped(c, w)
	w.Stop()
	c.Sync()
	h.key(evdev.KeyLeftAlt, true)
	h.tap(evdev.KeyTab)
	var preview image.Rectangle
	h.Eventually("the switcher drawn with its preview", func(_ *headless.Backend, comp *compositor.Compositor) bool {
		windows := comp.SwitcherWindows()
		if len(windows) != 1 || comp.SwitcherThumbRedraws() == 0 || comp.SwitcherFrames() == 0 {
			return false
		}
		preview, _ = comp.SwitcherPreview(windows[0])
		return true
	})
	return h, preview
}

func contrast(px *soft.Buffer, r image.Rectangle) int {
	darkest, brightest := byte(0xff), byte(0)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			v := pixel(px, x, y)[1]
			darkest, brightest = min(darkest, v), max(brightest, v)
		}
	}
	return int(brightest) - int(darkest)
}

func panelBeside(preview image.Rectangle) image.Rectangle {
	return image.Rect(preview.Min.X-10, preview.Min.Y+20, preview.Min.X-6, preview.Max.Y-20)
}

func TestTheSwitchersPanelHidesTheDetailBehindIt(t *testing.T) {
	t.Parallel()
	onEachConfiguredRenderer(t, func(t *testing.T, start gpuStarter) {
		brightness := map[bool]byte{}
		for _, blur := range []bool{false, true} {
			h, preview := openSwitcher(t, start, blur)
			frame := h.Rendered(0)
			panel := panelBeside(preview)
			if got := contrast(frame, panel); got > readableContrast {
				t.Errorf("blur %v: what is behind the panel shows with a contrast of %d, over %d", blur, got, readableContrast)
			}
			brightness[blur] = pixel(frame, panel.Min.X, panel.Min.Y)[1]
			outside := image.Rect(100, 20, 140, 60)
			if got := contrast(frame, outside); got < 0x80 {
				t.Errorf("blur %v: the window beside the switcher lost its detail: a contrast of %d", blur, got)
			}
		}
		if brightness[true] <= brightness[false]+readableContrast {
			t.Errorf("the panel over a blur is as solid as without one: %d against %d over a bright window", brightness[true], brightness[false])
		}
	})
}

func TestTheSwitchersPreviewsAreFilteredOnceAndNotEveryFrame(t *testing.T) {
	t.Parallel()
	onEachConfiguredRenderer(t, func(t *testing.T, start gpuStarter) {
		h, preview := openSwitcher(t, start, false)
		besideCursor := preview.Inset(12)
		besideCursor.Max.X = preview.Min.X + preview.Dx()/2 - 12
		if got := thumbRoughness(h.Rendered(0), besideCursor); got > thumbRoughnessBound {
			t.Errorf("the preview has a high-frequency energy of %.2f, over %.2f: aliased", got, thumbRoughnessBound)
		}
		const frames = 5
		var spent render.Counts
		var filtered, redrawn uint64
		h.Do(func(b *headless.Backend, comp *compositor.Compositor) error {
			before, pixels, redraws := b.Renderer().Counts(), comp.FilteredPixels(), comp.SwitcherThumbRedraws()
			for range frames {
				if err := comp.Frame(b.Outputs()[0]); err != nil {
					return err
				}
			}
			after := b.Renderer().Counts()
			spent = render.Counts{Passes: after.Passes - before.Passes, Uploads: after.Uploads - before.Uploads}
			filtered, redrawn = comp.FilteredPixels()-pixels, comp.SwitcherThumbRedraws()-redraws
			return nil
		})
		if filtered != 0 || redrawn != 0 || spent.Uploads != 0 || spent.Passes > frames {
			t.Errorf("%d frames of a resting switcher cost %+v, %d filtered pixels and %d preview redraws, want one pass a frame at most", frames, spent, filtered, redrawn)
		}
	})
}

func TestTheSwitchersLabelIsCentredInItsPill(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, title string
		icon        func(*testclient.Client, *testclient.Window)
	}{
		{"no icon", "foot", func(*testclient.Client, *testclient.Window) {}},
		{"an icon that no theme has", "foot", func(c *testclient.Client, w *testclient.Window) {
			setIcon(t, c, iconManager(t, c), w, "no-theme-has-this")
		}},
		{"an icon", "a longer title", func(c *testclient.Client, w *testclient.Window) {
			setIcon(t, c, iconManager(t, c), w, "", 32)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			onEachConfiguredRenderer(t, func(t *testing.T, start gpuStarter) {
				h, preview := openSwitcherOn(t, start, false, tt.title, tt.icon)
				h.Eventually("the label", func(_ *headless.Backend, comp *compositor.Compositor) bool { return !comp.LabelsPending() })
				frame := h.Rendered(0)
				center := (preview.Min.X + preview.Max.X) / 2
				left, right := labelInk(t, frame, center, preview.Max.Y+17)
				if off := (left+right)/2 - center; off < -2 || off > 2 {
					t.Errorf("the label is drawn from %d to %d, %d px beside the middle of its pill at %d", left, right, off, center)
				}
			})
		})
	}
}

// labelInk is the first and the last column that differ from the ground of the
// pill whose middle is at center and mid.
func labelInk(t *testing.T, px *soft.Buffer, center, mid int) (left, right int) {
	t.Helper()
	const halfPill, halfText = 80, 5
	ground := pixel(px, center, mid-9)
	left, right = -1, -1
	for x := center - halfPill; x < center+halfPill; x++ {
		if pixel(px, x, mid-9) != ground || pixel(px, x, mid+9) != ground {
			continue
		}
		for y := mid - halfText; y <= mid+halfText; y++ {
			if pixel(px, x, y) != ground {
				if left < 0 {
					left = x
				}
				right = x
				break
			}
		}
	}
	if left < 0 {
		t.Fatal("no label is drawn")
	}
	return left, right
}
