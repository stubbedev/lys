package settings

import (
	"math"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

type namedOrWhole struct {
	*customDropdown
	slot  slot[any]
	code  *widget.SpinButton
	names []string
}

func newNamedOrWhole(k *kit, s slot[any], meta config.FieldMeta) *namedOrWhole {
	t := locale.T()
	labels := slices.Concat([]string{t.Get("settings-inherited")}, enumLabels(meta))
	c := &namedOrWhole{slot: s, names: meta.Variants}
	c.code = k.spinButton(wholeSpin(meta.Min, meta.Max))
	c.code.SetTooltip(t.Attr("wm-button-code", "description"))
	c.code.OnValueChanged = func(v float64) { c.slot.commit(c, int64(math.Round(v))) }
	c.customDropdown = newCustomDropdown(k, labels, t.Get("wm-button-code"), c.code)
	c.root.claim(c)
	c.OnSelect = c.choose
	c.refresh()
	return c
}

func (c *namedOrWhole) choose(i int) {
	switch {
	case i == 0:
		c.slot.clear(c)
	case i == c.customIndex():
		c.slot.commit(c, int64(math.Round(c.code.Value())))
	default:
		c.slot.commit(c, c.names[i-1])
	}
	c.refresh()
}

// fit keeps the button choice at its own width (controlFit): the code
// spin appears beside the dropdown while a code is chosen, and in the
// card's control column it would widen every field of the card while it
// shows, as the action editor's command entry would.
func (c *namedOrWhole) fit() widget.ItemControlFit { return widget.ItemControlNatural }

func (c *namedOrWhole) refresh() {
	selected := 0
	switch v := c.slot.shown().(type) {
	case int64:
		selected = c.customIndex()
		c.code.SetValue(float64(v))
	case string:
		selected = slices.Index(c.names, v) + 1
	}
	c.show(selected)
}

var namedOrWholeRow = withEditor(func(k *kit, s valuePlace, meta config.FieldMeta) control {
	return newNamedOrWhole(k, slotOf[any](s), meta)
})
