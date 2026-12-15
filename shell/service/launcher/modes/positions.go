package modes

import (
	"context"
	"errors"
)

// WindowPosition is a place the focused window is put at.
type WindowPosition uint8

// The window positions, in the order they are offered.
const (
	PositionLeftHalf WindowPosition = iota + 1
	PositionRightHalf
	PositionTopHalf
	PositionBottomHalf
	PositionTopLeftQuarter
	PositionTopRightQuarter
	PositionBottomLeftQuarter
	PositionBottomRightQuarter
	PositionLeftThird
	PositionCenterThird
	PositionRightThird
	PositionLeftTwoThirds
	PositionRightTwoThirds
	PositionCenter
	PositionAlmostMaximize
	PositionMaximize
	PositionNextDisplay
	PositionRestore
)

// ErrNoFocusedWindow is a position asked for while no window has the
// focus.
var ErrNoFocusedWindow = errors.New("no window has the focus")

// WindowPlacer puts the focused window at a position: a floating one
// where the position says, a tiled one by the layout's own move where
// the compositor has one.
type WindowPlacer interface {
	// Positions are the positions it offers, in order.
	Positions() []WindowPosition
	PlaceFocused(ctx context.Context, p WindowPosition) error
}
