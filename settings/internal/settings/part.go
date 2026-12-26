package settings

import (
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/ui/widget"
)

// part is a piece of a page that holds its widget in a field. It is not
// a widget itself: a struct embedding one gets a compiled wrapper for each
// of the hundreds of methods the widget has, twice, and hundreds of such
// structs once made this package the slowest of the module to compile.
type part interface{ widget() widget.Widget }

// partRoot is the widget a part shows, as the tree holds it.
type partRoot interface {
	widget.Widget
	shownPart() part
	claim(owner part)
}

// owned makes the widget embedding it a part's root: what walks the tree
// finds the part through it.
type owned struct{ owner part }

func (o *owned) shownPart() part { return o.owner }

// claim makes owner the part the widget shows, the outer one where a part
// builds on another.
func (o *owned) claim(owner part) { o.owner = owner }

// onOwn is a part's hold on one of the window's own widgets, embedded by
// the part.
type onOwn[W partRoot] struct{ root W }

func (o *onOwn[W]) setRoot(root W, owner part) {
	o.root = root
	root.claim(owner)
}

func (o *onOwn[W]) widget() widget.Widget { return o.root }

// The holds on the toolkit's widgets: each root is a toolkit widget as the
// tree holds it, kept in the part embedding its hold.
type (
	rootBox struct {
		*widget.Box
		owned
	}
	rootButton struct {
		*widget.Button
		owned
	}
	rootChips struct {
		*widget.ChoiceChips
		owned
	}
	rootColorButton struct {
		*widget.ColorButton
		owned
	}
	rootDrawing struct {
		*widget.DrawingArea
		owned
	}
	rootEntry struct {
		*widget.Entry
		owned
	}
	rootFlow struct {
		*widget.FlowBox
		owned
	}
	rootInputGroup struct {
		*widget.InputGroup
		owned
	}
	rootItemGroup struct {
		*widget.ItemGroup
		owned
	}
	rootSlider struct {
		*widgets.DebouncedSlider
		owned
	}
	rootSpin struct {
		*widget.SpinButton
		owned
	}
	rootSwitch struct {
		*widget.Switch
		owned
	}
	rootTextArea struct {
		*widget.TextArea
		owned
	}
	rootToggleButton struct {
		*widget.ToggleButton
		owned
	}
)

type (
	onBox          struct{ root rootBox }
	onButton       struct{ root rootButton }
	onChips        struct{ root rootChips }
	onColorButton  struct{ root rootColorButton }
	onDrawing      struct{ root rootDrawing }
	onEntry        struct{ root rootEntry }
	onFlow         struct{ root rootFlow }
	onInputGroup   struct{ root rootInputGroup }
	onItemGroup    struct{ root rootItemGroup }
	onSlider       struct{ root rootSlider }
	onSpin         struct{ root rootSpin }
	onSwitch       struct{ root rootSwitch }
	onTextArea     struct{ root rootTextArea }
	onToggleButton struct{ root rootToggleButton }
)

func (o *onBox) widget() widget.Widget          { return &o.root }
func (o *onButton) widget() widget.Widget       { return &o.root }
func (o *onChips) widget() widget.Widget        { return &o.root }
func (o *onColorButton) widget() widget.Widget  { return &o.root }
func (o *onDrawing) widget() widget.Widget      { return &o.root }
func (o *onEntry) widget() widget.Widget        { return &o.root }
func (o *onFlow) widget() widget.Widget         { return &o.root }
func (o *onInputGroup) widget() widget.Widget   { return &o.root }
func (o *onItemGroup) widget() widget.Widget    { return &o.root }
func (o *onSlider) widget() widget.Widget       { return &o.root }
func (o *onSpin) widget() widget.Widget         { return &o.root }
func (o *onSwitch) widget() widget.Widget       { return &o.root }
func (o *onTextArea) widget() widget.Widget     { return &o.root }
func (o *onToggleButton) widget() widget.Widget { return &o.root }

// behind is the part w is the root of, or w itself.
func behind(w widget.Widget) any {
	if r, ok := w.(partRoot); ok && r.shownPart() != nil {
		return r.shownPart()
	}
	return w
}

// partAt is what w shows as a T: the part it is the root of, or w itself.
func partAt[T any](w widget.Widget) (T, bool) {
	if p, ok := behind(w).(T); ok {
		return p, true
	}
	p, ok := w.(T)
	return p, ok
}
