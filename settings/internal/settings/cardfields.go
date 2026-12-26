package settings

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// optionalColor is color_value_widget: the color-value control over an
// optional color, an unset one showing as auto and every pick setting
// it.
func optionalColor(k *kit, s slot[string]) control {
	return newColorValueEditor(k, s.or(config.ColorAutoName))
}

func optionalColorField(k *kit, s valuePlace) control { return optionalColor(k, slotOf[string](s)) }

// liveText is an entry writing as it is typed: a text that is refused
// stays in it, marked, to be typed right.
type liveText struct {
	*widget.Entry
	slot    slot[string]
	syncing bool
}

func newLiveText(k *kit, s slot[string], placeholder string) *liveText {
	c := &liveText{Entry: k.entry(), slot: s}
	c.SetPlaceholder(placeholder)
	c.OnChanged = func(text string) {
		if !c.syncing {
			c.SetClass(css.Error, c.slot.set(text) != nil)
		}
	}
	c.refresh()
	return c
}

func (c *liveText) refresh() {
	if text := c.slot.shown(); text != c.Text() {
		c.RemoveClass(css.Error)
		c.syncing = true
		c.SetText(text)
		c.syncing = false
	}
}
