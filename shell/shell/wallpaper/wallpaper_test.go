package wallpaper

import (
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/service/wallpaper/extract"
	"github.com/stubbedev/lys/desktop/service/wallpaper/wallpapermode"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/shell/service/wallpaper"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
)

func solid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestPlanFits(t *testing.T) {
	src := solid(400, 200, color.NRGBA{R: 255, A: 255})
	box := target{w: 100, h: 100, scale: 1}
	for _, tt := range []struct {
		fit          wallpapermode.FitMode
		wantW, wantH int
	}{
		{wallpapermode.FitFill, 100, 100},    // cover: crop to the box
		{wallpapermode.FitFit, 100, 50},      // contain: letterbox
		{wallpapermode.FitStretch, 100, 100}, // ignore the aspect
		{wallpapermode.FitCenter, 100, 50},   // too big: shrink to fit
	} {
		_, got := plan(src.Bounds(), tt.fit, box)
		if got.X != tt.wantW || got.Y != tt.wantH {
			t.Errorf("%v: %v, want %dx%d", tt.fit, got, tt.wantW, tt.wantH)
		}
	}
}

func TestPlanCenterIsNaturalLogicalSize(t *testing.T) {
	small := image.Rect(0, 0, 20, 10)
	// At scale 1 a fitting image is untouched, not enlarged.
	if src, size := plan(small, wallpapermode.FitCenter, target{w: 100, h: 100, scale: 1}); src != small || size != small.Size() {
		t.Errorf("scale 1 center resampled %v to %v", src, size)
	}
	// At scale 2 the natural size is 20x10 logical = 40x20 device, as GTK
	// measures a texture.
	if _, size := plan(small, wallpapermode.FitCenter, target{w: 100, h: 100, scale: 2}); size != image.Pt(40, 20) {
		t.Errorf("scale 2 center = %v, want 40x20", size)
	}
	// An exact 1:1 cover needs no resample either.
	exact := image.Rect(5, 5, 105, 105)
	if src, size := plan(exact, wallpapermode.FitFill, target{w: 100, h: 100, scale: 1}); src != exact || size != exact.Size() {
		t.Errorf("a 1:1 cover was resampled from %v to %v", src, size)
	}
}

func TestWidgetScaleFallback(t *testing.T) {
	for fit, want := range map[wallpapermode.FitMode]widget.ImageScale{
		wallpapermode.FitFill: widget.ImageCover, wallpapermode.FitFit: widget.ImageFit,
		wallpapermode.FitStretch: widget.ImageStretch, wallpapermode.FitCenter: widget.ImageScaleDown,
	} {
		if got := policyOf(fit).shown; got != want {
			t.Errorf("%v -> %v, want %v", fit, got, want)
		}
	}
}

func TestOutputTarget(t *testing.T) {
	out := &app.Output{ModeW: 3840, ModeH: 2160, Scale: 2, LogicalW: 2560, LogicalH: 1440}
	if got := outputTarget(out); !got.reported() || got.w != 3840 || got.h != 2160 || got.scale != 1.5 {
		t.Errorf("fractional = %+v, want 3840x2160 at 1.5", got)
	}
	rotated := &app.Output{ModeW: 1920, ModeH: 1080, Transform: 1, Scale: 1}
	if got := outputTarget(rotated); got.w != 1080 || got.h != 1920 || got.scale != 1 {
		t.Errorf("rotated = %+v, want 1080x1920", got)
	}
	if outputTarget(&app.Output{}).reported() {
		t.Error("an output without a mode has a target")
	}
}

// The wallpaper plays [animations]' resolved entry for its surface:
// the default 200ms fade, a wallpaper override, nothing when disabled;
// the types a stack cannot play fall back to the crossfade.
func TestTransitionOf(t *testing.T) {
	a := config.Defaults().Animations
	if got := transitionOf(a); got != (Transition{Kind: TransitionCrossfade, Duration: 200 * time.Millisecond}) {
		t.Errorf("default = %+v", got)
	}
	slide, ms := config.AnimationSlideLeft, config.AnimationMS(900)
	a.Wallpaper.Enter, a.Wallpaper.EnterDuration = &slide, &ms
	if got := transitionOf(a); got != (Transition{Kind: TransitionSlideLeft, Duration: 900 * time.Millisecond}) {
		t.Errorf("wallpaper override = %+v", got)
	}
	a.Enabled = false
	if got := transitionOf(a); got != (Transition{}) {
		t.Errorf("disabled = %+v, want none in no time", got)
	}
	for in, want := range map[config.AnimationType]TransitionKind{
		config.AnimationNone: TransitionNone, config.AnimationFade: TransitionCrossfade,
		config.AnimationSlideUp: TransitionSlideUp, config.AnimationSlideDown: TransitionSlideDown,
		config.AnimationSlideRight: TransitionSlideRight, config.AnimationGenie: TransitionCrossfade,
		config.AnimationSwingUp: TransitionCrossfade, config.AnimationFlip: TransitionCrossfade, config.AnimationLift: TransitionCrossfade,
	} {
		if got := stackTransition(in); got != want {
			t.Errorf("%s = %v, want %v", in, got, want)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("an unknown animation type mapped")
		}
	}()
	stackTransition("slide_up")
}

func paintView(v *view, w, h int) ([]byte, int) {
	data := make([]byte, render.Stride(w)*h)
	cv := render.NewScaled(data, render.Stride(w), w, h, render.DeviceScale{Num: 1, Denom: 1})
	cv.Clear(cv.Rect(), render.RGB(0, 0, 0))
	widget.SizeWithin(v, widget.Size{W: w, H: h})
	v.Arrange(render.Rect{W: w, H: h})
	v.Paint(cv)
	return data, w
}

func px(data []byte, w, x, y int) render.Color {
	return render.ColorFromBytes(data[y*render.Stride(w)+x*4:])
}

func imageOf(c color.NRGBA, w, h int) *shown {
	im := widget.NewImage(solid(w, h, c))
	im.SetScale(widget.ImageScaleDown)
	return &shown{pic: im, size: image.Pt(w, h), release: func() {}}
}

func TestViewCrossfadeBlendsAndFinishes(t *testing.T) {
	v := newView()
	red := imageOf(color.NRGBA{R: 255, A: 255}, 4, 4)
	v.show(red, TransitionCrossfade)
	if v.prev != nil || v.progress != 1 {
		t.Fatal("the first image transitioned from nothing")
	}
	blue := imageOf(color.NRGBA{B: 255, A: 255}, 4, 4)
	v.show(blue, TransitionCrossfade)
	v.step(0.5)
	if v.prev == nil || v.progress != 0.5 {
		t.Fatalf("halfway the transition shows progress %v with the old image %v", v.progress, v.prev)
	}
	data, w := paintView(v, 4, 4)
	mid := px(data, w, 1, 1)
	if mid.R() == 0 || mid.B() == 0 {
		t.Errorf("mid-crossfade pixel = %v, want red and blue mixed", mid)
	}
	v.step(1)
	if v.progress != 1 || v.prev != nil {
		t.Error("the transition did not finish at t=1")
	}
	data, w = paintView(v, 4, 4)
	if got := px(data, w, 1, 1); got != render.RGB(0, 0, 0xff) {
		t.Errorf("finished pixel = %v, want blue", got)
	}
}

func TestViewCrossfadeFadesTheOldImageOutOfTheLetterbox(t *testing.T) {
	v := newView()
	red := imageOf(color.NRGBA{R: 255, A: 255}, 4, 4)
	v.show(red, TransitionNone)
	// A narrow incoming image leaves a letterbox at x=0.
	blue := imageOf(color.NRGBA{B: 255, A: 255}, 2, 4)
	v.show(blue, TransitionCrossfade)
	v.step(0.99)
	data, w := paintView(v, 4, 4)
	if r := px(data, w, 0, 0).R(); r > 0x20 {
		t.Errorf("letterbox pixel = %v: the outgoing image stays at full strength", px(data, w, 0, 0))
	}
}

func TestViewNoneSwapsAtOnce(t *testing.T) {
	v := newView()
	a := imageOf(color.NRGBA{R: 255, A: 255}, 2, 2)
	v.show(a, TransitionNone)
	b := imageOf(color.NRGBA{G: 255, A: 255}, 2, 2)
	v.show(b, TransitionNone)
	if v.prev != nil || v.progress != 1 {
		t.Error("a none transition kept the old image")
	}
}

func TestViewSlideOffsets(t *testing.T) {
	v := newView()
	v.kind, v.progress = TransitionSlideLeft, 0
	r := render.Rect{W: 100, H: 50}
	if inX, _, outX, _ := v.offsets(r); inX != 100 || outX != 0 {
		t.Errorf("slide-left start = in %d out %d", inX, outX)
	}
	v.progress = 1
	if inX, _, outX, _ := v.offsets(r); inX != 0 || outX != -100 {
		t.Errorf("slide-left end = in %d out %d", inX, outX)
	}
	v.kind, v.progress = TransitionSlideDown, 0
	if _, inY, _, outY := v.offsets(r); inY != -50 || outY != 0 {
		t.Errorf("slide-down start = in %d out %d", inY, outY)
	}
	v.kind = TransitionCrossfade
	if a, b, c, d := v.offsets(r); a|b|c|d != 0 {
		t.Error("a crossfade moved the images")
	}
}

func wcfg(monitors ...config.MonitorWallpaperConfig) config.WallpaperConfig {
	c := config.DefaultsWallpaper()
	c.Monitors = monitors
	return c
}

func TestAPluggedOutputShowsItsConfiguredFitAndImage(t *testing.T) {
	h := newHarness(t, config.AnimationNone)
	single := h.path("a.png")
	cycled := filepath.Join(files(t, "cycled.png"), "cycled.png")
	for name, c := range map[string]struct {
		entry   config.MonitorWallpaperConfig
		single  string
		cycling bool
		want    wallpaper.Output
	}{
		"its own entry":           {config.MonitorWallpaperConfig{Name: "DP-1", FitMode: wallpapermode.FitCenter, Wallpaper: h.path("b.png")}, single, false, wallpaper.Output{Wallpaper: h.path("b.png"), FitMode: wallpapermode.FitCenter}},
		"an entry of the fit":     {config.MonitorWallpaperConfig{Name: "DP-1", FitMode: wallpapermode.FitCenter}, single, false, wallpaper.Output{Wallpaper: single, FitMode: wallpapermode.FitCenter}},
		"an entry's missing file": {config.MonitorWallpaperConfig{Name: "DP-1", FitMode: wallpapermode.FitCenter, Wallpaper: h.path("gone.png")}, single, false, wallpaper.Output{Wallpaper: single, FitMode: wallpapermode.FitCenter}},
		"another output's entry":  {config.MonitorWallpaperConfig{Name: "DP-2", FitMode: wallpapermode.FitCenter, Wallpaper: h.path("b.png")}, single, false, wallpaper.Output{Wallpaper: single, FitMode: wallpapermode.FitStretch}},
		"no image configured":     {config.MonitorWallpaperConfig{Name: "DP-2"}, "", false, wallpaper.Output{FitMode: wallpapermode.FitStretch}},
		"a running cycle":         {config.MonitorWallpaperConfig{Name: "DP-1", FitMode: wallpapermode.FitCenter, Wallpaper: h.path("b.png")}, single, true, wallpaper.Output{Wallpaper: cycled, FitMode: wallpapermode.FitCenter}},
	} {
		t.Run(name, func(t *testing.T) {
			h.s.svc = newSvc()
			h.s.cfg = wcfg(c.entry)
			h.s.cfg.Wallpaper, h.s.cfg.FitMode = c.single, wallpapermode.FitStretch
			if c.cycling {
				h.s.cfg.CyclingDirectory = filepath.Dir(cycled)
				startCycling(h.s.svc, h.s.cfg)
			}
			out := h.plug("DP-1", 64, 36)
			if got := h.s.svc.Shown()["DP-1"]; got != c.want {
				t.Errorf("DP-1 = %+v, want %+v", got, c.want)
			}
			h.s.RemoveOutput(out)
			h.settle()
		})
	}
}

func TestResolve(t *testing.T) {
	c := wcfg(config.MonitorWallpaperConfig{Name: "DP-1", Wallpaper: "override.png"})
	c.Wallpaper = "global.png"
	st := wallpaper.Output{FitMode: wallpapermode.FitFit}
	if p, fit := resolve(c, "DP-1", st); p != "override.png" || fit != wallpapermode.FitFit {
		t.Errorf("override = %q %v", p, fit)
	}
	if p, _ := resolve(c, "DP-2", st); p != "global.png" {
		t.Errorf("fallback = %q", p)
	}
	st.Wallpaper = "state.png"
	if p, _ := resolve(c, "DP-1", st); p != "state.png" {
		t.Errorf("state wins = %q", p)
	}
	if p, _ := resolve(wcfg(), "DP-1", wallpaper.Output{}); p != builtinWallpaper {
		t.Errorf("nothing configured = %q, want the built-in wallpaper", p)
	}
}

func files(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func newSvc(monitors ...string) *wallpaper.Service {
	s := wallpaper.New(wallpaper.Options{Extractor: extract.Config{Tool: extract.None}})
	for _, m := range monitors {
		s.AddOutput(m)
	}
	return s
}

func TestBootstrapSingleFileAndOverrides(t *testing.T) {
	dir := files(t, "global.png", "primary.png")
	c := wcfg(
		config.MonitorWallpaperConfig{Name: "DP-1", FitMode: wallpapermode.FitCenter, Wallpaper: filepath.Join(dir, "primary.png")},
		config.MonitorWallpaperConfig{Name: "DP-2", FitMode: wallpapermode.FitFit, Wallpaper: filepath.Join(dir, "missing.png")},
		config.MonitorWallpaperConfig{Name: "HDMI-9", Wallpaper: filepath.Join(dir, "primary.png")},
	)
	c.Wallpaper = filepath.Join(dir, "global.png")
	c.FitMode = wallpapermode.FitStretch
	svc := newSvc("DP-1", "DP-2", "DP-3")
	Bootstrap(svc, c)
	m := svc.Shown()
	if m["DP-1"].Wallpaper != filepath.Join(dir, "primary.png") || m["DP-1"].FitMode != wallpapermode.FitCenter {
		t.Errorf("DP-1 = %+v", m["DP-1"])
	}
	// A missing override keeps the global image but takes the entry's fit.
	if m["DP-2"].Wallpaper != filepath.Join(dir, "global.png") || m["DP-2"].FitMode != wallpapermode.FitFit {
		t.Errorf("DP-2 = %+v", m["DP-2"])
	}
	if m["DP-3"].Wallpaper != filepath.Join(dir, "global.png") || m["DP-3"].FitMode != wallpapermode.FitStretch {
		t.Errorf("DP-3 = %+v, want the global image and fit", m["DP-3"])
	}
	if _, ok := m["HDMI-9"]; ok {
		t.Error("an entry for an absent monitor registered it")
	}
}

func TestBootstrapCyclingTakesPrecedence(t *testing.T) {
	dir := files(t, "a.png", "b.png")
	single := files(t, "single.png")
	c := wcfg()
	c.CyclingDirectory = dir
	c.Wallpaper = filepath.Join(single, "single.png")
	svc := newSvc("DP-1")
	Bootstrap(svc, c)
	if svc.CyclingConfig() == nil {
		t.Fatal("cycling did not start")
	}
	if got := svc.Shown()["DP-1"].Wallpaper; got != filepath.Join(dir, "a.png") {
		t.Errorf("DP-1 = %q, want the first cycle image", got)
	}
	// A cycling directory that fails falls back to the single image.
	c.CyclingDirectory = "/nonexistent/lys-shell"
	svc = newSvc("DP-1")
	Bootstrap(svc, c)
	if svc.CyclingConfig() != nil || svc.Shown()["DP-1"].Wallpaper != filepath.Join(single, "single.png") {
		t.Errorf("fallback = %+v", svc.Shown()["DP-1"])
	}
}

// The view clips to its own bounds on a scaled canvas: at 2x a
// half-way slide fills the view's whole device extent and draws
// nothing past it.
func TestViewClipsToItsBoundsAtScale(t *testing.T) {
	v := newView()
	// 8px sources fill the 4px logical view at 2x exactly.
	red := imageOf(color.NRGBA{R: 255, A: 255}, 8, 8)
	v.show(red, TransitionNone)
	green := imageOf(color.NRGBA{G: 255, A: 255}, 8, 8)
	v.show(green, TransitionSlideRight)
	v.step(0.2)    // eased to about half: the outgoing image 2px right
	const dev = 16 // logical 8x8 at 2x; the view holds the top-left 4x4
	data := make([]byte, render.Stride(dev)*dev)
	cv := render.NewScaled(data, render.Stride(dev), dev, dev, render.DeviceScale{Num: 2, Denom: 1})
	cv.Clear(cv.Rect(), render.RGB(0, 0, 0))
	widget.SizeWithin(v, widget.Size{W: 4, H: 4})
	v.Arrange(render.Rect{W: 4, H: 4})
	v.Paint(cv)
	// The outgoing image slides out across the view's right edge.
	if got := px(data, dev, 7, 3); got != render.RGB(0xff, 0, 0) {
		t.Errorf("device (7,3) inside the view = %v, want the outgoing image", got)
	}
	for _, x := range []int{8, 10} {
		if got := px(data, dev, x, 3); got != render.RGB(0, 0, 0) {
			t.Errorf("device (%d,2) past the view painted %v", x, got)
		}
	}
}
