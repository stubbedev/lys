package compositor

import (
	"image"
	"math"

	"github.com/stubbedev/lys/wm/internal/colorspace"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/render/soft"
)

func (c *Compositor) cursorPlan(o *output.Output) *render.ColorTransform {
	if hc := c.hdr[o.Backend()]; hc != nil {
		return c.plans.Of(colorspace.SDR, hc.signal)
	}
	if p := c.cursorProfile(o); p != nil {
		return c.plans.Of(colorspace.SDR, p.target)
	}
	return nil
}

func encodeCursor(plan *render.ColorTransform, dst, src render.Pixels, size image.Point) {
	for y := range size.Y {
		in, out := src.Data[y*src.Stride:][:size.X*4], dst.Data[y*dst.Stride:][:size.X*4]
		for x := 0; x+4 <= len(in); x += 4 {
			s, d := (*[4]byte)(in[x:]), (*[4]byte)(out[x:])
			px := plan.Apply([4]float32{float32(s[2]) / 255, float32(s[1]) / 255, float32(s[0]) / 255, float32(s[3]) / 255})
			*d = [4]byte{code(px[2]), code(px[1]), code(px[0]), s[3]}
		}
	}
}

func code(v float32) byte {
	return byte(math.Round(float64(min(max(v, 0), 1)) * 255))
}

func (hw *hwCursor) load(plan *render.ColorTransform, px render.Pixels, size, hotspot image.Point) error {
	if plan == nil {
		return hw.plane.LoadCursor(px.Data, px.Stride, size, hotspot)
	}
	n := size.X * 4 * size.Y
	if cap(hw.encoded) < n {
		hw.encoded = make([]byte, n)
	}
	hw.encoded = hw.encoded[:n]
	encodeCursor(plan, render.Pixels{Data: hw.encoded, Stride: size.X * 4}, px, size)
	return hw.plane.LoadCursor(hw.encoded, size.X*4, size, hotspot)
}

func encodeDrawn(plan *render.ColorTransform, t render.Target) {
	b, ok := t.(*soft.Buffer)
	if plan == nil || !ok {
		return
	}
	px := render.Pixels{Data: b.Pix, Stride: b.Stride}
	encodeCursor(plan, px, px, image.Pt(b.W, b.H))
}

func (c *Compositor) recolorCursor(o *output.Output) {
	if hw, ok := c.hwCursors[o]; ok {
		hw.holds = false
	}
}
