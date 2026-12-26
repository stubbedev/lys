package settings

import (
	"github.com/stubbedev/lys/desktop/config"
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
	onEntry
	slot    slot[string]
	syncing bool
}

func newLiveText(k *kit, s slot[string], placeholder string) *liveText {
	c := &liveText{slot: s}
	c.root = rootEntry{k.entry(), owned{c}}
	c.root.SetPlaceholder(placeholder)
	c.root.OnChanged = func(text string) {
		if !c.syncing {
			c.root.SetClass(css.Error, c.slot.set(text) != nil)
		}
	}
	c.refresh()
	return c
}

func (c *liveText) marked() markable { return &c.root }

func (c *liveText) refresh() {
	if text := c.slot.shown(); text != c.root.Text() {
		c.root.RemoveClass(css.Error)
		c.syncing = true
		c.root.SetText(text)
		c.syncing = false
	}
}
