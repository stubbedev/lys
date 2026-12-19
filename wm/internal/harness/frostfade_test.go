package harness

import (
	"errors"
	"image"
	"math"
	"regexp"
	"testing"
	"time"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/compositor"
	cwlr "github.com/stubbedev/lys/wm/internal/protocol/client/wlrlayershell"
	"github.com/stubbedev/lys/wm/internal/render/soft"
	"github.com/stubbedev/lys/wm/internal/testclient"
	"github.com/stubbedev/lys/wm/internal/wm"
)

const (
	frostFadeSteps = 10
	frostFadeSlack = 0.06
	frostNamespace = "frost"
)

var frostCentre = image.Pt(100, 60)

func frostFadeTable(t *testing.T, d time.Duration, fading ...anim.Event) anim.Table {
	t.Helper()
	fade := anim.Style{Kind: anim.FadeStyle}
	settings := map[anim.Event]anim.Setting{anim.Global: {Shape: anim.Linear, Duration: &d}}
	for _, e := range fading {
		settings[e] = anim.Setting{Style: &fade}
	}
	table, errs := anim.Resolve(anim.FullMotion, settings)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	return table
}

func frostedGlass(t *testing.T, start gpuStarter, table anim.Table, blur bool, configure func(*compositor.Config)) (*Harness, *testclient.Client) {
	t.Helper()
	h := start(t, func(cfg *compositor.Config) {
		cfg.Animations = table
		cfg.Decor.Blur = compositor.Blur{Enabled: blur, Size: 4, Passes: 2}
		configure(cfg)
	}, small)
	c := testclient.Connect(t, h.Socket())
	bg := c.Window("background", fineChecker)
	bg.Stop()
	bg.AwaitMapped("the background to map")
	settle(t, h)
	return h, c
}

type fadeFrames struct {
	shots   []*soft.Buffer
	blurs   []uint64
	jellies []uint64
}

func (h *Harness) playFade(from, d time.Duration) fadeFrames {
	h.t.Helper()
	var f fadeFrames
	for i := range frostFadeSteps + 2 {
		h.AdvanceTo(from + time.Duration(i)*d/frostFadeSteps)
		f.shots = append(f.shots, h.Snapshot(0))
		h.Do(func(_ *headless.Backend, c *compositor.Compositor) error {
			f.blurs, f.jellies = append(f.blurs, c.BlurRedraws()), append(f.jellies, c.JellyRedraws())
			return nil
		})
	}
	return f
}

func (f fadeFrames) shares(at image.Point, frosted, sharp byte) []float64 {
	out := make([]float64, len(f.shots))
	for i, s := range f.shots {
		out[i] = (float64(pixel(s, at.X, at.Y)[0]) - float64(sharp)) / (float64(frosted) - float64(sharp))
	}
	return out
}

func frostShowing(t *testing.T, shot *soft.Buffer, sharp byte) byte {
	t.Helper()
	v := pixel(shot, frostCentre.X, frostCentre.Y)[0]
	if v < 0x40 || v > 0xc0 || math.Abs(float64(v)-float64(sharp)) < 0x30 {
		t.Fatalf("the frost at %v shows %#x over a sharp %#x: not frosted", frostCentre, v, sharp)
	}
	return v
}

func sharpAtCentre(t *testing.T, shot *soft.Buffer) byte {
	t.Helper()
	v := pixel(shot, frostCentre.X, frostCentre.Y)[0]
	if v > 0x08 && v < 0xf7 {
		t.Fatalf("the backdrop at %v shows %#x: not the sharp checker", frostCentre, v)
	}
	return v
}

func followsFade(t *testing.T, what string, shares []float64, want func(i int) float64, d time.Duration) {
	t.Helper()
	slack := frameSlack(small, d) + frostFadeSlack
	for i, s := range shares {
		if w := want(i); math.Abs(s-w) > slack {
			t.Errorf("%s: step %d shows %.2f of the frost, want %.2f: %.2f", what, i, s, w, shares)
		}
	}
}

func outStep(i int) float64 {
	return max(1-float64(i)/frostFadeSteps, 0)
}

func inStep(i int) float64 {
	return min(float64(i)/frostFadeSteps, 1)
}

func noBlurRedraws(t *testing.T, what string, f fadeFrames) {
	t.Helper()
	if n := f.blurs[len(f.blurs)-1] - f.blurs[0]; n != 0 {
		t.Errorf("%s filtered its blur %d times again: the frost it showed before should carry it", what, n)
	}
}

func TestTheFrostFollowsAClosingWindowsFade(t *testing.T) {
	t.Parallel()
	onEachConfiguredRenderer(t, func(t *testing.T, start gpuStarter) {
		d := time.Second
		h, c := frostedGlass(t, start, frostFadeTable(t, d), true, ruled(clearWindowRule("glass")))
		glass := c.Window("glass", testclient.Fill(0, 0, 0))
		glass.Stop()
		glass.AwaitMapped("the glass to map")
		h.Eventually("the glass frosted", frostedAt(frostCentre.X, frostCentre.Y))
		settle(t, h)
		h.Hold()
		h.Advance(time.Minute)
		open := h.Snapshot(0)
		closing := h.Now()
		if err := errors.Join(glass.Destroy(), c.Display.Roundtrip()); err != nil {
			t.Fatal(err)
		}
		f := h.playFade(closing, d)
		sharp := sharpAtCentre(t, f.shots[len(f.shots)-1])
		frosted := frostShowing(t, open, sharp)
		followsFade(t, "a closing window", f.shares(frostCentre, frosted, sharp), outStep, d)
		noBlurRedraws(t, "a closing window", f)
	})
}

func TestTheFrostFollowsAnOpeningWindowsFade(t *testing.T) {
	t.Parallel()
	onEachConfiguredRenderer(t, func(t *testing.T, start gpuStarter) {
		d := time.Second
		h, c := frostedGlass(t, start, frostFadeTable(t, d), true, ruled(clearWindowRule("glass")))
		sharp := sharpAtCentre(t, h.Snapshot(0))
		opened := h.Hold()
		glass := c.Window("glass", testclient.Fill(0, 0, 0))
		glass.Stop()
		glass.AwaitMapped("the glass to map")
		f := h.playFade(opened, d)
		frosted := frostShowing(t, f.shots[len(f.shots)-1], sharp)
		followsFade(t, "an opening window", f.shares(frostCentre, frosted, sharp), inStep, d)
	})
}

func TestTheFrostFollowsAMinimizingWindowsFade(t *testing.T) {
	t.Parallel()
	onEachConfiguredRenderer(t, func(t *testing.T, start gpuStarter) {
		d := time.Second
		h, c := frostedGlass(t, start, frostFadeTable(t, d, anim.WindowsMinimize), true, ruled(clearWindowRule("glass")))
		glass := c.Window("glass", testclient.Fill(0, 0, 0))
		glass.Stop()
		glass.AwaitMapped("the glass to map")
		h.Eventually("the glass frosted", frostedAt(frostCentre.X, frostCentre.Y))
		settle(t, h)
		h.Hold()
		h.Advance(time.Minute)
		open := h.Snapshot(0)
		minimizing := h.Now()
		h.dispatch("minimize")
		f := h.playFade(minimizing, d)
		sharp := sharpAtCentre(t, f.shots[len(f.shots)-1])
		frosted := frostShowing(t, open, sharp)
		followsFade(t, "a minimizing window", f.shares(frostCentre, frosted, sharp), outStep, d)
		noBlurRedraws(t, "a minimizing window", f)
		if n := f.jellies[len(f.jellies)-1] - f.jellies[0]; n > 1 {
			t.Errorf("a minimizing window drew its frost and snapshot %d times; once carries the whole genie", n)
		}
	})
}

func TestAGenieLeavesWithItsFrost(t *testing.T) {
	t.Parallel()
	onEachConfiguredRenderer(t, func(t *testing.T, start gpuStarter) {
		d := time.Second
		h, c := frostedGlass(t, start, frostFadeTable(t, d), true, ruled(clearWindowRule("glass")))
		glass := c.Window("glass", testclient.Fill(0, 0, 0))
		glass.Stop()
		glass.AwaitMapped("the glass to map")
		h.Eventually("the glass frosted", frostedAt(frostCentre.X, frostCentre.Y))
		settle(t, h)
		h.Hold()
		h.Advance(time.Minute)
		open := h.Snapshot(0)
		h.dispatch("minimize")
		h.frameNow()
		if d := maxDifference(open, h.Snapshot(0), image.Rectangle{Min: frostCentre, Max: frostCentre.Add(image.Pt(1, 1))}); d > 0x10 {
			t.Errorf("the genie's first frame differs by %#x from the frosted window it replaced", d)
		}
	})
}

func frostLayerRule(opacity float32) wm.LayerRule {
	on, rounding, threshold := true, 8, float32(0.5)
	return wm.LayerRule{Namespace: regexp.MustCompile("^" + frostNamespace + "$"), Blur: &on, Opacity: &opacity, Rounding: &rounding, BlurAlpha: &threshold}
}

func TestTheFrostFollowsAClosingLayerSurfacesFade(t *testing.T) {
	t.Parallel()
	onEachConfiguredRenderer(t, func(t *testing.T, start gpuStarter) {
		d := time.Second
		h, c := frostedGlass(t, start, frostFadeTable(t, d, anim.LayersOut), false, func(cfg *compositor.Config) {
			cfg.LayerRules = []wm.LayerRule{frostLayerRule(0)}
		})
		layer := c.Layer(testclient.LayerSpec{Layer: cwlr.ZwlrLayerShellV1LayerTop, Size: glassRect.Size(), Namespace: frostNamespace}, testclient.Fill(0, 0, 0))
		layer.Stop()
		layer.AwaitMapped("the frosted layer surface to map")
		h.Eventually("the layer surface frosted", frostedAt(frostCentre.X, frostCentre.Y))
		settle(t, h)
		h.Hold()
		h.Advance(time.Minute)
		open := h.Snapshot(0)
		closing := h.Now()
		if err := errors.Join(layer.Destroy(), c.Display.Roundtrip()); err != nil {
			t.Fatal(err)
		}
		f := h.playFade(closing, d)
		if d := maxDifference(open, f.shots[0], glassRect); d > 3 {
			t.Errorf("the closing layer surface's first frame differs by %d from the surface it replaced: its frost lost its rounding or its strength", d)
		}
		sharp := sharpAtCentre(t, f.shots[len(f.shots)-1])
		frosted := frostShowing(t, open, sharp)
		followsFade(t, "a closing layer surface", f.shares(frostCentre, frosted, sharp), outStep, d)
		noBlurRedraws(t, "a closing layer surface", f)
	})
}

func TestNoFrostShowsThroughAFadeWithoutBlur(t *testing.T) {
	t.Parallel()
	opaque := wm.Rule{Match: wm.Match{Title: regexp.MustCompile("^glass$")}, Mode: wm.RuleFloat, Size: wm.Px(glassRect.Dx(), glassRect.Dy())}
	onEachConfiguredRenderer(t, func(t *testing.T, start gpuStarter) {
		for _, tc := range []struct {
			name  string
			blur  bool
			rule  wm.Rule
			alpha func(i int) float64
		}{
			{name: "opaque", blur: true, rule: opaque, alpha: outStep},
			{name: "unblurred", blur: false, rule: clearWindowRule("glass"), alpha: func(int) float64 { return 0 }},
		} {
			t.Run(tc.name, func(t *testing.T) {
				d := time.Second
				h, c := frostedGlass(t, start, frostFadeTable(t, d), tc.blur, ruled(tc.rule))
				glass := c.Window("glass", testclient.Fill(0, 0, 0))
				glass.Stop()
				glass.AwaitMapped("the glass to map")
				settle(t, h)
				h.Hold()
				h.Advance(time.Minute)
				before := filteredPixels(h)
				closing := h.Now()
				if err := errors.Join(glass.Destroy(), c.Display.Roundtrip()); err != nil {
					t.Fatal(err)
				}
				f := h.playFade(closing, d)
				sharp := sharpAtCentre(t, f.shots[len(f.shots)-1])
				backdrop, black := [3]byte{sharp, sharp, sharp}, [3]byte{}
				for i, shot := range f.shots {
					if got := pixel(shot, frostCentre.X, frostCentre.Y); !nearProgress(got, black, backdrop, tc.alpha(i), frameSlack(small, d)) {
						t.Errorf("step %d shows %v at %v, want only the black content at %.2f over the sharp backdrop %#x", i, got, frostCentre, tc.alpha(i), sharp)
					}
				}
				if n := filteredPixels(h) - before; n != 0 {
					t.Errorf("a fade without frost filtered %d pixels", n)
				}
			})
		}
	})
}
