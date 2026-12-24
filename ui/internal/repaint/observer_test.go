package repaint

import (
	"testing"

	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/internal/buffer"
)

type drawnWith gpu.FrameStats

func (s drawnWith) FrameStats() gpu.FrameStats { return gpu.FrameStats(s) }

// A frame drawn on the GPU tells what it took the GPU; one drawn on the
// CPU by a surface that has a renderer does not tell the renderer's last.
func TestAPassTellsTheStatsOfAGPUFrameAlone(t *testing.T) {
	damage := []render.Rect{{W: 3, H: 4}}
	r := drawnWith{Draws: 7}
	p := DrawnPass(&buffer.Buffer{Target: &gpu.Target{}}, r, damage, 12)
	if !p.Drawn || p.Pixels != 12 || len(p.Damage) != 1 || p.GPU == nil || p.GPU.Draws != 7 {
		t.Errorf("a GPU frame's pass is %+v", p)
	}
	if p := DrawnPass(&buffer.Buffer{}, r, damage, 12); !p.Drawn || p.GPU != nil {
		t.Errorf("a CPU frame's pass is %+v, want no GPU stats", p)
	}
}
