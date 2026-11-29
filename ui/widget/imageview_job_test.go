package widget

import (
	"image"
	"image/color"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/waittest"

	"github.com/stubbedev/lys/ui/internal/imgcache"
)

// imageViewLoop stands in for a view's loop and its goroutines: what the
// goroutines ask of the loop queues until drain runs it, and the work
// the view starts queues until the test takes it.
type imageViewLoop struct {
	mu     sync.Mutex
	queued []func()
	work   []func()
}

func newImageViewLoop(t *testing.T) *imageViewLoop {
	t.Helper()
	l := &imageViewLoop{}
	t.Cleanup(func() { SetInvoker(nil) })
	SetInvoker(func(fn func()) {
		l.mu.Lock()
		l.queued = append(l.queued, fn)
		l.mu.Unlock()
	})
	prev := imageViewWork
	t.Cleanup(func() { imageViewWork = prev })
	imageViewWork = func(work func()) {
		l.mu.Lock()
		l.work = append(l.work, work)
		l.mu.Unlock()
	}
	return l
}

// drain runs what reached the loop and reports how much.
func (l *imageViewLoop) drain() int {
	l.mu.Lock()
	run := l.queued
	l.queued = nil
	l.mu.Unlock()
	for _, fn := range run {
		fn()
	}
	return len(run)
}

// takeWork is the work started and not taken yet.
func (l *imageViewLoop) takeWork() []func() {
	l.mu.Lock()
	defer l.mu.Unlock()
	work := l.work
	l.work = nil
	return work
}

// settle runs every piece of work, draining the loop after each, until
// none is left.
func (l *imageViewLoop) settle() {
	for {
		work := l.takeWork()
		if len(work) == 0 {
			return
		}
		for _, w := range work {
			w()
			l.drain()
		}
	}
}

// settleRetires waits until every recording other tests left open has
// ended, so a render.Retire from now on waits for what opens later.
func settleRetires(t *testing.T) {
	t.Helper()
	ended := make(chan struct{})
	render.Retire(func() { close(ended) })
	waittest.Until(t, func() bool {
		runtime.GC()
		select {
		case <-ended:
			return true
		default:
			return false
		}
	}, "the recordings other tests left open to end")
}

// heldPicture is a picture whose owner frees it, as a decoder's off the
// Go heap, and which can hold the next read of its pixels until the test
// lets it go on: it records a read after the free instead of making it.
type heldPicture struct {
	img      *image.Gray
	pause    atomic.Bool
	reading  chan struct{}
	resume   chan struct{}
	freed    atomic.Bool
	lateRead atomic.Bool
}

func newHeldPicture(img *image.Gray) *heldPicture {
	return &heldPicture{img: img, reading: make(chan struct{}), resume: make(chan struct{})}
}

func (p *heldPicture) ColorModel() color.Model { return p.img.ColorModel() }

func (p *heldPicture) Bounds() image.Rectangle { return p.img.Bounds() }

func (p *heldPicture) At(x, y int) color.Color {
	if p.pause.CompareAndSwap(true, false) {
		close(p.reading)
		<-p.resume
	}
	if p.freed.Load() {
		p.lateRead.Store(true)
		return color.Gray{}
	}
	return p.img.At(x, y)
}

// A goroutine making tiles off the loop holds the picture it reads: its
// owner, freeing it through render.Retire once the view lets go, frees
// it only after the goroutine has read its last pixel, and the
// goroutine, told the view let go, makes no more tiles, the one it was
// making dropped once it ends.
func TestImageViewTileWorkHoldsThePictureItReads(t *testing.T) {
	imgcache.Default().Reset()
	t.Cleanup(imgcache.Default().Reset)
	loop := newImageViewLoop(t)
	src := newHeldPicture(largeGray(1200, 900))
	v := NewImageView(src, exif.TopLeft)
	paintView(t, v, 400, 300)
	settleRetires(t)
	v.ZoomActualSize()
	paintView(t, v, 400, 300)
	work := loop.takeWork()
	if len(work) != 1 {
		t.Fatalf("the crossing frame started %d pieces of work, want 1", len(work))
	}

	src.pause.Store(true)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		work[0]()
	}()
	waittest.For(t, src.reading, "the tile work to read the picture")
	v.SetImage(nil, exif.TopLeft)
	render.Retire(func() { src.freed.Store(true) })
	early := src.freed.Load()
	close(src.resume)
	waittest.For(t, ended, "the tile work to end")
	if early {
		t.Error("the picture was freed while a tile job read it")
	}
	if src.lateRead.Load() {
		t.Error("the tile work read the picture after its owner freed it")
	}
	if !src.freed.Load() {
		t.Error("the picture was never freed once the tile work ended")
	}
	loop.drain()
	if _, rasters := imgcache.Default().Len(); rasters != 0 {
		t.Errorf("%d tile rasters stayed of a picture the view let go", rasters)
	}
}

// A goroutine making tiles of a level the view holds holds the level
// too: the view leaving the screen keeps the level until the goroutine
// ends, which, told the view let go, makes no tile and frees it.
func TestImageViewTileWorkHoldsTheLevelItReads(t *testing.T) {
	imgcache.Default().Reset()
	t.Cleanup(imgcache.Default().Reset)
	loop := newImageViewLoop(t)
	baseline := imageViewPixels.Stats().Live
	v := NewImageView(largeGray(2400, 1800), exif.TopLeft)
	paintView(t, v, 400, 300)
	fitted := v.shown
	if fitted <= 0 || v.level == nil {
		t.Fatalf("the fitted view shows level %d from %+v, want a downsampled copy", fitted, v.level)
	}
	v.ZoomActualSize()
	paintView(t, v, 400, 300)
	loop.settle()
	paintView(t, v, 400, 300)
	if v.shown != 0 || v.level == nil || v.level.shrink != fitted {
		t.Fatalf("at actual size the view shows level %d holding %+v, want the source over the fitted copy", v.shown, v.level)
	}
	imgcache.Default().Reset()
	v.ZoomToFit()
	paintView(t, v, 400, 300)
	work := loop.takeWork()
	if len(work) != 1 {
		t.Fatalf("the crossing back to the fitted copy started %d pieces of work, want 1", len(work))
	}

	v.detach()
	if live := imageViewPixels.Stats().Live - baseline; live != 1 {
		t.Fatalf("with tile work yet to read it the view's level is %d allocations, want 1 held", live)
	}
	_, before := imgcache.Default().Stats()
	work[0]()
	loop.drain()
	if _, after := imgcache.Default().Stats(); after != before {
		t.Errorf("the tile work of a view that let go made %d rasters, want none", after-before)
	}
	if live := imageViewPixels.Stats().Live - baseline; live != 0 {
		t.Errorf("once the tile work ended %d level allocations stayed, want none", live)
	}
}

// A zoom crossing between two downsampled copies makes the new one on
// the loop and draws the old one under the new tiles it lacks: the old
// copy stays until that frame has drawn from it, so the frame shows the
// picture under every tile, never memory already handed back.
func TestImageViewCrossingBetweenCopiesDrawsTheOldOneWhole(t *testing.T) {
	imgcache.Default().Reset()
	t.Cleanup(imgcache.Default().Reset)
	loop := newImageViewLoop(t)
	baseline := imageViewPixels.Stats().Live
	src := largeGray(8000, 6000)
	v := NewImageView(src, exif.TopLeft)
	paintView(t, v, 400, 300)
	from := v.shown
	imgcache.Default().Reset()
	v.SetZoom(0.2)
	crossing := paintView(t, v, 400, 300)
	if from <= 0 || v.level == nil || v.level.shrink == from || v.level.shrink == 0 {
		t.Fatalf("the crossing went from level %d to %+v, want between two downsampled copies", from, v.level)
	}
	loop.settle()
	SetInvoker(nil)
	whole := NewImageView(src, exif.TopLeft)
	paintView(t, whole, 400, 300)
	whole.SetZoom(0.2)
	drawn := paintView(t, whole, 400, 300)
	whole.detach()
	for _, p := range []image.Point{{0, 0}, {200, 150}, {399, 299}} {
		if got, want := crossing.NRGBAAt(p.X, p.Y), drawn.NRGBAAt(p.X, p.Y); got.A != 255 || int(got.R)-int(want.R) > 2 || int(want.R)-int(got.R) > 2 {
			t.Errorf("the crossing frame shows %v at %v, want the picture's %v", got, p, want)
		}
	}
	v.detach()
	loop.drain()
	if live := imageViewPixels.Stats().Live - baseline; live != 0 {
		t.Errorf("once the view left %d level allocations stayed, want none", live)
	}
}
