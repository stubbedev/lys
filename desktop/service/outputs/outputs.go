// Package outputs reads and changes the compositor's outputs: their layout,
// modes, scales, rotations and power over wlr-output-management, and on
// lys-wm the mirrors and the primary output over its IPC. Every change
// knows how to undo itself, and a Confirmation reverts one on its own
// unless it is kept in time, so a bad mode cannot strand the screen.
package outputs

import (
	"errors"

	"github.com/stubbedev/lys/lib/third_party/wayland/wl"
)

// Transform is how an output is rotated and flipped, as wl_output names it.
type Transform int32

// The transforms: rotations counter-clockwise, and the same after a flip
// around the vertical axis.
const (
	Normal     Transform = wl.OutputTransformNormal
	Rotate90   Transform = wl.OutputTransform90
	Rotate180  Transform = wl.OutputTransform180
	Rotate270  Transform = wl.OutputTransform270
	Flipped    Transform = wl.OutputTransformFlipped
	Flipped90  Transform = wl.OutputTransformFlipped90
	Flipped180 Transform = wl.OutputTransformFlipped180
	Flipped270 Transform = wl.OutputTransformFlipped270
)

// Sideways reports whether t turns the output a quarter turn, so that its
// width and height trade places.
func (t Transform) Sideways() bool {
	return t == Rotate90 || t == Rotate270 || t == Flipped90 || t == Flipped270
}

// ErrNoOutputManagement is a compositor without wlr-output-management.
var ErrNoOutputManagement = errors.New("outputs: the compositor offers no " + managerIface)

// ErrRefused is a configuration the compositor would not take.
var ErrRefused = errors.New("outputs: the compositor refused the layout")

// ErrSuperseded is a configuration the compositor cancelled because the
// outputs changed while it was being made.
var ErrSuperseded = errors.New("outputs: the outputs changed before the layout was applied")

// Mode is one mode a head offers.
type Mode struct {
	Width, Height int
	RefreshMHz    int
	Preferred     bool
}

// Head is one output as the compositor describes it.
type Head struct {
	Name, Description   string
	Make, Model, Serial string
	Enabled             bool
	Modes               []Mode
	Current             int
	X, Y                int
	Scale               float64
	Transform           Transform
}

// CurrentMode is the head's current mode, false while it has none.
func (h Head) CurrentMode() (Mode, bool) {
	if h.Current < 0 || h.Current >= len(h.Modes) {
		return Mode{}, false
	}
	return h.Modes[h.Current], true
}

// Setting is what a configuration asks of one head.
type Setting struct {
	Name      string
	Enabled   bool
	Mode      Mode
	X, Y      int
	Scale     float64
	Transform Transform
}

// Settings is the layout the heads have now.
func Settings(heads []Head) []Setting {
	out := make([]Setting, len(heads))
	for i, h := range heads {
		mode, _ := h.CurrentMode()
		out[i] = Setting{Name: h.Name, Enabled: h.Enabled, Mode: mode, X: h.X, Y: h.Y, Scale: h.Scale, Transform: h.Transform}
	}
	return out
}

// ScalePresets are the scales offered to pick from, smallest first.
var ScalePresets = []float64{1, 1.25, 1.5, 1.75, 2, 2.5, 3}

// Rotations are the transforms that turn an output without flipping it,
// in the order they turn it.
var Rotations = []Transform{Normal, Rotate90, Rotate180, Rotate270}
