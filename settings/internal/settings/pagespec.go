package settings

import (
	"context"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/ui/widget"
)

// pageSpec is LeafEntry with its PageSpec: the sidebar entry and the
// page's sections.
type pageSpec struct {
	id, navKey, icon string
	section          string
	// header titles the page; its breadcrumb attribute heads it.
	header   string
	sections []sectionSpec
	// lead, when set, builds what precedes the sections (the Sound page's
	// devices).
	lead func(k *kit) widget.Widget
	// footer, when set, builds what follows the sections (the greeter's
	// apply button).
	footer func(k *kit) widget.Widget
	// related are the groups of pages the page's Related section, its
	// last, links to; relatedGroups adds what the page derives.
	related []linkGroup
	// animates, when set, is the animated surface the page shows, as its
	// animations path (animations.osd): the Motion page edits how it
	// animates, which the page links to.
	animates string
	// panel names what the lead and footer build, for search and links.
	panel []panelSetting
	// wm says the rows are lys-wm's, not lys-shell's.
	wm     bool
	wmLead bool
	// extrasOnRows drops the lead and footer with the last row: they act
	// on the rows.
	extrasOnRows bool
	// unlisted keeps the page out of the sidebar while links and search
	// still reach it.
	unlisted bool
	// barItem, set on the bar item pages, holds for the bar modules the
	// page sets.
	barItem func(config.BarModule) bool
}

// panelSetting is a control a page builds itself rather than from a
// config field: its own path, its label key and its section's title key.
type panelSetting struct{ path, key, section string }

// sectionSpec is SectionSpec: a titled group of rows.
type sectionSpec struct {
	title    string
	rows     []rowSpec
	when     func(s store) bool
	advanced bool
	// preview, when set, builds what shows the rows' effect above them.
	preview func(k *kit) widget.Widget
	// lead, when set, builds the row the section's card opens with,
	// ahead of its setting rows.
	lead     func(k *kit) rowWidget
	hardware wmipc.DeviceClass
	// links are rows after the setting rows opening other pages, each
	// while the sidebar holds it.
	links []pageLink
}

// rowSpec is SettingRowInit, by path: the label key defaults to the
// field's (config.I18nKey), the editor to the one its type calls for.
type rowSpec struct {
	path   string
	key    string
	editor editorFunc
	// scoped, set in place of editor, is a lys-wm row's editor that edits
	// through the scope of its row.
	scoped scopedEditor
	// composed, set in place of editor, is the editor of a row of several
	// fields.
	composed  composedEditor
	fullWidth bool
	wm        bool
	// action marks a row that acts rather than holds a value
	// (RowBehavior::Action): no source badge, no reset.
	action bool
	nested []rowSpec
	wmTwin string
	also   []string
	// enabledWhen disables the row while its condition does not hold.
	enabledWhen rowCondition
	// shownWhen hides the row while its condition does not hold: what it
	// sets has no effect then.
	shownWhen rowCondition
	vet       func(ctx context.Context, k *kit, v any) rowProblem
}

// rowCondition is what another field of the page, in the row's own
// backend, must hold for a row to be in use.
type rowCondition struct {
	path  string
	holds condition
}

// condition is whether what a place holds puts a row in use.
type condition func(at valuePlace) bool

// holding is the condition of a T, one that cannot be read as the zero T.
func holding[T any](holds func(T) bool) condition {
	return func(at valuePlace) bool { return holds(slotOf[T](at).shown()) }
}

func (c rowCondition) set() bool { return c.path != "" }

func stackedRow(r *rowSpec) { r.fullWidth = true }

// enabledBy disables the row while the switch at path is off.
func enabledBy(path string) rowOpt { return enabledWhile(path, switchedOn) }

// enabledWhile disables the row while the field at path does not hold.
func enabledWhile(path string, holds condition) rowOpt {
	return func(r *rowSpec) { r.enabledWhen = rowCondition{path: path, holds: holds} }
}

// shownWhen hides the row while the field at path does not hold.
func shownWhen(path string, holds condition) rowOpt {
	return func(r *rowSpec) { r.shownWhen = rowCondition{path: path, holds: holds} }
}

var switchedOn = holding(func(on bool) bool { return on })

// switchedOff holds for a switch that is set, and off.
func switchedOff(at valuePlace) bool {
	on, set := slotOf[bool](at).held()
	return set && !on
}

// valueIn holds for a value that is one of values.
func valueIn(values ...string) condition {
	return holding(func(v string) bool { return slices.Contains(values, v) })
}

// valueNot holds for any value but value.
func valueNot(value string) condition {
	return holding(func(v string) bool { return v != value })
}

func valueIs(path, want string) func(store) bool {
	return func(s store) bool { return slotAt[string](s, path).shown() == want }
}

func (r rowSpec) flat() []rowSpec {
	out := []rowSpec{r}
	for _, n := range r.nested {
		out = append(out, n.flat()...)
	}
	return out
}

func (s sectionSpec) flatRows() []rowSpec {
	var out []rowSpec
	for _, r := range s.rows {
		out = append(out, r.flat()...)
	}
	return out
}

// unlabeledKey is the label of a row whose field config.I18nKey names
// no label for, reading "(unlabeled)".
const unlabeledKey = "missing-i18n-key"

// labelKey is the row's label key.
func (r rowSpec) labelKey() string {
	if r.key != "" {
		return r.key
	}
	if key, ok := config.I18nKey(r.path); ok {
		return key
	}
	return unlabeledKey
}

// rowOpt adjusts a row.
type rowOpt func(*rowSpec)

// field is a row for the config field at path.
func field(path string, opts ...rowOpt) rowSpec {
	r := rowSpec{path: path}
	for _, o := range opts {
		o(&r)
	}
	return r
}

// fields is a row per path, each with its auto editor.
func fields(paths ...string) []rowSpec {
	rows := make([]rowSpec, len(paths))
	for i, p := range paths {
		rows[i] = field(p)
	}
	return rows
}

// withKey names the row's label key.
func withKey(key string) rowOpt { return func(r *rowSpec) { r.key = key } }

// withEditor names the row's editor.
func withEditor(e editorFunc) rowOpt { return func(r *rowSpec) { r.editor = e } }

// spin is a number row with explicit bounds (number_f64,
// number_u32_range, number_newtype).
func spin(r spinRange) rowOpt {
	return withEditor(func(k *kit, s valuePlace, meta config.FieldMeta) control {
		return k.numberField(newNumber(k, numberSlot(s, meta.Kind), r), bareCount)
	})
}
