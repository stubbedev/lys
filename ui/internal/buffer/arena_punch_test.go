package buffer

import (
	"testing"

	"golang.org/x/sys/unix"
)

func allocatedPages(t *testing.T, a *Arena) int {
	t.Helper()
	var st unix.Stat_t
	if err := unix.Fstat(int(a.file.Fd()), &st); err != nil {
		t.Fatalf("fstat pool: %v", err)
	}
	return int(st.Blocks*512) / unix.Getpagesize()
}

func filled(t *testing.T, a *Arena, w, h int) *Buffer {
	t.Helper()
	b, err := a.Acquire(w, h, 1)
	if err != nil {
		t.Fatalf("acquire %dx%d: %v", w, h, err)
	}
	for i := range b.Data {
		b.Data[i] = 0xff
	}
	a.awaitPrefault()
	return b
}

func idle(a *Arena) {
	for range trimAge {
		a.Trim()
	}
}

func TestRetireLeavesTheFreedSlotForTrim(t *testing.T) {
	a := NewArena(nil)
	t.Cleanup(func() { _ = a.Close() })
	w := unix.Getpagesize() / 4
	b := filled(t, a, w, 8)
	if got := allocatedPages(t, a); got != 16 {
		t.Fatalf("allocated pages = %d with the buffer drawn, want its 8 and the 8 of headroom the growth populated", got)
	}
	Cancel(b)
	if a.punches != 0 {
		t.Errorf("retire punched %d times, want none: a resize frees slots each step", a.punches)
	}
	for range trimAge - 1 {
		a.Trim()
	}
	if a.punches != 0 || allocatedPages(t, a) != 16 {
		t.Errorf("a Trim within %d intervals of the free punched %d times", trimAge, a.punches)
	}
	a.Trim()
	if got := allocatedPages(t, a); got != 0 {
		t.Errorf("allocated pages = %d after Trim, want 0: the freed slot stays resident", got)
	}
	if a.Reclaimable() {
		t.Error("a trimmed arena still reports a slot to reclaim")
	}
}

func TestResizeStepsPunchNothing(t *testing.T) {
	a := NewArena(nil)
	t.Cleanup(func() { _ = a.Close() })
	w := 64
	create := func() (*Buffer, error) { return a.Acquire(w, 64, 1) }
	p := New(create, 3)
	for step := range 50 {
		w = 64 + step
		p.Resize(create, KeepContent)
		b, err := p.Acquire()
		if err != nil {
			t.Fatalf("acquire at step %d: %v", step, err)
		}
		b.Release()
	}
	if a.punches != 0 {
		t.Errorf("50 resize steps made %d fallocate calls, want 0", a.punches)
	}
	p.Close()
	if !a.Reclaimable() {
		t.Error("the freed slots are not left for Trim")
	}
	idle(a)
	if a.punches == 0 || a.Reclaimable() {
		t.Errorf("Trim made %d fallocate calls, reclaimable %v: want the free ranges punched", a.punches, a.Reclaimable())
	}
}

func TestReusedPunchedSlotIsZeroAndUsable(t *testing.T) {
	a := NewArena(nil)
	t.Cleanup(func() { _ = a.Close() })
	w := unix.Getpagesize() / 4
	Cancel(filled(t, a, w, 8))
	idle(a)
	size := a.Size()
	b, err := a.Acquire(w, 8, 1)
	if err != nil {
		t.Fatalf("reacquire: %v", err)
	}
	if b.slot.offset != 0 || a.Size() != size {
		t.Fatalf("reacquire took offset %d with pool size %d, want the punched slot reused", b.slot.offset, a.Size())
	}
	for i, v := range b.Data {
		if v != 0 {
			t.Fatalf("reused slot byte %d = %#x, want 0", i, v)
		}
	}
	for i := range b.Data {
		b.Data[i] = byte(i)
	}
	for i, v := range b.Data {
		if v != byte(i) {
			t.Fatalf("reused slot byte %d = %#x after write, want %#x", i, v, byte(i))
		}
	}
	if got := allocatedPages(t, a); got != 8 {
		t.Errorf("allocated pages = %d after redraw, want 8", got)
	}
	if a.coldTakes != 2 {
		t.Errorf("%d takes populated their slot, want the first and the punched one", a.coldTakes)
	}
}

func TestRetireFreesEveryPageOfASlotBetweenLiveNeighbors(t *testing.T) {
	a := NewArena(nil)
	t.Cleanup(func() { _ = a.Close() })
	w := 3 * unix.Getpagesize() / 8
	first := filled(t, a, w, 1)
	second := filled(t, a, w, 1)
	third := filled(t, a, w, 1)
	idle(a)
	drawn := allocatedPages(t, a)
	Cancel(second)
	idle(a)
	if got := allocatedPages(t, a); got != drawn-2 {
		t.Errorf("allocated pages = %d after freeing a 1.5-page slot between live ones, want %d: a page it shares with a neighbor stays resident", got, drawn-2)
	}
	for _, b := range []*Buffer{first, third} {
		for i, v := range a.mapped.Bytes()[b.slot.offset : b.slot.offset+len(b.Data)] {
			if v != 0xff {
				t.Fatalf("live buffer at %d: byte %d = %#x after its neighbor was freed", b.slot.offset, i, v)
			}
		}
	}
	Cancel(first)
	Cancel(third)
	idle(a)
	if got := allocatedPages(t, a); got != 0 {
		t.Errorf("allocated pages = %d with every slot free, want 0", got)
	}
}

func TestADragUnderTrimsTakesOnlyResidentSlots(t *testing.T) {
	a := NewArena(nil)
	t.Cleanup(func() { _ = a.Close() })
	w := 640
	create := func() (*Buffer, error) { return a.Acquire(w, 400, 1) }
	p := New(create, SurfaceBuffers)
	step := func(i int) {
		w = 640 + 16*i
		p.Resize(create, KeepContent)
		b, err := p.Acquire()
		if err != nil {
			t.Fatalf("acquire at step %d: %v", i, err)
		}
		p.Presented(b, &Region{})
		b.Release()
	}
	for i := range 4 {
		step(i)
	}
	a.awaitPrefault()
	cold, resizes := a.coldTakes, a.resizes
	for i := range 60 {
		step(4 + i)
		if i%10 == 9 {
			a.awaitPrefault()
			a.Trim()
		}
	}
	if a.resizes == resizes {
		t.Fatal("the drag never grew the pool")
	}
	if n := a.coldTakes - cold - (a.resizes - resizes); n != 0 {
		t.Errorf("60 drag steps under trims took %d slots whose pages were not resident besides the growths' own, want 0", n)
	}
	p.Close()
}

func TestTrimPunchesOnlyWhatStayedFreeForTwoIntervals(t *testing.T) {
	a := NewArena(nil)
	t.Cleanup(func() { _ = a.Close() })
	w := unix.Getpagesize() / 4
	early := filled(t, a, w, 8)
	live := filled(t, a, w, 8)
	late := filled(t, a, w, 8)
	idle(a)
	punched := a.punches
	Cancel(early)
	a.Trim()
	Cancel(late)
	a.Trim()
	a.punches -= punched
	if a.punches != 1 {
		t.Fatalf("a Trim punched %d ranges, want the one free for two intervals", a.punches)
	}
	if !a.Reclaimable() {
		t.Error("a slot freed one interval ago was punched")
	}
	a.Trim()
	if a.Reclaimable() {
		t.Error("a slot free for two intervals stayed resident")
	}
	live.refresh()
	for i, v := range live.Data {
		if v != 0xff {
			t.Fatalf("the live buffer's byte %d = %#x after its neighbors were punched", i, v)
		}
	}
}

func grownUnjoined(t *testing.T) (*Arena, *Buffer) {
	t.Helper()
	a := NewArena(nil)
	t.Cleanup(func() { _ = a.Close() })
	b, err := a.Acquire(unix.Getpagesize()/4, 8, 1)
	if err != nil {
		t.Fatal(err)
	}
	if a.prefault == nil {
		t.Fatal("the growth started no worker populating its headroom")
	}
	<-a.prefault.done
	return a, b
}

func TestTrimPunchesTheHeadroomAFinishedWorkerPopulated(t *testing.T) {
	a, _ := grownUnjoined(t)
	idle(a)
	idle(a)
	if a.Reclaimable() {
		t.Error("trims left the headroom resident")
	}
	if got := allocatedPages(t, a); got != 8 {
		t.Errorf("allocated pages = %d after the headroom stayed free through %d trims, want the live buffer's 8", got, 2*trimAge)
	}
}

func TestPurgePunchesEveryFreeSlotAtOnce(t *testing.T) {
	a, b := grownUnjoined(t)
	live, err := a.Acquire(unix.Getpagesize()/4, 8, 1)
	if err != nil {
		t.Fatal(err)
	}
	Cancel(b)
	a.Purge()
	if a.Reclaimable() {
		t.Error("a purge left free slots resident")
	}
	if got := allocatedPages(t, a); got != 8 {
		t.Errorf("allocated pages = %d after a purge, want the live buffer's 8", got)
	}
	Cancel(live)
	a.Purge()
	if got := allocatedPages(t, a); got != 0 {
		t.Errorf("allocated pages = %d after a purge of an empty arena, want 0", got)
	}
}

func TestPollPrefaultTakesOnlyAFinishedWorker(t *testing.T) {
	running := &prefault{s: slot{offset: 0, bytes: 4096}, done: make(chan struct{})}
	a := &Arena{free: []slot{{offset: 0, bytes: 4096}}, prefault: running, trims: 3}
	a.pollPrefault()
	if a.prefault != running || a.free[0].resident {
		t.Fatalf("polling a running worker took it: prefault %v, slot %+v", a.prefault, a.free[0])
	}
	close(running.done)
	a.pollPrefault()
	if a.prefault != nil || !a.free[0].resident || a.free[0].freedAt != 3 {
		t.Errorf("polling a finished worker left prefault %v, slot %+v, want it taken and the slot resident since trim 3", a.prefault, a.free[0])
	}
}

func TestAwaitPrefaultWaitsForTheWorker(t *testing.T) {
	p := &prefault{s: slot{offset: 0, bytes: 4096}, done: make(chan struct{})}
	a := &Arena{free: []slot{{offset: 0, bytes: 4096}, {offset: 8192, bytes: 4096}}, prefault: p}
	go close(p.done)
	a.awaitPrefault()
	if a.prefault != nil || !a.free[0].resident || a.free[1].resident {
		t.Errorf("after the wait prefault %v, slots %+v, want it taken and only the covered slot resident", a.prefault, a.free)
	}
}
