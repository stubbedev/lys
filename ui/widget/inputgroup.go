package widget

import "github.com/stubbedev/lys/lib/render"

// InputGroup is an input - an Entry, a SpinButton - with addons before
// and after it - icons, text, buttons - inside one shared border and
// one focus ring: the group draws the input's border, ring-colored
// while its input has the focus, and the keyboard focus ring goes
// around the whole group. It styles as the `inputgroup` element; addon
// text and icons take the muted color.
type InputGroup struct {
	composite
	row *Box
}

// inputGroupGap is the gap between an input group's parts and
// inputGroupPadX its padding at either end, at scale 1.
const (
	inputGroupGap  = 8
	inputGroupPadX = 12
)

// NewInputGroup returns a group around input with no addons yet.
func NewInputGroup(input Widget) *InputGroup {
	th := lengths()
	g := &InputGroup{row: NewBox(Row, th.Px(inputGroupGap), 0)}
	g.SetElement("inputgroup")
	g.row.SetPadding(render.Insets{Left: th.Px(inputGroupPadX), Right: th.Px(inputGroupPadX)})
	g.row.Append(input, true)
	g.initComposite(g, g.row)
	g.boxed = true
	return g
}

// Prepend adds w as the first addon, before the entry.
func (g *InputGroup) Prepend(w Widget) {
	g.row.InsertAligned(0, w, false, AlignCenter)
}

// Append adds w as the last addon, after the entry.
func (g *InputGroup) Append(w Widget) {
	g.row.AppendAligned(w, false, AlignCenter)
}

// focusRingTarget draws the input's focus ring around the group.
func (g *InputGroup) focusRingTarget() Widget { return g }
