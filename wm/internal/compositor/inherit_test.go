package compositor

import (
	"image"
	"testing"
	"time"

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
