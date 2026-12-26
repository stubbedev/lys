package settings

import (
	"log"
	"reflect"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

type itemForm[T any] struct {
	defaults map[string]any
}

func formOf[T any](defaults T) itemForm[T] {
	return itemForm[T]{defaults: encodedFields(defaults)}
}

// encodedFields are the fields of v, a struct of the config, as the config
// holds them.
func encodedFields(v any) map[string]any {
	m, ok := config.Encode(v).(map[string]any)
	if !ok {
		log.Panicf("settings: %T does not encode as a map", v)
	}
	return m
}

func (f itemForm[T]) meta(key string) config.FieldMeta {
	m, ok := config.ItemField[T](key)
	if !ok {
		log.Panicf("settings: %s has no field %q", reflect.TypeFor[T](), key)
	}
	return m
}

func (f itemForm[T]) label(key string) string {
	l, ok := config.ItemI18nKey[T](key)
	if !ok {
		log.Panicf("settings: %s has no labeled field %q", reflect.TypeFor[T](), key)
	}
	return l
}

func (f itemForm[T]) shown(s valuePlace, key string) valuePlace {
	return defaultedPlace{s, f.defaults[key]}
}

func (f itemForm[T]) with(key string, editor func(k *kit, s valuePlace, meta config.FieldMeta) control) cardField {
	meta := f.meta(key)
	return cardField{key: key, label: f.label(key), editor: func(k *kit, s valuePlace) control { return editor(k, f.shown(s, key), meta) }}
}

func (f itemForm[T]) field(key string) cardField {
	return f.with(key, func(k *kit, s valuePlace, meta config.FieldMeta) control {
		c, err := autoEditor(k, s, "", meta)
		if err != nil {
			log.Panicf("settings: %s.%s: %v", reflect.TypeFor[T](), key, err)
		}
		return c
	})
}

func (f itemForm[T]) identity(key string) *identityField {
	f.meta(key)
	return &identityField{key: key, label: f.label(key), fill: true, editor: func(k *kit, s valuePlace) identityControl {
		return newLiveText(k, slotOf[string](f.shown(s, key)), "")
	}}
}

func (f itemForm[T]) group(label string, keys []string, build func(k *kit, slots []valuePlace) control) cardField {
	for _, key := range keys {
		f.meta(key)
	}
	return cardField{key: keys[0], keys: keys, label: label, item: func(k *kit, field func(string) valuePlace) control {
		slots := make([]valuePlace, len(keys))
		for i, key := range keys {
			slots[i] = f.shown(field(key), key)
		}
		return build(k, slots)
	}}
}

func filled(c cardField) cardField {
	c.fill = true
	return c
}

func liveTextEditor(k *kit, s valuePlace, _ config.FieldMeta) control {
	return newLiveText(k, slotOf[string](s), "")
}

func iconEditorOf(k *kit, s valuePlace, _ config.FieldMeta) control {
	return newIconEditor(k, slotOf[string](s))
}

func keyed(key string) func(map[string]any) bool {
	return func(m map[string]any) bool { return valueText(m[key]) != "" }
}

// liveTextArea is liveText over lines.
type liveTextArea struct {
	onTextArea
	slot    slot[string]
	syncing bool
}

func newLiveTextArea(k *kit, s valuePlace, _ config.FieldMeta) control {
	return liveTextAreaOf(k, slotOf[string](s))
}

func liveTextAreaOf(k *kit, s slot[string]) *liveTextArea {
	c := &liveTextArea{slot: s}
	c.root = rootTextArea{widget.NewTextArea(widget.TextFace{Font: k.face, Px: k.textPx()}, 0), owned{c}}
	c.root.SetWrap(true)
	c.root.AddClass("live-text-area")
	c.root.OnChanged = func() {
		if !c.syncing {
			c.root.SetClass(css.Error, c.slot.set(c.root.Text()) != nil)
		}
	}
	c.refresh()
	return c
}

func (c *liveTextArea) refresh() {
	if text := c.slot.shown(); text != c.root.Text() {
		c.root.RemoveClass(css.Error)
		c.syncing = true
		c.root.SetText(text)
		c.syncing = false
	}
}
