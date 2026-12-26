package settings

import (
	"maps"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const appNapPath = "modules.battery.app-nap"

// appNapRow is every app the user gave a nap level, each with the level
// picked from the levels lys-shell knows.
func appNapRow() rowSpec {
	return field(appNapPath, func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control { return newNapApps(k, textsOf(s)) }
	})
}

// napApps lists the apps with a nap level, an app added here showing
// at the default level until another is picked.
type napApps struct {
	*appList
	levels map[string]*widget.Dropdown
}

func newNapApps(k *kit, s slot[map[string]string]) *napApps {
	c := &napApps{levels: map[string]*widget.Dropdown{}}
	c.appList = newAppList(k, appListSpec{
		addKey:   "settings-app-nap-add",
		emptyKey: "settings-app-nap-none",
		rowClass: "nap-app",
		stored:   func() []string { return slices.Sorted(maps.Keys(s.shown())) },
		controls: func(list *appList, app string) []widget.Widget { return []widget.Widget{c.levelPick(list, s, app)} },
		show: func(rows []string) {
			stored := s.shown()
			for _, app := range rows {
				if pick, ok := c.levels[app]; ok {
					pick.SetSelected(max(slices.Index(config.NapLevels(), config.NapLevel(stored[app])), 0))
				}
			}
		},
		drop: func(app string) func() {
			level, had := s.shown()[app]
			s.change(c, func(levels map[string]string) map[string]string {
				delete(levels, app)
				return levels
			})
			return func() {
				if had {
					s.change(c, func(levels map[string]string) map[string]string { return withText(levels, app, level) })
				}
			}
		},
	})
	c.root.claim(c)
	return c
}

// levelPick is app's level dropdown, writing the level picked.
func (c *napApps) levelPick(list *appList, s slot[map[string]string], app string) *widget.Dropdown {
	levels := config.NapLevels()
	level := widget.NewDropdown(widget.TextFace{Font: list.k.face, Px: list.k.textPx()}, napLevelLabels(), 0)
	level.SetAccessibleName(locale.T().Get("settings-modules-battery-app-nap"))
	level.OnSelect = func(i int) {
		if list.syncing || i < 0 || i >= len(levels) {
			return
		}
		s.change(c, func(own map[string]string) map[string]string { return withText(own, app, string(levels[i])) })
		list.refresh()
	}
	c.levels[app] = level
	return level
}

func napLevelLabels() []string {
	t := locale.T()
	levels := config.NapLevels()
	labels := make([]string, len(levels))
	for i, l := range levels {
		labels[i] = t.Get(config.EnumLabelKey("NapLevel", string(l)))
	}
	return labels
}
