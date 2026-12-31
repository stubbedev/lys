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
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
)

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
	return wmKindOf(f).meta(meta, f, key), true
}

// wmKindView is how lys-settings edits a key of one kind: its editor's
// view, the choices it names, the value an added rule effect starts at,
// its leaf editor and its card fields.
type wmKindView struct {
	meta    func(meta config.FieldMeta, f wmconfig.Field, key string) config.FieldMeta
	choices func(f wmconfig.Field) ([]any, bool)
	start   any
	leaf    func(w *wmBackend, f wmconfig.Field, path []string) func(k *kit, s valuePlace) control
	card    func(w *wmBackend, at wmObjectAt) []cardField
}

// wmKindOf is the one place a key's kind decides how it is edited.
func wmKindOf(f wmconfig.Field) wmKindView {
	switch f.Kind {
	case wmconfig.Bool:
		return wmKindView{meta: plainMeta(config.FieldBool), choices: toggleChoices, start: true, leaf: autoLeaf, card: plainCard}
	case wmconfig.Int:
		return wmKindView{meta: plainMeta(config.FieldInt), choices: noChoices, leaf: autoLeaf, card: plainCard}
	case wmconfig.Float:
		return wmKindView{meta: plainMeta(config.FieldFloat), choices: noChoices, leaf: autoLeaf, card: plainCard}
	case wmconfig.Text:
		return wmKindView{meta: textMeta, choices: noChoices, leaf: autoLeaf, card: wideCard}
	case wmconfig.NamedOrWhole:
		return wmKindView{meta: namedMeta, choices: noChoices, leaf: autoLeaf, card: plainCard}
	case wmconfig.Enum:
		return wmKindView{meta: plainMeta(config.FieldOther), choices: enumChoices, leaf: autoLeaf, card: plainCard}
	case wmconfig.Composite:
		return wmKindView{meta: plainMeta(config.FieldOther), choices: noChoices, leaf: listLeaf, card: wideCard}
	case wmconfig.Switch:
		return wmKindView{meta: plainMeta(config.FieldOther), choices: noChoices, leaf: autoLeaf, card: switchCard}
	}
	log.Panicf("settings: lys-wm's key kind %d has no editor", f.Kind)
	return wmKindView{}
}

func plainMeta(kind config.FieldKind) func(config.FieldMeta, wmconfig.Field, string) config.FieldMeta {
	return func(meta config.FieldMeta, _ wmconfig.Field, _ string) config.FieldMeta {
		meta.Kind = kind
		return meta
	}
}

func textMeta(meta config.FieldMeta, f wmconfig.Field, _ string) config.FieldMeta {
	meta.Kind, meta.Type = config.FieldText, f.Format
	return meta
}

func namedMeta(meta config.FieldMeta, f wmconfig.Field, key string) config.FieldMeta {
	meta.Kind, meta.Variants, meta.Type = config.FieldOther, wmChoiceNames(f.Variants), wmChoiceType(key)
	return meta
}

func noChoices(wmconfig.Field) ([]any, bool) { return nil, false }

func enumChoices(f wmconfig.Field) ([]any, bool) { return f.Variants, true }

func toggleChoices(f wmconfig.Field) ([]any, bool) {
	if f.HasDefault {
		return nil, false
	}
	return []any{true, false}, true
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
func wmChoices(f wmconfig.Field) ([]any, bool) { return wmKindOf(f).choices(f) }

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

func (w *wmBackend) noteRead(keys []string) { w.k.store.log.note(wmConfig, strings.Join(keys, ".")) }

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
	w.noteRead(keys)
	v, _ := wmconfig.Lookup(w.base(), keys)
	return v
}

func (w *wmBackend) value(path string) any { return w.valueAt(wmPath(path)) }

// builtInAs is lys-wm's own default at path as a T, the zero T for a key
// without one.
func builtInAs[T any](w *wmBackend, path string) T {
	d, _ := w.defaultOf(path)
	v, err := readAs[T](d)
	if err != nil {
		log.Printf("settings: read lys-wm's default %s: %v", path, err)
	}
	return v
}

// checkItems is checker for a list of items at path.
func (w *wmBackend) checkItems(path string) func(items []map[string]any) func() error {
	check := w.checker(path)
	return func(items []map[string]any) func() error { return check(plainOf(items)) }
}

// valueAt is the key at keys as lys-wm reads it once the edits still
// queued land, the caller's own to change.
func (w *wmBackend) valueAt(keys []string) any { return wmconfig.Copy(w.heldAt(keys)) }

// held is the key's value as value reads it, shared with the backend's
// cache: a reader that only compares or reads it takes it uncopied, and
// never writes it.
func (w *wmBackend) held(path string) any { return w.heldAt(wmPath(path)) }

func (w *wmBackend) heldAt(keys []string) any {
	w.noteRead(keys)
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
		return v
	}
	if v, ok := wmconfig.Lookup(w.merged, keys); ok {
		n := w.normal(keys, v)
		w.normals[key] = n
		return n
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

func (w *wmBackend) place(path string) valuePlace {
	keys := wmPath(path)
	w.noteRead(keys)
	raw := wmKeyPlace{w: w, keys: keys}
	f, ok := w.fieldOf(path)
	if !ok {
		return raw
	}
	return wmChoicePlace(f, raw)
}

// wmKeyPlace is the key at keys of lys-wm's config, whose unset drops its
// override. Its writes are queued: settled says what became of them.
type wmKeyPlace struct {
	w    *wmBackend
	keys []string
}

func (p wmKeyPlace) get() (any, error) { return p.w.valueAt(p.keys), nil }

func (p wmKeyPlace) set(v any) error {
	p.w.edit(wmconfig.Edit{Path: p.keys, Value: v})
	return nil
}

func (p wmKeyPlace) unset() error {
	p.w.edit(wmconfig.Edit{Path: p.keys, Unset: true})
	return nil
}

func (p wmKeyPlace) unread(err error) { logUnread(strings.Join(p.keys, "."), err) }

// wmChoicePlace shows a key with named choices by those names and stores the
// value a name stands for; any other key passes through.
func wmChoicePlace(f wmconfig.Field, raw valuePlace) valuePlace {
	choices, ok := wmChoices(f)
	if !ok {
		return raw
	}
	names := wmChoiceNames(choices)
	return partPlace{valuePlace: raw, read: func() (any, error) {
		v, err := raw.get()
		if i := slices.Index(choices, v); i >= 0 {
			return names[i], err
		}
		return v, err
	}, write: func(v any) error {
		i := slices.IndexFunc(names, func(name string) bool { return name == v })
		if i < 0 {
			return fmt.Errorf("settings: %v is not one of lys-wm's choices %v", v, names)
		}
		return raw.set(choices[i])
	}}
}

// reset puts the key back to its default: its override drops, unless the
// config file declares another value, or the key is all that keeps its
// on/off group on, which an override holding the default then covers.
func (w *wmBackend) reset(path string) error {
	e := wmconfig.Edit{Path: wmPath(path), Unset: true}
	if d, ok := w.defaultOf(path); ok && (!w.baseIsDefault(path) || w.inGroupAlone(path)) {
		e = wmconfig.Edit{Path: wmPath(path), Value: d}
	}
	w.edit(e)
	return nil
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
		return w.held(path) == nil
	}
	return reflect.DeepEqual(w.held(path), d)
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
	file, err := wmconfig.Open(os.Getenv, k.wmConfigured)
	if err != nil {
		log.Printf("settings: reset-all: %v", err)
		return
	}
	async(k, func() error {
		applied, err := file.ResetAll()
		return errors.Join(err, applied.Refused())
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
	w.noteRead(keys)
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
