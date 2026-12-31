package settings

import (
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/desktopentry"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

type choiceItem struct {
	onBox
	value string
}

func (c *choiceItem) itemValue() string { return c.value }

func listedChoice(items []choice, value string) choice {
	if i := slices.IndexFunc(items, func(o choice) bool { return o.value == value }); i >= 0 {
		return items[i]
	}
	return choice{value: value, label: value, group: locale.T().Get("settings-choice-unknown")}
}

type namedChoiceItem struct {
	onBox
	key  string
	name *widget.Entry
}

func (n *namedChoiceItem) itemValue() pair { return pair{n.key, n.name.Text()} }

type choiceShape[E comparable] struct {
	key     func(v E) string
	item    func(k *kit, o choice, v E, changed func() error) listItem[E]
	picked  func(value string) E
	reorder bool
	decode  func(v any) ([]E, error)
	encode  func(items []E) any
}

var plainChoices = choiceShape[string]{
	key: func(v string) string { return v },
	item: func(k *kit, o choice, _ string, _ func() error) listItem[string] {
		c := &choiceItem{value: o.value}
		c.root = rootBox{captionedChoice(k, o), owned{c}}
		return c
	},
	picked:  func(value string) string { return value },
	reorder: true,
}

// unorderedChoices is plainChoices for a list whose order means nothing.
var unorderedChoices = func() choiceShape[string] {
	shape := plainChoices
	shape.reorder = false
	return shape
}()

var namedChoices = choiceShape[pair]{
	key: func(p pair) string { return p[0] },
	item: func(k *kit, o choice, p pair, changed func() error) listItem[pair] {
		row := &namedChoiceItem{key: o.value, name: k.entry()}
		row.root = rootBox{gapBox(widget.Row), owned{row}}
		row.root.SetHomogeneous(true)
		row.name.SetPlaceholder(locale.T().Get("settings-map-name-placeholder"))
		row.name.SetText(p[1])
		row.name.OnChanged = typed(row.name, changed)
		row.root.AppendAligned(captionedChoice(k, o), true, widget.AlignCenter)
		row.root.AppendAligned(row.name, true, widget.AlignCenter)
		return row
	},
	picked: func(value string) pair { return pair{value, ""} },
	decode: decodePairs,
	encode: encodePairs(func(p pair) bool { return p[0] != "" && p[1] != "" }),
}

// slot is the list at at, its items as the shape reads and writes them.
func (s choiceShape[E]) slot(at valuePlace) slot[[]E] {
	return listSpec[E]{decode: s.decode, encode: s.encode}.slot(at)
}

func captionedChoice(k *kit, o choice) *widget.Box {
	column := widget.NewBox(widget.Column, 0, 0)
	label := k.label(o.label, "choice-label")
	label.SetEllipsize(widget.EllipsizeEnd)
	column.Append(label, false)
	if hint := choiceHint(o); hint != "" {
		caption := k.label(hint, "choice-hint", css.Caption, css.DimLabel)
		caption.SetEllipsize(widget.EllipsizeEnd)
		column.Append(caption, false)
	}
	return column
}

type choiceListEditor[E comparable] struct {
	*listEditor[E]
	picker *searchPicker
}

func newChoiceListEditor[E comparable](k *kit, s slot[[]E], list lister, shape choiceShape[E]) *choiceListEditor[E] {
	var items []choice
	loaded := false
	c := &choiceListEditor[E]{}
	keys := func() []string {
		values := c.values()
		out := make([]string, len(values))
		for i, v := range values {
			out[i] = shape.key(v)
		}
		return out
	}
	pinned := s
	pinned.read = func() ([]E, bool, error) {
		listed, set, err := s.lookup()
		return withPinned(items, listed, shape), set, err
	}
	c.listEditor = newListEditor(k, pinned, listSpec[E]{
		addKey: "settings-list-add", rowClass: "string-list-row", reorder: shape.reorder,
		item: func(k *kit, v E, changed func() error) listItem[E] {
			return shape.item(k, listedChoice(items, shape.key(v)), v, changed)
		},
		pick: func(anchor widget.Widget, choose func(E)) {
			if k.pickers == nil {
				return
			}
			listed := keys()
			open := slices.DeleteFunc(slices.Clone(items), func(o choice) bool { return slices.Contains(listed, o.value) })
			c.picker = openChoicePicker(k, anchor, open, func(v string) { choose(shape.picked(v)) })
		},
		full:   func([]E) bool { return !loaded || allChosen(items, keys()) },
		encode: shape.encode,
	})
	c.root.claim(c)
	async(k, list, func(cs []choice) {
		items, loaded = cs, true
		values := withPinned(items, c.values(), shape)
		c.items = nil
		c.rebuild(values)
	})
	return c
}

// withPinned is values with a new item for each pinned choice none holds.
func withPinned[E comparable](items []choice, values []E, shape choiceShape[E]) []E {
	out := slices.Clone(values)
	for _, o := range items {
		if o.pinned && !slices.ContainsFunc(out, func(v E) bool { return shape.key(v) == o.value }) {
			out = append(out, shape.picked(o.value))
		}
	}
	return out
}

func allChosen(items []choice, listed []string) bool {
	return !slices.ContainsFunc(items, func(o choice) bool { return !slices.Contains(listed, o.value) })
}

func choiceListRow[E comparable](list func(k *kit) lister, shape choiceShape[E]) rowOpt {
	return func(r *rowSpec) {
		r.fullWidth = true
		r.editor = func(k *kit, s valuePlace, _ config.FieldMeta) control {
			return newChoiceListEditor(k, shape.slot(s), list(k), shape)
		}
	}
}

func launcherModes(k *kit) lister {
	names := slices.Sorted(maps.Keys(k.store.config(launcherScriptsPath).Launcher.Scripts))
	return func() []choice {
		t := locale.T()
		out := make([]choice, 0, len(config.LauncherBuiltinModes)+len(names))
		for _, m := range config.LauncherBuiltinModes {
			out = append(out, choice{value: m, label: t.Get("settings-launcher-mode-" + m), group: m})
		}
		for _, name := range names {
			out = append(out, choice{value: name, label: t.Get("settings-launcher-mode-script", i18n.Str("name", name)), group: name})
		}
		return out
	}
}

var mainDesktopCategories = []string{"AudioVideo", "Audio", "Video", "Development", "Education", "Game", "Graphics", "Network", "Office", "Science", "Settings", "System", "Utility"}

func desktopCategories(k *kit) lister {
	dirs := desktopentry.ApplicationDirs(k.env)
	installed := k.installedApps()
	return func() []choice {
		t := locale.T()
		out := make([]choice, 0, len(mainDesktopCategories))
		for _, c := range mainDesktopCategories {
			out = append(out, choice{value: c, label: t.Get("settings-desktop-category-" + strings.ToLower(c))})
		}
		var found []string
		for _, a := range installed.get(dirs).shown {
			for c := range strings.SplitSeq(a.Categories(), ";") {
				if c = strings.TrimSpace(c); c != "" && !slices.Contains(mainDesktopCategories, c) && !slices.Contains(found, c) {
					found = append(found, c)
				}
			}
		}
		slices.Sort(found)
		installed := t.Get("settings-desktop-category-installed")
		for _, c := range found {
			out = append(out, choice{value: c, label: c, group: installed})
		}
		return out
	}
}

var (
	launcherModesRow     = choiceListRow(launcherModes, plainChoices)
	spellDictionariesRow = choiceListRow(func(k *kit) lister { return k.lists[listSpellDictionaries] }, plainChoices)
	desktopCategoriesRow = choiceListRow(desktopCategories, plainChoices)
	scriptsRow           = listRow(func(*kit, config.FieldMeta) listSpec[pair] {
		return pairMapSpec("settings-map-mode-name-placeholder", true, func(k *kit, value slot[string]) widget.Widget {
			return newFileEditor(k, value).widget()
		})
	})
)
