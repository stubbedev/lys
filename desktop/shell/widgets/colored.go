package widgets

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

// Colored holds a widget that shows code, which it tells the colors that the
// stylesheet gives code.
type Colored struct {
	*widget.Box
	scheme *CodeScheme
	tell   func(widget.TextScheme)
}

// NewColored holds shows, which tell gives its colors.
func NewColored(shows widget.Widget, tell func(widget.TextScheme)) *Colored {
	c := &Colored{Box: widget.NewBox(widget.Column, 0, 0), scheme: NewCodeScheme(), tell: tell}
	c.Append(c.scheme.Widget(), false)
	c.Append(shows, true)
	return c
}

// Arrange implements widget.Widget.
func (c *Colored) Arrange(r render.Rect) {
	c.recolor()
	c.Box.Arrange(r)
}

// Paint implements widget.Widget.
func (c *Colored) Paint(cv *render.Canvas) {
	c.recolor()
	c.Box.Paint(cv)
}

func (c *Colored) recolor() {
	if scheme, changed := c.scheme.Read(); changed {
		c.tell(scheme)
	}
}
