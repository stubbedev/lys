package compositor

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/soft"
)

func TestAFrameCostCountsWhatItFilteredRepaintedAllocatedAndCopied(t *testing.T) {
	r := soft.New()
	c := &Compositor{renderer: r, scenes: map[*output.Output]*scene{}}
	o := &output.Output{}
	target, err := r.NewTextureTarget(image.Pt(16, 16))
	if err != nil {
		t.Fatal(err)
	}
	src, err := r.NewTextureTarget(image.Pt(16, 16))
	if err != nil {
		t.Fatal(err)
	}
	damage := render.Region{image.Rect(0, 0, 4, 4)}
	p, err := r.Begin(target, damage)
	if err != nil {
		t.Fatal(err)
	}
	c.kawase(p, src.Texture(), image.Rect(2, 2, 16, 16), damage, 1, render.KawaseDown)
	if err := p.End(); err != nil {
		t.Fatal(err)
	}
	c.tallied.repaintPx += 100
	c.copiedBytes.Add(64)
	cost := c.frameCost(o)
	if cost.FilterPx != 4 || cost.RepaintPx != 100 || cost.Copied != 64 || cost.Targets != 2 || cost.Filters != 1 || cost.Submits != 0 {
		t.Fatalf("cost = %+v", cost)
	}
	if again := c.frameCost(o); again.FilterPx != 0 || again.RepaintPx != 0 || again.Copied != 0 || again.Targets != 0 || again.Filters != 0 {
		t.Fatalf("a frame doing nothing after it costs %+v", again)
	}
}

func TestWorkSpentBeforeAFrameBeginsIsNotChargedToIt(t *testing.T) {
	r := soft.New()
	c := &Compositor{renderer: r, scenes: map[*output.Output]*scene{}}
	o := &output.Output{}
	if _, err := r.NewTextureTarget(image.Pt(16, 16)); err != nil {
		t.Fatal(err)
	}
	c.tallied.thumbs++
	if between := c.spent(); between.Targets != 1 || between.Thumbs != 1 {
		t.Fatalf("the work between frames = %+v, want the target and the thumbnail", between)
	}
	if _, err := r.NewTextureTarget(image.Pt(8, 8)); err != nil {
		t.Fatal(err)
	}
	if cost := c.frameCost(o); cost.Targets != 1 || cost.Thumbs != 0 {
		t.Fatalf("the frame's cost = %+v, want only the target made inside it", cost)
	}
}

func TestAFadeBelowAChannelStepLeavesTheOpsAsTheyWere(t *testing.T) {
	op := drawOp{alpha: 0.6, opaque: true}
	fill := drawOp{fill: true, color: render.Color(0xff800000)}
	for _, a := range []float32{1, 0.999, 1 - 0.4/fadeSteps} {
		f := frame{ops: []drawOp{op, fill}}
		f.fade(0, a)
		if f.ops[0] != op || f.ops[1] != fill {
			t.Errorf("a fade by %v changed the ops to %+v", a, f.ops)
		}
	}
	f := frame{ops: []drawOp{op, fill}}
	f.fade(0, 0.5)
	if got, want := f.ops[0].alpha, float32(0.6)*fadeStep(0.5); got != want || f.ops[0].opaque {
		t.Errorf("a fade by half left alpha %v opaque %v, want %v and translucent", got, f.ops[0].opaque, want)
	}
	if f.ops[1].color.A() == 0xff {
		t.Error("a fade by half left the fill opaque")
	}
	for _, c := range []struct {
		a    float64
		want float32
	}{{-1, 0}, {0, 0}, {0.5 / fadeSteps * 0.9, 0}, {1, 1}, {2, 1}, {128.0 / fadeSteps, 128.0 / fadeSteps}} {
		if got := fadeStep(c.a); got != c.want {
			t.Errorf("fadeStep(%v) = %v, want %v", c.a, got, c.want)
		}
	}
}
