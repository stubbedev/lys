package popup

import (
	"errors"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"

	"github.com/stubbedev/lys/ui/internal/buffer"
	"github.com/stubbedev/lys/ui/internal/surfx"
	"github.com/stubbedev/lys/ui/internal/wlsession"
	"github.com/stubbedev/lys/ui/widget"
)

func TestAPopupFrameDrawsWhileTheLastReleaseIsOnItsWay(t *testing.T) {
	p, _ := wireFreePopup(t, surfx.KindMenu)
	p.w, p.h = 40, 20
	pc := p.NewPainter(&wlsession.Session{}, nil, 0, widget.NewSpacer(40, 20), render.RGB(0, 0, 0))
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

func (c *countingBuffers) NewBuffer(_ *wlsession.Session, w, h, _ int) (*buffer.Buffer, error) {
	c.made++
	return &buffer.Buffer{Width: w, Height: h}, nil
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
		pc := p.NewPainter(&wlsession.Session{}, r, 0, widget.NewSpacer(40, 20), render.RGB(0, 0, 0))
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

func (*refusingBuffers) NewBuffer(*wlsession.Session, int, int, int) (*buffer.Buffer, error) {
	return nil, errNoBuffer
}

func TestAPopupWhoseFirstBufferFailedEndsAtItsFirstPass(t *testing.T) {
	p, _ := wireFreePopup(t, surfx.KindMenu)
	p.w, p.h = 40, 20
	pc := p.NewPainter(&wlsession.Session{}, &refusingBuffers{}, 0, widget.NewSpacer(40, 20), render.RGB(0, 0, 0))
	if live, err := pc.Pass(time.Now()); live || !errors.Is(err, errNoBuffer) {
		t.Errorf("the first pass = %v, %v; want the popup ended by the buffer's failure", live, err)
	}
}
