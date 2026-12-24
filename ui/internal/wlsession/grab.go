package wlsession

import (
	"fmt"

	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
)

// inputGrab is what holds the input of every surface, and the surface
// that had the pointer when it began.
type inputGrab struct {
	to   func(*wl.Surface) SurfacePointerHandler
	from *wl.Surface
}

// receiver is the handler surf's events go to: the one registered for it,
// or the grab's (GrabInput).
func (s *Session) receiver(surf *wl.Surface) SurfacePointerHandler {
	if s.inputGrab != nil {
		return s.inputGrab.to(surf)
	}
	return s.surfaceHandlers[surf]
}

// GrabInput sends the pointer, touch, gesture and tablet events of every
// surface to the handler to names for it instead of the surface's own,
// nil dropping them, and shows cursor whatever the surfaces ask for. The
// surfaces keep the state they are in, hover included, and hear nothing
// until ReleaseInput; only a press or touch under way ends for them, as
// its release goes to the grab. The grab hears the pointer enter the
// surface it is on. It fails when the cursor could not be shown, holding
// the input all the same.
func (s *Session) GrabInput(cursor string, to func(*wl.Surface) SurfacePointerHandler) error {
	if held := s.surfaceHandlers[s.grabSurface]; s.grabSurface != nil && held != nil {
		held.HandlePointerLeave()
	}
	s.grabSurface = nil
	s.cancelTouches()
	s.inputGrab = &inputGrab{to: to, from: s.pointerFocus}
	s.enterFocus()
	if err := s.pinCursor(cursor); err != nil {
		return fmt.Errorf("wlsession: show the cursor %q for an input grab: %w", cursor, err)
	}
	return nil
}

// ReleaseInput gives the surfaces their input back: the one the pointer
// left meanwhile hears so, and the one it is on where it is now.
func (s *Session) ReleaseInput() error {
	grab := s.inputGrab
	if grab == nil {
		return nil
	}
	s.inputGrab = nil
	s.grabSurface = nil
	clear(s.touchFocus)
	if h := s.surfaceHandlers[grab.from]; grab.from != s.pointerFocus && h != nil {
		h.HandlePointerLeave()
	}
	s.enterFocus()
	if err := s.pinCursor(""); err != nil {
		return fmt.Errorf("wlsession: show the surface's cursor after an input grab: %w", err)
	}
	return nil
}

// enterFocus has the receiver of the surface the pointer is on hear it
// enter where it is.
func (s *Session) enterFocus() {
	if s.pointerFocus == nil {
		return
	}
	if h := s.receiver(s.pointerFocus); h != nil {
		h.HandlePointerEnter(s.pointerAt[0], s.pointerAt[1])
	}
}
