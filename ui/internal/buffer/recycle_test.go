package buffer

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/gputest"
	"github.com/stubbedev/lys/lib/xdg"

	"github.com/stubbedev/lys/ui/internal/animclock"
)

type dmabufRig struct {
	t      *testing.T
	dev    *gpu.Device
	d      Dmabufs
	asked  int
	landed []func()
	now    time.Time
}

func newDmabufRig(t *testing.T) *dmabufRig {
	t.Helper()
	if _, err := gputest.SetupTest(t); err != nil {
		t.Fatal(err)
	}
	dev, err := gpu.Open(xdg.OS)
	if err != nil {
		if gputest.Enabled() {
			t.Fatal(err)
		}
		t.Skipf("no GPU: %v", err)
	}
	r := &dmabufRig{t: t, dev: dev, now: time.Unix(1750000000, 0)}
	t.Cleanup(animclock.SetClock(func() time.Time { return r.now }))
	t.Cleanup(func() {
		r.d.Close()
		dev.Close()
	})
	return r
}

func (r *dmabufRig) pool(w, h int, mods []fourcc.Modifier) *Pool {
	return New(func() (*Buffer, error) {
		b, err := r.d.New(r.allocate, nil, Exact(Size{W: w, H: h}), 1, mods, func(err error) { r.t.Errorf("rejected: %v", err) })
		if err == nil && b.pending {
			r.landed = append(r.landed, func() {
				tg, err := r.dev.NewOffscreen(w, h)
				if err != nil {
					r.t.Fatal(err)
				}
				b.Target = tg
				(&dmabufImport{b: b, done: func() {}}).created(nil)
			})
		}
		return b, err
	}, SurfaceBuffers)
}

func (r *dmabufRig) allocate(int, int, []fourcc.Modifier, func(*gpu.Target, error)) { r.asked++ }

func (r *dmabufRig) land() {
	for _, fn := range r.landed {
		fn()
	}
	r.landed = nil
}

func TestAClosedSurfacesBuffersServeTheNextOfItsSize(t *testing.T) {
	r := newDmabufRig(t)
	first := r.pool(40, 20, nil)
	if err := first.Warm(); err != nil {
		t.Fatal(err)
	}
	r.land()
	b, err := first.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	first.Presented(b, &Region{})
	b.Release()
	first.Close()
	if r.d.Kept() != 1 || first.Pending() != 0 {
		t.Fatalf("a closed pool left %d kept and %d tracked, want its buffer kept", r.d.Kept(), first.Pending())
	}

	asked := r.asked
	again := r.pool(40, 20, nil)
	got, err := again.Acquire()
	if err != nil || got != b {
		t.Fatalf("the same size opened again acquired %p, %v; want the kept buffer %p at once", got, err, b)
	}
	if r.asked != asked || again.Deferrals() != 0 {
		t.Errorf("taking a kept buffer back allocated %d targets and deferred %d frames", r.asked-asked, again.Deferrals())
	}
	if got.Stale.Area() != 40*20 {
		t.Errorf("a kept buffer came back stale in %d px, want all of it", got.Stale.Area())
	}
	again.Close()
}

func TestAKeptBufferServesOnlyItsSizeAndModifiers(t *testing.T) {
	r := newDmabufRig(t)
	p := r.pool(40, 20, nil)
	if err := p.Warm(); err != nil {
		t.Fatal(err)
	}
	r.land()
	p.Close()
	for _, other := range []struct {
		w, h int
		mods []fourcc.Modifier
	}{{41, 20, nil}, {40, 20, []fourcc.Modifier{fourcc.Linear}}} {
		asked := r.asked
		q := r.pool(other.w, other.h, other.mods)
		if _, err := q.Acquire(); !errors.Is(err, ErrBusy) || r.asked != asked+1 {
			t.Errorf("%dx%d in %v: %v with %d allocations, want a new one pending", other.w, other.h, other.mods, err, r.asked-asked)
		}
		r.landed = nil
	}
	if r.d.Kept() != 1 {
		t.Errorf("%d kept after other sizes were made, want the 40x20 one still", r.d.Kept())
	}
}

func TestKeptBuffersGoAfterTheirTime(t *testing.T) {
	r := newDmabufRig(t)
	p := r.pool(40, 20, nil)
	for range SurfaceBuffers + 1 {
		if _, err := p.Acquire(); err != nil && !errors.Is(err, ErrBusy) {
			t.Fatal(err)
		}
	}
	r.land()
	p.Close()
	if r.d.Kept() != SurfaceBuffers {
		t.Fatalf("%d kept, want %d", r.d.Kept(), SurfaceBuffers)
	}
	r.now = r.now.Add(RecycleFor - time.Millisecond)
	r.d.Expire(r.now)
	if r.d.Kept() != SurfaceBuffers {
		t.Errorf("%d kept before their time was up, want %d", r.d.Kept(), SurfaceBuffers)
	}
	r.now = r.now.Add(time.Millisecond)
	r.d.Expire(r.now)
	if r.d.Kept() != 0 {
		t.Errorf("%d kept after their time, want none", r.d.Kept())
	}
}

func TestAClosedDeviceKeepsNoBuffer(t *testing.T) {
	r := newDmabufRig(t)
	p := r.pool(40, 20, nil)
	if err := p.Warm(); err != nil {
		t.Fatal(err)
	}
	r.land()
	r.d.Close()
	b := p.buffers[0]
	p.Close()
	if r.d.Kept() != 0 || b.Target != nil {
		t.Errorf("a closed device kept %d buffers, the last target %v", r.d.Kept(), b.Target)
	}
}

func TestWarmAllocatesTheFirstBufferAheadOfTheFrame(t *testing.T) {
	created := 0
	p := New(countingCreate(&created, 10, 10), SurfaceBuffers)
	if err := p.Warm(); err != nil || created != 1 {
		t.Fatalf("Warm made %d buffers (%v), want 1", created, err)
	}
	if err := p.Warm(); err != nil || created != 1 {
		t.Errorf("a second Warm made %d buffers in all (%v), want still 1", created, err)
	}
	if _, err := p.Acquire(); err != nil || created != 1 {
		t.Errorf("the first frame after Warm made %d buffers in all (%v), want the warm one taken", created, err)
	}
}

func TestAReclaimedBuffersLateReleaseServesNoTwoSurfaces(t *testing.T) {
	r := newDmabufRig(t)
	p := r.pool(40, 20, nil)
	if err := p.Warm(); err != nil {
		t.Fatal(err)
	}
	r.land()
	held, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	p.Presented(held, &Region{})
	p.Close()
	p.Reclaim()
	held.Release()

	got := map[*Buffer]int{}
	for i := range 2 {
		q := r.pool(40, 20, nil)
		b, err := q.Acquire()
		if errors.Is(err, ErrBusy) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if n, dup := got[b]; dup {
			t.Fatalf("surfaces %d and %d both acquired buffer %p", n, i, b)
		}
		got[b] = i
	}
}
