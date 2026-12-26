package settings

import (
	"cmp"
	"fmt"
	"log"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/settings/internal/wmconfig"
)

// lys-wm's lists of objects (outputs, rules, binds, gestures) edited as
// cards whose fields come from lys-wm's schema: a key of an item is the
// editor its type calls for, a nested object its keys in turn, a list of
// words a list editor.

// wmObjectSpec names a lys-wm list of objects: where its items' schema
// is, the label prefix its fields' keys share, and the keys whose values
// title a card.
type wmObjectSpec struct {
	schema []string
	labels string
	title  []string
}

// wmObjects is the row of the lys-wm list of objects at path.
func wmObjects(path string, title ...string) rowSpec {
	spec := wmObjectSpec{schema: wmPath(path), labels: wmPath(path)[0], title: title}
	return wmField(path, func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newWMObjects(k, slotOf[[]map[string]any](s), spec, k.wm.checkItems(path))
		}
	})
}

// newWMObjects is the cards of the list in s; check, nil for a list inside
// another's card, is asked before each write.
func newWMObjects(k *kit, s slot[[]map[string]any], spec wmObjectSpec, check func(items []map[string]any) func() error) *cardList {
	item := append(slices.Clone(spec.schema), wmconfig.Each)
	var apps map[string]string
	list := newCardList(k, s, cardSpec{
		check:      check,
		title:      func(item map[string]any, number int) string { return wmCardTitle(item, number, spec.title, apps) },
		fields:     wmItemFields(k.wm, wmObject(item, spec.labels)),
		blank:      func() map[string]any { return map[string]any{} },
		searchable: true,
		collapsed:  true,
	})
	if !slices.Contains(spec.title, appIDKey) {
		return list
	}
	k.withInstalledApps(func(ix installedApps) {
		apps = appNames(ix)
		list.rebuild()
	})
	return list
}

const appIDKey = "app_id"

func appNames(ix installedApps) map[string]string {
	out := make(map[string]string, len(ix.byID))
	for id, a := range ix.byID {
		out[id] = cmp.Or(a.DisplayName(), id)
	}
	return out
}

func exactAppID(pattern string) (string, bool) {
	id := strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(pattern, "^"), "$"), `\.`, ".")
	return id, !strings.ContainsAny(id, `*+?()[]{}|\^$`)
}

func wmCardTitle(item map[string]any, number int, keys []string, apps map[string]string) string {
	var parts []string
	for _, key := range keys {
		v, ok := item[key]
		if !ok || v == nil || v == "" {
			continue
		}
		text := fmt.Sprint(v)
		if id, exact := exactAppID(text); key == appIDKey && exact && apps[id] != "" {
			text = apps[id]
		}
		parts = append(parts, text)
	}
	if len(parts) == 0 {
		return locale.T().Get("wm-card-number", i18n.Int("number", int64(number)))
	}
	return i18n.Detail(parts...)
}

// wmObjectAt is an object of a lys-wm item: its schema, the keys from
// the item down to it, and the prefix of its fields' label keys.
type wmObjectAt struct {
	schema []string
	within []string
	labels string
}

// wmObject is the item whose schema is at schema.
func wmObject(schema []string, labels string) wmObjectAt {
	return wmObjectAt{schema: schema, labels: labels}
}

// key is the object's key named key.
func (o wmObjectAt) key(key string) wmObjectAt {
	return wmObjectAt{
		schema: append(slices.Clone(o.schema), key),
		within: append(slices.Clone(o.within), key),
		labels: o.labels + "." + key,
	}
}

func (o wmObjectAt) place(field func(key string) valuePlace) valuePlace {
	return nestedPlace(field(o.within[0]), o.within[1:])
}

// wmItemFields is a card field per key of the object at o.
func wmItemFields(w *wmBackend, o wmObjectAt) []cardField {
	keys, ok := w.schema.Keys(o.schema)
	if !ok {
		log.Panicf("settings: lys-wm's %s holds no object", strings.Join(o.schema, "."))
	}
	var out []cardField
	for _, key := range keys {
		out = append(out, wmKeyFields(w, o.key(key))...)
	}
	return out
}

// wmKeyFields are the card fields of the key at at, as wmItemFields lays
// them out: one, or one per key of a nested object.
func wmKeyFields(w *wmBackend, at wmObjectAt) []cardField {
	if edit, ok := wmItemEditors[strings.Join(at.schema, ".")]; ok {
		return []cardField{{label: wmKey(at.labels), fill: true, item: func(k *kit, field func(key string) valuePlace) control {
			return edit(k, at.place(field), at.schema)
		}}}
	}
	f, _ := w.schema.Field(at.schema)
	return wmKindOf(f).card(w, at)
}

func switchCard(w *wmBackend, at wmObjectAt) []cardField {
	fields := wmItemFields(w, wmObject(at.schema, at.labels))
	return []cardField{{label: wmKey(at.labels), fill: true, item: func(k *kit, field func(key string) valuePlace) control {
		return newWMSwitch(k, at.place(field), fields)
	}}}
}

func plainCard(w *wmBackend, at wmObjectAt) []cardField {
	return keyCard(w, at, cardField{})
}

func wideCard(w *wmBackend, at wmObjectAt) []cardField {
	return keyCard(w, at, cardField{fill: true})
}

func keyCard(w *wmBackend, at wmObjectAt, shape cardField) []cardField {
	if _, nested := w.schema.Keys(at.schema); nested {
		return wmItemFields(w, at)
	}
	edit := wmLeafEditor(w, at.schema)
	shape.label = wmKey(at.labels)
	shape.item = func(k *kit, field func(key string) valuePlace) control { return edit(k, at.place(field)) }
	return []cardField{shape}
}

// wmLeafEditor is the editor of a key of a lys-wm item: the control its
// kind calls for.
func wmLeafEditor(w *wmBackend, path []string) func(k *kit, s valuePlace) control {
	name := strings.Join(path, ".")
	f, ok := w.schema.Field(path)
	if !ok {
		log.Panicf("settings: lys-wm has no %s", name)
	}
	return wmKindOf(f).leaf(w, f, path)
}

// listLeaf edits a list of words as a list editor.
func listLeaf(w *wmBackend, _ wmconfig.Field, path []string) func(k *kit, s valuePlace) control {
	each := append(slices.Clone(path), wmconfig.Each)
	elem, ok := w.field(strings.Join(each, "."))
	words, _ := w.schema.Field(each)
	switch choices, named := wmChoices(words); {
	case ok && named && !slices.ContainsFunc(choices, isBool):
		return func(k *kit, s valuePlace) control { return newListEditor(k, slotOf[[]string](s), enumListSpec(elem)) }
	case ok && elem.Kind == config.FieldText:
		return func(k *kit, s valuePlace) control { return newListEditor(k, slotOf[[]string](s), stringListSpec()) }
	}
	log.Panicf("settings: lys-wm's %s needs its own editor", strings.Join(path, "."))
	return nil
}

// autoLeaf edits a key as the control its type calls for.
func autoLeaf(w *wmBackend, f wmconfig.Field, path []string) func(k *kit, s valuePlace) control {
	name := strings.Join(path, ".")
	meta, _ := w.field(name)
	return func(k *kit, s valuePlace) control {
		c, err := autoEditor(k, wmChoicePlace(f, s), name, meta)
		if err != nil {
			log.Panicf("settings: %s: %v", name, err)
		}
		return c
	}
}

// nestedPlace is the value under keys inside the mapping s holds: setting
// it writes the mapping with that value, unsetting drops the key and
// then the mapping once it holds nothing.
func nestedPlace(s valuePlace, keys []string) valuePlace {
	if len(keys) == 0 {
		return s
	}
	last := len(keys) - 1
	return keyPlace{nestedPlace(s, keys[:last]), keys[last]}
}

// keyPlace is the value under key inside the mapping the place it embeds
// holds.
type keyPlace struct {
	valuePlace
	key string
}

func (p keyPlace) holder() (map[string]any, error) {
	return slotOf[map[string]any](p.valuePlace).get()
}

func (p keyPlace) get() (any, error) {
	m, err := p.holder()
	return m[p.key], err
}

func (p keyPlace) set(v any) error {
	m, err := p.holder()
	if err != nil {
		return err
	}
	m = maps.Clone(m)
	if m == nil {
		m = map[string]any{}
	}
	m[p.key] = v
	return p.valuePlace.set(m)
}

func (p keyPlace) unset() error {
	m, err := p.holder()
	if err != nil {
		return err
	}
	m = maps.Clone(m)
	delete(m, p.key)
	if len(m) == 0 {
		return p.valuePlace.unset()
	}
	return p.valuePlace.set(m)
}

func wmListRow(path string) rowSpec {
	return wmField(path, func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control { return wmLeafEditor(k.wm, wmPath(path))(k, s) }
	})
}
