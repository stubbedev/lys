package settings

import (
	"log"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
)

// appIDStrip is an app strip over a slot holding a list of app ids.
type appIDStrip struct {
	*appStrip
	slot slot
}

// appIDsEditor edits a list of app ids as a strip shaped by spec.
func appIDsEditor(spec appStripSpec) func(k *kit, s slot, meta config.FieldMeta) control {
	return func(k *kit, s slot, _ config.FieldMeta) control { return newAppIDStrip(k, spec, s) }
}

var pinnedRow rowOpt = func(r *rowSpec) {
	r.fullWidth = true
	r.editor = appIDsEditor(pinnedSpec)
}

// shownApps offers every installed app the launcher shows.
func shownApps(ix installedApps) []desktopentry.App { return slices.Clone(ix.shown) }

var pinnedSpec = appStripSpec{class: "dock-pinned", none: "settings-dock-pinned-none", add: "settings-dock-pin", offer: shownApps}

func newAppIDStrip(k *kit, spec appStripSpec, s slot) *appIDStrip {
	c := &appIDStrip{slot: s}
	c.appStrip = newAppStrip(k, spec, c.stored(), c.commit)
	return c
}

func (c *appIDStrip) stored() []string {
	raw, _ := c.slot.get().([]any)
	ids := make([]string, len(raw))
	for i, v := range raw {
		id, ok := v.(string)
		if !ok {
			log.Panicf("settings: an app list holds %T %v, not an app id", v, v)
		}
		ids[i] = id
	}
	return ids
}

func (c *appIDStrip) commit(ids []string) {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	_ = c.slot.set(out)
}

func (c *appIDStrip) refresh() { c.show(c.stored()) }
