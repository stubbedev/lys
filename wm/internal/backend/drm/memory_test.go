package drm

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/wm/internal/render/soft"
)

func TestADrawableHasTheRowsItsRendererDrawsInto(t *testing.T) {
	size := image.Pt(301, 203)
	for _, c := range []struct {
		rows, width int
	}{{1, 301}, {16, 304}} {
		world := &blitWorld{memory: map[int]*soft.Buffer{}}
		r := &fakeRenderer{Renderer: soft.New(), world: world, name: "card", rows: c.rows}
		d, err := gbmMemory{gbm: fakeGBM{world}, gpu: r, drawer: cpuDraws}.drawable(size, scanoutFormat, nil, drawnOnly)
		if err != nil {
			t.Fatal(err)
		}
		if d.buf.Size != size {
			t.Errorf("rows of %d: the drawable is %v, want %v", c.rows, d.buf.Size, size)
		}
		if got := world.memory[d.buf.Planes[0].FD].W; got != c.width {
			t.Errorf("rows of %d: GBM allocated %d pixels a row, want %d", c.rows, got, c.width)
		}
		if stride := int(d.buf.Planes[0].Stride); stride%c.rows != 0 {
			t.Errorf("rows of %d: the drawable's rows are %d bytes", c.rows, stride)
		}
		if err := d.free(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestALinearBufferHasTheLinearModifier(t *testing.T) {
	world := &blitWorld{memory: map[int]*soft.Buffer{}}
	r := &fakeRenderer{Renderer: soft.New(), world: world, name: "card"}
	b, err := gbmMemory{gbm: fakeGBM{world}, gpu: r}.linear(image.Pt(16, 16), scanoutFormat)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := b.Close(); err != nil {
			t.Error(err)
		}
	}()
	if b.Modifier != fourcc.Linear {
		t.Errorf("GBM's linear buffer has modifier %v, want linear", b.Modifier)
	}
}
