package settings

import (
	"log"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// monitorSpecial is the value a display field takes to follow a display
// rather than name one, and the message saying which it follows.
type monitorSpecial struct{ value, key string }

var (
	primaryMonitor = monitorSpecial{value: "primary", key: "settings-monitor-primary"}
	focusedMonitor = monitorSpecial{value: "", key: "settings-monitor-focused"}
	firstMonitor   = monitorSpecial{value: "", key: "settings-monitor-first"}
)

// monitorChoiceRow picks one display on a drawing of them, or follows
// the display special names.
func monitorChoiceRow(special monitorSpecial) rowOpt {
	return func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, meta config.FieldMeta) control {
			if special.value != "" && !slices.Contains(meta.Variants, special.value) {
				log.Panicf("settings: a %s display field does not take %q", meta.Type, special.value)
			}
			return newMonitorChoice(k, slotOf[string](s), special)
		}
	}
}

// monitorChoice is a display field: a switch following special, and
// while it is off the displays drawn as tiles to choose one of, a chosen
// one not connected said beneath them.
type monitorChoice struct {
	onBox
	k       *kit
	slot    slot[string]
	special monitorSpecial
	follow  *widget.Switch
	picker  *monitorPicker
	note    *inlineState
	tiles   []monitorTile
	feed    *tileFeed
	syncing bool
}

func newMonitorChoice(k *kit, s slot[string], special monitorSpecial) *monitorChoice {
	t := locale.T()
	c := &monitorChoice{k: k, slot: s, special: special}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	c.root.AddClass("monitor-choice")
	c.follow = widget.NewSwitch(false)
	c.follow.SetAccessibleName(t.Get(special.key))
	c.follow.OnChanged = func(on bool) {
		if !c.syncing {
			c.setFollow(on)
		}
	}
	c.picker = newMonitorPicker(k, func(name string) { c.write(name) })
	c.picker.SetAccessibleName(t.Get("settings-monitors"))
	c.note = k.inlineState()
	c.root.Append(widget.NewItemGroup(k.keyRow(special.key).withControl(c.follow)), false)
	c.root.Append(c.picker, false)
	c.root.Append(c.note.widget(), false)
	c.feed = watchTiles(k, c.showTiles)
	c.refresh()
	return c
}

func (c *monitorChoice) close() { c.feed.close() }

func (*monitorChoice) quietHidden() {}

func (c *monitorChoice) showTiles(tiles []monitorTile) {
	c.tiles = tiles
	c.picker.setTiles(tiles)
	c.refresh()
}

func (c *monitorChoice) write(value string) {
	c.slot.commit(c, value)
	c.refresh()
}

// setFollow follows the special display, or, turned off, names the first
// display connected.
func (c *monitorChoice) setFollow(on bool) {
	if on || len(c.tiles) == 0 {
		c.write(c.special.value)
		return
	}
	c.write(c.tiles[0].name)
}

func (c *monitorChoice) connected(name string) bool {
	return slices.ContainsFunc(c.tiles, func(t monitorTile) bool { return t.name == name })
}

func (c *monitorChoice) refresh() {
	current := c.slot.shown()
	following := current == c.special.value
	c.syncing = true
	c.follow.SetOn(following)
	c.syncing = false
	c.follow.SetEnabled(!following || len(c.tiles) > 0)
	c.picker.setSelected([]string{current})
	c.picker.SetVisible(!following && len(c.tiles) > 0)
	t := locale.T()
	switch {
	case following && len(c.tiles) > 0:
		c.note.Clear()
	case len(c.tiles) == 0:
		c.note.Empty(symbolic.Monitor, t.Get("settings-monitors-none"))
	case !c.connected(current):
		c.note.Unavailable(symbolic.Monitor, t.Get("settings-monitor-away", i18n.Str("name", current)), nil)
	default:
		c.note.Clear()
	}
}
