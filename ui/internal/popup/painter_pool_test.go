package popup

import (
	"errors"
	"testing"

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
