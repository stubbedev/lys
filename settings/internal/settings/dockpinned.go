package settings

import (
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
)

// appIDStrip is an app strip over a slot holding a list of app ids.
type appIDStrip struct {
	*appStrip
	slot slot[[]string]
}

// appIDsEditor edits a list of app ids as a strip shaped by spec.
func appIDsEditor(spec appStripSpec) func(k *kit, s valuePlace, meta config.FieldMeta) control {
	return func(k *kit, s valuePlace, _ config.FieldMeta) control {
		return newAppIDStrip(k, spec, slotOf[[]string](s))
	}
}

var pinnedRow rowOpt = func(r *rowSpec) {
	r.fullWidth = true
	r.editor = appIDsEditor(pinnedSpec)
}

// shownApps offers every installed app the launcher shows.
func shownApps(ix installedApps) []desktopentry.App { return slices.Clone(ix.shown) }

var pinnedSpec = appStripSpec{class: "dock-pinned", none: "settings-dock-pinned-none", add: "settings-dock-pin", offer: shownApps}

func newAppIDStrip(k *kit, spec appStripSpec, s slot[[]string]) *appIDStrip {
	c := &appIDStrip{slot: s}
	c.appStrip = newAppStrip(k, spec, s.shown(), func(ids []string) { s.commit(c, ids) })
	c.root.claim(c)
	return c
}

func (c *appIDStrip) refresh() { c.show(c.slot.shown()) }
