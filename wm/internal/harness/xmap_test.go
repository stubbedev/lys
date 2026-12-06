package harness

import (
	"encoding/binary"
	"image"
	"testing"
	"time"

	"github.com/stubbedev/lys/wm/internal/compositor"
	"github.com/stubbedev/lys/wm/internal/xsync"
)

var backgroundColor = [3]byte{compositor.Background.R(), compositor.Background.G(), compositor.Background.B()}

func TestANewXWindowIsNotShownUntilItAnswersItsTile(t *testing.T) {
	t.Parallel()
	h := StartXwaylandWith(t, func(cfg *compositor.Config) { cfg.HoldBound = time.Hour }, xReport(t), small)
	xc := xDial(t, h)
	_, counter := xc.syncedWindow(image.Rect(0, 0, 90, 70), 0x00ff00)
	value := xc.syncRequest()
	h.Eventually("the opening held for the X window", holding)
	h.Advance(50 * time.Millisecond)
	if !h.compositorHolding() {
		t.Fatal("the opening landed before the X window said it had drawn its tile")
	}
	h.stillShows("nothing where the X window was created", 40, 30, backgroundColor)
	h.stillShows("nothing where its tile reaches", 150, 90, backgroundColor)
	xsync.SetCounter(xc.x, counter, value)
	h.Eventually("the answer landed the opening", xTiled(1))
	h.Eventually("the X window on its tile", showing(150, 90, greenColor))
	h.stillShows("and where it was created", 40, 30, greenColor)
	if s := h.holds(); s.Landed != 1 || s.Expired != 0 {
		t.Errorf("holds %+v, want the opening landed on its answer", s)
	}
}

func TestANewXWindowShowsOnItsFirstBufferAtItsTile(t *testing.T) {
	t.Parallel()
	h := StartXwaylandWith(t, func(cfg *compositor.Config) { cfg.HoldBound = time.Hour }, xReport(t), small)
	xc := xDial(t, h)
	xc.window(image.Rect(0, 0, 90, 70), 0x00ff00, false, map[string][]byte{"WM_CLASS": []byte("plain\x00XTest\x00")})
	h.Eventually("the X window opened", xTiled(1))
	h.Eventually("the X window on its tile", showing(150, 90, greenColor))
	if s := h.holds(); s.Landed != 1 || s.Expired != 0 {
		t.Errorf("holds %+v, want the opening held for the X window's buffer at its tile and landed on it", s)
	}
}

func TestANewXWindowThatNeverAnswersShowsAtTheBound(t *testing.T) {
	t.Parallel()
	h := StartXwayland(t, xReport(t), small)
	held := h.Hold()
	xc := xDial(t, h)
	_, _ = xc.syncedWindow(image.Rect(0, 0, 90, 70), 0x00ff00)
	_ = xc.syncRequest()
	h.Eventually("the opening held for the X window", holding)
	h.AdvanceTo(held + compositor.DefaultHoldBound - time.Millisecond)
	if !h.compositorHolding() {
		t.Fatalf("holds %+v: the opening landed before its bound with nobody answering", h.holds())
	}
	h.AdvanceTo(held + compositor.DefaultHoldBound)
	if s := h.holds(); s.Landed != 1 || s.Expired != 1 || s.Last != compositor.DefaultHoldBound {
		t.Fatalf("holds %+v, want the opening expired at its bound of %v", s, compositor.DefaultHoldBound)
	}
	h.Freeze()
	h.Eventually("the X window shown anyway", showing(150, 90, greenColor))
}

func TestANewFloatingXDialogShowsWithoutWaiting(t *testing.T) {
	t.Parallel()
	h := StartXwaylandWith(t, func(cfg *compositor.Config) { cfg.HoldBound = time.Hour }, xReport(t), small)
	xc := xDial(t, h)
	parent := xc.window(image.Rect(0, 0, 90, 70), 0x00ff00, false, map[string][]byte{"WM_CLASS": []byte("parent\x00XTest\x00")})
	h.Eventually("the parent on its tile", showing(150, 90, greenColor))
	opened := h.holds().Landed
	xc.window(image.Rect(0, 0, 40, 30), 0x0000ff, false, map[string][]byte{
		"WM_CLASS":         []byte("dialog\x00XTest\x00"),
		"WM_TRANSIENT_FOR": binary.LittleEndian.AppendUint32(nil, uint32(parent)),
	})
	h.Eventually("the transient dialog over its parent", showing(80, 50, blueColor))
	h.stillShows("the parent around it", 150, 90, greenColor)
	if s := h.holds(); s.Landed != opened || s.Expired != 0 {
		t.Errorf("holds %+v, want none for a dialog that floats at its own size", s)
	}
}
