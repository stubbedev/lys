package rendertest

import (
	"bytes"
	"image"
	"testing"

	"github.com/stubbedev/lys/wm/internal/render"
)

var CarrySize = image.Pt(96, 48)

const carryStep = 5

func slideScene(tx Textures, shift int, changed bool) func(render.Pass) {
	return func(p render.Pass) {
		p.FillRect(image.Rectangle{Max: CarrySize}, render.Color{R: 0x1e, G: 0x1e, B: 0x2e, A: 0xff}, render.Mask{})
		at := image.Pt(shift, 0)
		wall := image.Rect(6, 4, 70, 44).Add(at)
		p.FillRect(wall, render.Color{R: 0x30, G: 0x60, B: 0x90, A: 0xff}, render.Mask{Keep: render.RoundRect{Rect: wall, Radius: 7}})
		p.FillRect(image.Rect(10, 30, 50, 42).Add(at), render.Color{R: 0x40, G: 0x20, B: 0x00, A: 0x80}, render.Mask{})
		p.DrawTexture(tx.ARGB, render.FRect{W: 7, H: 5}, image.Rect(12, 8, 33, 23).Add(at), render.Normal, 1, render.Mask{})
		p.DrawTexture(tx.XRGB, render.FRect{W: 7, H: 5}, image.Rect(40, 8, 47, 13).Add(at), render.Rotate90, 0.5, render.Mask{})
		if changed {
			p.FillRect(image.Rect(30, 20, 44, 34), render.Color{G: 0xc0, A: 0xff}, render.Mask{})
		}
	}
}

func pixels(t *testing.T, target render.ReadTarget) []byte {
	t.Helper()
	pix := make([]byte, CarrySize.X*CarrySize.Y*4)
	if err := target.Read(pix, CarrySize.X*4); err != nil {
		t.Fatal(err)
	}
	return pix
}

// Carries holds a renderer to a slide's frame carried from the frame before
// it, from another target or from the target itself: the moved pixels copied
// and only the exposed strip drawn equal the frame drawn whole, and a frame
// whose damage leaves out what else changed does not.
func Carries(t *testing.T, r render.Renderer, newTarget func() render.ReadTarget) {
	tx := Load(t, r)
	whole := render.Region{image.Rectangle{Max: CarrySize}}
	strip := image.Rect(0, 0, carryStep, CarrySize.Y)
	moved := []image.Rectangle{image.Rect(carryStep, 0, CarrySize.X, CarrySize.Y)}
	want := func(changed bool) []byte {
		ref := newTarget()
		Paint(t, r, ref, whole, slideScene(tx, carryStep, changed))
		return pixels(t, ref)
	}
	slid, slidChanged := want(false), want(true)
	if bytes.Equal(slid, slidChanged) {
		t.Fatal("the change draws nothing")
	}
	carried := func(self bool, damage render.Region, changed bool) []byte {
		tg := newTarget()
		Paint(t, r, tg, whole, slideScene(tx, 0, false))
		from := render.Target(tg)
		if !self {
			prev := newTarget()
			Paint(t, r, prev, whole, slideScene(tx, 0, false))
			Paint(t, r, tg, whole, func(p render.Pass) { p.FillRect(whole[0], render.Color{R: 0xff, A: 0xff}, render.Mask{}) })
			from = prev
		}
		p, err := r.Begin(tg, damage, render.Carry{From: from, Rects: moved, Offset: image.Pt(-carryStep, 0)})
		if err != nil {
			t.Fatal(err)
		}
		slideScene(tx, carryStep, changed)(p)
		if err := p.End(); err != nil {
			t.Fatal(err)
		}
		return pixels(t, tg)
	}
	for name, self := range map[string]bool{"from another target": false, "from the target itself": true} {
		t.Run(name, func(t *testing.T) {
			if got := carried(self, render.Region{strip}, false); !bytes.Equal(got, slid) {
				t.Error("a carried slide differs from the slide drawn whole")
			}
			change := image.Rect(30, 20, 44, 34)
			if got := carried(self, render.Region{strip, change}, true); !bytes.Equal(got, slidChanged) {
				t.Error("a carried slide that repaints what else changed differs from it drawn whole")
			}
			if got := carried(self, render.Region{strip}, true); bytes.Equal(got, slidChanged) {
				t.Error("a carry hid nothing of a change its damage left out: the check proves nothing")
			}
		})
	}
	tg := newTarget()
	Paint(t, r, tg, whole, slideScene(tx, 0, false))
	for name, c := range map[string]render.Carry{
		"onto itself in place": {From: tg, Rects: moved},
		"from no target":       {Rects: moved, Offset: image.Pt(1, 0)},
	} {
		if p, err := r.Begin(tg, whole, c); err == nil {
			_ = p.End()
			t.Errorf("a carry %s began", name)
		}
	}
}
