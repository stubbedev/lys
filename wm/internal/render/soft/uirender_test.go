package soft_test

import (
	"image"
	"testing"

	lrender "github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/soft"
)

func TestARoundedRectIsTheUIsPixelForPixel(t *testing.T) {
	for name, tc := range map[string]struct {
		w, h, radius int
		color        render.Straight
	}{
		"opaque":         {w: 64, h: 48, radius: 12, color: render.Straight{R: 0xe0, G: 0x94, B: 0x7a, A: 0xff}},
		"half alpha":     {w: 64, h: 48, radius: 12, color: render.Straight{R: 0xe0, G: 0x94, B: 0x7a, A: 0x80}},
		"odd straight":   {w: 64, h: 48, radius: 7, color: render.Straight{R: 17, G: 230, B: 99, A: 77}},
		"radius clamped": {w: 20, h: 10, radius: 30, color: render.Straight{R: 0x7f, G: 0x7f, B: 0x7f, A: 0x80}},
	} {
		for bgName, bg := range map[string]render.Straight{"transparent": {}, "opaque": {R: 0x1e, G: 0x1e, B: 0x2e, A: 0xff}} {
			t.Run(name+" over "+bgName, func(t *testing.T) {
				const pad = 3
				w, h := tc.w+2*pad, tc.h+2*pad
				ui := make([]byte, lrender.Stride(w)*h)
				cv := lrender.New(ui, lrender.Stride(w), w, h)
				cv.Clear(cv.Rect(), bg.Premultiply())
				cv.RoundedRect(lrender.Rect{X: pad, Y: pad, W: tc.w, H: tc.h}, tc.radius, tc.color.Premultiply())

				b := soft.NewBuffer(w, h)
				r := image.Rect(pad, pad, pad+tc.w, pad+tc.h)
				frame(t, soft.New(), b, full(b), func(p render.Pass) {
					p.Clear(bg.Premultiply())
					p.FillRect(r, tc.color.Premultiply(), render.Mask{Keep: render.RoundRect{Rect: r, Radius: float32(tc.radius)}})
				})

				differ := 0
				for y := range h {
					for x := range w {
						if got, want := at(b, x, y), [4]byte(ui[y*lrender.Stride(w)+x*4:]); got != want {
							if differ < 3 {
								t.Errorf("(%d, %d): lys-wm %v, the UI %v", x, y, got, want)
							}
							differ++
						}
					}
				}
				if differ != 0 {
					t.Errorf("%d pixels differ", differ)
				}
			})
		}
	}
}
