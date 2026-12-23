package notificationsipc

import (
	"errors"
	"fmt"
	"time"
)

// FocusReason is why do-not-disturb is on or off.
type FocusReason uint8

// The reasons.
const (
	FocusOff FocusReason = iota
	FocusManual
	FocusUntil
	FocusOverride
	FocusScheduled
	FocusSharing
	FocusFullscreen
)

// Focus is the do-not-disturb state as the shell shows it: on or off, why,
// and until when (zero when it lasts until something else changes).
type Focus struct {
	On     bool
	Reason FocusReason
	Until  time.Time
}

var focusReasonNames = [...]string{"off", "manual", "until", "override", "scheduled", "sharing", "fullscreen"}

func (r FocusReason) String() string { return focusReasonNames[r] }

// ErrFocusReason is a name no do-not-disturb reason has.
var ErrFocusReason = errors.New("not a do-not-disturb reason")

// ParseFocusReason reads a reason by its name, as DndReason carries it.
func ParseFocusReason(name string) (FocusReason, error) {
	for r := range FocusReason(len(focusReasonNames)) {
		if r.String() == name {
			return r, nil
		}
	}
	return FocusOff, fmt.Errorf("%q: %w", name, ErrFocusReason)
}
