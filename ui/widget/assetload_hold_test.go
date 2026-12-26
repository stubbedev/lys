package widget

import (
	"runtime/debug"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/ui/internal/imgcache"
)

type retiredFree struct {
	freed atomic.Bool
}

func retireNow(before func()) *retiredFree {
	r := &retiredFree{}
	render.Retire(func() {
		if before != nil {
			before()
		}
		r.freed.Store(true)
	})
	return r
}

func paintEnded(w Widget, width, height int) {
	rec := render.NewRecorder(width, height, render.DeviceScale{Num: 1, Denom: 1})
	w.Paint(rec)
	rec.Recording().End()
}

// What the tests paint into a recording holds no free back once painted: the
// pooled frames of a later test's video would run out.
func TestTheRecordingsTheTestsPaintIntoEnd(t *testing.T) {
	still := func() *Image { return NewImage(rampImage(gridDev, gridDev)) }
	for name, paint := range map[string]func(){
		"a golden": func() {
			NewGolden(t, NewLabel(TextFace{Font: goldenFace(t), Px: 14}, "Save", DarkTheme().Text), "label-short")
		},
		"an image replayed":   func() { paintImageAt(t, still(), 0, 0) },
		"the images captured": func() { captureImages(still(), gridSide, gridSide) },
		"the calls counted":   func() { recordedOps(still()) },
	} {
		settleRetires(t)
		collecting := debug.SetGCPercent(-1)
		paint()
		freed := false
		render.Retire(func() { freed = true })
		debug.SetGCPercent(collecting)
		if !freed {
			t.Errorf("%s left its recording open", name)
		}
	}
}

func TestAHeldLoadKeepsAFreeRetiredWhileItReadsUntilItEnds(t *testing.T) {
	f := newFakeInvoker(t)
	settleRetires(t)
	reading, resume := make(chan struct{}), make(chan struct{})
	var resumed sync.Once
	t.Cleanup(func() { resumed.Do(func() { close(resume) }) })
	var loaded atomic.Bool
	loadHeldAsset("held read", currentLoop(), func() {
		close(reading)
		<-resume
		loaded.Store(true)
	}, func() {})
	waittest.For(t, reading, "the held load to start reading")
	var freedAfterLoad atomic.Bool
	free := retireNow(func() { freedAfterLoad.Store(loaded.Load()) })
	if free.freed.Load() {
		t.Fatal("a free retired while a held load read ran before the load ended")
	}
	resumed.Do(func() { close(resume) })
	settleAssets(t, f)
	if !free.freed.Load() {
		t.Fatal("a free retired during a held load never ran once the load ended")
	}
	if !freedAfterLoad.Load() {
		t.Error("the free ran before the held load finished reading")
	}
}

func TestAPlainLoadHoldsNoFree(t *testing.T) {
	f := newFakeInvoker(t)
	settleRetires(t)
	reading, resume := make(chan struct{}), make(chan struct{})
	loadAsset("plain read", currentLoop(), func() {
		close(reading)
		<-resume
	}, func() {})
	waittest.For(t, reading, "the plain load to start reading")
	free := retireNow(nil)
	close(resume)
	settleAssets(t, f)
	if !free.freed.Load() {
		t.Fatal("a load reading no raster held back a free")
	}
}

func TestAHeldLoadDroppedUnstartedReleasesItsHold(t *testing.T) {
	release := holdAssetWorkers(t)
	settleRetires(t)
	ending := newTestLoop(t)
	ending.do(t, func() {
		loadHeldAsset("dropped", currentLoop(), func() { t.Error("a load whose loop ended ran") }, func() {})
		loadHeldAsset("dropped", currentLoop(), func() { t.Error("a second request for a queued load ran") }, func() {})
	})
	held := retireNow(nil)
	if held.freed.Load() {
		t.Fatal("a free retired while a held load was queued ran before the load went")
	}
	ending.end()
	if !held.freed.Load() {
		t.Error("a held load dropped with its loop kept holding the free")
	}
	release()
	onTime(t, "the queue", WaitAssetLoads)
	if after := retireNow(nil); !after.freed.Load() {
		t.Error("a held load asked for twice left a hold behind")
	}
}

func TestAQueuedImageResampleHoldsItsSourceUntilItEnds(t *testing.T) {
	resetImageCache(t)
	f := newFakeInvoker(t)
	release := occupyAssetWorkers(t)
	im := NewImage(quadImage())
	const side = 9
	SizeWithin(im, Size{W: side, H: side})
	im.Arrange(render.Rect{W: side, H: side})
	settleRetires(t)
	paintEnded(im, side, side)
	var resampledFirst atomic.Bool
	evicted := retireNow(func() {
		_, rasters := imgcache.Default().Len()
		resampledFirst.Store(rasters == 1)
	})
	if evicted.freed.Load() {
		t.Fatal("an eviction freed the source of a resample still queued")
	}
	release()
	settleAssets(t, f)
	if !evicted.freed.Load() {
		t.Fatal("the source was never freed once its resample ended")
	}
	if !resampledFirst.Load() {
		t.Error("the source was freed before its resample made the raster")
	}
}
