package compositor

import (
	"errors"
	"time"

	"github.com/stubbedev/lys/wm/internal/data"
	"github.com/stubbedev/lys/wm/internal/output"
	"github.com/stubbedev/lys/wm/internal/server"
	"github.com/stubbedev/lys/wm/internal/surface"
)

func (c *Compositor) KeyboardFocusChanged(s *surface.Surface) error {
	var client *server.Client
	if s != nil {
		client = s.Client()
	}
	return errors.Join(c.data.SetFocus(client), c.refreshShortcutsInhibitor(), c.refreshConstraint(), c.inputMethods.Focus(s))
}

func (c *Compositor) PointerFocusChanged(*surface.Surface) error {
	return c.refreshConstraint()
}

func (c *Compositor) Selection(k data.Kind) bool {
	return c.data.Selection(k) != nil
}

func (c *Compositor) WatchSelection(f func(data.Kind, data.Source) error) {
	c.selectionWatch = f
}

func (c *Compositor) SelectionChanged(k data.Kind, src data.Source) error {
	if c.selectionWatch == nil {
		return nil
	}
	return c.selectionWatch(k, src)
}

func (c *Compositor) CurrentSelection(k data.Kind) data.Source {
	return c.data.Selection(k)
}

func (c *Compositor) SetSelection(k data.Kind, src data.Source) error {
	return c.data.SetSelection(k, src)
}

type dragging struct {
	*data.Drag
	by dragInput
}

type dragInput interface {
	at(c *Compositor) point
	pointer() bool
	touch() (id int32, ok bool)
	button() (code uint32, ok bool)
}

type pointerInput struct{}

type touchInput struct{ id int32 }

func (pointerInput) at(c *Compositor) point { return c.cursor }

func (pointerInput) pointer() bool { return true }

func (pointerInput) touch() (int32, bool) { return 0, false }

func (pointerInput) button() (uint32, bool) { return 0, false }

func (t touchInput) at(c *Compositor) point { return c.touches[t.id].at }

func (touchInput) pointer() bool { return false }

func (t touchInput) touch() (int32, bool) { return t.id, true }

func (touchInput) button() (uint32, bool) { return 0, false }

type touchAt struct {
	area screenArea
	at   point
}

func (c *Compositor) CanDrag(origin *surface.Surface, serial uint32) bool {
	if c.drag != nil {
		return false
	}
	if _, ok := c.seat.TouchBySerial(origin, serial); ok {
		return true
	}
	return c.seat.PointerGrabbed() && c.seat.PointerFocus() == origin
}

func (c *Compositor) DragStarted(d *data.Drag) error {
	if id, ok := c.seat.TouchBySerial(d.Origin(), d.Serial()); ok {
		c.drag = &dragging{d, touchInput{id}}
		return errors.Join(c.dragMotion(c.clock()), c.scheduleAll())
	}
	c.drag = &dragging{d, pointerInput{}}
	return errors.Join(c.seat.SetPointerFocus(nil, 0, 0), c.seat.PointerFrame(), c.dragMotion(c.clock()), c.scheduleAll())
}

func (c *Compositor) DragEnded(d *data.Drag) error {
	if c.drag == nil || c.drag.Drag != d {
		return nil
	}
	c.drag = nil
	c.dropDragHold()
	return errors.Join(c.refreshPointer(), c.seat.PointerFrame(), c.scheduleAll())
}

func (c *Compositor) pointerDrag() bool {
	if c.drag == nil {
		return false
	}
	return c.drag.by.pointer()
}

func (c *Compositor) touchDrag(id int32) bool {
	if c.drag == nil {
		return false
	}
	t, ok := c.drag.by.touch()
	return ok && t == id
}

func (c *Compositor) touchDragging() bool {
	if c.drag == nil {
		return false
	}
	_, ok := c.drag.by.touch()
	return ok
}

func (c *Compositor) dragMotion(at time.Duration) error {
	moved := c.followDrag()
	p := c.drag.by.at(c)
	s, local, _ := c.surfaceAt(p)
	err := errors.Join(moved, c.drag.Motion(s, local.X, local.Y, at), c.trackDragHold())
	if c.overviewHolds() {
		err = errors.Join(err, c.overviewMoved(p))
	}
	return err
}

func (c *Compositor) dragIconMoved() error {
	icon, at, ok := c.dragIcon()
	if !ok {
		return nil
	}
	return c.scheduleReached([]reshapedTree{{root: icon, at: at.extent(icon.TreeBounds())}})
}

func (c *Compositor) drawDragIcon(pass *frame, o *output.Output, shown []*surface.Surface) []*surface.Surface {
	icon, at, ok := c.dragIcon()
	if !ok || !at.extent(icon.TreeBounds()).Overlaps(o.Logical()) {
		return shown
	}
	return c.drawTree(pass, o, plainTree(icon, at), shown)
}

func (c *Compositor) dragIcon() (*surface.Surface, origin, bool) {
	if c.drag == nil {
		return nil, origin{}, false
	}
	icon, offset := c.drag.Icon()
	if icon == nil {
		return nil, origin{}, false
	}
	return icon, flat(c.drag.by.at(c).pixel().Add(offset)), true
}

func (c *Compositor) SetDropTarget(t data.DropTarget) {
	c.data.SetDropTarget(t)
}

func (c *Compositor) ForeignDrag(src data.DragSource) (*data.Drag, error) {
	return c.data.StartForeignDrag(src)
}

func (c *Compositor) XDragOver(over func(*surface.Surface, bool) error) error {
	c.xdragOver = over
	if over == nil {
		return nil
	}
	s, _, _ := c.surfaceAt(c.cursor)
	return over(s, c.seat.PointerGrabbed())
}

func (c *Compositor) XDragTarget() (*surface.Surface, float64, float64) {
	s, local, _ := c.surfaceAt(c.cursor)
	return s, local.X, local.Y
}
