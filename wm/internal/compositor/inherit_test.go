package compositor

import (
	"errors"
	"image"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/splashframe"
	"github.com/stubbedev/lys/lib/udmabuf"

	"github.com/stubbedev/lys/wm/internal/anim"
	"github.com/stubbedev/lys/wm/internal/backend"
	"github.com/stubbedev/lys/wm/internal/backend/headless"
	"github.com/stubbedev/lys/wm/internal/loop"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/soft"
	"github.com/stubbedev/lys/wm/internal/testenv"
)

type textureSkipper struct {
	render.Renderer
	skipping            bool
	skipped, incomplete uint64
}

func (r *textureSkipper) Counts() render.Counts {
	counts := r.Renderer.Counts()
	counts.Skipped, counts.Incomplete = r.skipped, r.incomplete
	return counts
}

func (r *textureSkipper) Begin(t render.Target, damage render.Region, carry ...render.Carry) (render.Pass, error) {
	p, err := r.Renderer.Begin(t, damage, carry...)
	if err != nil {
		return nil, err
	}
	return &textureSkippingPass{Pass: p, r: r, from: r.skipped}, nil
}

type textureSkippingPass struct {
	render.Pass
	r    *textureSkipper
	from uint64
}

func (p *textureSkippingPass) DrawTexture(t render.Texture, src render.Source, dst image.Rectangle, transform render.Transform, alpha float32, m render.Mask) {
	if p.r.skipping {
		p.r.skipped++
		return
	}
	p.Pass.DrawTexture(t, src, dst, transform, alpha, m)
}

func (p *textureSkippingPass) End() error {
	if p.r.skipped != p.from {
		p.r.incomplete++
	}
	return p.Pass.End()
}

func TestTheFrameEndingAnInheritedHoldIsWithheldWhileItSkipsADraw(t *testing.T) {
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
	size := image.Pt(64, 48)
	sk := &textureSkipper{Renderer: soft.New(), skipping: true}
	var b *headless.Backend
	r := setupWith(t, func(l *loop.Loop, _ *spyRenderer) backend.Backend {
		b = headless.NewWith(l, sk, testenv.Report(t))
		b.InheritFrames()
		if _, err := b.AddOutput(backend.Mode{Size: size, RefreshMHz: 60000}); err != nil {
			t.Fatal(err)
		}
		return b
	}, func(cfg *Config) {
		cfg.Animations = table
		cfg.InheritTimeout = time.Millisecond
		cfg.Report = func(error) {}
	})
	o := b.Outputs()[0]
	r.until("the hold over the inherited frame to time out", func() bool { return len(r.comp.inherited) == 0 })
	var frames uint64
	r.on(func() { frames = o.Frames() })
	r.until("frames skipping the inherited frame's fade to run", func() bool { return o.Frames() >= frames+3 })
	r.on(func() {
		if n := o.Presents(); n != 0 || !o.Inherited() {
			t.Errorf("%d frames that skipped drawing the inherited frame they fade from were presented over it (still inherited: %v), want none", n, o.Inherited())
		}
		sk.skipping = false
	})
	r.until("the first complete frame over the inherited one", func() bool { return o.Takeover() != nil })
	var first [3]byte
	r.on(func() { first = takeoverPixel(o.Takeover(), 1, 1) })
	if want := [3]byte{headless.InheritedColor.R, headless.InheritedColor.G, headless.InheritedColor.B}; first != want {
		t.Fatalf("the first frame over the inherited one shows %v at (1, 1), want the inherited %v its fade starts from", first, want)
	}
	var presents uint64
	r.on(func() {
		presents, sk.skipping = o.Presents(), true
		if err := o.ScheduleFrame(); err != nil {
			t.Fatal(err)
		}
	})
	r.until("a frame skipping a draw once the inherited frame is gone", func() bool { return o.Presents() > presents })
}

func takeoverPixel(b *soft.Buffer, x, y int) [3]byte {
	i := y*b.Stride + x*4
	return [3]byte{b.Pix[i+2], b.Pix[i+1], b.Pix[i]}
}

type handoverRig struct {
	*rig
	said *reports
}

func fadingIn(t *testing.T, enabled bool) anim.Table {
	t.Helper()
	d := time.Hour
	off := false
	table, errs := anim.Resolve(anim.FullMotion, map[anim.Event]anim.Setting{anim.Global: {Enabled: &off}, anim.FadeIn: {Enabled: &enabled, Shape: anim.Linear, Duration: &d}})
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	return table
}

func handingOver(t *testing.T, inherit, fade bool, splash func() (splashframe.GreeterFrame, error)) handoverRig {
	t.Helper()
	said := &reports{}
	r := setupWith(t, func(l *loop.Loop, _ *spyRenderer) backend.Backend {
		b := headless.New(l, testenv.Report(t))
		if inherit {
			b.InheritFrames()
		}
		if _, err := b.AddOutput(backend.Mode{Size: handoverSize, RefreshMHz: 60000}); err != nil {
			t.Fatal(err)
		}
		return b
	}, func(cfg *Config) {
		cfg.Animations = fadingIn(t, fade)
		cfg.InheritTimeout = time.Millisecond
		cfg.Report = said.add
		cfg.Splash = splash
	})
	return handoverRig{rig: r, said: said}
}

var handoverSize = image.Pt(32, 24)

func greeterFrameAt(t *testing.T, path string, outputs ...splashframe.GreeterOutput) func() (splashframe.GreeterFrame, error) {
	t.Helper()
	started := time.Now()
	if outputs != nil {
		if err := splashframe.SaveGreeterFrame(path, splashframe.GreeterFrame{Written: started, Outputs: outputs}); err != nil {
			t.Fatal(err)
		}
	}
	return func() (splashframe.GreeterFrame, error) { return splashframe.LoadGreeterFrame(path, started) }
}

func greeterOutput(name string, size image.Point) splashframe.GreeterOutput {
	return splashframe.GreeterOutput{Name: name, Size: size, Scale: 1, Picture: image.NewRGBA(image.Rectangle{Max: size})}
}

func (h handoverRig) outcomes() []Handover {
	var said []Handover
	for _, err := range h.said.said() {
		if outcome, ok := errors.AsType[Handover](err); ok {
			said = append(said, outcome)
		}
	}
	return said
}

func (h handoverRig) outcome(what string) Handover {
	h.t.Helper()
	h.until(what, func() bool { return len(h.outcomes()) > 0 })
	said := h.outcomes()
	if len(said) != 1 {
		h.t.Errorf("the hand-over was said %d times, want once: %v", len(said), said)
	}
	if said[0].Output != "HEADLESS-1" {
		h.t.Errorf("the hand-over was said of %q, want HEADLESS-1", said[0].Output)
	}
	return said[0]
}

func (h handoverRig) fades(from string) {
	h.t.Helper()
	if got := h.outcome("lys-wm saying how its desktop replaces the frame handed to it"); got.Cut != nil || got.From != from {
		h.t.Fatalf("lys-wm said %q, want that it %s, %s", got, HandoverFades, from)
	}
	h.on(func() {
		if len(h.comp.inheritFades) != 1 {
			h.t.Errorf("%d outputs fade from the frame handed over, want the one", len(h.comp.inheritFades))
		}
	})
}

func (h handoverRig) cuts() error {
	h.t.Helper()
	got := h.outcome("lys-wm saying why its desktop replaces the frame handed to it at once")
	if got.Cut == nil {
		h.t.Fatalf("lys-wm said %q, want that it %s", got, HandoverCuts)
	}
	h.on(func() {
		if len(h.comp.inheritFades) != 0 || len(h.comp.inherited) != 0 {
			h.t.Errorf("%d outputs fade and %d hold after a cut, want none", len(h.comp.inheritFades), len(h.comp.inherited))
		}
	})
	return got.Cut
}

func TestAHandoverIsSaidInTheWordsTheVMChecksMatch(t *testing.T) {
	t.Parallel()
	if got, want := (Handover{Output: "DP-1", From: fromScreen}).Error(), "compositor: DP-1 "+HandoverFades+", "+fromScreen; got != want {
		t.Errorf("a fade is said %q, want %q", got, want)
	}
	if got, want := (Handover{Output: "DP-1", Cut: ErrFadeOff}).Error(), "compositor: DP-1 "+HandoverCuts+": "+ErrFadeOff.Error(); got != want {
		t.Errorf("a cut is said %q, want %q", got, want)
	}
}

func TestTheGreetersFrameFadingInIsSaid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "greeter-frame.json")
	h := handingOver(t, false, true, greeterFrameAt(t, path, greeterOutput("HEADLESS-1", handoverSize)))
	h.fades(fromGreeter)
}

func TestAnInheritedFrameFadingInIsSaid(t *testing.T) {
	probe, err := udmabuf.New(4096)
	if err != nil {
		t.Skipf("the headless backend makes the inherited frame a udmabuf: %v", err)
	}
	if err := probe.Close(); err != nil {
		t.Fatal(err)
	}
	h := handingOver(t, true, true, nil)
	h.fades(fromScreen)
}

func TestNoGreetersFrameCutsSayingSo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "greeter-frame.json")
	h := handingOver(t, false, true, greeterFrameAt(t, path))
	if err := h.cuts(); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("lys-wm cut saying %v, want that no greeter's frame exists", err)
	}
}

func TestAnUnreadableGreetersFrameCutsSayingWhy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "greeter-frame.json")
	if err := os.WriteFile(path, []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	read := greeterFrameAt(t, path)
	_, unreadable := read()
	if unreadable == nil {
		t.Fatal("a record that is not one was read")
	}
	h := handingOver(t, false, true, read)
	if err := h.cuts(); !strings.HasSuffix(err.Error(), unreadable.Error()) {
		t.Errorf("lys-wm cut saying %v, want why the record is unreadable: %v", err, unreadable)
	}
}

func TestAGreetersFrameOfAnotherSizeCutsSayingWhy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "greeter-frame.json")
	h := handingOver(t, false, true, greeterFrameAt(t, path, greeterOutput("HEADLESS-1", handoverSize.Mul(2))))
	if err := h.cuts(); !strings.Contains(err.Error(), "64x48 on HEADLESS-1, the output is 32x24") {
		t.Errorf("lys-wm cut saying %v, want the sizes that differ", err)
	}
}

func TestAFadeTurnedOffCutsSayingSo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "greeter-frame.json")
	h := handingOver(t, false, false, greeterFrameAt(t, path, greeterOutput("HEADLESS-1", handoverSize)))
	if err := h.cuts(); !errors.Is(err, ErrFadeOff) {
		t.Errorf("lys-wm cut saying %v, want that its fade_in is off", err)
	}
}

func TestNoFrameHandedOverSaysNothing(t *testing.T) {
	h := handingOver(t, false, true, nil)
	h.until("the output to be enabled", func() bool { return len(h.comp.outputs) == 1 })
	if said := h.outcomes(); len(said) != 0 {
		t.Errorf("lys-wm said %v with no frame handed to it", said)
	}
}

func TestAnInheritedFrameWithTheFadeOffCutsSayingSo(t *testing.T) {
	h := handingOver(t, true, false, nil)
	if err := h.cuts(); !errors.Is(err, ErrFadeOff) {
		t.Errorf("lys-wm cut saying %v, want that its fade_in is off", err)
	}
}
