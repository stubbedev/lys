package buffer

import (
	"errors"
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/gpu"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xdg"
)

func newTestBuffer(w, h int) *Buffer {
	stride := render.Stride(w)
	return &Buffer{
		Data:   make([]byte, stride*h),
		Width:  w,
		Height: h,
		Stride: stride,
		Scale:  1,
		Stale:  RegionOf(render.Rect{W: w, H: h}),
	}
}

// arenaBuffer builds a pool create closure over one arena.
func arenaBuffer(a *Arena, w, h int) func() (*Buffer, error) {
	return func() (*Buffer, error) { return a.Acquire(w, h, 1) }
}

func countingCreate(counter *int, w, h int) func() (*Buffer, error) {
	return func() (*Buffer, error) {
		*counter++
		return newTestBuffer(w, h), nil
	}
}

func TestAcquireAllocatesUpToCapacity(t *testing.T) {
	created := 0
	p := New(countingCreate(&created, 100, 20), 3)

	for i := range 3 {
		b, err := p.Acquire()
		if err != nil {
			t.Fatalf("acquire %d: %v", i, err)
		}
		if !b.Busy() {
			t.Error("acquired buffer must be busy")
		}
	}

	t.Run("capacity exhausted yields ErrBusy, not a busy buffer", func(t *testing.T) {
		b, err := p.Acquire()
		if !errors.Is(err, ErrBusy) {
			t.Errorf("want ErrBusy, got %v", err)
		}
		if b != nil {
			t.Error("ErrBusy must not return a buffer")
		}
	})
}

func TestReleasedBufferIsReusedBeforeAllocating(t *testing.T) {
	created := 0
	p := New(countingCreate(&created, 100, 20), 3)

	first, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	first.Release()

	second, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if created != 1 {
		t.Errorf("released buffer must be reused, created %d buffers", created)
	}
	if first != second {
		t.Error("release then acquire must return the same buffer")
	}
}

// A buffer handed out stays the compositor's until its release: a
// reused buffer is as busy as a fresh one, so the next Acquire never
// returns the buffer on screen (#220).
func TestAcquireNeverHandsOutAHeldBuffer(t *testing.T) {
	created := 0
	p := New(countingCreate(&created, 100, 20), 3)
	first, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	first.Release()
	reused, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if reused != first || !reused.Busy() {
		t.Fatalf("reused buffer busy = %v, want the released buffer marked busy again", reused.Busy())
	}
	next, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if next == reused {
		t.Error("Acquire handed out the buffer the compositor still holds")
	}
}

func TestCreateErrorIsReturnedVerbatim(t *testing.T) {
	want := errors.New("shm pool exploded")
	p := New(func() (*Buffer, error) { return nil, want }, 2)

	b, err := p.Acquire()
	if !errors.Is(err, want) {
		t.Errorf("want the create error, got %v", err)
	}
	if b != nil {
		t.Error("failed create must not return a buffer")
	}
}

func TestResizeRebuildsAtNewSize(t *testing.T) {
	created := 0
	create := countingCreate(&created, 100, 20)
	p := New(create, 3)

	a, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	b, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	a.Release()

	old := map[*Buffer]bool{a: true, b: true}

	p.Resize(countingCreate(&created, 200, 40), KeepContent)

	got, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if old[got] {
		t.Error("resize must not hand out a pre-resize buffer")
	}
	if created != 3 {
		t.Errorf("resize must allocate through the new create, created %d", created)
	}
	if got.Width != 200 || got.Height != 40 {
		t.Errorf("resized buffer has size %dx%d, want 200x40", got.Width, got.Height)
	}
	// a was released and is disposed; b was still held by the
	// compositor: dropped from rotation, but kept alive for its release
	// event in the retired list.
	if !a.freed {
		t.Error("released buffer must be disposed by resize")
	}
	if b.Data == nil {
		t.Error("held buffer must keep its storage until the compositor releases it")
	}
	if len(p.retired) != 1 || p.retired[0] != b {
		t.Errorf("held buffer must wait in the retired list, got %d entries", len(p.retired))
	}
}

// TestResizePreservesHandedOutBuffers pins the resize handshake: a
// buffer the compositor still holds keeps its identity (and its arena
// slot) across the resize, and its release - not the resize - is what
// returns the storage.
func TestResizePreservesHandedOutBuffers(t *testing.T) {
	t.Setenv(xdg.RuntimeDirEnv, t.TempDir())
	arena := NewArena(nil)
	defer arena.Close()

	p := New(arenaBuffer(arena, 100, 20), 3)

	held, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if arena.Live() != 1 {
		t.Fatalf("arena live = %d, want 1", arena.Live())
	}

	p.Resize(arenaBuffer(arena, 200, 40), KeepContent)
	if held.Data == nil {
		t.Fatal("resize must preserve a handed-out buffer's storage")
	}
	if arena.Live() != 1 {
		t.Errorf("arena live = %d, want 1 while the compositor holds the buffer", arena.Live())
	}
	if got, err := p.Acquire(); err != nil || got == held {
		t.Fatalf("acquire after resize = %v, %v; want a fresh buffer", got, err)
	}

	// The compositor's release lands after the resize: the buffer
	// retires out of the retired list and its slot rejoins the arena.
	held.Release()
	if arena.Live() != 1 {
		t.Errorf("arena live = %d, want 1 (only the post-resize buffer)", arena.Live())
	}
	if len(p.retired) != 0 {
		t.Errorf("released buffer must leave the retired list, %d left", len(p.retired))
	}
	if p.Pending() != 1 {
		t.Errorf("pending = %d, want 1", p.Pending())
	}
}

// TestRetiredCapDropsOldest pins the pending cap: resize storms must
// not stack unbounded held buffers. Beyond the capacity the oldest
// frame's buffer is dropped instead of allocating more pending slots.
func TestRetiredCapDropsOldest(t *testing.T) {
	created := 0
	p := New(countingCreate(&created, 100, 20), 2)

	var generations [][]*Buffer
	for range 4 {
		var gen []*Buffer
		for range 2 { // fill the pool: every buffer busy
			b, err := p.Acquire()
			if err != nil {
				t.Fatal(err)
			}
			gen = append(gen, b)
		}
		generations = append(generations, gen)
		p.Resize(countingCreate(&created, 100, 20), KeepContent) // all busy -> all preserved
		if len(p.retired) > p.capacity {
			t.Fatalf("retired = %d, must stay capped at %d", len(p.retired), p.capacity)
		}
	}
	// Four resize rounds stacked three generations beyond the cap of 2:
	// the oldest buffers must be gone, the newest kept.
	if len(p.retired) != p.capacity {
		t.Fatalf("retired = %d, want %d after cap", len(p.retired), p.capacity)
	}
	var dropped []*Buffer
	dropped = append(dropped, generations[0]...)
	dropped = append(dropped, generations[1]...)
	dropped = append(dropped, generations[2]...)
	for _, b := range dropped {
		for _, r := range p.retired {
			if r == b {
				t.Error("cap must drop the oldest pending buffers first")
			}
		}
	}
	for _, r := range p.retired {
		if r != generations[3][0] && r != generations[3][1] {
			t.Error("cap must keep the newest pending buffers")
		}
	}
	// Dropped buffers are dead: releasing them must not resurrect or
	// double-return anything.
	generations[0][0].Release()
	if len(p.retired) != p.capacity {
		t.Errorf("dropped buffer release must not touch the pool, retired = %d", len(p.retired))
	}
}

// TestPoolNeverGrowsPastCapacity pins the unbounded-growth guard: while
// the compositor holds every buffer, Acquire reports ErrBusy instead of
// allocating pending buffers beyond the cap.
func TestPoolNeverGrowsPastCapacity(t *testing.T) {
	created := 0
	p := New(countingCreate(&created, 100, 20), 3)

	for range 3 {
		if _, err := p.Acquire(); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 50 {
		b, err := p.Acquire()
		if !errors.Is(err, ErrBusy) {
			t.Fatalf("acquire %d: want ErrBusy with every buffer pending, got %v", i, err)
		}
		if b != nil {
			t.Fatal("ErrBusy must not return a buffer")
		}
	}
	if created != 3 || p.Pending() != 3 {
		t.Errorf("pending buffers stacked: created %d, pending %d, want 3/3", created, p.Pending())
	}
}

// TestPoolCloseReturnsSlots pins teardown: a closed pool hands out
// nothing, and released buffers are all gone from tracking.
func TestPoolCloseReturnsSlots(t *testing.T) {
	p := New(countingCreate(new(int), 100, 20), 3)
	a, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	b, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	a.Release() // a free, b held

	p.Close()
	if p.Pending() != 1 {
		t.Errorf("pending = %d, want the one held buffer", p.Pending())
	}
	if _, err := p.Acquire(); !errors.Is(err, ErrClosed) {
		t.Errorf("acquire on closed pool = %v, want ErrClosed", err)
	}
	b.Release()
	if p.Pending() != 0 {
		t.Errorf("pending = %d after release, want 0", p.Pending())
	}
}

// A closed pool's held buffers keep their slots until the compositor
// releases them or, once it has processed the surface's destruction,
// Reclaim gives up on the release: every slot returns to the arena and
// nothing is left tracked. A buffer whose release already landed is not
// returned twice.
func TestReclaimReturnsWhatTheDestroyedSurfaceHeld(t *testing.T) {
	t.Setenv(xdg.RuntimeDirEnv, t.TempDir())
	arena := NewArena(nil)
	defer arena.Close()
	p := New(arenaBuffer(arena, 100, 20), 3)
	var held []*Buffer
	for range 3 {
		b, err := p.Acquire()
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, b)
	}
	held[0].Release()
	p.Close()
	held[1].Release()
	if arena.Live() != 1 || p.Pending() != 1 {
		t.Fatalf("after close and one late release: live %d, pending %d, want the one unreleased buffer", arena.Live(), p.Pending())
	}
	p.Reclaim()
	if arena.Live() != 0 || p.Pending() != 0 {
		t.Errorf("after Reclaim: live %d, pending %d, want 0/0", arena.Live(), p.Pending())
	}
	p.Reclaim()
	if arena.Live() != 0 {
		t.Errorf("a second Reclaim changed the arena: live %d", arena.Live())
	}
}

// TestRetiredSweepFreesSlotsForReuse checks that released pre-resize
// buffers retire at the next acquire, so their slots serve the new size
// instead of the arena growing.
func TestRetiredSweepFreesSlotsForReuse(t *testing.T) {
	t.Setenv(xdg.RuntimeDirEnv, t.TempDir())
	arena := NewArena(nil)
	defer arena.Close()

	created := 0
	size := 100
	p := New(func() (*Buffer, error) {
		created++
		return arena.Acquire(size, 20, 1)
	}, 3)

	for range 3 { // fill the pool at 100x20
		if _, err := p.Acquire(); err != nil {
			t.Fatal(err)
		}
	}
	first := arena.Size()
	size = 60 // shrink: old slots are big enough to be reused
	p.Resize(func() (*Buffer, error) {
		created++
		return arena.Acquire(size, 20, 1)
	}, KeepContent)
	for _, b := range slices.Clone(p.retired) {
		b.Release() // compositor returns everything: slots retire eagerly
	}
	for range 3 {
		if _, err := p.Acquire(); err != nil {
			t.Fatal(err)
		}
	}
	if got := arena.Size(); got != first {
		t.Errorf("arena grew to %d bytes on shrink-and-reuse, want %d (freed slots must be reused)", got, first)
	}
	if arena.Live() != 3 {
		t.Errorf("arena live = %d, want 3", arena.Live())
	}
	if created != 6 {
		t.Errorf("created %d buffers, want 6 (two sizes x 3 pool slots)", created)
	}
}

func TestStride(t *testing.T) {
	if got := render.Stride(800); got != 3200 {
		t.Errorf("Stride(800) = %d, want 3200", got)
	}
	if got := render.Stride(0); got != 0 {
		t.Errorf("Stride(0) = %d, want 0", got)
	}
}

func TestFreshBufferIsFullyStale(t *testing.T) {
	b := newTestBuffer(100, 40)
	if got := b.Stale.Rects(); len(got) != 1 || got[0] != (render.Rect{W: 100, H: 40}) {
		t.Errorf("fresh buffer stale = %+v, want the full buffer", got)
	}
}

func TestPresentedMovesDamageToOtherBuffers(t *testing.T) {
	created := 0
	p := New(countingCreate(&created, 100, 40), 3)

	a, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if got := a.Stale.Rects(); len(got) != 1 || got[0] != (render.Rect{W: 100, H: 40}) {
		t.Fatalf("fresh buffer stale = %+v, want full", got)
	}
	// Committing a frame through a fully stale buffer changes only the
	// changed region; the initialization paint must not leak into other
	// buffers' staleness.
	first := RegionOf(render.Rect{X: 10, Y: 0, W: 20, H: 40})
	p.Presented(a, &first)
	if !a.Stale.Empty() {
		t.Errorf("presented buffer stale = %+v, want empty", a.Stale)
	}

	b, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	missed := RegionOf(render.Rect{X: 60, Y: 0, W: 10, H: 40})
	p.Presented(b, &missed)

	// Re-acquiring a now carries the change missed while b was on
	// screen; the first region does not apply, a was the screen then.
	a.Release()
	a2, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if a2 != a {
		t.Fatal("released buffer was not reused")
	}
	want := render.Rect{X: 60, Y: 0, W: 10, H: 40}
	if got := a2.Stale.Rects(); len(got) != 1 || got[0] != want {
		t.Errorf("rotated buffer stale = %+v, want the missed region %+v", got, want)
	}

	// Re-presenting clears only the presented buffer.
	p.Presented(a2, &missed)
	if !a2.Stale.Empty() {
		t.Errorf("presented buffer stale = %+v, want empty", a2.Stale)
	}
	if got := b.Stale.Rects(); len(got) != 1 || got[0] != want {
		t.Errorf("other buffer stale = %+v, want %+v", got, want)
	}
}

func TestCopyForwardCopiesOnlyTheStaleRects(t *testing.T) {
	created := 0
	p := New(countingCreate(&created, 100, 200), 3)
	a, _ := p.Acquire()
	b, _ := p.Acquire()
	for i := range a.Data {
		a.Data[i] = 7
	}
	var changed Region
	top, bottom := render.Rect{W: 100, H: 8}, render.Rect{Y: 192, W: 100, H: 8}
	changed.Add(top)
	changed.Add(bottom)
	p.Presented(a, &changed)
	b.Stale = changed
	if from := p.CopyForward(b); from != nil {
		t.Fatalf("shared memory asked to carry from %p", from)
	}
	if got, want := p.CopiedPixels(), 2*100*8; got != want {
		t.Errorf("copied %d pixels, want the two strips' %d", got, want)
	}
	if !b.Stale.Empty() {
		t.Errorf("stale %+v after the copy", b.Stale.Rects())
	}
	if b.Data[0] != 7 || b.Data[191*b.Stride] != 0 || b.Data[192*b.Stride] != 7 {
		t.Error("the copy did not land in the strips alone")
	}
}

func TestRegionKeepsThinFarStripsApart(t *testing.T) {
	var g Region
	top, bottom := render.Rect{W: 1000, H: 8}, render.Rect{Y: 992, W: 1000, H: 8}
	g.Add(top)
	g.Add(bottom)
	if got := g.Rects(); len(got) != 2 {
		t.Errorf("rects %+v, want the strips apart", got)
	}
	if got := g.Area(); got != 16000 {
		t.Errorf("area %d, want 16000", got)
	}
}

func TestRegionMergesNearRects(t *testing.T) {
	for name, rects := range map[string][]render.Rect{
		"overlapping": {{X: 0, W: 40, H: 30}, {X: 20, W: 40, H: 30}},
		"neighbours":  {{X: 0, W: 40, H: 30}, {X: 50, W: 40, H: 30}},
	} {
		var g Region
		for _, r := range rects {
			g.Add(r)
		}
		if got := g.Rects(); len(got) != 1 {
			t.Errorf("%s: %v, want one rect", name, got)
		}
	}
}

func TestRegionIsBoundedAndCoversEverything(t *testing.T) {
	var g Region
	var rects []render.Rect
	for i := range 40 {
		r := render.Rect{X: i * 100, Y: i * 100, W: 5, H: 5}
		rects = append(rects, r)
		g.Add(r)
	}
	got := g.Rects()
	if len(got) > maxRegionRects {
		t.Errorf("%d rects, want at most %d", len(got), maxRegionRects)
	}
	for _, want := range rects {
		covered := false
		for _, r := range got {
			covered = covered || r.Intersect(want) == want
		}
		if !covered {
			t.Errorf("%v is in no rect of %v", want, got)
		}
	}
}

func TestPresentedEmptyRegionIsNoop(t *testing.T) {
	created := 0
	p := New(countingCreate(&created, 50, 20), 2)
	a, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	a.Stale.Clear()
	p.Presented(a, &Region{})
	if !a.Stale.Empty() {
		t.Error("empty present must not touch staleness")
	}
}

func TestAcquireRejectsBadGeometry(t *testing.T) {
	a := NewArena(nil)
	t.Cleanup(func() { _ = a.Close() })
	t.Run("zero and negative sizes", func(t *testing.T) {
		if _, err := a.Acquire(0, 10, 1); err == nil {
			t.Error("zero width must error before touching shm")
		}
		if _, err := a.Acquire(10, -5, 1); err == nil {
			t.Error("negative height must error before touching shm")
		}
	})

	t.Run("scale below one", func(t *testing.T) {
		if _, err := a.Acquire(10, 10, 0); err == nil {
			t.Error("scale 0 must error before touching shm")
		}
	})
}

// The pool remembers the buffer presented last until a resize, and
// CopyRect copies just its rect's rows (#395).
func TestFrontAndCopyRect(t *testing.T) {
	var made []*Buffer
	p := New(func() (*Buffer, error) {
		b := newTestBuffer(4, 3)
		made = append(made, b)
		return b, nil
	}, 3)
	a, _ := p.Acquire()
	if p.Front() != nil {
		t.Fatal("a front before any present")
	}
	for i := range a.Data {
		a.Data[i] = 7
	}
	all := RegionOf(render.Rect{W: 4, H: 3})
	p.Presented(a, &all)
	if p.Front() != a {
		t.Fatal("the presented buffer is not the front")
	}
	b, _ := p.Acquire()
	CopyRect(b, a, render.Rect{X: 1, Y: 1, W: 2, H: 1})
	for y := range 3 {
		for x := range 4 {
			want := byte(0)
			if y == 1 && x >= 1 && x < 3 {
				want = 7
			}
			if got := b.Data[y*b.Stride+x*4]; got != want {
				t.Errorf("(%d,%d) = %d, want %d", x, y, got, want)
			}
		}
	}
	p.Resize(p.create, KeepContent)
	if p.Front() != nil {
		t.Error("the front survived a resize")
	}
}

// A pool that stopped needing its spares frees them: Trim keeps the
// front, buffers the compositor holds, and any Acquire handed out
// since the previous Trim, and the pool allocates again on demand.
func TestTrimFreesSparesNoFrameUsed(t *testing.T) {
	created := 0
	p := New(countingCreate(&created, 100, 20), 3)
	var bufs []*Buffer
	for range 3 {
		b, err := p.Acquire()
		if err != nil {
			t.Fatal(err)
		}
		bufs = append(bufs, b)
	}
	front, spare, held := bufs[0], bufs[1], bufs[2]
	all := RegionOf(render.Rect{W: 100, H: 20})
	p.Presented(front, &all)
	front.Release()
	spare.Release()

	p.Trim(NoReserve)
	if n, _ := p.Footprint(); n != 3 {
		t.Fatalf("the first Trim freed buffers frames had just used: %d left, want 3", n)
	}
	p.Trim(NoReserve)
	if n, bytes := p.Footprint(); n != 2 || bytes != 2*100*20*4 {
		t.Errorf("Trim kept %d buffers of %d bytes, want the front and the held one", n, bytes)
	}
	if got, err := p.Acquire(); err != nil || got != front {
		t.Errorf("Acquire after Trim = %p, %v, want the kept front %p", got, err, front)
	}
	front.Release()
	held.Release()
	p.Trim(NoReserve)
	if n, _ := p.Footprint(); n != 1 || p.Spares(NoReserve) {
		t.Errorf("an idle pool kept %d buffers, want only the front, which a frame just used", n)
	}
	if _, err := p.Acquire(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Acquire(); err != nil || created != 4 {
		t.Errorf("a trimmed pool allocated %d buffers in all (%v), want a fresh spare on demand", created, err)
	}
}

func TestTrimKeepsTheSpareItReserves(t *testing.T) {
	p := New(countingCreate(new(int), 100, 20), 3)
	var bufs []*Buffer
	for range 3 {
		b, _ := p.Acquire()
		bufs = append(bufs, b)
	}
	p.Presented(bufs[2], &Region{})
	bufs[0].Release()
	bufs[1].Release()
	for range 2 {
		p.Trim(OneSpare)
	}
	if n, _ := p.Footprint(); n != 2 || p.Spares(OneSpare) || !p.Spares(NoReserve) {
		t.Errorf("a reserving Trim kept %d buffers, want the front and one spare", n)
	}
	p.Trim(NoReserve)
	if n, _ := p.Footprint(); n != 1 || p.Spares(NoReserve) {
		t.Errorf("Trim kept %d buffers, want the front alone", n)
	}
}

func TestPrepareHoldsThePendingSpareAheadOfTheFrame(t *testing.T) {
	var made []*Buffer
	create := func() (*Buffer, error) {
		b := newTestBuffer(10, 10)
		b.pending = len(made) > 0
		made = append(made, b)
		return b, nil
	}
	p := New(create, 3)
	if err := p.Prepare(); err != nil || len(made) != 0 {
		t.Fatalf("an empty pool prepared %d buffers (%v), want none: it has no frame yet", len(made), err)
	}
	front, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Prepare(); err != nil || len(made) != 2 {
		t.Fatalf("prepared %d buffers in all (%v), want the spare", len(made), err)
	}
	if err := p.Prepare(); err != nil || len(made) != 2 {
		t.Fatalf("a second Prepare made %d buffers in all (%v), want no third", len(made), err)
	}
	spare := made[1]
	spare.pending = false
	spare.Release()
	got, err := p.Acquire()
	if err != nil || got != spare {
		t.Fatalf("next frame took %p, %v, want the prepared spare %p", got, err, spare)
	}
	if p.Deferrals() != 0 {
		t.Errorf("%d deferrals with the spare prepared, want 0", p.Deferrals())
	}
	if front.busy && len(p.buffers) != 2 {
		t.Errorf("pool holds %d buffers", len(p.buffers))
	}
}

// The first buffer of a new size keeps the last frame's pixels at their
// origin, copied from the buffer presented last, and is left stale only
// in the bands the window grew by; a shrink leaves it stale nowhere.
func TestAResizedBufferKeepsTheLastFramesPixels(t *testing.T) {
	created := 0
	p := New(countingCreate(&created, 100, 50), 2)
	a, _ := p.Acquire()
	for i := range a.Data {
		a.Data[i] = 9
	}
	p.Presented(a, &Region{})
	p.Resize(countingCreate(&created, 120, 60), KeepContent)
	if !a.pinned || a.freed && a.arena != nil {
		t.Fatal("the last frame's buffer was not kept for the copy")
	}
	b, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if from := p.CopyForward(b); from != nil {
		t.Fatalf("shared memory asked to carry from %p", from)
	}
	if b.Data[0] != 9 || b.Data[49*b.Stride+99*4] != 9 || b.Data[49*b.Stride+100*4] != 0 || b.Data[50*b.Stride] != 0 {
		t.Error("the copy did not keep the old size's pixels at the origin alone")
	}
	stale := b.Stale.Rects()
	if b.Stale.Area() != 120*60-100*50 || slices.ContainsFunc(stale, func(r render.Rect) bool { return !r.Intersect(render.Rect{W: 100, H: 50}).Empty() }) {
		t.Errorf("stale %+v, want the bands past 100x50 alone", stale)
	}
	if a.pinned || p.prior != nil {
		t.Error("the copy left the last frame's buffer pinned")
	}

	p.Presented(b, &Region{})
	p.Resize(countingCreate(&created, 80, 40), KeepContent)
	c, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	p.CopyForward(c)
	if !c.Stale.Empty() || c.Data[39*c.Stride+79*4] != 9 {
		t.Errorf("a shrink left stale %+v, want nothing and the pixels kept", c.Stale.Rects())
	}
}

// A buffer the compositor releases while it is pinned for the copy keeps
// its storage until the copy is done, and then goes.
func TestAPinnedBufferOutlivesItsRelease(t *testing.T) {
	a := New(countingCreate(new(int), 10, 10), 2)
	b, _ := a.Acquire()
	a.Presented(b, &Region{})
	a.Resize(countingCreate(new(int), 12, 12), KeepContent)
	b.Release()
	if b.Data == nil || !b.pinned {
		t.Fatal("a release dropped the pinned buffer before the copy")
	}
	c, _ := a.Acquire()
	a.CopyForward(c)
	if b.pinned || slices.Contains(a.retired, b) {
		t.Error("the copy left the released buffer pinned or retired")
	}
}

// Two thin bands crossing, at a corner or in the middle, cover their own
// pixels, not the box around them.
func TestRegionKeepsCrossingBandsApart(t *testing.T) {
	var g Region
	right, bottom := render.Rect{X: 990, W: 10, H: 800}, render.Rect{Y: 790, W: 1000, H: 10}
	g.Add(right)
	g.Add(bottom)
	if got, want := g.Area(), 10*800+990*10; got != want {
		t.Errorf("crossing bands cover %d px, want their own %d", got, want)
	}
	var cross Region
	cross.Add(render.Rect{Y: 45, W: 100, H: 10})
	cross.Add(render.Rect{X: 45, W: 10, H: 100})
	if got, want := cross.Area(), 100*10+2*45*10; got != want {
		t.Errorf("a cross covers %d px in %v, want its own %d", got, cross.Rects(), want)
	}
	for _, p := range [][2]int{{995, 0}, {0, 795}, {995, 795}} {
		if !slices.ContainsFunc(g.Rects(), func(r render.Rect) bool { return r.Contains(p[0], p[1]) }) {
			t.Errorf("the region misses %v", p)
		}
	}
}

// After a resize the moves a shared-memory frame makes copy within its
// own buffer, which keeps the last size's pixels; before any frame they
// have nothing to copy from, and once one is presented, the front.
func TestMovesAfterAResizeCopyWithinTheKeptBuffer(t *testing.T) {
	p := New(countingCreate(new(int), 40, 30), 2)
	a, _ := p.Acquire()
	if got := p.MoveSource(a); got != nil {
		t.Errorf("before any present moves copy from %p, want nothing", got)
	}
	p.Presented(a, &Region{})
	p.Resize(countingCreate(new(int), 50, 30), KeepContent)
	b, _ := p.Acquire()
	if got := p.MoveSource(b); got != b {
		t.Errorf("after a resize moves copy from %p, want the new buffer %p", got, b)
	}
	if got := Carried(b, a); got != (render.Rect{W: 40, H: 30}) {
		t.Errorf("a carry from the last size holds %v, want 40x30", got)
	}
	p.CopyForward(b)
	p.Presented(b, &Region{})
	c, _ := p.Acquire()
	if got := p.MoveSource(c); got != b {
		t.Errorf("after a present moves copy from %p, want the front %p", got, b)
	}
}

func targetCreate(w, h int) func() (*Buffer, error) {
	return func() (*Buffer, error) {
		return &Buffer{Width: w, Height: h, Scale: 1, Stale: RegionOf(render.Rect{W: w, H: h}), Target: &gpu.Target{}}, nil
	}
}

func TestAResizedTargetCarriesTheLastSizesTarget(t *testing.T) {
	p := New(targetCreate(40, 30), 3)
	a, _ := p.Acquire()
	p.Presented(a, &Region{})
	p.Resize(targetCreate(50, 30), KeepContent)
	b, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	if got := p.MoveSource(b); got != a {
		t.Errorf("moves after a resize copy from %p, want the last size's target %p", got, a)
	}
	from := p.CopyForward(b)
	if from != a {
		t.Fatalf("the first target of the new size carries from %p, want the last size's %p", from, a)
	}
	if got := Carried(b, from); got != (render.Rect{W: 40, H: 30}) {
		t.Errorf("the carry holds %v, want the 40x30 both share", got)
	}
	if !a.pinned {
		t.Error("the carried target was not pinned for the frames reading it")
	}
	p.Presented(b, &Region{})
	c, _ := p.Acquire()
	p.Presented(c, &Region{})
	if a.pinned || p.prior != nil {
		t.Error("the carried target stayed pinned past the two presents its copy reads it in")
	}
}

func TestADroppedContentCarriesNothing(t *testing.T) {
	for name, create := range map[string]func(w, h int) func() (*Buffer, error){
		"shared memory": func(w, h int) func() (*Buffer, error) { return countingCreate(new(int), w, h) },
		"GPU targets":   targetCreate,
	} {
		t.Run(name, func(t *testing.T) {
			p := New(create(40, 30), 3)
			a, _ := p.Acquire()
			p.Presented(a, &Region{})
			p.Resize(create(80, 60), DropContent)
			if a.pinned || p.prior != nil {
				t.Fatal("a dropped content pinned the last frame")
			}
			b, _ := p.Acquire()
			if from := p.CopyForward(b); from != nil {
				t.Errorf("a dropped content carries from %p", from)
			}
			if p.MoveSource(b) != nil {
				t.Error("a dropped content leaves moves a source")
			}
			if got, want := b.Stale.Area(), 80*60; got != want || p.CopiedPixels() != 0 {
				t.Errorf("stale %d px after %d copied, want all %d and none copied", got, p.CopiedPixels(), want)
			}
		})
	}
}

// dragWindow drives a pool over a session arena as a window's frames do
// through an edge drag: a configure resizes the pool, the frame takes a
// buffer, keeps what the last frame showed and commits it, readying a
// spare when it animates, and the compositor hands a buffer back once it
// holds hold newer ones.
type dragWindow struct {
	a     *Arena
	p     *Pool
	held  []*Buffer
	hold  int
	spare bool
	w, h  int
	most  int
}

func (d *dragWindow) frame(t *testing.T, w, h int) (resizes int) {
	t.Helper()
	before := d.a.Resizes()
	if w != d.w || h != d.h {
		d.p.Resize(arenaBuffer(d.a, w, h), KeepContent)
		d.w, d.h = w, h
	}
	b, err := d.p.Acquire()
	if err != nil {
		t.Fatalf("acquire at %dx%d: %v", w, h, err)
	}
	d.most = max(d.most, b.Stride*b.Height)
	d.p.CopyForward(b)
	d.held = append(d.held, b)
	for len(d.held) > d.hold {
		d.held[0].Release()
		d.held = d.held[1:]
	}
	d.p.Presented(b, &Region{})
	if d.spare {
		if err := d.p.Prepare(); err != nil {
			t.Fatal(err)
		}
	}
	return d.a.Resizes() - before
}

// An edge drag within the sizes a window has held grows its session pool
// by not one wl_shm_pool.resize, whether the compositor hands buffers
// back at once or holds them a frame or two; a drag past them grows it
// geometrically, a couple of times for more than twice the pixels, and
// the pool stays within twice what the drag holds at once.
func TestAnEdgeDragResizesThePoolOnlyPastTheSizesItHeld(t *testing.T) {
	for _, tc := range []struct {
		name  string
		hold  int
		spare bool
	}{
		{"released at once", 0, false},
		{"held a frame", 1, false},
		{"held a frame beside a spare", 1, true},
		{"held two frames", 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := NewArena(nil)
			t.Cleanup(func() { _ = a.Close() })
			d := &dragWindow{a: a, p: New(arenaBuffer(a, 2880, 1800), 3), hold: tc.hold, spare: tc.spare, w: 2880, h: 1800}
			for range 3 {
				d.frame(t, 2880, 1800)
			}
			within := func(name string, w, h int) {
				t.Helper()
				for i := range 60 {
					step := min(i, 59-i) + 1
					if n := d.frame(t, w-24*step, h-16*step); n != 0 {
						t.Errorf("%s frame %d at %dx%d resized the pool %d times, want none", name, i, d.w, d.h, n)
					}
				}
			}
			within("a drag within the first size", 2880, 1800)
			grown := 0
			for i := range 60 {
				grown += d.frame(t, 2880+24*i, 1800+16*i)
			}
			if grown < 1 || grown > 2 {
				t.Errorf("a drag to %dx%d resized the pool %d times, want once or twice", d.w, d.h, grown)
			}
			within("a drag within the grown size", d.w, d.h)
			if limit := 2 * (tc.hold + 2) * d.most; a.Size() > limit {
				t.Errorf("the pool holds %d bytes, want at most %d: twice the %d buffers of %d bytes the drag holds at once", a.Size(), limit, tc.hold+2, d.most)
			}
		})
	}
}

// The first buffer of a window's new size fits in its session pool beside
// the one the resize keeps, though that was the only buffer the window
// had drawn.
func TestTheFirstBufferOfANewSizeFitsBesideTheLastOne(t *testing.T) {
	a := NewArena(nil)
	t.Cleanup(func() { _ = a.Close() })
	p := New(arenaBuffer(a, 1902, 1062), 2)
	b, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	p.Presented(b, &Region{})
	p.Resize(arenaBuffer(a, 946, 1062), KeepContent)
	c, err := p.Acquire()
	if err != nil {
		t.Fatal(err)
	}
	p.CopyForward(c)
	if n := a.Resizes(); n != 0 {
		t.Errorf("the first buffer of the new size resized the pool %d times, want none", n)
	}
}

// The buffer a resize keeps gives its slot back to the session pool once
// the first buffer of the new size has copied it: then, if the compositor
// released it already, else at its release.
func TestAKeptBufferGivesItsSlotBackOnceCopied(t *testing.T) {
	for _, released := range []bool{true, false} {
		a := NewArena(nil)
		p := New(arenaBuffer(a, 100, 50), 2)
		b, err := p.Acquire()
		if err != nil {
			t.Fatal(err)
		}
		p.Presented(b, &Region{})
		if released {
			b.Release()
		}
		p.Resize(arenaBuffer(a, 120, 60), KeepContent)
		c, err := p.Acquire()
		if err != nil {
			t.Fatal(err)
		}
		p.CopyForward(c)
		want := 1
		if !released {
			want = 2
		}
		if got := a.Live(); got != want {
			t.Errorf("released %v: %d slots live once the copy is done, want %d", released, got, want)
		}
		if !released {
			b.Release()
			if got := a.Live(); got != 1 {
				t.Errorf("%d slots live once the compositor released the kept buffer, want 1", got)
			}
		}
		_ = a.Close()
	}
}

func storedCreate(content, storage Size) func() (*Buffer, error) {
	return func() (*Buffer, error) {
		return &Buffer{Width: content.W, Height: content.H, Storage: storage, Scale: 1, Stale: RegionOf(render.Rect{W: content.W, H: content.H}), Target: &gpu.Target{}}, nil
	}
}

func TestReshapeKeepsBuffersWhoseStorageHoldsTheContent(t *testing.T) {
	p := New(storedCreate(Size{W: 300, H: 200}, Size{W: 512, H: 256}), SurfaceBuffers)
	a, _ := p.Acquire()
	b, _ := p.Acquire()
	p.Presented(a, &Region{})
	p.Presented(b, &Region{})
	if !p.Reshape(Size{W: 310, H: 190}) {
		t.Fatal("a pool whose storage holds the new content did not reshape")
	}
	if a.Width != 310 || a.Height != 190 || b.Width != 310 || b.Height != 190 {
		t.Errorf("reshaped to %dx%d and %dx%d, want 310x190", a.Width, a.Height, b.Width, b.Height)
	}
	if got, want := b.Stale.Area(), 10*190; got != want {
		t.Errorf("the front is stale in %d px after the reshape, want the %d px band it grew by", got, want)
	}
	if p.Front() != nil {
		t.Error("the front still counts as the screen's with a band it never drew")
	}
	if !a.Cropped() {
		t.Error("a buffer showing a corner of its storage does not report it")
	}
	if p.Reshape(Size{W: 513, H: 190}) {
		t.Error("a pool reshaped past its storage")
	}
	if a.Width != 310 {
		t.Error("a refused reshape changed the buffers")
	}
	shm := New(countingCreate(new(int), 300, 200), SurfaceBuffers)
	if _, err := shm.Acquire(); err != nil {
		t.Fatal(err)
	}
	if shm.Reshape(Size{W: 200, H: 100}) {
		t.Error("shared memory reshaped, whose stride is its width")
	}
}
