package settings

import (
	"errors"
	"fmt"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	wmLayoutPath  = "input.keyboard.layout"
	wmVariantPath = "input.keyboard.variant"
	listXKBSource = "xkb-source"
)

// xkbSources are the xkb layouts and variants by their layout code, the
// "layout(variant)" an input source is written as.
func xkbSources(x xkbLists) []choice {
	out := make([]choice, 0, len(x.layouts)+len(x.variants))
	for _, l := range x.layouts {
		out = append(out, choice{value: l.value, label: l.label})
	}
	for _, v := range x.variants {
		out = append(out, choice{value: layoutCode(v.group, v.value), label: v.label})
	}
	return sortedChoices(out)
}

func splitLayoutCode(code string) (layout, variant string) {
	layout, rest, ok := strings.Cut(code, "(")
	if !ok {
		return code, ""
	}
	return layout, strings.TrimSuffix(rest, ")")
}

func wmText(sc wmScope, path string) string { return slotAt[string](sc, path).shown() }

// sourcesAligned says whether every variant has its layout, so the pair of
// keys reads as a list of input sources.
func sourcesAligned(sc wmScope) bool {
	return len(splitList(wmText(sc, wmVariantPath))) <= len(splitList(wmText(sc, wmLayoutPath)))
}

// inputSourcesSlot is the layout, at at, and variant keys as one list of
// layout codes, written together so the two lists never part.
func inputSourcesSlot(sc wmScope, at valuePlace) slot[[]string] {
	layout, variant := slotOf[string](at), slotAt[string](sc, wmVariantPath)
	return slot[[]string]{
		read: func() ([]string, bool, error) {
			layouts, layoutErr := layout.get()
			variants, variantErr := variant.get()
			if err := errors.Join(layoutErr, variantErr); err != nil {
				return nil, false, err
			}
			return layoutCodes(keyboardNames{layout: layouts, variant: variants}), true, nil
		},
		write: func(codes []string) error {
			layouts, variants := make([]string, len(codes)), make([]string, len(codes))
			for i, code := range codes {
				layouts[i], variants[i] = splitLayoutCode(code)
			}
			sc.edit(sc.editing(wmLayoutPath, strings.Join(layouts, ",")), sc.editing(wmVariantPath, joinTrimmed(variants)))
			return nil
		},
		drop: func() error { return errors.Join(variant.unset(), layout.unset()) },
		say:  layout.unread,
	}
}

var inputSourcesRow rowOpt = func(r *rowSpec) {
	r.fullWidth = true
	r.also = []string{wmVariantPath}
	r.scoped = func(k *kit, sc wmScope, s valuePlace, meta config.FieldMeta) control {
		if !sourcesAligned(sc) {
			return newMisalignedSources(k, sc, s, meta)
		}
		return newChoiceListEditor(k, inputSourcesSlot(sc, s), k.lists[listXKBSource], plainChoices)
	}
}

// misalignedSources is a layout and variant pair that does not read as a
// list, more variants than layouts: both keys as they are, untouched until
// edited.
type misalignedSources struct {
	onBox
	controls []control
}

func newMisalignedSources(k *kit, sc wmScope, layout valuePlace, layoutMeta config.FieldMeta) *misalignedSources {
	m := &misalignedSources{}
	m.root = rootBox{gapBox(widget.Column), owned{m}}
	m.root.Append(k.note(locale.T().Get("wm-input-sources-misaligned"), "format-preview"), false)
	variantMeta, _ := sc.field(wmVariantPath)
	for _, f := range []struct {
		path string
		s    valuePlace
		meta config.FieldMeta
	}{{wmLayoutPath, layout, layoutMeta}, {wmVariantPath, sc.place(wmVariantPath), variantMeta}} {
		c, ok := semanticEditor(k, f.s, f.path, f.meta)
		if !ok {
			panic(fmt.Sprintf("settings: %s has no xkb list", f.path))
		}
		m.controls = append(m.controls, c)
		m.root.Append(c.widget(), false)
	}
	return m
}

func (m *misalignedSources) refresh() {
	for _, c := range m.controls {
		c.refresh()
	}
}
