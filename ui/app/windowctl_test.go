package app

import (
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
	"github.com/stubbedev/lys/ui/internal/window"
	"github.com/stubbedev/lys/ui/internal/wlsession"
)

// SetSize picks the window's size for the next frame, keeps it for a
// rebuild, and schedules the frame; a closed window or a side of zero
// picks nothing.
func TestSetSizePicksTheWindowSize(t *testing.T) {
	a := accelApp()
	w := &Window{app: a, win: &window.Window{}}
	hw := &hostWindow{win: w}
	a.windows = []*hostWindow{hw}
	w.SetSize(760, 520)
	if gotW, gotH := w.win.Size(); gotW != 760 || gotH != 520 {
		t.Errorf("the window takes %dx%d, want 760x520", gotW, gotH)
	}
	if w.cfg.Width != 760 || w.cfg.Height != 520 {
		t.Errorf("a rebuild reopens it %dx%d, want 760x520", w.cfg.Width, w.cfg.Height)
	}
	if !hw.dirty {
		t.Error("the frame is not scheduled")
	}
	w.SetSize(0, 300)
	w.closed = true
	w.SetSize(300, 200)
	if gotW, gotH := w.win.Size(); gotW != 760 || gotH != 520 {
		t.Errorf("a zero side or a closed window took %dx%d, want 760x520 kept", gotW, gotH)
	}
}

func TestBeginMoveUsesTheLatestInputSerial(t *testing.T) {
	a := accelApp()
	a.sess = wlsession.Unconnected()
	a.sess.HandlePointerButton(wl.PointerButtonEvent{Button: evdev.BTNLeft, State: 1, Serial: 70})
	a.sess.HandleKeyboardKey(wl.KeyboardKeyEvent{Key: evdev.KeyA, State: 1, Serial: 77})
	a.sess.HandleKeyboardKey(wl.KeyboardKeyEvent{Key: evdev.KeyA, State: 0, Serial: 78})
	w := &Window{app: a, win: &window.Window{}}
	var moved []uint32
	var resized [][2]uint32
	hw := &hostWindow{
		win:         w,
		startMove:   func(serial uint32) { moved = append(moved, serial) },
		startResize: func(edges, serial uint32) { resized = append(resized, [2]uint32{edges, serial}) },
	}
	a.windows = []*hostWindow{hw}
	w.BeginMove()
	w.BeginResize(EdgeBottomRight)
	if len(moved) != 1 || moved[0] != 77 {
		t.Errorf("move serials %v, want [77]", moved)
	}
	if len(resized) != 1 || resized[0] != [2]uint32{uint32(EdgeBottomRight), 77} {
		t.Errorf("resizes %v", resized)
	}
	w.FullscreenOn(nil)
	w.SetTransientFor(&Window{app: a, win: &window.Window{}})
	w.SetTransientFor(nil)
	(&Window{app: a}).BeginMove() // not in the loop: nothing
}
