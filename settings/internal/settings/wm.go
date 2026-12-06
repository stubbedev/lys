package settings

import (
	"errors"
	"fmt"
	"log"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/wmipc"

	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
)

const (
	wmToggleType = "WmToggle"
	wmToggleOn   = "on"
	wmToggleOff  = "off"
)

// wmBackend is lys-wm's config as the rows see it: the config file's keys, the
// runtime overrides over them, the edits still on their way to the overrides,
// and how the last change went. Edits leave the loop one batch at a time, since
// each is checked by lys-wm and reloaded.
type wmBackend struct {
	k         *kit
	file      *wmconfig.File
	run       wmconfig.Runner
	schema    *wmconfig.Schema
	builtIn   map[string]any
	tree      map[string]any
	exists    bool
	overrides map[string]any
	// merged is the overrides over the config, as lys-wm reads it, and
	// normals its keys' values as their editors expect them, kept until
	// the files change; read is the files' stamp they were read at,
	// parses how many times they were, and readOnly why the overrides
	// cannot be written then.
	merged  map[string]any
	normals map[string]any
	// baseNormals are the keys' values under the overrides, and
	// defaults their defaults, as their editors expect them: the one kept
	// until the files change, the other for good.
	baseNormals map[string]any
	defaults    map[string]any
	read        wmconfig.Stamp
	readOK      bool
	parses      int
	readOnly    error
	pending     []wmconfig.Edit
	busy        bool
	// notice is what the status line says.
	notice wmNotice
}

// wmNotice is what a lys-wm page's status line says: summary, in the
// app's words, as kind shows it, with err, the failure behind it, in
// the line's detail. The zero wmNotice says nothing.
type wmNotice struct {
	kind    cardStateKind
	summary string
	err     error
}

// failed is whether the notice says something failed.
func (n wmNotice) failed() bool { return n.kind == stateError }

// showOn shows the notice on s.
func (n wmNotice) showOn(s *stateParts) {
	switch n.kind {
	case stateError:
		s.Error(n.summary, n.err, nil)
	case stateNone:
		s.Clear()
	default:
		s.Note(n.summary, n.err)
	}
}

// errWMOpening is lys-wm's config still being opened off the loop: a page
// built meanwhile is built again once it lands.
var errWMOpening = errors.New("settings: lys-wm's config is still being read")

// wmBackend is lys-wm's config, opened once per process off the loop: its
// schema and built-in config come from the lys-wm installed, which does
// not change under a running window. Until it lands the answer is
// errWMOpening, and the page being built is marked to be built again. The
// files are read again once per page build, and parsed only when they
// changed since.
func (k *kit) wmBackend() (*wmBackend, error) {
	if k.wm == nil && k.wmErr == nil {
		k.openWM()
	}
	switch {
	case k.wm != nil:
		if k.wmReadIn != k.builds {
			k.wm.reread()
			k.wmReadIn = k.builds
		}
		return k.wm, nil
	case k.wmErr != nil:
		return nil, k.wmErr
	}
	if k.page != nil {
		k.page.awaitsWM = true
	}
	return nil, errWMOpening
}

// openWM opens lys-wm's config off the loop through k.wmRun, once: a
// second call while it runs, or after it landed, starts nothing.
func (k *kit) openWM() {
	if k.wmOpening || k.wm != nil || k.wmErr != nil {
		return
	}
	k.wmOpening = true
	run := k.wmRun
	type opened struct {
		w   *wmBackend
		err error
	}
	asyncAlways(k, func() opened {
		w, err := openWM(k, run)
		return opened{w, err}
	}, func(o opened) {
		k.wmOpening = false
		k.wm, k.wmErr, k.wmReadIn = o.w, o.err, k.builds
		if k.onWMOpened != nil {
			k.onWMOpened()
		}
	})
}

func openWM(k *kit, run wmconfig.Runner) (*wmBackend, error) {
	file, err := wmconfig.Open(os.Getenv, run)
	if err != nil {
		return nil, err
	}
	schema, err := file.Schema()
	if err != nil {
		return nil, err
	}
	data, err := file.BuiltIn()
	if err != nil {
		return nil, err
	}
	builtIn, err := wmconfig.Tree(data)
	if err != nil {
		return nil, fmt.Errorf("lys-wm's built-in config: %w", err)
	}
	w := &wmBackend{k: k, file: file, run: run, schema: schema, builtIn: builtIn, normals: map[string]any{}, baseNormals: map[string]any{}, defaults: map[string]any{}}
	w.take(readWM(file, w.read, w.readOK))
	return w, nil
}

func wmPath(path string) []string { return strings.Split(path, ".") }

// wmRead is the config and override files as one read found them: fresh
// says they were read whole, their stamp having moved since the read
// before; err is why they could not be read.
type wmRead struct {
	stamp     wmconfig.Stamp
	stamped   bool
	fresh     bool
	tree      map[string]any
	exists    bool
	overrides map[string]any
	readOnly  error
	err       error
}

// readWM reads the config and override files, whole only when their stamp
// moved since last; it touches nothing but the files, so it runs on or
// off the loop.
func readWM(file *wmconfig.File, last wmconfig.Stamp, lastOK bool) wmRead {
	stamp, stampErr := file.Stamp()
	if stampErr == nil && lastOK && stamp == last {
		return wmRead{stamp: stamp, stamped: true}
	}
	tree, exists, err := file.Read()
	if err != nil {
		return wmRead{err: err}
	}
	overrides, err := file.Overrides()
	if err != nil {
		return wmRead{err: err}
	}
	return wmRead{stamp: stamp, stamped: stampErr == nil, fresh: true, tree: tree, exists: exists, overrides: overrides, readOnly: file.Writable()}
}

// reread reads the config and override files again, parsing them only
// when their stamp moved since they were last read.
func (w *wmBackend) reread() { w.take(readWM(w.file, w.read, w.readOK)) }

// take makes r what the rows read.
func (w *wmBackend) take(r wmRead) {
	t := locale.T()
	if r.err != nil {
		w.show(wmNotice{kind: stateError, summary: t.Get("wm-status-unreadable"), err: r.err})
		return
	}
	if r.fresh {
		w.tree, w.exists, w.overrides = r.tree, r.exists, r.overrides
		w.merged = wmconfig.Merge(w.base(), w.overrides)
		clear(w.normals)
		clear(w.baseNormals)
		w.read, w.readOK = r.stamp, r.stamped
		w.readOnly = r.readOnly
		w.parses++
	}
	if w.readOnly != nil {
		w.show(wmNotice{kind: stateUnavailable, summary: t.Get("wm-status-read-only"), err: w.readOnly})
	}
}

func (w *wmBackend) show(n wmNotice) { w.notice = n }

// notApplied says an edit lys-wm's config did not take, err why; nothing
// for nil.
func (w *wmBackend) notApplied(err error) {
	if err != nil {
		w.show(wmNotice{kind: stateError, summary: locale.T().Get("wm-status-not-applied"), err: err})
	}
}

func (w *wmBackend) fieldOf(path string) (wmconfig.Field, bool) {
	return w.schema.Field(wmPath(path))
}

func (w *wmBackend) field(path string) (config.FieldMeta, bool) { return w.metaAt(wmPath(path)) }

// metaAt is the editor's view of the key at keys; a list's element
// names its choices after the list.
func (w *wmBackend) metaAt(keys []string) (config.FieldMeta, bool) {
	f, ok := w.schema.Field(keys)
	if !ok {
		return config.FieldMeta{}, false
	}
	key := keys[len(keys)-1]
	if key == wmconfig.Each && len(keys) > 1 {
		key = keys[len(keys)-2]
	}
	meta := config.FieldMeta{Min: f.Min, Max: f.Max, Optional: !f.HasDefault}
	if choices, ok := wmChoices(f); ok {
		meta.Kind, meta.Variants, meta.Type = config.FieldEnum, wmChoiceNames(choices), wmChoiceType(key)
		if slices.ContainsFunc(choices, isBool) {
			meta.Type = wmToggleType
		}
		return meta, true
	}
	switch f.Kind {
	case wmconfig.Bool:
		meta.Kind = config.FieldBool
	case wmconfig.Int:
		meta.Kind = config.FieldInt
	case wmconfig.Float:
		meta.Kind = config.FieldFloat
	case wmconfig.Text:
		meta.Kind, meta.Type = config.FieldText, f.Format
	case wmconfig.NamedOrWhole:
		meta.Kind, meta.Variants, meta.Type = config.FieldOther, wmChoiceNames(f.Variants), wmChoiceType(key)
	case wmconfig.Composite, wmconfig.Switch, wmconfig.Enum:
		meta.Kind = config.FieldOther
	}
	return meta, true
}

// wmChoiceType names a key's choices for their labels: the key's last
// segment, so one shared by pointer, touchpad and trackpoint reads alike.
func wmChoiceType(path string) string {
	key := path[strings.LastIndexByte(path, '.')+1:]
	var b strings.Builder
	b.WriteString("Wm")
	for word := range strings.SplitSeq(key, "_") {
		if word != "" {
			b.WriteString(strings.ToUpper(word[:1]) + word[1:])
		}
	}
	return b.String()
}

// wmChoices are the values a key offers as named choices: an enum's
// variants, and on and off for a boolean with no default.
func wmChoices(f wmconfig.Field) ([]any, bool) {
	switch {
	case f.Kind == wmconfig.Enum:
		return f.Variants, true
	case f.Kind == wmconfig.Bool && !f.HasDefault:
		return []any{true, false}, true
	}
	return nil, false
}

func isBool(v any) bool {
	_, ok := v.(bool)
	return ok
}

// wmChoiceNames names each choice as the dropdowns show it.
func wmChoiceNames(choices []any) []string {
	names := make([]string, len(choices))
	for i, v := range choices {
		switch v := v.(type) {
		case string:
			names[i] = v
		case bool:
			names[i] = wmToggleOff
			if v {
				names[i] = wmToggleOn
			}
		default:
			log.Panicf("settings: lys-wm's choice %v is neither a string nor a boolean", v)
		}
		if slices.Contains(names[:i], names[i]) {
			log.Panicf("settings: lys-wm's choices %v name %q twice", choices, names[i])
		}
	}
	return names
}

// defaultOf is what the key means when no file says: the built-in config's
// value, else the schema's default.
func (w *wmBackend) defaultOf(path string) (any, bool) { return w.defaultAt(wmPath(path)) }

func (w *wmBackend) defaultAt(keys []string) (any, bool) {
	if v, ok := wmconfig.Lookup(w.builtIn, keys); ok {
		return v, true
	}
	if f, ok := w.schema.Field(keys); ok && f.HasDefault {
		return f.Default, true
	}
	return nil, false
}

func (w *wmBackend) base() map[string]any {
	if w.exists {
		return w.tree
	}
	return w.builtIn
}

// baseValue is the key's value under the overrides: the config file's, else
// the built-in config's.
func (w *wmBackend) baseValue(path string) any { return w.baseAt(wmPath(path)) }

func (w *wmBackend) baseAt(keys []string) any {
	v, _ := wmconfig.Lookup(w.base(), keys)
	return v
}

func (w *wmBackend) value(path string) any { return w.valueAt(wmPath(path)) }

// valueAt is the key at keys as lys-wm reads it once the edits still
// queued land.
func (w *wmBackend) valueAt(keys []string) any {
	for _, e := range slices.Backward(w.pending) {
		if slices.Equal(e.Path, keys) {
			if !e.Unset {
				return w.normal(keys, e.Value)
			}
			if v, ok := wmconfig.Lookup(w.base(), keys); ok {
				return w.normal(keys, v)
			}
			return w.fallback(keys)
		}
	}
	key := strings.Join(keys, ".")
	if v, ok := w.normals[key]; ok {
		return wmconfig.Copy(v)
	}
	if v, ok := wmconfig.Lookup(w.merged, keys); ok {
		n := w.normal(keys, v)
		w.normals[key] = n
		return wmconfig.Copy(n)
	}
	return w.fallback(keys)
}

// fallback is the key's schema default when no file sets it.
func (w *wmBackend) fallback(keys []string) any {
	if f, ok := w.schema.Field(keys); ok && f.HasDefault {
		return f.Default
	}
	return nil
}

func (w *wmBackend) normal(keys []string, v any) any {
	if f, ok := w.schema.Field(keys); ok {
		return f.Normal(v)
	}
	return v
}

func (w *wmBackend) slot(path string) slot {
	raw := slot{
		get:   func() any { return w.value(path) },
		set:   func(v any) error { return w.edit(wmconfig.Edit{Path: wmPath(path), Value: v}) },
		unset: func() { w.dropOverride(path) },
	}
	f, ok := w.fieldOf(path)
	if !ok {
		return raw
	}
	return wmChoiceSlot(f, raw)
}

// wmChoiceSlot shows a key with named choices by those names and stores the
// value a name stands for; any other key passes through.
func wmChoiceSlot(f wmconfig.Field, raw slot) slot {
	choices, ok := wmChoices(f)
	if !ok {
		return raw
	}
	names := wmChoiceNames(choices)
	return slot{
		get: func() any {
			v := raw.get()
			if i := slices.Index(choices, v); i >= 0 {
				return names[i]
			}
			return v
		},
		set: func(v any) error {
			name, _ := v.(string)
			i := slices.Index(names, name)
			if i < 0 {
				return fmt.Errorf("settings: %v is not one of lys-wm's choices %v", v, names)
			}
			return raw.set(choices[i])
		},
		unset: raw.unset,
	}
}

// reset puts the key back to its default: its override drops, unless the
// config file declares another value, or the key is all that keeps its
// on/off group on, which an override holding the default then covers.
func (w *wmBackend) reset(path string) {
	e := wmconfig.Edit{Path: wmPath(path), Unset: true}
	if d, ok := w.defaultOf(path); ok && (!w.baseIsDefault(path) || w.inGroupAlone(path)) {
		e = wmconfig.Edit{Path: wmPath(path), Value: d}
	}
	if err := w.edit(e); err != nil {
		log.Printf("settings: reset %s: %v", path, err)
	}
}

// dropOverride drops the key's override, so the config file's value, else
// the built-in one, applies again.
func (w *wmBackend) dropOverride(path string) {
	if err := w.edit(wmconfig.Edit{Path: wmPath(path), Unset: true}); err != nil {
		log.Printf("settings: unset %s: %v", path, err)
	}
}

// clearing is the edit taking the key out of what lys-wm reads: its override
// goes, and a value beneath the overrides is covered by null.
func (w *wmBackend) clearing(path string) wmconfig.Edit { return w.clearingAt(wmPath(path)) }

func (w *wmBackend) clearingAt(keys []string) wmconfig.Edit {
	if w.baseAt(keys) == nil {
		return wmconfig.Edit{Path: keys, Unset: true}
	}
	return wmconfig.Edit{Path: keys}
}

// clear takes the key at path out of what lys-wm reads through s, the
// key's slot.
func (w *wmBackend) clear(s slot, path string) { clearIn(w, s, path) }

// baseIsDefault reports whether the key without its override holds its
// default.
func (w *wmBackend) baseIsDefault(path string) bool {
	keys := wmPath(path)
	v, ok := w.normalBase(keys)
	if !ok {
		return true
	}
	d, _ := w.normalDefault(keys)
	return reflect.DeepEqual(v, d)
}

// normalBase is the key's value under the overrides as its editor
// expects it; false when no file sets it.
func (w *wmBackend) normalBase(keys []string) (any, bool) {
	key := strings.Join(keys, ".")
	if v, ok := w.baseNormals[key]; ok {
		return v, true
	}
	v, ok := wmconfig.Lookup(w.base(), keys)
	if !ok {
		return nil, false
	}
	n := w.normal(keys, v)
	w.baseNormals[key] = n
	return n, true
}

// normalDefault is the key's default as its editor expects it.
func (w *wmBackend) normalDefault(keys []string) (any, bool) {
	key := strings.Join(keys, ".")
	if v, ok := w.defaults[key]; ok {
		return v, true
	}
	d, ok := w.defaultAt(keys)
	if !ok {
		return nil, false
	}
	n := w.normal(keys, d)
	w.defaults[key] = n
	return n, true
}

// isDefault reports whether the key holds its default.
func (w *wmBackend) isDefault(path string) bool {
	d, ok := w.normalDefault(wmPath(path))
	if !ok {
		return w.value(path) == nil
	}
	return reflect.DeepEqual(w.value(path), d)
}

func (k *kit) resetAll() {
	k.store.resetAll()
	if k.wm != nil {
		k.wm.resetAll()
		return
	}
	if !k.parts.wm {
		return
	}
	file, err := wmconfig.Open(os.Getenv, k.wmRun)
	if err != nil {
		log.Printf("settings: reset-all: %v", err)
		return
	}
	async(k, func() error {
		_, err := file.ResetAll()
		return err
	}, func(err error) {
		if err != nil {
			log.Printf("settings: reset-all: %v", err)
		}
	})
}

func (w *wmBackend) resetAll() {
	keys := make(map[string]any, len(w.overrides)+len(w.pending))
	maps.Copy(keys, w.overrides)
	for _, e := range w.pending {
		keys[e.Path[0]] = nil
	}
	w.pending = wmconfig.ResetEdits(keys)
	w.flush()
}

// source is the row state of the key, the reset live while the key is not
// its default and something can bring it back.
func (w *wmBackend) source(path string) sourceInfo {
	info := w.badge(path)
	_, known := w.defaultOf(path)
	info.reset = !w.isDefault(path) && (known || wmconfig.Overridden(w.overrides, wmPath(path)))
	return info
}

func (w *wmBackend) badge(path string) sourceInfo { return w.badgeAt(wmPath(path)) }

func (w *wmBackend) badgeAt(keys []string) sourceInfo {
	v, inConfig := wmconfig.Lookup(w.tree, keys)
	inConfig = inConfig && w.exists
	if wmconfig.Overridden(w.overrides, keys) {
		return runtimeSource(inConfig)
	}
	if !inConfig {
		return sourceInfo{}
	}
	if d, ok := w.normalDefault(keys); ok && reflect.DeepEqual(w.normal(keys, v), d) {
		return sourceInfo{}
	}
	t := locale.T()
	return sourceInfo{label: t.Get("settings-source-config"), tooltip: t.Attr("wm-source-file", "description"), class: "info", badge: true}
}

// edit queues changes that land in one write; an edit of the same key still
// queued is replaced, so dragging a value through ten steps writes one file.
func (w *wmBackend) edit(edits ...wmconfig.Edit) error {
	for _, e := range edits {
		w.pending = slices.DeleteFunc(w.pending, func(old wmconfig.Edit) bool { return slices.Equal(old.Path, e.Path) })
		w.pending = append(w.pending, e)
	}
	w.flush()
	return nil
}

func (w *wmBackend) flush() {
	if w.busy || len(w.pending) == 0 {
		return
	}
	w.busy = true
	batch := slices.Clone(w.pending)
	file, last, lastOK := w.file, w.read, w.readOK
	type applied struct {
		reload wmconfig.Reload
		err    error
		read   wmRead
	}
	asyncAlways(w.k, func() applied {
		reload, err := file.Apply(batch)
		return applied{reload, err, readWM(file, last, lastOK)}
	}, func(r applied) {
		w.busy = false
		w.pending = slices.DeleteFunc(w.pending, func(e wmconfig.Edit) bool {
			return slices.ContainsFunc(batch, func(b wmconfig.Edit) bool { return reflect.DeepEqual(b, e) })
		})
		w.settled(r.reload, r.err, r.read)
		w.flush()
	})
}

// settled shows how a batch of edits went, read the files as they stand
// after it.
func (w *wmBackend) settled(reload wmconfig.Reload, err error, read wmRead) {
	w.show(wmNotice{})
	w.take(read)
	switch {
	case err != nil:
		w.notApplied(err)
	case reload == wmconfig.NotRunning:
		w.show(wmNotice{kind: stateEmpty, summary: locale.T().Get("wm-status-not-running")})
	}
	if w.k.onWMChange != nil {
		w.k.onWMChange()
	}
}

// wmStatus is the line over a lys-wm page saying why a change did not land, or
// that the file cannot take any.
type wmStatus struct {
	*inlineState
	w *wmBackend
}

func newWMStatus(k *kit, w *wmBackend) *wmStatus {
	s := &wmStatus{inlineState: k.inlineState(), w: w}
	s.AddClass("wm-status")
	s.refresh()
	return s
}

func (s *wmStatus) refresh() { s.w.notice.showOn(s.stateParts) }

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
	master := wmField(path, withEditor(func(k *kit, s slot, _ config.FieldMeta) control {
		return newToggle(k, groupSlot(s, func() bool { return isObject(k.wm.baseValue(path)) }))
	}))
	return governed(master, isObject, rows)
}

func governed(master rowSpec, holds func(any) bool, rows []rowSpec) []rowSpec {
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

func groupSlot(s slot, inConfig func() bool) slot {
	return slot{
		get: func() any { return isObject(s.get()) },
		set: func(v any) error {
			on, ok := v.(bool)
			switch {
			case !ok:
				return fmt.Errorf("settings: an on/off group is turned on or off, not set to %v", v)
			case on == inConfig():
				s.unset()
				return nil
			case on:
				return s.set(map[string]any{})
			default:
				return s.set(nil)
			}
		},
		unset: s.unset,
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

func wmPage(id, icon string, sections ...sectionSpec) pageSpec {
	return pageSpec{id: id, navKey: "settings-nav-" + id, icon: icon, header: "settings-page-" + id, wm: true, sections: sections}
}

func withWindowPreview(p pageSpec) pageSpec {
	p.lead = newWindowPreview
	return p
}

func wmWindowsPage() pageSpec {
	return withWindowPreview(wmPage("wm-windows", "ld-app-window-symbolic",
		sectionSpec{title: "wm-section-gaps", rows: []rowSpec{wmField("gaps.inner", softPixels(0, 48)), outerGaps()}},
		sectionSpec{title: "wm-section-borders", rows: []rowSpec{wmField("borders.width", softPixels(0, 12)), wmBorder("borders.active"), wmBorder("borders.inactive")}},
		sectionSpec{title: "wm-section-shape", rows: []rowSpec{
			wmField("decoration.rounding", softPixels(0, 24)),
			wmField("decoration.active_opacity", fraction), wmField("decoration.inactive_opacity", fraction), wmField("decoration.fullscreen_opacity", fraction),
			wmField("decoration.dim_inactive"), wmField("decoration.dim_strength", fraction, enabledBy("decoration.dim_inactive")),
		}},
		sectionSpec{title: "wm-section-focus", rows: wmFields("focus.follows_mouse", "focus.raise_on_hover", "focus.warp_pointer", "focus.on_close", "focus.on_activate")},
		sectionSpec{title: "wm-section-window-behavior", rows: wmFields("fullscreen.new_window", "hold_opening", "floating.step", "floating.popup_windows")},
		sectionSpec{title: "wm-section-swallow", rows: wmSwallowRows()},
		sectionSpec{title: "wm-section-titlebars", rows: switchedBy("titlebars.floating", append([]rowSpec{wmField("titlebars.height", softPixels(16, 48)), wmField("titlebars.side", pictureChoice(titlebarSidePictures)), wmField("titlebars.double_click"), wmListRow("titlebars.buttons")},
			wmFields("titlebars.active.background", "titlebars.active.text", "titlebars.inactive.background", "titlebars.inactive.text",
				"titlebars.urgent.background", "titlebars.urgent.text", "titlebars.lights.close", "titlebars.lights.minimize", "titlebars.lights.maximize")...)...)},
	))
}

func wmEffectsPage() pageSpec {
	return withWindowPreview(wmPage("wm-effects", "ld-droplets-symbolic",
		sectionSpec{title: "wm-section-shadow", rows: switchedBy("decoration.shadow.enabled",
			wmField("decoration.shadow.range", softPixels(0, 64)), wmField("decoration.shadow.render_power"), wmField("decoration.shadow.sharp"), wmField("decoration.shadow.scale"), wmOffset("decoration.shadow.offset", -32, 32),
			wmField("decoration.shadow.color"), wmField("decoration.shadow.color_inactive"))},
		sectionSpec{title: "wm-section-blur", rows: switchedBy("decoration.blur.enabled",
			wmField("decoration.blur.size"), wmField("decoration.blur.passes"), wmField("decoration.blur.xray"), wmField("decoration.blur.tint"), wmField("decoration.blur.saturation"),
			wmField("decoration.blur.brightness"), wmField("decoration.blur.contrast"), wmField("decoration.blur.grain", fraction), wmField("decoration.blur.live_tiled"))},
		sectionSpec{title: "wm-section-refraction", rows: wmGroup("decoration.blur.refraction",
			wmField("decoration.blur.refraction.bezel", softPixels(0, 48)), wmField("decoration.blur.refraction.amount", softPixels(0, 32)))},
		sectionSpec{title: "wm-section-specular", rows: wmGroup("decoration.blur.specular",
			wmField("decoration.blur.specular.strength", fraction), wmField("decoration.blur.specular.width", softPixels(1, 8)))},
		sectionSpec{title: "wm-section-mica", rows: switchedBy("decoration.blur.mica.enabled",
			wmField("decoration.blur.mica.size"), wmField("decoration.blur.mica.passes"), wmField("decoration.blur.mica.tint"))},
	))
}

func wmTilingPage() pageSpec {
	return wmPage("wm-tiling", "ld-layout-grid-symbolic",
		sectionSpec{title: "wm-section-layout", rows: wmFields("layout", "scroll.center", columnPresetsPath)},
		sectionSpec{title: "wm-section-autotile", rows: switchedBy("autotile.enabled",
			wmField("autotile.ephemeral"), wmField("autotile.min_trigger", softPixels(0, 1200)), wmField("autotile.divisor"))},
		sectionSpec{title: "wm-section-tabs", preview: newTabPreview, rows: append([]rowSpec{
			wmField("tabs.height", softPixels(16, 48)), wmField("tabs.padding", softPixels(0, 16)), wmField("tabs.text_height", softPixels(8, 24)), wmField("tabs.text_padding", softPixels(0, 24)),
		}, wmFields("tabs.font", "tabs.icon_theme",
			"tabs.active.background", "tabs.active.text", "tabs.inactive.background", "tabs.inactive.text", "tabs.urgent.background", "tabs.urgent.text")...)},
		sectionSpec{title: "wm-section-workspaces", rows: []rowSpec{wmWorkspacesRow()}},
		sectionSpec{title: "wm-section-scratchpads", rows: []rowSpec{wmScratchpadsRow()}},
	)
}

func wmKeyboardPage() pageSpec {
	return wmPage("wm-keyboard", "ld-keyboard-symbolic",
		sectionSpec{title: "wm-section-keyboard", rows: wmKeyboardLayoutRows()},
		sectionSpec{title: "wm-section-typing", rows: []rowSpec{
			wmField("input.keyboard.repeat_rate", softPerSecond(10, 80)), wmField("input.keyboard.repeat_delay", softMilliseconds(150, 1000)), wmField("input.keyboard.numlock"),
		}},
		sectionSpec{title: "wm-section-keyboard-accessibility", rows: wmFields("input.keyboard.sticky_keys", "input.keyboard.slow_keys")},
		sectionSpec{title: "wm-section-cursor", rows: wmFields("cursor.hide_while_typing", "cursor.hide_after", "cursor.shake_to_find")},
		sectionSpec{title: "wm-section-keyboard-model", advanced: true, rows: wmKeyboardModelRows()},
		sectionSpec{title: "wm-section-devices", rows: []rowSpec{wmDevicesRow(keyboardDevices)}},
	)
}

func wmKeyboardLayoutRows() []rowSpec {
	return []rowSpec{wmField(wmLayoutPath, inputSourcesRow), wmField("input.keyboard.options")}
}

func wmKeyboardModelRows() []rowSpec { return wmFields("input.keyboard.model", "input.keyboard.rules") }

func wmPointerPage() pageSpec {
	return wmPage("wm-pointer", "ld-mouse-symbolic",
		sectionSpec{title: "wm-section-pointer", hardware: wmipc.ClassPointer, rows: wmPointerRows(wmipc.ClassPointer)},
		sectionSpec{title: "wm-section-touchpad", hardware: wmipc.ClassTouchpad, rows: wmPointerRows(wmipc.ClassTouchpad)},
		sectionSpec{title: "wm-section-gestures", hardware: wmipc.ClassTouchpad, rows: []rowSpec{
			wmObjects("gestures.swipe", "fingers", "direction", "modifiers"), wmObjects("gestures.pinch", "fingers", "direction", "modifiers"),
			wmObjects("gestures.hold", "fingers", "modifiers"), wmField("gestures.distance"),
		}},
		sectionSpec{title: "wm-section-touch-gestures", rows: []rowSpec{touchGesturesRow(), wmField("gestures.edge_width", softPixels(4, 64))}},
		sectionSpec{title: "wm-section-trackpoint", advanced: true, hardware: wmipc.ClassTrackpoint, rows: wmPointerRows(wmipc.ClassTrackpoint)},
		sectionSpec{title: "wm-section-devices", rows: []rowSpec{wmDevicesRow(pointerDevices)}},
	)
}

// wmPointerRows are the rows of the input section of class, in the order
// its section shows them.
func wmPointerRows(class wmipc.DeviceClass) []rowSpec {
	switch class {
	case wmipc.ClassPointer:
		return append(append(wmFields("input.pointer.natural_scroll", "input.pointer.middle_emulation"), wmAccelRows("input.pointer")...), wmFields("input.pointer.scroll_factor",
			"input.pointer.left_handed", "input.pointer.tap", "input.pointer.tap_button_map", "input.pointer.drag_lock", "input.pointer.click_method", "input.pointer.scroll_method",
			"input.pointer.scroll_button", "input.pointer.scroll_button_lock", "input.pointer.disable_while_typing", "input.pointer.disabled_on_external_mouse")...)
	case wmipc.ClassTouchpad:
		return append(append(wmFields("input.touchpad.tap", "input.touchpad.drag_lock", "input.touchpad.natural_scroll", "input.touchpad.disable_while_typing", "input.touchpad.middle_emulation", "input.touchpad.click_method", "input.touchpad.scroll_method"),
			wmAccelRows("input.touchpad")...), wmFields("input.touchpad.scroll_factor",
			"input.touchpad.left_handed", "input.touchpad.tap_button_map", "input.touchpad.scroll_button", "input.touchpad.scroll_button_lock", "input.touchpad.disabled_on_external_mouse")...)
	case wmipc.ClassTrackpoint:
		return append(append(wmFields("input.trackpoint.natural_scroll", "input.trackpoint.middle_emulation", "input.trackpoint.scroll_method"), wmAccelRows("input.trackpoint")...), wmFields("input.trackpoint.scroll_factor",
			"input.trackpoint.left_handed", "input.trackpoint.tap", "input.trackpoint.tap_button_map", "input.trackpoint.drag_lock", "input.trackpoint.click_method",
			"input.trackpoint.scroll_button", "input.trackpoint.scroll_button_lock", "input.trackpoint.disable_while_typing", "input.trackpoint.disabled_on_external_mouse")...)
	}
	log.Panicf("settings: lys-wm has no input section for %q", class)
	return nil
}

const wmBindsID = "wm-binds"

func wmBindsPage() pageSpec {
	return wmPage(wmBindsID, "ld-key-round-symbolic",
		sectionSpec{title: "wm-section-binds", rows: []rowSpec{wmShortcutsRow()}},
		sectionSpec{title: "wm-section-app-shortcuts", rows: []rowSpec{appShortcutsRow(), wmField("client_hotkeys")}},
	)
}

func wmSessionPage() pageSpec {
	return wmPage("wm-session", "ld-power-symbolic",
		sectionSpec{title: "wm-section-rules", rows: []rowSpec{wmRules(windowRules)}},
		sectionSpec{title: "wm-section-layer-rules", rows: []rowSpec{wmRules(layerRules)}},
		sectionSpec{title: "wm-section-start", rows: []rowSpec{wmField("env", wmEnvRow)}},
		sectionSpec{title: "wm-section-xwayland", rows: wmFields("xwayland.enabled", "xwayland.zero_scaling")},
		sectionSpec{title: "wm-section-palette", rows: []rowSpec{wmPaletteRow()}},
	)
}

// checker asks lys-wm whether it would take path set to a value
// over the overrides and the edits still queued, without writing it: the
// work runs off the loop and says why lys-wm would not.
func (w *wmBackend) checker(path string) func(v any) func() error {
	return func(v any) func() error { return w.checkEdits(wmconfig.Edit{Path: wmPath(path), Value: v}) }
}

// checkEdits is the work asking lys-wm whether it would take edits, landing
// together, over the overrides and the edits still queued.
func (w *wmBackend) checkEdits(edits ...wmconfig.Edit) func() error {
	queued := slices.DeleteFunc(slices.Clone(w.pending), func(e wmconfig.Edit) bool {
		return slices.ContainsFunc(edits, func(n wmconfig.Edit) bool { return slices.Equal(e.Path, n.Path) })
	})
	all := append(queued, edits...)
	return func() error { return w.file.Check(all) }
}
