package gpu

import (
	"errors"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

// A segment's primitive and word buffers grow, once, straight to the
// most any segment has needed, and a segment's buffers made after a
// heavy frame hold it at once: a heavy frame on buffers that only held
// light ones allocates no device memory.
func TestASegmentsBuffersHoldTheHeaviestFrameAtOnce(t *testing.T) {
	d := openDevice(t)
	tg := newTarget(t, d, 64, 64)
	heavy := func() *render.List {
		rec := render.NewRecorder(64, 64, render.DeviceScale{Num: 1, Denom: 1})
		for i := range 3000 {
			rec.FillRect(render.Rect{X: i % 60, Y: i % 60, W: 3, H: 3}, render.RGBA(uint8(i), 40, 90, 200))
		}
		return rec.Recording()
	}
	if err := d.Render(heavy(), tg); err != nil {
		t.Fatal(err)
	}
	if d.primBytes < 3000*primSize {
		t.Fatalf("after a 3000-primitive frame the peak is %d bytes, want room for them", d.primBytes)
	}
	fb, err := d.newFrameBuffers()
	if err != nil {
		t.Fatal(err)
	}
	defer fb.close(d)
	if got := len(fb.prims.mapped); got < d.primBytes {
		t.Errorf("a new segment's primitives hold %d bytes, want the peak %d", got, d.primBytes)
	}
	for range 2 * maxFrameBuffers {
		err := d.Render(heavy(), tg)
		for errors.Is(err, ErrBusy) {
			if err := d.AwaitRoom(); err != nil {
				t.Fatal(err)
			}
			err = d.Render(heavy(), tg)
		}
		if err != nil {
			t.Fatal(err)
		}
		if n := d.LastFrameStats().MemoryAllocations; n != 0 {
			t.Fatalf("a heavy frame after the first allocated device memory %d times, want none", n)
		}
	}
}
