package htmlwidget

import (
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
)

func TestAFrameOverDrawnTilesAllocatesNothing(t *testing.T) {
	v := newView(t, &host{}, 1)
	shown(t, v, linksDoc, 300)
	const w, h = 300, 120
	buf := make([]byte, render.Stride(w)*h)
	cv := render.New(buf, render.Stride(w), w, h)
	v.Paint(cv)
	if n := testbuild.AllocsPerRun(20, func() { v.Paint(cv) }); n != 0 {
		t.Errorf("a frame over tiles already drawn allocates %v times, want none", n)
	}
}
