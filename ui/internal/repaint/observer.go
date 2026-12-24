package repaint

import (
	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/buffer"
)

// Pass is what one frame pass of a surface came to.
type Pass struct {
	// Drawn is whether the pass committed a frame; the rest is that
	// frame's.
	Drawn bool
	// Damage is what the frame changed, in device pixels, valid until the
	// surface's next pass.
	Damage []render.Rect
	// Pixels is how many pixels the frame repainted.
	Pixels int
	// GPU is what drawing the frame took the GPU, nil for one drawn on
	// the CPU.
	GPU *gpu.FrameStats
}

// statsTeller is the GPU renderer that drew a frame.
type statsTeller interface{ FrameStats() gpu.FrameStats }

// DrawnPass is the pass that drew b, r having drawn it if it is a GPU
// target.
func DrawnPass(b *buffer.Buffer, r statsTeller, damage []render.Rect, pixels int) Pass {
	p := Pass{Drawn: true, Damage: damage, Pixels: pixels}
	if b.Target != nil {
		stats := r.FrameStats()
		p.GPU = &stats
	}
	return p
}

// Observer hears the frame passes of a surface.
type Observer interface {
	// Painting says the pass laid its tree out and is about to paint.
	// Passed may not follow: a frame that could not go out is painted
	// again by a later pass.
	Painting()
	// Passed says the pass ended with its frame committed, or with
	// nothing to draw.
	Passed(p Pass)
}
