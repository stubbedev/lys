package popup

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/third_party/wayland/xdg"
	"github.com/stubbedev/lys/ui/internal/buffer"
	"github.com/stubbedev/lys/ui/internal/repaint"
	"github.com/stubbedev/lys/ui/internal/scale"
	"github.com/stubbedev/lys/ui/internal/surfx"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

func TestAPopupFrameDrawsWhileTheLastReleaseIsOnItsWay(t *testing.T) {
	p, _ := wireFreePopup(t, surfx.KindMenu)
	p.w, p.h = 40, 20
	pc := p.NewPainter(wlsession.Unconnected(), nil, 0, widget.NewSpacer(40, 20), render.RGB(0, 0, 0))
	var held []*buffer.Buffer
	for frame := range 2 {
		b, err := pc.pool.Acquire()
		if err != nil {
			t.Fatalf("frame %d: %v", frame, err)
		}
		pc.pool.Presented(b, &buffer.Region{})
		held = append(held, b)
	}
	b, err := pc.pool.Acquire()
	if err != nil {
		t.Fatalf("with the frame on screen and the one before it not yet released the next frame found no buffer: %v", err)
	}
	held = append(held, b)
	if _, err := pc.pool.Acquire(); !errors.Is(err, buffer.ErrBusy) {
		t.Errorf("with every buffer held the frame got %v, want ErrBusy", err)
	}
	held[0].Release()
	if _, err := pc.pool.Acquire(); err != nil {
		t.Errorf("after a release the frame found no buffer: %v", err)
	}
}

type countingBuffers struct {
	gpuFrames
	made int
}

func (c *countingBuffers) NewBuffer(_ *wlsession.Session, ext buffer.Extent, _ int) (*buffer.Buffer, error) {
	c.made++
	return &buffer.Buffer{Width: ext.Content.W, Height: ext.Content.H, Storage: ext.Storage}, nil
}

func TestAGPUPopupAllocatesItsFirstBufferBeforeItsConfigure(t *testing.T) {
	for _, onGPU := range []bool{true, false} {
		p, _ := wireFreePopup(t, surfx.KindMenu)
		p.w, p.h = 40, 20
		var r Renderer
		buffers := &countingBuffers{}
		if onGPU {
			r = buffers
		}
		pc := p.NewPainter(wlsession.Unconnected(), r, 0, widget.NewSpacer(40, 20), render.RGB(0, 0, 0))
		if p.configured {
			t.Fatal("the popup came configured")
		}
		want := 0
		if onGPU {
			want = 1
		}
		if n, _ := pc.pool.Footprint(); buffers.made != want || n != want {
			t.Errorf("GPU %v: before its configure the popup made %d buffers and holds %d, want %d", onGPU, buffers.made, n, want)
		}
	}
}

type refusingBuffers struct{ gpuFrames }

var errNoBuffer = errors.New("no buffer for you")

func (*refusingBuffers) NewBuffer(*wlsession.Session, buffer.Extent, int) (*buffer.Buffer, error) {
	return nil, errNoBuffer
}

func TestAPopupWhoseFirstBufferFailedEndsAtItsFirstPass(t *testing.T) {
	p, _ := wireFreePopup(t, surfx.KindMenu)
	p.w, p.h = 40, 20
	pc := p.NewPainter(wlsession.Unconnected(), &refusingBuffers{}, 0, widget.NewSpacer(40, 20), render.RGB(0, 0, 0))
	if err := pc.Pass(time.Now()); !errors.Is(err, errNoBuffer) {
		t.Errorf("the first pass = %v, want the buffer's failure", err)
	}
}

// fakeCrop is a surface that can show a corner of its buffers.
type fakeCrop struct{ crops [][2]int }

func (*fakeCrop) Crops() bool { return true }
func (f *fakeCrop) Crop(w, h int) error {
	f.crops = append(f.crops, [2]int{w, h})
	return nil
}

// A GPU popup whose size streams, as a size transition in its content
// moves it, allocates its buffers rounded up to buckets and takes every
// size they hold in place; its end allocates exact ones again.
func TestAStreamingPopupReusesItsBuffersWithinABucket(t *testing.T) {
	p, _ := wireFreePopup(t, surfx.KindMenu)
	p.w, p.h = 200, 100
	buffers := &countingBuffers{}
	pc := p.NewPainter(wlsession.Unconnected(), buffers, 0, widget.NewSpacer(200, 100), render.RGB(0, 0, 0))
	pc.sc = &fakeCrop{}
	frame := func() *buffer.Buffer {
		t.Helper()
		pc.followSize()
		b, err := pc.pool.Acquire()
		if err != nil {
			t.Fatal(err)
		}
		pc.pool.Presented(b, &buffer.Region{})
		b.Release()
		return b
	}
	frame()
	pc.SetStreaming(true)
	frame()
	frame()
	made := buffers.made
	for i := range 20 {
		p.w, p.h = int32(201+2*i), int32(101+i)
		b := frame()
		if !b.Cropped() || b.Width != int(p.w) || b.Height != int(p.h) {
			t.Fatalf("step %d drew into %dx%d of %v, want %dx%d in a bucketed buffer", i, b.Width, b.Height, b.Storage, p.w, p.h)
		}
	}
	if n := buffers.made - made; n != 0 {
		t.Errorf("20 steps within a bucket allocated %d buffers, want none", n)
	}
	p.w = 300
	frame()
	if n := buffers.made - made; n == 0 {
		t.Error("a step past the bucket allocated nothing")
	}
	made = buffers.made
	pc.SetStreaming(false)
	if b := frame(); b.Cropped() || buffers.made == made {
		t.Errorf("at rest the popup drew into %v of %dx%d, newly made %d, want a new exact buffer", b.Storage, b.Width, b.Height, buffers.made-made)
	}
}

// A popup drawing in shared memory buckets its buffers as one on the
// GPU does: while its size streams the steps within a bucket reuse the
// arena's buffers, and at rest it draws into an exact one again.
func TestAStreamingCPUPopupReusesItsBuffersWithinABucket(t *testing.T) {
	p, _ := wireFreePopup(t, surfx.KindMenu)
	p.w, p.h = 200, 100
	pc := p.NewPainter(wlsession.Unconnected(), nil, 0, widget.NewSpacer(200, 100), render.RGB(0, 0, 0))
	pc.sc = &fakeCrop{}
	seen := map[*buffer.Buffer]bool{}
	frame := func() *buffer.Buffer {
		t.Helper()
		pc.followSize()
		b, err := pc.pool.Acquire()
		if err != nil {
			t.Fatal(err)
		}
		pc.pool.Presented(b, &buffer.Region{})
		b.Release()
		seen[b] = true
		return b
	}
	frame()
	pc.SetStreaming(true)
	frame()
	frame()
	clear(seen)
	for i := range 20 {
		p.w, p.h = int32(201+2*i), int32(101+i)
		b := frame()
		if !b.Cropped() || b.Width != int(p.w) || b.Height != int(p.h) || len(b.Data) < b.Stride*b.Storage.H {
			t.Fatalf("step %d drew into %dx%d of %v (%d bytes), want %dx%d in a bucketed buffer spanning its storage", i, b.Width, b.Height, b.Storage, len(b.Data), p.w, p.h)
		}
	}
	if n := len(seen); n > buffer.SurfaceBuffers {
		t.Errorf("20 steps within a bucket drew into %d buffers, want the rotation's %d reused", n, buffer.SurfaceBuffers)
	}
	pc.SetStreaming(false)
	if b := frame(); b.Cropped() || b.Width != 239 {
		t.Errorf("at rest the popup drew into %v of %dx%d, want an exact buffer", b.Storage, b.Width, b.Height)
	}
}

// passes records what a popup reports of its frames.
type passes struct {
	painting int
	passed   []repaint.Pass
}

func (p *passes) Painting()             { p.painting++ }
func (p *passes) Passed(q repaint.Pass) { p.passed = append(p.passed, q) }

// A watched popup reports the pass that found nothing to draw, and the
// state it was asked to commit stays owed until it is on screen; watched
// no more it reports nothing.
func TestAWatchedPopupReportsItsPasses(t *testing.T) {
	p, _ := wireFreePopup(t, surfx.KindMenu)
	p.w, p.h = 40, 20
	pc := p.NewPainter(wlsession.Unconnected(), nil, 0, widget.NewSpacer(40, 20), render.RGB(0, 0, 0))
	pc.mapped = true
	p.sc = &scale.Controller{}
	settle := func() {
		pc.collect(render.Rect{W: 40, H: 20})
		pc.damage = repaint.Region{}
	}
	var heard passes
	pc.Watch(&heard)
	pc.arrange(40, 20)
	settle()
	if _, err := pc.frame(); err != nil {
		t.Fatal(err)
	}
	if len(heard.passed) != 1 || heard.passed[0].Drawn || heard.painting != 0 {
		t.Errorf("a pass with nothing to draw reports %+v, painting %d times", heard.passed, heard.painting)
	}
	pc.Watch(nil)
	settle()
	if _, err := pc.frame(); err != nil {
		t.Fatal(err)
	}
	if len(heard.passed) != 1 {
		t.Error("a popup watched no more still reports")
	}
	pc.dirty.Store(false)
	pc.OweState()
	if !pc.stateOwed || !pc.Owes() {
		t.Error("state owed does not owe a pass")
	}
}

// A configure that only moves the popup owes a commit though nothing
// repaints: the compositor moves it with the commit that follows the
// acknowledgement.
func TestAPlaceAloneOwesACommit(t *testing.T) {
	p, _ := wireFreePopup(t, surfx.KindMenu)
	pc := p.NewPainter(wlsession.Unconnected(), nil, 0, widget.NewSpacer(40, 20), render.RGB(0, 0, 0))
	pc.stateOwed = false
	p.HandlePopupConfigure(xdg.PopupConfigureEvent{X: 5, Y: 6})
	p.HandleSurfaceConfigure(xdg.SurfaceConfigureEvent{Serial: 1})
	if !pc.stateOwed || !pc.Owes() {
		t.Error("the popup's new place waits for its next repaint")
	}
}
