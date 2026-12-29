package widgets

import "github.com/stubbedev/lys/ui/widget"

// Scrim covers what is behind a pane opened over it; a click on it asks for
// the pane to close.
type Scrim struct {
	*widget.Box
	click func()
}

// NewScrim is a scrim of class.
func NewScrim(class string, click func()) *Scrim {
	s := &Scrim{Box: widget.NewBox(widget.Column, 0, 0), click: click}
	s.AddClass(class)
	return s
}

// HitTest takes every point of the scrim.
func (s *Scrim) HitTest(at widget.Point) widget.Widget {
	if s.Bounds().Contains(at.X, at.Y) {
		return s
	}
	return nil
}

// ClickAt implements widget.Clicker.
func (s *Scrim) ClickAt(widget.Point) { s.click() }
