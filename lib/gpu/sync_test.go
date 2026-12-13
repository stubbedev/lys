package gpu

import (
	"errors"
	"image"
	"image/color"
	"slices"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/stubbedev/lys/lib/drm"
	"github.com/stubbedev/lys/lib/fdtest"
	"github.com/stubbedev/lys/lib/fourcc"
	"github.com/stubbedev/lys/lib/gputest"
	"github.com/stubbedev/lys/lib/intconv"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/vk"
	"github.com/stubbedev/lys/lib/waittest"
)

func monotonic() time.Duration {
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_MONOTONIC, &ts); err != nil {
		panic(err)
	}
	return time.Duration(ts.Nano())
}

func syncDevice(t *testing.T) *Device {
	t.Helper()
	d := exportingDevice(t)
	if !d.SyncFiles() {
		t.Skipf("%s has no sync_file semaphores", d.Name())
	}
	return d
}

func heavyPass(t *testing.T, d *Device, tg *Target, units int, last color.RGBA) {
	t.Helper()
	all := image.Rectangle{Max: tg.Size()}
	runPass(t, d, tg, []image.Rectangle{all}, func(p *Pass) {
		p.Clear(render.Color(0xff000000))
		for range units {
			p.FillRect(all, render.Color(0x80000000), Mask{})
		}
		p.FillRect(image.Rect(0, 0, 4, 4), colorOf(last), Mask{})
	})
}

// busyDraws is how many draws over a whole target of busySize keep a GPU
// busy for a while: long enough that the CPU usually hands out the work's
// fence before it finishes, which is what lets a test see a fence that
// does not cover it. Nothing asserts how long it takes.
const (
	busyDraws = 64
	busySize  = 1024
)

type handout struct {
	d     *Device
	fd    int
	since time.Duration
	by    time.Duration
	query int
}

func handedOut(d *Device, fd int, since time.Duration) handout {
	return handout{d: d, fd: fd, since: since, by: monotonic(), query: newestPassQuery(d)}
}

func newestPassQuery(d *Device) int {
	for _, f := range slices.Backward(d.inflight) {
		if f.pass == d.passes {
			return f.query
		}
	}
	if d.passes > 0 && d.done == d.passes {
		return d.doneQuery
	}
	return -1
}

func (h handout) signalled(t testing.TB) (time.Duration, bool) {
	t.Helper()
	at := signalTime(t, h.fd)
	own := at > h.since
	bound := at
	if !own {
		bound = h.by
	}
	end, slack, timed := h.passEnd(t)
	switch {
	case !timed && own:
	case !timed:
		t.Skipf("sync_file %d had signalled when it was handed out, and %s has no GPU timestamps to tell whether its pass had finished by then", h.fd, h.d.Name())
	case own && end > bound+slack:
		t.Errorf("sync_file %d signalled at %v, before its pass finished on the GPU at %v", h.fd, at, end)
	case end > bound+slack:
		t.Errorf("sync_file %d had signalled before it was handed out at %v, but the pass since %v finished on the GPU at %v: it does not cover it", h.fd, h.by, h.since, end)
	}
	return at, own
}

func (h handout) passEnd(t testing.TB) (end, slack time.Duration, timed bool) {
	t.Helper()
	d := h.d
	if h.query < 0 || !d.calibrated {
		return 0, 0, false
	}
	var stamp uint64
	if r := d.cmds.GetQueryPoolResults(d.device, d.queries, intconv.Must[uint32](h.query), 1, 8, unsafe.Pointer(&stamp), 8, vk.QueryResultFlags(vk.QueryResult64Bit|vk.QueryResultWaitBit)); r != vk.Success {
		t.Fatalf("waiting for the timestamp of the pass handed out with sync_file %d: %v", h.fd, resultError(r))
	}
	if err := d.calibrate(time.Now()); err != nil {
		t.Fatal(err)
	}
	end, err := d.frameTime(h.query)
	if err != nil {
		t.Fatal(err)
	}
	return end, time.Duration(intconv.Must[int64](d.args.deviation)), true
}

func signalTime(t testing.TB, fd int) time.Duration {
	t.Helper()
	waitReadable(t, fd)
	at, ok, err := drm.SyncFileSignalTime(fd)
	if err != nil || !ok {
		t.Fatalf("the signal time of sync_file %d: %v, %v", fd, ok, err)
	}
	return at
}

func dupFD(t *testing.T, fd int) int {
	t.Helper()
	dup, err := unix.FcntlInt(uintptr(fd), unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("duplicating fd %d: %v", fd, err)
	}
	return dup
}

func waitReadable(t testing.TB, fd int) {
	t.Helper()
	if fd < 0 {
		return
	}
	pfd := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	waittest.Until(t, func() bool {
		n, err := unix.Poll(pfd, 0)
		if errors.Is(err, unix.EINTR) {
			return false
		}
		if err != nil {
			t.Fatalf("poll on the sync_file: %v", err)
		}
		return n == 1
	}, "the sync_file to signal")
}

func TestSyncFileSignalsOnceThePassFinishes(t *testing.T) {
	d := syncDevice(t)
	if _, ok, err := d.FrameDone(); ok || (err != nil && !errors.Is(err, ErrNoFrameTime)) {
		t.Fatalf("FrameDone before any pass: %v, %v", ok, err)
	}
	tg, err := d.NewOffscreen(busySize, busySize)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	before := monotonic()
	heavyPass(t, d, tg, busyDraws, color.RGBA{0, 255, 0, 255})
	fd, err := d.SyncFile()
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	signalled, _ := handedOut(d, fd, before).signalled(t)
	if err := d.Finish(); err != nil {
		t.Fatal(err)
	}
	after := monotonic()
	if isCPUDevice(d) {
		t.Logf("%s signals its sync_files on the CPU, at %v: not checked", d.Name(), signalled)
	} else if signalled > after {
		t.Errorf("the sync_file signalled at %v, after the pass was waited for at %v", signalled, after)
	}
	if got := readTarget(t, tg).RGBAAt(1, 1); got != (color.RGBA{0, 255, 0, 255}) {
		t.Errorf("the pass drew %v", got)
	}
	done, ok, err := d.FrameDone()
	if errors.Is(err, ErrNoFrameTime) {
		t.Logf("%s: %v", d.Name(), err)
		return
	}
	if err != nil || !ok {
		t.Fatalf("FrameDone after Finish: %v, %v", ok, err)
	}
	if done < before || done > after {
		t.Errorf("FrameDone %v outside the pass's %v to %v", done, before, after)
	}
	t.Logf("the pass finished %v after submit", done-before)
}

func TestWaitSyncFileOrdersAnotherDevicesWork(t *testing.T) {
	a := syncDevice(t)
	b := syncDevice(t)
	mods, err := a.Modifiers(fourcc.ARGB8888)
	if err != nil {
		t.Fatal(err)
	}
	tex, err := b.TextureModifiers(fourcc.ARGB8888)
	if err != nil {
		t.Fatal(err)
	}
	mods = slices.DeleteFunc(mods, func(m fourcc.Modifier) bool { return !slices.Contains(tex, m) })
	if len(mods) == 0 {
		t.Skip("no modifier one device exports and the other samples")
	}
	src, err := a.NewTarget(busySize, busySize, fourcc.ARGB8888, mods)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	tx, err := b.ImportTexture(src.Dmabuf())
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Close()
	dst, err := b.NewOffscreen(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	for _, want := range []color.RGBA{{0, 255, 0, 255}, {0, 0, 255, 255}} {
		since := monotonic()
		heavyPass(t, a, src, busyDraws, want)
		fd := syncFile(t, a)
		wait := fd
		if fd >= 0 {
			wait = dupFD(t, fd)
		}
		if err := b.WaitSyncFile(wait); err != nil {
			t.Fatal(err)
		}
		runPass(t, b, dst, []image.Rectangle{{Max: dst.Size()}}, func(p *Pass) {
			p.DrawTexture(tx, FRect{X: 1, Y: 1, W: 1, H: 1}.Source(), image.Rect(0, 0, 1, 1), TransformNormal, 1, Mask{})
		})
		if got := readTarget(t, dst).RGBAAt(0, 0); got != want {
			t.Errorf("the waiting device sampled %v, want %v", got, want)
		}
		if fd < 0 {
			continue
		}
		signalled, own := handedOut(a, fd, since).signalled(t)
		if done, ok, err := b.FrameDone(); own && err == nil && ok && done < signalled {
			t.Errorf("the waiting pass finished at %v, before the fence it waited on signalled at %v", done, signalled)
		}
	}
}

func TestWaitSyncFileTakesTheFD(t *testing.T) {
	d := syncDevice(t)
	if err := d.WaitSyncFile(-1); err != nil {
		t.Fatalf("an already signalled fence: %v", err)
	}
	tg, err := d.NewOffscreen(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	runPass(t, d, tg, []image.Rectangle{{Max: tg.Size()}}, func(p *Pass) { p.Clear(render.Color(0xff000000)) })
	var p [2]int
	if err := unix.Pipe(p[:]); err != nil {
		t.Fatal(err)
	}
	defer unix.Close(p[1])
	refused := fdtest.WatchFD(t, p[0])
	if err := d.WaitSyncFile(p[0]); err == nil {
		t.Error("a pipe imported as a sync_file")
	}
	if refused.Open(t) {
		t.Errorf("the refused fd %d is still open", p[0])
	}
	if err := d.Finish(); err != nil {
		t.Fatal(err)
	}
}

func lavapipeSyncDevice(t *testing.T) *Device {
	t.Helper()
	d := openDevice(t)
	if !d.SyncFiles() {
		t.Skipf("%s has no sync_file semaphores", d.Name())
	}
	return d
}

func TestWaitSyncFileOfASignalledFenceHoldsNoSemaphore(t *testing.T) {
	d := lavapipeSyncDevice(t)
	tg, err := d.NewOffscreen(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	runPass(t, d, tg, []image.Rectangle{{Max: tg.Size()}}, func(p *Pass) { p.Clear(render.Color(0xff000000)) })
	fd, err := d.SyncFile()
	if err != nil {
		t.Fatal(err)
	}
	waitReadable(t, fd)
	var signalled fdtest.Watch
	if fd >= 0 {
		signalled = fdtest.WatchFD(t, fd)
	}
	if err := d.WaitSyncFile(fd); err != nil {
		t.Fatal(err)
	}
	if err := d.WaitSyncFile(-1); err != nil {
		t.Fatal(err)
	}
	if len(d.waits) != 0 {
		t.Errorf("%d semaphores wait on fences already signalled", len(d.waits))
	}
	if fd >= 0 && signalled.Open(t) {
		t.Errorf("the signalled fd %d is still open", fd)
	}
}

// Frame after frame, what each frame exports the next waits on, drawing
// through the same semaphores: every wait really does order, or the
// colors would land out of order, and the semaphores do not pile up.
func TestSemaphoresServeFrameAfterFrame(t *testing.T) {
	d := lavapipeSyncDevice(t)
	tg, err := d.NewOffscreen(64, 64)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	all := []image.Rectangle{{Max: tg.Size()}}
	for frame := range 3 * queryRing {
		want := color.RGBA{uint8(frame), 0, 0, 255}
		runPass(t, d, tg, all, func(p *Pass) {
			for i := range 20 {
				p.FillRect(all[0], colorOf(color.RGBA{uint8(i), 0, 0, 255}), Mask{})
			}
			p.FillRect(all[0], colorOf(want), Mask{})
		})
		fd, err := d.SyncFile()
		if err != nil {
			t.Fatal(err)
		}
		if frame%16 == 0 {
			if err := d.Finish(); err != nil {
				t.Fatal(err)
			}
			if got := readTarget(t, tg).RGBAAt(3, 3); got != want {
				t.Fatalf("frame %d drew %v, want %v", frame, got, want)
			}
		}
		if err := d.WaitSyncFile(fd); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.Finish(); err != nil {
		t.Fatal(err)
	}
	if n := len(d.spareSemaphores) + len(d.heldSemaphores); n > 2*queryRing {
		t.Errorf("%d semaphores for at most %d submissions in flight", n, queryRing)
	}
}

func TestASteadyFrameCreatesNoSemaphoreOrFence(t *testing.T) {
	d := lavapipeSyncDevice(t)
	tg, err := d.NewOffscreen(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	all := []image.Rectangle{{Max: tg.Size()}}
	for range 64 {
		runPass(t, d, tg, all, func(p *Pass) { p.Clear(render.Color(0xff000000)) })
		fd, err := d.SyncFile()
		if err != nil {
			t.Fatal(err)
		}
		if err := d.WaitSyncFile(fd); err != nil {
			t.Fatal(err)
		}
		if err := d.Finish(); err != nil {
			t.Fatal(err)
		}
	}
	sems, fences := len(d.spareSemaphores), len(d.spareFences)
	if sems > 3 || fences > 2 {
		t.Errorf("idle after every frame, the device holds %d semaphores and %d fences", sems, fences)
	}
}

func TestFrameDoneReadsTheLastPassOnce(t *testing.T) {
	d := openDevice(t)
	tg, err := d.NewOffscreen(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	all := []image.Rectangle{{Max: tg.Size()}}
	if !d.calibrated {
		t.Skip("no calibrated timestamps")
	}
	var last time.Duration
	for range 2 * queryRing {
		runPass(t, d, tg, all, func(p *Pass) { p.Clear(render.Color(0xff000000)) })
		if err := d.Finish(); err != nil {
			t.Fatal(err)
		}
		at, ok, err := d.FrameDone()
		if err != nil || !ok {
			t.Fatalf("FrameDone after Finish: %v, %v", ok, err)
		}
		if at < last {
			t.Fatalf("frame finished at %v, before the previous at %v", at, last)
		}
		last = at
	}
}

func clearPass(t *testing.T, d *Device, tg *Target) {
	t.Helper()
	runPass(t, d, tg, []image.Rectangle{{Max: tg.Size()}}, func(p *Pass) { p.Clear(render.Color(0xff000000)) })
}

func flushedPass(t *testing.T, d *Device, tg *Target) {
	t.Helper()
	clearPass(t, d, tg)
	if err := d.Flush(); err != nil {
		t.Fatal(err)
	}
}

func syncFile(t *testing.T, d *Device) int {
	t.Helper()
	fd, err := d.SyncFile()
	if err != nil {
		t.Fatal(err)
	}
	if fd < 0 {
		if len(d.inflight) != 0 {
			t.Fatalf("SyncFile says all finished with %d submissions in flight", len(d.inflight))
		}
		return fd
	}
	t.Cleanup(func() { _ = unix.Close(fd) })
	return fd
}

// Once SyncFile is in use, a frame's fences come from the submission
// that carries its pass: none of their own, however many surfaces ask,
// and each caller's fd stands alone.
func TestSyncFilesComeFromThePassTheyFollow(t *testing.T) {
	d := lavapipeSyncDevice(t)
	tg, err := d.NewOffscreen(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	clearPass(t, d, tg)
	syncFile(t, d)
	if err := d.Finish(); err != nil {
		t.Fatal(err)
	}
	clearPass(t, d, tg)
	if len(d.inflight) != 0 || !d.batchPass {
		t.Fatalf("%d submissions after a pass, pass batched %v", len(d.inflight), d.batchPass)
	}
	first := syncFile(t, d)
	second := syncFile(t, d)
	third, err := d.SyncFile()
	if err != nil {
		t.Fatal(err)
	}
	if third >= 0 {
		if err := unix.Close(third); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(d.inflight); n > 1 {
		t.Errorf("%d submissions for a pass and three sync_files, want the pass's only", n)
	}
	if first >= 0 && (first == second || first == third || second == third) {
		t.Errorf("sync_files share a descriptor: %d, %d, %d", first, second, third)
	}
	waitReadable(t, first)
	waitReadable(t, second)
}

// A sync_file taken after a pass that has finished, and after the fence
// that answered for it was reaped, still works, and the semaphore comes
// back unsignalled for the frames after it.
func TestASyncFileAfterTheFrameFinished(t *testing.T) {
	d := lavapipeSyncDevice(t)
	tg, err := d.NewOffscreen(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	clearPass(t, d, tg)
	syncFile(t, d)
	for range 2 * queryRing {
		clearPass(t, d, tg)
		if err := d.Finish(); err != nil {
			t.Fatal(err)
		}
		if slices.Contains(d.spareSemaphores, d.frameSignal) {
			t.Fatal("the signalled semaphore of an unexported pass is among the spares")
		}
		waitReadable(t, syncFile(t, d))
	}
}

// A flushed pass nobody asks about stops the next ones signalling,
// consuming what it signalled, and asking again starts over.
func TestPassesWithNoSyncFileStopSignalling(t *testing.T) {
	d := lavapipeSyncDevice(t)
	tg, err := d.NewOffscreen(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	clearPass(t, d, tg)
	syncFile(t, d)
	flushedPass(t, d, tg)
	if d.frameSignal == 0 {
		t.Fatal("a pass after SyncFile signals nothing")
	}
	flushedPass(t, d, tg)
	if d.frameSignal != 0 {
		t.Error("a pass after an unasked one still signals")
	}
	clearPass(t, d, tg)
	waitReadable(t, syncFile(t, d))
	if err := d.Finish(); err != nil {
		t.Fatal(err)
	}
}

// A newer submission is not covered by an older fence, and pending waits
// and uploads are carried by the fence that covers them.
func TestASyncFileCoversWhatCameBeforeIt(t *testing.T) {
	d := lavapipeSyncDevice(t)
	tg, err := d.NewOffscreen(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	tx, err := d.NewTexture(fourcc.ARGB8888, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Close()
	clearPass(t, d, tg)
	syncFile(t, d)
	if !d.lastSyncFileSet {
		t.Fatal("the sync_file is not kept for the next caller")
	}
	clearPass(t, d, tg)
	if d.batch == 0 && d.lastSyncFileSet {
		t.Error("a new pass left the older sync_file answering")
	}
	syncFile(t, d)
	if err := tx.Update(image.Rect(0, 0, 2, 2), 8, make([]byte, 16)); err != nil {
		t.Fatal(err)
	}
	syncFile(t, d)
	if d.batch != 0 {
		t.Error("a sync_file left an upload unsubmitted")
	}
	clearPass(t, d, tg)
	wait := syncFile(t, d)
	if wait < 0 {
		t.Logf("%s exports no sync_files: waits not checked", d.Name())
		return
	}
	dup := dupFD(t, wait)
	clearPass(t, d, tg)
	before := len(d.inflight)
	d.waits = append(d.waits, mustSemaphore(t, d, dup))
	syncFile(t, d)
	if len(d.waits) != 0 {
		t.Errorf("a sync_file left %d waits pending (%d submissions before it)", len(d.waits), before)
	}
	if err := d.Finish(); err != nil {
		t.Fatal(err)
	}
}

func mustSemaphore(t *testing.T, d *Device, fd int) vk.Semaphore {
	t.Helper()
	s, err := d.spareSemaphore()
	if err != nil {
		t.Fatal(err)
	}
	info := vk.ImportSemaphoreFdInfoKHR{
		SType: vk.StructureTypeImportSemaphoreFdInfoKhr, Semaphore: s, Flags: vk.SemaphoreImportFlags(vk.SemaphoreImportTemporaryBit),
		HandleType: vk.ExternalSemaphoreHandleTypeSyncFdBit, Fd: int32(fd),
	}
	if r := d.cmds.ImportSemaphoreFdKHR(d.device, &info); r != vk.Success {
		t.Fatalf("import: %d", r)
	}
	return s
}

// Closing with a pass's signal unconsumed and a sync_file kept leaks
// neither.
func TestDeviceCloseWithAFrameSignal(t *testing.T) {
	d := lavapipeSyncDevice(t)
	tg, err := d.NewOffscreen(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	clearPass(t, d, tg)
	syncFile(t, d)
	keptFD := d.lastSyncFile
	var kept fdtest.Watch
	if keptFD >= 0 {
		kept = fdtest.WatchFD(t, keptFD)
	}
	flushedPass(t, d, tg)
	if d.frameSignal == 0 {
		t.Fatal("no frame signal to close with")
	}
	d.Close()
	if d.frameSignal != 0 || d.lastSyncFileSet {
		t.Errorf("after Close: signal %d, sync_file kept %v", d.frameSignal, d.lastSyncFileSet)
	}
	if keptFD >= 0 && kept.Open(t) {
		t.Errorf("the kept sync_file %d is still open", kept.FD())
	}
}

// -1 from SyncFile is a promise that nothing is left to wait for, on a
// driver that exports it or one that never does.
func TestASyncFileOfMinusOneMeansAllFinished(t *testing.T) {
	d := lavapipeSyncDevice(t)
	tg, err := d.NewOffscreen(busySize, busySize)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	for range 8 {
		since := monotonic()
		heavyPass(t, d, tg, busyDraws, color.RGBA{0, 255, 0, 255})
		fd := syncFile(t, d)
		if fd >= 0 {
			handedOut(d, fd, since).signalled(t)
			continue
		}
		if got := readTarget(t, tg).RGBAAt(1, 1); got != (color.RGBA{0, 255, 0, 255}) {
			t.Fatalf("all finished, but the pass drew %v", got)
		}
	}
}

func TestRenderExplicitNeverWaitsWhereImplicitFencesDoNotExist(t *testing.T) {
	d := openDevice(t)
	if !d.SyncFiles() {
		t.Skipf("%s has no sync_file semaphores", d.Name())
	}
	d.implicitFences = false
	tg, err := d.NewOffscreen(16, 16)
	if err != nil {
		t.Fatal(err)
	}
	rec := render.NewRecorder(16, 16, render.DeviceScale{Num: 1, Denom: 1})
	defer rec.Recording().End()
	rec.Clear(rec.Rect(), render.RGB(0, 255, 0))
	if err := d.Finish(); err != nil {
		t.Fatal(err)
	}
	waits := d.BlockingWaits()
	fd, err := d.RenderExplicit(rec.Recording(), tg)
	if err != nil {
		t.Fatal(err)
	}
	if fd < 0 {
		t.Logf("%s exported no fd for a pending signal: it had to wait", d.Name())
	} else {
		defer unix.Close(fd)
		n := d.BlockingWaits() - waits
		t.Logf("%s exported sync_file fd %d with %d blocking waits", d.Name(), fd, n)
		if n != 0 {
			t.Errorf("%d blocking waits rendering with an explicit consumer", n)
		}
		if _, err := drm.SyncFileSignalled(fd); err != nil {
			t.Errorf("the returned fd is no sync_file: %v", err)
		}
	}
	if got := readTarget(t, tg).RGBAAt(1, 1); got != (color.RGBA{0, 255, 0, 255}) {
		t.Errorf("the frame drew %v", got)
	}
}

func TestAFrameOfPassesIsOneSubmission(t *testing.T) {
	d := openDevice(t)
	chain := make([]*Target, 6)
	for i := range chain {
		tg, err := d.NewOffscreen(8>>(i/3), 8>>(i/3))
		if err != nil {
			t.Fatal(err)
		}
		defer tg.Close()
		chain[i] = tg
	}
	if err := d.Finish(); err != nil {
		t.Fatal(err)
	}
	want := color.RGBA{0, 0, 0xff, 0xff}
	before := d.Submissions()
	runPass(t, d, chain[0], []image.Rectangle{{Max: chain[0].Size()}}, func(p *Pass) { p.Clear(colorOf(want)) })
	for i, tg := range chain[1:] {
		tx, err := chain[i].Texture()
		if err != nil {
			t.Fatal(err)
		}
		step := KawaseDown
		if tg.Size().X > chain[i].Size().X {
			step = KawaseUp
		}
		runPass(t, d, tg, []image.Rectangle{{Max: tg.Size()}}, func(p *Pass) {
			p.Kawase(tx, image.Rectangle{Max: tg.Size()}, 1, step)
		})
	}
	if n := d.Submissions() - before; n != 0 {
		t.Fatalf("%d submissions for six ended passes, want them held for the frame", n)
	}
	if d.SyncFiles() {
		waitReadable(t, syncFile(t, d))
	} else if err := d.Flush(); err != nil {
		t.Fatal(err)
	}
	if n := d.Submissions() - before; n != 1 {
		t.Errorf("%d submissions for a frame of six passes, want one", n)
	}
	if err := d.Finish(); err != nil {
		t.Fatal(err)
	}
	if d.calibrated {
		if _, ok, err := d.FrameDone(); err != nil || !ok {
			t.Errorf("FrameDone after the frame finished: %v, %v", ok, err)
		}
	}
	if got := readTarget(t, chain[len(chain)-1]).RGBAAt(1, 1); !gputest.Within(got, want, 1) {
		t.Errorf("the last pass of the chain drew %v, want %v", got, want)
	}
}

func TestFrameDoneSubmitsThePassItAsksAbout(t *testing.T) {
	d := openDevice(t)
	if !d.calibrated {
		t.Skip("no calibrated timestamps")
	}
	tg, err := d.NewOffscreen(8, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer tg.Close()
	clearPass(t, d, tg)
	if _, _, err := d.FrameDone(); err != nil {
		t.Fatal(err)
	}
	if d.batchPass || d.batch != 0 {
		t.Fatal("FrameDone left the pass it reports on unsubmitted")
	}
	if err := d.Finish(); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := d.FrameDone(); err != nil || !ok {
		t.Errorf("FrameDone after Finish: %v, %v", ok, err)
	}
}
