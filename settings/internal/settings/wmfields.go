package settings

import (
	"log"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
)

// wmKey is a key's label: `gaps.inner` reads wm-gaps-inner.
func wmKey(path string) string {
	return "wm-" + strings.NewReplacer(".", "-", "_", "-").Replace(path)
}

var wmPresentation = map[string]rowOpt{
	"input.pointer.accel_speed":      signedNormalized,
	"input.touchpad.accel_speed":     signedNormalized,
	"input.trackpoint.accel_speed":   signedNormalized,
	"input.pointer.scroll_button":    namedOrWholeRow,
	"input.touchpad.scroll_button":   namedOrWholeRow,
	"input.trackpoint.scroll_button": namedOrWholeRow,
	"layout":                         pictureChoice(layoutPictures),
	columnPresetsPath:                columnPresetsRow,
	"switcher.open_delay":            measuredIn(unitMilliseconds),
	"showdesktop.peek":               measuredIn(unitPercent),
	"input.keyboard.slow_keys":       measuredIn(unitMilliseconds),
	"cursor.hide_after":              measuredIn(unitMilliseconds),
	"floating.step":                  measuredIn(unitPixels),
	"drag_preview.drag_switch.width": measuredIn(unitPixels),
	"decoration.blur.size":           measuredIn(unitPixels),
	"decoration.blur.mica.size":      measuredIn(unitPixels),
	"drag_preview.snap_distance":     measuredIn(unitPixels),
	"drag_preview.opacity":           fraction,
	"overview.dim":                   fraction,
	"hot_corners.pressure":           wholePixels,
}

func wmField(path string, opts ...rowOpt) rowSpec {
	base := []rowOpt{withKey(wmKey(path)), func(r *rowSpec) { r.wm = true }}
	if o, ok := wmPresentation[path]; ok {
		base = append(base, o)
	}
	return field(path, append(base, opts...)...)
}

func wmFields(paths ...string) []rowSpec {
	rows := make([]rowSpec, len(paths))
	for i, p := range paths {
		rows[i] = wmField(p)
	}
	return rows
}

func switchedBy(master string, rows ...rowSpec) []rowSpec {
	return governed(wmField(master), switchedOn, rows)
}

var wmGroups = []string{"decoration.blur.refraction", "decoration.blur.specular"}

func wmGroup(path string, rows ...rowSpec) []rowSpec {
	if !slices.Contains(wmGroups, path) {
		log.Panicf("settings: lys-wm's %s is no on/off group", path)
	}
	master := wmField(path, withEditor(func(k *kit, s valuePlace, _ config.FieldMeta) control {
		return newToggle(k, groupSlot(s, func() bool { return isObject(k.wm.baseValue(path)) }))
	}))
	return governed(master, holding(isObject), rows)
}

func governed(master rowSpec, holds condition, rows []rowSpec) []rowSpec {
	out := []rowSpec{master}
	for _, r := range rows {
		r.enabledWhen = rowCondition{path: master.path, holds: holds}
		out = append(out, r)
	}
	return out
}

func isObject(v any) bool {
	_, ok := v.(map[string]any)
	return ok
}

func groupSlot(at valuePlace, inConfig func() bool) slot[bool] {
	return slot[bool]{
		at: at,
		read: func() (bool, bool, error) {
			v, err := at.get()
			return isObject(v), err == nil, err
		},
		write: func(on bool) error {
			switch {
			case on == inConfig():
				return at.unset()
			case on:
				return at.set(map[string]any{})
			default:
				return at.set(nil)
			}
		},
	}
}

func (w *wmBackend) inGroupAlone(path string) bool {
	keys := wmPath(path)
	group := strings.Join(keys[:len(keys)-1], ".")
	if !slices.Contains(wmGroups, group) || isObject(w.baseValue(group)) {
		return false
	}
	v, _ := wmconfig.Lookup(w.overrides, wmPath(group))
	over, ok := v.(map[string]any)
	_, holds := over[keys[len(keys)-1]]
	return ok && holds && len(over) == 1
}
