package gpu

import (
	"bytes"
	"image"
	"image/color"
	"testing"

	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

func slideScene(p *Pass, w, h, shift int) {
	p.Clear(render.Color(0xff1e1e1e))
	for col := range 12 {
		x := col*16 + shift
		p.FillRect(image.Rect(x, 4, x+10, h-4), colorOf(color.RGBA{uint8(col * 20), 90, uint8(240 - col*15), 255}), Mask{})
	}
	p.FillRect(image.Rect(shift+8, 8, shift+40, 30), render.Color(0x80643200), Mask{Keep: RoundRect{Rect: image.Rect(shift+8, 8, shift+40, 30), Radius: 6}})
}

func drawSlide(t *testing.T, d *Device, tg *Target, damage []image.Rectangle, shift int, carry ...Carry) {
	t.Helper()
	w, h := tg.Size().X, tg.Size().Y
	p, err := d.Begin(tg, damage, carry...)
	if err != nil {
		t.Fatal(err)
	}
	slideScene(p, w, h, shift)
	if err := p.End(); err != nil {
		t.Fatal(err)
	}
}

func passTargets(t *testing.T, d *Device, w, h int) map[string]func() *Target {
	t.Helper()
	targets := map[string]func() *Target{"offscreen": func() *Target { return newTarget(t, d, w, h) }}
	if !d.Exports() {
		return targets
	}
	mods, err := d.Modifiers(fourcc.XRGB8888)
	if err != nil {
		t.Fatal(err)
	}
	targets["exported"] = func() *Target {
		tg, err := d.NewTarget(w, h, fourcc.XRGB8888, mods)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(tg.Close)
		return tg
	}
	return targets
}

// A pass that carries what slid from the frame before and draws only the
// strip it exposed holds what drawing the whole frame holds, from the
// previous buffer or from its own target, and paints only the strip.
func TestAPassCarryThenDrawEqualsDrawingWhole(t *testing.T) {
	d := openDevice(t)
	const w, h, step = 200, 64, 7
	whole := []image.Rectangle{{Max: image.Pt(w, h)}}
	strip := []image.Rectangle{image.Rect(0, 0, step, h)}
	moved := []image.Rectangle{image.Rect(step, 0, w, h)}
	for kind, open := range passTargets(t, d, w, h) {
		for name, previous := range map[string]func(self *Target) *Target{
			"the target itself": func(self *Target) *Target { return self },
			"the previous buffer": func(*Target) *Target {
				other := open()
				drawSlide(t, d, other, whole, 0)
				return other
			},
		} {
			t.Run(kind+"/"+name, func(t *testing.T) {
				tg := open()
				drawSlide(t, d, tg, whole, 0)
				from := previous(tg)
				drawSlide(t, d, tg, strip, step, Carry{From: from, Rects: moved, Offset: image.Pt(-step, 0)})
				if a := d.args.passBegin.RenderArea; int(a.Offset.X) != 0 || int(a.Extent.Width) != step || int(a.Extent.Height) != h {
					t.Errorf("the pass painted %+v, want the exposed strip", a)
				}
				got := readTarget(t, tg)
				ref := open()
				drawSlide(t, d, ref, whole, step)
				if want := readTarget(t, ref); !bytes.Equal(got.Pix, want.Pix) {
					t.Error("the carried frame differs from drawing it whole")
				}
			})
		}
	}
}

// A carry the pass's damage overlaps is drawn over there: the carried
// pixels survive only outside the damage, so a pass carrying a frame that
// moved and something else that changed still draws the change.
func TestAPassDrawsItsDamageOverACarry(t *testing.T) {
	d := openDevice(t)
	const w, h, step = 200, 64, 7
	whole := []image.Rectangle{{Max: image.Pt(w, h)}}
	tg, from, ref := newTarget(t, d, w, h), newTarget(t, d, w, h), newTarget(t, d, w, h)
	drawSlide(t, d, from, whole, 0)
	changed := image.Rect(60, 10, 90, 40)
	draw := func(tg *Target, damage []image.Rectangle, carry ...Carry) {
		p, err := d.Begin(tg, damage, carry...)
		if err != nil {
			t.Fatal(err)
		}
		slideScene(p, w, h, step)
		p.FillRect(changed, render.Color(0xff00c800), Mask{})
		if err := p.End(); err != nil {
			t.Fatal(err)
		}
	}
	draw(tg, []image.Rectangle{image.Rect(0, 0, step, h), changed}, Carry{From: from, Rects: []image.Rectangle{image.Rect(step, 0, w, h)}, Offset: image.Pt(-step, 0)})
	draw(ref, whole)
	got, want := readTarget(t, tg), readTarget(t, ref)
	if !bytes.Equal(got.Pix, want.Pix) {
		t.Error("the carry hid what changed inside the damage")
	}
	if c := got.RGBAAt(70, 20); c != (color.RGBA{0, 200, 0, 255}) {
		t.Errorf("the change drew %v", c)
	}
}

// A pass with a carry and nothing to draw still copies it, and one whose
// damage covers the target with an opaque first draw still discards what
// the target held: every carried pixel is drawn over.
func TestAPassCarriesWithoutDrawsAndOverwritesWhole(t *testing.T) {
	d := openDevice(t)
	const w, h = 32, 16
	whole := []image.Rectangle{{Max: image.Pt(w, h)}}
	red, blue := color.RGBA{200, 0, 0, 255}, color.RGBA{0, 0, 200, 255}
	fill := func(tg *Target, c color.RGBA) {
		runPass(t, d, tg, whole, func(p *Pass) { p.FillRect(whole[0], colorOf(c), Mask{}) })
	}
	src, dst := newTarget(t, d, w, h), newTarget(t, d, w, h)
	fill(src, red)
	fill(dst, blue)
	p, err := d.Begin(dst, nil, Carry{From: src, Rects: []image.Rectangle{image.Rect(0, 0, 8, h)}})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.End(); err != nil {
		t.Fatal(err)
	}
	img := readTarget(t, dst)
	if img.RGBAAt(2, 8) != red || img.RGBAAt(20, 8) != blue {
		t.Errorf("a carry alone left %v and %v, want the carried red and the kept blue", img.RGBAAt(2, 8), img.RGBAAt(20, 8))
	}
	p, err = d.Begin(dst, whole, Carry{From: src, Rects: whole})
	if err != nil {
		t.Fatal(err)
	}
	p.FillRect(whole[0], colorOf(blue), Mask{})
	if err := p.End(); err != nil {
		t.Fatal(err)
	}
	if d.passWork.discards != 1 {
		t.Errorf("a whole opaque pass discarded %d times, want 1", d.passWork.discards)
	}
	img = readTarget(t, dst)
	if img.RGBAAt(2, 8) != blue || img.RGBAAt(20, 8) != blue {
		t.Errorf("a whole opaque pass over a carry left %v and %v, want its blue", img.RGBAAt(2, 8), img.RGBAAt(20, 8))
	}
}

// A carry reads what an earlier pass of the same batch drew into its
// source, the source still held by the batch.
func TestAPassCarriesWhatTheBatchDrewBefore(t *testing.T) {
	d := openDevice(t)
	const w, h = 32, 16
	whole := []image.Rectangle{{Max: image.Pt(w, h)}}
	for kind, open := range passTargets(t, d, w, h) {
		t.Run(kind, func(t *testing.T) {
			src, dst := open(), open()
			runPass(t, d, dst, whole, func(p *Pass) { p.FillRect(whole[0], render.Color(0xff0000c8), Mask{}) })
			runPass(t, d, src, whole, func(p *Pass) { p.FillRect(whole[0], render.Color(0xff000009), Mask{}) })
			runPass(t, d, src, whole, func(p *Pass) { p.FillRect(whole[0], render.Color(0xffc80000), Mask{}) })
			p, err := d.Begin(dst, nil, Carry{From: src, Rects: []image.Rectangle{image.Rect(0, 0, 8, h)}})
			if err != nil {
				t.Fatal(err)
			}
			if err := p.End(); err != nil {
				t.Fatal(err)
			}
			if c := readTarget(t, dst).RGBAAt(2, 8); c != (color.RGBA{200, 0, 0, 255}) {
				t.Errorf("the carry read %v, want what the last pass drew", c)
			}
			if c := readTarget(t, src).RGBAAt(2, 8); c != (color.RGBA{200, 0, 0, 255}) {
				t.Errorf("the carried source holds %v after", c)
			}
		})
	}
}

func TestAPassRefusesACarryItCannotMake(t *testing.T) {
	d := openDevice(t)
	const w, h = 16, 16
	whole := []image.Rectangle{{Max: image.Pt(w, h)}}
	tg, drawn, never, closed := newTarget(t, d, w, h), newTarget(t, d, w, h), newTarget(t, d, w, h), newTarget(t, d, w, h)
	float, err := d.NewOffscreenFloat(w, h)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(float.Close)
	for _, x := range []*Target{tg, drawn, closed, float} {
		runPass(t, d, x, whole, func(p *Pass) { p.Clear(render.Color(0xff000000)) })
	}
	closed.Close()
	for name, c := range map[string]struct {
		dst   *Target
		carry Carry
	}{
		"onto itself in place":   {tg, Carry{From: tg, Rects: whole}},
		"from a closed target":   {tg, Carry{From: closed, Rects: whole}},
		"from a never drawn one": {tg, Carry{From: never, Rects: whole}},
		"across formats":         {tg, Carry{From: float, Rects: whole}},
		"a float onto itself":    {float, Carry{From: float, Rects: whole, Offset: image.Pt(1, 0)}},
		"from no target":         {tg, Carry{Rects: whole}},
	} {
		if p, err := d.Begin(c.dst, whole, c.carry); err == nil {
			_ = p.End()
			t.Errorf("a carry %s began", name)
		}
	}
	p, err := d.Begin(tg, whole, Carry{From: drawn, Rects: whole})
	if err != nil {
		t.Fatalf("a refused carry left the device unable to begin: %v", err)
	}
	drawn.Close()
	if err := p.End(); err == nil {
		t.Error("a pass carrying from a target closed before End ended")
	}
}

func TestASteadyCarryingPassDoesNotAllocate(t *testing.T) {
	testbuild.SkipAllocBudget(t)
	d := openDevice(t)
	const w, h, step = 64, 32, 3
	whole := []image.Rectangle{{Max: image.Pt(w, h)}}
	tg, other := newTarget(t, d, w, h), newTarget(t, d, w, h)
	drawSlide(t, d, tg, whole, 0)
	drawSlide(t, d, other, whole, 0)
	strip := []image.Rectangle{image.Rect(0, 0, step, h)}
	carries := []Carry{
		{From: other, Rects: []image.Rectangle{image.Rect(step, 0, w, h/2)}, Offset: image.Pt(-step, 0)},
		{From: tg, Rects: []image.Rectangle{image.Rect(step, h/2, w, h)}, Offset: image.Pt(-step, 0)},
	}
	pass := func() {
		p, err := d.Begin(tg, strip, carries...)
		if err != nil {
			t.Fatal(err)
		}
		p.Clear(render.Color(0xff000000))
		if err := p.End(); err != nil {
			t.Fatal(err)
		}
	}
	pass()
	if n := testbuild.AllocsPerRun(100, pass); n != 0 {
		t.Fatalf("a steady carrying pass allocated %v times", n)
	}
}
