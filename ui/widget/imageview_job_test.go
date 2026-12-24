package widget

import (
	"bytes"
	"fmt"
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
	return l
}

// newView is NewImageView with its off-loop work held for the test to
// run.
func (l *imageViewLoop) newView(img image.Image, o exif.Orientation) *ImageView {
	v := NewImageView(img, o)
	v.work = func(work func()) {
		l.mu.Lock()
		l.work = append(l.work, work)
		l.mu.Unlock()
	}
	return v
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
	v := loop.newView(src, exif.TopLeft)
	settledView(t, loop, v, 400, 300)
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
	v := loop.newView(largeGray(2400, 1800), exif.TopLeft)
	settledView(t, loop, v, 400, 300)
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

// countedPicture is a picture that counts the pixels read of it.
type countedPicture struct {
	*image.Gray
	reads atomic.Int64
}

func (p *countedPicture) At(x, y int) color.Color {
	p.reads.Add(1)
	return p.Gray.At(x, y)
}

func (p *countedPicture) RGBA64At(x, y int) color.RGBA64 {
	p.reads.Add(1)
	return p.Gray.RGBA64At(x, y)
}

// settledView paints v, lets the work its paint started land, and paints
// it again, as a view whose level has come.
func settledView(t *testing.T, loop *imageViewLoop, v *ImageView, w, h int) *image.NRGBA {
	t.Helper()
	paintView(t, v, w, h)
	loop.settle()
	return paintView(t, v, w, h)
}

// wholeView is what a view of src draws with no loop to work off, its
// levels made in place, at the zoom set leaves it.
func wholeView(t *testing.T, src image.Image, o exif.Orientation, set func(*ImageView), w, h int) *image.NRGBA {
	t.Helper()
	if currentLoop() != nil {
		t.Fatal("wholeView draws without a loop, and one is bound")
	}
	v := NewImageView(src, o)
	defer v.detach()
	paintView(t, v, w, h)
	set(v)
	return paintView(t, v, w, h)
}

// nearFrame fails unless got shows want's pixels within tolerance,
// every seventh pixel each way, away from the picture's edges, where a
// sampled picture and its tiles round apart.
func nearFrame(t *testing.T, what string, got, want *image.NRGBA, tolerance int) {
	t.Helper()
	b := got.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += 7 {
		for x := b.Min.X; x < b.Max.X; x += 7 {
			g, w := got.NRGBAAt(x, y), want.NRGBAAt(x, y)
			if nearEdge(want, x, y) {
				continue
			}
			if g.A != w.A || abs(int(g.R)-int(w.R)) > tolerance {
				t.Fatalf("%s shows %v at (%d, %d), want the picture's %v", what, g, x, y, w)
			}
		}
	}
}

func nearEdge(img *image.NRGBA, x, y int) bool {
	a := img.NRGBAAt(x, y).A
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if p := image.Pt(x+dx, y+dy); p.In(img.Rect) && img.NRGBAAt(p.X, p.Y).A != a {
				return true
			}
		}
	}
	return false
}

// A picture's first paint makes no copy of it on the loop: the frame
// samples the picture itself through the map, reading pixels for the
// box rather than the picture, in the orientation it shows, while one
// piece of work makes the fitted copy, after which the view draws it as
// a view making it in place does.
func TestImageViewFirstPaintMakesItsCopyOffTheLoop(t *testing.T) {
	for _, o := range []exif.Orientation{exif.TopLeft, exif.RightTop, exif.BottomLeft} {
		t.Run(fmt.Sprint(o), func(t *testing.T) { firstPaintOffTheLoop(t, o) })
	}
}

func firstPaintOffTheLoop(t *testing.T, o exif.Orientation) {
	imgcache.Default().Reset()
	t.Cleanup(imgcache.Default().Reset)
	src := &countedPicture{Gray: largeGray(2400, 1800)}
	want := wholeView(t, src.Gray, o, func(*ImageView) {}, 400, 300)
	loop := newImageViewLoop(t)
	v := loop.newView(src, o)
	first := paintView(t, v, 400, 300)
	if reads := src.reads.Load(); reads > 4*400*300 {
		t.Errorf("orientation %d: the first paint read %d of the picture's pixels, want at most 4 a device pixel", o, reads)
	}
	if v.level != nil {
		t.Errorf("orientation %d: the first paint made a level of %v on the loop", o, v.level.img.Rect.Size())
	}
	work := loop.takeWork()
	if len(work) != 1 {
		t.Fatalf("orientation %d: the first paint started %d pieces of work, want 1", o, len(work))
	}
	nearFrame(t, "the first paint", first, want, 3)
	for _, w := range work {
		w()
	}
	loop.drain()
	loop.settle()
	landed := paintView(t, v, 400, 300)
	if v.shown <= 0 || v.level == nil || v.level.shrink != v.shown {
		t.Fatalf("orientation %d: once the work landed the view shows level %d holding %+v, want the fitted copy", o, v.shown, v.level)
	}
	if !bytes.Equal(landed.Pix, want.Pix) {
		t.Errorf("orientation %d: once its copy landed the view differs from one making it in place", o)
	}
	v.detach()
	loop.drain()
}

// A zoom crossing between two downsampled copies makes the new one off
// the loop and draws the old one meanwhile, whole: the crossing frame
// reads no pixel of the picture, and once the work lands the view draws
// the new copy and lets the old one go. A copy coarser than the one
// shown is made from it, never from the picture.
func TestImageViewCrossingBetweenCopiesMakesTheNewOneOffTheLoop(t *testing.T) {
	imgcache.Default().Reset()
	t.Cleanup(imgcache.Default().Reset)
	src := &countedPicture{Gray: largeGray(2400, 1800)}
	steps := []struct {
		name      string
		set       func(*ImageView)
		fromWhole bool
		want      *image.NRGBA
	}{
		{name: "zooming in", set: func(v *ImageView) { v.SetZoom(0.2) }, fromWhole: true},
		{name: "zooming out", set: func(v *ImageView) { v.ZoomToFit() }},
	}
	for i := range steps {
		steps[i].want = wholeView(t, src.Gray, exif.TopLeft, steps[i].set, 400, 300)
	}
	loop := newImageViewLoop(t)
	baseline := imageViewPixels.Stats().Live
	v := loop.newView(src, exif.TopLeft)
	settledView(t, loop, v, 400, 300)
	coarse := v.shown
	for _, step := range steps {
		shown := v.shown
		imgcache.Default().Reset()
		src.reads.Store(0)
		step.set(v)
		crossing := paintView(t, v, 400, 300)
		if reads := src.reads.Load(); reads != 0 {
			t.Errorf("%s: the crossing frame read %d of the picture's pixels on the loop, want none", step.name, reads)
		}
		if v.shown != shown || v.level == nil || v.level.shrink != shown {
			t.Fatalf("%s: the crossing frame shows level %d holding %+v, want level %d as before", step.name, v.shown, v.level, shown)
		}
		work := loop.takeWork()
		if len(work) != 1 {
			t.Fatalf("%s: the crossing started %d pieces of work, want 1", step.name, len(work))
		}
		nearFrame(t, step.name+": the crossing frame", crossing, step.want, 3)
		work[0]()
		loop.drain()
		if reads := src.reads.Load(); (reads != 0) != step.fromWhole {
			t.Errorf("%s: making the new copy read %d of the picture's pixels", step.name, reads)
		}
		loop.settle()
		landed := paintView(t, v, 400, 300)
		if v.shown == shown || v.level == nil || v.level.shrink != v.shown || v.outgoing != nil {
			t.Fatalf("%s: once the work landed the view shows level %d holding %+v and %+v, want the new copy alone", step.name, v.shown, v.level, v.outgoing)
		}
		if live := imageViewPixels.Stats().Live - baseline; live != 1 {
			t.Errorf("%s: once the new copy drew whole the view holds %d levels, want 1", step.name, live)
		}
		nearFrame(t, step.name+": the landed frame", landed, step.want, 2)
	}
	if v.shown != coarse {
		t.Errorf("zoomed back out the view shows level %d, want the fitted %d", v.shown, coarse)
	}
	v.detach()
	loop.drain()
	if live := imageViewPixels.Stats().Live - baseline; live != 0 {
		t.Errorf("once the view left %d level allocations stayed, want none", live)
	}
}

// A zoom that crosses back before the work making a new copy lands
// stops that work: the view draws the copy it holds, and the copy the
// stopped work makes is let go, never adopted.
func TestImageViewCrossingBackStopsTheWorkMakingANewCopy(t *testing.T) {
	imgcache.Default().Reset()
	t.Cleanup(imgcache.Default().Reset)
	loop := newImageViewLoop(t)
	baseline := imageViewPixels.Stats().Live
	v := loop.newView(largeGray(2400, 1800), exif.TopLeft)
	settledView(t, loop, v, 400, 300)
	fitted := v.shown
	v.SetZoom(0.2)
	paintView(t, v, 400, 300)
	work := loop.takeWork()
	if len(work) != 1 || v.job == nil {
		t.Fatalf("the crossing started %d pieces of work, want 1", len(work))
	}
	v.ZoomToFit()
	paintView(t, v, 400, 300)
	if v.job != nil {
		t.Error("crossing back kept the work making a copy the view no longer wants")
	}
	work[0]()
	loop.drain()
	paintView(t, v, 400, 300)
	if v.shown != fitted || v.level == nil || v.level.shrink != fitted || v.outgoing != nil {
		t.Errorf("after the stopped work ended the view shows level %d holding %+v and %+v, want the fitted copy alone", v.shown, v.level, v.outgoing)
	}
	if live := imageViewPixels.Stats().Live - baseline; live != 1 {
		t.Errorf("after the stopped work ended %d levels are live, want the fitted one", live)
	}
	if work := loop.takeWork(); len(work) != 0 {
		t.Errorf("the fitted view started %d pieces of work, want none", len(work))
	}
	v.detach()
	loop.drain()
}
