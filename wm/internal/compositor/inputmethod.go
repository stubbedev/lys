package compositor

import (
	"errors"
	"image"
	"slices"

	"github.com/stubbedev/lys/wm/internal/inputmethod"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/render"
	"github.com/stubbedev/lys/wm/internal/surface"
)

func (c *Compositor) PopupsChanged() error {
	placed := c.inputPopups()
	var errs []error
	for _, p := range placed {
		errs = append(errs, p.tell())
	}
	crossed := c.inputPopupsMoved(placed)
	if len(crossed) == 0 {
		return errors.Join(errs...)
	}
	return errors.Join(append(errs, c.scheduleOver(crossed), c.refreshPointer())...)
}

func (c *Compositor) inputPopupsMoved(placed []placedInputPopup) []image.Rectangle {
	var crossed []image.Rectangle
	for root := range c.footprints {
		if _, role := root.Role().(placedRole); role || slices.ContainsFunc(placed, func(p placedInputPopup) bool { return p.popup.Surface == root }) {
			continue
		}
		if was, seen := c.forgetFootprint(root); seen {
			crossed = append(crossed, was)
		}
	}
	for _, p := range placed {
		if was, moved := c.placeFootprint(p.popup.Surface, p.at); moved {
			crossed = append(crossed, was, p.at)
		}
	}
	return crossed
}

func (c *Compositor) scheduleOver(areas []image.Rectangle) error {
	var errs []error
	for _, o := range c.outputs {
		if slices.ContainsFunc(areas, o.Logical().Overlaps) {
			errs = append(errs, c.schedule(o))
		}
	}
	return errors.Join(errs...)
}

func clampInto(r, bounds image.Rectangle) image.Rectangle {
	shift := image.Point{}
	if r.Max.X > bounds.Max.X {
		shift.X = bounds.Max.X - r.Max.X
	}
	if r.Max.Y > bounds.Max.Y {
		shift.Y = bounds.Max.Y - r.Max.Y
	}
	r = r.Add(shift)
	shift = image.Point{}
	if r.Min.X < bounds.Min.X {
		shift.X = bounds.Min.X - r.Min.X
	}
	if r.Min.Y < bounds.Min.Y {
		shift.Y = bounds.Min.Y - r.Min.Y
	}
	return r.Add(shift)
}

type placedInputPopup struct {
	popup  inputmethod.Popup
	at     image.Rectangle
	cursor image.Rectangle
}

func (p placedInputPopup) tell() error {
	return p.popup.Placed(p.cursor.Sub(p.at.Min))
}

func (c *Compositor) placeInputPopup(p inputmethod.Popup) (placedInputPopup, bool) {
	org, ok := c.baseOrigin(p.Anchor)
	if !ok || p.Surface.Buffer() == nil {
		return placedInputPopup{}, false
	}
	cursor := image.Rectangle{Min: org.child(p.Cursor.Min).at().pixel(), Max: org.child(p.Cursor.Max).at().pixel()}
	below := image.Pt(cursor.Min.X, cursor.Max.Y)
	at := image.Rectangle{Min: below, Max: below.Add(p.Surface.Size())}
	if out := c.outputAt(point{float64(cursor.Min.X), float64(cursor.Min.Y)}); out != nil {
		at = clampInto(at, out.Logical())
	}
	return placedInputPopup{popup: p, at: at, cursor: cursor}, true
}

func (c *Compositor) inputPopups() []placedInputPopup {
	var placed []placedInputPopup
	for _, p := range c.inputMethods.Popups() {
		if at, ok := c.placeInputPopup(p); ok {
			placed = append(placed, at)
		}
	}
	return placed
}

func (c *Compositor) inputPopupPlacement(root *surface.Surface) (image.Rectangle, placing) {
	for _, p := range c.inputMethods.Popups() {
		if p.Surface != root {
			continue
		}
		if at, ok := c.placeInputPopup(p); ok {
			return at.at, placedAt
		}
		return image.Rectangle{}, unplaced
	}
	return image.Rectangle{}, inputless
}

func (c *Compositor) drawInputPopups(pass *frame, o *output.Output, shown []*surface.Surface) ([]*surface.Surface, error) {
	var errs []error
	for _, p := range c.inputPopups() {
		errs = append(errs, p.tell())
		if p.at.Overlaps(o.Logical()) {
			rims := len(pass.rims)
			shown = c.drawBlurredTree(pass, o, p.popup.Surface, flat(p.at.Min), shown, render.Mask{}, 1, &c.decor.Blur.Look)
			errs = append(errs, c.drawRims(pass, o, rims))
		}
	}
	return shown, errors.Join(errs...)
}

func (c *Compositor) hitInputPopups(p point) (*surface.Surface, point) {
	for _, placed := range slices.Backward(c.inputPopups()) {
		if s, local := hitTree(placed.popup.Surface, flat(placed.at.Min), p); s != nil {
			return s, local
		}
	}
	return nil, point{}
}
