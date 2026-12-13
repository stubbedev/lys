package compositor

import (
	"image"
	"os"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/wm"
)

func TestTheDamageOverlayFillsEachDamageRectAndFadesToNoDamage(t *testing.T) {
	bounds := image.Rect(0, 0, 100, 100)
	bg := drawOp{fill: true, color: Background, dst: bounds}
	box := func(x int) drawOp {
		return drawOp{fill: true, color: render.Color(0xff000000), dst: image.Rect(x, 0, x+10, 10)}
	}
	d := &debugOverlays{damage: true}
	sc := newScene()
	frame := func(ops ...drawOp) (real, fills, damaged int) {
		t.Helper()
		sc.frameWith(ops...)
		real = len(sc.diff(bounds, false).Rects())
		before := len(sc.cur.ops)
		d.draw(sc)
		fills, damaged = len(sc.cur.ops)-before, len(sc.damage.Rects())
		sc.presented()
		return real, fills, damaged
	}
	frame(bg, box(0))
	for range debugFade {
		frame(bg, box(0))
	}
	if real, fills, damaged := frame(bg, box(0)); real != 0 || fills != 0 || damaged != 0 {
		t.Fatalf("a settled static scene: %d real damage, %d fills, %d damage", real, fills, damaged)
	}
	real, fills, _ := frame(bg, box(50))
	if real == 0 || fills != real {
		t.Fatalf("moving a box damaged %d rects and drew %d fills, want one fill per rect", real, fills)
	}
	frames := 0
	for {
		real, _, damaged := frame(bg, box(50))
		if real != 0 {
			t.Fatalf("the overlay fed %d rects back into the scene's own damage", real)
		}
		if damaged == 0 {
			break
		}
		frames++
		if frames > debugFade {
			t.Fatalf("the overlay still damaged the output %d frames after the scene settled", frames)
		}
		if !d.fading(sc) && damaged != 0 && frames < debugFade {
			t.Fatalf("frame %d damages the output but the overlay says it is not fading", frames)
		}
	}
	if d.fading(sc) {
		t.Fatal("the overlay still fades with nothing left to show")
	}
}

func TestTheOpaqueOverlayDamagesOnlyWhenItChanges(t *testing.T) {
	bounds := image.Rect(0, 0, 100, 100)
	d := &debugOverlays{opaque: true}
	sc := newScene()
	sc.frameWith(drawOp{fill: true, color: Background, dst: bounds})
	sc.diff(bounds, false)
	d.draw(sc)
	sc.presented()
	sc.frameWith(drawOp{fill: true, color: Background, dst: bounds})
	sc.diff(bounds, false)
	d.draw(sc)
	if !sc.damage.Empty() {
		t.Fatalf("an unchanged opaque overlay damaged %v", sc.damage.Rects())
	}
}

func TestClosingWaitsForAHeapProfileStillBeingWritten(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	var written atomic.Bool
	var path string
	c := &Compositor{recorders: debugRecorders{writeHeap: func(p string) error {
		path = p
		close(entered)
		<-release
		written.Store(true)
		return nil
	}}}
	if err := c.debugRecord(wm.DebugRecordAction{Recording: wm.DebugHeap, Path: "/tmp/heap.pprof"}); err != nil {
		t.Fatal(err)
	}
	<-entered
	stopped := make(chan error, 1)
	go func() { stopped <- c.stopDebugRecorders() }()
	for range 1000 {
		runtime.Gosched()
		select {
		case err := <-stopped:
			t.Fatalf("closing returned (%v) while the heap profile was still being written", err)
		default:
		}
	}
	close(release)
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if !written.Load() || path != "/tmp/heap.pprof" {
		t.Fatalf("closing returned before the heap profile for %q was written (written: %v)", path, written.Load())
	}
}

func TestAHeapProfileIsWrittenWhole(t *testing.T) {
	path := t.TempDir() + "/heap.pprof"
	if err := writeHeapProfile(path); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(path); err != nil || st.Size() == 0 {
		t.Fatalf("the heap profile at %s is %v, %v; want a non-empty file", path, st, err)
	}
	if err := writeHeapProfile(t.TempDir() + "/missing/heap.pprof"); err == nil {
		t.Fatal("a heap profile into a missing directory reported no error")
	}
}
