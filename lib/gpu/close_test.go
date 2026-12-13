package gpu

import (
	"runtime"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/render"
)

type closeGate struct {
	release chan struct{}
	taken   chan struct{}
	ran     sync.WaitGroup
}

func gateBehindClose(t *testing.T) *closeGate {
	t.Helper()
	g := &closeGate{release: make(chan struct{}), taken: make(chan struct{}, 1)}
	t.Cleanup(func() {
		close(g.release)
		g.ran.Wait()
	})
	return g
}

func holdBehind[T any](g *closeGate, p *T) {
	runtime.AddCleanup(p, func(struct{}) {
		select {
		case g.taken <- struct{}{}:
		default:
		}
		<-g.release
	}, struct{}{})
}

func (g *closeGate) collect() {
	runtime.GC()
	<-g.taken
}

func TestLayersCollectedBeforeTheirDeviceClosesLeaveItBe(t *testing.T) {
	const w, h, layers = 64, 64, 64
	g := gateBehindClose(t)
	d := openDevice(t)
	tg := newTarget(t, d, w, h)
	rec := render.NewRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
	held := make([]*render.Layer, 0, layers)
	g.ran.Add(layers)
	for i := range layers {
		region := render.Rect{X: i % 8 * 8, Y: i / 8 * 8, W: 8, H: 8}
		l := rec.Layer(nil, region)
		l.Canvas().FillRect(region, render.RGBA(40, 120, 200, 255))
		rec.Composite(l, region, render.Identity, 1)
		runtime.AddCleanup(l, (*sync.WaitGroup).Done, &g.ran)
		held = append(held, l)
	}
	if err := d.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	rec.ResetRecorder(w, h, render.DeviceScale{Num: 1, Denom: 1})
	rec.Clear(rec.Rect(), render.RGB(0, 0, 0))
	if err := d.Render(rec.Recording(), tg); err != nil {
		t.Fatal(err)
	}
	if err := d.AwaitRoom(); err != nil {
		t.Fatal(err)
	}
	for _, l := range held {
		holdBehind(g, l)
	}
	clear(held)
	g.collect()
}

func TestRastersForgottenAsTheirDeviceClosesLeaveItBe(t *testing.T) {
	const rasters = 16
	g := gateBehindClose(t)
	d := openDevice(t)
	g.ran.Add(rasters)
	for i := range rasters {
		owner := new([4]*byte)
		runtime.AddCleanup(owner, func(id render.ImageID) {
			d.Forget(id)
			g.ran.Done()
		}, render.ImageID(i+1))
		holdBehind(g, owner)
	}
	g.collect()
}
